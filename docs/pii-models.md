# Local PII models (masking layer 2)

Layer 1 is Go rules (`backend/internal/masking/rules.go`): NIC, phone, passport, exam index, vehicle, TIN and bank account. Layer 2 finds what rules cannot, mainly names, addresses and dates of birth, with two local models. **No text goes to an LLM for detection.** Evidence and the benchmark: [research note 25](../work/govai-poc/research/25-local-pii-benchmark.md).

```
text ─ layer 1 Go rules (every message, <1 ms) ───────────────┐
     └ gate: XLM-R binary classifier, int8 ONNX, ~5 ms        ├ union ─ placeholders ─ vault
         score < 0.05 → stop       score ≥ 0.05 ↓             │  (layer 1 type wins for IDs)
       extractor: Ramosh XLM-R, 22 labels, fp32 ONNX ─────────┘
```

- **Gate**: our `xlm-roberta-base` fine-tune on 7,000 synthetic messages (`tools/pii-bench/data/train.jsonl`, seed 1). Threshold 0.05 (`PII_GATE_THRESHOLD`) gave 100% recall (150 of 150) on held-out messages with unseen templates. That is synthetic, templated data: treat the recall as an upper bound and keep the threshold low.
- **Extractor**: [`Ramosh99/mixcode_pii_detector_v3`](https://huggingface.co/Ramosh99/mixcode_pii_detector_v3), MIT, XLM-R base, pinned to revision `f52d6609…` and checked against the sha256 of its weights. fp32, not int8: int8 cost PERSON recall (98.7% to 86.7% to 90.7%) and the target is zero leaks. `EXTRACTOR_PRECISION=int8 make pii-models` builds the faster int8 version.
- **Labels masked**: PERSON, ADDRESS, LOCATION, DATE (as date of birth), NIC, PHONE, BANK_ACCOUNT, CARD_NUMBER, EMAIL, PASSWORD, USERNAME. Organisations, designations, gender, times, links and the like are left alone. Year labels such as `2025(2026)` and existing placeholders are never masked.
- **Fail closed**: if the sidecar is unreachable, not ready, slower than `PII_TIMEOUT_MS` (default 8000), or answers something unreadable, `Mask` returns an error and the chat refuses the message with "Privacy check is unavailable". Without `PII_SIDECAR_URL` the server does not start unless `PII_MODELS=off`.

## Runtime: a Python/ONNX sidecar, not hugot

`pii-sidecar/` is a small container (`onnxruntime`, `tokenizers`, `numpy`; no torch) with an internal HTTP API: `GET /healthz`, `POST /gate`, `POST /extract`. The backend calls it through `masking.Sidecar`.

We did not use `knights-analytics/hugot` in the Go process. The backend builds with `CGO_ENABLED=0` on Alpine; hugot's ONNX Runtime backend needs cgo and a glibc `libonnxruntime` on every platform we ship (linux/amd64, linux/arm64, macOS dev), which would mean a Debian base image and a cgo toolchain in every build, and its pure-Go backend is aimed at small models, not a 278M-parameter encoder. A sidecar keeps the backend image unchanged, lets the models restart and scale on their own, and was the design the benchmark measured. The cost is one more container and about 1 to 3 ms of local HTTP.

The API has no authentication, so it must stay internal: no published port in compose, `127.0.0.1` inside the backend's Cloud Run instance. It never logs request text.

## Build the models

```sh
make pii-models            # writes ./models (gitignored); needs Docker; 20 to 40 minutes, about 6 GB of disk
FORCE=1 make pii-models    # rebuild
make test-pii-models       # real-model tests (loads ./models)
```

`tools/pii-models/build.py` downloads the extractor at the pinned revision, checks its hash, exports it to ONNX, trains the gate with `tools/pii-bench/train_binary.py` (fixed seed, pinned base revision, training data hash checked) and exports it to int8 ONNX. Pins are in `tools/pii-models/pins.json`. `./models/MANIFEST.json` lists the sha256 of every output. The Hugging Face weights are pinned by hash; the trained gate uses a fixed seed and pinned data and base revision (the build image pins torch, transformers, optimum and onnxruntime; its other Python dependencies float), so it should reproduce on the same platform, but floating-point differences between CPUs can change the weights slightly, so compare behaviour (`make test-pii-models`), not the gate's hash, across machines.

```
models/
  extractor/ model.onnx tokenizer.json meta.json
  gate/      model.onnx tokenizer.json meta.json
  MANIFEST.json
```

## Ship the models

Weights are not in git (no LFS here) or in the images. The `pii` container reads `/models`:

| Where | How |
| --- | --- |
| `make dev`, `docker compose up` | `./models` is bind-mounted read-only |
| Cloud Run | a read-only Cloud Storage volume; `make pii-models-upload`. See [deploy.md](deploy.md) |

Why not bake them into the image: 1.4 GB per layer pushed on every code change, and Cloud Build ignores git-ignored files in its upload.

## Settings

| Variable | Default | Meaning |
| --- | --- | --- |
| `PII_SIDECAR_URL` | none | Base URL of the sidecar. Required unless `PII_MODELS=off` |
| `PII_MODELS` | | `off` runs layer 1 only (names and addresses are not masked). Development only |
| `PII_TIMEOUT_MS` | 8000 | Per call; past it the message is refused |
| `PII_GATE_THRESHOLD` | 0.05 | Gate score that sends a text to the extractor |

Sidecar only: `PII_MODELS_DIR` (`/models`), `PII_THREADS`, `PII_CONCURRENCY` (2), `PII_MAX_TEXT_CHARS` (200000).

## Resources and latency

About 2.3 GiB resident for both models (give the container 4 GiB) and 2 vCPUs. Measured on a 4 vCPU Apple-silicon Docker VM with a busy host: in process, gate p50 10 ms and p95 21 ms, extractor p50 25 ms and p95 44 ms; end to end `Mask` over the 300 benchmark messages (layer 1, gate, extractor if flagged, HTTP) p50 33 ms and p95 63 ms. Expect 1.5x to 3x on typical x86 vCPUs. A clean message costs one gate call; a flagged one adds the extractor. Cached per message and chat, so history re-masked on every turn is free after the first.

## Tests

- Go, fake runtime: `backend/internal/masking/local_test.go` (merge, fail closed), `sidecar_test.go` (HTTP adapter against a stub server), `backend/internal/chat/masking_local_test.go` (the model request holds none of the labelled values from the benchmark set; every sidecar failure refuses the message).
- Real models: `pii-sidecar/test_server.py` (needs `./models`; skipped with a message otherwise) and `backend/internal/masking/sidecar_integration_test.go` (needs `PII_SIDECAR_URL`; skipped otherwise). `make test-pii-models` runs both against a sidecar started from `./models`. CI does not run them: the build takes 20 to 40 minutes and downloads 1.1 GB.
