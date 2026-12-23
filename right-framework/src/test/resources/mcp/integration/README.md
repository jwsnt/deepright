# String Length MCP Server

A Python MCP server built on the official [MCP Python SDK](https://github.com/modelcontextprotocol/python-sdk). Its SDK 2.x server implements the MCP `2026-07-28` modern per-request protocol over stateless Streamable HTTP at `http://localhost:8000/mcp`.

Both services accept a `text` string and return its Unicode code point count with a service marker. For `你好`, the Modern server returns `modern: 2` and the legacy server returns `legacy: 2`.

## Start, stop, inspect, and test the services

```bash
scripts/mcp.sh start
scripts/mcp.sh status
scripts/mcp.sh stop
```

The start command runs the Modern Streamable HTTP server on `0.0.0.0:8000`, a legacy-protocol FastMCP Streamable HTTP server on `127.0.0.1:7999/mcp` (the Modern port minus one), and two Inspector Web instances. The Modern Inspector uses port 6274 and loads [inspector-modern.json](inspector-modern.json); the Legacy Inspector uses port 6273 and loads [inspector-legacy.json](inspector-legacy.json). Each read-only Inspector config lists its local MCP service and `http://127.0.0.1:9997`, with the corresponding protocol era set per service. Both tokenized URLs are written under `.run/` and opened in the browser. Logs and PID files are stored in `.run/` with owner-only permissions.

Install the isolated Python environments initially:

```bash
python3 -m venv .venv
.venv/bin/python -m pip install -e .
python3 -m venv .venv-legacy
.venv-legacy/bin/python -m pip install -r requirements-legacy.txt
```

Test both services using the project's MCP SDK client:

```bash
scripts/mcp.sh test
```

## Connect with MCP Inspector

```bash
npx -y @modelcontextprotocol/inspector@latest --web \
  --server-url http://localhost:8000/mcp \
  --transport http \
  --protocol-era modern
```
