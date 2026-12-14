# Proxy 迭代 20261211-1 使用手册

## 模块边界

本轮合作模式开关由 Integration 读取并通过 Integration 的同源 `/api/cooperation` 提供给站点。Proxy 不读取 `cooperation.config`，也不新增合作模式启动参数或状态接口。

Proxy 继续按自身当前服务地址转发普通聊天、SSE 和定时任务请求。本轮不改变 `/v1/chat/completions` 转发协议、SSE 行为或 Proxy 的上游地址持久化方式。

## 服务地址接口

Proxy 的本机受限 `/api/host` 接口用于查询和更新 Proxy 自身上游地址：

- `GET /api/host` 返回当前生效地址。
- `POST /api/host` 或 `PUT /api/host` 接受 JSON 请求体 `{"host":"https://example.com"}`，校验、保存地址并立即更新当前进程。
- `DELETE /api/host` 或 `POST /api/host?reset=true` 恢复默认地址 `https://www.deepright.cn`。

地址必须是绝对 HTTP 或 HTTPS URL，不能带查询串或片段；保存时会去掉末尾斜杠。本地 Integration 地址可写为 `http://127.0.0.1:<端口>`，例如 `http://127.0.0.1:19876`。该接口只保存 Proxy 的目标地址，不启动本地服务，也不检查目标服务健康状态。

## 文档

- [本次需求](REQUIREMENT.md)
- [Proxy 主手册](../../USER_GUIDE.md)
- [本地服务地址与 Proxy](../20261210-1/USER_GUIDE.md)
