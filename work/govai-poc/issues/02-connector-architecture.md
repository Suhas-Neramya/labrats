# Connector architecture inside GOVAIMCP

Type: grilling
Status: resolved
Blocked by: 01, 11, 13

## Question

How does a government site become MCP tools in GOVAIMCP?
- One server with per-agency Go modules, or a server per agency?
- Native HTTP or Playwright adapter, chosen per site?
- Tool naming and schema conventions.
- The connector interface the router and discovery use.
- How the human-completed captcha pattern from DoENETS generalises.
- How connectors use vault credentials without the AI seeing them.

## Answer

Decided by the user on 2026-12-08:
- **One server:** a single GOVAIMCP Go server, with one package per agency at `internal/connectors/<agency>`.
- **Shared interface:** every connector implements the same Connector interface (ID, services, MCP tools).
- **Registry:** a registry feeds discovery, planning and the router, which replaces today's stubs.
- **Access:** native HTTP where possible. Otherwise a general Playwright browser worker (browser-adapter made general, with a script per site). Requests send a normal browser User-Agent.
- **Captcha and OTP:** the general human-in-the-loop pattern from DoENETS. The user solves the captcha or types the OTP into an A2UI form.
- **Tools and passwords:** tools are named `<agency>_<action>`. Credentials resolve on the server from a vault handle.
