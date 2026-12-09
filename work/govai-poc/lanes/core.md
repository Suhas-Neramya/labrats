# Lane: core

Owner: Ashen

GOVAIMCP core: the connector contract, registry, jobs, and the public-info connectors. Follow the protocol in [BOTS.md](../BOTS.md).

## Queue (priority order)

### T01: Remove WebMCP

- Ticket: [Remove WebMCP](../tickets/01-remove-webmcp.md)
- Branch: `core/01-remove-webmcp`
- Blocked by: None (can start immediately)
- May edit: `frontend/src/lib/webmcp/` (delete), `frontend/src/lib/chat/session.svelte.ts`, `backend/internal/chat/instructions.go`, `docs/`, `README.md`, every `AGENTS.md`
- Note: Unblocks 02, which is the critical path. Keep this PR small.

### T02: Connector contract and registry

- Ticket: [Connector contract and registry](../tickets/02-connector-contract-and-registry.md)
- Branch: `core/02-connector-contract-and-registry`
- Blocked by: 01
- May edit: new `backend/internal/connectors/` (contract, registry, `all.go`, `doenets/` moved from `backend/internal/doenets`), `backend/internal/mcpserver/`, `backend/internal/services/`, `backend/internal/router/`
- Note: Merge fast: 8 other tickets wait on it. Write the add-a-connector how-to at `backend/internal/connectors/README.md`.

### T03: Jobs and human steps

- Ticket: [Jobs and human steps](../tickets/03-jobs-and-human-steps.md)
- Branch: `core/03-jobs-and-human-steps`
- Blocked by: 02
- May edit: new `backend/internal/jobs/`, `backend/internal/lookups/`, jobs routes in `main.go`, `frontend/src/lib/api/lookups.ts` (replaced by a jobs client), `frontend/src/lib/verification/`, `frontend/src/components/organisms/LookupCard.svelte`
- Note: Store jobs through a new storage file, as the storage rule says.

### T16: gov.lk directory connector

- Ticket: [gov.lk directory connector](../tickets/16-connector-govlk.md)
- Branch: `core/16-connector-govlk`
- Blocked by: 02
- May edit: `backend/internal/connectors/govlk/` + one line in `all.go`

### T17: DRP NIC info connector

- Ticket: [DRP NIC info connector](../tickets/17-connector-drp.md)
- Branch: `core/17-connector-drp`
- Blocked by: 02
- May edit: `backend/internal/connectors/drp/` + one line in `all.go`

### T18: IRD guides connector

- Ticket: [IRD guides connector](../tickets/18-connector-ird.md)
- Branch: `core/18-connector-ird`
- Blocked by: 02
- May edit: `backend/internal/connectors/ird/` + one line in `all.go`

## Not yours

Don't edit other lanes' owned paths. If your ticket truly needs a change there, stop and ask your owner, who coordinates with that lane's owner.
