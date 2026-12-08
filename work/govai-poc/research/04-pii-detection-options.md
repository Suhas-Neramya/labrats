# 04 - PII detection options for GOVAI (Sri Lanka, EN / SI / TA / Singlish)

Date: 2026-12-08. Research only; nothing here was benchmarked by us. Numbers marked "est." are engineering estimates, not measured.

## TL;DR

- No product detects Sri Lankan identifiers out of the box. Google Sensitive Data Protection (DLP) has **no `SRI_LANKA_*` infoTypes** (checked against the current infoTypes reference). Presidio has none either. Every option needs our own Sri Lanka rules.
- Structured values (NIC, passport, phone, TIN, vehicle, bank account, exam index, dates) are best caught by **regex plus validation in Go**. It is fast, free, deterministic and runs in-process.
- Free-text values (names, addresses, sometimes DOB in words) need a **model**. The best fit is a fine-tuned **XLM-RoBERTa token classifier**. XLM-R is the only common multilingual encoder that covers Sinhala. A Sinhala-English code-mixed PII model on XLM-R already exists as a starting point. It can run **inside the Go binary via `hugot`/ONNX** or as a small sidecar.
- A **local small LLM (Gemma 3 4B/12B)** is useful as an optional third layer for hard Singlish cases and as a labelling tool. It is too slow and too unreliable to be the only layer.
- **Do not send raw text to Gemini for detection.** Even an "isolated" call sends the raw data to the same vendor the design is meant to shield. Use Gemini only offline, on synthetic data, to generate training examples.
- **Recommended:** normalise, then Go regex and validators, then XLM-R NER, then (optionally) local Gemma for low-confidence messages, then HMAC-keyed placeholders. Fail closed: if the detector is down, the message is not sent.

## 1. What each value looks like and how to validate it

| Value | Pattern (after normalisation) | Validation beyond regex | Confidence in the format |
|---|---|---|---|
| NIC old | `\d{9}[VvXx]` (e.g. `911042754V`) | Digits 1-2 = birth year (19YY). Digits 3-5 = day of year, 001-366 for men, **501-866 for women**. Digits 6-8 = serial. Digit 9 = check digit. Reject day-of-year 367-500 and >866. Reject Feb 29 in non-leap years. | High (Wikipedia, DRP FAQ) |
| NIC new | `\d{12}` (e.g. `197419202757`) | Digits 1-4 = birth year (plausible range 1900 to current year). Digits 5-7 = day of year (same +500 rule). Digits 8-11 = serial. Digit 12 = check digit. Old to new: `YY DDD SSS C V` becomes `19YY DDD 0SSS C`. Index both forms to the same placeholder. | High for structure |
| NIC check digit | Reported as **modulo-11**, but **no official weight table is published**. The open-source validators we read (`stdnum` lk/nic) do **not** check it. | Use it as a confidence boost only, never as a hard reject, until it is verified against a set of real NICs. | Low |
| Passport | `[A-Z]\d{7}` (commonly `N1234567`). Biometric passports since 2024; older series still valid. | No checksum on the number itself. On scanned pages, the **MRZ** has ICAO 9303 check digits, which are reliable. Require context ("passport", "ගමන් බලපත්‍ර", "கடவுச்சீட்டு") because the bare pattern collides with other IDs. | Medium (community sources only) |
| Phone | `(\+94\|0094\|94\|0)7[0-8]\d{7}` for mobile; `0[1-9]\d{8}` for landline | Parse with **libphonenumber** (`github.com/nyaruka/phonenumbers`, pure Go, region `LK`). It validates operator and area-code ranges. | High |
| TIN | 9 digits | One third-party source says the first two digits are a year (birth or incorporation year). Not officially confirmed. A bare 9-digit run collides with old NIC digits, bank numbers and so on, so **require context** ("TIN", "tax", "බදු", "வரி"). The NIC is used for TIN registration, so tax talk often contains an NIC too. | Medium |
| Vehicle | Current: `[A-Z]{2,3}[ -]?\d{4}` with optional province prefix (`WP`, `CP`, `SP`, `NP`, `EP`, `NW`, `NC`, `UP`, `SG`). Province letters dropped for new registrations and transfers (2023-2025). Old numeric series: `\d{1,3}[ -]\d{4}`, and the vintage `NN ශ්‍රී NNNN` form. | Whitelist the province codes. Use context words for the numeric-only series, because `12-3456` is otherwise ambiguous. | Medium |
| Bank account | No national format. Lengths vary by bank, commonly 8-16 digits. IBAN-style `LK\d{2}...` is rare. | No checksum. **Context only** ("account", "a/c", "ගිණුම", "கணக்கு", bank names). Treat any 8-16 digit run near a bank word as an account. | Low |
| Exam index (O/L, A/L, Grade 5) | 7-8 digit number (not confirmed from an official source) | No checksum. **Context only** ("index", "විභාග අංකය", "சுட்டெண்", "O/L", "A/L"). The Department of Examinations lets candidates who lost their index number look results up by NIC, so both may appear together. | Low |
| Date of birth | Many formats: `1991-04-14`, `14/04/1991`, `14 Apr 1991`, Sinhala months (`අප්‍රේල්`), Tamil months (`ஏப்ரல்`), Singlish (`april 14 ipadune`) | Real date check. It is a DOB only when it is near birth context ("born", "DOB", "උපන්", "பிறந்த"), otherwise it is just a date. **An NIC encodes the DOB and gender**, so masking the NIC fully is required. | n/a |
| Names, addresses | Open vocabulary, three scripts plus romanised Sinhala and Tamil | Needs NER. Gazetteers help: DS divisions, GN divisions, postcodes (`\d{5}`), common surnames. | n/a |

