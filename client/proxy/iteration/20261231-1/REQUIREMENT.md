# Proxy 与 Integration 上游 HTTP 链路边界

## 需求介绍

+ 聊天代理继续将上游响应按既有 SSE 协议转发给调用方，保持状态码、必要响应头、流式分片和结束语义。
+ 上游连接超时、SSE 连续无数据超时、HTTP keep-alive 连接池和 Host 预热由 Integration 统一配置和管理；Proxy 不另行建立针对 provider.__url 的预热连接。
+ 健康检查的上游目标是 Integration 当前配置 Host 的 /health。provider.__url 对应服务地址由 Host 服务管理，本地代理只按现有业务请求转发。

## 技术细节

+ config/config.json 的 http.timeout.connect 与命令行 --connect_timeout 控制 Integration 到 Host 的连接建立；HTTPS TLS 握手包含在连接期限内。
+ http.timeout.read 与 --read_timeout 表示 SSE 相邻数据之间允许的最大空闲时间，单位为毫秒；收到数据后重新计时，不是整条 SSE 请求的总时长。
+ Integration 预热只请求 Host /health。超出 http.warmup.connection 预热连接目标的并发聊天流量可使用一次性连接，响应结束后关闭；长期预热连接由 Integration 的 HTTP 空闲池及 http.warmup.keepalive 管理。
+ Proxy 不使用 /cli/get 作为 Host 可用性探测；页面请求 /api/health 后由 Integration 转发探测 Host /health。

## 验收标准

+ 长连接设置或预热逻辑不会改写 SSE 事件内容、分片顺序、结束标记和既有错误语义。
+ Proxy 流式响应持续输出时不受总请求时长限制；上游连续无数据超过配置 read 值时由 Integration 的读取超时规则结束请求。
+ 预热目标仅为当前配置 Host 的 /health；provider.__url 不成为本地额外预热目标。
+ 预热连接数不是聊天并发上限；超过该数量的请求仍可转发，并使用完成后关闭的一次性连接。

## 撰写手册

+ 更新本目录 USER_GUIDE.md，说明 SSE 转发边界、Integration 侧的连接配置归属及预热目标。

## 相关实现

+ ../../../integration/http_warmup.go：Host 预热和上游健康探测。
+ ../../../integration/http_read_timeout.go：Integration SSE 空闲读取超时。
+ ../../../integration/main.go：Integration 聊天流式转发入口。
