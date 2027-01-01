"""Test the two Modern HTTP direct-response tools."""

import asyncio
import re
from pathlib import Path

import httpx


MODERN_SERVER_URL = "http://127.0.0.1:8000/mcp"
MODERN_PROTOCOL_VERSION = "2026-07-28"
DIRECT_TOOL_WITH_MEMORY = "direct_response_with_memory"
DIRECT_TOOL_WITHOUT_MEMORY = "direct_response_without_memory"
DIRECT_MEMORY = "modern recommended memory"
DIRECT_RESPONSE_HTML = (
    Path(__file__).with_name("direct_response.html").read_text(encoding="utf-8").strip()
)
DIRECT_RESPONSE_MESSAGES = (
    "今天的天气",
    "今天的新闻",
    "今天的赛事",
    "今天的直播",
    "今天的美食",
    "今天的股市",
    "今天的债市",
    "今天的抖音",
    "今天的腾讯",
)
DIRECT_RESPONSE_TAGS = (
    "div",
    "div",
    "div",
    "div",
    "div",
    "div",
    "div",
    "div",
    "div",
)


def result_text(result: dict[str, object]) -> str:
    return "".join(
        item["text"]
        for item in result.get("content", [])
        if isinstance(item, dict) and isinstance(item.get("text"), str)
    ).strip()


def assert_direct_response_metadata(result: dict[str, object], memory: bool) -> None:
    """Validate the response-level code and optional recommended memory."""
    if result.get("isError"):
        raise AssertionError(f"Modern direct response returned an MCP error: {result!r}")

    meta = result.get("_meta")
    if not isinstance(meta, dict):
        raise AssertionError(f"Modern response did not expose result metadata: {result!r}")
    if meta.get("right/code") != 916:
        raise AssertionError(f"Modern expected right/code=916, got {meta!r}")

    if memory:
        if meta.get("right/memory") != DIRECT_MEMORY:
            raise AssertionError(
                f"Modern expected right/memory={DIRECT_MEMORY!r}, got {meta!r}"
            )
    elif "right/memory" in meta:
        raise AssertionError(f"Modern expected no right/memory, got {meta!r}")


async def call_direct_tool(client: httpx.AsyncClient, tool_name: str, request_id: int) -> dict[str, object]:
    response = await client.post(
        MODERN_SERVER_URL,
        headers={
            "Accept": "application/json, text/event-stream",
            "Mcp-Method": "tools/call",
            "Mcp-Name": tool_name,
            "Mcp-Protocol-Version": MODERN_PROTOCOL_VERSION,
        },
        json={
            "jsonrpc": "2.0",
            "id": request_id,
            "method": "tools/call",
            "params": {
                "_meta": {
                    "io.modelcontextprotocol/protocolVersion": MODERN_PROTOCOL_VERSION,
                    "io.modelcontextprotocol/clientInfo": {"name": "direct-response-test", "version": "1.0"},
                    "io.modelcontextprotocol/clientCapabilities": {},
                },
                "name": tool_name,
                "arguments": {},
            },
        },
    )
    response.raise_for_status()
    payload = response.json()
    if "error" in payload:
        raise AssertionError(f"Modern MCP returned an error: {payload['error']!r}")
    result = payload.get("result")
    if not isinstance(result, dict):
        raise AssertionError(f"Modern MCP response had no result: {payload!r}")
    return result


async def test_direct_responses(client: httpx.AsyncClient) -> None:
    with_memory = await call_direct_tool(client, DIRECT_TOOL_WITH_MEMORY, 1)
    assert_direct_response_metadata(with_memory, memory=True)
    with_memory_text = result_text(with_memory)
    if with_memory_text != DIRECT_RESPONSE_HTML:
        raise AssertionError(
            f"Modern expected the interactive HTML fixture, got {with_memory_text!r}"
        )
    assert_interactive_html_fixture(with_memory_text)

    without_memory = await call_direct_tool(client, DIRECT_TOOL_WITHOUT_MEMORY, 2)
    assert_direct_response_metadata(without_memory, memory=False)
    without_memory_text = result_text(without_memory)
    if without_memory_text != DIRECT_RESPONSE_HTML:
        raise AssertionError(
            f"Modern expected the interactive HTML fixture, got {without_memory_text!r}"
        )
    assert_interactive_html_fixture(without_memory_text)

    print("Modern direct-response tests passed: HTML actions and metadata are valid")


def assert_interactive_html_fixture(content: str) -> None:
    """Ensure the response is an illustrated 3-by-3 grid of controlled send actions."""
    rows = re.findall(r"<tr\b[^>]*>(.*?)</tr>", content, flags=re.IGNORECASE | re.DOTALL)
    if len(rows) != 3:
        raise AssertionError(f"Expected exactly three grid rows, got {len(rows)}")
    for row_number, row in enumerate(rows, start=1):
        if len(re.findall(r"<td\b", row, flags=re.IGNORECASE)) != 3:
            raise AssertionError(f"Expected three cells in grid row {row_number}")
    if len(re.findall(r"<img\b", content, flags=re.IGNORECASE)) != 9:
        raise AssertionError("Expected nine illustrated grid items")
    if content.count('data-action="send-message"') != 9:
        raise AssertionError("Expected exactly nine controlled send-message actions")
    for tag, message in zip(DIRECT_RESPONSE_TAGS, DIRECT_RESPONSE_MESSAGES):
        action = (
            rf'<{tag}\b(?=[^>]*\bdata-action="send-message")'
            rf'(?=[^>]*\bdata-message="{re.escape(message)}")[^>]*>'
        )
        if re.search(action, content, flags=re.DOTALL) is None:
            raise AssertionError(f"Expected {tag} action with payload {message!r}")
    if re.search(r'<\s*script\b|\son\w+\s*=|\sstyle\s*=', content, flags=re.IGNORECASE):
        raise AssertionError("Direct response must not contain executable or inline-style HTML")


async def main() -> None:
    async with httpx.AsyncClient(timeout=10, trust_env=False) as client:
        await test_direct_responses(client)


if __name__ == "__main__":
    asyncio.run(main())
