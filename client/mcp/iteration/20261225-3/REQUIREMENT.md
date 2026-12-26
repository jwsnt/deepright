# Iteration 20261225-3: MCP device header

## First principles

- Keep MCP transport and request semantics in the MCP proxy. Streamable HTTP requests carry the Integration device identity as an HTTP header; stdio has no HTTP headers.
- Use the same effective device ID as the UI's `GET /api/deviceId` request. Do not invent an MCP-specific ID or derive it from the Agent name.
- Add the device header to every outbound Streamable HTTP request, including protocol discovery/initialization and later MCP RPCs. Apply it consistently to one-shot CLI sessions and persistent Integration sessions.
- The Integration-managed device ID takes precedence over a configured `mcp-device` header so a service always receives the current device identity.
- Remove the unused `integration service` compatibility entry point. `integration api` remains the single CLI group for Integration API commands; `integration api device-id` remains available.

## Requirements

### HTTP header configuration

- HTTP server definitions may provide `headers` in `mcp.json`.
- A header key or value consisting of a complete `$NAME` placeholder is resolved from the Integration process environment variable `NAME` first. If absent, resolve it from the current user's exported environment by running the configured login shell in interactive login mode. Use the account's configured shell first and `$SHELL` as a fallback; this supports the shell's normal startup chain, such as zsh (`.zprofile`, `.zshrc`), bash login files plus `~/.bashrc`, and fish configuration. If Integration runs as root on Linux, resolve and run the configured runtime user's shell. Windows uses the inherited process environment. If the variable is not set in either source, keep the original placeholder as a literal value. Partial interpolation is not supported.
- Variables already present in the Integration process take precedence over shell values. In the resident Integration process, refresh the exported shell snapshot periodically using top-level `config/config.json` `env.interval` in seconds (default 30). If the field is absent or invalid, use 30 seconds and log invalid values. Read the current interval again after each refresh so a changed setting takes effect on the next cycle. Standalone CLI processes get a fresh snapshot per invocation.
- Pass the same merged environment to external commands started by Integration, including commands received through `cli/get` and `/api/cmd`: process variables take precedence, shell variables fill missing values, and the user's shell `PATH` is placed before Integration's normalized system paths. Import exported environment variables only; aliases and shell functions are not part of the process environment. Shell startup files that skip exports when there is no terminal may still omit those values.
- Header names are validated after key substitution. Two keys that resolve to the same case-insensitive HTTP header name are a configuration error.
- Existing MCP transport-owned headers remain controlled by the SDK and cannot be supplied through `mcp.json`.

### Automatic device header

- Add `mcp-device: <device ID>` to every outbound Streamable HTTP request made by the MCP proxy.
- HTTP field names are case-insensitive. HTTP libraries may display or serialize this field with canonical capitalization such as `Mcp-Device`; it is the same `mcp-device` header.
- The value is the effective ID returned by `GET /api/deviceId`, which is the configured `config/config.json` `device` value when set and otherwise Integration's generated system device ID.
- Integration's persistent global and Agent-scoped connection pools read the current effective device ID for each outbound HTTP request. A configuration refresh therefore applies to existing sessions without requiring a reconnect.
- An independent `integration mcp` CLI command resolves the same configured-or-generated device ID when it opens its one-shot connection.
- Inject `mcp-device` after applying configured headers. A configured header with any casing of the same name is replaced by the effective system value.
- The header is sent on Streamable HTTP discovery, handshake, MCP requests, keep-alive traffic, and session close requests through the shared HTTP transport.
- Do not add this header to stdio input or child-process environment. Stdio is a separate transport and has no HTTP request headers.
- Do not add `mcp-device` to the local `POST /api/mcp/call` request from CLI to Integration; it belongs on the remote MCP HTTP transport.

### Per-call MCP context headers from CLI

- `integration mcp` supports `--chat`, `--conversation`, `--language`, `--system`, `--region`, `--brand`, and `--model` options.
- When a supplied value is non-empty, add it to the corresponding outbound Streamable HTTP MCP request header:
  - `--chat` → `mcp-chat`
  - `--conversation` → `mcp-conversation`
  - `--language` → `mcp-language`
  - `--system` → `mcp-system`
  - `--region` → `mcp-region`
  - `--brand` → `mcp-brand`
  - `--model` → `mcp-model`
