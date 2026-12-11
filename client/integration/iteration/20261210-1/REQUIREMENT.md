### 第一性原则
+ 本迭代 Integration 文档和改动限于 integration 模块目录及其子目录。

### 技术规范
+ 遵守整体设计文档 ../../../DESIGN.md 和 Integration 模块设计文档 ../../DESIGN.md。
+ Integration 继续统一承载站点、Proxy 与 Connect 的 HTTP 能力，不要求用户单独启动新的管理服务。
+ 本地 Java 服务的生命周期由 Integration 管理。ASR 转发仍复用 Integration 已有共享 token store 和 HTTP 客户端配置。

### 需求介绍
+ Integration 为站点提供受本机访问保护的服务端口状态、启动、停止和日志接口。
+ 本地服务由随客户端发布的服务端 JAR 和启动脚本启动。客户端不要求用户预先安装 Java，首次运行时由启动脚本准备 Java 22 运行时。
+ 用户通过 /api/host 保存的服务地址必须跨应用重启保留，并且优先于安装包内的默认地址。

### 技术方案

#### 资源准备和运行目录
+ 发布包提供 deepright-1.0.jar 和 start.sh。存在时也提供 start.bat。macOS App 将资源放在 Resources/server，Linux 发行目录放在 server 子目录中。
+ Integration 启动时把服务端资源同步到当前用户可写目录。只有当随包文件的 MD5 改变时才替换 JAR 或启动脚本，保留下载的 Java 运行时和日志。
+ macOS App 优先使用 Integration 管理的用户运行目录，普通 macOS 运行时使用用户 Application Support 目录。Windows 使用 LOCALAPPDATA 下的 DeepRight/server。Linux 使用绝对路径 XDG_DATA_HOME，缺省为 ~/.local/share/deepright/server。
+ Java 运行时和日志保存在服务数据目录中。服务端日志文件名为 deepright-server.log。

#### 本机管理 API
+ 每个端点在检查请求为本机执行请求后，还校验请求 Host 为 localhost、127.0.0.1 或 ::1。
+ GET /api/local_server/status 接受可选的 port 和 previousPort。缺省服务端口为 19876。响应包含服务端口、Redis 端口、占用端口、活动服务端口、PID、启动中状态、资源可用状态和运行文件路径。
+ HTTP 端口范围为 1 到 65435，Redis 端口固定为 HTTP 端口加 100。非法参数返回 400，管理请求越权返回 403。
+ POST /api/local_server/start 接受 port、previousPort 和可选的 startIfFree。端口有效后同步资源并调用系统启动脚本。服务启动按异步方式返回 202，客户端通过状态接口等待服务端口和 Redis 端口都就绪。
+ startIfFree 为 true 时，如果检测到已占用端口或服务 JVM，则返回已运行状态，不终止已有进程。用户主动重启时会先回收目标 HTTP 端口、对应 Redis 端口和已识别的服务 JVM，再运行启动脚本。
+ POST /api/local_server/stop 接受 ports 数组，并合并 Integration 进程内记录的已启动或正在启动端口。停止过程终止对应启动器、服务 JVM 和目标端口占用进程，释放检查超时为 5 秒。
+ GET /api/local_server/log 返回 deepright-server.log 尾部，最多 128 KiB。日志不存在时返回空日志。
+ 成功接口使用 status 为 0 的 JSON 包装。参数和服务操作错误使用非零 status 和 content 描述错误。HTTP 方法不匹配时返回 405。

#### Host 持久化与服务生命周期
+ GET、POST、PUT、DELETE /api/host 继续负责当前服务地址读取、设置和恢复默认。地址只接受绝对 HTTP 或 HTTPS URL，且不能包含查询串或片段。
+ 用户设置的地址写入共享 SQLite 的 integration_persistent_settings 表中，键名为 host。重置时删除该记录并回到配置的默认地址。
+ 派生 serve 参数时，命令行显式提供的 host 优先，其次读取持久化地址，最后才使用 config/config.json 中的默认配置。这样安装包默认 host 不会覆盖用户保存的地址。
+ Integration 正常关闭或处理 /api/shutdown 时停止由其管理的本地服务，并在插件停止和进程退出流程中完成清理。

#### 服务启动器和发布构建
+ 构建流程通过 right-framework 和 server 的 Maven Wrapper 生成 deepright-1.0.jar，并将 JAR 和启动脚本放入 Linux 发行目录及 macOS App Resources/server。
+ macOS 和 Linux 启动器使用 Java 22。运行时不存在或校验失败时，macOS 优先从 Adoptium 官方源下载；Linux/WSL 优先从华为云镜像下载，失败后回退到 Adoptium 官方源。所有下载均须校验 SHA-256 后安装。
+ macOS/Linux/WSL Shell 启动器的 Java 运行时下载锁必须记录持有进程。持有进程异常退出后，下次启动自动识别并清理陈旧锁和未完成的临时目录，不要求用户手动删除文件。
+ Linux/WSL 下载必须有单源最长时间限制。客户端应显示首次运行环境准备状态；启动进程提前退出时应立即提示可重试，避免继续显示“启动中”。
+ 默认 JVM 参数为 -Xms3g -Xmx3g -XX:+UseG1GC，可由 JVM_OPTS 覆盖。启动器将服务输出追加到 Integration 指定的本地服务日志。
+ right-global.properties 默认关闭 Vertex。检测到相关 Vertex 环境变量时，启动器才为服务启用该能力。

### 验收行为
+ 安装包存在服务端资源时，Integration 能将资源准备到用户可写目录，重复启动不会覆盖未变化的 JAR，也不删除 Java 运行时和日志。
+ 本地管理端点只允许本机请求。HTTP 端口上限为 65435，Redis 端口始终为 HTTP 端口加 100。
+ 主动启动返回启动状态后，客户端可通过 status 接口区分启动中、已运行和端口未就绪。
+ 自动启动遇到已占用端口时不终止占用进程。手动重启会释放目标端口及相关服务进程后启动新实例。
+ 停止接口覆盖请求端口和 Integration 当前进程管理的服务端口，并在无法停止时返回错误，不宣告成功。
+ 日志接口最多返回最近 128 KiB，空文件和文件不存在均可处理。
+ /api/host 的更新在当前进程立即生效，应用重启后仍读取用户保存地址，恢复默认值后删除持久化覆盖。
+ 正常关闭和 /api/shutdown 均清理 Integration 托管的本地服务。
+ Linux、macOS 和 Windows/WSL 发布包包含 Integration 启动本地服务所需的服务端资源。

### 撰写手册
+ 同步更新本目录的 USER_GUIDE.md，记录端点合同、端口规则、资源路径、启动器和日志位置。

### 其他要求
+ 本文件描述需求、边界、接口和验收行为，不记录代码实施过程。
