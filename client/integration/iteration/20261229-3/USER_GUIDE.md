# SSE 选区追加便签：Integration 行为

在 Site 的 SSE 助手回复中选择文字并点击 `便签`，或单独点击回复中的文件/URL 后在操作浮层点击 `便签`，追加操作都只更新浏览器中当前 Chat 的便签。Integration 不会收到该次点击或便签内容，也不会新增聊天请求、接口、日志或数据库记录。

如果之后通过普通聊天操作发送便签内容，Site 会按原有聊天请求流程提交，Integration 继续沿用现有 Agent/Chat 处理、SSE、取消和历史记录行为。无需更改 Integration 配置。

服务端职责和边界见 [REQUIREMENT.md](REQUIREMENT.md)。
