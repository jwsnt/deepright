# MCP Streamable HTTP Test Services

This directory contains Modern (`2026-07-28`) and Legacy (`2025-11-25` era) MCP Streamable HTTP test servers. Both expose `string_length`. Its `content[].text` begins with the incoming HTTP request headers, one `name: value` per line, followed by a blank line and the original result (for example, `modern: 2`).

## Start, inspect, test, and stop

The startup script uses the Python environments under `MCP_RUNTIME_DIR`. On the current development machine:

```bash
cd /Users/shenjiawei/Downloads/deepright/right-framework/src/test/resources/mcp/integration
MCP_RUNTIME_DIR="$HOME/DEV/mcp_test" scripts/mcp.sh start
MCP_RUNTIME_DIR="$HOME/DEV/mcp_test" scripts/mcp.sh status
MCP_RUNTIME_DIR="$HOME/DEV/mcp_test" scripts/mcp.sh test
MCP_RUNTIME_DIR="$HOME/DEV/mcp_test" scripts/mcp.sh stop
```

`start` runs Modern on `http://127.0.0.1:8000/mcp`, Legacy on `http://127.0.0.1:7999/mcp`, and opens both tokenized Inspector Web pages. Modern Inspector uses port `6274`; Legacy uses `6273`. Each Inspector config contains two Streamable HTTP services: its matching local server and `http://127.0.0.1:9997`. The local service entries send three test headers; the server reports the request headers in the tool's `content[].text` and echoes the three test headers in the HTTP response headers.

Logs, PID files, and tokenized Inspector URLs are stored in `$MCP_RUNTIME_DIR/.run`.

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
