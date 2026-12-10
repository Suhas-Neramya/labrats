# GOVAI PoC: spec

Source: the wayfinder map [GOVAI full product](map.md) (all 13 decisions resolved) and the planned architecture diagram, 2026-12-08. Terms follow [GLOSSARY.md](GLOSSARY.md).

## Problem Statement

Sri Lankan citizens and businesses deal with dozens of separate government portals. Each has its own forms, its own identity checks (NIC plus a texted code, issued PINs, captchas) and its own language support, and several are slow, broken or hard to find. People don't know which agency handles their need, what documents they need, or how to finish the process online.

GOVAI today connects only one agency (Department of Examinations results). Its discovery and planning tools are stubs. Its forms are hand-built for that one service. Sensitive values typed into the chat, such as an NIC number, go to the AI provider unmasked. Data lives on one machine.

## Solution

A proof of concept of the full architecture: one chat assistant, in English, Sinhala and Tamil, that works across a first set of 10 government services (Wave 1), with every layer of the diagram working end to end. More connectors follow the same template after the PoC. It reaches them through **GOVAIMCP**, our own MCP server, where every agency is a **connector** exposing tools.

- The agent finds the right service, explains what's needed, and shows a form built for that service.
- It runs the lookup or application on the official site. Whenever only a person can do a step (a captcha, a texted code, a confirmation, a payment), it hands that step back to the user.
- Sensitive values are replaced with **placeholders** before the main model sees them, and swapped back only inside our backend.
- Saved portal passwords live in an opt-in vault the AI never reads.
- The app runs on GCP (Cloud Run plus Cloud SQL).

## User Stories

**Finding services**

1. As a citizen, I want to describe my problem in my own words, so that GOVAI tells me which agency and service handles it.
2. As a citizen, I want to see which services GOVAI can do for me and which it can only explain, so that I know what to expect.
3. As a citizen, I want a step-by-step plan for a service (documents, fees, offices, timing), so that I'm prepared before I start.
4. As a citizen, I want to browse government services by category, so that I can find things I didn't know existed.
5. As a Sinhala or Tamil speaker, I want every answer, form and status message in my language, so that I can use the service without English.

**Public information**

6. As a citizen, I want current disaster and weather warnings for my district, so that I can stay safe.
7. As a parent or teacher, I want the latest Ministry of Education circulars and notices, so that I don't miss deadlines such as Grade 1 admissions.
8. As a job seeker going abroad, I want to check whether a foreign employment agency is licensed, so that I avoid fraud.
9. As a citizen, I want to find my Grama Niladhari officer and their contact details, so that I can get certifications.
10. As a citizen, I want the requirements, forms and one-day service rules for an NIC, so that my NIC application is right the first time.
11. As a taxpayer, I want IRD tax guides and filing deadlines, so that I file on time.

**Lookups and status checks**

12. As a student, I want my A/L, O/L or Grade 5 results, so that I don't have to fight the exam site.
13. As an Aswesuma beneficiary, I want my status and the update or appeal steps, so that I keep receiving benefits.

**Applications**

14. As a citizen, I want to request a certified copy of a birth, marriage or death certificate, so that I don't have to visit an office.

**Human steps in automated flows**

15. As a user, I want to solve a captcha myself inside the chat when a portal requires one, so that GOVAI can carry on without a workaround.
16. As a user, I want to type the code a portal texts me into the chat, so that the portal can verify me.
17. As a user, I want to confirm before GOVAI submits anything on my behalf, so that nothing is filed without my approval.
18. As a user, I want to be sent to the official payment page when a service needs payment, so that I pay the agency directly.
19. As a user, I want to see live progress while GOVAI works on a portal, so that I know it hasn't stalled.
20. As a user, I want clear errors when a portal is down or has changed, plus the official link, so that I'm never stuck.

**Forms**

21. As a user, I want the agent to show a form for the service I asked about, already filled in with what I've told it, so that I only type what's missing.
22. As a user, I want form fields checked before submission (formats, required fields), so that the portal doesn't reject me.
23. As a user, I want multi-step services shown one step at a time, so that long forms stay manageable.

**Privacy**

