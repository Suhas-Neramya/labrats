# Running the GOVAI PoC with bots

Each person runs one coding bot (Claude Code, Codex or similar) on their own **lane**. A lane is an ordered queue of tickets that only that bot works on. Lanes are split so that, as far as possible, no two bots edit the same files at the same time. Humans review and merge the PRs.

## The four lanes

| Lane | Owner | Lane file | Tickets, in priority order |
|---|---|---|---|
| core | Ashen | [lanes/core.md](lanes/core.md) | 01, 02, 03, 16, 17, 18 |
| a2ui | Suhas | [lanes/a2ui.md](lanes/a2ui.md) | 04, 09, 13, 24, 23 |
| privacy | Akindu | [lanes/privacy.md](lanes/privacy.md) | 05, 10, 11, 12, 14, 21, 22 |
| platform | Rukshan | [lanes/platform.md](lanes/platform.md) | 06, 07, 08, 15, 19, 20 |

Ready on day one: 01, 04, 05, 06, 07. Most connectors wait on 02, so 01 → 02 is the critical path: review and merge those first.

## Prompt to start a bot

> Read `work/govai-poc/BOTS.md` and run the **<lane>** lane. Do one ticket, then stop and report.

## Protocol for every bot

1. **Read first:** this file, your lane file, [spec.md](spec.md) (the 4 contracts), [GLOSSARY.md](GLOSSARY.md), and the repo `AGENTS.md` files. Read only the ticket you pick, not other lanes' tickets.
2. **Sync:** `git fetch origin`.
3. **Pick a ticket.** Take the first ticket in your lane that meets all three conditions:
   - On `origin/development`, its `**Status:**` is `todo`.
   - No open PR has `[T<NN>]` in its title (`gh pr list --search "[T<NN>] in:title"`).
   - Every ticket in its `**Blocked by:**` line has `**Status:** done` on `origin/development`.

   If nothing is ready, stop and report which merged tickets you are waiting for.
4. **Claim it.** Create branch `<lane>/<NN>-<slug>` from `origin/development` in a new worktree. Open a **draft** PR to `development` straight away, titled `<type>(<scope>): <summary> [T<NN>]`, so other bots can see the claim.
5. **Build it.** Edit only:
   - the paths your lane file lists for that ticket
   - the minimal wiring the shared files rule below allows

   Write tests at the seams the spec names: the MCP client, the chat client with the scripted model, the HTTP test server, or frontend node tests. Never call a live government site in a test; save fixtures under the connector's `testdata/`.
6. **Contracts are frozen.** The type shapes in spec.md (Connector, Job and human step, Masker, A2UI forms) change only through the ticket that introduces them. If you need a change, stop and ask your owner. Don't quietly change a shared interface.
7. **Check.** Run every check in containers. Use `make ci` once ticket 06 is merged; before that, use the commands in "Checks before `make ci` exists" below. Fix everything; never skip or weaken a test.
8. **Finish the ticket in the same PR.** Set the ticket's `**Status:**` to `done` and tick its acceptance boxes. Rebase on `origin/development` and rerun the checks.
9. **Open the PR for review.** Mark it ready for review. In the body, say what changed for users, how you checked it, what you didn't test, and which tickets it unblocks.
10. **Stop.** Report the PR link. A human reviews and merges. After 3 failed rounds of CI or review fixes, stop and ask your owner.

## Shared files (all lanes)

These files are touched by several lanes. Change them only with small wiring edits (register a route, add one line to a list), and rebase right before opening the PR:

- `backend/cmd/server/main.go`: route registration
- `backend/internal/chat/chat.go` and `instructions.go`: masking hook, agent instructions
- `backend/internal/connectors/all.go`: the one-line-per-connector registration list (created by 02)
- `backend/go.mod`, `backend/go.sum`, `frontend/package.json`, the lockfiles
- `Makefile`, the compose files

**Storage rule:** every new table goes in its own file in the storage package, with its own migration. Ticket 07 moves storage to Postgres; the PR that merges second ports whatever the other one added.

## Checks before `make ci` exists

Run these from the repo root (Git Bash on Windows needs `MSYS_NO_PATHCONV=1`):

```bash
docker run --rm -v "$PWD/backend:/src" -w /src golang:1.26.10-alpine sh -c 'go test ./... && go vet ./...'
docker run --rm -v "$PWD/frontend:/src" -w /src node:22.18.0-alpine sh -c 'npm ci && npm run check && npm test && npm run build'
docker run --rm -v "$PWD/browser-adapter:/src" -w /src mcr.microsoft.com/playwright:v1.65.1-noble sh -c 'npm ci && npm test'
```

Never run npm or Go on the host. The browser adapter tests need the Playwright image; the plain Node image fails them because it has no Chromium.
