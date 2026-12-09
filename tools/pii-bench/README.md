# pii-bench

Benchmark scripts for local PII detection (research note `work/govai-poc/research/25-local-pii-benchmark.md`). Python in a container, plus a Go test harness that is copied into the masking package only while it runs. Nothing here is part of the app.

All data is synthetic. See the note for how to run it (`docker build -t pii-bench .`, `python3 gen_data.py`, `./run_all.sh`). Results: `results/tables.md`, raw predictions: `preds/`.
