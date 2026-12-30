# Iteration 20261230-1：全面记忆的 Integration metadata 注入

## 第一性原则

“全面记忆”是应用级的全局开关，由设置页面保存到共享应用数据库。Integration 在每次转发模型请求时读取已保存状态：启用时把 `profile_parity: true` 放进请求 `metadata`；关闭时完全省略该键。开关不按 Agent、Chat 或任务分别配置。

## 需求

### 覆盖范围

- Integration 转发 `/v1/chat/completions` 请求时，按当前全局开关补充 `metadata.profile_parity`。
- Integration 自己创建并转发的定时任务也遵守同一开关，包括右侧备忘录任务以及飞书、邮件等 Connect 事件生成的任务。
- 任务执行时读取当前保存值，不在备忘录或 Connect 任务创建时固化开关快照。这样改动全局开关后，之后执行的任务会立即使用新状态。
- 启用时，请求中的 `profile_parity` 为 JSON 布尔值 `true`，与 `profile_commit` 在 metadata 中平级；转发到服务端后，对应 `metadata_data.profile_parity`，与 `metadata_data.profile_commit` 平级。
- 未启用时，metadata 中不得包含 `profile_parity`，不得发送 `false`。应用开关是权威来源：关闭时即使客户端传入该键，也要在转发前删除。

### 全局设置持久化

- Integration 提供 `GET /api/profile_parity` 和 `POST /api/profile_parity`，供 Site 读取和保存全局状态。
- 状态保存在共享应用 SQLite 数据库的 `application_settings` 表中，键为 `profile_parity`；`1` 表示启用，`0` 表示关闭。
- 首次使用时没有表或没有对应行均按关闭处理。设置不写入 Agent 的 `config.json`，不增加每个 Agent、Chat 或任务的独立开关。
- POST 只接受 JSON 布尔字段 `enabled`。成功响应包含 `status: 0` 和保存后的 `enabled`；无效请求或持久化失败返回非零 `status` 和错误信息。

## 技术方案

- 复用 Integration 当前应用数据库。运行中的服务优先用已打开的 `cronDB`，未初始化时走共享应用数据库打开函数，确保管理 API 和任务执行读取同一份全局状态。
- 增加 `application_settings` 表及 `profile_parity` 键的读写函数。读取不存在的表/行时返回 `false`；写入时创建表并通过 SQLite upsert 更新键值。
- `handleIntegrationProfileParitySettings` 实现 GET/POST 管理接口，挂载到 `/api/profile_parity`。
- `injectIntegrationProfileParityMetadata` 在合并后的 metadata 上先移除任何客户端提供的 `profile_parity`，再读取全局状态。启用时添加布尔值 `true`；读取失败时记录日志并省略该键。
- 在 `handleChatCompletions` 写出上游请求前调用注入函数；在 `cronExecuteOnce` 组装定时及 Connect 任务请求时调用同一函数。两类入口都在发送时读取状态，不缓存到任务记录。
- 保持 `profile_commit` 及其它 metadata 字段现有语义，不将 `profile_parity` 转换为顶层请求参数，也不改动响应、SSE、日志或任务数据结构。

## 验收标准

- 设置启用后，Integration 转发的普通聊天请求和后续执行的备忘录、飞书、邮件任务均带有布尔值 `metadata.profile_parity: true`。
- 设置关闭后，上述请求都省略 `profile_parity`；客户端自行带入的同名键也不会绕过全局开关。
- 切换状态并保存后，不需要重启 Integration；后续请求使用最新持久化状态。
- 新安装或没有设置记录时按关闭处理，不影响现有请求。
- 该键与 `profile_commit` 平级传递，服务端消费的 metadata_data 中能取得 `profile_parity`。

## 相关实现位置

- `integration/main.go:readIntegrationProfileParitySetting`、`writeIntegrationProfileParitySetting`：全局设置读写。
- `integration/main.go:handleIntegrationProfileParitySettings`：`/api/profile_parity` 管理接口。
- `integration/main.go:injectIntegrationProfileParityMetadata`：请求字段注入与关闭状态清理。
- `integration/main.go:handleChatCompletions`：普通聊天转发入口。
- `integration/main.go:cronExecuteOnce`：备忘录及 Connect 任务执行入口。
- `proxy/iteration/20261230-1/REQUIREMENT.md`：Proxy 转发侧的对应要求。
- `site/iteration/20261230-1/REQUIREMENT.md`：设置浮层及用户交互要求。
