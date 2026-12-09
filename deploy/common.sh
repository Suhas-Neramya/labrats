# Shared by setup.sh and deploy.sh. Sourced, not run.
# DRY_RUN=1 prints every gcloud command and runs none of them.
set -eu

ROOT=$(cd "$(dirname "$0")/.." && pwd)
CONFIG=${DEPLOY_CONFIG:-$ROOT/deploy/config.env}
if [ -f "$CONFIG" ]; then
  # shellcheck disable=SC1090
  . "$CONFIG"
fi

: "${GCP_PROJECT:?set GCP_PROJECT in deploy/config.env (copy deploy/config.env.example)}"
REGION=${REGION:-asia-south1}
REPO=${REPO:-govai}
SQL_INSTANCE=${SQL_INSTANCE:-govai-pg}
SQL_DATABASE=${SQL_DATABASE:-govai}
SQL_USER=${SQL_USER:-govai}
BUCKET=${BUCKET:-$GCP_PROJECT-govai-documents}
RUN_SA_NAME=${RUN_SA_NAME:-govai-run}
RUN_SA=$RUN_SA_NAME@$GCP_PROJECT.iam.gserviceaccount.com
SECRET_DB_URL=${SECRET_DB_URL:-govai-database-url}
SECRET_VAULT_KEY=${SECRET_VAULT_KEY:-govai-vault-key}
SECRET_GEMINI_KEY=${SECRET_GEMINI_KEY:-govai-gemini-key}
GEMINI_MODEL=${GEMINI_MODEL:-gemini-flash-latest}
DRY_RUN=${DRY_RUN:-0}

# run prints the command, then runs it unless this is a dry run.
run() {
  printf '+'
  for arg in "$@"; do printf ' %s' "$arg"; done
  printf '\n'
  if [ "$DRY_RUN" != 1 ]; then "$@"; fi
}
