"""Legacy Streamable HTTP MCP server implemented with Prefect's FastMCP."""

import os

from fastmcp import FastMCP
from starlette.middleware import Middleware
from starlette.middleware.cors import CORSMiddleware


mcp = FastMCP(
    "string-length-legacy",
    instructions=(
        "Provides a tool for counting the Unicode code points in a text string. "
        "Use string_length to get the count; results include the legacy marker."
    ),
)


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
        middleware=[
            Middleware(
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
        ],
    )


if __name__ == "__main__":
    main()
