# Iteration 20261228-1：聊天只读 metadata 透传

## 第一性原则

`readonly` 是 Site 针对单个 Chat 会话发出的请求级标记。Integration 必须将请求中的 `metadata.readonly` 与其他客户端 metadata 一起转发到上游，字段与 Agent metadata 中的 `terminal` 等属性保持同级。

## 需求

- `/v1/chat/completions` 收到 `metadata.readonly: true` 时，转发后的请求 `metadata.readonly` 保持布尔值 `true`。
- `readonly` 保留在 metadata 顶层，与 `terminal`、`chat`、`agentId` 等字段同级；不得移到嵌套对象或请求体的 metadata 外。
- 请求没有 `readonly` 时，Integration 不得自行补充 `readonly: false`；上游 metadata 保持没有该字段。
- `readonly` 只来自当前请求 metadata，不得写入 Agent 配置、共享 Agent metadata、会话数据库或其他持久设置。
- metadata 合并、聊天请求开关同步、敏感字段清理和请求规范化流程不得丢弃或改写 `readonly`。
- 保持其他 metadata 字段、模型请求内容及 SSE 响应流程不变。

## 技术方案

- 在 `handleChatCompletions` 中，Integration 将 Agent 输出转换为 map 后通过 `sharedutil.MergeMetadataFields` 合并请求的 `metadata`。保留该通用合并行为，使 JSON 布尔值 `readonly` 自然进入同一顶层 map。
- `syncForwardedChatRequestFlags` 继续只同步现有顶层 Thinking、Verify、SITE 和 SWARM 兼容字段；不得将 `readonly` 当作请求体顶层别名迁移或删除。
- `pruneForwardedChatMetadata` 继续只清理明确列出的内部/受限字段，确保清理列表不包含 `readonly`。
- 在 Agent workspace、Integration 配置、知识库、会话历史及系统 metadata 完成注入后，最终序列化的聊天请求仍带有原始 `metadata.readonly`。缺少该键时不注入默认值。

## 验收标准

- 输入 metadata 含布尔值 `readonly: true` 时，Integration 发往上游 `/v1/chat/completions` 的 JSON metadata 顶层仍包含该字段和值。
- `readonly` 与 `terminal` 同处一个 metadata 对象，不出现在 metadata 外层或 Agent 子对象中。
- 输入 metadata 不含 `readonly` 时，Integration 不新增该字段。
- 注入 Agent、workspace、知识库、会话历史及系统 metadata 后，`readonly` 仍保留，其他字段和 SSE 行为不变。
- 普通聊天请求的 `readonly` 不被写入共享 Agent metadata 或持久化配置。

## 相关实现位置

- `integration/main.go`：`handleChatCompletions`、`syncForwardedChatRequestFlags`、`pruneForwardedChatMetadata` 和最终上游请求序列化。
- `connect/sharedutil/convert.go`：`MergeMetadataFields` 的请求 metadata 合并。
