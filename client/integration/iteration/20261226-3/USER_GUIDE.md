# Integration URL 自动发送 TID 接口

Site 使用 URL 自动发送 query 时，通过 Integration 的 POST /api/url_query/claim 检查并登记 tid。该接口只记录处理状态，不负责发送消息。

## 检查是否已处理

checkOnly=true 只查询状态，不写入数据库。此模式只需要 tid：

~~~sh
curl -X POST 'http://localhost:57896/api/url_query/claim' \
  -H 'Content-Type: application/json' \
  -d '{"tid":"source-message-123","checkOnly":true}'
~~~

响应示例：

~~~json
{
  "status": 0,
  "data": {
    "claimed": false,
    "duplicate": false
  }
}
~~~

## 登记已开始处理的消息

Site 在消息开始发送前，或消息成功加入待发送队列后，提交 tid 和目标 Agent、Chat：

~~~sh
curl -X POST 'http://localhost:57896/api/url_query/claim' \
  -H 'Content-Type: application/json' \
  -d '{"tid":"source-message-123","agentId":"demo-agent","chatId":"chat-001"}'
~~~

- 首次登记返回 claimed=true、duplicate=false。
- tid 已处理时返回 claimed=false、duplicate=true；这是正常的去重结果，不是 HTTP 错误。
- 正式登记要求 tid、agentId、chatId 均为非空字符串；tid 会去除首尾空白。
- tid 在共享 data SQLite 中全局唯一，不受 Agent 或 Chat 变化影响。登记后即使后续模型请求失败，也仍视为已处理。
- 数据表只保存 tid、agent_id、chat_id 和 created_at，不保存 query 正文，也没有自动过期规则。

Site 会在 Agent、Chat 和发送/队列容量校验后调用正式登记。直接调用该接口不会验证 Agent 是否存在，也不会创建会话或发送聊天消息。
