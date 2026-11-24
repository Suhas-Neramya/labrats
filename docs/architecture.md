# Architecture

The supplied architecture diagram remains the longer-term direction. This version implements a chat UI, one ADK agent, one MCP tool server, and a native examination lookup service. A browser worker remains optional.

```mermaid
flowchart TD
  User[Citizen] --> UI[Svelte chat]
  UI --> API[Go HTTP API]
  API --> ADK[ADK agent]
  ADK --> Provider[Configured AI provider]
  ADK -->|SDK in-memory transport| MCP[MCP exam tools]
  External[Local MCP client] -->|Streamable HTTP /mcp| MCP
  MCP --> Native[Go native lookup sessions]
  UI -->|Human completes native hCaptcha| Captcha[hCaptcha widget]
  Captcha -->|Response token to UI only| UI
  UI -->|Token via /api/lookups/id/captcha| API
  API --> Native
  Native -->|Fixed official request| Official[Official results endpoint]
  Official -->|Matching candidate and year| Native
  Native -->|Structured result card| UI
  MCP -. Browser mode .-> Worker[Optional Playwright worker]

```

Native mode uses no browser worker. It keeps a bounded, expiring lookup record in Go, sends the human-completed token directly to the official endpoint, and validates the result before displaying it. Tokens are never sent through MCP/AI or stored in chat history. Process-local lookup state needs shared storage or session routing before scaling across Go replicas.

In optional browser mode, the browser worker uses a separate browser context for each lookup and keeps the official page alive during verification. Only UI requests receive screenshot data. The model receives tool status and structured results, not repeated browser screenshots. A normal model conversation still has token costs; deterministic browser execution and UI polling do not invoke a model.

WebMCP tools on the Svelte page are independent from the official site's implementation. The normal MCP server is our own reusable adapter and does not require doenets.lk to provide native WebMCP.

The worker's selectors, CAPTCHA viewport, and result parser must be checked against the actual portal before claiming reliable live retrieval. Fixture success is not proof that a genuine examination lookup works. Do not synthesize results when the portal changes or verification fails.

Conversation histories and the latest result card are persisted in localStorage on the user’s browser. Screenshots are not saved. Request-local ADK sessions and expiring browser contexts remain on the backend; restoring a saved conversation resumes a pending lookup only while its browser session is still alive. Before public deployment, add authentication and bind lookup access to the authenticated user rather than relying only on unguessable IDs. Add storage, document extraction, a credential vault, and additional service adapters only as those workflows are implemented.
