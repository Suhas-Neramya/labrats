# 10. A2UI and ADK capabilities for agent-generated government forms

Researched 2026-12-08. Primary sources: the A2UI monorepo (moved from `google/A2UI` to `a2ui-project/a2ui`, both URLs resolve), adk.dev, `google/adk-go`, `google/adk-web`, modelcontextprotocol.io. Read-only; nothing in the codebase was changed.

## Short answer

- **Latest spec: A2UI v1.0**, marked "current" and "stable" (it was called v0.10 in drafts). v0.9.1 and v0.9 are "previous"; v0.8 is deprecated. GOVAI emits v0.9.1, so it is one major version behind.
- **ADK Go has no A2UI support.** There is no A2UI or A2UI-extension package in `google/adk-go` (latest v2.9.0, 2026-12-01). Official A2UI agent SDKs exist only for Python (`a2ui-agent-sdk`, `a2ui-adk`, `a2ui-a2a`), TypeScript (`@a2ui/agent`) and Dart. In Go, we keep building and validating messages ourselves.
- **There is no official Svelte renderer.** The official web renderers are `@a2ui/react`, `@a2ui/lit` and `@a2ui/angular` (all 0.17.0), built on the framework-agnostic `@a2ui/web_core`. The community `svelte-a2ui` (Svelte 5, v1.0) exists but is small: 16 stars, last push 2026-09, no clear license.
- **A2UI has no secure-field primitive.** `TextField.variant: "obscured"` only masks the input on screen. The value still goes into the data model and travels back in action context or `sendDataModel` metadata. Protected fields need our own mechanism (see the security section).
- **MCP elicitation** turns a flat JSON Schema subset into a form, and it explicitly forbids passwords and secrets in form mode. **MCP Apps** puts sandboxed HTML in an iframe. Neither replaces A2UI for our case, but both carry useful patterns.

## 1. Spec versions and the Basic catalog

Source: `specification/versions.json`, `specification/v1_0/docs/a2ui_protocol.md`, `catalogs/basic/v1/catalog.json`.

| Version | Status | Basic catalog `catalogId` |
|---|---|---|
| v1.0 | current, stable | `https://a2ui.org/specification/v1_0/catalogs/basic/catalog.json` |
| v0.9.1 | previous | `https://a2ui.org/specification/v0_9/catalogs/basic/catalog.json` (the v0.9.1 catalog keeps the v0_9 id) |
| v0.9 | previous | same as above |
| v0.8 | deprecated | — |

From v1 onward, catalogs are versioned separately from the protocol (`catalogs/basic/v1/`).

**Basic catalog v1, 18 components:** Text, Image, Icon, Video, AudioPlayer, Row, Column, List, Card, Tabs, Modal, Divider, Button, TextField, CheckBox, ChoicePicker, Slider, DateTimeInput.

- `TextField.variant` is one of `shortText`, `longText`, `number` or `obscured`. v1.0 adds `placeholder`, and `value` is now required (a binding).
- `Text.variant` accepts only `body` and `caption` in v1.0. Headings become Markdown markers in `text` (`"## Title"`).

**Basic catalog v1, 14 functions:**

| Kind | Functions |
|---|---|
| Validation | `required`, `regex` (A2UI regex dialect plus a static safety check), `length`, `numeric`, `email` |
| Formatting | `formatString` (`${/path}` interpolation), `formatNumber`, `formatCurrency`, `formatDate`, `pluralize` |
| Logic | `and`, `or`, `not` |
| Action | `openUrl` (needs a user gesture, `rendererOnly`) |
| System | `@index` (list templates only) |

Other first-party catalogs:

- `mcp`: the `callMcpTool`, `transformData`, `updateDataModel`, `split` and `regexCapture` functions, plus an `McpApp` component.
- `vegachart`: charts.
- `minimal`: a starter catalog.

Catalogs can be mixed on one surface through per-component `@catalogId`.

