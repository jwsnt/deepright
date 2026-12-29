# Iteration 20261228-3：SSE 请求携带完整会话历史

## 第一性原则

每个聊天请求都应带上同一 Chat 的近期完整对话，使模型能沿用上下文。召回上限以 Query/Answer 完整轮次数计；孤立 Query 或 Answer 必须跳过，且不占用上限。

## 需求

- `config/config.json` 顶层 `history.retrieve` 表示最多召回的完整轮数。每轮包含一条 `user` Query 和同一轮的一条 `assistant` Answer；`retrieve=N` 最多注入 N 对、2N 条历史消息。
- 查询候选时必须先确认 Query 有对应 Answer，再应用 `history.retrieve` 上限。只有 Query、Answer 缺失或轮次不完整时，该轮不进入请求上下文，也不计入召回数量；跳过不完整轮次后，应继续向前查找完整轮次以补足上限。
- 以 Query 的 64 位毫秒 `created` 时间戳选择最新轮次；时间戳相同时按持久化 ID 稳定排序。提交时按轮次从旧到新排列，每轮 Query 在对应 Answer 前。
- 请求以 OpenAI Chat `messages` 数组提交历史：每条消息包含 `role`、`content`，并额外携带 64 位整数 `created`（Unix 毫秒）。本次 Query 的 `created` 在请求发出时生成；Answer 的 `created` 记录首次收到该请求 SSE 响应数据的时间。
- 历史 Answer 内容为 SSE 完成后展示给用户的最终响应正文。凡携带 `MultiSourceNotifier` 展示标记 metadata 的响应都不拼接，覆盖 `__TASK_START__`、`__TASK_CLOSE__`、`__PROCESS__`、`__CHANGE__`、`__TARGET__`、`__DELAY__`、`__RESET__`、`__IMAGE__`、`__WARN__`、`__TID__`；因此思考气泡、footer 提示、任务徽标、文件变更和其它特殊展示响应均不会进入 Answer。`agentId` 是身份字段，不是展示标记。遵守响应重置和逻辑响应切换规则，只保留最终有效的可见回答。
- 居中对话、备忘录任务及飞书、邮件等 Connect SSE 请求按相同规则注入。系统与 developer 指令保留在最前，历史轮次按旧到新排列，本次 Query 排在历史之后。
- 仅 HTTP 成功、正常收到 `data: [DONE]` 且有可用最终 Answer 的轮次可以保存。取消、网络错误、异常 SSE、响应中断或只有 Query 的轮次不得形成完整历史对。
- 原始 `chat_log`、`agent_message_log` 和 `/api/restore` 回放继续保留原请求及 SSE 事件，不因历史配对或内容过滤而改写。

## 技术方案

- 在共享 SQLite 的 `chat_history_message` 中分别保存 `user` 与 `assistant` 记录。每个完整轮次在同一数据库事务内按 Query、Answer 顺序写入，记录毫秒级 `created`。
- 召回查询以同一 `chat_id` 下的 `user` 与对应 `assistant` 做内连接；内连接必须先于 `LIMIT history.retrieve` 执行，避免最新的孤立 Query 占用召回名额。当前实现以事务内相邻的记录 ID 标识该配对。
- 配对后按 Query 的 `created DESC`、ID 降序选出最新 N 轮，再按 Query 时间戳、轮次 ID 升序输出两条消息。Answer 时间戳保留其 SSE 首次到达时间。
- `history.retrieve` 是完整轮数，不是消息条数；配置为正整数。显式配置后以该值作为完整 Query/Answer 对的最大召回数。
- 页面请求与计划任务共用历史装配函数。SSE 正文提取按前端中心回答的过滤和重置规则执行，并覆盖服务端 `MultiSourceNotifier` / `MultiSourceFlag` 定义的全部展示 metadata 标记；带 `__RESET__` 的包只执行重置、不采纳包内文本。原始 SSE 代理、日志恢复及 Connect 插件的既有回复处理保持各自职责。

## 验收标准

- `history.retrieve=2` 时最多注入两组完整 Query/Answer，共四条历史消息；严格按旧到新排列且每组 Query 在 Answer 前。
- 最新一条若只有 Query，不返回该 Query、不消耗一轮配额，并继续向前补入最近的完整轮次。
- 最新 N 组按 Query 的 `created` 选取；时间戳相同按 ID 稳定处理。
- 每条历史消息均携带 64 位毫秒时间戳 `created`；当前 Query 使用本次请求创建时间，Answer 使用首次收到 SSE 响应数据的时间。
- 思考、CLI 及携带 `MultiSourceFlag` 展示 metadata 的响应不出现在后续模型上下文；`__RESET__` 只重置累积文本、不拼接该包文本；逻辑响应重置/切换后仅保留最终有效的可见 Answer。
- 取消、失败、不完整 SSE 及无可用 Answer 的请求不会保存可召回的部分轮次。
- 既有 SSE 原始日志、恢复回放、备忘录和 Connect 回复流程保持兼容。

## 相关实现位置

- `integration/main.go`：`persistCompletedChatHistory`、`loadChatHistoryPairs`、`injectChatHistoryMessagesAt`、`extractSSEFinalAssistantText`、`cronExecuteOnce`。
- `config/config.json`：`history.retrieve` 与 `chat.clean` 配置。
- 服务端标记定义：`/Users/shenjiawei/Downloads/deepright/server/src/main/java/ai/deepright/llm/notifier/MultiSourceNotifier.java` 与同目录的 `MultiSourceFlag.java`。
