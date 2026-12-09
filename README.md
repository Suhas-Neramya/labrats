# Gov AI

A chat-only Sri Lankan examination assistant built with Svelte 5, TypeScript, Go, Google ADK, and Gemini (or the configured OpenRouter provider). It exposes reusable exam tools through a real MCP server and uses a native hCaptcha widget plus direct Go HTTP requests for official-site lookups by default. The Playwright browser adapter remains available as an optional mode.

## Run with Docker (live reload)

```sh
docker compose -f docker-compose.dev.yml up --build --watch
```

Open **http://127.0.0.1:5173**. Frontend edits hot-update, backend edits rebuild and restart, and dependency changes rebuild the image. `.env` is optional. If a port is taken, set `FRONTEND_PORT` and `BACKEND_PORT`. `docker-compose.yml` runs the slim production images instead and requires `.env`.

Contributors and AI agents: start with [AGENTS.md](AGENTS.md).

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

Set your selected provider's API key in the ignored `.env` file. Keep keys server-side. `AI_PROVIDER=gemini` uses `GOOGLE_API_KEY` and `GEMINI_MODEL`; `AI_PROVIDER=openrouter` uses `OPENROUTER_API_KEY` and `OPENROUTER_MODEL`. Without a key the chat uses labelled, deterministic demo responses and cannot start AI-driven lookups. Masking layer 2 (names, addresses, dates of birth) runs local models in the `pii` container, built once with `make pii-models` (see [docs/pii-models.md](docs/pii-models.md)); no text goes to an LLM for detection. If the models cannot answer, the chat refuses with "Privacy check is unavailable" and sends nothing to the model.

Start two terminals from the project root:

```sh
make backend
```

```sh
make frontend
```

Open **http://127.0.0.1:5173**. The frontend proxies `/api` to Go on `127.0.0.1:8080`. To use the older browser flow, set `LOOKUP_MODE=browser` in `.env`, install dependencies and Chromium in `browser-adapter/`, and run `make adapter` in a third terminal. The optional worker listens on `127.0.0.1:8081`. See [browser-adapter/README.md](browser-adapter/README.md). `LOOKUP_MODE=native` is the default; changing modes requires a backend restart and a new lookup.

During frontend development, open **http://127.0.0.1:5173/a2ui** for the A2UI component gallery. It renders the recorded A2UI v1.0 surfaces from `frontend/src/lib/a2ui/fixtures` with the real renderer, light/dark themes, three UI languages, validation, and disabled/submitting states. Actions stay on the page and no backend is needed. The gallery is excluded from production builds; `/a2ui` mounts the ordinary application there.

## Chat and retrieval

The screen contains the conversation, message composer, and new-chat action. Lookup status, human verification, and real result cards appear within the conversation. There is no government-site tab in the UI.

Exam/year choices are fetched from the official `examDetails` endpoint. A2UI selects an exam first, then offers its exact year labels. A requested year that is not offered is left unselected with an explanatory notice; no year is silently substituted. Composite labels are preserved. Metadata errors stop preparation rather than supplying guessed choices, and lookup start rechecks offered values.

For a protected lookup, request the examination form from the service panel or agent. The form submits exam, year, and index directly to Go without putting the index into chat. The MCP `doenets_start_exam_lookup` tool remains available for explicit tool clients; values entered in ordinary chat are visible to the selected AI provider. The server returns the lookup card immediately after a successful tool call, without asking the model to generate a follow-up response. Each lookup runs as a job. Its pending human step carries the official public hCaptcha sitekey. A native widget renders directly in the chat, and the user completes it there. Its response token is sent only to `POST /api/jobs/{id}/step`. Go submits the index and token to the fixed official results endpoint, validates the returned candidate and year, and returns a result card. No hCaptcha account secret is needed on our server because the official endpoint performs verification.

The UI's HTTP routes reuse exam choices for one minute and public listings for five. The chat agent, MCP tools and lookup start always read the live service. See [docs/performance.md](docs/performance.md).

