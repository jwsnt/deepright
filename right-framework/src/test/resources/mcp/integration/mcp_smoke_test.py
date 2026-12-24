"""Smoke-test both MCP servers over Streamable HTTP."""

import asyncio

from mcp import Client


MODERN_SERVER_URL = "http://127.0.0.1:8000/mcp"
LEGACY_SERVER_URL = "http://127.0.0.1:7999/mcp"


def result_text(result: object) -> str:
    return "".join(
        item.text
        for item in getattr(result, "content", [])
        if getattr(item, "text", None) is not None
    ).strip()


def validate_header_report(text: str, expected_result: str) -> bool:
    """Check the tool text includes an HTTP header block and result suffix."""
    header_block, separator, result = text.rpartition("\n\n")
    return bool(separator and header_block.strip() and result == expected_result)


async def test_legacy_server() -> None:
    async with Client(LEGACY_SERVER_URL) as client:
        if client.protocol_version != "2025-06-18":
            raise AssertionError(
                f"Expected legacy protocol 2025-06-18, got {client.protocol_version}"
            )

        tools = await client.list_tools()
        if not any(tool.name == "string_length" for tool in tools.tools):
            raise AssertionError("The legacy server did not list string_length")

        result = await client.call_tool("string_length", {"text": "你好"})
        text = result_text(result)
        if (
            result.is_error
            or getattr(result, "structured_content", None) is not None
            or not validate_header_report(text, "legacy: 2")
        ):
            raise AssertionError(
                "Expected unstructured request headers followed by legacy: 2, "
                f"got {result!r}"
            )

        print(
            "Legacy Streamable HTTP test passed: "
            f"protocol={client.protocol_version}, result={text}"
        )


async def test_modern_server() -> None:
    async with Client(MODERN_SERVER_URL) as client:
        tools = await client.list_tools()
        if not any(tool.name == "string_length" for tool in tools.tools):
            raise AssertionError("The modern server did not list string_length")

        result = await client.call_tool("string_length", {"text": "你好"})
        text = result_text(result)
        if (
            getattr(result, "is_error", False)
            or getattr(result, "structured_content", None) is not None
            or not validate_header_report(text, "modern: 2")
        ):
            raise AssertionError(
                "Expected unstructured request headers followed by modern: 2, "
                f"got {result!r}"
            )

        print(f"Modern Streamable HTTP test passed: result={text}")


async def main() -> None:
    await test_modern_server()
    await test_legacy_server()


if __name__ == "__main__":
    asyncio.run(main())
