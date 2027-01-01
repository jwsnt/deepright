# Proxy SSE 转发与 Integration 连接管理

聊天 SSE 仍由现有代理链路流式转发。连接超时、SSE 空闲读取超时、HTTP keep-alive 连接池和预热连接由 Integration 管理；Proxy 没有单独的预热配置。

Integration 使用 http.timeout.connect 或 --connect_timeout 设置上游连接期限，HTTPS 握手也受此期限约束。http.timeout.read 或 --read_timeout 设置 SSE 相邻数据之间的最大空闲时间，单位为毫秒。每收到数据后会重新计时；持续正常输出的长 SSE 不会因达到固定总时长而中断。

预热目标是当前 Integration Host 的 GET /health。Integration 的 provider.__url 服务路由由 Host 侧维护，本机不会对这些地址分别预热。预热连接数表示希望保持的长连接目标，不是聊天并发上限；超过目标的额外并发请求仍可使用一次性连接，并在响应结束后关闭。

页面发起健康检查时，请求本地 Integration 的 GET /api/health，由 Integration 再检查 Host 的 /health。该路径不使用可能阻塞的 /cli/get。/api/heartbeat 仍用于读取 cli/get 队列状态。

配置项和启动参数请查看 [Integration HTTP 配置指南](../../../integration/iteration/20261231-1/USER_GUIDE.md)。
