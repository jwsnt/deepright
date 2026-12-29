# 聊天历史上下文

居中对话会自动沿用当前 Chat 最近的完整对话；飞书、邮件和备忘录任务也由服务端按各自 Chat 召回历史。无需在页面里手动复制之前的 Query 或回答。

历史召回数量由 Integration 的 `config/config.json` 控制：`history.retrieve` 设置最多带入多少组完整 Query/Answer 对。例如 `30` 表示最多带入 30 轮历史。只有 Query、没有 Answer 的中断轮次会被跳过，不占数量。

模型上下文中的 Answer 是 SSE 完成后最终显示给用户的响应文本。凡携带 `MultiSourceNotifier` 展示标记 metadata 的 SSE 响应都不会拼入 Answer：`__TASK_START__`、`__TASK_CLOSE__`、`__PROCESS__`、`__CHANGE__`、`__TARGET__`、`__DELAY__`、`__RESET__`、`__IMAGE__`、`__WARN__`、`__TID__`。这包括思考气泡、footer 提示、任务徽标、文件变更和其他特殊展示内容。`__RESET__` 仅重置此前累积的回答文本，不拼接该响应的内容；普通身份字段 `agentId` 不属于展示标记。实时 SSE 展示及会话页面的已有记录行为不变。
