# Integration CLI-only 模式中的 cli/get

Integration 可在不启动 HTTP 主服务时运行 cli/get 轮询。该模式复用 Integration 内置的 cli/get 心跳、任务执行和 cli/pub 回传流程。

```sh
# 前台运行
./integration serve --cli_only

# 后台运行
./integration start --cli_only

# 停止后台进程
./integration stop
```

cli-only 模式使用现有 Integration 启动配置，包括上游 `host`、Agent 目录、设备信息以及 cli/get 的心跳、线程、队列和 HTTP 超时配置。收到任务后，命令仍按当前 Shell/沙盒规则执行，结果仍通过 `/cli/pub` 回传。

该模式不启动本地 HTTP listener、静态页面、cron 执行器、MCP 刷新、媒体任务队列或插件自动启动。因此 `/api/*`、`/v1/chat/completions` 和静态站点接口在本地不可用。`--cli_only` 是 Integration 参数，不是独立 `cli-get` 命令的参数。

运行任务需要当前进程能检测到可用的 `SHELL`。如果 Shell 不可用，或 cli/get 的线程、队列、心跳配置无效，cli-only 启动会报错退出。正常停止时 Integration 会取消 cli/get 在途命令并等待 worker 结束。
