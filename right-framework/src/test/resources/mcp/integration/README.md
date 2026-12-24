# MCP Test Services

This directory contains Modern (`2026-07-28`) and Legacy (`2025-11-25` era) MCP Streamable HTTP test servers, plus a Modern stdio test server. All expose `string_length`. The HTTP servers prefix `content[].text` with the incoming request headers, followed by a blank line and the result (`modern: 2` or `legacy: 2`). The stdio server has no HTTP headers and returns a result such as `stdio: 2`.

## Start, inspect, test, and stop

The startup script uses the Python environments under `MCP_RUNTIME_DIR`. On the current development machine:

```bash
cd /Users/shenjiawei/Downloads/deepright/right-framework/src/test/resources/mcp/integration
MCP_RUNTIME_DIR="$HOME/DEV/mcp_test" scripts/mcp.sh start
MCP_RUNTIME_DIR="$HOME/DEV/mcp_test" scripts/mcp.sh status
MCP_RUNTIME_DIR="$HOME/DEV/mcp_test" scripts/mcp.sh test
MCP_RUNTIME_DIR="$HOME/DEV/mcp_test" scripts/mcp.sh stop
```

`start` runs Modern on `http://127.0.0.1:8000/mcp`, Legacy on `http://127.0.0.1:7999/mcp`, and opens three tokenized Inspector Web pages:

- Modern Inspector on port `6274`; it has the Modern local HTTP service and `http://127.0.0.1:9997` configured.
- Legacy Inspector on port `6273`; it has the Legacy local HTTP service and `http://127.0.0.1:9997` configured.
- stdio Inspector on port `6276`; it has the stdio service configured. Inspector starts the stdio command when you connect to it. Its Python command and `stdio_server.py` argument are relative to this directory, which is set as the process working directory. The server communicates over stdin/stdout, has no HTTP endpoint, and sends no headers.

The HTTP service entries send three test headers. The HTTP servers report request headers in the tool's `content[].text` and echo the three test headers in their HTTP response headers. The stdio Inspector uses separate sandbox and app-origin ports `6277` and `6279`.

Logs, PID files, the generated stdio Inspector config, and tokenized Inspector URLs are stored in `$MCP_RUNTIME_DIR/.run`. `stop` stops both HTTP MCP servers and all three Inspector Web instances.

## Python environments

Create the environments once if they do not exist:

```bash
RUNTIME_DIR="$HOME/DEV/mcp_test"
python3 -m venv "$RUNTIME_DIR/.venv"
"$RUNTIME_DIR/.venv/bin/python" -m pip install -e .
python3 -m venv "$RUNTIME_DIR/.venv-legacy"
"$RUNTIME_DIR/.venv-legacy/bin/python" -m pip install -r requirements-legacy.txt
```

The Modern environment uses the `mcp` dependency declared in `pyproject.toml`. The Legacy environment uses Prefect FastMCP, pinned in `requirements-legacy.txt`.

## Direct HTTP header check

Use `curl -i` against the Modern endpoint to see both the HTTP response headers and MCP response body. The `X-Random-Header-*` values appear before the blank line separating headers from the body.

```bash
curl -i 'http://127.0.0.1:8000/mcp' \
  -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' \
  -H 'Mcp-Method: tools/call' \
  -H 'Mcp-Name: string_length' \
  -H 'Mcp-Protocol-Version: 2026-07-28' \
  -H 'X-Random-Header-1: f353bd68ef77b46dfd939129' \
  -H 'X-Random-Header-2: bcc268088fa2fcedc83371f6' \
  -H 'X-Random-Header-3: e489be6422c7bc2c3d26b19d' \
  --data-raw '{
    "jsonrpc": "2.0",
    "id": 5,
    "method": "tools/call",
    "params": {
      "_meta": {
        "io.modelcontextprotocol/protocolVersion": "2026-07-28",
        "io.modelcontextprotocol/clientInfo": {"name": "curl", "version": "1.0"},
        "io.modelcontextprotocol/clientCapabilities": {}
      },
      "name": "string_length",
      "arguments": {"text": "你好"}
    }
  }'
```
