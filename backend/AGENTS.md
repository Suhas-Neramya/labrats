# Backend guide

Go 1.26, standard `net/http`, Postgres (pgx), Google ADK, MCP Go SDK.

| Package | Owns |
| --- | --- |
| `cmd/server` | Routes, limits, lookup ownership, wiring |
| `internal/chat` | Agent, instruction, document extraction |
| `internal/mcpserver` | GOVAIMCP: registers the registry's tools for external clients and the built-in agent |
| `internal/connectors` | Connector registry, guidance-only inventory, core tools, catalog routes; `all.go` lists connectors |
| `internal/connectors/contract` | Contract 1 types: Connector, Agency, Service, Tool |
| `internal/connectors/doenets` | DoENETS connector (reference): public Department content, the file relay, exam tools |
| `internal/services` | Exam guide and form preparation |
| `internal/examoptions` | Official exam and year choices |
| `internal/jobs` | Contract 2: jobs, human steps, the jobs HTTP API |
| `internal/lookups` | DoENETS candidate lookup job flows: native hCaptcha or browser worker |
| `internal/a2ui` | A2UI v1.0 builder and validator; the exam form, service browser and result surfaces |
| `internal/documents` | Document upload and extraction routes |
| `internal/storage` | Postgres tables (one file and one migration each, applied on startup; add new ones to `migrate.go`), document `BlobStore` (local files in dev, Cloud Storage when `GCS_BUCKET` is set; `VAULT_KEY` replaces the key file), credential vault |
| `internal/masking` | Placeholder store and masking: layer 1 Go rules (`rules.go`), layer 2 local gate and extractor (`local.go`, `sidecar.go` calls `pii-sidecar/`, see [docs/pii-models.md](../docs/pii-models.md)) |
| `internal/cache` | Bounded TTL cache |

## Changing chat behaviour

The system prompt (`chat/instructions.go`), language instructions, conversation history, agent tool names, descriptions, limits and results may change when the chat tests pass and one teammate reviews the PR. Say in the PR what the model now sees differently.

## Caching

Cache only successful public upstream responses: one minute for exam options, five for listings. Keep the real `fetchedAt`. Never cache candidate data or lookup state. Cache only the HTTP routes behind the UI (`Cached`, `NewCachedClient`). The agent and MCP tools read live (`Fetch`, `NewClient`).

## Adding an agency

Follow [internal/connectors/README.md](internal/connectors/README.md). Connector tools reach the built-in agent, so the chat tests must pass and a teammate must review the PR.
