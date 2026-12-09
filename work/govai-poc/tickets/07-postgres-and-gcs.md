# 07: Postgres and Cloud Storage behind the storage layer

Owner: Rukshan

**What to build:** The storage layer runs on Postgres for metadata and on Cloud Storage (or a local stand-in in dev compose) for document files, with migrations on startup. Sessions, chats, documents and credentials behave as they do today. Dev compose runs Postgres.

**Blocked by:** None (can start immediately)

**Status:** done

- [x] The existing storage tests pass against Postgres in compose
- [x] Chats and documents survive a backend restart
- [x] The Windows file-mode test problem is gone

Spec: [spec.md](../spec.md)
