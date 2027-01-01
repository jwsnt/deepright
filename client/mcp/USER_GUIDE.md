# MCP 远程代理使用手册

## 功能说明

`integration mcp` 是 MCP 协议代理工具，支持 Streamable HTTP 和 stdio。Integration 常驻服务运行时，CLI 通过现有本机接口复用 MCP session；常驻服务未运行或接口不可用时，CLI 直接连接 HTTP 服务或启动 stdio 子进程。列表响应缓存在本地磁盘，缓存跨命令保留。

Integration 常驻服务包含全局 MCP 连接管理器和本机 API `/api/mcp/call`。该接口使用 Integration 已有的 HTTP listener，不增加端口；常驻服务不定时主动调用服务列表方法，列表缓存只在收到列表请求时按需刷新。

## 配置文件位置

全局 MCP 服务配置固定从下列 `mcp.json` 读取。文件不存在表示没有全局远程服务配置；不会从应用资源目录、当前目录或 `config/config.json` 中选择其它文件。

| 运行环境 | 全局配置文件 |
| --- | --- |
| macOS | `~/Library/Containers/cn.deepright.integration/Data/Library/Application Support/deepright/mcp.json` |
| Windows WSL | `~/deepright/mcp.json`；默认 `deepright` 账户下为 `/home/deepright/deepright/mcp.json` |
| 原生 Linux | `$XDG_DATA_HOME/deepright/mcp.json`；若 `XDG_DATA_HOME` 未设置或不是绝对路径，则为 `~/.local/share/deepright/mcp.json` |
| 原生 Windows | `%LOCALAPPDATA%\DeepRight\mcp.json` |

WSL 根据 `WSL_DISTRO_NAME`、`WSL_INTEROP` 或 `/proc/version` 中的 Microsoft 标记识别。原生 Windows 未设置 `LOCALAPPDATA` 时会报告路径配置错误。

`config/config.json` 中的 `mcp` 对象只控制缓存间隔，不再包含 `mcp.file`：

```json
{
  "mcp": {
    "interval": 30
  }
}
```

`mcp.interval` 单位为秒，控制 `tools/list`、`prompts/list`、`resources/list` 和 `resources/templates/list` 缓存有效期。缺少 `mcp` 或 `interval`、或间隔值不是有效正整数时使用 60 秒默认值；`mcp` 存在但不是对象，或整个启动配置文件不可读时报告配置错误。这个设置与 Agent 元数据命令使用的 `--agent-cache` 毫秒数无关。

`config/config.json` 还可为 MCP 服务提供默认超时：

```json
{
  "mcp": {
    "connections": 1,
    "interval": 30,
    "timeout": {
      "connect": 1000,
      "read": 60000
    }
  }
}
```

HTTP 和 stdio 服务项都可在自己的 `mcp.json` 中写入对象 `timeout`，不能写成单个数字。对象中的 `connect` 和 `read` 分别覆盖全局对应字段；缺少或为 `null` 的字段逐个回退到 `config.json`。服务项里显式给出的无效值会直接报错，不会被默认值掩盖。两处都无法读取有效值时，该服务的连接或调用会报错，不会执行。值必须是正整数毫秒。

## Agent 配置选择

`integration mcp --agent NAME` 会先在 Agent 根目录下确认 `<NAME>` 目录存在，再查找其中的 `mcp.json`。可通过 `--agent-dir DIR` 显式指定 Agent 根目录；未指定时依次使用启动配置中的 `agent-dir`、`AGENT_DIR` 环境变量和平台默认目录。Agent 名称必须是单个目录名，不能含路径分隔符，也不能为 `.` 或 `..`。

平台默认 Agent 根目录与 Integration 其他命令一致：macOS 为 `~/Library/Containers/cn.deepright.integration/Data/Library/Application Support/deepright/agent`；WSL 为 `~/deepright/agent`；原生 Linux 为 Integration 应用目录下的 `agent`；Windows 为当前工作目录下的 `agent`。启动配置或 `AGENT_DIR` 可覆盖平台默认值。

