# 20261210-1：本地服务地址与 Proxy

## 服务地址

Proxy 使用当前服务地址作为上游。地址可为 HTTP 或 HTTPS 绝对 URL，不能包含查询串或片段。保存时会移除末尾斜杠。

本地服务地址格式为 http://127.0.0.1:<端口>。Proxy 收到聊天请求后，会继续将请求转发到该地址下的 /v1/chat/completions。

## 地址接口

地址管理接口仅接受本机管理请求。

- GET /api/host 返回当前地址。
- POST 或 PUT /api/host 接受 JSON 主体，其中 host 是要保存的绝对 URL。
- DELETE /api/host 恢复默认地址。

成功响应包含 status 为 0 和 data.host。无效地址返回 400，非本机管理请求返回 403。

## 本地服务职责

Site 通过 Integration 的本地服务接口启动、检查和停止本地 Java 服务。Proxy 只负责使用当前地址转发请求，不负责启动本地服务、检查端口或管理服务日志。

启用本地服务后，地址应指向 Integration 已确认就绪的回环服务。Proxy 保留原有请求体、SSE 流、取消和超时行为。
