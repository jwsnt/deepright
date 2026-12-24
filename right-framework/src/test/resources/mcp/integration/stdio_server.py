"""Modern MCP server over stdio for Inspector testing."""

from mcp.server.mcpserver import MCPServer


mcp = MCPServer(
    name="string-length-stdio",
    version="0.1.0",
    instructions=(
        "Provides a tool for counting the Unicode code points in a text string. "
        "Use string_length to get the count; results include the stdio marker."
    ),
)


@mcp.tool(structured_output=False)
def string_length(text: str) -> str:
    """Return the Unicode code point count with a stdio marker."""
    return f"stdio: {len(text)}"


def main() -> None:
    """Run the MCP server over stdio."""
    mcp.run(transport="stdio")


if __name__ == "__main__":
    main()
