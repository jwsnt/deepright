# Site 页面健康探测与连接状态提示

## 第一性原则

页面需分别识别 Integration 本地接口不可用和 Integration 到远端 Host 不可用，并使用同一条 Host /health 链路进行页面探活与连接预热。

## 需求

+ 页面健康轮询使用 Integration 运行时配置 http.heartbeat.health，单位为毫秒，缺省 30000ms。配置变化后后续轮询使用新间隔。
+ 页面通过本地 GET /api/health 探测；Integration 对当前 Host 发 GET /health。不得以远端 /cli/get 状态代替探活，因为 /cli/get 可能在无任务时长时间阻塞。
+ 浏览器无法连接本地 Integration、收到非成功 HTTP 状态或无法解析本地健康响应时，立即显示“本地应用已关闭”。
+ 本地接口可用但 remoteHealthy 为 false 时按连续失败次数累计；连续 3 次远端失败后显示“远程服务无法连接”，一次成功即清零失败次数并清除提示。
+ /api/heartbeat 仍用于显示 cli/get 队列状态，不参与远端服务可用性判断。
+ Integration 以低功耗模式启动时，页面默认开启节能模式；已保存的用户节能偏好优先。低功耗不改变 http.heartbeat.health 页面轮询间隔。

## 技术方案与实现约束

+ 启动时读取 Integration 运行时配置中的 http.heartbeat.health，并使用 setTimeout 按当前配置安排下一次健康检查；配置缺失、无效或不可用时使用 30000ms。
+ 健康检查仅在页面可见时执行；每次检查结束后读取当前运行时配置并重新安排下一次检查。
+ 页面本地链路失败立即显示本地应用提示；远端链路失败保留 3 次连续失败阈值。两种失败分别累计，任一种成功状态恢复时清零相关失败计数。
+ 页面探活和启动时的 HTTP 预热相互独立，但都由 Integration 请求当前 Host 的 /health；Site 不直接访问远端 Host 或 provider.__url。
+ 健康状态轮询与 cli/get 队列状态轮询分开，不能把 /api/heartbeat 的等待队列状态用于替代远端健康结果。

## 验收标准

+ 页面启动后立即执行首次探活，随后以运行时 http.heartbeat.health 毫秒为周期轮询；默认周期为 30000ms。
+ Integration 本地接口失败时不等待三次，立即出现“本地应用已关闭”。
+ Integration 本地接口正常但 Host /health 连续失败三次时出现“远程服务无法连接”；少于三次失败时不显示远端故障提示，健康恢复后提示消失。
+ Host 探活路径为 /health，不访问可能阻塞的 /cli/get；/api/heartbeat 仍只服务 cli/get 队列状态显示。
+ 页面节能状态可由低功耗启动默认开启，但用户已保存的手动节能偏好不被覆盖；页面健康轮询不额外乘低功耗系数。

## 相关实现位置

+ ../../index.html：运行时配置、页面探活调度、状态提示和节能模式初始化。
+ ../../../integration/http_warmup.go：本地 /api/health 到远端 Host /health 的探测。
