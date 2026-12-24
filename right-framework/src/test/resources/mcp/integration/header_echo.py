"""Format incoming headers for MCP test output and echo selected headers."""

from collections.abc import Mapping
from typing import Any


TEST_HEADER_NAMES = (
    b"x-random-header-1",
    b"x-random-header-2",
    b"x-random-header-3",
)


def format_request_headers(headers: Mapping[str, str] | None) -> str:
    """Format incoming request headers as one ``name: value`` line each."""
    if headers is None:
        return ""
    return "\n".join(f"{name}: {value}" for name, value in headers.items())


class HeaderEchoMiddleware:
    """Copy the three configured test headers to every HTTP response."""

    def __init__(self, app: Any) -> None:
        self.app = app

    async def __call__(self, scope: dict[str, Any], receive: Any, send: Any) -> None:
        if scope["type"] != "http":
            await self.app(scope, receive, send)
            return

        request_headers = {
            name.lower(): value for name, value in scope.get("headers", [])
        }

        async def echo_headers(message: dict[str, Any]) -> None:
            if message["type"] == "http.response.start":
                response_headers = [
                    (name, value)
                    for name, value in message.get("headers", [])
                    if name.lower() not in TEST_HEADER_NAMES
                ]
                for name in TEST_HEADER_NAMES:
                    if name in request_headers:
                        response_headers.append((name, request_headers[name]))
                message = {**message, "headers": response_headers}
            await send(message)

        await self.app(scope, receive, echo_headers)
