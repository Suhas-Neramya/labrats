# GOVAI PoC

## Destination

An agreed build plan for a GOVAI PoC in the planned architecture: Wave 1 government services exposed through our own MCP server (GOVAIMCP), with masking, vault, A2UI and cloud data layer. The plan is split into 4 workstreams owned by Ashen, Suhas, Rukshan and Akindu, each with scoped build tickets, ready for fast parallel implementation.

## Notes

- Repo: GitHub `Suhas-Neramya/labrats`. Planned architecture: the mermaid diagram shared on 2026-12-08 (layers 1-6 plus Section 1, sensitive-data masking).
- PoC: every layer working end to end with the Wave 1 connectors.
- Build work runs as 4 bot lanes; see [BOTS.md](BOTS.md) for the lanes, branch names and protocol.
- Planning docs live in this folder and are committed so the whole team sees them. Ticket files are the source of truth for status; `map.html` may lag behind them.
- Status baseline (2026-12-08):
  - Only DoENETS exams is connected, through MCP server `gov-ai-exam-services` (10 tools).
  - Router, discovery and planning are stubs. A2UI uses fixed exam forms only.
  - Masking is missing. Storage is local SQLite plus an AES file vault. There is no CI.
  - `AGENTS.md` rule 8 blocks prompt and tool changes.

## Decisions so far

- 2026-12-09 (Suhas, A2UI lane): the agent composes result-card layouts itself from the Basic catalog through `compose_surface`, with private data bound server-side and never seen by the model; falls back to the built-in layout. Changes Contract 4 in [spec.md](spec.md) (forms are still never model-written). Needs review from Ashen, Akindu and Rukshan.
- [Workstream split](issues/09-workstream-split.md) - Ashen: GOVAIMCP core plus DRP, IRD, DMT and Aswesuma; Suhas: A2UI plus eBMD; Akindu: privacy plus Police, SLBFE and GN; Rukshan: CI, GCP and Postgres plus DMC, MoE and gov.lk; contracts in the first 2h
- [Connector architecture inside GOVAIMCP](issues\02-connector-architecture.md) - one GOVAIMCP Go server, package per agency, Connector interface plus registry, HTTP or general Playwright worker, human-in-the-loop captcha and OTP, `<agency>_<action>` tools
- [Sensitive-data masking design](issues\03-masking-design.md) - Go rules plus local models for layer 2 (a binary gate, then an extractor; first built as a Gemini Flash-Lite call, replaced on 2026-12-10); random per-chat placeholders in the database; server-side rehydration of tool arguments; show_sensitive_value via A2UI; uploads masked after extraction; fail closed
- [Identity and user accounts](issues\05-identity-and-accounts.md) - guest only; the anonymous cookie owns all data
- [Cloud platform, data layer and key vault](issues\06-cloud-and-data-layer.md) - GCP asia-south1: Cloud Run, Cloud SQL Postgres, Cloud Storage, KMS-wrapped vault; GitHub Actions CI
- [How A2UI surfaces get generated](issues\07-a2ui-generation.md) - A2UI v1.0; web_core plus Svelte wrappers; Go builder; forms from MCP tool schemas; ProtectedField
- [Relax AGENTS.md rule 8 (no prompt or tool changes)](issues\08-agents-rule-8.md) - prompt and tool changes allowed with passing chat tests plus one teammate review
- Locked (user, 2026-12-09): build a PoC. Every architecture layer works end to end with the Wave 1 connectors only. No logging, monitoring or canary work. (The earlier "no local models anywhere; Gemini API only" lock no longer holds for masking: see the 2026-12-10 decision below.)
- [Age policy and AI provider terms](issues/12-age-policy-and-ai-provider.md) - hackathon: no age gate, keep Gemini plus the OpenRouter fallback
- [Saved gov-portal passwords: keep or drop](issues/13-credential-storage-policy.md) - keep the opt-in vault; connectors resolve passwords on the server, the AI never sees them
- Locked (Suhas, 2026-12-10): **local models replace Gemini for masking layer 2.** Raw text must never go to an LLM for detection. Layer 2 is a local binary gate (our fine-tuned XLM-R, int8 ONNX, threshold 0.05) in front of a local extractor (`Ramosh99/mixcode_pii_detector_v3`, XLM-R, MIT, fp32 ONNX), run in a Python/ONNX sidecar container on an internal-only HTTP API. Layer 1 Go rules stay and run on every message; spans are unioned and layer 1's type wins for IDs. Models that cannot load or time out refuse the message. This reverses the earlier "no local models anywhere; Gemini API only" lock for masking only; chat itself still uses Gemini or OpenRouter. Evidence: [research note 25](research/25-local-pii-benchmark.md). Ticket 11 is superseded by [ticket 26](tickets/26-local-pii-pipeline.md).
- Locked (Suhas, 2026-12-09): T24 Aswesuma uses direct HTTP (a Laravel form POST with a CSRF token and cookie). It is blocked only by 02, not 08.
- Locked (Suhas, 2026-12-09): T23 eBMD ends at "submitted, awaiting officer approval; payment link comes by SMS". The official payment page is linked as guidance, and the job has no `payment_handoff` step. T23 also passes owner and chat scope from the chat runner into in-process tool calls; agent-started jobs currently have no owner.
- Locked (Suhas, 2026-12-09): live surface updates (`createSurface`, `updateComponents`, `updateDataModel`, `deleteSurface` on a stable `surfaceId`) are part of Contract 4. They merged in T04.
- Locked (Suhas, 2026-12-09): the agent composes result surfaces from the component catalog with `@path` bindings and never sees private values. The backend validates and binds them, and falls back to the built-in layout. This is PR #8, a Contract 4 change that needs team review.
- Locked (Suhas, 2026-12-09): every result or lookup card stays under the message that produced it. New results never replace earlier ones.
- Locked (Suhas, 2026-12-09): to unblock the a2ui lane, Suhas's bot built T05, T08 and T10 and is building T06, T07, T11, T12, T14, T19, T20, T21 and T22. The PRs say so. Lane owners stay owners for review.
- Locked (Suhas, 2026-12-09): every PR stays draft until full council review and a remove-slop pass. PRs merge after Suhas's LGTM, with merge commits, in stack order.
- Locked (user): it is a hackathon project. Legal and compliance work is deprioritised. GovTech (govtech.lk) has approved the project.
- Locked (user): connectors send a normal browser User-Agent, including for DMT and Police.
- Locked (user): connect every inventoried service, in waves. Wave 1 (S): DMC, gov.lk, MoE, SLBFE search, GN finder, DRP info, IRD guides, eBMD, Aswesuma. Waves 2 and 3 cover the rest of the 38 (see the spec). DoENETS stays.
- Locked (user): no dedicated GPU budget. Team machines have GPUs and there are MacBooks; production must run on CPU.
- Locked (user): no preferences on workstream assignment; the agent assigns.
- [Government service inventory](issues/01-gov-service-inventory.md) - 38 services ranked; almost no APIs; NIC+OTP common; DMT and Police block automation (guidance and links only until permission); start with DMC, gov.lk directory, MoE, SLBFE, GN finder, DRP, IRD guides, eBMD, Aswesuma

