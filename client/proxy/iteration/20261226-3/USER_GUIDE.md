# Proxy 与 URL 自动发送 TID

URL 参数解析和消息发送由 Site 负责。服务端用 tid 阻止同一来源消息被重复提交；Integration 和 Proxy 必须共享同一个应用 data SQLite，保证跨服务进程也能去重。

Site 发送 URL query 时，会在聊天请求 metadata 中带上 url_query_tid。Proxy 将此字段作为普通 metadata 透传；它不会用 tid 选择 Agent、Chat 或上游模型。Agent 和 Chat 仍由 metadata.agentId、metadata.chat 指定。

## Proxy 承载 Site 时的接口

Site 使用当前页面的 origin 请求 POST /api/url_query/claim。Proxy 直接承载 /site 页面时，需要提供与 Integration 相同的接口，并将记录写入共享的 url_query_processed 表：

~~~json
{
  "tid": "source-message-123",
  "agentId": "demo-agent",
  "chatId": "chat-001"
}
~~~

使用 checkOnly=true 时只检查 tid，不写数据库；正式登记必须提供 tid、agentId、chatId。首次登记返回 claimed=true，已处理的 tid 返回 duplicate=true。详细调用示例见 Integration 的 URL 自动发送 TID 用户指南。

**当前代码状态：** Proxy 已有聊天 metadata 透传路径，但 Proxy 路由尚未注册 /api/url_query/claim。因此在 Proxy 直接承载 Site 的部署方式下，需先完成该接口兼容；通过 Integration 提供的 Site/API 则使用 Integration 端点。
