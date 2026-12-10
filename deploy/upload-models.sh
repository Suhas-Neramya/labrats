#!/bin/sh
# Copies ./models (from make pii-models) to the models bucket that Cloud Run mounts. DRY_RUN=1 prints the command.
. "$(dirname "$0")/common.sh"
[ -f "$ROOT/models/MANIFEST.json" ] || { echo "run make pii-models first" >&2; exit 1; }
run gcloud storage rsync --recursive --delete-unmatched-destination-objects "$ROOT/models" "gs://$MODELS_BUCKET" --project "$GCP_PROJECT"
