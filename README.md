<p align="center">
  <img src="frontend/src/assets/govai-wordmark.webp" alt="GOVAI" width="20%">
</p>

<p align="center">
  <em>Digitalizing Sri Lankan Government with an Agent-First Framework</em>
</p>

<p align="center">
  <img src="assets/GovAI-Banner.webp" alt="GOVAI banner" width="100%">
</p>

## What it does

GOVAI brings government-service discovery, public information, guidance, and selected supported tasks into a chat interface. Connected services include identity-card information, tax guides, education circulars, emergency updates, and examination services. What you can do varies by agency: some integrations provide information, while a smaller number support interactive tasks.

## Example use cases

These examples reflect current connectors. The exact information comes from each agency's public service and may change; a connected information service does not mean GOVAI can submit applications or complete every agency transaction.

### 1. Department of Examinations: check results

> “Help me check my examination results.”

Choose an exam and year offered by the official service, enter the index number in the protected form—not in chat—and complete the CAPTCHA yourself. GOVAI only displays a matching result from the official service.

### 2. Department for Registration of Persons: NIC requirements

> “What are the requirements for applying for a first NIC?”

GOVAI can retrieve public requirements, fees, service rules, and available forms from the Department's published information. It does not collect an NIC number or submit the application; applications are made in person through a certifying officer.

### 3. Inland Revenue Department: tax information

> “Find IRD's published tax guides and notices, and show any due dates it lists.”

GOVAI can retrieve public guides, notices, and due dates from IRD. Dates are reported as published and may already have passed; GOVAI does not calculate deadlines. Check the official tax calendar linked by IRD for the current schedule. RAMIS logins, returns, and payments are not connected.

### 4. Ministry of Education: search circulars

> “Find Ministry of Education circulars with ‘school admission’ in the title.”

GOVAI can search circular titles and return the published circular number, issue date, page, and available official PDF links. It searches title words rather than the full text of every circular.

### 5. Disaster Management Centre: check public updates

> “Show DMC warnings or situation updates that mention my district.”

GOVAI can list matching items from the DMC's public warning and news feeds. District matching uses English titles and summaries, so some Sinhala- or Tamil-only items may not appear. An empty list does not mean an area is safe—check the [DMC](https://www.dmc.gov.lk/) and call 117 for emergency information.

## Features

- **Government-service discovery:** Find connected services and guidance-only services by need, category, and language.
- **Public agency information:** Browse service-specific information from connected agencies, including NIC requirements, tax guides, education circulars, and emergency updates.
- **Supported tasks:** Use interactive forms for the tasks that are connected, including the examination results example above.
- **Chat and saved conversations:** Reopen or delete saved conversations.
- **Forms and documents:** Complete supported forms in chat and ask questions about text extracted from uploaded documents.
- **Privacy protections:** Protected fields and local privacy checks help keep sensitive information out of chat.

## Technology and architecture

| Area                | What it uses                                                                |
| ------------------- | --------------------------------------------------------------------------- |
| Web app             | Svelte 5 and TypeScript                                                     |
| API and assistant   | Go API with a Google ADK agent                                              |
| Service connections | Go connectors for official public sources and supported tasks               |
| Tool integration    | A Streamable HTTP MCP server exposes service tools to compatible clients    |
| AI providers        | Gemini or OpenRouter; demo responses are available without a provider key   |
| Storage             | Postgres for conversations and service jobs                                 |
| Privacy checks      | Optional local PII models; raw text is not sent to an LLM for PII detection |
| Browser support     | Optional Playwright worker for browser-based service flows                  |

## Quick start

### Docker development stack

Requirements: Docker Compose. For the full local privacy checks, build the optional models first (this can take 20–40 minutes):

```sh
make pii-models
```

Then start the live-reload stack:

```sh
docker compose -f docker-compose.dev.yml up --build --watch
```

