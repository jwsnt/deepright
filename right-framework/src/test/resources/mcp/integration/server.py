"""MCP 2026-07-28 Streamable HTTP server with a string length tool."""

from mcp.server.mcpserver import MCPServer
from starlette.middleware.cors import CORSMiddleware
import uvicorn

mcp = MCPServer(
    name="string-length",
    version="0.1.0",
    instructions=(
        "Provides a tool for counting the Unicode code points in a text string. "
        "Use string_length to get the count; results include the modern marker."
    ),
)


@mcp.tool()
def string_length(text: str) -> str:
    """Return the Unicode code point count with the modern server marker."""
    return f"modern: {len(text)}"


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
        ],
        expose_headers=["Mcp-Protocol-Version", "Mcp-Session-Id"],
    )
    uvicorn.run(app, host="0.0.0.0", port=8000)


if __name__ == "__main__":
    main()