24. As a user, I want my NIC, passport, phone, exam index, vehicle, TIN and bank numbers hidden from the AI, so that the AI provider never stores them.
25. As a user, I want names and addresses in my messages hidden from the AI too, so that personal details stay private.
26. As a user, I want to ask "what was my student ID?" and see it, so that I don't have to remember it, without the AI ever seeing it.
27. As a user, I want sensitive values in uploaded documents masked before the AI reads them, so that uploads are safe too.
28. As a user, I want to save a portal password once and have GOVAI use it without the AI seeing it, so that I don't retype it.
29. As a user, I want to delete my saved passwords, documents and chats, so that I control my data.
30. As a user, I want my message not sent at all if masking fails, so that nothing leaks by accident.

**Chats and continuity**

31. As a guest, I want my chats, documents and saved values kept on this device's session without signing up, so that I can start straight away.
32. As a user, I want to come back to an earlier chat and continue a pending application, so that I don't start over.

**Team and operations**

33. As a developer, I want to add a new agency by writing one connector that follows a template, so that coverage grows quickly.
34. As a developer, I want every pull request checked by CI, so that `development` stays green.
35. As the team, I want one-command deploys to GCP, so that shipping is routine.

## Implementation Decisions

### Architecture (the diagram, made concrete)

- **UI**: Svelte chat app with an A2UI v1.0 renderer. The frontend never calls a government site directly.
- **Agent**: Google ADK with Gemini (OpenRouter as a fallback provider). Every message passes through masking before it reaches the agent.
- **GOVAIMCP**: our own MCP server, in the backend process. ADK reaches it through the in-memory transport, and it is also served over HTTP at `/mcp` for outside MCP clients. It is built from a registry of connectors. The WebMCP approach is removed completely.
- **Service router**: chooses the connector and access mode for a service. Discovery and planning read from the registry, not from hand-written stubs.
- **Browser worker**: a general Playwright service, used by connectors whose sites need JavaScript. One script per site. It sends a normal desktop browser User-Agent.
- **Data**: Postgres (Cloud SQL) for metadata and Cloud Storage for document files. The vault and placeholder store keep today's AES-GCM encryption, with the key in Secret Manager.
- **Hosting**: GCP asia-south1 (Mumbai), on Cloud Run for the backend, frontend and browser worker.
- **Identity**: guest only. The existing anonymous owner cookie owns all data: chats, documents, vault entries, placeholders and jobs.

### Contract 1: Connector and registry

Every agency is one connector module. The type shape below is a decision, not working code:

```go
type Connector interface {
    Agency() Agency       // id ("ebmd"), names in en/si/ta, home URL, access notes
    Services() []Service  // catalog entries this connector covers
    Tools() []Tool        // MCP tools; each name is "<agency>_<action>"
}

type Service struct {
    ID, AgencyID   string
    Title, Summary I18n             // en/si/ta
    Category       string           // one of the fixed discovery categories
    Kind           ServiceKind      // info | lookup | application | booking | status
    Connected      bool             // false = guidance + official link only
    Inputs         []InputSpec      // what the user must provide
    HumanSteps     []HumanStepKind  // captcha_image | captcha_click | otp | confirm | payment_handoff | upload
    Steps          []I18n           // plan shown by plan_service_task
    OfficialURL    string
    Keywords       []string         // words people use; discovery matches them
}

type Tool struct {
    Name, Description string
    InputSchema       *jsonschema.Schema  // drives the generated form (Contract 4)
    Handler           func(ctx context.Context, in map[string]any) (Result, error)
}

type Result struct{ Data any }  // what the agent sees; never private results

// Optional: a connector with trusted forms; get_service_form calls it.
type FormProvider interface {
    ServiceForm(ctx context.Context, serviceID string, in map[string]any) (Result, error)
}
```

As built in T02: the types live in `backend/internal/connectors/contract`, and `contract.NewTool` infers a tool's schema from a Go input struct. A connector's service replaces the guidance-only inventory entry with the same ID, so connectors use the IDs in `backend/internal/connectors/inventory.go`.

- The registry holds every connector. GOVAIMCP registers their tools at startup, plus four core tools:
  - `discover_government_services` (filter by need, category, language)
  - `plan_service_task`
  - `get_service_form`
  - `show_sensitive_value`
