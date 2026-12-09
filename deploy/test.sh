#!/bin/sh
# Dry-runs the deploy scripts against a fake project and checks the plan. Needs no GCP access.
set -eu
dir=$(cd "$(dirname "$0")" && pwd)
export GCP_PROJECT=demo-project DRY_RUN=1 DEPLOY_CONFIG=/nonexistent IMAGE_TAG=t1
export PATH="$dir/fakebin:$PATH"
fail() { echo "FAIL: $1" >&2; exit 1; }

deploy=$(sh "$dir/deploy.sh")
setup=$(sh "$dir/setup.sh")

for want in \
  "gcloud builds submit" \
  "asia-south1-docker.pkg.dev/demo-project/govai/backend:t1" \
  "gcloud run deploy govai-backend" "gcloud run deploy govai-frontend" "gcloud run deploy govai-browser-worker" \
  "--add-cloudsql-instances demo-project:asia-south1:govai-pg" \
  "DATABASE_URL=govai-database-url:latest,VAULT_KEY=govai-vault-key:latest,GOOGLE_API_KEY=govai-gemini-key:latest" \
  "PUBLIC_ORIGIN=https://govai-frontend-example.asia-south1.run.app" "DISABLE_MCP_HTTP=1" \
  "--no-allow-unauthenticated" \
  "asia-south1-docker.pkg.dev/demo-project/govai/pii-sidecar:t1" "PII_SIDECAR_URL=http://127.0.0.1:8090" \
  "--execution-environment gen2" "--container pii" "bucket=demo-project-govai-pii-models,readonly=true" "mount-path=/models"; do
  printf '%s' "$deploy" | grep -qF -- "$want" || fail "deploy plan lacks: $want"
done
for want in "--location asia-south1" "--database-version=POSTGRES_17" "gcloud secrets create govai-vault-key" "roles/secretmanager.secretAccessor" "--public-access-prevention" "gs://demo-project-govai-pii-models"; do
  printf '%s' "$setup" | grep -qF -- "$want" || fail "setup plan lacks: $want"
done

# A dry run must not leak or hold any secret value: the vault key is 44 base64 characters.
printf '%s\n%s' "$deploy" "$setup" | grep -Eq '[A-Za-z0-9+/]{43}=' && fail "a secret-looking value was printed"
printf '%s\n%s' "$deploy" "$setup" | grep -Eq 'password [0-9a-f]{20}' && fail "a password was printed"

env -u GCP_PROJECT sh "$dir/deploy.sh" >/dev/null 2>&1 && fail "ran without GCP_PROJECT"
echo "deploy dry-run ok"
