# 页面健康探测与服务状态提示

页面加载后会立即请求 Integration 本地 GET /api/health，之后按运行时配置 http.heartbeat.health 的毫秒间隔继续检查。该值缺省为 30000ms；页面不可见时暂停本次检查，恢复可见后按当前配置继续安排轮询。

Integration 收到页面探活后会访问当前 Host 的 GET /health。页面会区分两种故障：

- 本地 Integration 接口无法连接、返回异常 HTTP 状态或返回内容无法解析时，立即显示“本地应用已关闭”。
- 本地接口可用但远端 Host 连续 3 次探测失败时，显示“远程服务无法连接”；一次探测成功后清除失败计数和提示。

页面健康检查不使用 /cli/get，因为该接口可能在等待任务时长时间没有响应。/api/heartbeat 仍用于显示 cli/get 的等待回传、正在执行和等待执行数量，不用于判断 Host 健康状态。

Integration 使用 --low_power 启动时，页面默认开启节能模式；如果用户已保存手动节能偏好，则沿用该偏好。页面健康轮询间隔仍直接采用 http.heartbeat.health，不额外乘以 low_power 系数。
