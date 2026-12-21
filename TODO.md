# TODO

- [ ] Implement and test incremental SSE parsing for MCP 2026-07-28 Streamable HTTP. Parse SSE frames and multi-line `data:` fields, ignore comments, process request-scoped notifications, return only the response matching the request ID, surface JSON-RPC errors, and avoid buffering the entire stream before delivering events.
