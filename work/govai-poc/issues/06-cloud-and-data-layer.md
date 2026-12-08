# Cloud platform, data layer and key vault

Type: grilling
Status: resolved
Blocked by: 11, 12

## Question

Which cloud and services replace local SQLite, files and the vault.key AES file?
- Cloud: GCP fits Gemini and ADK.
- Database: Cloud SQL Postgres or Firestore.
- File storage: GCS.
- Key vault: Secret Manager or KMS envelope encryption.
- Region and residency (Sri Lankan PDPA).
- Budget ceiling.

## Answer

Decided by the user on 2026-12-08 (GCP access with credits): GCP in the Mumbai region (asia-south1). Cloud Run runs the backend, frontend and browser worker. Cloud SQL Postgres replaces SQLite, Cloud Storage holds documents, and Cloud KMS wraps the vault key. GitHub Actions CI runs `make check`.
