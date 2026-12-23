"""Legacy Streamable HTTP MCP server implemented with Prefect's FastMCP."""

import os

from fastmcp import FastMCP


mcp = FastMCP("string-length-legacy")


@mcp.tool()
def string_length(text: str) -> str:
    """Return the Unicode code point count with the legacy server marker."""
    return f"legacy: {len(text)}"


def main() -> None:
    """Run the legacy protocol era over Streamable HTTP."""
    mcp.run(
        transport="streamable-http",
        host="127.0.0.1",
        port=int(os.environ.get("MCP_LEGACY_PORT", "7999")),
        path="/mcp",
    )


if __name__ == "__main__":
    main()