- 指定的 Agent 目录不存在时返回错误，不读取全局配置。
- Agent 目录存在且其中的 `mcp.json` 存在时使用该文件。
- Agent 目录存在但没有 `mcp.json` 时回退到全局 `mcp.json`。
- Agent 文件为空、JSON 错误、配置无效或读取出错时不会回退；CLI 返回错误。
- 不指定 `--agent` 时总是使用全局 `mcp.json`。

Agent 元数据中的 `metadata.mcp` 采用相同的 Agent 优先、缺失时回退全局的路径选择规则，并输出选中文件的绝对路径。空对象、空数组或空文件不输出此字段；无效 JSON 会生成 Agent 配置警告。元数据路径快照按有效的 `mcp.interval` 在 Integration 进程内刷新。

Agent 工作区会在 `mcp.json` 上提示会导致服务无法由代理加载的配置问题，例如 HTTP 类型或 URL 无效、stdio 缺少或找不到 `command`、header 配置无效，以及服务项和应用默认配置都没有有效的 `timeout.connect` 或 `timeout.read`。它只检查 MCP 代理使用的字段；未知额外字段会忽略。检查不连接 HTTP 远端，也不启动 stdio 子进程，因此网络离线、远端握手失败或服务器要求的应用级凭据缺失会在 `integration mcp list` 或方法调用时报告，不会由文件静态检查判断。

## `mcp.json` 格式

文件顶层使用 `mcpServers` 对象，属性名是传给 `--server` 的名称。HTTP 服务的 `type` 可写 `http` 或 `streamableHttp`，不区分大小写；必须设置绝对 `http` 或 `https` URL，可选设置请求头：

```json
{
  "mcpServers": {
    "remote-name": {
      "type": "http",
      "url": "https://mcp.example.com/mcp",
      "instructions": "Searches the configured workspace.",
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

URL 可用 `url` 或 `baseUrl` 字段指定。两个字段都出现时，按它们在 JSON 中的先后顺序取最后出现的值。也可以用 `{}` 或 `{"mcpServers":{}}` 表示空服务列表。服务名不能有首尾空白；URL 必须包含主机且不能带 fragment。`headers` 必须是字符串映射，字段名需符合 HTTP 字段名规则，值不能包含 CR、LF 或 NUL。大小写不同但相同的 HTTP 字段名视为重复项。

stdio 服务使用 `command`、可选的 `args` 和 `env`；省略 `type` 时会根据 `command` 识别为 stdio，也接受显式的 `"type": "stdio"`。`command` 会作为可执行程序直接启动，不经过 shell；`args` 数组逐项传递。子进程继承 Integration 进程的环境变量，`env` 覆盖同名变量。stdio 配置不能同时设置 `url`、`baseUrl` 或 HTTP `headers`。`instructions` 可用于两种传输：非空时覆盖 `mcp list` 握手说明。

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
      "instructions": "Optional local description."
    }
  }
}
```

