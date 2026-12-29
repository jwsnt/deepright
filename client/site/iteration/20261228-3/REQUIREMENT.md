# Iteration 20261228-3：聊天请求使用完整历史上下文

## 第一性原则

一次 Chat 的后续请求要继续拥有同一会话上下文。Site 为当前目标 Chat 提供本次 Query 和稳定的 Chat 标识；服务器端依据持久化的完整轮次召回历史，并通过 OpenAI Chat `messages` 传给模型。

## 需求

- 居中对话发起 SSE 请求时，必须携带目标 Chat 的 `metadata.chat` 和本次 `user` Query。排队发送、重试、编辑后重发等路径都必须使用实际发送目标的 Chat ID。
- Site 继续使用 OpenAI Chat 的 `messages` 数组表达当前对话请求。Integration 会向其添加历史 `user` / `assistant` 消息及 64 位整数 `created` 时间戳；Site 不得重写或丢弃服务器返回/请求链路中的历史字段。
- 备忘录请求须携带用于标识会话的 Chat ID，使 Integration 能召回同一 Chat 的历史。飞书和邮件请求沿用各自 Connect 会话的 Chat ID，由服务端执行相同召回规则。
- 展示层可以把思考内容、CLI 子任务、状态提示和特殊控制数据展示为独立气泡或组件；这些内容不属于提交给后续请求的最终 Answer。
- Answer 的最终文本由 SSE 完成后的可见响应决定。SSE 分片需先合并为一条 `assistant` 消息，按页面的重置、逻辑响应切换和特殊展示规则过滤。凡携带 `MultiSourceNotifier` 展示标记 metadata 的响应均不拼接：`__TASK_START__`、`__TASK_CLOSE__`、`__PROCESS__`、`__CHANGE__`、`__TARGET__`、`__DELAY__`、`__RESET__`、`__IMAGE__`、`__WARN__`、`__TID__`。这包括思考气泡、footer 提示、任务徽标、文件变更及其它特殊展示内容；`agentId` 是身份 metadata，不是展示标记。
- 历史条数由 Integration 的 `config/config.json.history.retrieve` 配置，单位为完整 Query/Answer 对。Site 不提供与服务端重复的历史数量设置。
- 该改动不改变页面的消息气泡、思考展开、CLI 执行、取消请求或 SSE 恢复日志展示。

## 技术方案

- 聊天请求最终组装时使用正在发送请求的 Chat ID 写入 `metadata.chat`；当前 Query 仍按 `messages` 的 `user` 消息提交。
- Integration 在转发前记录当前 Query 时间戳并补齐服务端存储的完整历史轮次；历史 Answer 只保存 SSE 正常完成后过滤得到的最终可见正文。
- Site 原有 SSE 渲染和历史记录界面继续消费完整事件流。服务器端历史抽取排除 `MultiSourceNotifier` 的全部展示 metadata 标记响应及 `CLI|`/CLI 子任务；`__RESET__` 只清除此前累积文本，不采纳携带它的响应文本，并遵从逻辑响应切换规则。
- 飞书、邮件、备忘录由 Integration 维护 Chat 标识与请求生命周期，不依赖 Site 本地浏览器存储。

## 验收标准

- 当前 Chat 的请求含正确的 `metadata.chat` 与当前 Query；切换 Chat、排队后发送、重试及编辑重发均使用最终目标 Chat 的 ID。
- 用户请求的模型上下文包含 Integration 召回的完整历史消息，并通过 OpenAI Chat `messages` 数组按旧到新排列。
- 思考气泡、`CLI|`、CLI 子任务及带 `MultiSourceNotifier` 展示标记 metadata 的响应都不会作为历史 Answer 发送给模型；`__RESET__` 仅重置累积文本；UI 的既有实时 SSE 展示保持不变。
- 居中对话、飞书、邮件和备忘录都按同一个 `history.retrieve` 完整轮次数量规则处理。

## 相关实现位置

- `site/index.html`：当前 Chat 的消息请求组装、Chat ID metadata、SSE 展示与思考气泡处理。
- `integration/main.go`：历史轮次注入和 SSE 最终 Answer 提取，见 `integration/iteration/20261228-3/REQUIREMENT.md`。
