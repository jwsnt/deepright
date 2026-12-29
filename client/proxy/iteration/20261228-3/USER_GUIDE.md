# 带会话历史的请求转发

Proxy 的 `/v1/chat/completions` 会转发请求中的 OpenAI Chat `messages`。当调用方提交历史轮次时，Proxy 会保留每条消息的 `role`、`content`、顺序和 `created` 时间戳，并继续转发原始 SSE 响应。

会话历史的保存和召回由 Integration 完成。Integration 根据 `config/config.json` 的 `history.retrieve` 选取同一 Chat 的最新完整 Query/Answer 对，再通过 Proxy 转发；Proxy 不单独读取历史配置，也不创建第二份会话历史。

Answer 的 SSE 片段聚合、思考和 CLI 展示内容过滤由 Integration 在 SSE 正常结束后处理。Integration 会排除所有 `MultiSourceNotifier` 展示标记 metadata 响应：`__TASK_START__`、`__TASK_CLOSE__`、`__PROCESS__`、`__CHANGE__`、`__TARGET__`、`__DELAY__`、`__RESET__`、`__IMAGE__`、`__WARN__`、`__TID__`。Proxy 保持 SSE 流式转发和原始日志行为，不改变客户端看到的事件。