### Normalisation step (before any detector)
1. Unicode NFC. Keep ZWJ (U+200D) inside Sinhala words, because Sinhala conjuncts need it. Strip ZWJ, ZWNJ and NBSP inside digit runs.
2. Map Sinhala Lith digits (U+0DE6-0DEF), Tamil digits (U+0BE6-0BEF) and full-width digits to ASCII.
3. Make a second "compact" view that drops spaces, dots and hyphens between digits. This catches `91 104 2754 V` and `077-123 4567`. Keep an offset map back to the original text for replacement.
4. Spelled-out numbers ("nine one one...", "එක දෙක...") are not caught by regex. Only the model layers catch them, and only partly. This is an accepted residual risk.

## 2. Option comparison

| Option | Accuracy for our values | Latency per chat message | Cost | Go integration | Data leaves our infra? |
|---|---|---|---|---|---|
| **Regex + validators (Go)** | Structured IDs: high precision with validation and context, high recall on normal formats. Names and addresses: none. | <1 ms | Free | **Native** (`regexp`, `nyaruka/phonenumbers`) | No |
| **Microsoft Presidio** | Same as regex for custom `PatternRecognizer`s (with `validate_result` for checks and context words). Built-in NER is spaCy, and **spaCy has no Sinhala model**. You must plug in a Hugging Face XLM-R model through `TransformersNlpEngine`, which gives the same accuracy as option 3. No Sri Lanka recognizers ship with it. | Regex only: a few ms plus HTTP. With a transformer on CPU: est. 50-200 ms. | Free (MIT). You pay for a Python container. | **Sidecar only**: official Docker images `presidio-analyzer` and `presidio-anonymizer`, REST `/analyze` and `/anonymize`. The only Go client is an unofficial one with 2 stars, so call the REST API yourself. | No (self-hosted) |
| **XLM-R NER (fine-tuned)** | Best local option for names and addresses. Evidence: an **EN/TA/SI parallel NER corpus** (3,835 sentences per language, `suralk/multiNER`) where multilingual XLM-R matches or beats per-language models. **HansardNER** (Sinhala) reaches 73.96 micro-F1 with XLM-R. **`Ramosh99/mixcode_pii_detector_v3`**: XLM-R base, Sinhala-English code-mixed, 22 PII labels including NIC, PERSON, ADDRESS, PHONE, BANK_ACCOUNT and DATE; self-reported micro-F1 0.963, macro-F1 0.936, MIT. It is an undergraduate project on an unpublished dataset, so treat it as a starting checkpoint, not proof. No public Singlish **plus Tamil** PII set exists, so we must label our own. | XLM-R base (~280M params) on CPU with ONNX and int8: est. 20-60 ms for a short message. GPU: <10 ms. | Free model. CPU is enough. Labelling effort is the real cost. | **Native in Go** via `knights-analytics/hugot` (token-classification pipeline; ONNX Runtime backend via cgo, or pure-Go GoMLX for small loads; amd64-linux only). Or a small Python/Triton sidecar. | No |
| **GLiNER multi-PII** (zero-shot NER, mDeBERTa, ~278M) | Good zero-shot on European languages. **Not evaluated on Sinhala or Tamil.** Worth a quick test as a baseline before labelling. | ONNX on CPU: reports of ~23 ms per 100 characters (self-reported, derivative model) | Free | ONNX via hugot (if the export fits) or a sidecar | No |
| **Small local LLM (Gemma 3 4B/12B)** as classifier or extractor | Gemma 3 claims 140+ languages, but there is no published Sinhala/Tamil PII score. RedactionBench puts Gemma 3 270M PII fine-tunes near the bottom (0.401 and 0.095), with frontier models on top. Larger Gemma is better at catching names in Singlish, but it hallucinates spans and its offsets are unreliable. Use it as a **yes/no "anything missed?" check** plus a span list that we re-locate with string search. Never let it be the only detector. | 4B on one GPU: est. 0.3-1.5 s per message. On CPU: several seconds. | GPU host (e.g. L4-class) or a large CPU box | **Sidecar** (Ollama, llama.cpp server or vLLM over HTTP) | No (self-hosted) |
| **Google Cloud DLP (Sensitive Data Protection)** | **No Sri Lanka infoTypes.** We would rebuild every Sri Lanka rule as custom regex infoTypes with hotword rules, which is the same work as option 1. Built-in `PERSON_NAME`, `STREET_ADDRESS` and `DATE_OF_BIRTH` are English-leaning; no language support for Sinhala or Tamil is documented. Google marks these three as "not recommended for latency-sensitive operations". `PHONE_NUMBER` and `IBAN_CODE` are fine. | Network round trip; est. 100-500 ms, worse with the name and address detectors. | Inspection: first 1 GB/month free, then $3/GB (or $2/GB above 1 TB). Transformation (de-identify): free to 1 GB, then $2/GB. Chat text is tiny, so this is cheap in practice. | **Native** Go client (`cloud.google.com/go/dlp`) | **Yes**, to Google Cloud (same vendor as Gemini, but a separate service) |
| **Gemini, separate isolated call** | Probably the most accurate on Singlish and Tamil names. | 0.5-2 s | Per-token | Native (genai SDK) | **Yes. This defeats the purpose.** The rule is "raw text must not go to Gemini before masking". An isolated call still sends raw text to Google's Gemini service. Vertex zero data retention (ZDR) narrows the exposure: regional endpoint, caching off, `store=false`, and an abuse-monitoring exception (prompt logging applies by default to non-invoiced accounts). It does not remove the exposure. **Allowed use:** offline, on **synthetic** data only, to generate and label training examples for the XLM-R model. |

