# 25 - Local PII model benchmark (EN / SI / TA / Singlish / Tamil-English)

Date: 2026-12-10. We measured everything below ourselves, on a synthetic test set, on CPU. Scripts and raw predictions are in `tools/pii-bench/`. This follows [04-pii-detection-options.md](04-pii-detection-options.md), which only estimated these numbers.

Decision from Suhas: layer 2 must start with a binary "does this message contain sensitive information?" classifier, and raw text must not go to an LLM for detection. This note benchmarks that design and the options for the extractor behind it.

## Answer

- **Gate: train our own.** No off-the-shelf binary model works for us. PuxAI flags every message in every language (precision 50.0%), and the multilingual e5 detector from agentlans misses 13% to 27% of sensitive messages. A fine-tuned `xlm-roberta-base` binary classifier, trained on 6,300 synthetic messages, scored **100% recall (150 of 150) and 93.8% precision** on held-out messages with unseen templates, at **5 ms p50 / 7 ms p95** as int8 ONNX.
- **Extractor: `Ramosh99/mixcode_pii_detector_v3` (MIT, XLM-R base, 22 labels).** It covered 99.0% of sensitive spans in fp32 and 95.3% to 96.6% in int8, including PERSON 98.7% (fp32) and ADDRESS 96.7%. Its weakness is precision: it flags 115 of 150 clean messages, mostly dates, ticket numbers and `2025(2026)`. Behind the gate, span precision rises from 65% to 92% to 95%.
- **Tamil model on top: not worth it.** The Tamil NER models (`exentai`, IndicNER) cover only PERSON and LOC and found 15% to 17% of spans. Routing Tamil-script messages to `exentai` as well added 1.7 points of span recall in int8 and nothing in fp32.
- **Keep the Go rules, ungated.** They cost under 1 ms, and they fix types: `L1 + Ramosh` raises type-correct recall from 72% to 94%. They cannot be the gate (82% binary recall), but as a union with the model they close the last gaps. This is optional per the brief, but we recommend it.
- **Run it as a sidecar, not in-process.** The backend builds with `CGO_ENABLED=0` on Alpine. `hugot` with ONNX Runtime needs cgo and a glibc `libonnxruntime`, and its pure-Go backend is documented as meant for small models.
- **Expected latency:** gate 5 / 7 ms plus extractor 7 / 10 ms (p50 / p95, int8, 4 vCPU Apple-silicon VM), so about 12 / 17 ms for a flagged message, plus HTTP. About 1.5 GB RSS per model process.
- **Target check (NIC and phone recall at least 99%):** 100% for NIC (39 of 39) and phone (33 of 33) with layer 1 alone, and still 100% with a model added. Passport, bank account and vehicle number were also 100% with the Go rules. That is real but weak evidence: 39 and 33 samples cannot demonstrate 99%. See [limits](#limits).

## Test and training data

Everything is synthetic. No real person's data was used. The generator (`tools/pii-bench/gen_data.py`) fills templates with Sri Lankan name, street and town lists in each script, and every file is marked `"synthetic": true`.

| | Test set | Training set |
|---|---|---|
| Messages | 300, 60 per language | 7,000, 700 positive and 700 negative per language |
| Templates | 10 positive and 10 negative per language, written by hand | 24 positive and 20 negative per language, written by a separate agent |
| Names, streets, towns | even indices of each list | odd indices |
| Used for | all numbers below | the own gate models only (10% held out as dev) |

Languages: English, Sinhala script, Tamil script, Singlish (romanised Sinhala mixed with English), Tamil-English (Tamil script mixed with English words). Half of the messages (150) hold 297 labelled items: PERSON 75, NIC 39, PHONE 33, ADDRESS 30, EXAM 30, DOB 30, PASSPORT 15, BANK 15, TIN 15, VEHICLE 15. The other half have none, including dates (`15 March 2026`), prices (`Rs. 12,500.00`), ticket numbers (`TKT-48213`, `#482137`), reference numbers, clock times, a bare town name, `2025(2026)` and the hotline `1919`.

## Candidates and licences

| Model | Licence | Params | Used as |
|---|---|---|---|
| `Ramosh99/mixcode_pii_detector_v3` | MIT | 277M | extractor, 22 labels |
| `exentai/SriLankan_Tamil_NER` | MIT | not checked | extractor, PER / LOC |
| `ai4bharat/IndicNER` | MIT upstream, but gated; tested the ungated mirror `livinNector/IndicNER`, which has no licence tag | not checked | extractor, PER / LOC |
| `urchade/gliner_multi_pii-v1` | Apache-2.0 | not checked | zero-shot extractor |
| `lBroth/nullpii` (ONNX export of the same family) | Apache-2.0 | not checked | zero-shot extractor |
| `fastino/gliner2-privacy-filter-PII-multi` | Apache-2.0 | 307M | zero-shot extractor |
| `knowledgator/gliner-pii-base-v1.0` | Apache-2.0 | not checked | zero-shot extractor |
| `Negative-Star-Innovators/MiniLM-L6-finetuned-pii-detection` | MIT | not checked | extractor, 55 labels |
| `PuxAI/PII-Binary-Filter` | Apache-2.0 | 142M (Hard variants) | binary |
| `PuxAI/PII-Binary-Filter-Hard-gretel-pii-ready` and `-Extreme-Recall-Fix` | MIT | 142M | binary |
| `agentlans/multilingual-e5-small-pii-detector` | Apache-2.0 | 118M | binary |
| `iiiorg/piiranha-v1-detect-personal-information` | **CC BY-NC-ND 4.0** | 278M | reference only, not usable in production |
| Our `xlm-roberta-base` fine-tune | MIT base, our data | 278M | binary gate |
| Our `multilingual-e5-small` fine-tune | MIT base | 118M | binary gate |
| Our `LaBSE` embeddings and logistic regression | Apache-2.0 | 471M | binary gate |

Two details: the repo id for piiranha changed (the short id now returns an auth error), and `ai4bharat/IndicNER` needs a Hugging Face login, so we could not fetch it without a token.

## How we measured

- **Binary recall and precision:** a message counts as flagged if the model returns any span of a PII-like type (or a score at or above the threshold, for binary models). Labels such as ORG, TIME, DESIGNATION and GENDER are ignored. DATE is counted as PII, because DOB is one of our types.
- **Span recall:** a gold span counts as found if predicted spans cover at least 80% of its characters, whatever their type. A leak is any uncovered part of a value, so overlap is the right test for masking. "Type must match" recall is reported once.
- **Span precision:** the share of predicted spans that overlap a gold span. Every span on a clean message is a false positive.
- **Latency:** one message at a time, 4 threads, after 5 warm-up calls. Each message was timed in 3 passes and the fastest pass is kept, because the host was shared and busy (load average about 9; a first single-pass fp32 run of Ramosh gave 262 ms p50, three times the 27 ms measured later). Even so, treat latency as accurate to about 2x. RSS is the process resident size after the run.
- **Hardware:** Docker on Apple silicon (arm64, 4 vCPU, 10 GB), PyTorch 2.5.1 CPU, ONNX Runtime 1.20.1. int8 means dynamic quantisation through `optimum`. Production x86 numbers will differ; `tools/pii-bench/dock.sh` re-runs everything on any host.
- **Own gate thresholds:** the dev split of our training data is saturated (100% accuracy), so a threshold tuned on it is meaningless (it came out at 0.99 to 0.9999). We used a recall-first threshold of **0.05** and checked it on the held-out test set. A real threshold needs a dev set of unseen templates or real-style chats.

## Results

### Extractors, by language

Each cell is **binary recall / span recall / span precision**, in percent. Binary recall treats a message as flagged if the model returns any span.

| Model | en | si | ta | singlish | tanglish | all | p50 / p95 ms | RSS MB |
|---|---|---|---|---|---|---|---|---|
| Go layer 1 rules | 90.0 / 57.1 / 100 | 80.0 / 47.4 / 100 | 80.0 / 50.0 / 100 | 70.0 / 42.1 / 100 | 90.0 / 55.0 / 100 | 82.0 / 50.5 / 100 | <1 / <1 | n/a |
| Ramosh XLM-R fp32 | 100 / 98.4 / 62.0 | 100 / 98.2 / 66.7 | 100 / 98.3 / 67.4 | 100 / 100 / 56.1 | 100 / 100 / 74.5 | **100 / 99.0 / 65.1** | 27 / 42 | 1090 |
| Ramosh XLM-R int8, per-channel | 100 / 98.4 / 63.9 | 100 / 96.5 / 64.8 | 100 / 91.7 / 67.6 | 100 / 100 / 63.8 | 100 / 96.7 / 69.2 | 100 / 96.6 / 65.8 | 7 / 9 | 1536 |
| Ramosh XLM-R int8 | 100 / 98.4 / 62.6 | 100 / 94.7 / 68.0 | 100 / 90.0 / 69.1 | 100 / 98.2 / 61.2 | 100 / 95.0 / 71.3 | 100 / 95.3 / 66.4 | 7 / 10 | 1539 |
| GLiNER2 fastino PII-multi fp32 | 100 / 96.8 / 96.9 | 96.7 / 78.9 / 100 | 100 / 81.7 / 96.3 | 100 / 84.2 / 94.5 | 100 / 90.0 / 96.6 | 99.3 / 86.5 / 96.8 | 104 / 125 | 1744 |
| GLiNER multi-pii-v1 fp32 | 100 / 100 / 98.4 | 86.7 / 52.6 / 82.9 | 73.3 / 31.7 / 89.3 | 100 / 89.5 / 88.5 | 93.3 / 78.3 / 96.4 | 90.7 / 70.7 / 92.0 | 121 / 167 | 1866 |
| GLiNER knowledgator int8 | 93.3 / 92.1 / 92.2 | 46.7 / 26.3 / 84.2 | 36.7 / 20.0 / 66.7 | 96.7 / 80.7 / 50.5 | 73.3 / 61.7 / 92.7 | 69.3 / 56.6 / 73.0 | 18 / 33 | 814 |
| GLiNER nullpii int8 | 100 / 98.4 / 75.6 | 60.0 / 29.8 / 47.6 | 70.0 / 40.0 / 57.1 | 93.3 / 75.4 / 65.7 | 96.7 / 73.3 / 71.4 | 84.0 / 64.0 / 65.9 | 60 / 102 | 2276 |
| exentai Tamil NER fp32 | 60.0 / 20.6 / 79.4 | 3.3 / 0 / 100 | 53.3 / 20.0 / 95.8 | 60.0 / 22.8 / 43.8 | 36.7 / 11.7 / 100 | 42.7 / 15.2 / 69.4 | 28 / 39 | 829 |
| IndicNER mirror fp32 | 60.0 / 22.2 / 81.5 | 16.7 / 0 / 70.6 | 56.7 / 21.7 / 78.4 | 83.3 / 22.8 / 31.1 | 60.0 / 15.0 / 73.1 | 55.3 / 16.5 / 60.1 | 25 / 34 | 830 |
| MiniLM-L6 PII fp32 | 93.3 / 69.8 / 61.5 | 70.0 / 24.6 / 45.2 | 56.7 / 16.7 / 39.7 | 100 / 57.9 / 25.9 | 76.7 / 41.7 / 48.4 | 79.3 / 42.4 / 38.9 | 4 / 5 | 497 |
| piiranha fp32 (reference, NC licence) | 100 / 65.1 / 93.4 | 90.0 / 52.6 / 91.7 | 100 / 53.3 / 93.4 | 90.0 / 59.6 / 77.6 | 100 / 60.0 / 98.4 | 96.0 / 58.2 / 90.1 | 69 / 107 | 1051 |

Two models look better here than they are. Ramosh's 100% binary recall comes from flagging almost everything (binary precision 56.6%). GLiNER2 fastino has the best precision of any extractor, but it finds only 23.3% of addresses.

### Span recall by entity type (all languages, %)

| System | PERSON | ADDRESS | DOB | NIC | PHONE | PASSPORT | TIN | BANK | EXAM | VEHICLE |
|---|---|---|---|---|---|---|---|---|---|---|
| Go layer 1 | 0 | 0 | 0 | 100 | 100 | 100 | 40 | 100 | 90 | 100 |
| Ramosh fp32 | 98.7 | 96.7 | 100 | 100 | 100 | 100 | 100 | 100 | 100 | 93.3 |
| Ramosh int8, per-channel | 90.7 | 96.7 | 100 | 100 | 100 | 100 | 100 | 100 | 96.7 | 93.3 |
| GLiNER2 fastino | 92.0 | 23.3 | 100 | 94.9 | 100 | 80.0 | 100 | 100 | 86.7 | 86.7 |
| GLiNER multi-pii | 56.0 | 33.3 | 80.0 | 69.2 | 100 | 80.0 | 93.3 | 93.3 | 80.0 | 66.7 |
| exentai Tamil | 60.0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| L1 + Ramosh fp32 | 98.7 | 96.7 | 100 | 100 | 100 | 100 | 100 | 100 | 100 | 100 |
| L1 + Ramosh and exentai (Tamil script), int8 | 93.3 | 96.7 | 100 | 100 | 100 | 100 | 100 | 100 | 100 | 100 |

Go layer 1 has no PERSON, ADDRESS or DOB rules, as expected. Its misses on TIN and exam index are all one pattern: the context word is followed by another word before the number (`TIN අංකය 753069288`, `TIN எண் 498009313`, `Index number eka 4342456`), and the rule only allows `number` or `no`. That is a layer 1 gap worth a ticket, and the gate-first design would not have caught it.

### Binary gates, by language

Each cell is **recall / precision** in percent. "Own" models were trained on `data/train.jsonl`; the test set was never read in training.

| Model | mode, threshold | en | si | ta | singlish | tanglish | all | p50 / p95 ms |
|---|---|---|---|---|---|---|---|---|
| PuxAI PII-Binary-Filter | int8 @0.5 | 100 / 50 | 100 / 50 | 100 / 50 | 100 / 50 | 100 / 50 | 100 / 50 | 3 / 5 |
| PuxAI Binary-Filter-Hard | int8 @0.5 | 100 / 50 | 100 / 50 | 100 / 50 | 100 / 50 | 100 / 50 | 100 / 50 | 7 / 10 |
| PuxAI Extreme-Recall-Fix | int8 @0.05 | 76.7 / 50 | 100 / 50 | 100 / 50.8 | 96.7 / 53.7 | 80.0 / 49.0 | 90.7 / 50.7 | 8 / 21 |
| agentlans multilingual-e5-small | fp32 @0.5 | 96.7 / 96.7 | 90.0 / 96.4 | 90.0 / 87.1 | 76.7 / 79.3 | 80.0 / 96.0 | 86.7 / 90.9 | 8 / 9 |
| Own e5-small | int8 @0.5 | 100 / 100 | 100 / 96.8 | 96.7 / 85.3 | 100 / 96.8 | 90.0 / 96.4 | 97.3 / 94.8 | 2 / 3 |
| Own e5-small | int8 @0.05 | 100 / 100 | 100 / 96.8 | 100 / 85.7 | 100 / 93.8 | 90.0 / 96.4 | 98.0 / 94.2 | 2 / 3 |
| Own LaBSE + logistic | fp32 @0.5 | 100 / 93.8 | 100 / 90.9 | 100 / 83.3 | 96.7 / 80.6 | 93.3 / 84.8 | 98.0 / 86.5 | 26 / 32 |
| **Own XLM-R base** | **int8 @0.05** | 100 / 100 | 100 / 90.9 | 100 / 85.7 | 100 / 93.8 | 100 / 100 | **100 / 93.8** | **5 / 7** |
| Own XLM-R base | fp32 @0.5 | 100 / 100 | 100 / 88.2 | 100 / 76.9 | 100 / 93.8 | 100 / 100 | 100 / 90.9 | 27 / 40 |

The PuxAI binary filters flag every message in every language, English included, so recall of 100% means nothing. The "recall at 99% (oracle)" sweep on the test set gave precision of 95.5% for our XLM-R int8 and 92.5% for our e5-small int8, against 49.8% to 50.9% for every PuxAI variant. Tamil script is the weakest language for our gate's precision (85.7%); we did not look into why.

### Combined pipelines

Each cell is **span recall / span precision**.

| System | en | si | ta | singlish | tanglish | all | p95 ms |
|---|---|---|---|---|---|---|---|
| L1 + Ramosh fp32 | 100 / 71.5 | 98.2 / 74.0 | 98.3 / 75.2 | 100 / 64.1 | 100 / 80.9 | 99.3 / 73.1 | 42 |
| L1 + Ramosh int8 | 100 / 72.0 | 94.7 / 75.0 | 91.7 / 76.4 | 98.2 / 68.9 | 96.7 / 78.4 | 96.3 / 74.2 | 10 |
| L1 + GLiNER2 fastino | 96.8 / 98.0 | 87.7 / 100 | 90.0 / 97.6 | 86.0 / 96.2 | 90.0 / 97.8 | 90.2 / 97.9 | 125 |
| Ensemble: Ramosh + exentai on Tamil script, fp32 | 98.4 / 62.0 | 98.2 / 66.7 | 98.3 / 73.1 | 100 / 56.1 | 100 / 79.0 | 99.0 / 67.8 | 80 |
| Ensemble: Ramosh + exentai on Tamil script, int8 | 98.4 / 62.6 | 94.7 / 68.0 | 96.7 / 73.8 | 98.2 / 61.2 | 96.7 / 76.2 | 97.0 / 68.9 | 20 |
| L1 + ensemble, int8 | 100 / 72.0 | 94.7 / 75.0 | 98.3 / 78.9 | 98.2 / 68.9 | 98.3 / 81.3 | 98.0 / 75.6 | 20 |

The ensemble routes a message to `exentai` when it contains Tamil script (U+0B80 to U+0BFF) and unions the spans. Ramosh already handled Tamil script well (98.3% fp32), so the ensemble mostly recovers int8 quantisation loss (PERSON 86.7% to 93.3%) and nothing else.

### Gate, then extractor

The gate is our XLM-R int8 at threshold 0.05. Only flagged messages reach the extractor, so a clean message cannot produce an extractor false positive. "Gate-missed" counts sensitive items in messages the gate did not flag.

| Pipeline (int8 unless noted) | Clean flagged (of 150) | Gate-missed items | Leaked items (of 297) | Span precision | PERSON recall | p95 ms |
|---|---|---|---|---|---|---|
| Gate, then Ramosh | 10 | 0 | 14 | 94.9 | 86.7 | 17 |
| Gate, then Ramosh + exentai | 10 | 0 | 9 | 95.4 | 93.3 | 27 |
| Gate, then Ramosh + exentai, plus ungated L1 | 10 | 0 | 6 | 96.7 | 93.3 | 27 |
| Gate, then Ramosh, fp32 | 16 | 0 | 3 | 91.6 | 98.7 | 82 |
| Gate, then Ramosh + ungated L1, fp32 | 16 | 0 | 2 | 94.6 | 98.7 | 82 |
| Own e5-small gate, then Ramosh + exentai | 9 | 6 | 15 | 96.4 | 93.3 | 23 |

Per language, the best int8 pipeline (gate, Ramosh + exentai, ungated L1) leaked 0 of 63 items in English, 3 of 57 in Sinhala, 1 of 60 in Tamil, 1 of 57 in Singlish and 1 of 60 in Tamil-English, none of them at the gate. The e5-small gate let through 6 Tamil-English items, which is why we recommend XLM-R for the gate even though it is 3 ms slower.

## Findings

1. **The gate earns its place, but only because the extractor is imprecise.** Ramosh alone flags 115 of 150 clean messages and wrongly tags 50 ticket numbers as NIC, 23 `2025(2026) O/L` strings as PASSWORD, and 68 plain dates as DATE. Masking `2025(2026)` would also break the rule that year labels are copied exactly. A recall-tuned gate in front removes most of this: span precision goes from 65.1% to 91.6% to 96.7%, at no recall cost on this test. If Ramosh were fine-tuned with hard negatives, a separate gate would add little. We build the gate anyway because Suhas decided it, and because it is cheap (5 ms).
2. **A gate cannot be the only protection.** At threshold 0.05 our gate missed nothing on 150 positives, but that is a synthetic set whose templates resemble the training templates. The e5-small gate, same recipe, missed 6 items. Layer 1 regex costs under 1 ms, so we recommend running it on every message regardless of the gate, and failing closed if the sidecar is down. As note 04 says, a gate's false negatives become leaks.
3. **int8 costs PERSON recall.** Dynamic int8 took Ramosh from 98.7% to 86.7% PERSON (90.7% with per-channel weights), and span recall from 99.0% to 95.3% (96.6%). The gate loses nothing at int8. The extractor is the place to spend CPU: fp32 PyTorch was 27 / 42 ms here, which is still cheap for a chat message. We could not get a clean ONNX fp32 number (53 / 91 ms, but the same architecture ran at 15 / 21 ms for our gate, so noise dominated).
4. **Zero-shot GLiNER models are English models.** GLiNER multi-pii recalls 100% of English spans and 31.7% of Tamil spans. `fastino/gliner2` is much better (81.7% Tamil, 96.8% English) and has the best precision of the extractors, but it covers only 23.3% of ADDRESS and 80% of PASSPORT, so it would need fine-tuning or a union with Ramosh. 
5. **Tamil NER models are not extractors for this job.** They do PER and LOC only, so they miss every number. On Tamil-script messages they found PERSON in 60% to 65% of cases, well below Ramosh's 98%.
6. **Layer 1 is right on formats and silent on everything else.** NIC, phone, passport, bank account and vehicle number were 100%, TIN 40%, exam index 90%. It never produced a false positive on the 150 clean messages, including ticket numbers and prices.
7. **Ramosh's types are wrong often even when its spans are right.** Type-correct recall is 72.4%, against 99.0% for coverage. Merging with layer 1 and preferring its type for IDs lifts type-correct recall to 93.9%. Typed placeholders (`[NIC_1]`) need this.

## Recommendation

**Pipeline**

```
text -> L0 normalise
     -> L1 Go rules (every message, ungated)                          <1 ms
     -> gate: XLM-R binary classifier, threshold 0.05, int8 ONNX       5 / 7 ms
        gate says no  -> send L1-masked text on
        gate says yes -> extractor: Ramosh XLM-R (fp32, or int8 per-channel)
                           (+ Tamil NER on Tamil script: optional, small gain)
     -> union spans, L1 type wins for IDs, typed random placeholders
     -> fail closed if the sidecar is down or times out
```

- **Gate:** an `xlm-roberta-base` binary head, fine-tuned by us. It reached 100% recall on 150 positives with 93.8% precision. Do not use any PuxAI model, and do not use agentlans' e5 detector (86.7% recall). Choose the threshold on a dev set of unseen templates or real-style chats and keep it low. 0.05 leaves a wide margin on this set because our scores are close to 0 or 1; that will not hold on real chats.
- **Extractor:** Ramosh `mixcode_pii_detector_v3`. Run fp32 if PERSON recall matters more than 20 ms, which our target says it does. int8 per-channel is the fallback (PERSON 90.7%, 7 / 9 ms). Treat fp32 as the default.
- **Skip:** the Tamil NER models, GLiNER multi-pii, nullpii, knowledgator, MiniLM and PuxAI. Keep `fastino/gliner2-privacy-filter-PII-multi` in mind as a second opinion after fine-tuning, not as a base.
- **Running it from Go:** a **sidecar**, a small Python container (`onnxruntime`, the two ONNX models, a `/detect` endpoint on the compose network). `knights-analytics/hugot` (Apache-2.0, v0.9.0, has text-classification and token-classification pipelines) would give an in-process path, but its ONNX Runtime backend needs cgo plus a glibc `libonnxruntime`, and our backend builds `CGO_ENABLED=0` on Alpine. Its pure-Go backend is described as aimed at small models such as MiniLM, not 278M-parameter XLM-R. We did not test hugot. Revisit it if the team accepts a cgo build on a Debian base; the benefit is one fewer container and about 1 ms less per call.
- **Latency budget:** gate 5 / 7 ms plus extractor 27 / 42 ms (fp32) is about 32 / 49 ms for a flagged message, or about 12 / 17 ms with int8 on both. Add 2 to 5 ms for the local HTTP call. These are Apple-silicon numbers; allow 1.5x to 3x on typical x86 vCPUs and re-run `tools/pii-bench` on the target host.
- **Memory:** about 1 GB RSS per fp32 model process and 1.5 GB per int8 one, mostly the 250k-token embedding table and ONNX Runtime arenas. Two XLM-R models fit in about 3 GB. If RAM matters, give one XLM-R encoder two heads (a pooled binary head for the gate and a token head for spans) and load it once.

### Fine-tuning data that would close the gaps

What failed in this benchmark, and what fixes each:

| Gap | Data to add |
|---|---|
| Extractor false positives on dates, tickets, `2025(2026)`, prices | A few thousand **hard negatives** per language: dates, price strings, ticket and reference numbers, year labels, hotline numbers, bare town names. Label them O. |
| PERSON misses after int8, and Tamil / Singlish names | Name lists for Sinhala and Tamil first names and surnames **in each script and in several romanisations** (Nimal, Nimaal; Sivarasa, Sivarasah), honorifics (Mr, Dr, මහත්මයා, அவர்கள்), initials (`K. Perera`), mixed-script names. |
| ADDRESS (zero-shot models) and short addresses | Addresses built from real DS / GN division, village and post-office names, with `c/o`, `Lane`, `Mawatha`, `Veediya`, postcodes, and addresses split across two messages. |
| Singlish spelling | The same sentence in 3 to 5 romanisation styles; WhatsApp-style typos and missing vowels. |
| Format coverage | NIC and phone with Sinhala or Tamil digits, spaces and dots, `+94`, spoken digits; TIN and exam index after filler words like `eka`, `අංකය`, `எண்`. |
| Realism | **Consented, de-identified GOVAI pilot chats**, labelled by two people, plus Gemini-generated paraphrases made offline from synthetic seeds only. Never raw citizen text. |

For a recall claim you can defend, build a test set with at least 300 positives per critical type (NIC, phone, PERSON): zero misses on 300 gives a 95% upper bound of about 1% on the miss rate. Ours has 39 NICs and 33 phone numbers, so we cannot claim 99% yet.

## Limits

- **Synthetic, one author.** The test and training templates are different but come from the same generator and similar phrasing. Real chats will be messier, so recall will drop. Ramosh's authors trained on an unpublished dataset that may resemble ours, so its numbers are probably flattered too.
- **Small test set.** 150 positive messages and 297 items; one miss moves recall by 0.7 points.
- **Digits only in ASCII.** We did not test Sinhala or Tamil digits, spoken numbers, or typos inside IDs.
- **No Gemini row.** We did not send any text to an LLM, so the masking layer 2 from T11 is not on this table.
- **Latency** is on Apple silicon with shared load; see above.
- **Gate threshold** was not tuned on an independent dev set. See "How we measured".
- **Models without licence clarity:** `livinNector/IndicNER` has no licence tag (the upstream `ai4bharat/IndicNER` is MIT and gated). We would not ship it. It does not matter, since we recommend skipping it.

## Reproduce

```sh
cd tools/pii-bench
docker build -t pii-bench .
python3 gen_data.py --out data       # writes data/test.jsonl and data/train.jsonl
./run_l1.sh                          # Go layer 1 over the test set (copies a test file into the masking package, removes it after)
./run_all.sh                         # every model, serial; trains the own gates
./run_latency.sh                     # 3-pass latency
python3 make_systems.py && python3 evalbench.py && python3 make_report.py > results/tables.md
```

`results/tables.md` has every row, including per-language span precision and the full pipeline table. `preds/` has the raw predictions of every model.

## Sources

- Hugging Face model cards for each model above (licences and parameter counts were read from the Hub API on 2026-12-10).
- hugot README and releases: https://github.com/knights-analytics/hugot
- [04-pii-detection-options.md](04-pii-detection-options.md) and `backend/internal/masking/rules.go` for layer 1.
