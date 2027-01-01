# Integration 上游 HTTP 超时、连接预热与健康探测

## 第一性原则

Integration 启动后应尽量复用到配置 Host 的 HTTP 长连接，减少首个聊天请求的建链等待；聊天并发超过预热连接数时仍应能够建立额外连接。页面健康提示检查 Integration 本地进程与远端 Host 两段链路，远端判断不得依赖可能阻塞的 /cli/get。

## 需求介绍

+ 新增 http.timeout.connect 与 http.timeout.read，均以毫秒配置上游连接超时和 SSE 连续无数据读取超时。
+ 新增 --read_timeout、--warmup_keepalive、--warmup_connection 启动参数；新增或既有的 --connect_timeout 可覆盖 config/config.json 中的 http.timeout.connect。
+ Integration 启动后异步预热当前配置 Host 的 /health，并维持目标数量的 HTTP keep-alive 连接；预热失败记录日志并继续重试。
+ 页面探活和连接预热均请求同一 Host 的 /health。页面请求由本地 Integration 代理完成；探活不能依赖远端 /cli/get。
+ config/config.json 的 http.heartbeat 改为对象：health 是页面探活轮询间隔，retry 是预热连接补足间隔，单位均为毫秒。
+ 顶层 low_power 是 0 到 1 的低功耗系数。Linux 上启用 --low_power 时按系数缩减预热连接数，最少为 1；低功耗模式下 keepalive 按 (1 + low_power) × 基础值延长。

## 技术细节

### 配置结构与覆盖

~~~json
{
  "low_power": 0.2,
  "thread": { "worker": 10, "queue": 50 },
  "http": {
    "heartbeat": { "health": 180000, "retry": 15000 },
    "debug": false,
    "timeout": { "connect": 5000, "read": 3000 },
    "warmup": { "keepalive": 120000, "connection": 2 }
  }
}
~~~

+ JSON 中的连接超时、读取超时、heartbeat 间隔和预热参数必须为正整数；low_power 范围为 0 到 1。
+ 配置优先级为程序默认值、config/config.json、命令行参数；--connect_timeout、--read_timeout、--warmup_keepalive、--warmup_connection 覆盖对应 JSON 值。--http_connect_timeout 保留为连接超时兼容别名。
+ 缺省值：connect 15000ms、read 300000ms、heartbeat.health 30000ms、heartbeat.retry 15000ms、warmup.keepalive 120000ms、warmup.connection 2。

### 上游连接与预热

+ 连接超时覆盖上游连接建立；HTTPS 的 TLS 握手也必须受该期限约束。SSE 读取超时不是整个请求的总时长：每次收到数据后重新计时，连续无数据达到 http.timeout.read 才中断。
+ SSE 空闲读取超时统一适用于普通聊天、模型配置测试和定时任务的上游 SSE 响应。
+ 预热和页面探活都只访问当前 Host 的 GET /health。provider.__url 对应的服务地址由 Host 侧维护，不由本机 Integration 单独预热。
+ http.warmup.connection 表示需保持可复用的预热连接目标数，不限制聊天请求总并发。预热连接处于 HTTP 空闲池时仍是已建立的活连接；http.warmup.keepalive 是连接在该空闲池中的保留时长，到期后连接可关闭并由后台补足。
+ 聊天请求并发超过预热连接目标数时，应为超出部分建立一次性连接；响应完成后关闭该连接，不挤占或改变预热连接目标。
+ 服务启动后立即异步执行预热，之后按 heartbeat.retry 周期检查连接数量并补足。连接失效、过期或 Host 暂时不可用时记录日志，后台持续重试；不能阻塞 Integration 启动。

### 健康探测

+ GET /api/health 用于页面检查本地 Integration 到远端 Host 的链路。Integration 在每次该接口请求时向当前 Host 发 GET /health，并以 2xx 作为远端健康。
+ 页面探活与启动预热是两个独立触发点，二者都访问 Host /health；heartbeat.health 只决定页面请求 /api/health 的间隔，heartbeat.retry 只决定连接预热补足周期。
+ GET /api/heartbeat 继续返回 cli/get 队列状态，不再承担远端 Host 健康判断。
+ --low_power 启用低功耗运行时，页面轮询间隔仍直接使用 heartbeat.health，不乘以低功耗系数。页面将低功耗启动视为默认开启节能，用户显式保存的节能偏好优先。

## 验收标准

+ 启动参数能覆盖对应 http JSON 字段；未传参时使用上述默认值，非法的非正值配置会被拒绝。
+ 低功耗下预热连接数为 max(1, ceil(connection × low_power))；keepalive 为 ceil(基础毫秒数 × (1 + low_power))。
+ 启动不等待远端预热成功；预热连接按 retry 间隔持续检查、记录失败并重试。
+ 闲置时也维持目标数量的预热连接；聊天并发超过该数时允许额外建链，并在额外请求结束后关闭一次性连接。
+ HTTP 空闲连接在 keepalive 时长后可释放；释放后由后台再次预热。SSE 长时间正常输出不会被总时长限制截断，只有连续无数据超过 read 才超时。
+ 页面请求 /api/health 时，Integration 探测 Host /health；探活链路不访问 /cli/get，/api/heartbeat 仍返回 cli/get 队列信息。

## 撰写手册

+ 更新本目录 USER_GUIDE.md，说明 JSON 字段、覆盖参数、时间单位、预热和探活行为、低功耗影响及排错日志。

## 相关实现

+ ../../main.go：配置读取、命令行覆盖、HTTP 路由和 SSE 转发。
+ ../../http_warmup.go：连接预热、Host 健康探测和 HTTP 客户端管理。
+ ../../http_read_timeout.go：SSE 连续无数据超时。
+ ../../http11client/http11client.go：HTTP/1.1 传输、连接超时与 keep-alive 设置。
