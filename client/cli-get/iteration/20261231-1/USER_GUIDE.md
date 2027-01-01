# Integration 内嵌 cli/get 低功耗配置

Integration 的 cli/get 线程与队列基数在 config/config.json 中配置。低功耗系数位于顶层，不再放在 thread 下：

~~~json
{
  "low_power": 0.2,
  "thread": {
    "worker": 10,
    "queue": 50
  }
}
~~~

在 Linux 上通过 Integration 的 --low_power 参数启用低功耗模式：

~~~sh
integration start --low_power
~~~

启用后，worker、任务队列和结果回传队列分别按 max(1, ceil(基础值 × low_power)) 计算。示例中 worker 为 2，任务队列和结果回传队列各为 10。普通模式直接使用配置基数。低功耗系数范围为 0 到 1；--thread 和 --queue 指定新的基数后，也会应用该系数。

Integration 的 http.timeout.connect / --connect_timeout 控制 Integration 上游连接建立，也供 Integration 内嵌 cli/get 的连接建立使用。Integration 的 http.timeout.read / --read_timeout 只限制聊天、模型测试和定时任务 SSE 两个数据片段之间的空闲时间，不会截断 /cli/get 长轮询；cli/get 仍使用原有总超时与响应头等待设置。独立 cli-get 二进制继续使用自己的 --http_timeout、--http_connect_timeout、--http_socket_timeout 和 --idle_timeout 参数与连接池。