- A connector handler never receives placeholders. GOVAIMCP's dispatcher unmasks arguments (Contract 3) before calling the handler.
- Handlers decide access per site: native HTTP or the browser worker. The core doesn't care which.
- Results the agent may see go in the tool result. Private results, such as someone's exam results or a certificate number, go only to the UI as an A2UI surface (the existing trusted-A2UI path), and the agent gets a status line.
- DoENETS moves onto this contract first and becomes the reference connector.

### Contract 2: Jobs and human steps

Any flow that touches a portal more than once, or needs a person, runs as a **job**. This generalises today's pending-lookup flow (start, poll, captcha, input). Type shape (a decision):

```go
type Job struct {
    ID, OwnerID, ServiceID string
    Status    JobStatus     // running | needs_input | done | failed | expired
    Pending   *HumanStep    // set when Status == needs_input
    Progress  []I18n        // short step log shown in the UI
    Summary   string        // safe for the agent, masked
    Surface   []json.RawMessage // private A2UI result for the UI only
}

type HumanStep struct {
    Kind      HumanStepKind // captcha_image | captcha_click | otp | confirm | payment_handoff | upload
    Prompt    I18n
    ImageURL  string        // captcha screenshot, served by the backend
    URL       string        // payment_handoff: the official payment page
    ExpiresAt time.Time
}
```

- A connector tool starts a job and returns its ID straight away, plus a progress surface.
- The frontend drives the job through the jobs HTTP API (get the status, answer the pending step).
- The agent can read the job's status and safe summary through the agent-facing job tool. It never sees captcha answers, OTPs or private results.
- Captcha answers and OTPs live in memory only until they're forwarded. They are never stored or logged.
- Jobs are stored in Postgres, not in process memory, so they survive restarts and work across replicas. Today's in-memory maps go away.
- Every submit to a portal needs a `confirm` step first, unless the connector is read-only.

As built in T03: the types and `jobs.Manager` live in `backend/internal/jobs`. A connector registers a `jobs.Flow` per service (Start, Answer, Refresh, Image, Cancel); the flow keeps its private inputs in an opaque state blob that storage encrypts. `HumanStep` also has `Widget` for challenges the UI renders itself (hCaptcha). The agent-facing tool is the core tool `get_job_status`. The jobs API is `POST /api/jobs`, `GET /api/jobs/{id}`, `POST /api/jobs/{id}/step`, `GET /api/jobs/{id}/step/image` and `DELETE /api/jobs/{id}`.

Contract 2 note (T23, Suhas, 2026-12-09): a job may end at "submitted, awaiting officer approval" when the agency sends the payment link later by SMS. The job's summary says so, the result card links the official payment page as guidance, and the job has no `payment_handoff` step; `payment_handoff` stays for flows where the portal shows a payment link on screen. A pending step is stored unencrypted, so a `confirm` prompt carries a masked read-back (no names, last four characters of NIC and phone) and never the portal's own summary. A connector that makes a portal send an SMS (eBMD Send PIN) starts only from a submitted form (`a2ui.FromForm`), never from the agent, and rate-limits per owner and per phone. Tool calls the built-in agent makes carry the owner and chat in their context (`masking.ScopeFrom`); outside `/mcp` clients carry none.

### Contract 3: Masking

```go
type Masker interface {
    Mask(ctx context.Context, scope Scope, text string) (masked string, err error)
    Unmask(ctx context.Context, handle string) (Value, error)
    UnmaskArgs(ctx context.Context, args map[string]any) (map[string]any, error)
}
type Scope struct{ OwnerID, ChatID string }
type Value struct{ Kind PIIKind; Text string; OwnerID, ChatID string }
```

