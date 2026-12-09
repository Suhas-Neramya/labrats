#!/bin/sh
# Build the images with Cloud Build and deploy to Cloud Run. See docs/deploy.md.
. "$(dirname "$0")/common.sh"

TAG=${IMAGE_TAG:-$(git -C "$ROOT" rev-parse --short HEAD)}
REGISTRY=$REGION-docker.pkg.dev/$GCP_PROJECT/$REPO
BACKEND=govai-backend
FRONTEND=govai-frontend
WORKER=govai-browser-worker

for svc in backend frontend browser-adapter; do
  run gcloud builds submit "$ROOT/$svc" --project "$GCP_PROJECT" --region "$REGION" --tag "$REGISTRY/$svc:$TAG"
done

SECRETS=DATABASE_URL=$SECRET_DB_URL:latest,VAULT_KEY=$SECRET_VAULT_KEY:latest
if [ "$DRY_RUN" = 1 ] || gcloud secrets describe "$SECRET_GEMINI_KEY" --project "$GCP_PROJECT" >/dev/null 2>&1; then
  SECRETS=$SECRETS,GOOGLE_API_KEY=$SECRET_GEMINI_KEY:latest
fi

url_of() {
  if [ "$DRY_RUN" = 1 ]; then echo "https://$1-example.$REGION.run.app"; return; fi
  gcloud run services describe "$1" --region "$REGION" --project "$GCP_PROJECT" --format 'value(status.url)'
}

# The backend is public. It serves only /api (cookies, owner checks, same-origin rule); /mcp is off.
run gcloud run deploy "$BACKEND" --project "$GCP_PROJECT" --region "$REGION" --image "$REGISTRY/backend:$TAG" \
  --service-account "$RUN_SA" --allow-unauthenticated --port 8080 \
  --add-cloudsql-instances "$GCP_PROJECT:$REGION:$SQL_INSTANCE" \
  --update-env-vars "ADDR=0.0.0.0:8080,GCS_BUCKET=$BUCKET,GEMINI_MODEL=$GEMINI_MODEL,LOOKUP_MODE=native,DISABLE_MCP_HTTP=1" \
  --set-secrets "$SECRETS" --min-instances 0 --max-instances 4 --memory 512Mi --timeout 60

BACKEND_URL=$(url_of "$BACKEND")
BACKEND_HOST=${BACKEND_URL#https://}

# Cloud Run resolves names through the metadata server's DNS.
run gcloud run deploy "$FRONTEND" --project "$GCP_PROJECT" --region "$REGION" --image "$REGISTRY/frontend:$TAG" \
  --service-account "$RUN_SA" --allow-unauthenticated --port 5173 \
  --set-env-vars "API_TARGET=$BACKEND_URL,API_HOST=$BACKEND_HOST,API_RESOLVER=169.254.169.254" \
  --min-instances 0 --max-instances 4 --memory 256Mi

FRONTEND_URL=$(url_of "$FRONTEND")
# The browser's Origin is the frontend's, but the proxy sends the backend's Host header.
# ^;^ makes ; the separator so the value can be a comma-separated list (EXTRA_ORIGINS: custom domains).
run gcloud run services update "$BACKEND" --project "$GCP_PROJECT" --region "$REGION" \
  --update-env-vars "^;^PUBLIC_ORIGIN=$FRONTEND_URL${EXTRA_ORIGINS:+,$EXTRA_ORIGINS}"

# Private (IAM identity token needed). Nothing calls it while LOOKUP_MODE=native. One instance:
# lookups hold their browser in memory.
run gcloud run deploy "$WORKER" --project "$GCP_PROJECT" --region "$REGION" --image "$REGISTRY/browser-adapter:$TAG" \
  --service-account "$RUN_SA" --no-allow-unauthenticated --port 8080 \
  --min-instances 0 --max-instances 1 --memory 2Gi --cpu 1 --timeout 120

echo "App: $FRONTEND_URL"
