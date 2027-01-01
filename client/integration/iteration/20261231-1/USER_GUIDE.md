# Integration 上游 HTTP 超时、预热与探活

## 配置

在主应用 config/config.json 的顶层配置低功耗系数，并在 http 下配置上游超时、页面健康轮询和预热：

~~~json
{
  "low_power": 0.2,
  "http": {
    "heartbeat": {
      "health": 180000,
      "retry": 15000
    },
    "debug": false,
    "timeout": {
      "connect": 5000,
      "read": 3000
    },
    "warmup": {
      "keepalive": 120000,
      "connection": 2
    }
  }
}
~~~

所有 timeout、heartbeat 和 keepalive 时间单位均为毫秒。JSON 字段缺省时，Integration 使用以下默认值：

| 配置 | 默认值 | 用途 |
| --- | ---: | --- |
| http.timeout.connect | 15000 | 建立上游连接的最长时间，包含 HTTPS TLS 握手 |
| http.timeout.read | 300000 | SSE 两次收到数据之间允许的空闲时长 |
| http.heartbeat.health | 30000 | 页面请求本地健康接口的间隔 |
| http.heartbeat.retry | 15000 | 后台检查并补足预热连接的间隔 |
| http.warmup.keepalive | 120000 | 预热连接在 HTTP 空闲池中的保留时长 |
| http.warmup.connection | 2 | 需要维持的预热连接数 |

Integration 启动参数会覆盖相应 JSON 值：

| 参数 | 覆盖项 |
| --- | --- |
| --connect_timeout | http.timeout.connect；--http_connect_timeout 是兼容别名 |
| --read_timeout | http.timeout.read |
| --warmup_keepalive | http.warmup.keepalive |
| --warmup_connection | http.warmup.connection |

例如：

~~~sh
integration start --connect_timeout 8000 --read_timeout 6000 --warmup_keepalive 180000 --warmup_connection 3
~~~

超时和间隔必须为正整数。read 是 SSE 空闲超时：每收到一个数据片段就重新计时，只在连续无数据达到配置时间后超时，不限制正常 SSE 流的总时长。该规则统一用于普通聊天、模型配置测试和定时任务的上游 SSE 响应。

## 连接预热

Integration 启动后会异步请求当前配置 Host 的 GET /health，建立并维持 warmup.connection 个可复用连接。连接空闲时保存在 HTTP keep-alive 空闲池内；超过 warmup.keepalive 后可能关闭，后台会继续补足。预热失败会写入 Integration 日志，之后按 heartbeat.retry 间隔重试，不会阻塞服务启动。

warmup.connection 表示预热长连接的目标数量，不是所有聊天请求的并发上限。聊天请求并发超过预热数量时，超出部分使用额外的一次性连接，响应结束后关闭。预热只请求 Host 的 /health；provider.__url 对应的服务地址由 Host 侧维护。

## 页面健康提示

页面按 heartbeat.health 毫秒间隔请求本地 GET /api/health。Integration 随后探测当前 Host 的 GET /health，并返回 remoteHealthy。该探活不使用 /cli/get，因为 /cli/get 在等待任务时可能长时间阻塞。连接预热与页面探活是两个独立触发点，但都检查 Host 的 /health。

- 页面无法连接本地 Integration 接口时，立即显示“本地应用已关闭”。
- 本地接口正常但远端 Host 连续 3 次探测失败时，显示“远程服务无法连接”；探测成功后清除提示。
- GET /api/heartbeat 继续用于显示 cli/get 队列状态，不代表远端 Host 健康状态。
- Integration 低功耗模式会让页面默认开启节能；用户已保存的手动节能偏好优先。页面健康轮询始终直接使用 heartbeat.health，不乘低功耗系数。

## 低功耗连接数

低功耗系数放在 config.json 顶层 low_power，范围为 0 到 1。Linux 上启动 Integration 时增加 --low_power 后：

- warmup.connection 按 max(1, ceil(基础连接数 × low_power)) 计算，至少维持 1 条连接。
- warmup.keepalive 按 ceil(基础毫秒数 × (1 + low_power)) 延长。
- 命令行覆盖 warmup 字段后再应用低功耗计算。

例如 low_power 为 0.2、warmup.connection 为 2 时，低功耗连接数仍为 1；keepalive 120000ms 延长为 144000ms。

排查预热情况时查看 integration.log 中的 [http] warmup checking、warmup failed 和 warmup incomplete 记录。
