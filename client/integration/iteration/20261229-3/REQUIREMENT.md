# Iteration 20261229-3：SSE 选区追加便签的服务端边界

## 第一性原则

SSE 回复选区和便签是 Site 浏览器中的阅读与草稿功能。Integration 继续按现有聊天合同转发和记录 SSE，不接收便签操作，不承担 Site 的本地便签状态。

## 需求

### 职责边界

- 用户在已完成的 SSE 助手回复中选择文字并点击 Site 工具栏的 `便签`，或单独点击回复里的文件/URL 后在操作浮层中点击 `便签` 时，Site 都只在浏览器内把对应可见文字、路径或 URL 追加到当前 Chat 便签。该操作不向 Integration 发送请求，也不修改任何已有聊天请求。
- Integration 不接收选区文本、便签内容或 UI 动画事件，不增加便签字段、metadata 标记、API、数据库表或配置项。
- Integration 继续原样处理现有聊天请求、上游 SSE 响应、停止、取消、日志及历史恢复流程。选区追加不改变 SSE 报文、分块、顺序或终止语义。
- 便签仍属于 Site 当前 Chat 的浏览器本地数据。只有用户之后通过标准聊天操作主动发送内容时，该内容才会作为普通聊天消息到达 Integration。
- Site 侧的 Chat 绑定、便签持久化、字符上限、选区工具栏及动画均不在 Integration 实现或服务端持久化。

## 技术方案

- 不修改 `handleChatCompletions`、SSE 事件转发和 `eventlog` 写入流程；不为选区追加创建新的请求分支或运行时状态。
- Site 继续使用现有 SSE 助手消息 DOM 选区捕获、文件/URL 锚点工具栏及便签本地存储。无论从选区工具栏还是单击文件/URL 的操作浮层追加，都不会触发 `POST /v1/chat/completions`、取消接口或其他 Integration API。
- 用户后续发送便签内容时，仍由 Site 生成标准聊天请求并走现有 Integration 代理、Agent/Chat 上下文、SSE 与日志流程；Integration 无需知道该内容来自选区。
- Integration 与 Proxy 的服务端职责保持一致：仅按收到的标准请求处理聊天，不接收选区或便签生命周期信号。

## 验收标准

- 点击 Site 选区工具栏或文件/URL 操作浮层中的 `便签` 会在本地更新当前 Chat 便签，不向 Integration 发起网络请求。
- 选区追加过程不会新增或修改聊天日志、SSE 连接、取消状态、Agent/Chat 绑定或历史恢复记录。
- 现有 `/v1/chat/completions` 请求与 SSE 响应合同保持不变；用户随后发送便签内容时按普通聊天流程处理。
- Integration 不新增便签 API、服务端便签存储、数据库结构、配置项、metadata 字段或 UI 动画逻辑。

## 相关实现位置

- `integration/main.go:handleChatCompletions`：现有标准聊天请求、SSE 转发与日志入口，选区追加不改动此流程。
- `site/iteration/20261229-3/REQUIREMENT.md`：Site 侧选区捕获、便签追加、持久化、字符上限和动画要求。
- `proxy/iteration/20261229-3/REQUIREMENT.md`：Proxy 承载 Site 时的对应服务端职责边界。
