### 第一性原则
+ MCP 模块的 Agent 元数据能力和 Integration 远程 MCP 代理能力均属于本模块需求。
+ MCP 模块文档及私有文件放在本目录；Integration CLI 和远程代理运行时实现放在 `../integration/`，遵循模块边界。

### 技术规范
+ 严格遵守整体设计文档：../DESIGN.md
+ 本模块设计文档：DESIGN.md

### 需求介绍
+ 遍历指定目录，提取目录和文件内容作为Agent元数据
+ Integration 模块还提供独立的 MCP CLI：从当前用户的数据目录读取固定的 `mcp.json`，无需启动 Integration 常驻服务即可连接其中声明的 Streamable HTTP 服务或启动 stdio 子进程。

### Agent
+ 指定目录为主目录，主目录下包含一至多个子目录（不包含嵌套子孙目录），每个子目录都代表一个Agent，该子目录既为Agent工作目录
    + 工作目录/workspace：该目录的绝对路径
    + Agent Name/agentId：该目录的名称
+ 每个Agent工作目录下的`skills`目录既为其技能目录，skills即为技能元数据列表
    + 技能元数据介绍：skills/REQUIREMENT.md
    + 技能元数据获取：skills/USER_GUIDE.md
    > 新增自 ./iteration/20260511-1/REQUIREMENT.md
    + skills每次都需要实时遍历指定目录及其子孙目录后提取文件内容，不要缓存
+ 每个Agent工作目录下的`SOUL.md`和`USER.md`文件内容分别对应`soul`和`user`，如果文件不存在则使用""
+ 每个Agent工作目录下的`config.json`对应`router_disable`、`thinking`和`description`，属性router_disable默认为true，thinking默认为false，description默认为""，如果json文件不存在则使用默认值
> 新增自 ./iteration/20260516-1/REQUIREMENT.md
> 新增自 ./iteration/20260610-1/REQUIREMENT.md
+ config.json新增`version`和`sandbox`属性，version仅在启动时获取一次并缓存，sandbox从存储沙盒的数据表实时获取Agent+ChatId维度（不缓存），不存在则使用""
```
{
    "description": string,
    "thinking": boolean,
    "swarm": boolean,
    "provider": string,
    "version": string,
    "sandbox": string,
    "router_disable": boolean
}
```
    + 沙盒模式需求：../cli-get/iteration/20260609-1/REQUIREMENT.md
    + Proxy需求：../proxy/iteration/20260608-1/REQUIREMENT.md
+ 以下全局共享属性，为所有Agent共享：
    + 设备编号/deviceId：设备ID，可以从命令行参数--device获取，或自动生成与系统硬件信息相关（硬件UUID），每次启动不变的唯一码
    + 终端类型/terminal：终端执行环境（例如zsh）
    + 网关编号/gateway：MAC网关地址（例如：arp -n $(route -n get default | grep gateway | awk '{print $2}') | awk '{print $4}'）
    + 系统类型/sys：操作系统（例如Darwin 23.4.0)
    + 时区信息/timezone：当前设备所在的时区，使用IANA时区标识（如Asia/Shanghai），不使用缩写（如CST）
    + APP路径/app：当前APP启动的绝对路径
    + Git路径/git：本机安装的git可执行文件绝对路径，获取不到则为空字符串；需区分Windows/Mac/Linux
    > 引用自 ./iteration/20260501_1/REQUIREMENT.md（新增 git 全局属性）
    + Agent 元数据需加上 plugins 信息
    > 新增自 iteration/20260509_1/REQUIREMENT.md
    + 获取应用知识库的绝对路径和最后更新时间，并将knowledge作为key放入json对象中，如果没有则不添加
        + Knowledge需求：../knowledge/REQUIREMENT.md
    > 新增自 ./iteration/20260510-1/REQUIREMENT.md

### 格式整理
+ 将每个agent声明的属性，整理为如下json格式，其中agents是array：
```JSON
{
    "timezone": string,
    "deviceId": string,
    "terminal": string,
    "git": string,
    "gateway": string,
    "sys": string,
    "app": string,
    "plugins": [string],
    "knowledge": {
        "lastUpdate": long,
        "path": string
    },
    "agents": [
        {
            "description": string,
            "workspace": string,
            "thinking": boolean,
            "provider": string,
            "agentId": string,
            "router_disable": boolean,
            "swarm": boolean,
            "version": string,
            "sandbox": string,
            "soul": string,
            "user": string,
            "skills": [
                技能元数据列表
            ]
        }
    ]
}
```