Tokens never go into AI messages, saved chat history, or application logs. Expired/rejected verification resets the native widget and allows a fresh challenge on the same lookup. HTTP 429 and 5xx responses are shown as service failures, with their status, instead of being assumed to be CAPTCHA errors. Other HTTP refusals stop the lookup with a clear message. Widget network/expiry errors offer a local retry without sending another results request. Expired lookup sessions stop verification and request a new lookup. Duplicate submissions are rejected while a request is running or after completion. Results are displayed only when the returned year and index match the request. The official endpoint serves published results and may not provide the historical year requested; a mismatch is reported rather than showing a different year's grades.

Jobs use unguessable IDs and are stored in the database, so they survive a backend restart. An unanswered step expires after ten minutes. The job's private input (the index number) and its result are stored encrypted with the vault key; the private input is deleted when the job finishes, and finished jobs are deleted after a day. Captcha answers are never stored. The agent reads only a job's status and a safe summary, with `get_job_status`.

The public sitekey and endpoint behavior were confirmed by a user-completed local compatibility test. Automated tests use fixtures; they do not solve real CAPTCHA challenges. The integrated native flow has been checked through widget loading, not a second genuine candidate submission. Production domains, IP arrangements, sitekey changes, and official service changes still require validation.

In browser mode, the worker keeps the official page alive and forwards human interaction to a clipped CAPTCHA screenshot. Screenshot images are not sent to the model. Neither mode needs additional model calls for CAPTCHA submission or result-card rendering.

## MCP

The Go server exposes Streamable HTTP MCP at **http://127.0.0.1:8080/mcp**. Connect a compatible MCP client to that URL. There is no separate MCP server process to start.

Available tools:

| Tool | Behavior |
| --- | --- |
| `discover_government_services` | Find services by need (free text), category and language; connected services first, guidance-only services with their official link |
| `plan_service_task` | Steps, inputs, human steps and official link from the service's metadata |
| `get_service_form` | Request the validated A2UI surface of a connected service |
| `show_sensitive_value` | Not available yet; always reports that the value cannot be shown |
| `doenets_get_exam_options` | Current official exam names and exact offered year labels |
| `doenets_list_exam_services` | Exam categories currently offered by the official metadata |
| `doenets_get_exam_service` | Instructions for an exam |
| `doenets_start_exam_lookup` | Start the configured native/browser workflow with `exam`, `year`, and `indexNumber` |
| `doenets_get_exam_lookup` | Read lookup state using the returned capability `id` |
| `doenets_list_sections`, `doenets_read_content` | Public Department content |

The first four are core tools. Every other tool belongs to a connector and is named `<agency>_<action>`; see [backend/internal/connectors/README.md](backend/internal/connectors/README.md) to add one.

ADK consumes this same MCP server using the official Go SDK's in-memory transport. Its tool definitions and handlers are not duplicated as separate function tools. The browser registers no agent tools: the agent reaches government sites only through this server.

