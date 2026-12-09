#!/bin/sh
# Runs the real-model tests against ./models: the sidecar's Python tests, then the Go integration test through the
# sidecar's HTTP API. Needs Docker.
set -eu
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
docker build -q -t govai-pii-sidecar "$ROOT/pii-sidecar" >/dev/null
docker run --rm -v "$ROOT/models:/models:ro" -v "$ROOT/tools/pii-bench/data:/data:ro" -v "$ROOT/pii-sidecar:/app:ro" \
  -e PII_MODELS_DIR=/models -e PII_BENCH_DATA=/data/test.jsonl -w /app govai-pii-sidecar python -m unittest -v
NET=govai-pii-test
docker network create "$NET" >/dev/null 2>&1 || true
docker rm -f govai-pii-test-sidecar >/dev/null 2>&1 || true
docker run -d --rm --name govai-pii-test-sidecar --network "$NET" -v "$ROOT/models:/models:ro" govai-pii-sidecar >/dev/null
trap 'docker rm -f govai-pii-test-sidecar >/dev/null 2>&1; docker network rm "$NET" >/dev/null 2>&1' EXIT
i=0
until docker exec govai-pii-test-sidecar python -c "import urllib.request as u; u.urlopen('http://127.0.0.1:8090/healthz', timeout=2)" >/dev/null 2>&1; do
  i=$((i + 1)); [ $i -gt 90 ] && { echo "sidecar did not become ready" >&2; docker logs govai-pii-test-sidecar >&2; exit 1; }
  sleep 2
done
docker run --rm --network "$NET" -v "$ROOT/backend:/src" -v "$ROOT/tools/pii-bench/data:/data:ro" -w /src \
  -e PII_SIDECAR_URL=http://govai-pii-test-sidecar:8090 -e PII_BENCH_DATA=/data/test.jsonl \
  golang:1.26.10-alpine go test ./internal/masking -run Integration -count=1 -v
