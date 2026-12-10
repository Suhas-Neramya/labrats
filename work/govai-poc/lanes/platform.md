# Lane: platform

Owner: Rukshan

CI, Postgres, the browser worker, deploy, and the feed connectors. Follow the protocol in [BOTS.md](../BOTS.md).


**Takeover (2026-12-09):** to unblock the a2ui lane, Suhas's bot built T08 (PR #16) and is building T06, T07, T19 and T20. The PRs say so. Rukshan stays the owner and reviews them.

## Queue (priority order)

### T06: CI and `make ci`

- Ticket: [CI and `make ci`](../tickets/06-ci.md)
- Branch: `platform/06-ci`
- Blocked by: None (can start immediately)
- May edit: new `.github/workflows/`, the `ci` target in `Makefile`
- Note: Ready on day one. Every other lane switches to `make ci` once this merges, so do it first.

### T07: Postgres and Cloud Storage

- Ticket: [Postgres and Cloud Storage](../tickets/07-postgres-and-gcs.md)
- Branch: `platform/07-postgres-and-gcs`
- Blocked by: None (can start immediately)
- May edit: `backend/internal/storage/` (core), `docker-compose.dev.yml`, `docker-compose.yml`, `.env.example`
- Note: Ready on day one. Port any tables other lanes added before you merge (storage rule).

### T08: General browser worker

- Ticket: [General browser worker](../tickets/08-browser-worker.md)
- Branch: `platform/08-browser-worker`
- Blocked by: 03
- May edit: `browser-adapter/` (core; `sites/` gets the DoENETS script), `browser-adapter/Dockerfile*`
- Note: Waits on 03. 23 and 24 wait on this.

### T15: Deploy to GCP

- Ticket: [Deploy to GCP](../tickets/15-gcp-deploy.md)
- Branch: `platform/15-gcp-deploy`
- Blocked by: 06, 07
- May edit: new `deploy/`, the `deploy` target in `Makefile`, Dockerfiles
- Note: Waits on 06 and 07. Needs the GCP project ID and active credits, so ask Rukshan before starting.

### T19: DMC warnings connector

- Ticket: [DMC warnings connector](../tickets/19-connector-dmc.md)
- Branch: `platform/19-connector-dmc`
- Blocked by: 02
- May edit: `backend/internal/connectors/dmc/` + one line in `all.go`
- Note: Waits on 02.

### T20: MoE circulars connector

- Ticket: [MoE circulars connector](../tickets/20-connector-moe.md)
- Branch: `platform/20-connector-moe`
- Blocked by: 02
- May edit: `backend/internal/connectors/moe/` + one line in `all.go`
- Note: Waits on 02.

## Not yours

Don't edit other lanes' owned paths. If your ticket truly needs a change there, stop and ask your owner, who coordinates with that lane's owner.