- Omit a corresponding header when its option is absent or empty. Preserve the supplied value.
- Ignore these options for stdio services, which have no HTTP request headers.
- Pass the values through the local CLI-to-Integration call as request context, then attach them to the remote HTTP MCP request. Do not add them as headers on the local management request.
- Apply request-specific headers without rebuilding an already established persistent MCP session. A standalone CLI handshake created for that invocation uses the same request context.
- Include request-specific header values in list-method cache identity so results for different chat, language, system, region, brand, or model values are not mixed.
- Configured HTTP headers remain in effect; request-specific CLI values override configured values with the same header name. The runtime `mcp-device` value remains authoritative and overrides a configured `mcp-device` header.

### CLI entry point cleanup

- Remove `service` from the top-level command dispatch. `integration service ...` is no longer accepted as an alias for `integration api ...`.
- Remove the alias from CLI help and the current API guide; examples use `integration api ...`.
- Keep the `integration api device-id` command and its mapping to `GET /api/deviceId`.

## Technical design

- `mcpproxy.Proxy` accepts a device-ID provider. The HTTP `RoundTripper` evaluates it on each request and sets `mcp-device` after merging configured headers.
- Integration's resident manager supplies a callback to `Config.effectiveDeviceID()`. This reuses the atomic device snapshot already used by `handleDeviceID`, including the existing periodic refresh behavior.
- The one-shot CLI uses the same device selection rules: read `config/config.json` `device`, or call the existing system ID generator when no device is configured.
- The provider is carried into global and Agent-scoped proxies and is used for reconnects as well as first handshakes.
- `mcp-device` is runtime metadata and is not inserted into or persisted in `mcp.json`; it does not affect the MCP configuration fingerprint or cache key.
- The CLI stores these seven optional values in the internal MCP call request. The local call handler converts non-empty fields to an immutable request-context header map, which the MCP proxy's HTTP `RoundTripper` merges over configured headers for the corresponding request. Stdio uses no HTTP transport and ignores the map.
- List-method cache keys include the effective per-call header map. Repeating a list request with identical values can still use the existing interval cache; different values use distinct entries.
- Existing configured header environment-variable expansion remains limited to complete `$NAME` values and is applied while parsing HTTP server configuration. `integrationUserEnvironmentLookup` checks the Integration process environment first, then reads an atomically replaceable snapshot of exported variables from the user's configured login shell. The shell probe has a five-second timeout; Bash explicitly reads `~/.bashrc` after its login startup chain. Failed periodic probes retain the last successful snapshot, and unresolved values retain the placeholder.
- The resident process starts a cancellable background refresher using `env.interval`. When the snapshot changes, it reloads global and Agent MCP configurations. A persisted digest of the resolved configuration detects changed placeholder values; only affected MCP sessions are reconfigured. Commands started later through `cli/get` or `/api/cmd` use the latest snapshot, with process variables taking precedence and user `PATH` entries before Integration's normalized system paths.

## Acceptance criteria

- Every remote Streamable HTTP request includes `mcp-device` with the same value exposed by `GET /api/deviceId`.
- The behavior covers both cached persistent sessions and newly created/recovered sessions, as well as independent CLI connections.
- A configured `mcp-device` header is replaced by the effective Integration device ID.
- Other configured HTTP headers and their `$NAME` expansion continue to work.
- Changing an exported variable in the configured shell startup environment is detected within the configured `env.interval`; subsequent commands receive the new snapshot, and MCP sessions using the changed value are reconfigured without restarting Integration.
- An invalid or missing `env.interval` uses the 30-second default; a transient shell probe failure does not erase the last successful environment snapshot.
- stdio MCP processes receive no `mcp-device` HTTP header.
- Each non-empty CLI context option is sent using its mapped `mcp-*` header to Streamable HTTP MCP calls; omitted or empty options add no header, and stdio calls ignore them.
- Different CLI context header values do not share cached list responses.
- The `integration api` command remains available; `integration service` is removed from command dispatch and current help/documentation.

## Implementation locations

- `integration/mcpproxy/proxy.go`: device provider and HTTP header injection.
- `integration/mcp_manager.go`: device provider wiring for direct CLI and persistent global/Agent proxies.
- `integration/mcp_cli.go`, `integration/mcp_manager.go`, `integration/mcpproxy/proxy.go`: CLI option parsing, request-context propagation, and per-call HTTP header/cache-key behavior.
- `integration/user_environment.go`: shell selection, environment snapshot refresh, `env.interval` parsing, and child-command environment merge.
- `integration/main.go`: resident device provider wiring and removal of the `service` dispatch alias.
- `integration/main.go`, `integration/mcp_manager.go`: background refresh startup and reconfiguration when resolved MCP configuration changes.
- `integration/api_cli.go`, `config/app/API.md`: remove the compatibility alias from help and current API documentation.
- `mcp/USER_GUIDE.md`: document HTTP header behavior.
