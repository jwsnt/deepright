# URL query 自动发送

在 Site URL 中加入 query，可在页面打开时自动向聊天提交一条消息。query 可以是中文，建议按 UTF-8 percent-encode。

~~~text
http://localhost:57896/site/?v=6b2f9f19-401916#app&query=%E4%BB%8A%E5%A4%A9%E5%87%A0%E5%BA%A6&tid=source-message-123
~~~

query 出现时必须同时提供非空 tid。tid 是消息来源方提供的字符串，用于全局阻止重复提交。没有 query 时，页面保持原有行为。

## 选择 Agent 和 Chat

agent 和 chat 都可省略：

- 省略 agent：使用页面打开时默认 Chat 对应的 Agent；未绑定时使用页面默认 Agent。
- 指定 agent：Site 会检查 Agent 是否存在；不存在时显示错误。
- 省略 chat：使用页面打开时默认 Chat。
- 指定 chat：已有 Chat 会复用；不存在时按指定 ID 新建。创建仍受最多 10 个会话的限制。
- 指定了 agent 且 Chat 已绑定到其他 Agent 时，Site 会先切换该 Chat 的 Agent，再提交 query。

完整示例：

~~~text
http://localhost:57896/site/?v=6b2f9f19-401916#app&query=%E4%BB%8A%E5%A4%A9%E5%87%A0%E5%BA%A6&agent=demo-agent&chat=chat-001&tid=source-message-123
~~~

参数可放在 URL search 或 #app 后的 fragment 中；两处存在同名参数时，以 fragment 中的值为准。Site 也会处理已打开页面中的同页 hash 变化，因此从当前页面进入这类 URL 时不需要先手动刷新。

## 忙碌会话与重复提交

目标 Chat 正在执行请求时，query 会进入该 Agent + Chat 的待发送队列；队列最多 10 条。成功开始发送或成功入队后，tid 会写入服务端共享 SQLite。之后即使模型请求失败，该 tid 仍视为已处理。

如果 tid 已经处理过，Site 显示“重复提交”，小字显示刷新倒计时。倒计时结束后会清除 query、agent、chat、tid 并刷新；其他参数（例如 v）保留。

缺少 tid、query 为空、Agent 不存在、会话达到上限或待发送队列已满时，Site 会显示居中错误提示，不发送这条 query。

URL 自动发送使用当前页面同源的 /api/url_query/claim 接口。Site 由 Integration 提供时使用 Integration 接口；若页面由 Proxy 提供，Proxy 也需提供同一接口。具体接口合同见 Integration 的 URL 自动发送 TID 用户指南。
