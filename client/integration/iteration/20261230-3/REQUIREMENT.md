# Iteration 20261230-3：Integration CLI-only 启动模式

## 第一性原则

- `integration` 仍是对外唯一主二进制。
- `--cli_only` 仅改变本次进程的启动职责，不持久化为 `config/config.json` 设置，不改变默认启动行为。

## 需求

- 增加布尔启动开关 `--cli_only`。启用后只启动 Integration 内置 cli/get 轮询、任务执行和 cli/pub 回传，不启动 HTTP 主服务。
- 支持 `integration --cli_only`、`integration serve --cli_only`、`integration start --cli_only` 和 `integration restart --cli_only`。
- cli-only 模式不创建 HTTP listener 或注册、提供 HTTP 路由；HTTP 端口被其他进程占用不应阻止该模式启动。
- cli-only 模式不启动 HTTP 服务所需的其他后台任务，包括 cron 检查和执行、MCP 管理与周期刷新、媒体任务队列、插件自动启动、本地 HTTP 服务、环境刷新及睡眠管理器。
- 保留 cli/get 现有 Agent metadata、设备信息、轮询节奏、任务队列、Shell/沙盒执行、命令与事件日志、`/cli/pub` 发布和重试行为。
- 正常启动未传 `--cli_only` 时，现有 HTTP 服务、后台任务和浏览器启动行为保持不变。

## 实现约束

- 在 serve 参数中注册 `--cli_only`，由 `integration start` 和 `restart` 原样透传给前台服务进程。该值只来自本次命令行，不写入启动配置。
- 重建 bool 启动参数时使用 `--name=value` 形式；不可将 bool 值作为独立位置参数，否则 Go flag 解析会停止并忽略后续 PID、日志和启动状态参数。
- cli-only 启动只初始化 cli/get 需要的运行环境：设备状态、Agent 默认目录、knowledge 运行目录、共享 SQLite、PID 文件和 cli/get 自身的 HTTP 客户端。共享 SQLite 用于 cli/get 日志、命令记录和沙盒状态，不得因此启动 cron 调度器。
- cli-get 必须报告启动是否成功并提供 worker 退出通知。缺少可用 Shell 或 cli/get 启动参数无效时，启动应失败并清理 PID 状态；退出时先取消进程上下文和活跃命令，等待 cli-get worker 退出，再关闭数据库。
- cli-only 模式跳过 HTTP 端口校验、listener、HTTP readiness 检查和浏览器打开。后台 `start` 以 cli-get 成功启动后写入的 `startup-status-file` `ready` 状态及有效 PID 确认就绪。
- 通过 PID 旁的 `.cli_only` 标记识别该进程。`integration stop` 停止 cli-only 进程时不停止配置中的关联插件；正常服务仍按原规则停止插件。进程退出或陈旧 PID 清理时删除该标记。
- `integration stop` 未提供 `--pid-file` 时，按当前启动配置和平台默认位置查找运行中的 PID 文件；如果配置路径没有有效进程 PID，则继续检查平台运行目录、应用/可执行文件目录及当前工作目录中的默认 `integration.pid`。显式提供 `--pid-file` 时只查找该路径。
- `integration restart` 未提供 `--pid-file` 时，停止阶段必须保留“未显式指定”的状态，使用与 `stop` 相同的自动查找规则；启动阶段仍使用配置及平台默认 PID 路径。
- 平台默认位置为：macOS 使用 Integration 用户运行目录（`.app` 通常为 `~/Library/Containers/cn.deepright.integration/Data/Library/Application Support/deepright`）；WSL 使用 `~/deepright`；原生 Linux、Windows 使用当前应用/可执行文件目录。自动查找同时兼容旧启动器曾写入的可执行文件目录及当前工作目录 `integration.pid`。
- 发往上游的 cli/get 与 cli/pub 报文及 metadata 字段不变；`metadata.port` 仍使用 Integration 当前配置的端口值，但该模式不在本机监听这个端口。

## 验收标准

- 前台 `serve --cli_only` 启动 cli/get 轮询但不监听 HTTP 端口。
- 后台 `start --cli_only` 能在 cli-get 初始化成功后返回；不等待 `/api/heartbeat`，不打开浏览器；`stop` 能正常结束该进程。
- `integration stop` 和 `integration restart` 不传 `--pid-file` 时能从配置或平台默认/兼容路径定位进程；显式传 `--pid-file` 时只使用显式路径。
- 配置端口被占用时 cli-only 仍可启动，且该端口不被 Integration 绑定。
- `cli/get` 收到任务后仍能通过现有 Shell/沙盒执行并将结果发布到上游 `/cli/pub`。
- cli-only 不触发 HTTP 主服务的 cron、MCP、媒体任务队列、插件启动、本地 HTTP 服务或浏览器启动逻辑。
- 未启用 `--cli_only` 时启动、就绪探测、HTTP 路由和后台服务行为不变。

## 相关实现位置

- `../../main.go`：serve 参数、cli-only 初始化、后台启动就绪状态、进程停止与清理。
- `../../../cli-get/iteration/20261230-1/REQUIREMENT.md`：cli/get 轮询、任务执行、发布及退出约束。
- `../../USER_GUIDE.md`：Integration 总体使用手册。
