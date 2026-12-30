# Iteration 20261230-1：全面记忆的 Proxy metadata 注入

## 第一性原则

“全面记忆”是应用级全局设置。Proxy 只根据已经保存的全局值标记发往模型服务的请求：启用时在请求 metadata 中加入 `profile_parity: true`；关闭时省略该字段。聊天请求、备忘录任务和 Connect 任务统一遵守此规则。

## 需求

### 覆盖范围

- Proxy 转发本地 Site 的 `/v1/chat/completions` 请求时，按当前全局设置补充 `metadata.profile_parity`。
- Proxy 的备忘录执行器也使用当前设置。Connect 收到的飞书、邮件等请求进入即时任务后，同样由此路径执行并携带该标记。
- 备忘录或 Connect 任务创建时不得固定 `profile_parity`；每次派发模型请求时读取当前全局设置，使保存后的切换影响后续执行。
- 启用时，字段值为布尔 `true`，与 `profile_commit` 在 metadata 中平级；服务端消费的 `metadata_data.profile_parity` 与 `metadata_data.profile_commit` 平级。
- 关闭时完全省略字段，不发送 `false`。应用级状态优先于请求中已有的同名字段；全局关闭时删除客户端提供的 `profile_parity`。

### 全局设置持久化

- Proxy 提供 `GET /api/profile_parity` 和 `POST /api/profile_parity`，供 Site 设置浮层读取和保存开关。
- 使用共享应用 SQLite 数据库的 `application_settings` 表，键为 `profile_parity`，`1` 表示启用，`0` 表示关闭。
- 数据库表或设置行不存在时按关闭处理。设置适用于整个应用，不存入 Agent `config.json`，不按 Agent、Chat 或任务划分。
- POST 接受 JSON 布尔字段 `enabled`；成功响应包含 `status: 0` 和最终 `enabled`，写入失败返回错误状态。

## 技术方案

- 复用 Proxy 的应用数据数据库连接和共享 `application_settings` 表。设置页面保存后，Proxy 在后续请求中直接读取当前持久化值，不需要重启或刷新任务记录。
- `HandleProfileParitySettings` 处理 GET/POST，路由挂载为 `/api/profile_parity`。POST 创建设置表并以 upsert 保存 `1` 或 `0`。
- `injectProxyProfileParityMetadata` 在准备转发的 metadata 上先删除来访请求中的同名键，再读应用设置；启用时添加布尔 `true`，关闭时保持省略。数据库读取异常写日志并省略此键。
- 在 `ProxyServer.HandleChatCompletions` 的最终请求 metadata 上调用注入函数，覆盖居中聊天及 Site 通过 Proxy 发起的其它标准聊天请求。
- 在 `runDueTask` 组装定时任务的模型请求时调用同一注入函数；该任务路径同时覆盖普通备忘录和 Connect 生成的飞书、邮件任务。
- 不将该状态写入 task_meta/task_detail，也不改变请求顶层字段、任务内容、`profile_commit`、取消逻辑、SSE、聊天日志或上游选择流程。

## 验收标准

- 开关启用并保存后，之后经 Proxy 转发的居中聊天、备忘录、飞书和邮件模型请求都在 metadata 中带 `profile_parity: true`。
- 关闭并保存后，请求中没有 `profile_parity` 键；包括客户端自带同名键的请求也不会带该值。
- 变更仅影响保存后的请求；任务创建后到执行前切换开关时，任务使用执行时的当前设置。
- 应用初始没有该设置时按关闭处理；开关持久化于全局应用数据库，不随 Agent 切换改变。
- 下游 metadata_data 中 `profile_parity` 与 `profile_commit` 平级。

## 相关实现位置

- `proxy/main.go:readProxyProfileParitySetting`、`writeProxyProfileParitySetting`：全局设置读写。
- `proxy/main.go:ProxyServer.HandleProfileParitySettings`：`/api/profile_parity` 管理接口。
- `proxy/main.go:injectProxyProfileParityMetadata`：请求字段注入与关闭状态清理。
- `proxy/main.go:ProxyServer.HandleChatCompletions`：Site 聊天转发入口。
- `proxy/main.go:runDueTask`：备忘录与 Connect 任务执行入口。
- `integration/iteration/20261230-1/REQUIREMENT.md`：Integration 转发侧的对应要求。
- `site/iteration/20261230-1/REQUIREMENT.md`：设置浮层及用户交互要求。
