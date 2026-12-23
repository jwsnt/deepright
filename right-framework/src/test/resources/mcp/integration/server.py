"""MCP 2026-07-28 Streamable HTTP server with a string length tool."""

from mcp.server.mcpserver import MCPServer

mcp = MCPServer(name="string-length", version="0.1.0")


@mcp.tool()
def string_length(text: str) -> str:
    """Return the Unicode code point count with the modern server marker."""
    return f"modern: {len(text)}"


def main() -> None:
    """Run a stateless modern MCP server over Streamable HTTP."""
    mcp.run(
        transport="streamable-http",
        host="0.0.0.0",
        port=8000,
        streamable_http_path="/mcp",
        stateless_http=True,
    )


if __name__ == "__main__":
    main()
