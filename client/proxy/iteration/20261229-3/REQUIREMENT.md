# Iteration 20261229-3：SSE 选区追加便签的 Proxy 边界

## 第一性原则

SSE 回复选区和便签是 Site 浏览器中的阅读与草稿功能。Proxy 继续透明代理现有聊天请求与 SSE 响应，不接收便签操作，也不承担 Site 的本地便签状态。

## 需求

### 请求与 SSE 行为

- 用户在 Site 的已完成 SSE 助手回复中选择文字并点击工具栏 `便签`，或单独点击回复中的文件/URL 后在操作浮层点击 `便签` 时，Site 都只在浏览器内更新当前 Chat 便签，不调用 Proxy 聊天接口或其它接口。
- Proxy 不接收选区文本、便签内容或动画事件。选区追加不得生成新的 `/v1/chat/completions` 请求、metadata 字段或独立消息类型。
- Proxy 对现有聊天请求、上游 SSE 响应、取消、连接管理、日志和恢复继续使用原有流程。选区追加不改变请求体、SSE 分块、事件顺序或结束标记。
- 便签保存在 Site 当前 Chat 的浏览器本地数据中。用户之后通过标准聊天操作发送便签内容时，Proxy 才按普通聊天请求转发其消息内容。

### 职责边界

- 选区/路径锚点识别、当前 Chat 归属、便签追加、字符上限、持久化、展开状态与飞行动画全部属于 Site。
- Proxy 不新增便签 API、Chat/便签存储、数据库 schema、配置项、日志类别或 UI 动画处理。
- 该功能不修改 Proxy 的 Agent/Chat metadata 合并、上游选择、SSE、取消或历史恢复规则。

## 技术方案

- 不修改 `ProxyServer.HandleChatCompletions`、`requestChatContext` 或 SSE 生命周期实现。Site 的选区工具栏及文件/URL 操作浮层中的 `便签` 按钮只触发本地 DOM 和现有便签持久化逻辑。
- Proxy 无需检查选区或便签状态，也不为选区追加注入请求标记。普通 Site 聊天请求仍沿用既有 metadata、标准用户消息及 Proxy 运行时处理。
- 通过 Proxy 承载的 Site 与直连 Site 使用相同前端行为；Proxy 继续按请求收到的 Agent/Chat 上下文处理后续普通聊天消息。

## 验收标准

- 点击选区工具栏或文件/URL 操作浮层中的 `便签` 时不向 Proxy 发起网络请求，不创建或取消会话请求。
- Proxy 日志、SSE 连接、Agent/Chat 上下文与历史恢复不因本地选区追加而变化。
- 用户之后发送便签内容时，Proxy 按现有标准 `/v1/chat/completions` 合同转发，回复、取消、日志及恢复行为保持不变。
- Proxy 不新增便签 API、便签存储、metadata 字段、数据库结构、配置项、日志类别或新消息类型。

## 相关实现位置

- `proxy/main.go:ProxyServer.HandleChatCompletions`：标准聊天代理与 SSE 处理入口，选区追加不改动此流程。
- `site/iteration/20261229-3/REQUIREMENT.md`：Site 侧完整的选区追加交互与技术方案。
- `integration/iteration/20261229-3/REQUIREMENT.md`：直连 Integration 时的服务端职责边界。