## 2. Message shapes

Every message is `{"version": "1.0", <exactly one key>}`.

**Agent to renderer** (`agent_to_renderer.json`):

| Message | What it does |
|---|---|
| `createSurface` | Takes `surfaceId` (globally unique for the renderer's lifetime) and `catalogId` (optional; the surface default). It can now carry `components`, `dataModel`, `sendDataModel` and `metadata.extensions`, so a whole UI fits in one message. `theme` was removed; a v1.0 `createSurface` that has it is invalid. |
| `updateComponents` | `surfaceId` plus a flat `components[]` adjacency list. Children are referenced by id, and one component must have `id: "root"`. Missing references render as placeholders while streaming. |
| `updateDataModel` | `surfaceId`, `path` (JSON Pointer, default `/`) and `value`. `value` is required; `null` deletes the key. |
| `deleteSurface` | Removes the surface. |
| `callRendererFunction` / `agentFunctionResponse` | Typed RPC in both directions (new in v1.0). |

**Renderer to agent** (`renderer_to_agent.json`):

- `action`: `name`, `surfaceId`, `sourceComponentId`, `timestamp`, resolved `context`, and optional `userMessage` and `metadata`.
- `callAgentFunction`
- `rendererFunctionResponse`
- `error`: codes such as `VALIDATION_FAILED`, `INTEGRITY_ERROR` and `INVALID_FUNCTION_CALL`.

**Bindings (v1.0):**

- A data binding is `{"@path": "/form/email"}`. In v0.9.1 it was `{"path": ...}`.
- A function call is `{"@call": "regex", "args": {...}}`.
- Component envelope keys move under `@`: `@checks`, `@accessibility`, `@catalogId`, `@metadata`. In v0.9.1 these were bare `checks` and `accessibility`.
- A plain `"path"` key is now literal data.
- The spec warns: do not migrate with a blind find-and-replace.

**Data model:**

- Input components bind two-way to the local model. Typing never causes network traffic; values reach the agent only on an action.
- They arrive through an action's `context` (bindings are resolved at click time), or as the whole model in transport metadata when `sendDataModel: true`.

**Actions:**

- `action.event` sends `{name, context, userMessage}` to the agent.
- `action.functionCall` runs a local catalog function.

Example: a minimal v1.0 form in one message.

```json
{"version":"1.0","createSurface":{"surfaceId":"svc_1","catalogId":"https://a2ui.org/specification/v1_0/catalogs/basic/catalog.json",
 "dataModel":{"nic":""},
 "components":[
  {"id":"root","component":"Column","children":["nic","go"]},
  {"id":"nic","component":"TextField","label":"NIC number","value":{"@path":"/nic"},
   "@checks":[{"condition":{"@call":"regex","args":{"value":{"@path":"/nic"},"pattern":"^([0-9]{9}[vVxX]|[0-9]{12})$"}},"message":"Enter a valid NIC"}]},
  {"id":"go","component":"Button","child":"go_l","action":{"event":{"name":"submit","context":{"nic":{"@path":"/nic"}}}}},
  {"id":"go_l","component":"Text","text":"Continue"}]}}
```

## 3. How ADK and Gemini produce A2UI

**ADK Python** (adk.dev/integrations/a2ui, `python/a2ui_adk`) is the only ADK language with A2UI support.

- `A2uiSchemaManager`, or the newer `A2uiRequestProcessor`, builds the system prompt from the catalog schema and few-shot examples.
- `SendA2uiToClientToolset` lets the model send UI through a tool call. The SDK compiles and validates the output, then sends it.
- `A2uiInstruction` handles A2UI written inline in the response text.
- `A2uiEventConverter` turns output into A2A `DataPart`s with the `application/a2ui+json` MIME type (v1.0; v0.9 used `application/json+a2ui`).
- `a2ui_rpc_callback` answers `callAgentFunction` without running the LLM.
- The orchestrator advertises the A2A extension in its AgentCard: `https://a2ui.org/a2a-extension/a2ui/v1.0`.

**Inference formats.** The agent SDKs do not make the model write wire JSON. Two formats exist:

- **Express** (`<a2ui>…</a2ui>`): a compact positional DSL, compiled server-side to wire JSON. It is roughly 3x shorter in output tokens and roughly 2x shorter in prompt tokens.
- **Direct JSON** (`<a2ui-json>`)

The docs also endorse building wire messages in server code for "regulated or deterministic workflows". That is what GOVAI does today.

**ADK Go (`google/adk-go` v2.8/v2.9):**

- No A2UI code.
- It does have an A2A server launcher (`cmd/launcher/web/a2a`) and a remote A2A agent, so A2UI could ride A2A by hand.
- The bundled dev web UI comes from `google/adk-web`, whose A2UI canvas uses `@a2ui/angular/v0_8`. That is a dev tool on a deprecated version, not useful for production.

**Community Go:**

- `satorunooshie/a2ui-go` (v0.9.1 validation, decoding and action routing; MIT; 0 stars)
- `tmc/a2ui` (v0.9.x types and a JSONL stream parser)
- `charmbracelet/a2tea` and `muncus/a2term` (terminal renderers)

None supports v1.0. For a production Go agent SDK, the official path is to implement against `blueprints/modules` and test with the `conformance/` YAML suites.

**Gemini** has no native "emit A2UI" mode; it is driven only by the prompt and tool schema. In Go, the practical pattern copies `SendA2uiToClientToolset`:

1. An ADK `functiontool` takes a **small, closed form spec**: field kind, label key, choice-set id and validator id. Gemini fills it under a constrained `responseJsonSchema` or tool schema.
2. Go code compiles that spec into A2UI v1.0 and validates it against the catalog.

This keeps the model from writing component trees or ids at all.

## 4. Renderers

| Renderer | Maintained by | Versions | Notes |
|---|---|---|---|
| `@a2ui/react`, `@a2ui/lit`, `@a2ui/angular` 0.17.0 | A2UI team | v0.8 to v1.0 | Built on `@a2ui/web_core`. |
| `@a2ui/web_core` 0.17.0 | A2UI team | v0.8, v0.9.1, v1.0 | Framework-agnostic `MessageProcessor`, `SurfaceModel`, `DataModel`/`DataContext`, catalog validation (Zod), basic functions; reactivity via `@preact/signals-core`. Usable from Svelte by binding its signals to Svelte state. |
| Flutter, SwiftUI, Jetpack Compose (androidx.a2ui) | Google | v0.9.1 to v1.0 | |
| `svelte-a2ui` (ChaliceForAuri) | community | v1.0 | Svelte 5 runes, full Basic catalog, HTTP JSONL/SSE and A2A transports. Small and young; licence unclear. |
| `a2ui-vue`, several React renderers, `@lynx-js/genui`, Ink, Bubble Tea | community | mostly v0.8 to v0.9 | |
| `vercel-labs/json-render` | Vercel | own schema | Has Svelte support and an A2UI adapter, but uses its own schema. |

**Options for GOVAI (Svelte 5):**

- **(a)** Keep a hand-written renderer, but drive it from `@a2ui/web_core` for parsing, validation, the data model and functions. **Recommended.** It keeps our hardened components and drops our hand-rolled protocol logic.
- **(b)** Adopt `svelte-a2ui` after an audit and licence check.
- **(c)** Mount Lit web components inside Svelte. This works, but the styling and accessibility are not ours.

## 5. Limits

| Area | What A2UI v1.0 gives us | Gap |
|---|---|---|
| Validation | `@checks` on inputs and Buttons. A Button with a failing check is disabled automatically. `ValidationResult {valid, code, message, severity}`. Basic checks: `required`, `regex`, `length`, `numeric`, `email`, composed with `and`/`or`/`not`. Custom functions can live in our catalog, and a renderer-unknown function falls back to `callAgentFunction` for server-side checks such as "does this NIC exist". | All of it runs on the client. The server must re-validate every submission. Regex has a safety check, but issue #4236 is an open ReDoS bug. |
| Multi-step flows | No wizard primitive. Options are `Tabs`, `Modal`, a sequence of surfaces (`deleteSurface`, then `createSurface`), or `updateComponents` to swap the root. The agent owns flow state. | Back navigation, save-and-resume and step progress are ours to build. A server-side state machine per service is the safer design, with the LLM only choosing or filling steps. |
| File upload | No Basic component. Issue #287 is open (P1 candidate). The reference sample (`samples/community/agent/adk/file_upload_summarizer`) uses a **custom catalog component**: the host uploads out-of-band to storage, and the data model holds only a pointer id that the agent resolves. | We need a custom `FileUpload` component and an upload endpoint, with type and size limits enforced server-side. Note issue #3625: the resolver trusted the claimed type of unknown files. |
| Custom catalogs | Fully supported. Define a `catalog.json` (components plus functions, with `allowedParents`/`allowedChildren` composition rules, UAX #31 names) and mix it with Basic. The renderer advertises `supportedCatalogIds`; the agent may only use those. | Ours to design, version and test. |
| URL safety | Media and `openUrl` filter only by scheme, not by host (issue #4045, open). | Add a domain allowlist and CSP in our renderer. |
| Degradation | A component the renderer cannot draw is skipped silently. Issue #4512 asks for "meaning-bearing" flags and a secret-handling rule. | Fail closed: reject the whole surface if anything is unknown. Our current parser already does this. |

## 6. Protected fields

- A2UI has no notion of a field that never reaches the agent.
- `obscured` is visual masking only. Its value lives in the renderer data model and is sent in `action.context` when bound, or in metadata with `sendDataModel`.
- In the ADK Python and A2A path, that context becomes part of the next model turn.
- Issue #4512 (open) proposes only that a renderer unable to mask must not draw the value.

What others do, and what fits GOVAI:

1. **MCP's rule: secrets never go through form elicitation.** Form mode "MUST NOT" request passwords, API keys, tokens or payment credentials; URL mode "MUST" be used. In URL mode the user enters the secret on a trusted page served by the server, "never pass[ing] through the LLM context, MCP client or any intermediate MCP servers". This is the closest official precedent.
2. **The A2UI file-upload sample's pattern: a host-handled component plus an opaque pointer.** Apply it to secrets as a custom catalog component, `ProtectedField {fieldRef, label, kind: password|otp|nic|…}`:
   - The Svelte component holds the value in component-local state, **not** in the A2UI data model.
   - It POSTs the value straight to a GOVAI backend endpoint (same origin, CSRF-protected, bound to session and surface).
   - The backend stores it in a short-lived vault and writes back only `{"@path":"/protected/password"} = "vault:abc123"` or a "provided" flag.
   - The action context carries the handle. The tool that calls the government system resolves the handle server-side.
   - The LLM sees only "password provided".
3. **Defence in depth:**
   - Strip and deny protected paths in a `before_model` callback (ADK Go has model callbacks).
   - Never set `sendDataModel: true` on surfaces that hold sensitive fields.
   - Drop protected handles and values from session events and logs.
   - Keep the existing rule that the agent may only *place* a ProtectedField of an allowed kind; its endpoint and the wiring of the resolving tool are fixed in code.

The current `ExamLookup` already follows the spirit of this ("protected values never enter its model"), but it does so by not rendering them at all.

## 7. From MCP tool schemas to forms, and MCP Apps

**Auto-generating A2UI from a JSON Schema:**

- No official A2UI converter exists.
- MCP elicitation's form mode already defines the *safe subset*: a flat object whose properties are string (formats `email`, `uri`, `date`, `date-time`; min and max length), number or integer (min and max), boolean, and single- or multi-select enums (with `oneOf` and `const` titles), plus `required` and `default`. Nested objects and arrays are excluded by design.
- That subset maps one-to-one onto Basic components:

| Schema | A2UI |
|---|---|
| string | `TextField` plus `length`/`email`/`regex` checks |
| `format: date` | `DateTimeInput` |
| number | `TextField number` or `Slider` plus `numeric` |
| boolean | `CheckBox` |
| enum | `ChoicePicker` (`mutuallyExclusive` or `multipleSelection`) |
| `required` | `required` check |

- A Go compiler from "MCP tool `inputSchema` restricted to this subset, plus an `x-govai-protected` annotation" to A2UI v1.0 is small and deterministic. It needs no LLM, and the LLM need only pick the tool.
- Reject any schema outside the subset instead of guessing.
- go-sdk v1.8 already infers schemas from Go structs. v1.9.x is current and still negotiates MCP `2026-07-28` at most.

**A2UI over MCP** (the v1.0 MCP extension):

- An MCP server publishes `a2ui://` layout templates.
- Tools return `updateDataModel` as `application/a2ui+json` embedded resources, with `annotations.audience: ["user"]` to keep them out of the LLM context. The spec notes this is advisory, not a security boundary.
- Surfaces can call MCP tools directly with `callMcpTool`, a renderer-to-tool path that skips the LLM.

This is a good fit for our "government service = MCP server" model: each service ships its own templates and the host renders them natively.

**MCP Apps** (`io.modelcontextprotocol/ui`, `ui://`, `text/html;profile=mcp-app`):

- How it works: server-supplied HTML runs in a sandboxed (double) iframe and talks over postMessage JSON-RPC.
- Who supports it: an official MCP extension (spec 2026-01-26), supported by Claude, VS Code Copilot, M365 Copilot, Goose and others. `MCP-UI` (`@mcp-ui/client`) is the React host kit for it.
- Strengths: arbitrary UI and third-party isolation.
- Weaknesses for us: no native look, more difficult accessibility and localisation (si/ta), and arbitrary code from each service.
- Verdict: use it only if outside MCP hosts must render GOVAI services. A2UI's MCP catalog can embed an MCP App inside a surface (`McpApp`), so it is not either/or.

## 8. Current GOVAI code compared with the latest spec

What we have:

- `backend/internal/a2ui/exam.go` and `result.go` hand-build three fixed v0.9.1 surfaces.
- `frontend/src/lib/a2ui/parser.ts` is a strict, profile-locked validator: exactly 3 messages, a fixed surface-id regex per profile, allow-listed paths, values and event names, and a cycle and orphan check.
- It accepts 6 of the 18 components: Column, Row, Text, ChoicePicker, TextField (`shortText` only) and Button.

| Item | GOVAI now | v1.0 |
|---|---|---|
| `version` | `"v0.9.1"` | `"1.0"` |
| `catalogId` | `…/v0_9/catalogs/basic/catalog.json` | `…/v1_0/catalogs/basic/catalog.json` |
| Data binding | `{"path": "/x"}` | `{"@path": "/x"}`. In v1.0 a bare `path` is literal data, so our bindings would silently stop binding. |
| Messages | createSurface, then updateComponents, then updateDataModel (parser requires exactly this) | A single `createSurface` with `components` and `dataModel` is allowed; streaming and partial updates are expected. |
| Text variants | `h3`, `body`, `caption` | `h1` to `h5` removed. Use Markdown `### …` in `text`. |
| `TextField.value` | Optional in v0.9.1 (we set it) | Required |
| Validation | None in A2UI; all on the server | `@checks`, `ValidationResult`, auto-disabled Buttons |
| Actions | `event {name, context:{surfaceId}}`; no field values in context | Context normally carries `@path` bindings; `userMessage`; `functionCall` |
| Renderer to agent | Our own submit API, not the A2UI `action` envelope | The `action`, `error` and function-RPC envelopes |
| Dynamic forms | Impossible by design: the parser allow-lists exact surfaces | Needed. Replace the per-profile checks with catalog-schema validation plus policy rules (allowed components, depth and size limits, allowed event names, protected-field rules). |
| Custom components | None | Needed: ProtectedField, FileUpload, probably Stepper and Summary |
| A2A/MCP extension, capabilities | None | `supportedCatalogIds` negotiation, `application/a2ui+json` |

Keep these existing strengths in the new design:

- Random 96-bit surface ids
- Size, count and text limits
- A strict exact-keys policy
- The fail-closed parser

## Recommendation

1. **Move to A2UI v1.0** on both sides now, while only 3 surfaces exist.
2. **Frontend:** replace the hand-rolled protocol logic with `@a2ui/web_core` (official, v1.0, framework-agnostic) and keep thin Svelte 5 components for rendering. Add a GOVAI policy layer on top of catalog validation:
   - a component allow-list
   - size and depth caps
   - a URL allowlist
   - fail closed on anything unknown
3. **Backend (Go):** no official Go SDK exists, so write a small `a2ui` v1.0 package:
   - types
   - a builder
   - a validator against `catalogs/basic/v1/catalog.json` plus our catalog
   - tests against the spec's `test/cases` and `conformance/` fixtures
4. **Form generation:** do not let Gemini write wire JSON. Use one of two paths:
   - (a) A deterministic compiler from MCP tool `inputSchema` (elicitation subset plus `x-govai-*` annotations) to A2UI.
   - (b) For bespoke layouts, a tool-call or Express-style compact spec that Go compiles and validates. Feed validation errors back to the model once, then fall back to the deterministic form.
5. **Protected fields:** a `GovaiProtectedField` custom component whose value goes browser to backend vault and never into the data model or `action.context`. The agent sees only a handle or a "provided" flag. Also scrub protected values in a model callback, and never use `sendDataModel` on those surfaces. This follows MCP's "no secrets in form mode" rule.
6. **MCP Apps:** consider it only if outside MCP hosts must render GOVAI. Prefer the A2UI MCP extension (`a2ui://` templates plus `callMcpTool`) for per-service UIs.

## Sources

- A2UI repo and spec: https://github.com/a2ui-project/a2ui
  - `specification/versions.json`
  - `specification/v1_0/docs/a2ui_protocol.md`
  - `specification/v1_0/docs/evolution_guide.md`
  - `specification/v1_0/extensions/mcp/docs/a2ui_extension_specification.md`
  - `catalogs/basic/v1/catalog.json`
  - `catalogs/README.md`
  - `docs/site/src/content/docs/concepts/sdks.mdx`
  - `docs/site/src/content/docs/concepts/inference-formats.mdx`
  - `docs/site/src/content/docs/ecosystem/renderers.mdx`
  - `docs/site/src/content/docs/guides/mcp-overview.mdx`
  - `python/a2ui_adk/README.md`
  - `typescript/core/web_core/README.md`
  - `samples/community/agent/adk/file_upload_summarizer/`
- A2UI issues: #287 (file upload), #4045 (URL policy), #4236 (regex ReDoS), #4512 (secret handling and degradation), #3698
- ADK A2UI integration: https://adk.dev/integrations/a2ui/
- ADK Go: https://github.com/google/adk-go (no A2UI code)
- ADK web A2UI canvas: https://github.com/google/adk-web (uses `@a2ui/angular/v0_8`)
- MCP elicitation (2026-07-28): https://modelcontextprotocol.io/specification/2026-07-28/client/elicitation
- MCP Apps: https://modelcontextprotocol.io/extensions/apps/overview and https://github.com/modelcontextprotocol/ext-apps
- MCP Go SDK releases: https://github.com/modelcontextprotocol/go-sdk/releases
- Svelte renderer: https://github.com/ChaliceForAuri/a2ui-svelte
