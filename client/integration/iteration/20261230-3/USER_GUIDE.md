# Integration CLI-only 启动

需要运行 cli/get 轮询而不启动本地 HTTP 主服务时，使用 `--cli_only`：

```sh
# 前台运行
./integration serve --cli_only

# 后台运行
./integration start --cli_only

# 将正在运行的 Integration 重启为 cli-only 模式
./integration restart --cli_only

# 停止后台进程
./integration stop
```

cli-only 模式继续使用 Integration 的上游 `host`、Agent 目录、设备和 cli/get 线程、队列、轮询及 HTTP 超时配置。cli/get 仍会立即开始心跳；收到命令后按现有 Shell 或沙盒规则执行，再通过 `/cli/pub` 回传结果。

此模式不监听配置的本地 HTTP 端口，也不会启动静态站点、`/v1/chat/completions`、`/api/*`、cron、MCP 刷新、媒体任务队列、本地 HTTP 服务或插件自动启动。因此这些本地 HTTP 接口不可用。发往上游的 cli/get metadata 仍携带当前配置的 `metadata.port`；该字段不会使本地端口开始监听。

后台 `start` 在 cli/get 成功初始化后确认进程就绪，不等待 HTTP 健康检查，也不会打开浏览器。停止进程时使用 `integration stop`；该模式不会因停止动作而关闭关联插件。缺少可用 `SHELL` 或 cli/get 启动配置无效时，启动会报错退出。

## 停止时的 PID 文件查找

通常不需要给 `integration stop` 传 `--pid-file`。它会先检查启动配置中记录的 PID 路径，再按当前系统检查默认运行目录及应用/可执行文件目录中的 `integration.pid`；同时兼容旧启动器写入的位置。

- macOS：`~/Library/Containers/cn.deepright.integration/Data/Library/Application Support/deepright/integration.pid`
- Windows WSL：`~/deepright/integration.pid`
- 原生 Linux、Windows：当前应用或可执行文件目录下的 `integration.pid`

如果启动时用了自定义 PID 文件，停止时也可以显式指定同一路径：

```sh
./integration stop --pid-file /path/to/integration.pid
```

显式传入 `--pid-file` 时只查找指定文件。
