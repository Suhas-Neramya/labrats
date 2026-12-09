# 14: Saved passwords usable by connectors

Owner: Akindu

**What to build:** A connector can take a vault credential handle as a tool argument and resolve the username and password on the server, without the agent ever seeing them. Users can list and delete saved passwords.

**Blocked by:** 02

**Status:** in progress

- [ ] MCP-seam test: a stub connector logs in with a handle, and the tool result has no password
- [ ] Deleting a credential stops further use

Spec: [spec.md](../spec.md)
