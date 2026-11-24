# Gov AI

A chat-only Sri Lankan examination assistant built with Svelte 5, TypeScript, Go, Google ADK, and Gemini (or the configured OpenRouter provider). It exposes reusable exam tools through a real MCP server and uses a native hCaptcha widget plus direct Go HTTP requests for official-site lookups by default. The Playwright browser adapter remains available as an optional mode.

## Run locally

Requires Node.js 22.18+ and Go 1.26.10+. Native mode does not require Playwright or a browser worker. On a fresh checkout:

```sh
cd frontend
npm ci
cd ../backend
go mod download
cd ..
cp .env.example .env
```

Set your selected provider's API key in the ignored `.env` file. Keep keys server-side. `AI_PROVIDER=gemini` uses `GOOGLE_API_KEY` and `GEMINI_MODEL`; `AI_PROVIDER=openrouter` uses `OPENROUTER_API_KEY` and `OPENROUTER_MODEL`. Without a key the chat uses labelled, deterministic demo responses and cannot start AI-driven lookups.

Start two terminals from the project root:

```sh
make backend
```

```sh
make frontend
```

Open **http://127.0.0.1:5173**. The frontend proxies `/api` to Go on `127.0.0.1:8080`. To use the older browser flow, set `LOOKUP_MODE=browser` in `.env`, install dependencies and Chromium in `browser-adapter/`, and run `make adapter` in a third terminal. The optional worker listens on `127.0.0.1:8081`. See [browser-adapter/README.md](browser-adapter/README.md). `LOOKUP_MODE=native` is the default; changing modes requires a backend restart and a new lookup.

## Chat and retrieval

The screen contains the conversation, message composer, and new-chat action. Lookup status, human verification, and real result cards appear within the conversation. There is no government-site tab in the UI.

For an explicit lookup, the agent collects the exam, year, and index number, then calls `start_exam_lookup` over MCP. The server returns the lookup card immediately after a successful tool call, without asking the model to generate a follow-up response. The lookup response includes the official public hCaptcha sitekey. A native widget renders directly in the chat, and the user completes it there. Its response token is sent only to `POST /api/lookups/{id}/captcha`. Go submits the index and token to the fixed official results endpoint, validates the returned candidate and year, and returns a result card. No hCaptcha account secret is needed on our server because the official endpoint performs verification.

Tokens never go into AI messages, saved chat history, or application logs. Expired/rejected verification resets the native widget and allows a fresh challenge on the same lookup. HTTP 429 and 5xx responses are shown as service failures, with their status, instead of being assumed to be CAPTCHA errors. Other HTTP refusals stop the lookup with a clear message. Widget network/expiry errors offer a local retry without sending another results request. Expired lookup sessions stop verification and request a new lookup. Duplicate submissions are rejected while a request is running or after completion. Results are displayed only when the returned year and index match the request. The official endpoint serves published results and may not provide the historical year requested; a mismatch is reported rather than showing a different year's grades.

Native sessions use unguessable IDs, expire after ten minutes, and are held in Go memory, with a limit of 1,000 sessions. The current store is designed for one Go process; multiple replicas need shared state or appropriate session routing.

The public sitekey and endpoint behavior were confirmed by a user-completed local compatibility test. Automated tests use fixtures; they do not solve real CAPTCHA challenges. The integrated native flow has been checked through widget loading, not a second genuine candidate submission. Production domains, IP arrangements, sitekey changes, and official service changes still require validation.

In browser mode, the worker keeps the official page alive and forwards human interaction to a clipped CAPTCHA screenshot. Screenshot images are not sent to the model. Neither mode needs additional model calls for CAPTCHA submission or result-card rendering.

## MCP

The Go server exposes Streamable HTTP MCP at **http://127.0.0.1:8080/mcp**. Connect a compatible MCP client to that URL. There is no separate MCP server process to start.

Available tools:

| Tool | Behavior |
| --- | --- |
| `list_exam_services` | Supported exam categories; not a live publication list |
| `get_exam_service` | Instructions for an exam |
| `start_exam_lookup` | Start the configured native/browser workflow with `exam`, `year`, and `indexNumber` |
| `get_exam_lookup` | Read status/result using the returned capability `id` |

ADK consumes this same MCP server using the official Go SDK's in-memory transport. Its tool definitions and handlers are not duplicated as separate function tools. Browser WebMCP registration is retained as an optional progressive enhancement; native WebMCP support on doenets.lk is not assumed.

Useful references: [MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk), [ADK MCP integration](https://google.github.io/adk-docs/tools-custom/mcp-tools/), and [WebMCP](https://developer.chrome.com/docs/ai/webmcp).

## API

| Endpoint | Purpose |
| --- | --- |
| `GET /api/health` | Configured provider mode; not a provider connectivity check |
| `POST /api/chat` | Alternating `messages` containing only `role` and `content`; returns `message`, `mode`, optional `lookupId` |
| `GET /api/services/exams` | Supported exam categories |
| `GET /api/services/exams/{exam}` | Instructions |
| `POST /api/lookups` | Start with `{exam,year,indexNumber}` |
| `GET /api/lookups/{id}` | Lookup state/result |
| `POST /api/lookups/{id}/captcha` | Native mode: `{token}` from human-completed hCaptcha; never an MCP tool |
| `GET /api/lookups/{id}/verification` | Browser mode: challenge PNG as base64, dimensions, and viewport ID |
| `POST /api/lookups/{id}/input` | Human `{type:"click",x,y,viewportId}`, `{type:"key",key}`, or `{type:"text",text}` input |
| `DELETE /api/lookups/{id}` | Release the lookup and optional browser session |

Chat accepts up to 21 alternating messages ending with a user message, 8,000 bytes per message, and a 64 KiB request body. The frontend sends the latest ten exchanges and current question. Conversations and their latest lookup/result card are saved in browser localStorage. Use the Chats menu to reopen or delete a conversation. New chat preserves the previous conversation. Verification images are kept in memory only; reopening an active lookup fetches a fresh image. Pending lookups still expire after ten minutes or a backend/worker restart; saving a chat does not extend their lifetime. Browser storage can contain candidate identifiers and results, so use chat deletion on shared devices. Storage failures are shown in the UI without silently replacing unreadable history.

## Checks and build

```sh
make check
make build
```

The optional browser adapter dependencies and Chromium must be installed to run its fixture tests with `make check`. Checks cover native result validation, token retry and duplicate handling, expiry, redirect protection, MCP initialization/discovery/calls, ADK tool execution and history, HTTP validation and worker errors, browser-worker fixtures, and frontend tool/coordinate behavior. Build output is `frontend/dist/` and `backend/bin/server`. Go serves the API only; production static hosting is not configured.

## Data and deployment

This is a loopback-only development prototype, with no user accounts or database. Lookup IDs are bearer capabilities: treat them as private. Chat identifiers are sent to the selected AI provider; the index number is also submitted to the official examination service. Do not send passwords, NICs, or one-time codes. No application chat-content or API-key logging is intended.

Public deployment needs authentication, user-owned lookup access, quotas, HTTPS, and an agreed data-retention policy. Document extraction, saved credentials, A2UI, and additional government services remain outside this version. See [docs/architecture.md](docs/architecture.md).