### Notes on the planned "binary classifier, then extractor" design
- **Don't let a binary classifier gate the regex layer.** Regex costs <1 ms, so always run it. A gating classifier only adds a way to miss things (its false negatives become leaks).
- It is enough for the NER model to answer "is there PII?": no spans means no PII. A separate binary model is only worth having to decide whether to wake the **expensive** layer (local LLM). Even then, a cheaper trigger works: "NER found nothing, but the message has a Sinhala/Tamil proper-noun-like token, digits, or words like 'my name', 'address', 'මගේ නම', 'என் பெயர்'".
- **Placeholders must not be plain hashes.** NIC, phone and TIN spaces are small. A SHA-256 of an NIC can be reversed by brute force in minutes. Use a **random token** per value (`[NIC_1]`, `[PERSON_2]`), or HMAC with a per-chat secret key stored apart from the chat log. Keep the type in the token so Gemini can still reason ("your [NIC_1] was issued..."). Reuse the same token when a value repeats in the same chat, including the old and new forms of the same NIC.
- **Leaking through derived facts.** An NIC encodes birth date and gender. A placeholder hides both, but if the user also writes "I'm a woman born 1991-04-14", that is a separate DOB to mask.
- **Fail closed.** If the detector sidecar is down or times out, do not forward the message to Gemini.
- **Rehydration tool:** do it on our side, after the Gemini response, only for display. Never send real values back into a Gemini turn.

