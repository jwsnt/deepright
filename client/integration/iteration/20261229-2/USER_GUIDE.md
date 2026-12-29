# Integration 对便签新会话请求的处理

Site 在后台新建会话后，会通过 Integration 已有的 `POST /v1/chat/completions` 发送便签内容。请求带有新 Chat ID 和便签所属当前会话的 Agent ID，Integration 按普通 `page_session` 聊天请求解析 Agent 上下文并转发到上游模型服务。Site 不切换当前选中的 Chat；来源 Chat 正在运行时，Integration 按独立 Chat ID 并行处理新请求。

Integration 按该 Chat ID 继续记录请求和响应，并沿用现有 SSE、停止、取消和历史恢复机制。新 Chat 无需向 Integration 预先登记；会话创建和最多 10 个会话的限制由 Site 管理。便签本身保存在 Site 浏览器的会话数据中，Integration 不会读取或存储便签。

本功能不需要新的 Integration 配置、API 或数据库迁移。通过 Integration 提供的 Site 使用便签 `新会话` 按钮即可；Agent、模型和上游请求仍按现有聊天设置处理。

详细请求合同和服务端方案见 [REQUIREMENT.md](REQUIREMENT.md)。