- **Detection, layer 1**: Go rules for NIC (old 9 digits + V/X and new 12 digits, with date-of-birth and day-of-year checks), phone (Sri Lankan formats), passport, exam index (with context), vehicle number, TIN and bank account (with context). It also links an NIC in its old and new forms to one placeholder.
- **Detection, layer 2**: local models, run in an internal-only sidecar container. A binary gate (our fine-tuned XLM-R, int8 ONNX; score at or above 0.05 means "may hold personal data", tuned for at least 99% recall) decides per text whether to run the extractor (`Ramosh99/mixcode_pii_detector_v3`, XLM-R, fp32 ONNX), which finds names, addresses, dates and other personal values. The models see the raw text, and nothing outside the deployment does: no text goes to an LLM for detection. Layer 1 runs on every message regardless of the gate. The two sets of spans are unioned, and layer 1's type wins for IDs (the extractor often mislabels them). Year labels such as `2025(2026)` and existing placeholders are never masked. Long texts (documents) are split into overlapping token windows.
- **Placeholders**: `⟦pii:<kind>:<random 128-bit id>⟧`. They are random, not hashes, so they can't be reversed. The same value in the same chat reuses its placeholder. Mappings are stored encrypted (AES-GCM, like the vault), scoped to the owner and chat.
- **Capability handles**: placeholders and vault handles are unguessable. GOVAIMCP can unmask from the handle alone, so the MCP transport doesn't need to carry who the user is. The HTTP endpoints that show values to a user still check the owner.
- **Where masking applies**: every user message before the runner, every document's extracted text before it enters the context, and saved chats (only placeholders are stored).
- **Rehydration**: the GOVAIMCP dispatcher calls `UnmaskArgs` before every connector handler. `show_sensitive_value` returns an A2UI surface with a protected binding; the frontend fetches the value from the backend for the owner, so it never passes through the model.
- **Failing closed**: if either detection layer fails (models not loaded, not ready, timed out, or an answer the backend cannot read), the message is refused with "Privacy check is unavailable" and a retry prompt. Nothing unmasked is ever sent. Only an explicit `PII_MODELS=off` (local development) runs layer 1 alone.

### Contract 4: A2UI forms

- Both sides move to A2UI v1.0: `createSurface`, `@path` bindings, `@checks` validation, the Basic catalog.
- **Live surfaces**: a surface is created once and then changed in place with `updateComponents`, `updateDataModel` and `deleteSurface` on the same `surfaceId`. The backend answers a field change for a surface the client names (for example a new examination: year list, index rule and hint) with updates for that surface, not a new form. The client drops updates that do not come from the trusted tool-result path or that name a surface it does not hold.
- **Backend**: a Go builder and validator. `FormFromTool(tool, prefill, lang)` turns a tool's JSON Schema into a v1.0 form. **Forms**: the model never writes raw A2UI; it only picks a tool and sends prefill values, which are already masked.
- **Agent-composed result layouts** (changed 2026-12-09, replaces "the model never writes A2UI" for result cards only): the agent may design the layout of a private result card by calling `compose_surface` with a component tree. Rules:
  - The agent learns only the shape of the result from `describe_result_schema` (paths, types, meanings), never a value. It composes before the lookup exists, so no private value can reach it.
  - The tree is a flat list rooted at a Column `root`, using only Column, Row, Card, List, Divider and Text. At most 60 components and depth 8. Values appear only as `@path` bindings to the schema's paths; list items are bound with a `List` template over `/result/subjects` and the relative paths `subject` and `grade`. Literal text is limited to labels (60 bytes, no long digit runs) and must not repeat a result value. No buttons, actions, images or function calls.
  - The server validates the tree, keeps it for the owner's next lookup, and binds the verified result into the data model when the lookup completes (`createSurface` with `dataModel.result`). The tree never reaches the browser unbound, and the values never reach the model.
  - Fail closed: an invalid tree, a bind failure or no composition falls back to the built-in result layout. A result card always stays under its own message; a new result never replaces an earlier one.
  - The frontend policy layer accepts the same components, paths and data shape for result surfaces only, from the trusted lookup path. Result surfaces are static: updates to their data model are refused.
  - Applies to the exam result first. Other results add their own schema; forms are unchanged.
- **Field types**: schema keywords map to components and checks (string/enum/pattern/format/minLength → TextField, ChoicePicker or checks).
- **Protected fields**: the schema extension `x-govai-protected: "secret" | "sensitive"` turns a field into a **ProtectedField**.
  - Secret values (passwords) go to the vault.
  - Sensitive values (NIC and the like) go to the placeholder store.
  - In both cases the field posts its value straight to the backend, and only a handle goes into the data model.
- **Multi-step**: a tool can declare steps, and the builder emits one surface per step.
- **Submission**: a submitted form calls the tool directly through a form-action HTTP endpoint, without a model round-trip. The job or result surface comes back to the UI. A short masked note is added to the chat so the agent knows what happened.
- **Frontend**: `@a2ui/web_core` with thin Svelte components for the catalog we use, plus ProtectedField. A fail-closed policy layer drops unknown components and any surface that doesn't come from the trusted tool-result path.

