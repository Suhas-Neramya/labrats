# How A2UI surfaces get generated

Type: grilling
Status: resolved
Blocked by: 10

## Question

Should the agent emit A2UI JSON freely, or should forms be derived from MCP tool input schemas plus a fixed component catalog? Which catalog components are needed, and how do protected fields (passwords, sensitive values) bypass the LLM in a generated form?

## Answer

Decided by the user on 2026-12-08: migrate to A2UI v1.0 on both sides. The frontend uses `@a2ui/web_core` with thin Svelte wrappers, and the backend gets a Go builder and validator. Forms are generated from MCP tool input schemas; Gemini only picks the tool and pre-fills values, and never writes raw A2UI. A custom ProtectedField posts straight to the backend and returns a handle.
