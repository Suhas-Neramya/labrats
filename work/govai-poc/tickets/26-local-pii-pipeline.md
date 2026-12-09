# 26: Local PII pipeline replaces the Gemini layer 2

Owner: Suhas

**What to build:** Masking layer 2 runs local models: a binary gate (fine-tuned XLM-R, int8 ONNX) then an extractor (`Ramosh99/mixcode_pii_detector_v3`, ONNX) in an internal-only sidecar container. Their spans are unioned with layer 1's, layer 1's type winning for IDs, and found values join the same placeholder store. The Gemini layer 2 call and its configuration are removed. Layer 1 gaps found by the benchmark (TIN and exam-index context words) are fixed.

**Blocked by:** 11, [research note 25](../research/25-local-pii-benchmark.md)

**Status:** done

- [x] Chat-seam test over the benchmark set: the model request holds none of the labelled names, addresses, NICs or other values
- [x] Fail-closed test: sidecar unreachable, not ready or too slow refuses the message with "Privacy check is unavailable"
- [x] `make pii-models` builds both ONNX models into `./models` from pinned revisions
- [x] Layer 1 table tests in English, Sinhala and Tamil
