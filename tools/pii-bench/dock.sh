#!/bin/sh
# Run a command in the benchmark container. Usage: ./dock.sh python run_model.py ...
cd "$(dirname "$0")"
exec docker run --rm --cpus=4 --memory=10g -v "$PWD":/bench -v pii-bench-hf:/root/.cache/huggingface -v pii-bench-models:/models -v pii-bench-onnx:/tmp/onnx -e HF_HUB_DISABLE_TELEMETRY=1 pii-bench "$@"