### Skills名称查询
> 引用自 ./iteration/20260419_2/REQUIREMENT.md
+ 从Agents Array获取指定AgentId的所有Skills名称列表
+ CLI：`--skills <agentId> <目录>`，输出 JSON 数组
+ API：`GetSkillNames()` 返回 `[]string`
+ agentId不存在时返回错误

### AgentId查询
> 引用自 ./iteration/20260419_1/REQUIREMENT.md
+ 从Agents Array获取所有AgentId列表
+ 从Agents Array获取指定AgentId的元数据
+ CLI：`--list <目录>` 列出所有AgentId，`--get <agentId> <目录>` 获取指定Agent元数据
+ API：`GetAgentIDs()` 返回 `[]string`，`GetAgentByID()` 返回 `*Agent` 或 nil
+ agentId不存在时 CLI 返回错误退出，API 返回 nil
+ 共享原有Agent元数据缓存，原有功能完全不变

### Git路径实时查询
> 新增自 ./iteration/20260512-1/REQUIREMENT.md
+ Git路径每次实时查询本机安装路径，不要缓存
+ 原需求：./REQUIREMENT.md 中 Git路径/git 属性

### Skills兼容数组compatibility
> 新增自 ./iteration/20260515-1/REQUIREMENT.md
+ skill属性需要兼容数组形式的compatibility属性
+ Skills需求：../skills/iteration/20260515-1/REQUIREMENT.md
+ compatibility支持字符串和字符串列表两种格式，统一整理为标准字符串输出

### Integration 远程 MCP 代理

#### 目标与边界
+ Integration 使用官方 Go SDK `github.com/modelcontextprotocol/go-sdk` 连接 MCP Streamable HTTP 和 stdio 服务：HTTP 使用 `StreamableClientTransport`，stdio 使用包装 `IOTransport` 的受管子进程 transport，以执行 stdio 生命周期和读取空闲超时。
+ `integration mcp` CLI 优先通过 Integration 已有的本机 HTTP listener 调用 `/api/mcp/call`，复用常驻 MCP session；Integration 未运行或该路由不可用时，CLI 独立连接服务并在命令结束时关闭 session。该路由不增加监听端口，仅允许本机管理请求。
+ 全局服务文件固定为当前用户数据目录下的 `mcp.json`，不从应用资源目录、当前工作目录或 `config/config.json` 指定的相对路径读取。`config/config.json` 中不再配置 `mcp.file`。
+ `integration mcp --agent NAME` 必须先确认 Agent 根目录下的 `<NAME>` 目录存在；不存在时报错，不得回退全局服务文件。目录存在但其中没有 `mcp.json` 时才回退全局服务文件。Agent 元数据中的 `metadata.mcp` 继续采用 Agent 文件优先、缺失时回退全局文件的规则。
+ 代理支持 HTTP 和 stdio 两种 MCP 传输；只代理 `tools/list`、`prompts/list`、`resources/list`、`resources/templates/list`、`tools/call`、`prompts/get` 和 `resources/read`，不透传任意 MCP 方法。MCP 没有独立的 prompt-template 列表方法：prompt 模板使用 `prompts/list` 列出、`prompts/get` 获取。
+ Integration 使用 Go SDK v1.9.1，该版本包含 MCP `2026-07-28` 协议支持；Integration 模块使用 Go 1.25.0。

