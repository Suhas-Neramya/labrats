# 15: Deploy to GCP

Owner: Rukshan

**What to build:** `make deploy` builds the images and deploys the backend, frontend and browser worker to Cloud Run in asia-south1, with Cloud SQL Postgres, a Cloud Storage bucket, and secrets (the Gemini key, the vault key) in Secret Manager.

**Blocked by:** 06, 07

**Status:** in progress

- [ ] A public URL serves the app and the chat works
- [ ] Data persists across a redeploy
- [ ] No secrets in the repo or the images

Spec: [spec.md](../spec.md)
