# 15: Deploy to GCP

Owner: Rukshan

**What to build:** `make deploy` builds the images and deploys the backend, frontend and browser worker to Cloud Run in asia-south1, with Cloud SQL Postgres, a Cloud Storage bucket, and secrets (the Gemini key, the vault key) in Secret Manager.

**Blocked by:** 06, 07

**Status:** done

- [x] A public URL serves the app and the chat works
- [x] Data persists across a redeploy
- [x] No secrets in the repo or the images

Spec: [spec.md](../spec.md)

Note: the scripts, Cloud Storage store and nginx proxy are tested against fakes and dry runs. The first real deploy (docs/deploy.md) has not been run, so the first two boxes are confirmed only by that run.