#### 应用配置与路径
+ 从应用资源目录的 `config/config.json` 读取 `mcp.interval`（列表缓存有效期，单位秒）、`mcp.connections`（常驻 HTTP session 数）以及 `mcp.timeout.connect/read`（毫秒级超时默认值）。缺少 `mcp` 或 `interval` 时 `interval` 使用 60 秒默认值；`connections` 缺失时使用 1。Timeout 默认值没有隐式值，按服务字段独立回退；只有实际需要回退的字段缺少或无效时才禁止该服务连接。
+ 全局 `mcp.json` 路径按运行平台确定：
  + macOS：`~/Library/Containers/cn.deepright.integration/Data/Library/Application Support/deepright/mcp.json`。
  + Windows WSL/Linux 子系统：`~/deepright/mcp.json`；默认安装账户下为 `/home/deepright/deepright/mcp.json`。WSL 通过 WSL 环境变量或 `/proc/version` 中的 Microsoft 标记识别。
  + 原生 Linux：`$XDG_DATA_HOME/deepright/mcp.json`；`XDG_DATA_HOME` 未设置或非绝对路径时为 `~/.local/share/deepright/mcp.json`。
  + 原生 Windows：`%LOCALAPPDATA%\DeepRight\mcp.json`；`LOCALAPPDATA` 未设置时路径解析失败。
