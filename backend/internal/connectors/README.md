# Connectors

A connector turns one agency into GOVAIMCP tools. The registry in this package holds every connector, plus a guidance-only inventory of services we have not connected yet. GOVAIMCP (`internal/mcpserver`) registers the four core tools and every connector tool from the registry, for the built-in agent and for outside MCP clients at `/mcp`.

The types are Contract 1, in [contract/contract.go](contract/contract.go). DoENETS ([doenets/connector.go](doenets/connector.go)) is the reference connector.

## Add a connector

1. **Check the source.** Use an official, permitted source. Record it in `docs/agencies.md`. Open the site from a Sri Lankan network in a real browser and note any captcha, OTP or login.
2. **Create the package** `internal/connectors/<agency>/`. The agency ID is short, lowercase and has no underscores (`drp`, `govlk`).
3. **Write the HTTP client** like DoENETS: fixed `https` hosts, a timeout of 8 seconds or less, a body cap, a redirect check that rejects other hosts, and no tool that accepts a URL. Send a normal desktop browser User-Agent. Cache only successful public responses behind HTTP routes; tools read live.
4. **Implement `contract.Connector`:**
   - `Agency()`: ID, English name (Sinhala and Tamil when you have a fluent source), home URL, access notes.
   - `Services()`: one entry per service. Use the ID already in [inventory.go](inventory.go) so your entry replaces the guidance one (for example `drp-nic-info`). Set `Connected: true` only when the tools work and are tested. Fill `Steps`, `Inputs`, `HumanSteps`, `Category` (one of `Categories`) and `Keywords` (words people use, for discovery).
   - `Tools()`: build each with `contract.NewTool`. Name it `<agency>_<action>`. The input struct is the tool's JSON Schema, so keep it to public context. Never take passwords, NICs, OTPs or captcha answers as arguments. `Result.Data` is what the agent sees: never put private results there.
5. **Optional form.** If a service has a trusted A2UI form, implement `contract.FormProvider`; `get_service_form` calls it for that service.
6. **Register it** with one line in [all.go](all.go). If it needs a shared client, add a field to `Deps`.
7. **Test it** in `internal/connectors/<agency>/`:
   - Save real responses under `testdata/` (HTML, JSON or RSS fetched once from the real site). Tests serve them from `httptest`; no test calls a live government site.
   - Cover each tool at least once through the registry or an MCP client (see `internal/mcpserver/server_test.go`), plus malformed, oversized, redirected and unavailable upstreams.
   - Check that discovery finds the service for a typical need.
8. **Run the checks** (`make ci`, or the commands in `work/govai-poc/BOTS.md`). Connector tools reach the built-in agent, so the chat tests must pass and a teammate must review the PR.

## Saved passwords

A tool that needs a portal login takes a vault handle (`vault:...`) as an argument, never a username or password. The handler resolves it on the server with `Vault.Resolve(ctx, handle, serviceID)` (see [vault.go](vault.go); `*storage.Store` implements it) and the result must not contain the secret. Declare the one method you need as a small interface in your own package. A handle is a bearer capability (Contract 3): anyone holding it can use that password for that service, because the MCP transport does not carry the user. Resolve fails for a handle saved for another service. Deleting the credential (`DELETE /api/credentials/{id}`) makes the handle fail from then on.

## What the registry checks at startup

`connectors.New` refuses: a tool not named `<agency>_<action>`, a duplicate tool or service, a core tool name, an agency ID with an underscore, a service without an English title or official URL, and a tool without a description, schema or handler. A bad connector stops the server from starting.

## Core tools

| Tool | Reads |
| --- | --- |
| `discover_government_services` | `need` (free text), `category`, `language`. Connected services first, then guidance-only ones with their official link |
| `plan_service_task` | The service's `Steps`, `Inputs`, `HumanSteps` and official link |
| `get_service_form` | The owning connector's `FormProvider` |
| `show_sensitive_value` | Not available yet (ticket 10) |

Every connector tool call goes through `Registry.Call`. That is where arguments get their real values back from placeholders (Contract 3, ticket 10).
