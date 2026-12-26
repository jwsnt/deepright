# Iteration 20261226-3：URL 查询自动发送与 TID 全局去重

## 第一性原则

Integration 为 Site 的 URL 自动发送提供唯一、原子、可跨 Agent、Chat 和服务进程检查的 TID 处理记录。校验失败或消息未能开始发送、未能进入队列时，不登记为已处理；登记后即使后续模型请求失败，也保留处理记录，防止同一来源消息重复提交。

## 需求

### TID 检查与登记接口

- 提供 POST /api/url_query/claim。
- 请求字段：
  - tid：字符串，去除首尾空白后不能为空。
  - agentId、chatId：正式登记时必填，表示本次处理目标。
  - checkOnly：可选布尔值。为 true 时只检查，不登记。
- checkOnly=true 仅要求 tid；必须只读，不创建记录、不改变记录。
- 正式登记使用 SQLite 原子插入。首次登记返回 claimed=true、duplicate=false；tid 已存在时返回 claimed=false、duplicate=true，不覆盖原有 Agent、Chat 或创建时间。
- tid 在整个共享数据库中全局唯一，不按 agentId 或 chatId 分区。不同 Agent 或 Chat 不能再次使用已登记的 tid。
- 接口不得发送聊天消息；发送、入队及其时机由 Site 控制。
- 接口只接受 POST。无效 JSON、空 tid、缺少正式登记所需的 agentId/chatId 或数据库错误必须返回错误响应。

### 持久化

- 复用应用共享的 SQLite data 数据库，不创建进程内去重状态或独立数据库。
- 按需创建表：

~~~sql
CREATE TABLE IF NOT EXISTS url_query_processed (
  tid TEXT PRIMARY KEY,
  agent_id TEXT NOT NULL,
  chat_id TEXT NOT NULL,
  created_at TEXT NOT NULL
)
~~~

- 正式登记使用 INSERT OR IGNORE 或等效的原子唯一键操作，保证并发请求下同一 tid 只有一个请求取得 claimed=true。
- created_at 使用 UTC RFC3339Nano 时间。
- 不保存 query 正文；当前需求没有过期时间或 HTTP 清理接口。

### 调用时机与边界

- Site 在发送前可先用 checkOnly=true 判断重复；此检查不代表已经登记。
- Agent、Chat 和容量校验通过后，Site 在消息即将开始发送前登记 tid；如果消息已成功进入繁忙会话的待发送队列，则在入队成功后登记。
- 发送前登记失败或返回 duplicate 时，Site 不得发送；队列场景需移除尚未获登记的临时队列项。
- 登记成功后的模型请求失败、取消或其他后续错误均不撤销 tid。
- Integration 仅负责持久化并提供一致接口，不解析 URL hash、不验证 Agent 是否存在、不创建 Chat、不管理待发送队列。

## 技术方案

- HTTP handler 复用 Integration 消息插入接口所用的数据库打开逻辑：运行时复用 cronDB；否则通过 resolveIntegrationDBPath 打开应用共享 data。
- 创建表后以 tid 主键执行原子插入。checkOnly 分支只查询 tid 是否存在。
- 成功响应采用现有 JSON envelope：

~~~json
{
  "status": 0,
  "data": {
    "claimed": true,
    "duplicate": false
  }
}
~~~

- checkOnly 响应中 claimed 固定为 false，duplicate 表示当前 tid 是否已存在。
- 正式登记中 claimed 表示本次请求是否成功插入；duplicate 与 claimed 相反。
- 在 Integration HTTP 路由表注册 POST /api/url_query/claim。

## 验收标准

- 首次用 tid 登记成功；同一 tid 再次从相同或不同 agentId/chatId 登记均返回 duplicate=true。
- 并发登记同一 tid 时最多一个请求返回 claimed=true。
- checkOnly 对不存在和已存在的 tid 返回正确状态，且不写入记录。
- 空白 tid、非 POST、无效 JSON 和正式登记缺少 agentId/chatId 均返回错误，不生成有效记录。
- Integration 与其他服务使用同一应用 data 数据库时，可互相看到登记结果。
- 接口本身不触发模型请求，也不保存 query 正文。

## 相关实现位置

- integration/url_query.go：SQLite 表、检查、原子登记及 HTTP handler。
- integration/message_insert.go：Integration 共享 data 数据库打开逻辑。
- integration/main.go：POST /api/url_query/claim 路由注册。
