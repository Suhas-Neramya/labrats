#!/bin/sh
# Builds ./models (gitignored). Needs Docker and about 6 GB of disk, network for Hugging Face, and 20 to 40 minutes
# on 4 CPUs (the gate trains from scratch). FORCE=1 rebuilds; EXTRACTOR_PRECISION=int8 quantises the extractor.
set -eu
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
mkdir -p "$ROOT/models"
docker build -q -t govai-pii-models "$ROOT/tools/pii-models" >/dev/null
exec docker run --rm --cpus="${CPUS:-4}" --memory="${MEMORY:-10g}" \
  -v "$ROOT:/repo:ro" -v "$ROOT/models:/out" -v govai-pii-hf:/root/.cache/huggingface -v govai-pii-work:/work/tmp \
  -e FORCE="${FORCE:-}" -e EXTRACTOR_PRECISION="${EXTRACTOR_PRECISION:-fp32}" -e HF_HUB_DISABLE_TELEMETRY=1 \
  govai-pii-models python /repo/tools/pii-models/build.py