## 3. Recommended layered approach

```
user text
  -> L0 normalise (NFC, digit mapping, compact view, offset map)                   Go, <1 ms
  -> L1 regex + validators + context words + gazetteers                            Go, <1 ms
        NIC (structure, DOY 1-366/501-866, old<->new link), phone (libphonenumber),
        passport/TIN/bank/exam/vehicle (context-gated), dates/DOB, email, card (Luhn)
  -> L2 XLM-R token classifier (PERSON, ADDRESS/LOCATION, DOB, plus IDs as backup)  Go via hugot+ONNX, ~20-60 ms CPU
        start from mixcode_pii_detector_v3 or xlm-roberta-base;
        fine-tune on: multiNER (EN/TA/SI), our labelled GOVAI chats,
        plus synthetic Singlish/Tamil-English made with templates and offline Gemini
  -> L3 (optional, only when triggered) local Gemma 3 (4B/12B) "anything missed?"   sidecar, ~0.5-1.5 s GPU
  -> merge spans (union; longest span wins; prefer L1 type for IDs)
  -> replace with typed random tokens, store map per chat (encrypted, TTL)
  -> Gemini gets masked text only
```

How to tune it: aim for **recall over precision** (masking a non-PII word costs little; leaking an NIC costs a lot). Build a test set of a few hundred real-style messages per language and script (EN, SI script, Singlish, TA script, Tamil-English), with Sinhala and Tamil names and addresses. Gate releases on per-entity recall, with NIC and phone recall >= 99% and PERSON recall at a threshold you set.

What we skip:
- **Presidio:** it adds a Python service whose only real benefit over Go regex is a framework. Consider it only if the team wants its anonymizer operators or its image redactor.
- **DLP:** it gives no Sri Lanka coverage and sends data out. Consider it only as an extra layer for `PHONE_NUMBER`, `EMAIL_ADDRESS`, `CREDIT_CARD_NUMBER` and `IBAN_CODE`, and only if data leaving our infrastructure to Google is acceptable.

## 4. Uploaded documents (PDF, images)

Rule: **never send the original file to Gemini.** Gemini is multimodal and would read the PII from the pixels. Send only masked extracted text, or a redacted rendering that has been verified.

Pipeline:
1. **Classify the file.** For a PDF with a text layer, extract text **with coordinates** (MuPDF via `go-fitz` (cgo), or `pdftotext -bbox` / pdfium in a sidecar). For a scanned PDF or an image, rasterise at 300 dpi and OCR.
2. **OCR with word boxes, kept local:**
   - **Tesseract 5** (`sin`, `tam`, `eng` traineddata). Free and local, but weak on degraded Sinhala: CER **0.107** on real scans in one 2026 study.
   - **Surya** (open source) beat the others on Sinhala in a 2025 zero-shot study (synthetic data). A good local candidate; needs a GPU to be fast.
   - **Google Document AI** is much better on Sinhala (CER **0.021** on the same real-scan set), but the document **leaves our infra**. Use it only if the policy allows Google as a processor. (The 2026 arXiv source has an unusual ID; check it before quoting.)
3. **Run the same text pipeline (L0-L3)** on the OCR text and map each span back to word boxes.
4. **Document-specific detectors:** the passport **MRZ** (2 lines of `[A-Z0-9<]{44}`, ICAO check digits), barcodes and QR codes on ID cards (detect them with a barcode reader and black them out entirely), photos and signatures (face and signature detection, or black out known form regions for templates such as the NIC front and back, passport data page, birth certificate, and the GN certificate).
5. **Redact for real:** burn black boxes into the raster image. For PDFs, rebuild them from the redacted images, or apply true redaction that deletes the text objects. Never just draw a rectangle over the text.
6. **Verify:** re-OCR the redacted output and run L1 again. If anything is still found, reject the file.
7. Send Gemini the **masked text** (plus, if needed, the verified redacted image). Store the original encrypted, apart from the chat, with a short TTL.

