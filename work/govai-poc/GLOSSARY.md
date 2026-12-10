# GOVAI glossary

- **GOVAIMCP**: the MCP server we build and host that exposes government services as tools to the agent. Replaces the abandoned WebMCP (browser `navigator.modelContext`) approach. Named `govaimcp` in code (`backend/internal/mcpserver`).
- **Workstream**: one of 4 ownership lanes of the full-product build, each owned by one team member. Not a git branch.
- **Placeholder**: the random token or keyed-hash value that replaces one sensitive value in a chat before text reaches Gemini. Scoped per chat and rehydrated only by our tools.
- **Connector**: one Go package under `internal/connectors/<agency>` that implements the Connector interface and exposes one agency's services as GOVAIMCP tools named `<agency>_<action>`.
- **Registry**: the list of registered connectors. Discovery, planning and the router read from it.
- **Protected field**: an A2UI input whose value posts straight to the backend; the agent only ever sees a handle.