HTTP MCP transport 管理 `Accept`、`Connection`、`Content-Length`、`Content-Type`、`Host`、`Last-Event-ID`、`Mcp-Protocol-Version`、`Mcp-Session-Id`、`Origin` 和 `Transfer-Encoding`，配置中不能设置这些字段。其它配置头会随初始化、MCP 请求和会话关闭请求发送；stdio 不使用 HTTP headers。HTTP header 的 key 和 value 都可使用完整占位符 `$NAME`：先读取 Integration 进程环境，缺失时读取当前用户配置的登录 shell 导出的环境；macOS/Linux 优先使用账户记录中的 shell，无法读取时再使用 `$SHELL`；Linux root 服务使用配置的运行用户；Windows 使用继承的进程环境。未设置时保留 `$NAME` 原文，不支持字段内部插值。`env.interval` 控制 shell 环境快照刷新周期，单位为秒，缺省为 30 秒；Bash 还会显式读取 `~/.bashrc`。检测到被 MCP 配置引用的变量改变后，Integration 会重新加载对应 MCP session。相同环境快照也用于 `cli/get`、`/api/cmd` 等 Integration 启动的外部命令：进程变量优先，shell 导出的变量补缺，用户 PATH 排在 Integration 系统路径之前。仅导入导出的变量，不包含 shell 函数和别名；依赖终端检测的启动文件可能跳过变量。Integration 还会为每个 Streamable HTTP 请求自动添加 `mcp-device`，值与网页从 `GET /api/deviceId` 取得的有效 device ID 相同；系统值覆盖 `mcp.json` 中同名配置头。HTTP header 名称不区分大小写，因此客户端或服务端显示为 `Mcp-Device` 时仍是同一字段。stdio 不发送此 HTTP header。`timeout` 对 HTTP、stdio 均有效，格式为 `{ "connect": 毫秒, "read": 毫秒 }`。单项服务可在自己的配置项中设置这两个正整数毫秒值；缺少或为 `null` 的字段逐项从 `config/config.json` 的 `mcp.timeout` 回退。全局配置见前文，单项示例见上方 HTTP 和 stdio 配置。`connect` 限制建连/子进程启动及完整 MCP 握手；`read` 限制连续无数据时间，收到新数据后重新计时。

## CLI 用法

运行 `./integration mcp help` 可查看英文协议方法、CLI 参数映射和可复制调用示例。追加 `--agent NAME` 后，示例中的 `--agent CURRENT_AGENT` 会替换为指定名称；省略时保留占位符。`./integration mcp help list` 显示列表命令的专属说明。

```text
integration mcp list [--agent NAME] [--agent-dir DIR]
integration mcp --method METHOD --server NAME [--param JSON] [--agent NAME] [--agent-dir DIR] [--chat VALUE] [--conversation VALUE] [--language VALUE] [--system VALUE] [--region VALUE] [--brand VALUE] [--model VALUE]
integration mcp help [--agent NAME]
```

```bash
./integration mcp help --agent cfg
```

此命令只替换帮助示例里的 Agent 名称，不检查 Agent 目录或读取配置。

### 列出服务及说明

使用 `list` 获取选中 `mcp.json` 中的所有服务名称和说明：

```bash
./integration mcp list
./integration mcp list --agent demo-agent
./integration mcp list --agent demo-agent --agent-dir ./agents
```

命令输出 JSON 数组，按 `mcpServers` 中的配置名称升序排列。`name` 是配置别名；`description` 优先取该服务配置中非空的 `instructions`，否则取 MCP 握手响应中的 `instructions`。配置值仅含空白时视为空值。它不会调用 `tools/list` 或获取工具列表。

```json
[
  {
    "name": "remote-name",
    "description": "Provides search tools for the configured workspace."
  }
]
```

Go SDK 根据服务协议处理握手：现代协议 `2026-07-28` 使用 `server/discover`，握手说明来自 `result.instructions`；Legacy 协议使用 `initialize`，握手说明来自其 `result.instructions`。如果配置和服务握手都没有提供非空 instructions，`description` 为空字符串。

缓存未命中或过期时，命令会尝试连接所有配置服务。某个服务连接失败时，仍会列出其它服务；该条目会保留非空的本地 `instructions`（如已配置），并带 `error`。有任一服务失败时，JSON 部分结果仍写入 stdout，错误写入 stderr，退出码为 1，部分结果不会缓存。所有握手成功时退出码为 0，完整结果会按 `mcp.interval` 缓存。全局配置缺失时结果为空数组 `[]`，也会按相同间隔缓存。

### 调用方法

支持的方法：

