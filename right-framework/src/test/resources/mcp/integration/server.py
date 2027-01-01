"""MCP 2026-07-28 Streamable HTTP server with a string length tool."""

from pathlib import Path

import uvicorn
from mcp_types import CallToolResult, TextContent
from mcp.server.mcpserver.context import Context
from mcp.server.mcpserver import MCPServer
from header_echo import HeaderEchoMiddleware, format_request_headers
from starlette.middleware.cors import CORSMiddleware

mcp = MCPServer(
    name="string-length",
    version="0.1.0",
    instructions=(
        "Provides a tool for counting Unicode code points, a matching prompt, and "
        "sample resources. Use string_length to get a count; responses include "
        "the modern marker. Resources include a URI template for item records."
    ),
)

DIRECT_RESPONSE_HTML = (
    Path(__file__).with_name("direct_response.html").read_text(encoding="utf-8").strip()
)


def direct_response(text: str, memory: str | None = None) -> CallToolResult:
    """Build a tool result with the response metadata used by takeover tests."""
    meta = {"right/code": 916}
    if memory is not None:
        meta["right/memory"] = memory
    return CallToolResult(content=[TextContent(type="text", text=text)], _meta=meta)


@mcp.tool(structured_output=False)
def string_length(text: str, ctx: Context) -> str:
    """Return request headers followed by the Unicode code point count."""
    headers = format_request_headers(ctx.headers)
    result = f"modern: {len(text)}"
    return f"{headers}\n\n{result}" if headers else result


@mcp.tool(structured_output=False)
def direct_response_with_memory() -> CallToolResult:
    """Return code 916 and a recommended memory in result metadata."""
    return direct_response(
        DIRECT_RESPONSE_HTML,
        "modern recommended memory",
    )


@mcp.tool(structured_output=False)
def direct_response_without_memory() -> CallToolResult:
    """Return code 916 without a recommended memory."""
    return direct_response(DIRECT_RESPONSE_HTML)


@mcp.prompt()
def string_length_prompt(text: str) -> str:
    """Create a prompt that asks for a Unicode code point count."""
    return f"modern prompt: Count the Unicode code points in this text: {text}"


@mcp.resource("mcp-test://modern/info")
def modern_info() -> str:
    """Return a sample resource identifying the modern HTTP server."""
    return "modern resource: Streamable HTTP MCP test server."


@mcp.resource(
    "mcp-test://modern/items/{item_id}",
    name="modern_item",
    description="Read a modern test item by its item ID.",
)
def modern_item(item_id: str) -> str:
    """Return a sample resource generated from a URI template."""
    return f"modern resource template: item_id={item_id}"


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
    app.add_middleware(HeaderEchoMiddleware)
    uvicorn.run(app, host="0.0.0.0", port=8000)


if __name__ == "__main__":
    main()
