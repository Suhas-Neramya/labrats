# Workstream split across Ashen, Suhas, Rukshan and Akindu

Type: grilling
Status: resolved
Blocked by: 02, 03, 07

## Question

Who owns which workstream? Default lanes:
1. mcp-core
2. connectors
3. privacy
4. ui-platform

Settle each lane's exact scope, the contracts between lanes that must land first (the connector interface, the masking hook, the A2UI schema), the order of work, and how the connectors work is shared when it is the largest. Match people to their strengths.

## Answer

The user delegated the assignment ("we're good on all sides, just give us anything"). The deadline is the night of 2026-12-09. Build tickets are in [tickets/](../tickets/).

- **Ashen: GOVAIMCP core.**
  - Tickets: 01 connector interface and registry; 02 router, discovery and planning; 03 WebMCP removal and rule 8; 04 browser worker made general.
  - Connectors (ticket 16): DRP, IRD, DMT, Aswesuma.
- **Suhas: A2UI.**
  - Tickets: 05 v1.0 Go builder plus forms from tool schemas; 06 web_core renderer; 07 ProtectedField.
  - Connector (ticket 08): eBMD, the flagship demo.
- **Akindu: privacy.**
  - Tickets: 09 masking pipeline; 10 tool-argument rehydration and show_sensitive_value; 11 document masking and vault wiring.
  - Connectors (ticket 12): Police, SLBFE, GN.
- **Rukshan: platform.**
  - Tickets: 13 CI and GCP; 14 Postgres, Cloud Storage and KMS.
  - Connectors (ticket 15): DMC, MoE, gov.lk.

**Contracts in the first 2 hours** (everyone else codes against them):
- 01 Connector interface (Ashen)
- 05 A2UI builder API (Suhas)
- 09 Mask and Unmask interfaces (Akindu)
- 13 CI (Rukshan)

**Merge order into development:** 03 → 01 → 05 / 09 / 13 → everything else.
