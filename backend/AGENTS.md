# Backend guide

Go 1.26, standard `net/http`, SQLite (pure Go, no CGO), Google ADK, MCP Go SDK.

| Package | Owns |
| --- | --- |
| `cmd/server` | Routes, limits, lookup ownership, wiring |
| `internal/chat` | Agent, instruction, history bound, reply cache, document extraction |
| `internal/mcpserver` | MCP tools and the subset declared to the built-in agent |
| `internal/services` | Agency catalog, exam guide and form preparation |
| `internal/doenets` | Public Department content and the file relay |
| `internal/examoptions` | Official exam and year choices |
| `internal/lookups` | Candidate lookups: native hCaptcha flow or browser worker |
| `internal/a2ui` | Server-built form and result surfaces |
| `internal/documents` | Document upload and extraction routes |
| `internal/storage` | Sessions, chats, documents, credential vault |
| `internal/cache` | Bounded TTL cache |

## Token economy

- Everything in `chat/instructions.go` and every agent tool description is sent on every model call. State a rule once, briefly.
- `TestModelPayloadBudget` fails when the payload grows. Shorten before raising a budget.
- `agentTools` in `mcpserver/server.go` is what the built-in agent sees. External MCP clients see every tool. Add to the list only what the agent cannot do without.
- Bound tool results: list limits, excerpts, no duplicated fields.
- Return UI directly after a form or lookup tool; do not spend a second model call on it.
- `replyKey` decides what may be cached. Keep it to short, standalone questions without personal data, and never cache tool errors or actions.

## Caching

Cache only successful public upstream responses: one minute for exam options, five for listings. Keep the real `fetchedAt`. Never cache candidate data or lookup state. Share one client between HTTP and MCP so they share the cache.

## Adding an agency

1. Confirm an official, permitted data source and record it in `docs/agencies.md`.
2. Create `internal/<agency>` modelled on `internal/doenets`: fixed hosts, body cap, timeout, redirect check, cache.
3. Register HTTP routes in `cmd/server` and MCP tools in `mcpserver`. Add what the agent needs to `agentTools`.
4. Add it to `services.Catalog()`, with `Connected: true` once the adapter works.
5. Add WebMCP tools in `frontend/src/lib/webmcp/` calling the same HTTP routes.
6. Add fixture tests, including malformed, oversized, redirected and unavailable upstreams.