### PoC connectors (Wave 1)

- DMC warnings (RSS)
- gov.lk directory and e-services list
- MoE circulars (WordPress JSON)
- SLBFE licensed-agency search
- Grama Niladhari finder
- DRP NIC information
- IRD guides and deadlines
- eBMD certificate copy: the flagship flow (application with OTP, confirm and payment handoff), which exercises every contract
- Aswesuma status (browser worker)
- DoENETS (already live, moved onto the connector contract)

Services from the inventory that aren't connected appear in discovery as guidance plus an official link.

### Agent behaviour

- The system prompt describes GOVAIMCP, placeholders (never ask the user to repeat a masked value; pass placeholders through as they are), jobs and human steps, and when to show forms.
- AGENTS.md rule 8 is replaced: prompt and tool changes are allowed when the chat tests pass and one teammate reviews the PR.
- The agent answers in the user's chosen language (en, si or ta). Connector metadata carries all three.

### Platform

- **CI**: GitHub Actions on every PR runs the backend tests and vet, the frontend type checks, tests and build, the browser worker tests in the official Playwright image, and Docker builds of all images. It uses the same commands as the Makefile's check target.
- **Deploy**: a Makefile target deploys to Cloud Run. Migrations run on startup. Secrets (the Gemini key, the vault key) live in Secret Manager.

### Schema changes

New Postgres tables:
- jobs
- human steps (pending only)
- placeholders (encrypted value, kind, owner, chat, handle)

Existing tables carry over: sessions, chats, documents, credentials. Document blobs move to Cloud Storage.

## Testing Decisions

A good test checks external behaviour at the highest seam: what a user, the model or an MCP client sees. It never checks internals. No test calls a live government site.

Four seams, all with prior art in the repo:

1. **GOVAIMCP seam**: an MCP client calls the server through the in-memory transport (as the current MCP server tests do).
   - Covers: registry, discovery, planning, form generation, argument unmasking, and every connector against recorded fixtures (saved HTML, JSON or RSS from the real site).
   - Each connector ships at least one fixture test per tool.
2. **Chat seam**: the chat client with the existing scripted fake model, which records every model request.
   - Asserts that the model request never contains a raw sensitive value, that placeholders pass through tool calls, that trusted A2UI reaches the response, and that masking failure refuses the message.
3. **HTTP seam**: the server's routes through an HTTP test server (as the current main tests do).
   - Covers: job lifecycle and human steps, form actions, protected-field posts, owner checks on value display, document upload masking.
4. **Frontend seam**: node tests on the A2UI renderer and policy layer (as the current A2UI parser tests do).
   - Covers: every v1.0 fixture from the spec renders, unknown or untrusted surfaces are rejected, and ProtectedField never writes its value into the data model.

The masking rules get table tests with valid and invalid NICs (old and new), phones and the other formats, in English, Sinhala and Tamil context sentences.

## Out of Scope

- Wave 2 and 3 connectors: the rest of the 38-service inventory (Meteorology, voter lookup, police clearance, DMT appointments, passports, RAMIS, EPF/ETF, railway and others). They come after the PoC, on the same connector template.
- Logging, monitoring, metrics and live-site canary checks.
- KMS, a document upload component inside forms, Sinhala and Tamil test suites, worktree-safe dev Docker.
- GovPay, and taking payments inside GOVAI: payments hand off to the agency's own page.
- Sign-in and accounts. This version is guest only, though the data model keeps an owner ID so accounts can be added later.
- Local or self-hosted ML models of any kind. Gemini API only.
- Formal PDPA compliance work (DPIA, DPO, consent logs, lawyer review) and agency agreements. GovTech has approved the project.
- DRP NIC verification for institutions (B2B).
- SLUDI login. It isn't live yet; add it as an identity option when it opens.

## Further Notes

- Some sites were unreachable during research: pensions, data.gov.lk, the Central Bank, consular, and ETF e-services. Each connector's author confirms inputs and captchas from a Sri Lankan network while building it.
- DMT and Police publish robots rules against AI agents. By the team's decision, connectors send a normal browser User-Agent. Keep traffic user-started and low-rate, and back off on errors.
- Merge order: remove WebMCP, then the 4 contracts (each lands as an interface plus one real use), then the connectors. Connectors can be built in parallel once the connector contract is in.
