# PII detection options for Sri Lankan data

Type: research
Status: resolved

## Question

Which options can detect and extract Sri Lankan sensitive values: NIC (old and new formats), passport, exam index numbers, vehicle numbers, phone numbers, TIN, bank accounts, addresses and names, in English, Sinhala and Tamil? Compare regex and checksum rules, local NER models (Presidio, spaCy, small transformer models), and Google Cloud DLP or Sensitive Data Protection. Cover accuracy, latency, cost, and whether the data leaves our infrastructure.

## Answer

Findings: [research/04-pii-detection-options.md](../research/04-pii-detection-options.md).
- **Approach:** a layered detector we build ourselves, because nothing off the shelf covers Sri Lanka.
  - Layer 1: Go regex plus validation (NIC day-of-year rules, libphonenumber, context words).
  - Layer 2: a local XLM-R NER model run as ONNX inside Go, for names and addresses.
  - Layer 3 (optional): a local Gemma model as a second check.
- **Rejected:** Google Cloud DLP (no Sri Lanka types, and the data leaves our infrastructure), and a separate Gemini call (it defeats the purpose).
- **Placeholders:** random tokens or keyed hashes, never plain hashes.
- **Fail closed:** when the detector is down, the message is not sent.
- **Uploads:** local text extraction or OCR, real redaction, and only the masked text goes to Gemini.
- **Open questions:**
  - the NIC check-digit weights
  - official passport, TIN and exam index formats
  - GPU budget (decides the Gemma layer and Surya OCR)