Useful references: [MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk) and [ADK MCP integration](https://google.github.io/adk-docs/tools-custom/mcp-tools/).

## API

| Endpoint | Purpose |
| --- | --- |
| `GET /api/health` | Configured provider mode; not a provider connectivity check |
| `POST /api/chat` | Alternating `messages` and optional selected `documentIds`; returns `message`, `mode`, optional `jobId` and `a2ui` |
| `GET /api/services?need=&category=&language=` | Service discovery: connected and guidance-only services |
| `GET /api/services/{id}/plan?task=&language=` | Task planning |
| `POST /api/services/{id}/form` | Examination A2UI form |
| `GET/PUT/DELETE /api/chats[/id]` | Owner-scoped history |
| `GET/POST /api/documents`, `GET/DELETE /api/documents/{id}` | Private documents and extraction |
| `GET /api/documents/{id}/content` | Original document download |
| `GET/POST /api/credentials`, `DELETE /api/credentials/{id}` | Protected credentials; metadata responses only |
| `GET /api/exam-options` | Official exam/year choices, source and fetch time |
| `GET /api/services/exams` | Currently offered exam categories |
| `GET /api/services/exams/{exam}` | Instructions |
| `POST /api/jobs` | Start a job: `{serviceId:"exams",input:{exam,year,indexNumber}}` |
| `GET /api/jobs/{id}` | Job status, pending human step, progress and (owner only) result surface |
| `POST /api/jobs/{id}/step` | Answer the pending step: `{type:"token",token}` for hCaptcha, or `{type:"click",x,y,viewportId}`, `{type:"key",key}`, `{type:"text",text}` for the browser challenge; never an MCP tool |
| `GET /api/jobs/{id}/step/image` | Browser mode: challenge PNG as base64, dimensions, and viewport ID |
| `DELETE /api/jobs/{id}` | Close the job and release any browser session |

Chat accepts up to 21 alternating messages ending with a user message, 8,000 bytes per message, and a 64 KiB request body. The frontend sends the latest ten exchanges and current question. Conversations and their latest lookup/result card are saved in owner-scoped Postgres storage only; the browser stores no message text. Use the Chats menu to reopen or delete a conversation. New chat preserves the previous conversation. Verification images are kept in memory only; reopening an active lookup fetches a fresh image. Pending lookups expire after ten minutes and survive a backend restart (a browser-worker restart still ends them); saving a chat does not extend their lifetime. If the server is unreachable the UI says chat sync is unavailable and nothing is kept on the device.

## Checks and build

```sh
make check
make build
```

The optional browser adapter dependencies and Chromium must be installed to run its fixture tests with `make check`. Checks cover native result validation, token retry and duplicate handling, expiry, redirect protection, MCP initialization/discovery/calls, ADK tool execution and history, HTTP validation and worker errors, browser-worker fixtures, and frontend A2UI and coordinate behavior. Build output is `frontend/dist/` and `backend/bin/server`. Go serves the API only; the production frontend image serves the static build with nginx.

## Data and deployment

This is a loopback-only development prototype with anonymous browser ownership, not user accounts. `DATA_DIR` defaults to the ignored `.govai-data` directory and holds `vault.key` and, with the local blob store, private uploaded documents; chats, sessions, jobs and credentials live in Postgres (`DATABASE_URL`, run by the compose stacks). Back up the database and `vault.key` together and keep both private. Data kept in the earlier SQLite file is not carried over. HTTP lookups are bound to the browser session that started them; external MCP lookup IDs remain private capabilities. No application chat-content or API-key logging is intended.

Protected credentials go directly to the vault endpoint, never into chat or agent context. Only metadata is returned; there is no plaintext read endpoint or model tool. Arbitrary secrets pasted in ordinary chat/documents are not automatically filtered. PDF/image upload invokes the configured AI for extraction; selected extracted text is included in chat. Public deployment needs authentication, quotas, HTTPS, retention controls, and production key management. Examination retrieval is connected; other government services expose planning guidance only. See [docs/architecture.md](docs/architecture.md). Deploying to Cloud Run: [docs/deploy.md](docs/deploy.md).

## DoENETS public information

Open **Government services** to load a server-generated A2UI form inside chat. The shared renderer uses its section choices, search field, language choices, and allowlisted action to retrieve public information or open the protected examination form. The controls use these backend routes, which the agent's MCP tools share:

- `GET /api/doenets/form` (A2UI service browser)
- `GET /api/doenets/sections`
- `GET /api/doenets/content?section=news&language=en&limit=20&query=`

The section catalog identifies public retrieval, protected candidate lookup, and external-only workflows. It does not imply every transaction on the official website can be completed by GOVAI. The public adapter never accepts arbitrary URLs or performs official-site submissions.

Official resource links in assistant messages and public-service results also display file cards with filename, format, and Download. PDF cards offer an on-demand inline preview with a download fallback. Files are relayed through `GET /api/doenets/file?url=...` (`download=1` for attachments), restricted to official `/images/resources/` paths. The relay allows PDF, DOC/DOCX, XLS/XLSX, and PPT/PPTX, caps transfers at 20 MiB and eight seconds, and serves only verified PDFs inline. Preview bytes are never added to model context or saved chat history. Embedded PDF rendering requires browser support.
