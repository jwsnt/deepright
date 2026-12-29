# Iteration 20261229-2：Proxy 转发便签新会话的首条请求

## 第一性原则

当 Site 由 Proxy 提供时，便签创建的新 Chat 仍是标准的 Agent + Chat 会话。Proxy 应原样保留 Site 指定的会话身份和首条消息，并复用当前模型转发、metadata 注入、SSE、取消和日志机制。Proxy 只负责请求代理，不负责 Site 的 Chat 列表、便签内容或会话数量限制。

## 需求

### 请求接收与转发

- Site 点击便签 `新会话` 后，通过现有 `POST /v1/chat/completions` 将便签内容发送到新建 Chat。请求 metadata 包含来源 Chat 绑定的 `agentId`、新 Chat `chat` ID、`type: page_session` 及正常聊天所需的其它字段。
- Proxy 必须接受本进程此前未见过的 Chat ID，并按请求的 Chat ID 建立该轮请求的连接、日志和取消上下文；不得要求另行创建 Chat 或向服务端登记会话。
- 新 Chat 使用不同于来源 Chat 的 ID。Proxy 必须把新请求作为独立连接处理；来源 Chat 正在执行时，新请求不得取消、替换或串接来源 Chat 的 SSE 连接。
- Proxy 按请求 Agent 生成 Agent 上下文，保留请求中明确提供的 `agentId`、`chat` 和既有自定义 metadata，并按当前 Proxy 职责注入或覆盖运行时管理字段。
- 便签请求的 message content 与文件路径、URL、技能和 Agent token 沿用现有居中聊天格式。文件归属 Agent 保存在 Site 本地 user message 中，不是 Proxy 新增的请求字段。Proxy 继续执行当前请求规范化、metadata 处理和上游转发，不另设便签请求协议。
- 上游 SSE 流、取消、日志和可恢复历史继续使用同一新 Chat ID；前端断连时仍沿用现有恢复约定。

### 职责边界

- Proxy 不新增便签 API、Chat 创建 API、会话列表 API 或新的服务端便签存储。
- Proxy 不实施 10 个会话上限；限制和上限提示由 Site 在本地创建会话时负责。
- Proxy 不改写 Chat ID，不将新会话合并到来源 Chat，不改绑来源 Agent。
- 不增加数据库 schema、系统设置或服务配置。普通 `/v1/chat/completions` 请求及 Proxy 承载的其他 Site 流程保持不变。

## 技术方案

### 现有聊天入口

- 复用 `ProxyServer.HandleChatCompletions` 处理 `/v1/chat/completions`。入口读取请求 JSON，并通过现有 `requestChatContext` 从 metadata 取得 `agentId` 和 `chat`。
- 继续按传入 Chat ID 加载/生成 Agent 输出上下文，合并请求 metadata 并执行现有运行时注入。新会话无需单独登记；新 Chat ID 第一次出现在聊天请求时即可进入标准处理流程。
- 请求中的 Agent ID 继续参与现有 Agent metadata、工作区和知识库上下文选择。校验及错误响应沿用普通聊天流程；不能因为 Site 刚创建 Chat 就静默把请求改绑到另一个 Chat 或 Agent。

### 上游和 SSE 生命周期

- 请求继续经过 `syncForwardedChatRequestFlags`、`normalizeForwardedChatRequest` 及 Proxy 现有 metadata 注入后，序列化并发送至当前配置的上游 `/v1/chat/completions`。
- 保留 `messages[0].content`、模型、stream 标志及由 Site 生成的 Chat/Agent metadata。按既有规则合并其它 metadata；Proxy 管理的系统环境、Agent 和运行时字段仍由 Proxy 自身逻辑处理。
- 用新 Chat ID 构造现有 `connKey`、`activeConn` 和日志上下文。标准 SSE 响应继续回传 Site；`/api/cancel` 及刷新后的 restore 使用原 Chat ID 定位连接和日志。
- 继续使用现有按 Agent ID、Chat ID 记录会话事件及异步助手响应的机制。不要向 Proxy 日志系统额外写入便签生命周期或 UI 动画事件。

### 上限与前端数据归属

- 10 会话上限、生成 UUID、活动会话切换、便签持久化及源便签清理均属于 Site。Proxy 收到请求时只处理标准聊天会话标识，不重复执行前端容量逻辑。
- Proxy 不接收独立的“便签内容”字段。Site 将便签内容编码进标准用户消息 content；文件归属 Agent 只由 Site 保存在本地历史中，不作为 Proxy 请求合同的一部分。
- Proxy 转发成功或失败都沿用既有接口与错误语义；前端负责在 user message 写入新 Chat 前失败时保留原便签，以及在写入后按需求清理。

## 验收标准

- Proxy 直接承载 Site 时，点击便签新会话能通过现有聊天端点发送首条消息，不需要任何新增 API 调用。
- 对未知但格式有效的新 Chat ID，Proxy 接受请求并保留该 ID；模型端收到的 metadata 使用 Site 当前 Chat 绑定 Agent 和新 Chat ID。
- 便签消息 content、模型、stream 和现有附件/技能 token 合同与标准居中消息一致，Proxy 的运行时 metadata 处理保持生效。
- SSE、会话日志、取消及 restore 均针对新 Chat ID 工作，不与来源 Chat 串流或合并。
- 来源 Chat 正在执行时发起的新 Chat 请求可以同时进入 Proxy；两个连接和取消操作保持 Chat ID 隔离。
- Proxy 不新增便签存储、Chat 预创建接口、数据库 schema、服务端会话上限或新的消息类型。
- 普通 Proxy 聊天、已有 Chat 的转发、系统环境 metadata 和其它服务行为保持现有规则。

## 相关实现位置

- `proxy/main.go:ProxyServer.HandleChatCompletions`：聊天请求解析、metadata 合并、请求规范化、上游转发、SSE 及连接管理。
- `proxy/main.go:requestChatContext`：从 metadata 读取 Agent/Chat 上下文。
- `proxy/iteration/20261229-2/USER_GUIDE.md`：Proxy 承接该功能时的服务端行为说明。
- `site/iteration/20261229-2/REQUIREMENT.md`：Site 创建 Chat 并发送便签内容的完整流程。
