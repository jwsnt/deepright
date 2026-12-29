# 完整会话历史召回

居中对话、飞书、邮件和备忘录任务的 SSE 请求会自动附带同一 Chat 的近期完整对话，模型可以参考此前的 Query 和回答继续处理。

在 Integration 使用的 `config/config.json` 中设置顶层 `history.retrieve`：

```json
{
  "history": {
    "retrieve": 30
  }
}
```

`retrieve` 是最多召回的 Query/Answer 对数，不是消息条数。设为 `30` 时最多提交 30 组完整轮次，即最多 60 条历史消息。服务端按 Query 的时间戳选取最新轮次，并在请求中按从旧到新的顺序排列。每条消息包含 OpenAI Chat `role`、`content` 字段，以及 64 位整数 `created`（Unix 毫秒）；Query 使用其创建时间，Answer 使用 SSE 响应首次到达时间。

只有 Query 没有 Answer 的中断轮次会被跳过，不会占用召回名额；服务端会继续查找更早的完整轮次。Answer 以 SSE 完成后用户实际看到的最终正文保存。所有带 `MultiSourceNotifier` 展示标记的 SSE 响应都不会拼接，包括 `__TASK_START__`、`__TASK_CLOSE__`、`__PROCESS__`、`__CHANGE__`、`__TARGET__`、`__DELAY__`、`__RESET__`、`__IMAGE__`、`__WARN__` 和 `__TID__`。这些标记承载思考气泡、footer 提示、任务徽标、文件变更或其它特殊展示逻辑；`__RESET__` 只重置已累积的回答文本，不拼接该包内容。普通身份 metadata `agentId` 不作为展示标记处理。

历史按 Chat 隔离。每次请求只在模型上下文中补充历史，不改变页面展示或原始 SSE 请求、响应日志。请求取消、失败、流中断或没有可见最终 Answer 时，不形成可召回的完整轮次。
