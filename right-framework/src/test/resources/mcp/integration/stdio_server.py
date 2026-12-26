"""Modern MCP server over stdio for Inspector testing."""

from mcp.server.mcpserver import MCPServer


mcp = MCPServer(
    name="string-length-stdio",
    version="0.1.0",
    instructions=(
        "Provides a tool for counting Unicode code points, a matching prompt, and "
        "sample resources. Use string_length to get a count; responses include "
        "the stdio marker. Resources include a URI template for item records."
    ),
)


@mcp.tool(structured_output=False)
def string_length(text: str) -> str:
    """Return the Unicode code point count with a stdio marker."""
    return f"stdio: {len(text)}"


@mcp.prompt()
def string_length_prompt(text: str) -> str:
    """Create a prompt that asks for a Unicode code point count."""
    return f"stdio prompt: Count the Unicode code points in this text: {text}"


@mcp.resource("mcp-test://stdio/info")
def stdio_info() -> str:
    """Return a sample resource identifying the stdio server."""
    return "stdio resource: stdio MCP test server."


@mcp.resource(
    "mcp-test://stdio/items/{item_id}",
    name="stdio_item",
    description="Read a stdio test item by its item ID.",
)
def stdio_item(item_id: str) -> str:
    """Return a sample resource generated from a URI template."""
    return f"stdio resource template: item_id={item_id}"


def main() -> None:
    """Run the MCP server over stdio."""
    mcp.run(transport="stdio")


if __name__ == "__main__":
    main()
