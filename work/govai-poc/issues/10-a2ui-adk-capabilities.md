# A2UI spec and ADK capabilities

Type: research
Status: resolved

## Question

What does the current A2UI spec (latest version and its Basic catalog) support? How do Google ADK (Go, v2.8+) and Gemini emit A2UI or generative UI? Is there official Go or Svelte renderer support? What are the limits for forms, validation and multi-step flows?

## Answer

Findings: [research/10-a2ui-adk-capabilities.md](../research/10-a2ui-adk-capabilities.md).
- **Spec:** A2UI v1.0 is current. Our code emits v0.9.1, and its `{"path":...}` bindings and `h3` text variant break under v1.0. The parser accepts only 6 of the 18 components.
- **Tooling:** ADK Go and Gemini have no A2UI support (Python only). Official renderers are React, Lit and Angular on `@a2ui/web_core`; the only Svelte renderer is a small community one.
- **Secure input:** A2UI has none, since `obscured` only masks the screen.
- **Recommended:**
  - migrate to v1.0 now
  - frontend: `web_core` with thin Svelte wrappers
  - backend: our own Go builder and validator
  - forms built deterministically from MCP tool schemas; Gemini never writes raw A2UI
  - a custom ProtectedField that posts straight to the backend and gives the agent a handle only
