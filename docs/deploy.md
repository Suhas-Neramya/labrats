# Deploy to GCP

`make deploy` builds the four images with Cloud Build and deploys them to Cloud Run in `asia-south1`.

| Piece | Service |
| --- | --- |
| `govai-frontend` | Cloud Run, public. nginx serves the UI and proxies `/api` to the backend |
| `govai-backend` | Cloud Run, public. Go API, agent and MCP server. Runs migrations on startup. A second container, `pii`, runs the local PII models on `127.0.0.1:8090` inside the same instance (4 GiB, 2 vCPU) |
| PII model weights | Cloud Storage bucket `<project>-govai-pii-models`, mounted read-only at `/models` in the `pii` container |
| `govai-browser-worker` | Cloud Run, private (IAM only), one instance. Nothing calls it yet (native lookup mode is the default) |
| Database | Cloud SQL Postgres 17 (`db-f1-micro`), reached through the Cloud SQL connector socket |
| Documents | Cloud Storage bucket, one object per document (`<owner>/<id>`) |
| Secrets | Secret Manager: `govai-database-url`, `govai-vault-key`, `govai-gemini-key` |
| Images | Artifact Registry repository `govai` |

Secrets reach the backend as environment variables mounted from Secret Manager, not from the repo or the images. The scripts never read their values; the one exception is the generated database password, which setup passes to `gcloud sql users` on the operator's machine.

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

## PII model weights

The backend refuses every chat message when the local PII models cannot answer, so the weights must be in the bucket before the first deploy. They are not in the repo or the images (about 1.4 GB).

```sh
make pii-models          # builds ./models: needs Docker, 20 to 40 minutes
make pii-models-upload   # rsyncs ./models to gs://<project>-govai-pii-models (DRY_RUN=1 to preview)
```

`make deploy-setup` creates the bucket (uniform access, public access blocked) and gives the service account Storage Object Viewer on it. Override the name with `MODELS_BUCKET` in `deploy/config.env`. Do not upload while instances are serving: the upload deletes files the mounted bucket is reading. To ship a new model, build, upload, then deploy again (instances read the bucket at start). `./models/MANIFEST.json` holds the sha256 of every file and the pinned Hugging Face revisions; compare it with the bucket's copy. Cloud Run mounts the bucket with Cloud Storage FUSE, so a cold start reads about 1.4 GB: the `pii` container's startup probe keeps the instance out of rotation until both models are loaded, and the first request after idle is slow. To avoid that, set `--min-instances 1` on the backend (it bills 24 hours a day).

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

## Operating notes

- The vault key is irreplaceable. Losing or rotating `govai-vault-key` makes saved passwords and placeholders unreadable. Cloud SQL backups hold ciphertext only.
- The `pii` container has no authentication. It shares the backend instance's network namespace and listens only for the backend on localhost; do not publish its port, and do not move it to a separate public service.
- The backend is public because the frontend proxies to it. Its `/mcp` endpoint is switched off (`DISABLE_MCP_HTTP=1`); `/api` is protected by the session cookie, owner checks and the same-origin rule.
- Any backend instance can serve any request (state is in Postgres). Backend and frontend scale to zero, so the first request after idle is slow. The database pool is capped at 10 connections per instance.
- A `db-f1-micro` instance bills while it exists.
- To pick up a new Gemini key, add a version to `govai-gemini-key` and run `make deploy`.
- For a custom domain, map it to `govai-frontend` and deploy with `EXTRA_ORIGINS=https://your.domain` in `deploy/config.env`. Cloud Run's other `run.app` address for the service needs the same treatment.
- The worker image runs Chromium as a non-root user; it will likely need a no-sandbox launch option on Cloud Run before real use.

## Checks without GCP

`make test-deploy` dry-runs the scripts against a fake project and checks the plan. `make test-backend` runs the Cloud Storage store against a fake server (`fsouza/fake-gcs-server`). The deploy itself, the Cloud SQL socket, the Secret Manager mounts, and the two-container service with its bucket volume are exercised only by a real deploy (the multi-container `gcloud run deploy` flags are unverified against a live project).
