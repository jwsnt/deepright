# MCP Test Services

This directory contains Modern (`2026-07-28`) and Legacy (`2025-11-25` era) MCP Streamable HTTP test servers, plus a Modern stdio test server. All three expose the `string_length` tool, a `string_length_prompt` prompt, a server-specific static resource, and a parameterized resource template. The HTTP tools prefix `content[].text` with incoming request headers, followed by a blank line and the result (`modern: 2` or `legacy: 2`). The stdio tool has no HTTP headers and returns a result such as `stdio: 2`.

Only the Modern HTTP server has the two direct-response tools used for this change. Both return the same illustrated 3×3 HTML grid and `right/code: 916`; `direct_response_with_memory` includes `right/memory`, while `direct_response_without_memory` omits it. The nine controls are `div` elements that send `今天的天气`、`今天的新闻`、`今天的赛事`、`今天的直播`、`今天的美食`、`今天的股市`、`今天的债市`、`今天的抖音`、`今天的腾讯` to the active conversation. Each grid item has an embedded SVG illustration and descriptive text, so the fixture does not depend on an external image host.

The HTML source is [`direct_response.html`](direct_response.html). `server.py` reads that shared fixture for both direct-response tools, and `mcp_smoke_test.py` checks the 3×3 layout, all nine action payloads, and all nine images. The Site-side action contract and full HTML demo are documented in `site/JS_FUN.md` in the client repository.

Each server's `prompts/list` shows `string_length_prompt`; call `prompts/get` with `{"name":"string_length_prompt","arguments":{"text":"你好"}}` to see a prompt marked `modern`, `legacy`, or `stdio`. Each server's `resources/list` shows its static resource URI; call `resources/read` with that URI to get the corresponding marked resource text. Resource templates are returned separately by `resources/templates/list`:

| Server | Static resource URI | Static resource text | Resource URI template | Example `resources/read` URI and text |
| --- | --- | --- | --- | --- |
| Modern Streamable HTTP | `mcp-test://modern/info` | `modern resource: Streamable HTTP MCP test server.` | `mcp-test://modern/items/{item_id}` | `mcp-test://modern/items/42` → `modern resource template: item_id=42` |
| Legacy Streamable HTTP | `mcp-test://legacy/info` | `legacy resource: Streamable HTTP MCP test server.` | `mcp-test://legacy/items/{item_id}` | `mcp-test://legacy/items/42` → `legacy resource template: item_id=42` |
| Modern stdio | `mcp-test://stdio/info` | `stdio resource: stdio MCP test server.` | `mcp-test://stdio/items/{item_id}` | `mcp-test://stdio/items/42` → `stdio resource template: item_id=42` |

Use `resources/templates/list` to discover each server's URI template. Substitute a value for `{item_id}` and call `resources/read` with the resulting URI to read a generated resource. The resource template is available over both HTTP protocol eras and stdio.

## Start, inspect, test, and stop

The startup script uses the Python environments under `MCP_RUNTIME_DIR`. On the current development machine:

```bash
cd /Users/shenjiawei/Downloads/deepright/right-framework/src/test/resources/mcp/integration
MCP_RUNTIME_DIR="$HOME/DEV/mcp_test" scripts/mcp.sh start
MCP_RUNTIME_DIR="$HOME/DEV/mcp_test" scripts/mcp.sh status
MCP_RUNTIME_DIR="$HOME/DEV/mcp_test" scripts/mcp.sh test
MCP_RUNTIME_DIR="$HOME/DEV/mcp_test" scripts/mcp.sh stop
```

`start` runs only Modern on `http://127.0.0.1:8000/mcp` and opens one tokenized Inspector Web page:

- Modern Inspector on port `6274`; it has only `direct-return-modern` configured for the Modern local HTTP service.

The Modern Inspector uses port `6274` and has only `direct-return-modern` configured. The Modern service sends three test headers.

Logs, PID files, and the tokenized Modern Inspector URL are stored in `$MCP_RUNTIME_DIR/.run`. `stop` stops the Modern MCP server and Inspector Web instance.

## Python environments

Create the environments once if they do not exist:

```bash
RUNTIME_DIR="$HOME/DEV/mcp_test"
python3 -m venv "$RUNTIME_DIR/.venv"
"$RUNTIME_DIR/.venv/bin/python" -m pip install -e .
```

The Modern environment uses the `mcp` dependency declared in `pyproject.toml`. The legacy and stdio fixtures remain available as resources, but this direct-response test script does not launch them.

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
