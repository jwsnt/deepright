"""Legacy Streamable HTTP MCP server implemented with Prefect's FastMCP."""

import os

from fastmcp import Context, FastMCP
from header_echo import HeaderEchoMiddleware, format_request_headers
from starlette.middleware import Middleware
from starlette.middleware.cors import CORSMiddleware


mcp = FastMCP(
    "string-length-legacy",
    instructions=(
        "Provides a tool for counting Unicode code points, a matching prompt, and "
        "sample resources. Use string_length to get a count; responses include "
        "the legacy marker. Resources include a URI template for item records."
    ),
)


@mcp.tool(output_schema=None)
def string_length(text: str, ctx: Context) -> str:
    """Return request headers followed by the Unicode code point count."""
    request = ctx.request_context.request
    headers = format_request_headers(getattr(request, "headers", None))
    result = f"legacy: {len(text)}"
    return f"{headers}\n\n{result}" if headers else result


@mcp.prompt()
def string_length_prompt(text: str) -> str:
    """Create a prompt that asks for a Unicode code point count."""
    return f"legacy prompt: Count the Unicode code points in this text: {text}"


@mcp.resource("mcp-test://legacy/info")
def legacy_info() -> str:
    """Return a sample resource identifying the legacy HTTP server."""
    return "legacy resource: Streamable HTTP MCP test server."


@mcp.resource(
    "mcp-test://legacy/items/{item_id}",
    name="legacy_item",
    description="Read a legacy test item by its item ID.",
)
def legacy_item(item_id: str) -> str:
    """Return a sample resource generated from a URI template."""
    return f"legacy resource template: item_id={item_id}"


def main() -> None:
    """Run the legacy protocol era over Streamable HTTP."""
    mcp.run(
        transport="streamable-http",
        host="127.0.0.1",
        port=int(os.environ.get("MCP_LEGACY_PORT", "7999")),
        path="/mcp",
        middleware=[
            Middleware(HeaderEchoMiddleware),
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
                    "Mcp-Method",
                    "Mcp-Name",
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
        ],
    )


if __name__ == "__main__":
    main()
