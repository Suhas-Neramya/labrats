#!/bin/sh
# One-time GCP setup for GOVAI. See docs/deploy.md. Safe to rerun.
. "$(dirname "$0")/common.sh"

# The vault key and the database URL are piped into Secret Manager, never put in a command line.
# The one exception is the database password, which gcloud only accepts as a flag on the
# operator's machine. The Gemini key comes from the file GEMINI_KEY_FILE names.
exists() { [ "$DRY_RUN" != 1 ] && "$@" >/dev/null 2>&1; }

secret_from_stdin() { # name; value on stdin
  if exists gcloud secrets describe "$1" --project "$GCP_PROJECT"; then
    echo "secret $1 exists, keeping it"
    cat >/dev/null
  elif [ "$DRY_RUN" = 1 ]; then
    echo "+ gcloud secrets create $1 --data-file=- (value from stdin, not shown)"
    cat >/dev/null
  else
    gcloud secrets create "$1" --project "$GCP_PROJECT" --replication-policy=user-managed --locations="$REGION" --data-file=-
  fi
}

run gcloud services enable run.googleapis.com sqladmin.googleapis.com secretmanager.googleapis.com \
  artifactregistry.googleapis.com cloudbuild.googleapis.com storage.googleapis.com --project "$GCP_PROJECT"

exists gcloud artifacts repositories describe "$REPO" --location "$REGION" --project "$GCP_PROJECT" ||
  run gcloud artifacts repositories create "$REPO" --repository-format=docker --location "$REGION" --project "$GCP_PROJECT"

exists gcloud iam service-accounts describe "$RUN_SA" --project "$GCP_PROJECT" ||
  run gcloud iam service-accounts create "$RUN_SA_NAME" --display-name "GOVAI Cloud Run" --project "$GCP_PROJECT"
run gcloud projects add-iam-policy-binding "$GCP_PROJECT" --member "serviceAccount:$RUN_SA" --role roles/cloudsql.client --condition=None

exists gcloud storage buckets describe "gs://$BUCKET" ||
  run gcloud storage buckets create "gs://$BUCKET" --project "$GCP_PROJECT" --location "$REGION" \
    --uniform-bucket-level-access --public-access-prevention
run gcloud storage buckets add-iam-policy-binding "gs://$BUCKET" --member "serviceAccount:$RUN_SA" --role roles/storage.objectUser

# Weights for the local PII models (make pii-models, then make pii-models-upload). Read-only for the service account.
exists gcloud storage buckets describe "gs://$MODELS_BUCKET" ||
  run gcloud storage buckets create "gs://$MODELS_BUCKET" --project "$GCP_PROJECT" --location "$REGION" \
    --uniform-bucket-level-access --public-access-prevention
run gcloud storage buckets add-iam-policy-binding "gs://$MODELS_BUCKET" --member "serviceAccount:$RUN_SA" --role roles/storage.objectViewer

exists gcloud sql instances describe "$SQL_INSTANCE" --project "$GCP_PROJECT" ||
  run gcloud sql instances create "$SQL_INSTANCE" --project "$GCP_PROJECT" --region "$REGION" \
    --database-version=POSTGRES_17 --edition=ENTERPRISE --tier=db-f1-micro --storage-auto-increase --backup
exists gcloud sql databases describe "$SQL_DATABASE" --instance "$SQL_INSTANCE" --project "$GCP_PROJECT" ||
  run gcloud sql databases create "$SQL_DATABASE" --instance "$SQL_INSTANCE" --project "$GCP_PROJECT"

if exists gcloud secrets describe "$SECRET_DB_URL" --project "$GCP_PROJECT"; then
  echo "secret $SECRET_DB_URL exists, keeping it (and the database user's password)"
else
  # Hex only, so the password is safe inside a URL.
  PASSWORD=$(openssl rand -hex 24)
  if [ "$DRY_RUN" = 1 ]; then
    echo "+ gcloud sql users create|set-password $SQL_USER --instance $SQL_INSTANCE --password <random, not shown>"
  elif gcloud sql users list --instance "$SQL_INSTANCE" --project "$GCP_PROJECT" --filter "name=$SQL_USER" --format 'value(name)' | grep -q .; then
    gcloud sql users set-password "$SQL_USER" --instance "$SQL_INSTANCE" --project "$GCP_PROJECT" --password "$PASSWORD"
  else
    gcloud sql users create "$SQL_USER" --instance "$SQL_INSTANCE" --project "$GCP_PROJECT" --password "$PASSWORD"
  fi
  printf 'postgres://%s:%s@/%s?host=/cloudsql/%s:%s:%s' "$SQL_USER" "$PASSWORD" "$SQL_DATABASE" "$GCP_PROJECT" "$REGION" "$SQL_INSTANCE" |
    secret_from_stdin "$SECRET_DB_URL"
fi

# Losing this key makes saved credentials unreadable.
openssl rand -base64 32 | tr -d '\n' | secret_from_stdin "$SECRET_VAULT_KEY"

if [ -n "${GEMINI_KEY_FILE:-}" ]; then
  tr -d '\n' <"$GEMINI_KEY_FILE" | secret_from_stdin "$SECRET_GEMINI_KEY"
else
  echo "GEMINI_KEY_FILE not set: skipping $SECRET_GEMINI_KEY (the chat will run in demo mode)"
fi

for s in "$SECRET_DB_URL" "$SECRET_VAULT_KEY" "$SECRET_GEMINI_KEY"; do
  if [ "$DRY_RUN" = 1 ] || exists gcloud secrets describe "$s" --project "$GCP_PROJECT"; then
    run gcloud secrets add-iam-policy-binding "$s" --project "$GCP_PROJECT" --member "serviceAccount:$RUN_SA" --role roles/secretmanager.secretAccessor
  fi
done
echo "Setup done. Next: make deploy"
