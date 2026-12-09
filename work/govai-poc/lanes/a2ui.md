# Lane: a2ui

Owner: Suhas

A2UI v1.0, forms built from tool schemas, protected fields, and the flagship eBMD flow. Follow the protocol in [BOTS.md](../BOTS.md).

**Decisions (2026-12-09):** live surface updates are part of Contract 4. Result and lookup cards stay under the message that produced them, and new results never replace earlier ones. Agent-composed result surfaces are PR #8 (a Contract 4 change that needs team review). T09, T13, T23 and T24 are still in this lane.

## Queue (priority order)

### T04: A2UI v1.0 migration

- Ticket: [A2UI v1.0 migration](../tickets/04-a2ui-v1.md)
- Branch: `a2ui/04-a2ui-v1`
- Blocked by: None (can start immediately)
- May edit: `backend/internal/a2ui/`, `frontend/src/lib/a2ui/`, `frontend/src/components/organisms/A2UI.svelte`, new `frontend/src/components/a2ui/`, `frontend/package.json` (add `@a2ui/web_core`)
- Note: Done. For T09 and T13: build surfaces with `internal/a2ui/builder.go` (`NewSurface`, `ChoicePicker`, `TextField`, `Button`, `Required`, `Regex`). A new component, key or check needs a deliberate edit in both `validate.go` (`componentKeys`, `checkFunctions`) and `frontend/src/lib/a2ui/parser.ts`; the frontend policy is per-surface-profile and fail-closed. Golden fixtures live in `backend/internal/a2ui/testdata` with a copy in `frontend/src/lib/a2ui/fixtures`; `UPDATE_FIXTURES=1 go test ./internal/a2ui` rewrites both. ChoicePicker values are string lists (`["al"]`), not strings. Surfaces are live: build updates with `UpdateComponents`, `UpdateDataModel`, `DeleteSurface` (`ExamLookupUpdate` is the pattern: send the whole target component list for the same `surfaceId`; v1.0 cannot delete a component, so the client prunes components unreachable from root). The client folds updates through `frontend/src/lib/a2ui/updates.ts` and applies them on web_core in `runtime.ts`.

### T09: Forms from tool schemas

- Ticket: [Forms from tool schemas](../tickets/09-forms-from-tool-schemas.md)
- Branch: `a2ui/09-forms-from-tool-schemas`
- Blocked by: 02, 04
- May edit: new `backend/internal/a2ui/forms*.go`, the core `get_service_form` tool in `backend/internal/connectors/` (core files only, not other connectors), form-action route in `main.go`, frontend form submit in `frontend/src/lib/a2ui/`
- Note: Waits on 02 and 04.

### T13: Protected fields

- Ticket: [Protected fields](../tickets/13-protected-field.md)
- Branch: `a2ui/13-protected-field`
- Blocked by: 09, 10
- May edit: `frontend/src/components/a2ui/ProtectedField*`, the protected-post routes (wiring in `main.go`); it calls the masking and vault APIs and does not change them
- Note: Waits on 09 and 10.

### T24: Aswesuma status connector

- Ticket: [Aswesuma status connector](../tickets/24-connector-aswesuma.md)
- Branch: `a2ui/24-connector-aswesuma`
- Blocked by: 02 (direct HTTP, not the browser worker)
- May edit: `backend/internal/connectors/aswesuma/`, `browser-adapter/sites/aswesuma*` + one line in `all.go`
- Note: Locked (Suhas, 2026-12-09): uses direct HTTP, a Laravel form POST with CSRF token and cookie, so it does not wait on 08. Before you write the fixture, check the site from a Sri Lankan network with a real browser. Built in PR #18.

### T23: eBMD certificate copy (flagship)

- Ticket: [eBMD certificate copy (flagship)](../tickets/23-connector-ebmd.md)
- Branch: `a2ui/23-connector-ebmd-v2` (taken over by Suhas's bot, PR #34; the pre-built `a2ui/23-connector-ebmd` was removed)
- Blocked by: 03, 08, 09, 13
- May edit: `backend/internal/connectors/ebmd/`, `browser-adapter/sites/ebmd*` + one line in `all.go`
- Note: Last in the lane: it needs 03, 08, 09 and 13. This is the PoC demo, so test it once against the live site by hand. Locked (Suhas, 2026-12-09): the job ends at "submitted, awaiting officer approval; payment link comes by SMS" and links the official payment page as guidance, with no in-job `payment_handoff`. This ticket also passes owner and chat scope from the chat runner into in-process tool calls, because agent-started jobs currently have no owner.

## Not yours

Don't edit other lanes' owned paths. If your ticket truly needs a change there, stop and ask your owner, who coordinates with that lane's owner.
