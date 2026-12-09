# Deploy to GCP

`make deploy` builds the three images with Cloud Build and deploys them to Cloud Run in `asia-south1`. Nothing here runs against GCP until a person with the right access runs it.

| Piece | Service |
| --- | --- |
| `govai-frontend` | Cloud Run, public. nginx serves the UI and proxies `/api` to the backend |
| `govai-backend` | Cloud Run, public. Go API, agent and MCP server. Runs migrations on startup |
| `govai-browser-worker` | Cloud Run, private (IAM only), one instance. Not called by the backend yet; the general worker (T08) wires it in |
| Database | Cloud SQL Postgres 17 (`db-f1-micro`), reached through the Cloud SQL connector socket |
| Documents | Cloud Storage bucket, one object per document (`<owner>/<id>`) |
| Secrets | Secret Manager: `govai-database-url`, `govai-vault-key`, `govai-gemini-key` |
| Images | Artifact Registry repository `govai` |

Secrets reach the backend as environment variables mounted from Secret Manager. They are not in the repo, the images or the deploy scripts, and the scripts never read their values.

## One-time setup (a project owner does this once)

You need a GCP project with billing and active credits, and the `gcloud` CLI.

1. Sign in and pick the project:
   ```sh
   gcloud auth login
   gcloud config set project <PROJECT_ID>
   ```
2. Copy the settings file and put the project ID in it (the file is git-ignored):
   ```sh
   cp deploy/config.env.example deploy/config.env
   ```
3. Put the Gemini API key in a file outside the repo, for example `~/govai-gemini.key`. Skip this to run in demo mode and add the secret later.
4. Read what setup will do, then run it:
   ```sh
   DRY_RUN=1 make deploy-setup
   GEMINI_KEY_FILE=~/govai-gemini.key make deploy-setup
   ```
   It enables the APIs, creates the Artifact Registry repository, the `govai-run` service account, the bucket (uniform access, public access blocked), the Cloud SQL instance and database, and the three secrets. The database password and the vault key are generated on the spot and go straight into Secret Manager. The service account gets only: Cloud SQL Client, Storage Object User on the bucket, and Secret Accessor on the three secrets.
5. Anyone who will deploy needs, on the project: Cloud Build Editor, Artifact Registry Writer, Cloud Run Admin, Service Account User on `govai-run`, and Service Usage Consumer. A project Owner has all of these.

Setup is safe to rerun: existing resources and secrets are kept.

## Deploy

```sh
DRY_RUN=1 make deploy   # prints every command, runs none
make deploy
```

The last line prints the public URL. Deploy order is backend, frontend, then the backend again to set `PUBLIC_ORIGIN` to the frontend's URL (the frontend proxy sends the backend's own `Host`, so the backend's same-origin check needs to know the browser's origin), then the worker.

Redeploys keep all data: it lives in Cloud SQL, the bucket and Secret Manager, not in the containers. Image tags are the short git commit; set `IMAGE_TAG` to override.

## Check it works

1. Open the printed URL. The chat should answer (labelled demo messages mean the Gemini secret is missing or empty).
2. Upload a small text document, run `make deploy` again, reload: the document and chat are still there.
3. `gcloud run services logs read govai-backend --region asia-south1` shows the migrations and "listening".

## Things to know

- **The vault key is irreplaceable.** Losing or rotating `govai-vault-key` makes saved passwords and placeholders unreadable. Do not delete it. Cloud SQL backups are on, but they hold ciphertext only.
- **Scaling.** Sessions, chats, jobs and placeholders are in Postgres, so any backend instance can serve any request. Backend and frontend scale to zero; the first request after idle is slow.
- **Cost.** A `db-f1-micro` instance bills while it exists. Delete the project's resources when the PoC ends.
- **Rotating the Gemini key:** add a new version of `govai-gemini-key`, then `make deploy` (the service pins `latest` at deploy time).
- **Custom domain:** map it to `govai-frontend`, then set `PUBLIC_ORIGIN` on the backend to that origin.
- **Browser worker.** Deployed so the image and service exist, but nothing calls it: native lookup mode is the default. Wiring it in needs an ID-token call from the backend, which belongs to T08.
- **Not done here:** authenticated users, quotas, KMS key wrapping and monitoring are out of scope for the PoC (see the plan).

## Checks without GCP

`make test-deploy` dry-runs both scripts against a fake project and checks the plan, including that no secret-looking value is printed. `make test-backend` runs the Cloud Storage store against a fake server (`fsouza/fake-gcs-server`). The deploy itself, Cloud SQL socket connection and Secret Manager mounts are exercised only by a real deploy.
