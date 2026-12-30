### 第一性原则
+ 仅可以新增/更新/删除 `cli-get`（`../../`）目录及其子目录下的文件和文件夹。

### 技术规范
+ 严格遵守整体设计文档：../../../DESIGN.md
+ 本模块设计文档：../../DESIGN.md

### 迭代要求
+ Cli-Get介绍：../../REQUIREMENT.md
+ Cli-Get手册：../../USER_GUIDE.md
+ 不能破坏现有设计和功能

### 同步代码
+ ../../../integration/REQUIREMENT.md
+ 所以设计/编译都需要遵守integration的二进制和CLI收口原则

### 需求介绍

+ Integration 增加 `--cli_only` 启动模式。启用后只运行现有 cli/get 心跳、任务执行和 cli/pub 回传链路，不启动 Integration HTTP 主服务。
+ cli/get 的请求、metadata、轮询调度、任务队列、Shell/沙盒执行、日志记录和 cli/pub 协议保持现有行为。
+ 该开关属于 Integration 的启动参数，不新增独立 `cli-get` 二进制参数，也不改变 `cli-get` 独立运行方式。

### 技术细节

+ cli-only 模式复用 Integration 进程内的 cli-get 实现，不启动额外子进程。
+ 启动时仍初始化 cli/get 所需的 Agent 目录、设备信息、knowledge 运行目录和共享 SQLite。共享数据库继续供 cli/get、cli/pub 日志、命令日志、会话沙盒状态及待发布消息使用；这些初始化不启动 cron 调度器。
+ 必须保留进程启动后立即执行第一次 `/cli/get` 的规则，以及现有 `get.check`、`get.await`、失败等待、任务队列和发布重试行为。
+ cli-only 模式不可创建 HTTP listener、HTTP 路由或静态站点服务。现有 `/cli/get` 与 `/cli/pub` 请求仍发往启动配置解析出的上游 Host，报文合同不变。
+ 启动器需能区分 cli-get 初始化失败和成功启动。缺少可用 `SHELL` 或 cli-get 参数无效时，cli-only 启动失败；成功时提供可等待的退出信号，以便关闭时先取消在途命令并等待 cli-get worker 退出，再关闭共享数据库。
+ 共享 Agent 元数据和请求中的 `metadata.port` 继续沿用 Integration 现有字段和值来源；cli-only 不因此打开本地端口。

### 验收标准

+ `integration serve --cli_only` 和 `integration start --cli_only` 使用同一套 cli/get 轮询、执行及回传流程。
+ 启用 cli-only 后，即使配置的 HTTP 端口已被占用，也不会尝试监听该端口；本地 HTTP 与静态站点接口不可访问。
+ cli/get 首次轮询及时发出，任务仍可执行并回传，现有轮询与重试配置有效。
+ 收到终止信号后，轮询和 worker 停止，活跃命令被取消，共享数据库在 worker 退出后关闭。
+ 不启用该模式时，现有独立 `cli-get` 和 Integration cli/get 行为保持不变。

### 撰写手册

+ 更新本目录 `USER_GUIDE.md`，记录通过 Integration 前台或后台启用 cli-only 的用法、停止方式和对外服务范围。

### 相关实现

+ ../../../integration/main.go：Integration 进程内 cli-get 启动、完成信号与退出清理。

### 其他要求
+ REQUIREMENT.md 为需求文档，禁止记录实现过程。