Google DLP `image:redact` does OCR and box redaction in one call, but: no Sri Lanka infoTypes, Sinhala/Tamil OCR quality is not documented, it supports **JPEG/PNG/BMP only (no PDF)**, and the image leaves our infra. Presidio's image redactor uses Tesseract, so it has the same Sinhala weakness.

## 5. Open questions to settle

1. The official NIC check-digit weights (ask DRP, or derive and test against a set of known-valid NICs before enforcing).
2. The current official formats of passport, TIN and exam index numbers (Immigration, IRD, DoE).
3. Is a Google processor (DLP or Document AI) acceptable for uploads under PDPA No. 9 of 2022 (amended by Act No. 22 of 2025) and the public-sector guidance? This decides local OCR versus Document AI.
4. GPU budget: it decides whether L3 (Gemma) and Surya OCR are realistic, or whether we stay CPU-only (L0-L2 plus Tesseract).

## Sources

- Google SDP infoTypes reference (no `SRI_LANKA_*`): https://docs.cloud.google.com/sensitive-data-protection/docs/infotypes-reference
- Google SDP pricing: https://cloud.google.com/sensitive-data-protection/pricing
- Google SDP image redaction: https://docs.cloud.google.com/sensitive-data-protection/docs/concepts-image-redaction
- Vertex AI zero data retention: https://docs.cloud.google.com/vertex-ai/generative-ai/docs/data-governance
- Vertex abuse monitoring: https://cloud.google.com/vertex-ai/generative-ai/docs/learn/abuse-monitoring
- NIC structure: https://en.wikipedia.org/wiki/National_identity_card_(Sri_Lanka) ; DRP FAQ https://drp.gov.lk/en/faq.php
- stdnum lk/nic (no checksum check): https://cdn.jsdelivr.net/npm/stdnum@1.11.13/src/lk/nic.ts
- Sri Lankan data patterns (community): https://opendlp-lk.github.io/resources/patterns.html
- Vehicle plates: https://en.wikipedia.org/wiki/Vehicle_registration_plates_of_Sri_Lanka ; province letters dropped https://www.sundayobserver.lk/2024/05/05/news-features/22447/why-the-province-is-being-dropped-from-number-plates
- TIN structure (third party): https://meta.cdq.com/DataModel:CDQ/Business_Partner/Identifier/LK_TIN
- Passport: https://en.wikipedia.org/wiki/Sri_Lankan_passport
- Presidio design and Docker: https://microsoft.github.io/presidio/design ; unofficial Go client https://awesome.ecosyste.ms/projects/github.com%2Fcoderunrepeat%2Fpresidio-go-client
- EN/TA/SI NER corpus with XLM-R: https://arxiv.org/abs/2412.02056
- HansardNER (Sinhala): https://neurips.cc/virtual/2026/162730
- Sinhala-English code-mixed PII detector: https://huggingface.co/Ramosh99/mixcode_pii_detector_v3
- Sri Lankan Tamil NER: https://huggingface.co/exentai/SriLankan_Tamil_NER
- GLiNER PII derivatives: https://huggingface.co/lBroth/nullpii ; GLiNER2-PII https://arxiv.org/pdf/2605.09973
- Hybrid multilingual PII (regex + LLM beats NER or LLM alone): https://arxiv.org/html/2510.07551v1
- RedactionBench: https://jolfss.github.io/papers/redactionbench/
- Gemma 3 model card: https://ai.google.dev/gemma/docs/core/model_card_3
- hugot (Go transformers pipelines): https://github.com/knights-analytics/hugot
- Sinhala/Tamil OCR: https://arxiv.org/abs/2507.18264 ; https://arxiv.org/pdf/2606.29378
- PDPA amendment Act No. 22 of 2025: https://dpa.gov.lk/acts/22-2025_E_251104_201549.pdf
