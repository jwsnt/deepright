"""MCP 2026-07-28 Streamable HTTP server with a string length tool."""

import uvicorn
from mcp.server.mcpserver.context import Context
from mcp.server.mcpserver import MCPServer
from header_echo import HeaderEchoMiddleware, format_request_headers
from starlette.middleware.cors import CORSMiddleware

mcp = MCPServer(
    name="string-length",
    version="0.1.0",
    instructions=(
        "Provides a tool for counting the Unicode code points in a text string. "
        "Use string_length to get the count; results include the modern marker."
    ),
)


@mcp.tool(structured_output=False)
def string_length(text: str, ctx: Context) -> str:
    """Return request headers followed by the Unicode code point count."""
    headers = format_request_headers(ctx.headers)
    result = f"modern: {len(text)}"
    return f"{headers}\n\n{result}" if headers else result


def main() -> None:
    """Run a stateless modern MCP server over Streamable HTTP."""
    app = mcp.streamable_http_app(
        host="0.0.0.0",
        streamable_http_path="/mcp",
        stateless_http=True,
    )
    app.add_middleware(
        CORSMiddleware,
        allow_origins=[
            "http://127.0.0.1:6274",
            "http://localhost:6274",
            "http://127.0.0.1:6273",
            "http://localhost:6273",
        ],
        allow_methods=["GET", "POST", "DELETE"],
        allow_headers=[
            "Authorization",
            "Content-Type",
            "Last-Event-ID",
            "Mcp-Protocol-Version",
            "Mcp-Session-Id",
            "X-Random-Header-1",
            "X-Random-Header-2",
            "X-Random-Header-3",
        ],
        expose_headers=[
            "Mcp-Protocol-Version",
            "Mcp-Session-Id",
            "X-Random-Header-1",
            "X-Random-Header-2",
            "X-Random-Header-3",
        ],
    )
    app.add_middleware(HeaderEchoMiddleware)
    uvicorn.run(app, host="0.0.0.0", port=8000)


if __name__ == "__main__":
    main()
