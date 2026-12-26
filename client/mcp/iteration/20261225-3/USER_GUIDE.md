# MCP HTTP headers and device identity

## Streamable HTTP headers

For an HTTP MCP server, configured headers in the selected `mcp.json` are sent with initialization, MCP method requests, keep-alive traffic, and session close requests.

A complete `$NAME` in an HTTP header key or value refers to the `NAME` environment variable. Integration checks its own process environment first; if the variable is absent, it checks the current user's exported shell environment. An unresolved placeholder remains literal, partial interpolation is unsupported, and duplicate header names after substitution are rejected.

Integration uses the account's configured login shell, falling back to `$SHELL`. It reads the shell's normal interactive login startup files; Bash also explicitly reads `~/.bashrc`. A Linux Integration process running as root reads the configured runtime user's shell. Windows uses the environment inherited by Integration. Only exported variables are available. Startup scripts that require a real terminal may skip their exports, and shell aliases or functions are not environment variables.

The resident Integration service refreshes its shell environment snapshot at the interval configured by top-level `env.interval` in the application's `config/config.json`. The interval is in seconds and defaults to 30. Integration rereads the interval after each refresh. A successful refresh atomically replaces the shell snapshot; a failed refresh keeps the last successful snapshot. When a refreshed variable changes an MCP server's resolved configuration, Integration reconfigures that server's session. Future commands started by `cli/get` and `/api/cmd` receive the latest merged environment. A command already running keeps the environment it started with.

Process environment variables keep precedence over shell values. Therefore, an updated shell value is used only when the Integration process does not already define that variable. Standalone CLI invocations get a fresh shell snapshot for that invocation; they do not run a periodic refresher.

Configure the interval in the application's `config/config.json`:

```json
{
  "env": {
    "interval": 30
  }
}
```

```json
{
  "mcpServers": {
    "sample": {
      "type": "http",
      "url": "http://127.0.0.1:8000/mcp",
      "headers": {
        "X-Auth-Token": "$MCP_TOKEN",
        "$MCP_CUSTOM_HEADER": "$MCP_CUSTOM_VALUE"
      }
    }
  }
}
```

The MCP transport owns protocol headers such as `Accept`, `Content-Type`, `Mcp-Protocol-Version`, and `Mcp-Session-Id`; do not set these through `mcp.json`.

## Automatic `mcp-device`

Integration adds this header to every outbound Streamable HTTP request:

```http
mcp-device: <effective-device-id>
```

The value is the same effective device ID returned by the web page's `GET /api/deviceId` request. Integration uses `config/config.json`'s `device` value when present; otherwise it uses the generated system device ID. The resident Integration service reads its current device snapshot on every HTTP request, so an updated device value also applies to existing MCP sessions. An independent `integration mcp` CLI command uses the same configured-or-generated value.

HTTP header names are case-insensitive. A client library or server may display the same field as `Mcp-Device`; this is still the `mcp-device` header.

The Integration value takes precedence over a `mcp-device` header in `mcp.json`, regardless of header-name casing. This header is sent on MCP discovery and handshake as well as later RPC and session requests. It is not added to the local CLI-to-Integration management request.

stdio MCP services do not use HTTP and do not receive this header.

## Per-call MCP context headers

`integration mcp` can attach command-specific values to Streamable HTTP requests. Provide only the values needed for this MCP call:

```bash
./integration mcp --method tools/call --server sample --agent CURRENT_AGENT \
  --param '{"name":"search","arguments":{"query":"Go MCP"}}' \
  --chat chat-123 \
  --conversation conversation-456 \
  --language zh-CN \
  --system macOS \
  --region us-west \
  --brand DeepRight \
  --model gpt-4o
```

| CLI option | HTTP header |
| --- | --- |
| `--chat` | `mcp-chat` |
| `--conversation` | `mcp-conversation` |
| `--language` | `mcp-language` |
| `--system` | `mcp-system` |
| `--region` | `mcp-region` |
| `--brand` | `mcp-brand` |
| `--model` | `mcp-model` |

An omitted or empty option adds no corresponding header. These options are ignored for stdio services. They are scoped to the CLI request; they do not require an established Integration session to be recreated. A CLI-created one-shot HTTP session also carries them during its handshake. If a context header has the same name as a header configured in `mcp.json`, the CLI value takes precedence. Integration's effective `mcp-device` value remains authoritative.

## CLI command name

Use `integration api` for Integration API commands. `integration service` is not an alias. The device query command remains:

```bash
./integration api device-id
```
