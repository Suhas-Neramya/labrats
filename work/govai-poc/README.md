# GOVAI PoC plan

This folder is the team's plan for the GOVAI proof of concept: what we're building, how the pieces fit, and who (and which bot) builds each piece. Start here, then go to [BOTS.md](BOTS.md) to run your lane.

## What the PoC is

GOVAI is a chat assistant that helps Sri Lankan citizens use government services. The PoC proves the whole planned architecture end to end:

- The agent reaches government sites only through **GOVAIMCP**, our own MCP server. WebMCP is dropped.
- Each agency is a **connector** with its own tools.
- Sensitive values are replaced with **placeholders** before the AI sees them.
- Forms are generated from each tool's input schema.
- When a portal needs a person (a captcha, a texted code, a confirmation, a payment), the step is handed back to the user.
- Guest users only, no sign-in. Gemini API only, no local models.

The PoC covers 10 services. DoENETS exam results are already live. The other 9:

- DMC warnings
- gov.lk directory
- MoE circulars
- SLBFE agency search
- Grama Niladhari finder
- DRP NIC information
- IRD guides
- eBMD certificate copy (the demo flow)
- Aswesuma status

The rest of the [38-service inventory](research/01-gov-service-inventory.md) comes after the PoC, using the same connector template.

## How a message flows

The real values of sensitive data stay inside our backend. The agent only ever sees placeholders and handles.

```mermaid
flowchart LR
    User["Citizen"] --> UI["Chat UI and A2UI forms"]
    UI -->|"message"| Mask["Masking: Go rules, then local gate and extractor models"]
    Mask -->|"placeholders"| PH[("Placeholder store")]
    Mask -->|"masked text"| Agent["Gemini agent (ADK)"]
    Agent -->|"tool call"| MCP["GOVAIMCP"]
    MCP -->|"unmask arguments"| PH
    MCP --> Reg["Connector registry"]
    Reg --> HTTP["Native HTTP"]
    Reg --> BW["Browser worker"]
    HTTP --> Gov["Government sites"]
    BW --> Gov
    Reg --> Jobs["Jobs and human steps"]
    Jobs -->|"captcha, code, confirm, payment link"| UI
    UI -->|"protected fields"| Vault[("Vault")]
    Reg -->|"resolve credential handle"| Vault
```

Data lives in Postgres and Cloud Storage, deployed to Cloud Run in GCP asia-south1.

## The four contracts

Every lane builds against these. They're defined as type shapes in [spec.md](spec.md), and a bot must not change them without asking its owner.

| Contract | What it fixes | Ticket |
|---|---|---|
| Connector and registry | How an agency becomes tools named `<agency>_<action>`, and how discovery and planning find services | T02 |
| Jobs and human steps | How long portal flows run, and how captcha, texted-code, confirm and payment-handoff steps reach the user | T03 |
| Masking | Placeholder format, where masking runs, how tool arguments get their real values back | T05, T10 |
| A2UI forms | A2UI v1.0, forms generated from tool schemas, protected fields that post straight to the backend | T04, T09, T13 |

## Lanes and owners

Each person runs one coding bot on their lane. A lane is an ordered queue of [tickets](tickets/); a bot takes the first ticket whose blockers are done.

| Lane | Owner | Tickets, in order | Covers |
|---|---|---|---|
| [core](lanes/core.md) | Ashen | 01, 02, 03, 16, 17, 18 | WebMCP removal, connector contract and registry, jobs, gov.lk, DRP, IRD |
| [a2ui](lanes/a2ui.md) | Suhas | 04, 09, 13, 24, 23 | A2UI v1.0, generated forms, protected fields, Aswesuma, eBMD |
| [privacy](lanes/privacy.md) | Akindu | 05, 10, 11, 12, 14, 21, 22 | Both masking layers, unmasking, document masking, vault handles, SLBFE, GN finder |
| [platform](lanes/platform.md) | Rukshan | 06, 07, 08, 15, 19, 20 | CI and `make ci`, Postgres and Cloud Storage, browser worker, GCP deploy, DMC, MoE |

Ready to start now: T01, T04, T05, T06, T07. T01 → T02 is the critical path, because most connectors wait on T02, so review and merge those first.

To start your bot, give it this prompt, with your lane's name:

> Read `work/govai-poc/BOTS.md` and run the **core** lane. Do one ticket, then stop and report.

## Where things are

| Path | What it holds |
|---|---|
| [spec.md](spec.md) | The PoC spec: user stories, architecture, the 4 contracts, testing seams, out of scope |
| [BOTS.md](BOTS.md) | The bot protocol: picking and claiming tickets, shared-file rules, checks |
| [lanes/](lanes/) | One file per lane: queue order, branch names, the paths each ticket may edit |
| [tickets/](tickets/) | 24 build tickets with owners, blockers and acceptance criteria. Their `Status:` lines are the source of truth for progress |
| [map.md](map.md), `map.html` | The decision map: every decision and why. Open `map.html` in a browser for a visual view; it can lag behind the ticket files |
| [issues/](issues/) | The 13 decisions, each with its question and answer |
| [research/](research/) | Background research: service inventory, PII detection, A2UI and ADK, legal |
| [GLOSSARY.md](GLOSSARY.md) | Terms used across these docs (GOVAIMCP, connector, registry, placeholder, protected field) |

## Agent skills

The repo pins the [my-agent-skills](https://github.com/Akindu23/my-agent-skills) pack in `.agents/cursor-skills-lock.json`. The skill folders themselves are gitignored. After cloning, restore them with:

```bash
npx my-agent-skills@latest sync -p -y
```