- [Legal and compliance constraints](issues/11-legal-and-compliance.md) - PDPA core from 1 Jan 2027; host in Singapore or Mumbai with consent; paid Gemini; under-18 conflict; separate logged consents; never store IDs in logs, captcha or OTP, or (v1) passwords; only user-started lookups plus agency permission

- [A2UI spec and ADK capabilities](issues/10-a2ui-adk-capabilities.md) - A2UI v1.0 is current, we are on v0.9.1; no ADK Go or Gemini A2UI support; recommend migrating to v1.0, Go builder, forms from MCP tool schemas, custom ProtectedField

- [PII detection options for Sri Lankan data](issues/04-pii-detection-options.md) - layered: Go regex+validators, local XLM-R NER (ONNX in Go), optional local Gemma; no DLP or Gemini pre-pass; keyed or random placeholders; fail closed; local OCR plus redaction for uploads

- Locked (user, 2026-12-08): WebMCP is dropped. Gov sites are reached through an MCP server we build (GOVAIMCP); WebMCP remnants get removed.
- Locked: the work is 4 workstreams (not literal branches) for Ashen, Suhas, Rukshan and Akindu. The team owns branching.
- Locked: `ashen/feat-dmt` merged into `development` (PR #2). New work starts from `development`.
- Locked: build order is public-info and lookup services (no user login) first, then logged-in, paid and transactional services. Both are in scope.

## Status (2026-12-09)

- Merged: T01, T02, T03, T04, T05, T16, T17, T18.
- Open PRs: #8 agent-composed layouts (no ticket), #16 T08, #18 T24, #19 T09, #20 T10, #21 T13, #22 T06, #23 T20 (draft), #24 T22 (draft), #25 T12 (draft), #26 T14 (draft), #27 T11 (draft), #28 T21 (draft), #29 T19, #30 T07 (draft).
- Not started: T15. T23 is built (PR #34, taken over by Suhas's bot); its live check is still open.

## Not yet specified

- Recheck from a Sri Lankan network with a real browser: pensions, data.gov.lk, cbsl, and the JS portals (Aswesuma, DoE certificate, police clearance) for inputs and captchas. Connector authors do this while building each connector.


## Out of scope

- Wave 2 and 3 connectors (the rest of the 38-service inventory): after the PoC.
- Logging, monitoring, canary checks, KMS, Sinhala and Tamil test suites, worktree-safe Docker: cut for the PoC.

- GovPay, and taking payments inside GOVAI: the user does not need them. Payment steps hand the user off to the agency's own payment page.
- DRP NIC verification for institutions (B2B, billed, needs an agency agreement): not citizen-facing.
- Formal PDPA compliance (DPIA, DPO, consent logging, lawyer review) and agency outreach: hackathon, GovTech approval, no agency contacts.
- Local GPU models (Gemma checker, Surya OCR): no GPU budget.