Open [http://127.0.0.1:5173](http://127.0.0.1:5173). No API key is required to start; without one, chat uses labelled demo responses. Public agency information remains available.

To skip the optional models for a demo, use `PII_MODELS=off make dev`. This provides reduced privacy checks. See [docs/pii-models.md](docs/pii-models.md).

### Local development

Requirements: Node.js 22.18+, Go 1.26.10+, and Postgres.

Install dependencies from the repository root:

```sh
cd frontend
npm ci
cd ../backend
go mod download
cd ..
```

Optionally copy the example environment file and configure an AI provider in `.env`:

```sh
cp .env.example .env
```

Keep API keys server-side. `AI_PROVIDER=gemini` uses `GOOGLE_API_KEY` and `GEMINI_MODEL`; `AI_PROVIDER=openrouter` uses `OPENROUTER_API_KEY` and `OPENROUTER_MODEL`.

Start the backend and frontend in separate terminals:

```sh
make backend
```

```sh
make frontend
```

Open [http://127.0.0.1:5173](http://127.0.0.1:5173). The frontend proxies `/api` to Go at `127.0.0.1:8080`.

## Privacy and limitations

- Enter sensitive information only through its protected flow, not ordinary chat; chat text is visible to the selected AI provider.
- Human verification challenges are completed by the user. GOVAI does not solve or bypass them.
- Agency information comes from official sources. GOVAI reports when information is unavailable instead of guessing.
- The project is a loopback-only prototype with anonymous browser ownership, not user accounts. It is not ready for public deployment; public use needs authentication, quotas, HTTPS, retention controls, and production key management.
- Credentials use a protected storage flow. Arbitrary secrets pasted into chat or documents are not automatically filtered.
- PDF and image extraction invokes the configured AI provider. Selected extracted text is included in chat.

See [docs/agencies.md](docs/agencies.md) for the current service coverage.

## Run checks and build

```sh
make check
make build
```

`make check` runs backend, frontend, end-to-end, and browser-adapter checks. The browser-adapter fixture tests require its dependencies and Chromium. Backend tests use a throwaway database in the test stack. `make build` builds the frontend and Go server.

For frontend-only checks:

```sh
cd frontend
npm run check
npm test
npm run build
```

## MCP server

The Go server exposes Streamable HTTP MCP at `http://127.0.0.1:8080/mcp`. Connect a compatible MCP client to this URL; no separate MCP process is required. The GOVAI assistant uses the same server for service discovery, task planning, forms, and connected agency tools.

See [backend/internal/connectors/README.md](backend/internal/connectors/README.md) to add a service connector.

## API reference

The HTTP API is served by the Go backend at `http://127.0.0.1:8080`. Common endpoints:

| Endpoint                                      | Purpose                                                |
| --------------------------------------------- | ------------------------------------------------------ |
| `GET /api/health`                             | Check the configured provider mode                     |
| `POST /api/chat`                              | Send a chat message and optional selected document IDs |
| `GET /api/services?need=&category=&language=` | Discover services                                      |
| `GET /api/services/{id}/plan?task=&language=` | Get steps and inputs for a service task                |
| `POST /api/services/{id}/form`                | Request a supported service form                       |
| `GET/PUT/DELETE /api/chats[/id]`              | Read, save, or delete chat history                     |
| `GET/POST /api/documents`                     | List or upload documents                               |
| `GET/DELETE /api/documents/{id}`              | Read document metadata or delete a document            |
| `POST /api/jobs`                              | Start a supported service task                         |
| `GET /api/jobs/{id}`                          | Check task status and any pending user action          |
| `POST /api/jobs/{id}/step`                    | Submit a response to a pending user action             |

Agency-specific routes and supported fields can vary. See [docs/agencies.md](docs/agencies.md) for current coverage.

## Developer resources

- [Architecture](docs/architecture.md)
- [Agency coverage](docs/agencies.md)
- [Browser integration](browser-adapter/README.md)
- [Deployment](docs/deploy.md)
- [Contributor guide](AGENTS.md)