```bash
./integration mcp --method "tools/list" --server remote-name --agent demo-agent
./integration mcp --method "tools/list" --server remote-name --agent demo-agent --agent-dir ./agents
./integration mcp --method "prompts/list" --server remote-name --agent demo-agent
./integration mcp --method "resources/list" --server remote-name --agent demo-agent
./integration mcp --method "resources/templates/list" --server remote-name --agent demo-agent
./integration mcp --method "tools/call" --server remote-name \
  --param '{"name":"search","arguments":{"query":"Go MCP"}}' --agent demo-agent
./integration mcp --method "prompts/get" --server remote-name --agent demo-agent \
  --param '{"name":"code_review","arguments":{"language":"Go"}}'
./integration mcp --method "resources/read" --server remote-name --agent demo-agent \
  --param '{"uri":"file:///workspace/README.md"}'
```

`--param` 是方法的 MCP `params` JSON 对象，不是完整 JSON-RPC 报文。省略或传空值时按 `{}` 处理；不能传数组、标量、无效 JSON 或多个连续 JSON 值。`tools/call` 必须在 params 中提供非空 `name`，可选工具参数放在 `arguments` 中。MCP prompt 模板使用 `prompts/list` 列出、`prompts/get` 按 `name` 和可选的 `arguments` 获取；没有独立的 prompt-template RPC 方法。资源模板使用 `resources/templates/list` 列出，可通过可选 `cursor` 翻页；模板 URI 展开后用 `resources/read` 读取，参数为 `uri`。

### 单次调用的 HTTP 请求头

为某次 MCP 调用提供上下文时，可使用以下可选参数。非空值分别作为远程 Streamable HTTP 请求头发送：

| CLI 参数 | HTTP 请求头 |
| --- | --- |
| `--chat` | `mcp-chat` |
| `--conversation` | `mcp-conversation` |
| `--language` | `mcp-language` |
| `--system` | `mcp-system` |
| `--region` | `mcp-region` |
| `--brand` | `mcp-brand` |
| `--model` | `mcp-model` |

未提供或为空的参数不添加对应请求头。stdio 服务忽略这些参数。参数按单次 CLI 调用传递到远程请求；常驻 Integration 已建立的 MCP session 不会因此重建。一次性 CLI 新建 HTTP session 时，握手也使用这些请求头。若 `mcp.json` 已配置同名 header，CLI 参数的值优先；Integration 自动注入的 `mcp-device` 仍以系统有效 device ID 为准。

```bash
./integration mcp --method "tools/call" --server remote-name --agent CURRENT_AGENT \
  --param '{"name":"search","arguments":{"query":"Go MCP"}}' \
  --chat chat-123 --conversation conversation-456 \
  --language zh-CN --system macOS --region us-west \
  --brand DeepRight --model gpt-4o
```

成功时标准输出只有结果 JSON 和换行；错误写到标准错误。参数或 flag 错误退出码为 2；配置、连接、远程调用及输出错误退出码为 1；成功退出码为 0。方法调用只连接 `--server` 指定的一个服务；`list` 会连接选中配置中的所有服务。

## 连接行为

实现使用官方 Go SDK `github.com/modelcontextprotocol/go-sdk` v1.9.1 的 Streamable HTTP 和 stdio transport，支持 MCP `2026-07-28` 协议。`timeout.connect` 覆盖 HTTP TCP/TLS 连接、stdio 子进程启动及完整的 `server/discover` / `initialize` MCP 握手，并用于重连。`timeout.read` 是连续无数据的读取空闲超时，响应有新数据时重新计时；它不是方法调用的总时限。连接、读取超时适用于 Agent 与其 MCP 服务。收到 interrupt 或 SIGTERM 时会取消当前调用并关闭 session。

`integration mcp list` 使用同一套 SDK 握手逻辑。SDK 对现代协议先发送 `server/discover`，并把响应 instructions 映射到 session 初始化结果；Legacy 服务则通过 `initialize` 取得 instructions。有效缓存命中时不握手；缓存未命中或过期后才握手全部配置服务。description 优先采用服务配置中的非空 `instructions`，否则采用握手说明。

