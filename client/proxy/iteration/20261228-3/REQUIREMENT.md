# Iteration 20261228-3：透传带历史的 OpenAI Chat 请求

## 第一性原则

Proxy 位于请求转发链路中，必须保留调用方已经组装好的对话上下文。历史读取、配对和 SSE 最终回答聚合由 Integration 负责；Proxy 转发时不能丢失 `messages` 中的消息字段，也不能改写 SSE 展示内容。

## 需求

- `/v1/chat/completions` 接收符合 OpenAI Chat 结构的 `messages` 数组。每条历史消息至少含 `role` 和 `content`，并允许附带 64 位整数 `created`（Unix 毫秒）。
- 转发时保留消息顺序、`role`、`content`、`created` 及其它消息字段。不能裁剪历史消息、按条数截断或将消息转换为单个 `message` 字段。
- 保留既有请求级 `metadata.chat` 等会话信息和模型路由行为；Integration 注入的历史需随同本次 Query 一起到达上游。
- 对 SSE 响应继续按既有流式代理行为转发。Proxy 不聚合或过滤 Answer 片段，也不改变原始 SSE 事件；Integration 保存历史时会排除 `MultiSourceNotifier` 定义的展示 metadata 标记（`__TASK_START__`、`__TASK_CLOSE__`、`__PROCESS__`、`__CHANGE__`、`__TARGET__`、`__DELAY__`、`__RESET__`、`__IMAGE__`、`__WARN__`、`__TID__`）及思考、CLI 内容。
- Proxy 不负责读取 `history.retrieve` 或管理会话历史存储；收到上游请求时透传已组装的上下文。这样历史写入与召回保持在维护 Chat 和 Connect 会话的 Integration 边界。

## 技术方案

- `/v1/chat/completions` 解析请求为通用 JSON 对象，标准化既有请求字段和 metadata 后继续序列化。`messages` 中的 `created` 作为扩展字段保留。
- 转发层不对消息数组做历史查询、消息对配对、文本合并或时间排序，避免与 Integration 的完整轮次规则产生分叉。
- SSE 仍使用原始上游事件流供 Site 展示和日志恢复。最终可见 Answer 的选择及保存由 Integration 在 SSE 完成后执行。
- Proxy 自身执行的独立定时任务不应假定拥有 Integration 的会话历史数据库；本需求约束 `/v1/chat/completions` 的上下文透传。

## 验收标准

- 带多组 `user` / `assistant` 消息及 `created` 时间戳的请求，转发后消息字段、数量和顺序均完整。
- `metadata.chat` 等现有路由字段仍保留，消息历史不会被折叠到最后一条 Query。
- 上游 SSE 的事件内容和顺序保持既有透传行为；Proxy 不额外插入过滤或合并。
- 没有新增独立历史存储或 `history.retrieve` 配置职责。

## 相关实现位置

- `proxy/main.go`：`ProxyServer.HandleChatCompletions`、`normalizeForwardedChatRequest`。
- Integration 的历史持久化、完整轮次召回和最终 Answer 聚合见 `integration/iteration/20261228-3/REQUIREMENT.md`。
