# Iteration 20261226-3：URL 自动发送的 Proxy 接口兼容与 TID 透传

## 第一性原则

无论 Site 由 Integration 还是 Proxy 提供，URL 自动发送都必须使用同一份全局 TID 处理记录。Proxy 不应建立另一套去重语义；模型转发只保留 URL 自动发送的来源标识，不根据 tid 路由或重复登记。

## 需求

### Site 同源 TID 接口

- Proxy 可以直接提供 /site 页面。由于 Site 通过当前 origin 请求 API，Proxy 承载页面时必须提供与 Integration 相同的 POST /api/url_query/claim 合同。
- Proxy 的接口必须读写与 Integration 相同的应用共享 data SQLite 和 url_query_processed 表，不能使用独立数据库或独立去重表。
- tid 全局唯一；checkOnly=true 只读；正式登记使用原子唯一键插入。请求和响应字段、成功及重复语义与 Integration 一致。
- 同一应用中 Integration 和 Proxy 两个进程同时运行时，必须通过 SQLite 唯一键保证跨进程去重。Proxy 不得仅依赖进程内缓存或本地 map。
- Proxy handler 不解析浏览器 URL，不决定 query、agent、chat，也不创建或切换会话；这些工作由 Site 完成。

### 聊天请求中的来源标识

- Site 发送 URL query 时会把 tid 保存在本地用户消息的 urlQueryTid 字段，并把 url_query_tid 放入聊天请求 metadata。
- Proxy 对 url_query_tid 按普通调用方 metadata 字段透明合并、转发；不得把它当作 chatId、agentId 或上游路由参数。
- TID 检查与登记由 /api/url_query/claim 完成。Proxy 的 /v1/chat/completions handler 不应再次 claim、删除或重写 url_query_tid。
- Proxy 收到的聊天请求仍使用既有 metadata.agentId 和 metadata.chat 选择 Agent、Chat，并按现有模型转发流程处理。

## 技术方案

- Proxy 的 /api/url_query/claim handler 使用 proxyAppDir 指向的应用共享 data 数据库；运行配置中的 app-dir/app 必须与 Integration 指向同一应用数据目录。
- Proxy 和 Integration 复用同一表结构：

~~~sql
CREATE TABLE IF NOT EXISTS url_query_processed (
  tid TEXT PRIMARY KEY,
  agent_id TEXT NOT NULL,
  chat_id TEXT NOT NULL,
  created_at TEXT NOT NULL
)
~~~

- 两个服务可以各自拥有 HTTP handler，但必须保持相同的参数校验、checkOnly 只读行为、原子 claim 和 JSON 响应。
- Proxy 继续使用既有聊天 metadata 合并逻辑传递 url_query_tid，不新增请求头或模型路由规则。

## 验收标准

- 从 Proxy 提供的 Site 调用 POST /api/url_query/claim，能完成只读检查和正式登记。
- 同一 tid 先经 Integration 登记、再经 Proxy 检查或登记时，Proxy 返回 duplicate=true；反向顺序亦相同。
- 并发跨进程登记同一 tid 时最多只有一个请求返回 claimed=true。
- Proxy 的 /v1/chat/completions 转发保留 metadata.url_query_tid，同时继续按 metadata.agentId/chat 处理正常请求。
- Proxy 不会因 url_query_tid 新建会话、改变 Agent、触发重复 claim 或独立保存第二份状态。

## 相关实现位置

- proxy/main.go：Proxy API 路由注册及 /v1/chat/completions 转发。
- proxy/environment_settings.go、proxyAppDir：参考共享 data SQLite 的应用目录解析方式。
- Proxy 的 URL query claim handler 与 SQLite 操作：本迭代需要补齐；当前 Proxy 路由尚未注册 /api/url_query/claim。
