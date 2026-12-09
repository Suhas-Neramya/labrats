Scope: commit 7c08485 (T10) vs core/02, plus the follow-up fix commit. No work-item bookkeeping beyond T10. CODING_STANDARDS.md absent. Reviewers ran as sonnet-low subagents; merge done by the parent (no opus fresh pass: session limited to sonnet/haiku). Baseline: go test/vet, svelte-check, npm test, build all green.

## Verdict
**fix-before-merge, then ship.** P0: 0. P1: 1 (fixed).

## Findings
| Severity | Location | Lens | Finding | Fix |
|----------|----------|------|---------|-----|
| P1 | `backend/internal/connectors/registry.go:111` | thermos-deep | A handler that echoes its unmasked input in a result or error sent the raw value to the model | Fixed: Call puts placeholders back over echoed values; chat test asserts the second model request |
| P2 | `backend/internal/connectors/core.go:456` | thermos-deep | Error told the model to ask the user to give the value again | Fixed: neutral message |
| P2 | `backend/internal/chat/instructions.go:20` | thermos-deep | Prompt contradicted itself on passing values | Fixed: raw values never, placeholders only |

## Slop
Narration comments trimmed in cmd/server/sensitive.go, registry_test.go, chat_test.go, api/sensitive.ts.

## Structure
| Location | Finding | Remedy |
|----------|---------|--------|
| `frontend/src/lib/a2ui/parser.ts` | sensitive folded into the result flag; bound-text carve-outs | per-profile policy later |
| `backend/internal/connectors/registry.go` | nil masker skips unmasking (set once in routes) | constructor injection later |
| `backend/internal/connectors/core.go` | handle regexp defined in 3 places | export from masking later |

## Dismissed
| Location | Lens | Finding | Why dismissed |
|----------|------|---------|---------------|
| `/mcp`, `core.go` | thermos-deep | No owner check in Call or show_sensitive_value | Contract 3: handles are capabilities; the MCP transport carries no owner. The reveal route is the owner gate and is tested |
| `sensitive_value.json` | thermos-deep | Fixed id in golden fixture | Test normalises ids, as for other fixtures |
| `core.go:457` | thermos-deep | Model-written label can mislead | Capped, shown in a card with the real value; nit |
| `chat.go:252` | thermos-deep | Second tool call in a turn dropped | Pre-existing early-return pattern |

## Skipped
- Delta BPR: skipped, no new library or API surface.
