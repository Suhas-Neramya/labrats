# 11: Masking layer 2: Gemini classifier and extractor

Owner: Akindu

**What to build:** An isolated, stateless Gemini Flash-Lite call first classifies whether a message holds sensitive data, then extracts names, addresses, dates of birth and anything layer 1 missed. Found values join the same placeholder store. Layer 2 errors fail closed.

**Blocked by:** 05

**Status:** done, superseded by [26](26-local-pii-pipeline.md) (2026-12-10): the Gemini call was replaced by local models

- [x] Chat-seam test with a scripted classifier: a name and address reach the main model only as placeholders
- [x] The classifier call carries no chat history
- [x] A classifier error refuses the message

Spec: [spec.md](../spec.md)
