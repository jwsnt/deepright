# Proxy 对便签新会话请求的处理

当 Site 由 Proxy 提供时，便签 `新会话` 会让 Site 在后台新建本地 Chat，再通过 Proxy 已有的 `POST /v1/chat/completions` 发送便签内容。请求使用新 Chat ID 和来源会话绑定的 Agent ID；Proxy 按普通聊天流程合并 metadata 并将请求转发到上游模型服务。Site 不切换当前选中的 Chat；来源 Chat 正在运行时，Proxy 按独立 Chat ID 并行处理新请求。

Proxy 为该 Chat 沿用现有 SSE、日志、停止、取消和恢复行为。新 Chat 不需要服务端预创建；10 个会话上限、便签持久化和清理均由 Site 管理。Proxy 不新增便签 API、设置项或数据库结构，也不会将消息合并到来源会话。

无需调整 Proxy 配置。使用 Proxy 承载的 Site，在便签中点击 `新会话` 即可按当前会话 Agent 创建并发送。

详细请求合同和转发方案见 [REQUIREMENT.md](REQUIREMENT.md)。
