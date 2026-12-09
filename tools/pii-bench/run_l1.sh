#!/bin/sh
# Run the existing Go layer-1 masker over the test set. Usage: tools/pii-bench/run_l1.sh
set -e
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
cp "$ROOT/tools/pii-bench/l1/l1_dump_test.go.txt" "$ROOT/backend/internal/masking/zz_l1_dump_test.go"
trap 'rm -f "$ROOT/backend/internal/masking/zz_l1_dump_test.go"' EXIT
mkdir -p "$ROOT/tools/pii-bench/preds"
(cd "$ROOT/backend" && PII_BENCH_IN="$ROOT/tools/pii-bench/data/test.jsonl" PII_BENCH_OUT="$ROOT/tools/pii-bench/preds/go-layer1__rules.jsonl" go test ./internal/masking -run TestL1Dump -count=1)
