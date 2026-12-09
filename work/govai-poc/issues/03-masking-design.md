# Sensitive-data masking design

Type: grilling
Status: resolved
Blocked by: 04, 11

## Question

How is Section 1 built?
- Where do the binary classifier and the multi-class extractor run, given the raw text must not reach Gemini first?
- Placeholder format and scope (per chat).
- Store location and retention.
- Rehydration (the show-sensitive-data tool plus A2UI).
- How MCP tool calls receive real values.
- How uploaded documents get masked.

## Answer

Decided by the user on 2026-12-08. No local models; Gemini API only.
- **Detection:**
  - Layer 1: Go rules for NIC, phone, passport, exam index, vehicle number, TIN and bank account.
  - Layer 2: a Gemini Flash-Lite classifier and extractor in an isolated, stateless call, matching the diagram's binary and multi-class classifiers. **Trade-off accepted:** raw text reaches Gemini in that call, but the chat context and history never hold the value.
- **Placeholders:** random per chat, stored in the database.
- **Tool calls:** a hook rehydrates MCP tool arguments on the server.
- **Display:** a `show_sensitive_value` tool returns an A2UI surface, rendered client-side.
- **Uploads:** Gemini extracts the text, then it goes through the same masking before entering the chat context.
- **Failure:** if masking fails, the message is not sent.
