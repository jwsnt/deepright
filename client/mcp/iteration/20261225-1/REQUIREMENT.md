### 第一性原则
+ 本迭代允许新增、更新或删除的文件仅限于 `../../` 目录及其子目录。
+ MCP 会话只在 Integration 常驻进程中复用；一次性 CLI 进程结束时必须释放自己建立的会话。
+ 全局配置与不同 Agent 的远端 MCP 会话相互隔离，不跨 Agent 复用 session 或 stdio 子进程。
+ 随机选择只作用于实际发往 HTTP MCP 服务的请求；命中本地缓存的请求不应建立连接或选择 session。
+ 保持现有 `mcp.json` 选择规则、MCP 协议协商、磁盘缓存格式和 CLI 输出语义。

### 技术规范
+ 遵守 MCP 模块总需求：`../../REQUIREMENT.md`。
+ 用户配置和 CLI 行为参考：`../../USER_GUIDE.md`。
+ Integration 实现遵守：`../../../integration/REQUIREMENT.md` 及 `../../../integration/USER_GUIDE.md`。
+ MCP 客户端使用 Streamable HTTP 或 stdio transport；本需求不增加 HTTP 监听端口。

### 需求介绍

#### 背景与目标
+ `integration mcp` 的每条 CLI 命令通常运行在独立进程中。如果每个命令都直接连接远端 MCP 服务，就会重复创建连接并执行握手，增加工具调用延迟；stdio 服务还会重复启动和关闭子进程。
+ Integration 常驻服务应持有可复用的 MCP session，使多条独立 CLI 命令以及 Integration 内部按 Agent 生成的 MCP 元数据请求能够复用长连接。
+ Integration 进程退出时释放所有持有的 HTTP session、HTTP idle connection 和 stdio 子进程。
+ Integration 未运行时保留独立 CLI 的一次性直连能力，不要求用户额外启动代理进程。

#### 连接池作用域与服务配置
+ 全局 MCP 配置使用独立的全局连接池。
+ 每个 Agent 有独立连接池。作用域键由 Agent 根目录的绝对路径和 Agent 名称共同确定；同名但根目录不同的 Agent 也不得共用连接池。
+ 使用当前配置选择规则确定 Agent 的 `mcp.json`：先验证 Agent 目录存在；存在 Agent 自己的 `mcp.json` 时使用它；Agent 目录存在但没有该文件时回退到全局 `mcp.json`；Agent 不存在或 Agent 配置无效时返回错误，不得回退。
+ Agent 回退到全局 `mcp.json` 时，仍使用 Agent 自己的连接池与缓存作用域，不能与全局作用域或其他 Agent 共享。
+ 各服务按配置名分别维护连接池。HTTP 服务的配置变化只影响该服务；stdio 服务同样按照 Agent 和服务名隔离。

#### HTTP MCP session 数与请求分配
+ 从应用资源配置 `config/config.json` 的 `mcp.connections` 读取常驻服务 HTTP session 数；缺省值为 1，合法配置为整数 1 至 64。非整数、零、负数或超上限时报告配置错误，不得静默创建错误数量的 session。
+ 每个 Agent 的每个 HTTP MCP 服务建立 N 个相互独立的 MCP client session；每个 session 完成自己的协议握手并维护自己的 MCP session 状态。
+ 每个实际发送到远端的请求，在当前服务的可用 session 池中等概率随机选择一个 session。请求包括工具调用以及未命中缓存的列表方法。选择不绑定某个 Agent 请求、CLI 进程或工具名；不得使用固定 session、粘滞路由或确定性轮询替代随机选择。
+ 随机选择允许相邻请求偶然落到同一 session；随机策略不保证有限请求样本中各 session 次数严格相等，也不应为避免重复而退化为固定轮询。
+ 命中 `tools/list`、`prompts/list`、`resources/list` 或 `mcp list` 磁盘缓存时直接返回缓存结果，不发起远端请求，也不执行 session 随机选择。
+ 并发请求可独立选择 session；连接池读取和随机数生成必须支持并发调用。

#### stdio 服务
+ 每个 Agent 的每个 stdio 服务始终只有一个 session 和一个 stdio 子进程；`mcp.connections` 不增加 stdio 子进程数。
+ Integration 常驻服务运行期间，多次 CLI 命令复用该子进程和 session，不重复启动或握手。
+ stdio session 在 Agent 服务配置删除或改变、Agent 被删除、或 Integration 退出时关闭，并回收对应子进程。

#### CLI 与本机 API
+ Integration 常驻服务运行时，`integration mcp` CLI 使用其现有本机 HTTP listener 上的 `POST /api/mcp/call`，将 `method`、`server`、`params`、`agent` 和 `agentDir` 转发到相应代理作用域。该 API 与 Integration 其他 HTTP 路由共用 listener，不新增端口。
+ CLI 的普通 MCP 方法和 `mcp list` 均可使用常驻服务；Agent 参数必须原样表达所选 Agent 作用域。显式相对 `--agent-dir` 先按 CLI 当前工作目录解析为绝对路径，再传给本机 API。
+ 本机 API 只接受本机管理请求；请求体大小、HTTP method、JSON 格式和未知字段遵循 Integration 现有本机管理接口约束。
+ Integration 未运行或本机 API 路由不可用时，CLI 退回一次性直连：每个被请求的 HTTP 服务只建立一个 session，stdio 服务建立一个 session/子进程；命令结束或收到中断信号时关闭资源。一次性模式不按 `mcp.connections` 建立 N 条连接。
+ 常驻连接池创建失败时向调用方返回连接错误并记录日志；其余服务和已成功建立的 session 保持可用。后续配置检查可重试缺失的连接。