若方法列表缓存或 `mcp list` 描述缓存有效，CLI 直接返回磁盘结果，不连接远程 MCP 或启动 stdio 子进程。缓存未命中或已过期时才建立连接或启动子进程并请求列表/握手。连接错误中会指出服务名，但不会打印配置中的 header 或 env 值。

## 缓存文件与刷新规则

所有 MCP 缓存和配置指纹文件都放在实际选中 `mcp.json` 同目录的 `mcp-cache/` 子目录，不写在 `mcp.json` 旁的根目录：

- 全局调用：`<全局配置目录>/mcp-cache/global.json`
- 使用 Agent 自己的配置：`<Agent工作区>/mcp-cache/agent-<摘要>.json`
- Agent 缺少自己的配置而回退全局文件：`<全局配置目录>/mcp-cache/agent-<摘要>.json`

`<摘要>` 是 Agent 名称的 SHA-256 前 8 字节转换成的小写十六进制字符串。每个缓存文件旁有同名 `.source.json` 指纹文件，例如 `global.json.source.json`。这样全局调用和每个 Agent 的缓存彼此隔离，包括多个 Agent 回退同一个全局配置的情况。

缓存 `tools/list`、`prompts/list`、`resources/list`、`resources/templates/list` 的成功结果以及握手完整成功的 `mcp list` 结果；`tools/call` 和 `prompts/get` 不使用 Integration 的列表磁盘缓存。MCP 方法缓存键根据服务名、完整服务配置（包括传输、command/args/env、URL/headers、instructions 和 timeout）、方法、规范化后的 params JSON 及本次调用的 HTTP 请求头计算 SHA-256。`mcp list` 使用 `mcp/list` 标识和完整 `mcpServers` 配置计算独立缓存键。缓存文件采用版本 1 JSON 格式，每个文件最多保留 1024 条。

MCP 方法缓存记录的 `result` 是远程 MCP 响应经 Go SDK 解码后由程序重新编码的 JSON；`mcp list` 的 `result` 是程序按配置优先级汇总的服务说明 JSON 数组。`cachedAt` 是程序成功写入时生成的时间戳，不是 MCP 服务返回的内容。有效期根据当前时间和 `cachedAt` 计算，不使用缓存文件修改时间。未来时间戳、过期记录或无效结果不会命中。

每次 CLI 调用都会重新读取配置，并比较配置路径、存在状态、修改时间、大小和 SHA-256 内容摘要。配置创建、删除或变化（包括 `instructions` 修改）会清除对应作用域的列表缓存。有效缓存命中时无需 Integration 服务、远程 HTTP 服务或 stdio 子进程；过期后只有下一次相应的 MCP 方法列表或 `mcp list` 调用才会重新连接或启动进程并更新缓存，没有后台主动拉取。缓存失效后会按新配置重新选择本地 `instructions` 或握手说明。

缓存写入使用同目录临时文件并原子替换；程序新建的缓存目录权限为 `0700`，缓存及指纹文件权限为 `0600`。缓存写入失败会使本次列表调用返回错误。

## Integration 常驻服务的可选 API

Integration 常驻服务会为全局 `mcp.json` 中配置的服务维护远程 session，并提供本机 `POST /api/mcp/call`：

```json
{
  "method": "tools/list",
  "server": "remote-name",
  "params": {}
}
```

请求体上限为 1 MiB，未知字段和尾随 JSON 会被拒绝。接口仅接受本机管理请求；非 POST 返回 405，非本机请求返回 403，远程调用失败返回 502 JSON 错误，成功返回 200 JSON 结果。服务按 `mcp.interval` 检查配置并重试此前未能建立的连接，但不定时主动调用列表方法。配置变化时会关闭并重建远端 session。`integration mcp` CLI 在常驻服务可用时通过该 API 复用 session；否则回退为独立连接。

## 相关文档

- 技术需求：[REQUIREMENT.md](REQUIREMENT.md)
- Integration 代理实现：`../integration/mcpproxy/` 和 `../integration/mcp_manager.go`
- Integration 使用手册：`../integration/USER_GUIDE.md`
