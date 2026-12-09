# Backend guide

Go 1.26, standard `net/http`, SQLite (pure Go, no CGO), Google ADK, MCP Go SDK.

| Package | Owns |
| --- | --- |
| `cmd/server` | Routes, limits, lookup ownership, wiring |
| `internal/chat` | Agent, instruction, document extraction |
| `internal/mcpserver` | MCP tools, shared by external clients and the built-in agent |
| `internal/services` | Agency catalog, exam guide and form preparation |
| `internal/doenets` | Public Department content and the file relay |
| `internal/examoptions` | Official exam and year choices |
| `internal/lookups` | Candidate lookups: native hCaptcha flow or browser worker |
| `internal/a2ui` | A2UI v1.0 builder and validator; the exam form, service browser and result surfaces |
| `internal/documents` | Document upload and extraction routes |
| `internal/storage` | Sessions, chats, documents, credential vault |
| `internal/cache` | Bounded TTL cache |

## Chat behaviour is frozen

Do not change the system prompt (`chat/instructions.go`), language instructions, conversation history, agent tool names, descriptions, limits or results without the maintainers' explicit request. This includes changes meant only to save tokens.

## Caching

Cache only successful public upstream responses: one minute for exam options, five for listings. Keep the real `fetchedAt`. Never cache candidate data or lookup state. Cache only the HTTP routes behind the UI (`Cached`, `NewCachedClient`). The agent and MCP tools read live (`Fetch`, `NewClient`).

## Adding an agency

1. Confirm an official, permitted data source and record it in `docs/agencies.md`.
2. Create `internal/<agency>` modelled on `internal/doenets`: fixed hosts, body cap, timeout, redirect check, cache.
3. Register HTTP routes in `cmd/server` and MCP tools in `mcpserver`. MCP tools also reach the built-in agent, so get the maintainers' agreement first.
4. Add it to `services.Catalog()`, with `Connected: true` once the adapter works.
5. Add WebMCP tools in `frontend/src/lib/webmcp/` calling the same HTTP routes.
6. Add fixture tests, including malformed, oversized, redirected and unavailable upstreams.
