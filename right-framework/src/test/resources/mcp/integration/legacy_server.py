"""Legacy Streamable HTTP MCP server implemented with Prefect's FastMCP."""

import os

from fastmcp import Context, FastMCP
from header_echo import HeaderEchoMiddleware, format_request_headers
from starlette.middleware import Middleware
from starlette.middleware.cors import CORSMiddleware


mcp = FastMCP(
    "string-length-legacy",
    instructions=(
        "Provides a tool for counting the Unicode code points in a text string. "
        "Use string_length to get the count; results include the legacy marker."
    ),
)


@mcp.tool(output_schema=None)
def string_length(text: str, ctx: Context) -> str:
    """Return request headers followed by the Unicode code point count."""
    request = ctx.request_context.request
    headers = format_request_headers(getattr(request, "headers", None))
    result = f"legacy: {len(text)}"
    return f"{headers}\n\n{result}" if headers else result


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