+ macOS、WSL 和 Linux 路径使用当前进程用户主目录；MCP 路径不受通用 Integration runtime 目录环境变量覆盖。Linux 的 `XDG_DATA_HOME` 和 Windows 的 `LOCALAPPDATA` 按平台约定使用。
+ 全局配置缺失时服务集合为空；不回退到应用资源目录或当前目录。请求未配置的服务时，CLI 报告配置文件不存在或服务名未配置。
+ CLI 支持 `--agent-dir DIR` 显式指定 Agent 根目录。未指定时按 Integration 既有规则解析：启动配置 `agent-dir`、`AGENT_DIR` 环境变量、平台默认目录。平台默认值为 macOS `~/Library/Containers/cn.deepright.integration/Data/Library/Application Support/deepright/agent`，WSL `~/deepright/agent`，原生 Linux Integration 应用目录下的 `agent`，Windows 当前工作目录下的 `agent`。
+ Agent 工作区为选定 Agent 根目录下的 `<NAME>` 子目录。`NAME` 必须是单个目录名，不能包含 `/`、`\`，也不能是 `.` 或 `..`。指定 Agent 目录不存在或不是目录时，CLI 报错且不读取全局配置。
+ Agent 目录存在时，若其 `mcp.json` 是普通文件则使用该文件；只有 `mcp.json` 不存在时才读取全局默认文件。文件为空、JSON 错误、配置无效、文件不是普通文件或读取时遇到其它 I/O 错误均不回退。
+ Agent 元数据中的 `metadata.mcp` 指向实际选择的 Agent 或全局 `mcp.json` 绝对路径。空文件、`{}`、`[]` 不输出该字段且不告警。JSON 语法错误或非空 JSON 标量记录 Agent 配置警告。
+ Agent 元数据路径快照在进程内按有效的正整数 `mcp.interval` 刷新，不写入远程列表缓存；该间隔与 Agent 元数据命令参数 `--agent-cache`（毫秒）相互独立。
+ 配置示例：
```json
{
  "mcp": {
    "interval": 30,
    "timeout": {
      "connect": 1000,
      "read": 60000
    }
  }
}
```

#### 远程服务文件格式
+ `mcp.json` 顶层使用 `mcpServers` 对象，每个属性名是 CLI 的远程服务名。空服务列表可写 `{}` 或 `{"mcpServers":{}}`；其它不含 `mcpServers` 的非空对象、非对象根节点或非对象 `mcpServers` 均为配置错误。
+ 每个服务项必须提供：
  + HTTP 服务：`type` 可为 `http` 或 `streamableHttp`，忽略大小写后均按 HTTP 处理；必须设置绝对 `http` 或 `https` URL。`url` 和 `baseUrl` 都表示 URL；两者同时出现时，按字段在 JSON 中的出现顺序取最后一个。可选设置字符串映射 `headers`。
  + stdio 服务：按标准 `mcpServers` 格式设置 `command`，可选设置字符串数组 `args` 和字符串映射 `env`；省略 `type` 时根据 `command` 识别为 stdio，也接受 `type: "stdio"`。
  + `instructions`：可选字符串；非空时作为 `integration mcp list` 的本地 description，覆盖握手响应中的 instructions。缺失、空字符串或仅含空白时回退到握手响应。
+ HTTP 和 stdio 每项都可设置对象 `timeout`，包含可选的 `connect` 和 `read`，值均为正整数毫秒。服务项没有提供的字段分别从应用 `config/config.json` 的 `mcp.timeout.connect` 或 `mcp.timeout.read` 读取；Agent 调用以已选中的 Agent `mcp.json` 为服务配置，Agent 文件缺失时使用全局 `mcp.json`。任一字段在服务项和全局默认中均无有效值时，该 MCP 服务不得连接或调用，错误指出服务和缺失/无效字段；其它 MCP 服务继续工作。
+ 服务名必须非空且不能有首尾空白；HTTP 服务的 `type`、`url` 必须有效；stdio 服务的 `command` 必须非空。
+ HTTP 服务的 `headers` 中名称和值必须符合 HTTP 头格式；值不能含 CR、LF 或 NUL。大小写不同但同名的重复头视为重复配置。stdio 服务不能设置 `url`、`baseUrl` 或 `headers`；HTTP 服务不能设置 `command`、`args` 或 `env`。
+ stdio `command` 以可执行程序直接启动，不经过 shell；`args` 按数组逐项传递。子进程继承 Integration 进程的环境变量，`env` 覆盖同名变量。环境变量名称和值不能包含 NUL，名称不能含 `=`。
+ HTTP MCP 传输自行管理 `Accept`、`Connection`、`Content-Length`、`Content-Type`、`Host`、`Last-Event-ID`、`Mcp-Protocol-Version`、`Mcp-Session-Id`、`Origin`、`Transfer-Encoding`。配置文件不得覆盖这些头。
+ 每个远程 HTTP 请求都附加该服务配置的 headers，包括初始化、MCP 方法请求和会话关闭请求；自定义头不得覆盖传输管理头。stdio 不发送 HTTP headers。
+ HTTP `headers` 的 key 和 value 均支持完整字段占位符 `$NAME`；代理从系统环境变量 `NAME` 查找，存在时分别替换 key/value，不存在时保留原字符串。只处理整个字段值，不做嵌入式字符串插值；解析后再执行 header 校验。
+ Agent 工作区对选中的 `mcp.json` 检查 MCP 代理实际使用的服务字段。若配置的服务因配置结构、必需字段、URL、headers、stdio command、command 可执行文件或有效 timeout 缺失/错误而无法由代理加载，则在该 Agent 的 `mcp.json` 上显示配置告警，并且不转发该文件的 `metadata.mcp`。未知的额外字段忽略，不因额外字段本身告警。
+ 配置告警做静态可用性检查，不主动访问 HTTP 远端或启动 stdio 服务。运行时的连接或握手失败仍由 `integration mcp list` 和方法调用返回服务错误，并由常驻 MCP 管理器记录日志。
+ 示例：
```json
{
  "mcpServers": {
    "remote-name": {
      "type": "http",
      "url": "https://mcp.example.com/mcp",
      "timeout": {
        "connect": 1000,
        "read": 60000
      },
      "headers": {
        "Authorization": "Bearer YOUR_TOKEN"
      }
    }
  }
}
```

stdio 配置可省略 `type`：

```json
{
  "mcpServers": {
    "open-computer-use": {
      "command": "open-computer-use",
      "args": ["mcp"],
      "env": {
        "API_TOKEN": "YOUR_TOKEN"
      },
      "timeout": {
        "connect": 1000,
        "read": 60000
      },
      "instructions": "Optional description shown by integration mcp list."
    }
  }
}
```

#### 独立 CLI 与远程会话
+ CLI 只为 `--server` 指定的一个服务建立 MCP client session；命令结束后关闭 session，释放 HTTP idle connections 或关闭 stdio 子进程。
+ CLI 使用 Go SDK Streamable HTTP 或 stdio transport，并禁用 standalone SSE transport。每个服务的 `timeout.connect` 限制 TCP/TLS 连接、stdio 子进程启动和整个 MCP 握手过程，也用于重建 session；`timeout.read` 限制连续无响应数据的时长，收到新数据后重新计时。Agent 和服务之间分别应用解析后的 timeout。
+ CLI 使用 `deepright-integration`、版本 `1.0.0` 声明 MCP client info。SDK 按协商协议版本处理协议细节；SDK 为支持 keep-alive ping 的旧协议配置 30 秒 ping。
+ CLI 收到 interrupt 或 SIGTERM 时取消当前连接和请求，并关闭 MCP session。
+ 常驻连接池监控每个 session 的 `ClientSession.Wait()`。Go SDK keep-alive 检测远端失联；连接池周期刷新时移除已结束的 session 并重新握手补齐连接。
+ 请求遇到 Go SDK `ErrConnectionClosed` 或 `ErrSessionMissing` 时，立即关闭并移除对应 Agent、对应 MCP 服务的旧 session，重新握手建立替代 session；其它服务和连接保持不变。
+ session 重建后，`tools/list`、`prompts/list`、`resources/list`、`resources/templates/list`、`prompts/get` 和 `resources/read` 最多重试一次。`tools/call` 只重建 session，不自动重放原请求，以避免远端已执行但响应丢失时重复产生副作用。
+ 有效的列表缓存命中时，CLI 直接返回缓存而不初始化远端连接。未命中或过期时才建立连接并请求列表。
+ 连接或方法调用失败时报告服务名和原因，不输出配置中的 header 值。

#### `integration mcp list`
+ `integration mcp list [--agent NAME] [--agent-dir DIR]` 加载所选 `mcp.json` 中的所有 `mcpServers`，逐个按其 HTTP 或 stdio 配置建立 MCP 会话并返回服务名和说明；提供 `--agent` 时先校验该 Agent 目录存在，只有 Agent 目录存在但 `mcp.json` 缺失时才回退全局文件。
+ 输出是按 `mcpServers` 配置名升序排列的 JSON 数组。`name` 是本地配置中的服务别名，不是握手返回的 `serverInfo.name`；`description` 优先使用该服务配置中非空的 `instructions`，否则使用握手返回的 `instructions`。配置值仅含空白时视为空值。两处都没有非空 instructions 时 description 为空字符串。
+ Go SDK `Client.Connect` 对现代协议先执行 `server/discover`；对于 `2026-07-28`，读取其 `result.instructions`。当 discover 不可用时 SDK 回退 Legacy `initialize`，读取 `result.instructions`。实现使用 SDK 的 `ClientSession.InitializeResult().Instructions`，SDK 将两种握手结果映射为同一字段。
+ `list` 不调用 `tools/list` 等能力列表方法；它缓存由配置别名和按上述优先级确定的说明组成的服务描述数组，缓存有效期与 `tools/list` 相同。缓存未命中或过期时才对全部配置服务执行握手。
+ 单个服务握手失败不阻止其它服务。该条仍输出 `name`，保留已配置的非空 `instructions`（如有），并带 `error` 字段；全部服务都会尝试。只要有一项失败，仍将部分结果 JSON 写到 stdout，同时将错误写到 stderr 并以退出码 1 结束；部分结果不缓存，后续调用会重试失败服务。所有握手成功（包括空服务列表）退出码为 0，并缓存结果。
+ `list` 的缓存键由 `mcp/list` 方法标识及完整 `mcpServers` 配置（包括传输、command/args/env、HTTP URL/headers、`instructions` 和 `timeout`）的规范化 JSON 计算 SHA-256；Agent 缓存目录及文件名继续隔离全局和各 Agent 的结果。配置文件变化会清空对应作用域缓存，因此配置修改会在下一次读取时生效；缓存过期后也会按当前配置重新确定 description。
+ 配置文件、JSON、Agent 目录不存在或 Agent 选择错误时命令不输出列表结果，写错误到 stderr 并以退出码 1 结束；`--agent`/`--agent-dir` 参数或 flag 错误退出码为 2。

#### Integration 常驻服务模式
+ Integration 启动时创建全局 MCP 代理管理器。管理器只读取全局默认 `mcp.json`，为其中每个 HTTP 或 stdio 服务保持 MCP session；stdio 服务对应的子进程在 session 生命周期内运行。Agent 专属文件由 `integration mcp --agent` CLI 和 `metadata.mcp` 的路径优先级处理。
+ 管理器启动时立即加载配置并尝试连接，随后按 `mcp.interval` 周期检查配置指纹、更新缓存有效期并重试此前未能建立的连接。配置文件或内容变化时，关闭旧 session（包括 stdio 子进程）、清除全局列表缓存、加载新配置并连接新服务。
+ 管理器不主动请求 `tools/list`、`prompts/list`、`resources/list` 或 `resources/templates/list`；列表结果由实际列表请求触发，缓存过期后的刷新是被动的。
+ 本机 `POST /api/mcp/call` 接受 `{ "method": string, "server": string, "params": object }`。请求 body 限制为 1 MiB，拒绝未知字段和尾随 JSON；仅允许本机管理请求。非 POST 返回 405，非本机请求返回 403，远程调用错误返回 502 JSON，成功返回 200 JSON。
+ `integration mcp` CLI 在常驻服务可用时调用 `/api/mcp/call` 复用 session；常驻服务不可用时回退到独立连接，不强制要求 Integration 运行。该路由仅供本机客户端使用。

#### 配置变化指纹
+ 每次独立 CLI 调用都重新读取所选 `mcp.json`，采集绝对路径、文件是否存在、修改时间（纳秒）、大小和 SHA-256 内容摘要。传入 `--agent` 时先验证 Agent 目录；不存在时终止，不记录空配置或使用全局配置。
+ 指纹保存在相应缓存 JSON 旁的 `<cache-file>.source.json`。配置创建、删除或路径/修改时间/大小/内容摘要变化时，清空该调用范围的列表缓存，再使用本次读取的配置。
+ 缺失的全局文件作为有效的空服务集合记录。Agent 目录存在但其 `mcp.json` 缺失时选择全局文件；Agent 目录不存在、配置文件不可读、非普通文件、非法 JSON 或无效服务定义均返回错误。Agent 文件存在但内容无效不会回退。

#### CLI 调用协议
+ CLI 入口为：
```text
integration mcp
integration mcp list [--agent NAME] [--agent-dir DIR]
integration mcp --method METHOD --server NAME [--param JSON] [--agent NAME] [--agent-dir DIR] [--chat VALUE] [--conversation VALUE] [--language VALUE] [--system VALUE] [--region VALUE] [--brand VALUE] [--model VALUE]
integration mcp help [--agent NAME]
integration mcp help list
```
+ `list` 子命令说明和部分失败行为见“`integration mcp list`”。
+ 可选 `--agent NAME`：Agent 名称是 Agent 根目录下的单个目录名，必须已存在；该目录缺少 `mcp.json` 时回退到全局默认文件。
+ `integration mcp help --agent NAME` 将通用帮助示例中的所有 `--agent CURRENT_AGENT` 替换为传入名称；不访问 Agent 目录或读取 MCP 配置。省略 `--agent` 时保留 `CURRENT_AGENT` 占位符。`integration mcp help list` 仍输出服务列表专属帮助。
+ 可选 `--agent-dir DIR`：指定 Agent 根目录；省略时按 Integration 既有优先级读取启动配置 `agent-dir`、`AGENT_DIR` 环境变量或平台默认路径。
+ `--server` 是实际选中 `mcp.json` 的 `mcpServers` 属性名；`--method` 只接受以下方法：
  + `tools/list`
  + `prompts/list`
  + `resources/list`
  + `resources/templates/list`
  + `tools/call`
  + `prompts/get`
  + `resources/read`
+ `--param` 是 MCP 方法的 JSON `params` 对象，不是完整 JSON-RPC 报文；省略或空值时按 `{}` 处理。参数必须是一个 JSON 对象，不接受数组、标量、无效 JSON 或尾随的第二个 JSON 值。
+ 可选的 `--chat`、`--conversation`、`--language`、`--system`、`--region`、`--brand` 和 `--model` 分别映射为远程 Streamable HTTP 请求头 `mcp-chat`、`mcp-conversation`、`mcp-language`、`mcp-system`、`mcp-region`、`mcp-brand` 和 `mcp-model`。缺省或空值不发送对应 header，stdio 服务忽略这些参数；请求值覆盖 `mcp.json` 中同名配置 header，自动生成的 `mcp-device` 仍由 Integration 控制。
+ 请求级 header 通过 CLI 到 Integration 的调用数据传递，不作为本地 `/api/mcp/call` 的 HTTP header。常驻 session 不因这些参数重建；一次性 CLI 建立的 HTTP session 在该调用握手时也使用这些值。
+ `prompts/get` 的 `params` 必须包含非空 `name`，可包含 prompt `arguments`；`resources/read` 的 `params` 必须包含非空 `uri`。MCP 标准方法名为 `resources/read`，不使用 `resources/get`。
+ `tools/call` 的参数需要包含非空 `name`，并可包含工具 `arguments`，例如：
```bash
integration mcp --method "tools/call" --server remote-name \
  --param '{"name":"search","arguments":{"query":"Go MCP"}}'
