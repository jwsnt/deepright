# 聊天只读 metadata 透传

Integration 接收 Site 的 `/v1/chat/completions` 请求后，会把请求 `metadata` 合并到本机 Agent metadata，再转发给上游。

- Site 开启只读模式时，聊天请求会包含布尔值 `metadata.readonly: true`。Integration 会将它保留在 metadata 顶层，与 `terminal`、`chat`、`agentId` 等字段同级。
- Site 关闭只读模式时，请求不包含 `readonly`；Integration 不会补充 `readonly: false`。
- 只读值随当前聊天请求转发，不会写入共享 Agent metadata 或持久配置。现有 Agent、workspace、知识库及系统 metadata 注入与 SSE 响应流程保持不变。
