# Iteration 20261229-2：承接 Site 便签创建的新会话请求

## 第一性原则

Integration 应将 Site 新建 Chat 的第一条消息视为普通的页面会话请求。Agent 和 Chat 的身份由请求 metadata 明确指定，必须在 Agent 上下文选择、上游转发、会话日志、取消及恢复中保持一致。会话创建、10 个会话上限、便签状态及新建动画属于 Site 职责，不应复制到 Integration。

## 需求

### 请求合同

- Site 在便签中新建 Chat 后，通过现有 `POST /v1/chat/completions` 请求发送便签内容，并在顶层 metadata 中携带 `agentId`、新 Chat 的 `chat` ID、`type: page_session` 以及现有请求所需字段。
- 请求中的 `agentId` 必须是创建来源 Chat 绑定的 Agent；`chat` 必须是新建 Chat 的唯一 ID。服务端不得因新 Chat 尚未出现在 Integration 日志中而拒绝首次请求，也不得静默改写这两个字段。
- 新 Chat 使用不同于来源 Chat 的 ID。Integration 必须把新请求作为独立连接处理；即使来源 Chat 的请求正在运行，也不得因新 Chat 请求而取消、替换或串接来源 Chat 的 SSE 连接。
- Integration 应按请求 Agent 解析 Agent metadata 和工作区，并将请求绑定到传入的 Chat ID。新 Chat 的第一条消息及后续响应按同一 Agent + Chat 作用域处理。
- 便签文本、换行、资源路径/URL 和技能/Agent token 沿用居中对话的既有消息合同。文件归属 Agent 保存在 Site 本地 user message 中，不是 Integration 新增的请求字段。
- 请求成功时保持标准 SSE 流式响应；现有取消、超时、错误和刷新恢复行为继续按 Chat ID 工作。

### 职责边界

- Integration 不新增创建 Chat、便签读取或便签清理 API；不保存浏览器便签及 Site 会话列表。
- Integration 不执行 Site 的 10 会话上限判断。该上限由 Site 在本地新建 Chat 前统一控制，Integration 接受符合现有请求合同的 Chat ID。
- 对该功能不增加数据库表、数据库列或配置项。继续使用现有聊天请求日志、Agent/Chat 事件记录、历史及活跃连接管理。
- 原有 `/v1/chat/completions` 直连 Integration 的请求和经其它兼容入口到达 Integration 的聊天请求均保持既有行为。

## 技术方案

### 上下文解析与 Agent 选择

- 复用 `requestChatContext(reqData["metadata"])` 读取并去除首尾空白的 `agentId` 和 `chat`。新 Chat 的 ID 无需预登记；首次请求即是 Integration 建立该 Agent + Chat 活跃记录和日志的入口。
- `handleChatCompletions` 使用传入 `chat` 选择 Chat 相关 Agent 输出上下文，再按当前规则合并请求 metadata。请求的 Agent ID 继续参与既有路由、Agent 上下文及辅助元数据处理，不因新 Chat ID 未登记而回退成服务默认 Chat。
- Agent、模型及其它校验和错误处理继续沿用普通聊天请求的现有流程；不为便签入口另建校验、默认 Agent 回退或错误类型。

### 转发与会话生命周期

- 在 Integration 现有 `handleChatCompletions` 流程中处理请求：解析 JSON、加载 Agent 输出、合并 metadata、注入 Integration 运行时字段、规范化请求、序列化并转发至配置的上游 `/v1/chat/completions`。
- 不为便签请求构造不同的请求体或新的流式连接。消息 content 和模型参数保持 Site `sendCenterMessage` 生成的标准格式；Integration 原有的 metadata、知识库、MCP、沙盒和模型配置处理仍照常执行。
- 会话日志提取 `metadata.agentId`、`metadata.chat`、`metadata.type`；按现有 `Agent + Chat` 日志键保存请求/响应。SSE connection、取消和 restore 仍使用传入 Chat ID，以便刷新后可以走原历史恢复路径。
- Site 将请求标记为 `page_session`；Integration 按现有 Chat type 规范化规则处理，不引入 `sticky_note` 等独立服务端会话类型。

### 持久化归属

- Site 本地 `chats/order/activeChat/agents/stickyNotes` 存储拥有会话列表、便签原文和便签清除时机；Integration 不读取该本地结构。
- Integration 仅继续保存现有服务端请求/响应日志及用于历史恢复的聊天记录。新 Chat 的首次 user message 由标准转发和日志流程处理，不需要服务端创建空 Chat 的预请求。
- 会话数上限提示由 Site 显示。Integration 不返回新的容量错误类型，也不为该功能改变现有上游错误映射。

## 验收标准

- 收到有效 `agentId` 与此前未见过的 `chat` ID 时，Integration 接受首次 `/v1/chat/completions` 请求并按指定 Agent 执行。
- 请求进入上游时保留正确的 Chat/Agent 上下文及便签消息 content，现有 metadata 注入不覆盖 Site 明确提供的 Chat ID。
- SSE 回复、请求日志、响应日志、取消和历史恢复均绑定到新 Chat ID；不同 Chat 不串流或串日志。
- 来源 Chat 正在执行时发起的新 Chat 请求可以同时进入 Integration；新请求不会取消或覆盖来源 Chat 的运行状态。
- Agent、上游不可用和其它错误按既有 Integration 行为报告；不会因便签入口而错误地创建或绑定另一个 Agent/Chat。
- Integration 不新增便签 API、Chat 创建 API、存储结构、服务端 10 会话限制或 `sticky_note` 请求类型。
- 现有普通聊天、直连 Integration 的 Site 页面和聊天历史恢复流程不受影响。

## 相关实现位置

- `integration/main.go:requestChatContext`：从聊天请求 metadata 解析 Agent ID 和 Chat ID。
- `integration/main.go:getAgentOutputForChat`：按 Chat 上下文读取 Agent 输出。
- `integration/main.go:handleChatCompletions`：metadata 合并、上游请求、SSE、连接管理及会话日志。
- `integration/iteration/20261229-2/USER_GUIDE.md`：Integration 承接该功能时的服务端行为说明。
- `site/iteration/20261229-2/REQUIREMENT.md`：Site 创建会话、提取便签及发送请求的流程。
