# Architecture

GOVAI implements the supplied layers as a local development application. Examinations are the connected government service. Inland Revenue, Police, and Registrar entries support discovery and planning only; no authenticated transaction is simulated.

```mermaid
flowchart TD
  User[Citizen] --> UI[Svelte chat and validated A2UI forms]
  UI --> API[Go API and owner session]
  API --> ADK[ADK agent and configured AI provider]
  ADK --> MCP[MCP service discovery and task planning]
  MCP --> Router[Government service router]
  Router --> Exams[Native exam API adapter]
  Router -. Optional browser mode .-> Browser[Playwright adapter]
  UI -->|Human CAPTCHA response| Exams
  Exams --> Official[Official results endpoint]
  API --> Docs[Document extraction]
  Docs --> Data[Postgres and the document blob store]
  API --> Data
  UI -->|Protected fields directly| Vault[Local encrypted credential vault]
  Vault -->|Trusted connector callback only| Router
```

## Protected input boundary

The vault is an application boundary, not a required cloud product. Username/password inputs remain in the protected component, go directly to `/api/credentials`, and are cleared after a successful save. Responses and lists contain only credential ID, service ID, label, and creation time. AES-GCM ciphertext is stored in Postgres; the local key file is private to the application. The trusted connector API can decrypt inside a callback. No HTTP endpoint or model tool reads plaintext credentials, and no government login connector currently consumes them.

Examination form index numbers go directly to `/api/jobs`; the form data is not echoed into synthetic chat or saved A2UI data. Human CAPTCHA tokens go directly to the job step endpoint and never pass through MCP or the AI, and are never stored. Arbitrary sensitive material pasted into ordinary chat or uploaded documents is not automatically detected or protected from the selected AI provider. PDFs/images are sent for AI extraction at upload; selected extracted document text is sent with chat.

## Data and ownership

`DATA_DIR` defaults to `.govai-data` and holds `vault.key` and the local document blob store; metadata is in Postgres (`DATABASE_URL`). Keep this directory private and back up the key with the database. Losing the key makes saved credentials unreadable. Do not commit it. Chats are persisted on the server only; the browser keeps just the id of the open chat, language and theme, and deletes any chat text an earlier version cached. If the server is unreachable the UI shows a sync notice and does not fall back to local copies.

An anonymous HttpOnly SameSite cookie establishes an owner. Chats, documents, credentials, and jobs are scoped to that owner; a job the agent starts is claimed by the user whose chat started it. This is local browser isolation, not account authentication or cross-device identity. Clearing cookies loses access to that owner's server records. Jobs (Contract 2, `backend/internal/jobs`) are stored in the database with their private state encrypted, so they survive a restart and can be served by any replica that shares the database. A job waits on at most one human step (captcha, texted code, confirm, payment handoff); an unanswered step expires after ten minutes.

## Integration limits

The agent reaches government sites only through GOVAIMCP, the Go MCP server. It exposes reusable tools, ADK consumes them using the SDK's in-memory transport, and outside MCP clients use the same server at `/mcp`. The browser registers no agent tools. GOVAIMCP is built from the connector registry in `backend/internal/connectors`: four core tools (discovery, planning, forms, sensitive values) plus each connector's `<agency>_<action>` tools. Services without a connector are listed for discovery as guidance with their official link. Service plans identify required inputs and adapter availability; they do not claim unavailable integrations work. Dynamic forms accept only the implemented A2UI Basic catalog subset and allowlisted actions, with no arbitrary HTML, scripts, or secret values in model state.

Native retrieval uses no browser worker. The human completes the native hCaptcha widget, then Go calls a fixed official endpoint and validates the matching candidate/year. Optional browser mode runs on the general browser worker (`browser-adapter/`: one script per site, jobs with human steps; see its README), which forwards human interaction to a clipped challenge. Neither CAPTCHA mode adds model calls for submission or result-card rendering. Fixture tests do not establish live CAPTCHA compatibility or production reliability.

Before public deployment, add authenticated users, HTTPS, quotas, retention controls, an external key-management strategy, and validated service-specific connectors. Local encrypted storage is not a production cloud vault.

## DoENETS service layer

Public content is fetched by a bounded Go adapter from fixed official sources, then displayed as escaped text in chat with official resource links. Candidate identifiers, credentials, and CAPTCHA tokens stay in the existing protected flows.

The service panel calls the same HTTP adapter that the agent's MCP tools use. Authenticated applications, complaints, certificate ordering, payments, and unverified result workflows are not executed by the public-content adapter. Retrieved public cards are temporary view state and are not copied into stored conversations.

Surfaces are A2UI v1.0: one `createSurface` message creates a surface, and `updateComponents`, `updateDataModel` and `deleteSurface` change it in place (picking another examination updates the same form: year list, index rule and hint; `lib/a2ui/updates.ts` folds the updates onto the saved snapshot, so a reload shows the latest form), `@path` bindings, `@checks` validation and the Basic catalog v1. The Go builder in `internal/a2ui` is the only producer and `a2ui.Validate` gates every surface it builds. In the browser, `lib/a2ui/parser.ts` is a fail-closed policy layer that drops unknown components, keys, checks, events and surface ids; `lib/a2ui/runtime.ts` then runs accepted surfaces on `@a2ui/web_core` (loaded on demand), and thin components in `components/a2ui/` draw them. Surfaces saved in the v0.9.1 format are no longer rendered and are dropped when a chat is restored.

Service discovery controls are generated by the backend as an A2UI Basic catalog surface. The shared renderer accepts only the examination and service-browser binding/action profiles; there is no separate hardcoded DoENETS service form. Opening Government services and the agent's `get_service_form` tool with `serviceId` `doenets` display the same in-chat surface.

For candidate lookups, MCP `get_service_form` accepts only known public context (`exam` and `year`). It computes `requiredFields` and `missingFields`, then returns an A2UI surface containing inputs only for missing values. Known public values remain in the trusted form model. The index field always stays protected and local; there is no intent-keyword shortcut or model-generated HTML. The shared renderer validates and renders the returned controls before submission to the lookup API.

Completed owner-scoped lookup responses also carry an optional read-only A2UI result surface, generated from the verified result by the Go HTTP layer. Result surfaces use only text and layout components, with no input bindings or actions. They are kept out of MCP status responses and model context. Limits are 50 subjects, 200 components, 4,000 bytes per text value, and 128 KiB per surface; an oversized result keeps its structured data without the optional surface. Existing saved results without a surface remain available through the legacy saved-result display.

Exam and year choices are fetched from the official results portal's `examDetails` metadata. The model and A2UI use the same offered values, preserving composite labels such as `2025(2026)` exactly. Selecting an exam prepares the next A2UI surface with its year options. An unavailable requested year is not replaced by another value: the form explains the mismatch and leaves the year unselected. Metadata failures do not produce guessed options. The trusted lookup API revalidates offered exam/year membership before allocating verification state.