#### 配置变更与连接生命周期
+ `mcp.interval` 仍控制列表缓存有效期，同时作为 Integration 常驻 MCP 管理器检查配置的周期。每次经本机 API 收到 CLI 请求时也检查配置是否变化。
+ 配置文件成功读取和解析后，按服务比较新旧连接配置。服务被删除或会影响连接的配置发生改变时，关闭该服务原有 session/stdio 子进程并建立新配置对应的连接；连接配置未变的服务继续使用原 session。
+ `instructions` 等仅影响说明缓存、不影响 transport 连接的字段变化时，不关闭远端 session；按既有缓存指纹规则更新缓存。
+ HTTP 服务的 `mcp.connections` 从 N 增至 M 时只补建缺少的 session；从 N 降至 M 时只关闭超出数量的 session；其他 HTTP 服务和 Agent 的池保持不变。stdio 始终为一个 session。
+ 配置文件暂时无法读取或解析时，记录错误并保留当前已建立连接，避免无效文件内容导致服务池被清空。Agent 目录确认已删除时，关闭其 Agent 作用域下的全部连接。
+ Integration 正常关闭或收到终止信号时，关闭全局池及所有 Agent 池。

#### 连接池日志
+ 每次成功创建服务连接池，以及关闭或缩容服务连接池时记录一条日志。
+ 日志至少包含带时区的时间戳、Agent 名称（全局配置使用 `global` 标记）、MCP 服务名、transport 类型（HTTP/stdio）、事件类型（opened/closed）和本次建立或关闭的实际连接数。
+ 日志不得输出 `mcp.json` 中的 HTTP header 值或 stdio 环境变量值。

#### 磁盘缓存
+ 继续将列表缓存写入所选 `mcp.json` 同目录的 `mcp-cache/`，不将运行态 session、子进程信息写入缓存文件。
+ 全局和每个 Agent 的缓存文件独立；Agent 缺少自有配置而回退全局配置时仍使用 Agent 专属缓存。Agent 缓存作用域至少区分 Agent 根目录和名称。
+ 缓存项仍依据 `mcp.interval` 判断是否过期。工具、prompt、resource 列表缓存过期后，在下一次相应请求时通过现有 session 请求远端并刷新；Integration 常驻模式不因缓存过期而为每条 CLI 命令重新握手。
+ `mcp list` 的说明来自当前连接池 session 保存的握手结果；首次创建 session 时执行握手，缓存过期后重新汇总当前配置和这些 session 的握手说明。
+ 缓存作用域指纹文件与 JSON 结果缓存同处 `mcp-cache/`，根据所选配置路径、存在状态、修改时间、文件大小和内容 SHA-256 识别配置变化。

#### 验收要求
+ HTTP 配置 `mcp.connections: N` 时，每个 Agent、每个服务最多建立 N 个独立 session；并发实际请求的 session 选择为随机，而非固定一条或轮询。
+ 配置 `mcp.connections: 1` 时行为兼容当前单 session。
+ 两个 Agent 配置相同服务时仍各自建立连接；同名 Agent 位于不同 `--agent-dir` 时也互相隔离。
+ stdio 服务无论 `mcp.connections` 值为何，每个 Agent 只启动一个子进程；多次独立 CLI 命令在 Integration 常驻时复用该子进程。
+ 配置修改或删除一个服务后，仅该服务的受影响连接关闭；其他未变化服务的 session 不重新握手。池缩容仅关闭多余 session，扩容仅补建新 session。
+ Integration 未运行时，CLI 不依赖本机 API，单次命令结束后关闭本次建立的 session/子进程。
+ 日志能区分 Agent、服务、transport、建立/关闭事件和连接数，且不泄漏敏感配置值。

### 实现位置
+ `../../../integration/mcpproxy/proxy.go`：session 池、随机选择、配置差异重载、连接池日志与关闭。
+ `../../../integration/mcp_manager.go`：全局/Agent 作用域管理、配置检查、缓存路径和常驻生命周期。
+ `../../../integration/mcp_cli.go`：CLI 复用本机 API、Agent 参数传递与一次性直连回退。
+ `../../../integration/main.go`：常驻管理器装配、本机 API 路由注册及 Agent MCP 元数据读取。

### 撰写手册
+ 在本目录 `USER_GUIDE.md` 记录配置、连接池作用域、随机分配、CLI 使用方式、生命周期和日志检查方法。

### 其他要求
+ 本文件只记录需求与技术约束，不放置实现代码。