```
+ CLI 先尝试调用本机 Integration `/api/mcp/call` 复用常驻连接；服务未运行或路由不可用时，直接连接选中 `mcp.json` 中的 HTTP 服务或启动 stdio 子进程，不要求必须启动 Integration。
+ 成功时标准输出仅包含方法结果 JSON 和换行；错误写入标准错误。参数/flag 错误退出码为 2，配置、连接、远程调用或输出错误退出码为 1，成功退出码为 0。
+ 方法调用的 `--server` 未配置或全局配置文件缺失时立即报错；方法调用只连接该选项指定的一个服务。`list` 子命令会对所选配置中的全部服务执行握手。

+ integration mcp help 和 integration mcp --help 输出英文命令指南，包含所有 MCP CLI 可选参数及其映射、可复制调用示例和按需发现说明。`integration mcp help --agent NAME` 将示例里的 `CURRENT_AGENT` 替换为指定名称；省略该参数时显示占位符。指南包含 `prompts/list`/`prompts/get` prompt 模板用法和 `resources/templates/list`/`resources/read` 资源模板用法；`integration mcp help list` 输出列表命令专属说明。

#### 列表缓存
+ `tools/list`、`prompts/list`、`resources/list`、`resources/templates/list` 的成功结果和完整成功的 `integration mcp list` 结果均缓存；`tools/call` 每次向远程服务发起请求，不缓存。握手部分失败的 `mcp list` 结果不缓存。
+ MCP 方法缓存键是服务名、完整服务配置（包括传输类型、URL 或 command/args/env、headers、instructions 和 timeout）、方法名、规范化 params JSON 及请求级 HTTP headers 的 SHA-256；`mcp list` 使用专属 `mcp/list` 标识和完整服务配置映射计算 SHA-256。不同服务配置、方法、params、请求级 header 或缓存作用域不能互相命中。
+ 缓存项从成功响应并写盘的时刻开始计时，存活时间为 `mcp.interval`。过期判断读取缓存条目的 `cachedAt`，不使用缓存文件 mtime；未来时间戳、年龄大于或等于 TTL、无效结果 JSON 均不命中。
+ 所有缓存和指纹文件均位于当前选中的 `mcp.json` 同目录 `mcp-cache/` 子目录。全局调用使用 `global.json`；Agent 调用使用 `agent-<digest>.json`，其中 `<digest>` 是 Agent 名称 UTF-8 字节的 SHA-256 前 8 字节的小写十六进制编码。Agent 有独立文件时，缓存放在其工作区下的 `mcp-cache/`；Agent 回退全局文件时，缓存仍放在全局目录的 `mcp-cache/`，但使用该 Agent 独立文件名。全局调用和不同 Agent 间不得共享缓存。
+ 每个缓存文件旁有 `<cache-file>.source.json` 配置指纹文件。缓存 JSON 当前 schema 版本为 1，包含 `version` 和 `entries`；每项存储 `cachedAt` 和 `result`。每个文件最多保留 1024 条；写入时清理失效项，超限时淘汰最旧项。
+ MCP 方法项的 `result` 是远程响应经 Go SDK 解码后由本程序重新编码的 JSON；`mcp list` 项的 `result` 是本程序按配置优先级汇总的服务说明 JSON 数组。`cachedAt` 由本程序写入缓存时生成，不是 MCP 服务响应字段。
+ 命中有效缓存时不连接远程 HTTP 服务或启动 stdio 子进程；未命中或过期后当前 CLI 再连接服务、请求列表或握手并更新缓存。缓存写入失败时本次调用返回错误。
+ 缓存采用同目录临时文件写入、同步后原子替换。新建缓存目录权限为 `0700`，缓存和指纹文件权限为 `0600`。

#### 验收
+ 验证平台路径、全局配置缺失/有效/无效及配置创建/修改/删除后的指纹变化和缓存失效。
+ 验证服务级 timeout 覆盖、`connect`/`read` 分字段回退、全局默认缺失或无效时拒绝该服务调用，以及 HTTP/stdio 的握手、读取空闲超时行为。
+ 验证 Agent 目录不存在时报错且不回退；Agent 目录存在、`mcp.json` 缺失时回退全局文件；Agent 文件存在但无效时不回退。验证各平台 Agent 根目录和 `--agent-dir` 覆盖，并检查 `metadata.mcp` 返回预期绝对路径或对应警告。
+ 验证全局缓存与每个 Agent 缓存实际落在各自 `mcp-cache/`，Agent 回退全局配置时仍不会与全局或其它 Agent 共用缓存。
+ 验证新进程读取磁盘缓存、缓存命中不连接 HTTP 服务或启动 stdio 子进程、过期后请求/启动服务更新、`tools/call` 不缓存。
+ 使用 stdio echo MCP 子进程验证 `tools/list`、`tools/call`、`mcp list`、env 覆盖、启动失败报告、缓存命中/失效和关闭代理时子进程退出；HTTP 服务原有用例继续通过。
+ 使用现代协议和 Legacy 服务验证：未配置非空 `instructions` 时，`list` 分别从 `server/discover.result.instructions` 和 `initialize.result.instructions` 读取描述；配置非空 `instructions` 时，以配置值覆盖两种握手结果。
+ 验证 `list` 按配置名排序、Agent 配置优先/fallback、缓存命中/过期、空配置缓存 `[]`、服务握手部分失败仍返回其它条目并包含 `error` 且不缓存。
+ 验证 Integration 服务未启动时 CLI 可直接连接远端，并验证常驻服务本机 `/api/mcp/call` 的本机限制、body 校验和响应行为。
+ 验证配置、header、URL、params、方法白名单、错误输出、退出码和中断清理行为。

#### 交付与验证
+ MCP 远程代理代码归属 `../integration/`；命令帮助和 Integration 使用手册需同时更新。
+ 编译检查使用 `cd ../integration && go build ./...`。变更交付时说明编译结果；未实际连接远程测试服务时不得声称已完成远程端到端验证。

### 同步代码
+ ../integration/REQUIREMENT.md
+ 所以设计/编译都需要遵守integration的二进制和CLI收口原则

### 编写代码
+ 以Golang编写以上代码，要求：
    + 能用开源包的就用开源包
    + 代码简洁，包体积越小越好
    + 每次生成后缓存，缓存时间以命令行参数--agent-cache指定的毫秒数，默认10秒
    + `skills`字段每次都需要实时遍历目录生成，不受`--agent-cache`缓存影响
+ 作为其他模块可以调用的子模块和可独立运行的CLI命令来编写

### 验证测试
+ 以`test-case`作为指定目录，验证代码生产内容是否符合：
    + deviceId、terminal、gateway、sys不为空，且取值正确
    + 2个Agent：a和b，名称分别为name=a, name=b
    + a的workspace和b的workspace均为绝对路径
    + a的技能：__internal_E和__internal_F
    + b的技能：__internal_A和__internal_F
    + a的soul=HELLO SOUL, user=HELLO USER
    + b的soul=GOOD SOUL, user=
    + AgentId查询验证 > 引用自 ./iteration/20260419_1/REQUIREMENT.md：
        + AgentId列表为：[a,b]
        + AgentId=a的元数据：workspace为绝对路径，soul=HELLO SOUL，user=HELLO USER，skills包含__internal_F
        + AgentId=b的元数据：workspace为绝对路径，soul=""，user=""，skills包含__internal_A和__internal_F
    + Skills名称查询验证 > 引用自 ./iteration/20260419_2/REQUIREMENT.md：
        + AgentId=a的Skills名称：[__internal_F]
        + AgentId=b的Skills名称：[__internal_A，__internal_F]

### 撰写手册
+ 编写USER_GUIDE.md

### 其他要求
+ `REQUIREMENT.md`维护本模块技术需求；实现行为和操作步骤写入同目录的 `USER_GUIDE.md`。
+ 相关迭代：iteration/日期/REQUIREMENT.md
+ 同步代码：../integration/REQUIREMENT.md
> 合并截止：./iteration/20260610-1/REQUIREMENT.md，下次合并从此之后的新迭代开始
