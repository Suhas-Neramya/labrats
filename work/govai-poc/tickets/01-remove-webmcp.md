# 01: Remove WebMCP and open up prompt changes

Owner: Ashen

**What to build:** WebMCP is gone from the app, prompt, docs, README and AGENTS.md. AGENTS.md rule 8 now allows prompt and tool changes when the chat tests pass and one teammate reviews the PR. The system prompt describes GOVAIMCP connectors instead of WebMCP.

**Blocked by:** None (can start immediately)

**Status:** todo

- [ ] Nothing in the repo mentions WebMCP or `navigator.modelContext` (case-insensitive search)
- [ ] AGENTS.md rule 8 reads as decided in the spec
- [ ] Chat still answers exam questions; `make check` passes

Spec: [spec.md](../spec.md)
