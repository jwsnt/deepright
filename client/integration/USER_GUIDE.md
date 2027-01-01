# Integration 使用手册

## 迭代 20260813-1：SAM2 视频物体提取

Integration 提供 `/api/sam2/check` 及 `/api/sam2/tasks` 队列接口，用于使用 SAM2 从用户在首帧提供的点击点、框选或掩码图跟踪视频物体；三种标注均未提供时，SAM2 自动选择首帧最显著主体。任务仅接受 tiny、small、base、large 四种受控模型，日志和列表均保存所选模型。模型权重缺失时按官方源、备用源顺序下载；透明 MOV 和黑底 MP4 预览写入当前 Agent 的 `videos/`。完整说明见 [iteration/20260813-1/USER_GUIDE.md](iteration/20260813-1/USER_GUIDE.md)。

## SSE 回复选区追加便签（20261229-3）

Site 在 SSE 助手回复选区工具栏或文件/URL 操作浮层点击 `便签` 时，只会在浏览器本地追加文字、路径或 URL 到当前 Chat 便签。Integration 不收到该操作或便签内容，不增加请求、API、metadata 或存储。用户之后主动发送便签内容时，仍按普通聊天请求处理；既有 SSE、日志、取消及恢复合同不变。详细说明见 [iteration/20261229-3/USER_GUIDE.md](iteration/20261229-3/USER_GUIDE.md)。

## 多模态服务商引用

模型配置中的 `__model_multi_input` 与 `__model_multi_output` 可以设置为 `@服务商名称`，例如 `@deepright`。Integration 会将该值原样传入普通对话、CLI/GET、飞书、邮件和备忘录任务。删除服务商时，所有引用它的多模态字段会自动清空。

## 图片、视频和音频压缩

Site 的 `压缩管理` 分为图片、视频、音频三个 Tab，各自保存到应用级共享 SQLite 设置中，对所有会话和 Agent 生效。五类设置均默认关闭。JPEG/WebP 画质范围为 1–100、默认 75；PNG 使用有损调色板量化，可设 32、64、128 或 256 色、默认 128。视频画质范围为 1–100、默认 75；音频转为 MP3，可选 32、48、64、96、128、192 kbps、默认 96 kbps。

图片由 Integration 内的 Go 编码器处理。视频与音频使用随应用打包的 FFmpeg 6.1.1 静态二进制，按绝对路径调用，不读取 PATH，也不会调用或改动用户系统已安装的 FFmpeg。视频使用 H.264/MP4，只降低编码画质、不裁剪/缩放，保持帧率并复制音轨；音频按设定码率编码为 MP3。

Integration 提供 `GET/POST /api/{image,video,audio}_compression/settings` 和 `POST /api/{image,video,audio}_compression/process`。压缩副本写入目标 Agent 的 `tmp/`，不覆盖源文件，并逐文件沿用 `config/config.json.temp` 的归档和清理时限。只有输出小于源文件时才采用压缩结果。飞书和邮件待处理附件会在 Agent 任务生成前处理，任务正文与附件字段统一改为最终路径；正文和附件路径即使使用不同目录前缀，也会归并到同一路径。同一附件同时出现在正文标记和 `artifacts` 列表中时，只会在模型输入中保留一次。通过普通文件附件传入且格式受支持的视频、音频沿用相同规则。失败或输出未变小时继续使用原路径。日志记录原文件路径、压缩文件路径、前后大小及错误原因。

FFmpeg 按目标操作系统和架构各打包一份，未压缩二进制大小约为 macOS arm64 45.6 MB、macOS amd64 78.9 MB、Linux arm64 51.1 MB、Linux amd64 79.8 MB。Windows 单文件安装器运行 Linux/WSL 版本，额外包含对应的 Linux 二进制。上游许可证和版本来源文件与二进制一同发布。完整说明见 [iteration/20261229-1/USER_GUIDE.md](iteration/20261229-1/USER_GUIDE.md)。

## 简介

Integration 将 cli-get、proxy、cron、static 四个模块整合为一个完整的 HTTP 服务，统一端口、共享参数，并共享同一份 SQLite 数据。

## DeepSeek 语音识别（20261126-1）

统一 HTTP 服务提供 `POST /api/asr`。请求体是单段完整音频，接受 16 位单声道 PCM WAV 或 Ogg Opus，最大 8 MiB；服务端从共享 token store 读取 `deepseek` token，以 multipart 的 `file` 字段转发到 `https://api.deepseek.com/v1/tools/asr`。浏览器不应提交 token，客户端断开会取消上游请求。

成功响应包含 `status: 0`、`text`、`request_id` 和 `duration_ms`；失败响应包含 `status: 1` 与 `content`，不泄露 token。切段、顺序、重试和自动发送由 Site 负责。

每个成功 ASR 分段会记录一条语音费用明细，包含当前会话 Agent、模型 `deepseek`、用途 `语音识别` 和 `duration_ms`；失败分段不记录。Site 可在设置中把分段截断时长配置为 1–60 秒整数，默认 15 秒。`/api/consume` 支持 `kind=model|voice` 按当前时间范围查询，并返回 `voiceAvailable`。

## 工作区加载与技能元数据

右侧工作区会优先按当前 Agent 直接解析工作区路径，再读取目录内容；首次打开或切换 Agent 时不会为了展示文件而遍历全部 Agent 的 `skills` 目录。页面在当前浏览器会话内会缓存已确认的工作区路径，切回该 Agent 时无需重复解析路径。

这项优化不改变技能提交：普通会话、备忘录定时任务和 Connect 触发任务都会在实际转发请求时从 Agent 工作目录读取当前技能元数据。因此，即使浏览器从未打开，离线备忘录任务仍会携带执行当刻的技能；新建、删除或修改技能后的下一次请求也会使用最新结果。

## 安装

```bash
cd /path/to/deepright/cli/module/integration
/opt/homebrew/bin/go build -o integration ./
```

已验证可编译产物：当前目录下已成功生成 `integration` 可执行文件。

## 使用方法

```bash
./integration [选项...]
```

也支持显式生命周期子命令：

```bash
./integration serve [选项...]
./integration start [选项...]
./integration stop [--pid-file PATH]
./integration restart [选项...]
./integration plugins exec --key KEY --command 'SUBCOMMAND [ARGS...]' [plugin flags...]
./integration knowledge update-time --timestamp 时间戳 --agentId Agent名称
./integration knowledge last-update [--agentId Agent名称]
./integration standalone get
./integration standalone set --value true|false
./integration standalone reset
./integration agent export --agent AgentId [--output ./AgentId.zip]
./integration agent import --input ./AgentId.zip
./integration splash [--logo PATH] [--duration 5s] [--async]
./integration notify [--title TEXT] [--message TEXT]
./integration skills-warning [--refresh]
./integration file-last-update --file 路径 [--agent AgentId]
./integration backup-clean [--agent-dir 路径] [--archive-after 24h] [--delete-after 72h]
```

`integration stop` 不带 `--pid-file` 时，会先检查 `config/config.json` 中配置的 PID 路径，再按当前系统查找默认路径，并兼容旧启动器留下的应用/可执行文件目录 PID。macOS 默认运行目录为 `~/Library/Containers/cn.deepright.integration/Data/Library/Application Support/deepright`，Windows WSL 为 `~/deepright`；原生 Linux 和 Windows 使用当前应用或可执行文件目录。显式提供 `--pid-file` 时只查找指定路径。

仅运行 `cli/get` 轮询、不启动 HTTP 主服务时，可使用：

```bash
./integration serve --cli_only
# 或在后台启动
./integration start --cli_only
```

后台模式可通过 `./integration stop` 停止；该模式不会启动 HTTP 服务或打开浏览器。

如果你沿用本次迭代的默认目录约定，也可以显式写成：

```bash
./integration --agent-dir agent --default-dir config --site site --host http://xxx.com
```

### 远程 MCP 代理

远程 MCP 服务列表从用户运行目录中的 `mcp.json` 加载；该文件不存在时，视为空配置。路径按运行平台固定：macOS `.app` 使用 `~/Library/Containers/cn.deepright.integration/Data/Library/Application Support/deepright/mcp.json`；WSL 使用 `~/deepright/mcp.json`；原生 Linux 使用 `$XDG_DATA_HOME/deepright/mcp.json`，未设置绝对 `XDG_DATA_HOME` 时使用 `~/.local/share/deepright/mcp.json`；原生 Windows 使用 `%LOCALAPPDATA%\DeepRight\mcp.json`。

指定 `integration mcp --agent NAME` 时，命令先确认 Agent 根目录下 `<NAME>` 目录存在。目录不存在会报错；目录存在且没有 `mcp.json` 时回退全局默认文件。可用 `--agent-dir DIR` 显式指定 Agent 根目录；相对路径以执行 CLI 时的当前目录解析，并在发给常驻服务前转成绝对路径。未指定时，Agent 根目录依次取启动配置 `agent-dir`、`AGENT_DIR` 环境变量和平台默认值：macOS `~/Library/Containers/cn.deepright.integration/Data/Library/Application Support/deepright/agent`，WSL `~/deepright/agent`，原生 Linux Integration 应用目录下的 `agent`，Windows 当前工作目录下的 `agent`。Agent 元数据中的 `metadata.mcp` 仍按 Agent 自己的 `mcp.json` 优先、缺失时回退全局配置的规则处理。

应用资源目录的 `config/config.json` 可设置 `mcp.interval`、`mcp.connections` 和 `env.interval`。`interval` 的单位是秒，同时作为列表缓存有效期和常驻服务配置检查周期；缺省或无效时使用一分钟。常驻服务中的 `connections` 控制每个 Agent 的每个 HTTP MCP 服务使用多少个独立 MCP session，缺省为 1，允许范围为 1 到 64。stdio 服务始终只使用一个 session 和一个子进程。`env.interval` 控制 shell 导出环境的定时刷新周期，缺省为 30 秒；变量变化后，命令读取新快照，MCP 配置中引用这些变量的服务会刷新 session。Integration 未运行时，一次性 CLI 对每个被调用服务只建立一个 session。

```json
{
  "mcp": {
    "interval": 30,
    "connections": 1,
    "timeout": {
      "connect": 1000,
      "read": 60000
    }
  }
}
```

用户 shell 环境的定时刷新使用同一应用资源目录中的顶层 `env.interval`，单位为秒，默认值为 30：

```json
{
  "env": {
    "interval": 30
  }
}
```

`mcp.timeout.connect` 和 `mcp.timeout.read` 是所有 MCP 服务的默认超时，单位为毫秒。HTTP 和 stdio 服务自己的 `mcp.json` 项都可用对象 `timeout` 分别覆盖这两个字段，不能写成单个数字；缺少或为 `null` 的字段逐个从 `config/config.json` 的 `mcp.timeout` 回退，服务项显式提供的无效值会直接报错，不由默认值掩盖。`connect` 限制 HTTP/stdio 建连、stdio 子进程启动和完整 MCP 握手；`read` 限制连续无响应数据的时间，每次收到新数据后重新计时。任一字段在服务配置和应用默认配置中都没有有效正整数值时，该服务不会建立连接或执行请求，并返回指出服务及字段的错误。该规则对 HTTP 和 stdio 服务相同。

用户运行目录中的 `mcp.json` 使用 `mcpServers` 对象声明 Streamable HTTP 或 stdio MCP 服务：

HTTP 服务的 `type` 可使用 `http` 或 `streamableHttp`，不区分大小写；URL 可写在 `url` 或 `baseUrl` 中。两者都出现时，JSON 中后出现的字段覆盖前一个。stdio 服务不能设置 `url`、`baseUrl` 或 HTTP `headers`。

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

HTTP `headers` 的 key 和 value 均可使用完整字段占位符 `$NAME`：先从 Integration 进程环境读取，缺少时再读取当前用户配置的登录 shell 导出的环境。macOS/Linux 优先使用账户记录中的登录 shell，无法读取时再使用 `$SHELL`；Integration 以交互式登录模式读取 zsh、bash、fish 等 shell 的启动环境；Bash 还会显式读取 `~/.bashrc`。Linux 上以 root 运行时会按运行用户读取。Windows 使用 Integration 继承的进程环境。未设置时保留原字符串（包括 `$`）；不支持字段内部插值。Integration 按 `config/config.json` 的 `env.interval` 定期重读 shell 环境，单位为秒，缺省为 30 秒。新变量会供后续 `cli/get`、`/api/cmd` 命令使用；MCP header 占位符变化时会重新加载对应 session。相同环境快照也会传给 `cli/get`、`/api/cmd` 等 Integration 启动的外部命令：进程已有变量优先，shell 导出的变量补缺；PATH 优先使用用户 shell 的目录并保留 Integration 系统目录。只导入已导出的环境变量，不导入 shell 函数或别名；依赖启动文件的变量如果受终端检测等条件控制，也可能不会被导出。stdio 配置不使用 HTTP header 占位符功能。Integration 会在每个 Streamable HTTP 请求中自动添加 `mcp-device`，值与网页 `GET /api/deviceId` 返回的有效 device ID 相同，并覆盖 `mcp.json` 中同名配置头。HTTP header 名称不区分大小写，客户端或服务端显示为 `Mcp-Device` 时仍是同一字段。stdio 没有 HTTP headers，因此不会发送该字段。

```json
"headers": {
  "$MCP_HEADER_NAME": "$MCP_HEADER_VALUE"
}
```

stdio 服务可使用标准的 `command`/`args` 格式（不需要 `type`），并可配置 `env`：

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
      }
    }
  }
}
```

stdio `command` 按可执行程序直接启动，不经过 shell；`args` 逐项传递，子进程继承 Integration 环境，`env` 覆盖同名变量。服务级非空 `instructions` 可为 HTTP 和 stdio 服务覆盖 `mcp list` 的握手说明。

Integration 常驻服务运行时，`integration mcp` CLI 通过 Integration 已有的本机 HTTP listener（默认端口 8080）调用 `/api/mcp/call`，复用常驻服务持有的 MCP session；这不会增加 HTTP 端口。全局配置和每个 Agent 各自拥有独立连接池，`--agent` 会传给常驻服务并按 Agent 读取配置、选择对应连接池。Integration 未运行或没有该 API 路由时，CLI 回退为一次性直连；命令结束时关闭本次建立的 session、HTTP client 或 stdio 子进程。成功时命令将结果 JSON 写到标准输出；参数错误、配置错误、服务不可用和远程调用错误写到标准错误并返回非零状态。

使用 `integration mcp` 指定 MCP 方法和服务名。`--param` 接收方法的 JSON 参数对象，工具调用示例：

```bash
./integration mcp
./integration mcp help
./integration mcp help --agent cfg
./integration mcp help list
./integration mcp list
./integration mcp list --agent demo-agent --agent-dir ./agent
./integration mcp --method "tools/list" --server remote-name --agent demo-agent
./integration mcp --method "tools/list" --server remote-name --agent demo-agent --agent-dir ./agent
./integration mcp --method "tools/call" --param '{"name":"search","arguments":{"query":"Go MCP"}}' --server remote-name --agent demo-agent
./integration mcp --method "prompts/list" --server remote-name --agent demo-agent
./integration mcp --method "resources/list" --server remote-name --agent demo-agent
./integration mcp --method "resources/templates/list" --server remote-name --agent demo-agent
./integration mcp --method "prompts/get" --server remote-name --agent demo-agent --param '{"name":"code_review","arguments":{"language":"Go"}}'
./integration mcp --method "resources/read" --server remote-name --agent demo-agent --param '{"uri":"file:///workspace/README.md"}'
./integration mcp --method "tools/list" --server remote-name --agent demo-agent --chat chat-123 --conversation conversation-456 --language zh-CN --system macOS --region us-west --brand DeepRight --model gpt-4o
```

`integration mcp help --agent NAME` 会将通用帮助案例中的 `--agent CURRENT_AGENT` 替换为 NAME；不指定时保留 `CURRENT_AGENT` 占位符。此用法只生成帮助文本，不读取 Agent 配置。

`--method` 映射到 MCP JSON-RPC `method`，`--param` 映射到 MCP JSON-RPC `params`。MCP prompt 模板通过 `prompts/list` 列出、通过 `prompts/get` 按 `name` 和可选的 `arguments` 获取；没有单独的 prompt-template RPC 方法。资源模板通过 `resources/templates/list` 列出，`params.cursor` 可用于分页；将模板变量展开为 URI 后，使用 `resources/read` 读取，参数为 `uri`。

`--chat`、`--conversation`、`--language`、`--system`、`--region`、`--brand` 和 `--model` 分别映射到 Streamable HTTP 请求头 `mcp-chat`、`mcp-conversation`、`mcp-language`、`mcp-system`、`mcp-region`、`mcp-brand` 和 `mcp-model`。空值不发送对应请求头；目标服务使用 stdio 时忽略这些选项。

`integration mcp list` 返回 JSON 数组，按配置中的服务名称排序。`name` 是 `mcpServers` 中的别名；`description` 优先使用服务配置中非空的 `instructions`，否则使用握手响应的 `instructions`。Go SDK 对 Modern `2026-07-28` 服务从 `server/discover` 获取握手说明，对 Legacy 服务从 `initialize` 获取。该结果按 `mcp.interval` 缓存。常驻服务中的 Agent 连接池首次创建时会连接配置中的服务；已有连接池命中缓存时不重复握手。常驻服务未运行时，命中缓存可直接返回而不连接远端，缓存过期后才握手所有服务。某个服务无法连接时，其条目保留已配置的非空 `instructions`（如有）并带 `error`，其它服务仍会返回；部分失败时命令退出码为 1，部分结果不缓存。

常驻服务按 Agent 和服务名维持 session：每个 HTTP 服务建立 `mcp.connections` 个独立 session，每次实际发往远端的请求从对应池中等概率随机选择一个 session；每个 stdio 服务保持一个 session 和子进程。缓存命中的列表请求不会访问远端，因此不选择 session。`mcp.interval` 周期性检查配置，CLI 请求也会检查配置变化。服务被删除或连接配置变化时，Integration 关闭受影响服务的连接；未变化服务继续复用原连接。调整 HTTP pool 数量时按新数量扩容或缩容。

SDK 对支持 ping 的 session 每 30 秒发送 keep-alive，并监视 MCP session 的结束状态。远端服务关闭或重启后，检测到 `connection closed` 或 `session not found` 时会关闭该 Agent、该服务的失效 session 并重新握手；后台配置刷新也会移除已结束的 session 并补建连接。安全的列表、prompt 获取和资源读取请求在重建后最多重试一次；`tools/call` 不自动重放，避免重复执行可能有副作用的操作。Integration 退出时关闭全部 session 和 stdio 子进程。连接池建立和关闭日志包含时间、Agent、服务名、传输类型及连接数。

Integration 未运行时，命令为本次调用建立 MCP session 并在结束时关闭；有效期内的列表缓存仍可直接返回，不要求连接服务或启动 stdio 子进程。

`tools/list`、`prompts/list`、`resources/list`、`resources/templates/list` 的成功结果以及握手完整成功的 `mcp list` 结果按 `mcp.interval` 秒缓存；缓存键区分完整服务配置（包括传输类型、command/args/env、URL/headers 和 `instructions`）、方法和请求参数，`mcp list` 使用完整服务配置作为缓存键。缓存与实际选中的 `mcp.json` 分开放在同目录的 `mcp-cache/` 子目录，可跨命令调用保留。全局调用使用 `mcp-cache/global.json`；Agent 调用使用 `mcp-cache/agent-<Agent根目录与名称摘要>.json`，即使回退到全局配置，也不会与全局或其他 Agent 共用缓存。配置变化时缓存会清空，包括服务 `instructions` 的修改。配置源指纹也保存在 `mcp-cache/` 中。缓存项的 `result` 对 MCP 方法是服务响应经 Go SDK 解码后重新编码的 JSON，对 `mcp list` 是按配置优先级汇总的服务说明 JSON；`cachedAt` 是程序写入缓存时记录的时间。过期后在下一次相应请求时连接 HTTP 服务或启动 stdio 子进程并更新缓存；`tools/call` 每次请求 MCP 服务、不缓存。

目录形式的发布包支持在应用目录下的 `config/config.json` 作为启动配置，也就是与 `integration` 同目录的 `config` 文件夹内读取。macOS `.app` 的配置位置和读写规则见后文“macOS `.app` 配置与代码签名保护”。

```json
{
  "host": "http://www.dr.cn",
  "port": 9090,
  "low_power": 0.2,
  "thread": {
    "worker": 10,
    "queue": 50
  },
  "agentDir": "agent",
  "default_dir": "config",
  "site": "site",
  "queue": 1000,
  "retry_interval": 10000,
  "retry_times": 1,
  "at": {
    "refresh": 60,
    "cache": 120
  },
  "backup": {
    "skills": 30,
    "app": 30
  },
  "temp": {
    "clear": 168,
    "pack": 168,
    "scan": 2
  },
  "http": {
    "heartbeat": {
      "health": 180000,
      "retry": 15000
    },
    "debug": false,
    "timeout": {
      "connect": 5000,
      "read": 3000
    },
    "warmup": {
      "keepalive": 120000,
      "connection": 2
    }
  }
}
```

优先级固定为：命令行 `--参数` > `config/config.json` > 内置默认值。
也就是说：

- 执行 `./integration --host http://www.deepright.cn` 时，最终 `host` 仍然是 `http://www.deepright.cn`
- 执行 `./integration` 且 `config/config.json` 里写了 `"host": "http://www.dr.cn"` 时，最终 `host` 为 `http://www.dr.cn`
- 未在命令行和 `config/config.json` 中提供的参数，才会回退到手册中的默认值

`config.json` 键名支持和参数名对应的多种常见写法，例如 `agent-dir`、`agent_dir`、`agentDir` 都会识别为 `--agent-dir`；`pid-file`、`log-file`、`port` 等启动参数也同理。新的连接超时、SSE 读取超时、探活和预热配置从 `config/config.json.http` 读取；不再读取旧的平铺 `http_timeout` / `http_connect_timeout` / `http_socket_timeout` / `http_debug` 配置写法。

`config/config.json` 只作为主应用启动配置使用；同目录下其余模板文件或目录（如 `SOUL.md`、`USER.md`、`skills/`）才会在创建新 Agent 或补齐 `DEF_AGENT` 时复制到 Agent 工作目录。新建出来的 Agent `config.json` 会固定初始化为空对象 `{}`，不会继承主应用配置内容。

### 发布文档端口

`config/app/API.md`、`config/app/CANVAS.md` 与 `config/app/DESIGN.md` 的源码使用 `http://localhost:#port` 作为本地地址占位符。执行 `cli/module/build.sh` 时，构建会读取主应用 `config/config.json` 顶层的数字 `port`，并只在每个发布副本中替换为 `http://localhost:<port>`；源码文档不会被修改。

因此，修改 `config/config.json.port` 后应重新构建，新的发布包文档才会显示新端口。配置缺少 `port` 或其值不是数字时构建会失败，不会回退到 `8080`。运行时的 `./integration --port 18080` 仍可改变实际监听端口，但不会改写已打包文档；此时应以启动参数为准。

macOS 发布包把已替换的文档放入 `DeepRight.app/Contents/Resources/config/app/`；Linux / Windows WSL2 安装载荷保留在 release 根目录的 `config/app/`，随后被安装器复制到 WSL。两种发布形式使用相同的端口替换规则。

### Agent 临时与媒体目录自动归档与清理

Integration 在每次启动时读取 `config/config.json.temp`：

```json
{
  "temp": {
    "clear": 168,
    "pack": 168,
    "scan": 2
  }
}
```

- 三项均为正整数，单位为小时；`pack` 是归档期限，`clear` 是归档目录清理期限，`scan` 是扫描周期。配置变更后需重启 Integration 生效；不会使用写死的替代值。
- 服务启动后会在后台立即扫描一次，随后每 `scan` 小时扫描一次；扫描、移动和删除均不阻塞 HTTP 服务、请求或定时任务。
- 每个 Agent 的 `tmp/`、`images/`、`videos/`、`audios/` 和 `canvas/` 都会按一级文件或目录处理。目录内只要有一个文件在 `pack` 小时内修改过，整个目录就保留；全部文件均过期后，移动到所在目录的 `bak/` 并保持目录结构。一级文件按其自身修改时间归档；空目录按目录自身修改时间判断。
- 各目录自己的 `bak/` 不会被再次归档。其一级文件或目录仅在全部文件都超过 `clear` 小时未修改时删除；空目录同样按自身修改时间判断。
- 已存在的归档目录会递归合并；出现同名文件或文件/目录类型冲突时，保留 `bak` 中的目标并保留源项等待后续扫描，绝不覆盖或改名。
- Integration 日志会记录各目录的 `<目录> pack` 归档、同名跳过、`<目录> clear` 删除及每个 Agent 的处理错误。若 `temp` 缺失或非法，则记录配置错误并跳过临时文件整理，不影响服务运行。

### Agent `skills` 与 `app` 本地 Git 备份

主应用静态 `config/config.json` 的 `backup` 对象分别控制每个 Agent 的 `skills/` 与 `app/` 本地 Git 备份周期，单位为分钟：

```json
"backup": {
  "skills": 30,
  "app": 30
}
```

两项都必须是正整数。Integration 在启动后于后台立即各执行一次，之后分别按各自的周期执行；备份不会阻塞 HTTP 服务、聊天、定时任务或其他后台工作。`backup` 缺失、不是对象，或任一周期缺失、为零、为负数、非整数或超出 `time.Duration` 范围时，备份整体禁用并在 Integration 日志中记录配置错误。

`--agent-dir` 下的每个一级目录都会参与扫描。若存在目标目录，`<Agent>/skills/` 与 `<Agent>/app/` 各自维护独立的本地 Git 仓库（分别位于目录自己的 `.git/`）；不会添加远程仓库、拉取或推送。目标目录缺失时跳过，不会为了备份创建空目录。

备份递归提交所有符合条件的普通文件、符号链接、隐藏文件、层级和已有 `.gitignore`。源目录的 `.gitignore` 不会阻止合规文件被备份；Git 无法表示的空目录不会备份。图片、音视频、压缩包、可执行文件/动态库、字节码、Office/PDF、字体、磁盘镜像和数据库等内置二进制扩展名一律排除，扩展名比较不区分大小写；大小严格大于 `10,000,000` 字节的文件也会排除，恰好 10MB 的文件仍会提交。

当已跟踪的文件被删除、变为上述二进制扩展名或超过大小限制时，Integration 只会把它从 Git 索引移除，绝不会删除工作目录的源文件。暂存区没有实际变化时不会创建空提交；没有预设 Git 身份时，仓库会只在本地补齐提交身份，已有身份不会被覆盖。扫描、初始化、暂存或提交失败时，日志会记录 Agent、目录、仓库路径与失败原因，且不影响其他 Agent 或目录继续备份。

在虚拟文件系统进入当前 Agent 的 `skills/` 或 `app/` 根目录时，界面会显示该目录“最后备份”的本地时间。时间只来自此目录独立仓库中最近一条 `deepright backup` 提交，因此用户手动创建的普通 Git 提交不会被误报为备份；还没有成功提交时会显示“暂无已提交备份”。该查询异步执行，失败时不会阻止目录内容加载，也不会显示不确定的时间。

### `@` 菜单缓存

`config/config.json.at` 是 Integration 启动必填配置：

```json
{
  "at": {
    "refresh": 60,
    "cache": 120
  }
}
```

- `refresh` 与 `cache` 都必须是大于 `0` 的整数秒；缺失、为 `0`、负数、非整数或 `at` 不是对象时，Integration 会拒绝启动并明确指出错误配置键。
- 服务启动后立即预热 `@` 所需的 Agent/Skill 快照，并每隔 `refresh` 秒尝试刷新。
- 成功刷新会替换快照，并从成功时刻重新计算 `cache` 的有效期；后台刷新失败保留旧快照但不续期。
- 快照过期后，`/api/skills` 与 `/api/swarm_agent` 的下一次请求会同步加载；此时加载失败会返回接口错误，不会返回已过期数据。
- 首次读取某个 `chatId` 的 Skill 时会创建该会话的筛选快照。通过 `/api/skill_state` 禁用或恢复技能目录成功后，Integration 会立即更新该会话筛选结果并从操作时刻重新计算 `cache`；不会影响其它会话的可用 Skill，也不需要等待下一次 Agent 扫描。
- 任意 Agent 保存蜂群开关后，Integration 会立即完整刷新基础快照和全部已有会话快照，并从操作时刻重新计算 `cache`；`@ Agent` 不会等待定时刷新。
- 通过 `/api/agent/init` 新建、`/api/agent/delete` 删除或 `/api/agent/import` 导入 Agent 成功后，Integration 会立即完整刷新 `@` 基础快照和全部会话快照并重新计算 `cache`，变更不必等待下一轮 `refresh`。
- `/api/copy` 复制 Agent 成功后会立即刷新，target Agent 新复制的 Skill 无需等待下一轮 `refresh` 才会出现在 `@ Skill`。
- `/api/edit` 修改 Agent 的 `config.json` 或 `skills/` 下 `SKILL.md` / `SKILL` 定义文件，以及 `/api/del` 删除这些定义、包含有效 Skill 的目录或 `config.json` 后，都会立即刷新；普通文件和目录列表不使用 `@` 缓存，`/api/agent/create` 仅创建空文件或目录也不会触发刷新。
- 修改 `at` 配置后需要重启 Integration。普通聊天、CLI 心跳和定时任务的 Agent metadata 仍实时读取技能，不使用此缓存。

### macOS 防止空闲睡眠

Integration 仅在 macOS 上按需启动 `caffeinate -d -i -m -s`，避免必要的服务工作因空闲熄屏或系统睡眠中断。`config/config.json` 必须包含顶层正整数 `caffeinate`，单位为分钟；例如：

```json
{
  "caffeinate": 15
}
```

服务启动时会立即检查一次，之后按该周期复核。下列任一条件成立时保留或启动防休眠进程：

- 飞书（`feishu`）或邮件（`email`）插件已成功启动；
- 有尚未处理且计划执行时间在未来 24 小时内的备忘录任务；
- 有仍在传输中的 SSE 响应。
- 有已持久化、状态为 `queued`（待执行）或 `running`（执行中）的人物视频对口型任务；
- 有已持久化、状态为 `queued`（待执行）或 `running`（执行中）的提取图片主体任务；
- 有已持久化、状态为 `queued`（待执行）或 `running`（执行中）的文字转语音任务；
- 有已持久化、状态为 `queued`（待执行）或 `running`（执行中）的视频提取主体任务。

SSE 在开始、正常完成及异常结束时都会立即重算；上游错误、EOF、解析或写入失败、客户端断开以及请求/服务取消均会结束该 SSE 的防休眠状态。上述四类任务在入队、取消、重新开始或结束时也会立即重算；仅前端临时添加、尚未入队的条目不计入。全部条件都不满足时会终止 `caffeinate`，允许系统正常休眠。

`caffeinate` 配置缺失、格式错误或小于等于零时，Integration 会记录日志并拒绝启动；修改配置后需要重启生效。若 macOS 无法创建 `caffeinate` 子进程，服务会记录日志但继续运行。

通过 `integration stop`、`restart` 的停止阶段、`SIGINT`、`SIGTERM` 或本机 `/api/shutdown` 关闭时，会先停止条件检查并尽力终止 `caffeinate`，再释放插件、任务和 HTTP 服务等资源。终止失败或超时只会记录日志，不会阻断应用退出。

此功能不会修改屏幕保护程序、自动锁屏等系统偏好，也不支持合上笔记本盖子后继续运行；Linux、WSL、Windows 和其他平台不会执行 `caffeinate`。

### 参数说明

| 参数 | 必填 | 默认值 | 说明 | 模块 |
|------|------|--------|------|------|
| `--agent-dir` | 否 | macOS: `~/Library/Containers/cn.deepright.integration/Data/Library/Application Support/deepright/agent`；WSL: `~/deepright/agent`；其他系统: `./agent` | Agent 根目录路径；目录不存在时自动创建；若目录为空则自动补齐 `DEF_AGENT`，并确保 `DEF_AGENT/skills` 存在 | 共享 |
| `--default-dir` | 否 | `./config` | 新建 Agent 和空 `agent-dir` 启动补齐 `DEF_AGENT` 时使用的默认模板目录；会复制其中的模板文件，并为 Agent 单独初始化空 `config.json` | 共享 |
| `--port` | 否 | `8080` | HTTP 服务端口 | proxy + static + cron API |
| `--host` | 否 | SQLite 中保存的 `host`，否则为静态 `config/config.json.host`，再否则为 `https://www.deepright.cn` | 上游服务地址 | proxy + cli-get + cron执行 |
| `--device` | 否 | 自动生成 | 设备ID | 共享 |
| `--agent-cache` | 否 | `120000` | Agent 元数据缓存 TTL（毫秒） | 共享 |
| `--site` | 否 | `./site` | 静态站点目录；默认取当前应用目录下的 `site` | static |
| `--pid-file` | 否 | macOS：用户运行目录；WSL：`~/deepright/integration.pid`；其他平台：当前应用或可执行文件目录 | 后台启动时使用的 PID 文件路径；`stop` 未传此参数时会自动查找默认路径 | integration 生命周期 |
| `--log-file` | 否 | 默认当前应用目录下的 `integration.log`；WSL 下为 `~/deepright/integration.log` | 后台启动时写入的日志文件路径 | integration 生命周期 |

| `--connect_timeout` | 否 | `15000` | 上游服务连接超时（毫秒） | proxy |
| `--read_timeout` | 否 | `300000` | SSE 连续无数据超时（毫秒）；收到数据后重新计时 | proxy + model test + cron |
| `--warmup_keepalive` | 否 | `120000` | 预热连接在 HTTP 空闲池中的保留时间（毫秒） | proxy |
| `--warmup_connection` | 否 | `2` | 启动时预热并维持的 HTTP 连接数 | proxy |
| `--low_power` | 否 | 关闭 | 按顶层 `low_power` 系数缩减 cli-get 和预热连接数量；最少为 1 | cli-get + proxy |
| `--knowledge_update_interval` | 否 | `7200000` | knowledge `lastUpdate` 透传阈值（毫秒） | proxy |
| `--knowledge_update_lock` | 否 | `1800000` | knowledge 更新申请锁窗口（毫秒） | proxy |
| `--reply` | 否 | `<开始执行>可通过新消息更新任务内容` | 三方插件开始执行时的推送文案 | proxy |
| `--sleep` | 否 | `config.json.get.sleep`（当前为 `15000`） | cli-get 心跳请求失败或队列满时的等待时间；显式传入时覆盖配置值 | cli-get |
| `--thread` | 否 | `20` | 执行 Worker 数量 | cli-get |
| `--queue` | 否 | `1000` | cli-get 本地任务队列容量；队列满时暂停发 `/cli/get` | cli-get |
| `--retry_interval` | 否 | `10000` | cli-get `/cli/pub` 失败后的重试等待时间（毫秒） | cli-get |
| `--retry_times` | 否 | `1` | cli-get `/cli/pub` 首次失败后允许额外重试的次数 | cli-get |
| `--http_timeout` | 否 | `45000` | HTTP 总超时（毫秒） | cli-get |
| `--http_connect_timeout` | 否 | `15000` | `--connect_timeout` 的兼容别名 | proxy + cli-get |
| `--http_socket_timeout` | 否 | `45000` | HTTP 读取超时（毫秒） | cli-get |
| `--idle_timeout` | 否 | `90` | 连接池空闲超时（秒） | cli-get |

### 上游请求 `metadata.port`

Integration 每次启动会确定一个最终生效的监听端口，并在所有发往上游的请求顶层 `metadata` 中写入整数 `port`。端口解析优先级与服务启动一致：显式 `--port` > `config/config.json` 的 `port` > 内置默认值 `8080`。

覆盖普通 `/v1/chat/completions` 转发、`/cli/get` 心跳，以及备忘录、邮件、飞书等自动任务最终发往上游的 `/v1/chat/completions` 请求。该字段由 Integration 运行时覆盖外部传入的同名值，不会写入 `metadata.agent`、`metadata.agents[]` 或任务持久化数据。

例如，使用 `./integration --port 18080` 启动后，上游会收到：

```json
{
  "metadata": {
    "port": 18080
  }
}
```

### 上游请求 `metadata.config`

Integration 启动时会验证主 `config/config.json`，并在以下上游请求的顶层 metadata 中写入该文件的绝对路径：内置 `/cli/get` 心跳、普通会话、备忘录任务（包括飞书和邮件 Connect 消息触发的即时任务）以及设置页模型测试的 `/v1/chat/completions` 请求。

```json
{
  "metadata": {
    "config": "/home/user/deepright/config/config.json"
  }
}
```

- macOS `.app` 使用 `<App>.app/Contents/Resources/config/config.json`；直接运行的 macOS 二进制、Linux 和 WSL 使用 `<integration 可执行文件所在目录>/config/config.json`，常规 WSL 安装通常为 `~/deepright/config/config.json`。
- `config` 由 Integration 在转发前强制写入；浏览器请求中同名字段会被覆盖，Agent 工作目录中的 `config.json` 不会被使用。
- `/cli/pub` 不携带该字段，独立 `cli-get` 程序也不在此规则内。
- 配置文件缺失、不是普通文件、不可读或 JSON 非法时，Integration 无法启动。服务运行期间文件变为无效时，以上请求会在本机失败而不会向上游发送。

### 上游请求 `metadata.version`

Integration 在启动时从实际生效的主 `config/config.json` 读取并缓存字符串 `version`。内置 `/cli/get` 心跳，以及普通会话、备忘录任务（包括飞书和邮件 Connect 消息触发的即时任务）和设置页模型测试发出的上游 `/v1/chat/completions` 请求，都会在顶层 metadata 中携带该客户端版本：

```json
{
  "metadata": {
    "version": "0.1"
  }
}
```

- `version` 由 Integration 在转发前强制写入，浏览器请求中同名字段会被覆盖；不会使用 Agent 工作目录中的 `config.json`。
- 版本在本进程启动后保存在内存中。主配置文件之后发生修改时，需重启 Integration 才会使用新版本。
- `/cli/pub` 与独立 `cli-get` 程序不携带该字段。

### 上游请求 `metadata.theme`

页面直接发起的普通 `/v1/chat/completions` 请求会在 metadata 中按当前页面主题携带 `theme`：冷色模式为 `cold`，暖色模式为 `warm`。该值由页面逐次提交，Integration 不缓存、推测或改写它。

设置页模型测试同样以 `metadata.device`、`metadata.theme` 提交页面参数；Integration 仅接受 `cold` 或 `warm`，并将它带入最终上游 `/v1/chat/completions` 请求。备忘录、飞书/邮件 Connect 任务、内置 `/cli/get` 与 `/cli/pub` 不携带 `metadata.theme`。

### `device` 解析与热更新

Integration 服务使用同一个全局 `deviceId` 快照构建 Agent 元数据，优先级如下：

1. 非空的 `--device`
2. 主应用 `config/config.json` 中非空字符串类型的 `device`
3. 服务启动时自动生成的系统 device

`device` 缺失、`null`、数字/对象等非字符串、空字符串或仅空白字符串，都会视为未配置，并继续使用下一层来源。系统 device 只在服务启动时生成一次；配置后续清空时会回退到同一个启动期系统值。

服务启动后每 60 秒检查一次 `config/config.json`。文件未变化时不会重新读取或输出刷新日志；文件变化后：

- JSON 读取成功时刷新内存中的配置值，后续 heartbeat、聊天、cron、Agent 接口以及 `GET /api/deviceId` 使用新的有效值；
- JSON 读取失败时保留最近一次成功值，并输出失败日志；同一个失败文件版本不会每 60 秒重复记录；
- 有效 `--device` 始终优先于配置文件。配置文件变化仍会被检查并记录日志，但不会改变当前 deviceId。

配置刷新采用最终一致性：已经开始构建 metadata 的请求可以继续使用旧值，之后的新请求读取新快照；不会影响正在执行的请求。

### 示例

```bash
# 基本用法
./integration

# 前台显式启动
./integration serve

# 后台启动
./integration start

# 停止后台进程
./integration stop

# 重启后台进程
./integration restart

# 开启本机独占模式
./integration standalone set --value true

# 关闭本机独占模式
./integration standalone set --value false

# 导出 Agent
./integration agent export --agent DEF_AGENT --output ./DEF_AGENT.zip

# 导入 Agent
./integration agent import --input ./DEF_AGENT.zip

# 复制 Agent 的工作目录与知识库到另一个已创建的 Agent
./integration agent copy --source DEF_AGENT --target DEF_AGENT_COPY

# 手动触发一条本地通知
./integration notify --title "DeepRight通知" --message "普通对话已完成"

# 完整配置
./integration --agent-dir ./agent --port 8080 --host http://api.example.com:9998 \
  --site ./web --thread 5 --queue 2000 --retry_interval 5000 --retry_times 1 --sleep 1000 \
  --knowledge_update_interval 7200000 --knowledge_update_lock 1800000
```

### 启动行为

- 未传 `--agent-dir` 时，macOS 默认使用 `~/Library/Containers/cn.deepright.integration/Data/Library/Application Support/deepright/agent`，WSL 默认使用 `~/deepright/agent`，其他系统默认使用启动目录下的 `./agent`
- 如果默认或显式指定的 `agent` 目录不存在，程序会在启动时自动创建
- 如果 `agent` 目录为空（包含刚自动创建完成的场景），程序会先把 `default-dir` 中除根 `config.json` 外的内容复制到 `DEF_AGENT/`，再额外写入一个空的 `DEF_AGENT/config.json`，并确保 `DEF_AGENT/skills` 存在
- 未传 `--default-dir` 时，默认使用启动目录下的 `./config`
- `GET /api/agent/init?name=...` 创建 Agent 时，会把 `default-dir` 中除根 `config.json` 外的内容复制到新 Agent 目录，并额外写入一个空的 `config.json`
- `GET /api/agent/export?agent_id=...` 会导出指定 Agent 的 zip，zip 内保留顶层 Agent 目录，并自动过滤该 Agent 一级目录中的 `chrome*`、`data`、`tmp`
- `POST /api/agent/import` 支持导入 export 生成的 zip 或一个完整 Agent 目录；如果同名 Agent 已存在，会拒绝导入并提示先删除同名 Agent
- `GET /api/copy?source_agentId=...&target_agentId=...` 会把 source Agent 的 `app/`、`data/`、`skills/`、`SOUL.md`、`USER.md`、`Knowledge.md` / `knowledge.md`，以及 `knowledge/<agentId>` 同步到已存在的 target Agent，但不会覆盖 target 的 `config.json`
- 如果 `default-dir` 不存在、不是目录，或复制过程中出错，启动补齐与 `/api/agent/init` 都会失败；`/api/agent/init` 还会回滚刚创建的空 Agent 目录
- 未传 `--site` 时，默认使用启动目录下的 `./site`
- macOS 下共享 sqlite 固定使用 `~/Library/Containers/cn.deepright.integration/Data/Library/Application Support/deepright/data`，知识库目录固定使用 `~/Library/Containers/cn.deepright.integration/Data/Library/Application Support/deepright/knowledge`
- WSL 下共享运行目录固定使用 `~/deepright`
- WSL 下插件目录固定使用 `~/deepright/plugins`
- WSL 下知识库目录固定使用 `~/deepright/knowledge`
- WSL 下 `integration.pid` 与 `integration.log` 固定写入 `~/deepright/`
- macOS 下如果以 `.app` 形式运行，插件目录固定读取 `integration.app/Contents/Resources/plugins`
- macOS 下如果通过 `integration.app` 点击启动，会同步拉起一个居中的透明 Logo 浮层；Logo 使用资源目录下的 `site/icon.png`，动画总时长固定约 `5` 秒，并保持原有浏览器异步打开逻辑不变
- 如果应用目录下存在 `config/config.json`，启动时会先读取其中的参数，再由显式 `--参数` 覆盖
- 启动成功后会在后台延迟约 200ms 异步打开浏览器，不会阻塞 integration 主服务启动
- 默认打开地址为 `http://localhost:8080/site/#app`
- 如果你通过 `--port` 指定了其他端口，则会改为 `http://localhost:<port>/site/#app`
- 自动打开浏览器时会优先尝试以最大化窗口启动
- macOS 会按 `Google Chrome`、`Google Chrome for Testing`、`Microsoft Edge`、`Brave Browser`、`Chromium` 的顺序查找浏览器；若都不存在，则回退到系统 `open`
- Linux 会按 `google-chrome`、`google-chrome-stable`、`chromium-browser`、`chromium`、`microsoft-edge`、`microsoft-edge-stable`、`brave-browser` 的顺序查找；若都不存在，则回退到 `xdg-open`
- Windows（含 WSL）会优先查找常见安装目录中的 `Chrome`、`Chrome for Testing`、`Edge`、`Chromium`；若未命中，再从 PATH 中查找 `chrome`、`msedge`、`chromium`、`brave`
- 如果自动打开浏览器失败，只记录日志，不影响 integration 服务继续运行
- `start` 会在后台启动服务并创建 PID 文件
- 如果 `start` 期间因为端口占用或其他启动异常导致服务没有起来，CLI 会把明确失败原因输出到控制台，同时写入 `integration.log`
- `GET /api/standalone` 可读取当前运行中的本机独占状态，`POST /api/standalone=true` 与 `POST /api/standalone=false` 可直接切换该状态
- 也可以通过 `integration standalone get|set|reset` 在本机调用同一套运行时能力
- 启动默认模式由 `config/config.json` 的 `cooperation.default` 决定：`true` 默认协作，`false` 默认单机；`integration serve`、`start` 和 `restart` 可传 `--cooperation_default=true|false` 覆盖该值
- `cooperation.config` / `--cooperation_config` 控制远程用户能否修改配置，与启动访问模式分开设置；`cooperation.config=false` 时远程配置为只读
- `POST /api/standalone=true|false` 与 `GET/POST /api/shutdown` 只接受来自 `localhost` 或 `127.0.0.1` 的请求
- 当 `standalone=true` 时，这个 `--port` 端口上的所有 HTTP 服务都只允许 `localhost`、`127.0.0.1`、`::1` 访问，不仅是 `/api/...`，也包括 `/site/...` 等静态页面
- 非本机请求不会收到额外的 JSON 或静态页响应，而是会被服务端直接断开连接
- `standalone` 切换只修改当前运行进程内存；重启后使用 `cooperation.default` 或 `--cooperation_default` 指定的启动默认值
- `stop` 会先尽力停止已配置插件，再释放 HTTP 服务、cli-get、cron、连接池和活跃子进程，最后安全退出
- `POST /api/shutdown` 或 `GET /api/shutdown` 在来自 `localhost` 或 `127.0.0.1` 时会返回接受成功，并在约 5 秒后触发与 `integration stop` 等效的关闭流程
- 这个延迟关闭流程也会先按插件自身 `stop` 命令关闭所有已启动插件，再回收 integration 主进程启动的资源
- 对 `browser` 插件，`stop` 会自动补齐 `--connect-bin` 指向当前 `integration`，确保插件按当前 `integration` 运行目录下的 `plugins/browser_instance.json`、`browser.pid` 清理受管实例和后台进程，不留下残留 `obscura` / monitor 子进程
- 如果 `stop` 时 integration 自身没有可关闭进程，命令默认成功，并清理残留的 PID 文件
- 如果某个已配置插件当前并未启动，`stop` 会直接跳过，不会因此把 `integration stop` 判为失败
- 如果某个插件 `stop` 失败，CLI 会把失败原因输出到控制台和生命周期日志，但不会因此中断 integration 主进程的关闭
- `restart` 等价于先 `stop` 再 `start`
- `knowledge update-time` 通过 `integration` 主二进制直接收口了 Knowledge 更新时间写入能力，无需切换到独立 `knowledge` 二进制
- `knowledge last-update` 通过 `integration` 主二进制直接收口了 Knowledge 最后更新时间读取能力，并与 `/knowledge_lastUpdate` 复用同一份 integration 子模块实现
- `skills-warning` 通过 `integration` 主二进制直接收口了 SKILL 解析告警读取能力
- `file-last-update` 通过 `integration` 主二进制直接收口了文件最后更新时间查询能力
- `backup-clean` 通过 `integration` 主二进制直接收口了 Agent `User/Soul` 备份文件归档与清理能力
- macOS、Windows 与 WSL 下，普通对话与备忘录任务的 SSE 在整体结束后都会触发系统通知；通知标题固定为 `DeepRight通知`
- 普通对话通知内容会直接显示 `用户最后一条问题摘要`；正常完成与异常结束都会沿用同一摘要，超过 `10` 个字符会自动截断为 `...`
- macOS 下通过系统原生通知显示，并跟随当前 `integration` 进程所属应用图标；Windows 与 WSL 下通知使用系统信息图标
- 启动服务后会在后台每分钟自动扫描一次 `SKILL.md`，并把解析失败结果同步到共享 `data` sqlite 的 `skills_warning` 表
- 启动服务后会在后台每 30 秒扫描一次 `add-request` 待处理消息，并在命中后立即桥接生成 `task_detail`
- 当插件配置里的 `router_disable=false` 时，这类由 `add-request` 桥接生成的 `task_meta` / `task_detail` 也会继承同一值
- 备忘录相关的 `router_disable` 默认值固定为 `true`
- 右上角 `SWARM` 开关与 `router_disable` 的映射固定为：`SWARM 开启 -> router_disable=false`、`SWARM 关闭 -> router_disable=true`
- 任务真正执行并转发 `/v1/chat/completions` 时，会优先使用当前 `task_detail.router_disable` 写入 `metadata.router_disable`，不会回退到 Agent `config.json` 里的默认值
- `install_app` 通过 `integration` 主二进制统一收口当前机器待安装应用探测能力

### 启动 Logo 浮层

- 可以单独执行 `./integration splash` 预览与 `integration.app` 相同的 macOS 启动 Logo 动画
- 默认会自动读取当前 integration 资源目录中的 `site/icon.png`
- `--logo` 可覆盖图片路径，`--duration` 可覆盖动画时长，`--async` 会在拉起浮层后立即返回

例如：

```bash
cd /path/to/deepright/cli/module/integration
./integration --agent-dir agent --site site --host https://www.deepright.cn
```

## 构建交付

需求要求最终交付一个主二进制 `integration`，并同时附带 `plugins` 目录中的插件二进制。推荐按下面步骤重新构建到 `module/release`：

```bash
cd /path/to/deepright/cli/module
sh ./build.sh
```

构建完成后的目录结构示例：

```text
module/release/
├── config/
├── integration
└── plugins/
    ├── browser
    ├── email
    └── feishu
    ├── obscura/
    │   └── release/
    │       ├── linux/
    │       └── mac/
    └── playwright/
        └── driver/
```

补充说明：

- `build.sh` 会把 `module/config` 打包到交付物的 `config/` 目录；其中 `config/config.json` 仅供主应用启动读取，不会把其中字段复制进新建 Agent；其他模板文件或目录供新建 Agent / 补齐 `DEF_AGENT` 时复制
- macOS `.app` 形态下，`Contents/Resources/config/config.json` 是只读的包内静态配置，并且每次启动均从此处读取；普通目录交付形态读取应用同级 `config/config.json`。服务不会写回任一主应用配置文件，用户主动设置的服务地址仅保存到共享 SQLite
- `plugins/browser` 是浏览器插件二进制，收口了 Playwright、CDP 实例管理和 Chrome Cookie 导出能力
- `plugins/browser name` 固定返回 `{"key":"browser","name":"浏览器"}`
- `plugins/browser param` 固定返回 `["cookie_path"]`
- `plugins/browser command` 会返回插件支持的完整命令集合，便于上层统一探测能力
- `plugins/browser create --agentId ... --chatId ...` 会自动创建或复用实例，并固定使用 `Agent@Chat` 作为 Playwright 会话名
- `integration plugins exec --key browser --command 'instance init' --agentId ... --chatId ...` 可直接通过 integration 主二进制转发任意插件命令
- `plugins/browser start` / `plugins/browser stop` 会关闭 `browser_instance.json` 中记录的全部 CDP 服务，并清理当前 `agent-dir` 下所有 `chrome_${port}` 结构的受管实例目录
- 当这些命令由 `integration` 触发时，会自动携带 `--connect-bin`，因此 Browser 会回到当前 `integration` 的 `plugins/` 目录清理 `browser.pid`、`browser_instance.json` 以及其中记录的 `obscura` / monitor 子进程
- `plugins/browser daemon start|stop|serve` 可单独调试底层 Playwright daemon
- `plugins/browser --browser-timeout ...` 可为单次浏览器命令设置总超时，默认 `120s`
- `plugins/browser` 的 `eval` 同时兼容 `eval '<js>'` 与 `eval --code '<js>'` 两种写法，便于兼容历史上层调用
- `plugins/browser` 的导航类命令会自动读取并注入当前机器 Chrome Cookie，不需要再手工拼 Cookie 参数
- `plugins/browser` 代理的 Playwright / CDP 命令默认会统一使用标准 Chrome UA；在 `attach/create` 受管 CDP 场景下，也会实际覆盖到已连接页面和后续新页面，避免暴露 Linux headless UA
- `plugins/browser` 启动后会从同级目录读取 `plugins/playwright/driver` 与 `plugins/obscura/release/...`
- `browser.log`、`browser.pid`、`browser_instance.json` 也会写在 `plugins/` 目录，与 `browser` 二进制同级；`.browser_playwright/` 作为状态目录保留在同级目录下
- `browser.log` 采用 JSON 行日志，除了插件 `start/stop` 生命周期外，还会记录每一次底层 Playwright 命令执行
- Browser 自动注入 Chrome Cookie 时，会把本次实际注入的 `cookies` 数组、`cookieCount`、目标 host 一并写入 `browser.log`
- 无论通过 `integration plugins start --name browser`、顶层 browser 代理命令还是 browser 内部自动拉起 daemon，Browser 运行态都会优先统一写入当前 `integration` 应用启动目录下的 `plugins/`
- 统一浏览器会在受管 `Agent@Chat` 会话访问时刷新活跃时间；后台默认每分钟按 `browser_instance.json` 里的 `lastActiveAt` 检查一次，并自动释放空闲超过 `--browser_expired` 分钟的实例，默认 10 分钟
- 如需显式覆盖自动释放阈值，可在 `plugins/browser create` 或 `plugins/browser instance create` 上指定 `--browser_expired`

## Agent 元数据中的 `plugins`

- `integration` 在转发 `/v1/chat/completions` 时，会把 Agent 元数据里的 `plugins` 一并注入到请求 `metadata`
- `integration` 的 `cli/get` 与 `cli/pub` 也会带上同一份 Agent 元数据，因此 `plugins` 规则与 HTTP 转发保持一致
- `plugins` 保存的是插件 `key`，不是展示名
- 只有同时满足“已配置且已启动”的插件才会写入该字段
- “已配置”来自 `meta-list` / `ListMetaConfig(false)` 返回的插件配置视图
- “已启动”默认通过插件运行目录下的 `<plugin-key>.pid` 判断；为兼容旧版 `browser` 运行态，`integration` 仍额外兼容 `.browser_playwright/browser_playwright.pid`，只有这些运行态 PID 文件存在且对应进程仍存活时，才会计入 `plugins`
- 如果当前没有任何同时满足“已配置且已启动”的插件，则请求里的 Agent 元数据不会包含 `plugins`
- `meta-list` 本身仍然是“已配置插件”视图，不能直接当作“已启动插件”判断结果使用

## `/v1/chat/completions` Metadata 收口

- `integration` 收口后的 `/v1/chat/completions` 会把请求体中的 `metadata` 与共享 Agent 元数据合并后一起转发到上游
- 发往上游 `/cli/get` 的心跳请求统一为 `{ "messages": [{"role":"user","content":""}], "metadata": ... }`
- 这条链路不再依赖 URL Query 传递业务开关
- 如果请求体中原本已经传了同名 `metadata` 字段，则默认保留请求体传入值；但 `lastResponse`、`sandbox_path` 等运行时收口字段仍会由 integration 按当前会话重新计算后覆盖
- 当居中对话请求或 Integration 自动任务的 `model` 命中 `token_store` 中保存的模型配置时，还会把当前模型下已配置且非空的 `__url`、`__model`、`__model_fast`、`__model_thinking`、`__model_multi_input`、`__model_multi_output` 一并补充到转发 `metadata`
- 这些 `__*` 字段只读取当前请求 `model` 命中的那一条配置；未配置或为空字符串的字段不会出现在转发 `metadata` 中
- 如果某个 Agent 工作目录下的 `config.json.media` 非空，则会把同一份对象补充到 `metadata.agents[].media`
- 如果某个 Agent 工作目录下存在 `Knowledge.md`，则在真正发送 `/v1/chat/completions`、`/cli/get` 或 integration 内部 cron 请求前，会把该文件内容实时补充到对应的 `metadata.agents[].knowledge`
- 如果找不到 `Knowledge.md`，则会继续回退读取同级的 `knowledge.md`
- `Knowledge.md` / `knowledge.md` 只会按 Agent 自己的工作目录逐个读取，不会跨 Agent 复用
- `media` 是 Agent 维度的 JSON 对象；当前 Site 侧会按 `模型服务商名 -> 多组参数` 的结构写入，例如 `"media":{"gemini":{"aspectRatio":"16:9","imageSize":"2K"}}`
- 如果请求体 `metadata` 中显式传入 `knowledge_commit`，则会按 `metadata.agentId` 维度把最新提交值写回共享 sqlite 的 `knowledge_runtime.knowledge_commit`
- 如果请求体 `metadata` 中显式传入 `knowledge_commit: true`，则在对应 SSE 响应完整结束后，会把当前时间同时写回该 Agent 的知识库最后更新时间和知识库更新申请锁时间
- 如果当前会话已经存在 SSE 响应日志，则会额外补充 `metadata.lastResponse`
- `/v1/chat/completions` 会按当前请求里的 `metadata.chat` 查询该会话最近一次 SSE 响应时间，并写成 Unix 毫秒时间戳
- `/cli/get` 当前没有显式 `chat` 字段，因此会从本地 `chat_log` 中取最近一次活跃的 `page_session` 会话，作为“当前 Chat”去查询最近一次 SSE 响应时间
- integration 内部 cron 执行请求也会按自身 `chatId` 补充同样的 `metadata.lastResponse`
- 在真正发送 `/v1/chat/completions`、`/cli/get`，以及 integration 内部 `memo`、`email`、`feishu` 等最终转发到上游 `/v1/chat/completions` 的请求前，还会按最终生效的 `chatId` 重新计算顶层 `metadata.sandbox_path`
- `sandbox_path` 与 `knowledge` 同层，只表示“当前会话可访问的目录白名单路径”；不会挂到 `metadata.agent`、`metadata.agents[]` 或其他 Agent 维度字段下
- 只有当前会话沙盒模式为 `filepick` 或 `filepick_net`，且共享 sqlite 中该 `chatId` 的 `allowed_dir` 在 `trim` 后非空时，才会补充 `metadata.sandbox_path`
- 当当前会话为 `net`、`off`、无沙盒记录，或 `allowed_dir` 为空字符串时，最终报文不会携带 `metadata.sandbox_path`；如果外部请求体里手工传了旧值，也会在转发前被 integration 删除或覆盖
- 发往上游的最终报文会统一收口为：
- `/v1/chat/completions`：`{ "messages": [...], "stream": ..., "metadata": ..., "model": ... }`
- `/cli/get`：`{ "messages": [{"role":"user","content":""}], "metadata": ... }`
- integration 内部 cron 执行请求：`{ "messages": [...], "stream": true, "metadata": ..., "model": ... }`
- `thinking`、`site`、`router_disable` 只会保留在 `metadata` 内，不再继续向上游发送旧的顶层布尔字段；旧 `html` 入参会兼容归一到 `metadata.site`
- 转发时如果请求体里自带 `metadata.agent`，integration 也会在发往上游前删掉，只保留 `metadata.agentId` 与 `metadata.agents[]`
- `media` 不跟随 Agent metadata cache；每次真正发送 `/v1/chat/completions`、`/cli/get` 或 integration 内部 cron 请求前，都会重新读取对应 Agent 最新的 `config.json`

### `media` 字段说明

- `POST /api/config?agentId=xxx` 可以直接持久化 Agent 级别的 `media`
- 当前前端会把 `media` 组织为 `模型服务商名 -> 多组参数`，用于描述多模态输出参数
- 当前前端在通过 `POST /api/edit?agentId=xxx&path=config.json` 回写完整 `config.json` 时，请求体也会兼容额外的 `media` 字段，方便与 `/api/config` 使用同一份结构
- 典型 `config.json` 片段如下：

```json
{
  "media": {
    "gemini": {
      "aspectRatio": "16:9",
      "imageSize": "2K"
    }
  }
}
```

例如：

```bash
curl 'http://127.0.0.1:8080/v1/chat/completions' \
  -H 'Content-Type: application/json' \
  -d '{"model":"gpt-4","messages":[{"role":"user","content":"hi"}],"stream":true,"metadata":{"hello":"world","extract":"true"}}'
```

也可以通过 HTTP 触发延迟自关闭：

```bash
curl -X POST 'http://127.0.0.1:8080/api/shutdown'
```

`integration` 实际转发到：

```text
https://www.deepright.cn/v1/chat/completions
```

并把请求体中的 `metadata` 追加成类似：

```json
{
  "hello": "world",
  "extract": "true",
  "__url": "https://provider.example/v1",
  "__model_fast": "deepseek-fast",
  "__model_multi_input": "deepseek-vision"
}
```

- 上例中的 `__url`、`__model_fast`、`__model_multi_input` 仅用于说明当前模型配置命中后的自动补充效果；如果当前模型未配置这些字段，则不会追加

## `/api/plugins/meta`

- `integration` 对外提供 `GET /api/plugins/meta`
- 该接口复用共享的插件元数据实现，每次请求都会实时读取插件目录，不走旧缓存
- 当前只会把以下文件视为插件候选：
  - 无后缀且可执行的程序
  - 后缀为 `.py`、`.js`、`.go` 的脚本文件
- 会跳过目录、隐藏文件以及其他不符合条件的文件
- 如果某个候选文件读取信息或执行 `name` / `param` / `scope` / `command` / `help` 失败，接口会跳过该文件并输出日志，不会因为单个坏文件中断返回
- 每个插件会并发读取 `name`、`param`、`scope`、`command`、`help`
- 返回中的每个插件对象包含：
  - `key`
  - `name`
  - `param`
  - `scope`
  - `meta`
  - `router_disable`
- `param` 使用对象数组格式，例如 `[{"appId":""},{"appSecret":""}]`
- `param` 中每一项的 key 是参数名，value 是占位提示；插件未提供提示时返回空字符串
- `scope` 表示该插件支持哪些容器配置项，可选值为：
  - `reuse`
  - `agent`
  - `provider`
  - `thinking`
  - `swarm`

## `/api/plugins/exec`

- `integration` 对外提供 `GET /api/plugins/exec?key=x&command=y&param1=value1&param2=value2...`
- `key` 为插件主键，`command` 为插件命令文本，支持多级子命令，例如 `instance init`
- 其余 query 参数会被统一转换为 `--param value` 的 CLI 参数后透传给插件
- 如果某个 query 参数值为空，则只透传对应的 `--param`
- `command` 中的空格需要按 URL 规则转义，例如 `instance%20init`
- 如果请求没有显式传 `connect-bin`，integration 会自动补齐当前 integration 主二进制路径
- 返回值中的 `data.command` 为实际执行的参数数组，`data.output` 为插件输出解析结果

例如：

```bash
curl 'http://127.0.0.1:8080/api/plugins/exec?key=browser&command=instance%20init&agentId=A&chatId=chat-001'
```

对应 CLI：

```bash
./integration plugins exec --key browser --command 'instance init' --agentId A --chatId chat-001
```
- 如果插件未实现 `scope` 命令，则默认返回 `["reuse","agent","provider","thinking","swarm"]`

## 文件最后更新时间收口

- HTTP 提供 `GET /file/lastUpdate?file=...&agentId=...`
- CLI 提供 `./integration file-last-update --file ... [--agent/--agentId ...]`
- 返回值是目标文件距离“现在”的毫秒数，纯文本输出
- 当 `file` 是绝对路径时，会直接按绝对路径解析，并兼容大小写不一致
- 当 `file` 是相对路径时，会按指定 Agent 的 workspace 解析，因此必须传 `agentId` 或 `agent`
- 不支持 `~` 路径
- 文件和目录都支持

例如：

```bash
curl 'http://127.0.0.1:8080/file/lastUpdate?agentId=A&file=USER.md'
./integration file-last-update --agent A --file USER.md
./integration file-last-update --file /abs/path/to/USER.md
```

## Agent 备份清理收口

- CLI 提供 `./integration backup-clean [--agent-dir ...] [--archive-after 24h] [--delete-after 72h]`
- 命令会扫描每个 Agent workspace 根目录下与 `USER/SOUL` 相关的备份文件
- 文件名中带 `bak` 或明显时间戳，且最后更新时间超过 `--archive-after` 时，会移动到对应 workspace 下的 `bak/`
- `bak/` 不存在时会自动创建
- `bak/` 中已存在同名文件时，会自动追加递增后缀，避免覆盖旧文件
- `bak/` 目录中的文件如果最后更新时间超过 `--delete-after`，会被直接删除
- 当前生效中的 `USER.md`、`SOUL.md` 不会被误处理；`USER_GUIDE.md` 这类普通文档也不会命中
- 默认阈值分别为 `24h` 和 `72h`
- Agent 根目录解析继续复用 integration 现有优先级：`--agent-dir` > 主应用 `config/config.json` > `AGENT_DIR` > 默认目录
- 该命令属于轻量本地 CLI，不依赖插件运行时初始化，可单独执行

例如：

```bash
./integration backup-clean
./integration backup-clean --agent-dir ./agent
./integration backup-clean --archive-after 24h --delete-after 72h
```

## Agent 元数据中的 `skills`

- `integration` 会在同一份 Agent 元数据里输出每个 Agent 的 `skills`
- `/v1/chat/completions`、`cli/get`、`cli/pub` 以及 integration 内部 cron 执行链路，都会复用同一份 `skills` 输出
- `skills` 字段会在每次请求时实时遍历 Agent 的 `skills` 目录及其子孙目录
- 即使 `integration` 启动时配置了较长的 `--agent-cache`，修改 `SKILL.md` 后，下一次 metadata 输出也会立即反映最新内容
- `--agent-cache` 仍然保留，但主要作用于设备信息、knowledge、plugins 等其他共享字段，不再缓存 `skills` 本身
- 上述实时语义不包含 `@` 菜单 API：`/api/skills` 的 Agent/Skill 基础快照由 `config/config.json.at` 控制缓存；每个 `chatId` 的禁用状态会在首次读取时筛选，并在 `/api/skill_state` 成功切换后立即更新其缓存结果与有效期。
- `skills[].compatibility` 同时兼容 YAML 字符串和字符串列表两种声明；对外输出时始终规范化为字符串，列表项之间使用 `; ` 连接

## Agent 元数据中的 `config.json` 字段

- `integration` 会在同一份 Agent 元数据里实时输出每个 Agent 的 `description`、`provider`、`thinking`、`router_disable`
- `GET /api/swarm_agent` 会从 `@` 菜单缓存快照过滤出 `router_disable=false` 的 Agent，供 Site 的 `@ Agent` 菜单直接复用
- `/v1/chat/completions`、`cli/get`、`cli/pub` 以及 integration 内部 cron 执行链路，都会复用同一份输出
- 这些字段来自对应 Agent 工作目录下的 `config.json`
- 即使 `integration` 启动时配置了较长的 `--agent-cache`，修改 `config.json` 后，下一次 metadata 输出也会立即反映最新内容

## Agent 元数据中的 `version` 与 `sandbox`

- `integration` 会在同一份 Agent 元数据里输出每个 Agent 的 `version`
- `version` 来自 `--agent-dir/<agentId>/config.json` 中的 `version`
- `version` 只在当前 Agent metadata 缓存周期首次扫描时读取一次；缓存未失效前不会因为 `--agent-dir/<agentId>/config.json` 中的 `version` 变化而立刻刷新
- `version/provider` 不会持久化到 sqlite；`version` 只使用当前 `integration` 进程内的 Agent metadata 内存缓存
- 新建 Agent 与自动补齐出来的 `DEF_AGENT` 默认都会生成空的 `config.json`；如需 `version`、`provider`、`router_disable` 等字段，需要后续显式写入
- `/v1/chat/completions`、`/cli/get` 与 integration 内部 cron 都通过 `metadata.agents[]` 暴露当前 Agent 的 `version`
- `sandbox` 不读 `config.json`；会按当前 `chatId` 实时读取共享 sqlite 的 `cli_sandbox_state`
- 当请求包含有效的 `chatId` 时，对应 `metadata.agent.sandbox` 与当前 Agent 的 `metadata.agents[]` 都会带上实时 `sandbox`
- `agentId` 不参与沙盒状态命中，仅用于定位当前 Agent metadata 与运行日志
- 如果当前请求没有有效 `chatId`，或该会话从未写入沙盒状态，则 `sandbox` 输出空字符串
- `metadata.agent.sandbox` 与 `metadata.agents[].sandbox` 继续只表达沙盒模式，如 `filepick`、`filepick_net`、`net`
- 顶层 `metadata.sandbox_path` 则单独表达当前会话的目录白名单路径；同一 `chatId` 下即使切换不同 `agentId`，只要会话 `allowed_dir` 未变化，最终 `sandbox_path` 也保持一致

## Agent 元数据中的 `git`

- `integration` 会在同一份 Agent 元数据里输出 `git`
- `/v1/chat/completions`、`cli/get`、`cli/pub` 以及 integration 内部 cron 执行链路，都会复用同一份 `git` 输出
- `git` 字段会在每次 metadata 输出前实时重新探测当前机器上的 git 安装路径
- 即使 `integration` 启动时配置了较长的 `--agent-cache`，git 路径变化后，下一次 metadata 输出也会立即反映最新结果
- 如果当前机器未安装 git，则该字段为空字符串

## Agent 元数据中的 `provider`

- `integration` 会在同一份 Agent 元数据里输出每个 Agent 的 `provider`
- `/v1/chat/completions`、`cli/get`、`cli/pub` 以及 integration 内部 cron 执行链路，都会复用同一份 `provider` 输出
- `provider` 字段来自对应 Agent 工作目录下的 `config.json.provider`
- 如果 `config.json` 不存在，或未声明 `provider`，则该字段为空字符串

## `/api/swarm_agent`

```bash
curl http://127.0.0.1:8080/api/swarm_agent
```

成功时返回：

```json
["DEF_AGENT", "planner"]
```

说明：

- `/api/swarm_agent` 仅支持 `GET`；其他方法会返回 `405 Method Not Allowed`
- 接口从 `config/config.json.at` 管理的缓存快照读取 Agent 数据，只返回其中 `router_disable=false` 的 Agent ID
- 传入查询参数 `agentId=当前AgentId` 时，返回结果会额外过滤掉当前 Agent 自身
- 返回结果按 Agent 元数据扫描顺序输出
- 如果当前没有任何 Agent 开启 SWARM，则返回空数组 `[]`
- Site 居中会话输入框在当前会话开启 `SWARM` 时，会直接复用这个接口填充 `@ Agent` 菜单

## Install App 接口

```bash
curl http://127.0.0.1:8080/install_app
```

说明：

- `GET /install_app` 返回当前机器待安装应用的 JSON 字符串数组
- `GET /install_app?details=1` 返回 `apps`、`interval`、`content` 三个字段，供 Site 按配置周期提示安装；详情响应不缓存，扫描时会重新判断安装状态
- 当前已收口的检测项为 `git` 和 `python3`
- 主应用 `config/config.json` 可配置 `install_app`，并按当前操作系统读取 `linux`、`wsl`、`mac` 对应数组
- Linux 读取 `install_app.linux`，macOS 读取 `install_app.mac`，Windows/WSL 读取 `install_app.wsl`
- WSL 仅以 WSL 进程可直接执行的命令判断安装状态，不会把 Windows 宿主机 `.exe` 或 `/mnt/c` 中的软件计为已安装
- `install_app.interval` 是正整数分钟，缺失或无效时为 `60`；`install_app.content` 是会话请求模板，Site 会替换其中的 `$namelist`
- `install_app` 中的每个元素都表示一个本地应用名；接口会按当前操作系统检查是否已安装，已安装项不会出现在返回列表中
- `install_app` 唯一从主应用活动 `config/config.json` 读取；macOS、Linux 和 Windows／WSL 均不支持 `--install_app`，服务启动或重启也不会写入、覆盖该对象
- 接口会把自动探测结果与 `config/config.json` 当前系统对应配置做去重合并，并对安装状态缓存 5 分钟
- `config/config.json` 示例：

```json
{
  "install_app": {
    "interval": 60,
    "content": "请安装 $namelist",
    "linux": ["node", "python"],
    "wsl": ["node", "python", "docker"],
    "mac": ["node", "python", "xcode-select"]
  }
}
```

- 如果 `git` 和 `python3` 都未安装，则返回：

```json
["git", "python3"]
```

- 如果未检测到任何已支持应用，则返回空数组 `[]`

## Agent 元数据中的 `knowledge`

- `integration` 会在同一份 Agent 元数据里按需补充 `knowledge`
- 该字段与 `plugins` 一样属于可选字段，不满足条件时不会输出空对象
- 一旦出现，会在以下链路中保持一致：
  - `/v1/chat/completions`
  - `cli/get`
  - `cli/pub`
  - integration 内部发起的 cron 执行请求
- `knowledge` 结构如下：

```json
{
  "knowledge": {
    "path": "/abs/path/knowledge",
    "lastUpdate": 0
  }
}
```

- `path`
  - 未指定 Agent 时固定为 `--agent-dir/knowledge` 绝对路径
  - 指定 `metadata.agentId` 时固定为 `--agent-dir/knowledge/<agentId>` 绝对路径
- `lastUpdate`
  - 来自应用启动目录下共享 `data` sqlite 的 `knowledge_runtime.last_update`
  - 未初始化更新时间时为 `0`
- `knowledgeCommit`
  - 来自共享 sqlite 的 `knowledge_runtime.knowledge_commit`
  - 与 `lastUpdate` 一样按 `agent_id` 独立保存
- 转发 `/v1/chat/completions` 前还会额外检查 `knowledge.lastUpdate`
  - 如果 `lastUpdate` 距离当前请求时间未超过 `--knowledge_update_interval`（默认 `7200000` 毫秒，即 2 小时），则转发前删除 `knowledge.lastUpdate`
  - 如果已超过该时间，则继续检查共享 sqlite 中最近一次知识库更新申请时间
  - 如果该申请时间距离当前请求未超过 `--knowledge_update_lock`（默认 `1800000` 毫秒，即 30 分钟），同样删除 `knowledge.lastUpdate`
  - 只有知识库已过期且锁窗口也已过期时，才保留 `lastUpdate` 原样转发，并把当前请求时间写入共享 sqlite
- 如果请求体 `metadata` 中显式传入 `knowledge_commit: true`，则这次请求转发时会强制保留 `knowledge.lastUpdate`，不再检查 `knowledge_update_interval` 和 `knowledge_update_lock`
- 若 `--agent-dir/knowledge` 目录不存在，则 metadata 中不会包含该字段
- `integration` 不在入口层单独维护 knowledge 逻辑，而是直接复用共享的 Agent 元数据内核输出

## 统一日志

- `integration` 已收口：
  - `/v1/chat/completions` 请求日志
  - `/v1/chat/completions` SSE 响应日志
  - `cli/get` 日志
  - `cli/pub` 日志
- 当前会话消息主链路继续写入共享 sqlite 的 `chat_log`
- `chat_log` 字段为：
  - `agent_id`
  - `chat_id`
  - `chat_type`
  - `role`
  - `response_type`
  - `content`
  - `created_at`
- `chat_log` 索引为：
  - `agent_id + chat_id`
  - `agent_id + chat_id + created_at`
- 统一日志表为当前应用目录 `data` SQLite 中的 `agent_message_log`
- 表字段：
  - `agent_id`
  - `chat_id`
  - `content`
  - `log_type`
  - `created_at`
- 索引为 `agent_id + chat_id + log_type + created_at`
- 另外还新增了 `chat_id + log_type + created_at` 索引，用于加速按会话查询最近一次 SSE 响应时间，也就是 `metadata.lastResponse` 的查找路径
- `log_type` 固定取值：
  - `0`：`/v1/chat/completions` 请求
  - `1`：`/v1/chat/completions` SSE 响应分段
  - `2`：`cli/get`
  - `3`：`cli/pub`
- `cli/get` 只有在服务端返回可执行任务时才记录日志；当响应 `content` 为 `null` 或空字符串时不记录
- `cli/pub` 统一日志中的 `content` 保存的是 `GZIP+Base64` 之前的原始执行结果，便于直接恢复与导出查看
- `/api/restore` 现在会额外合并返回同一 `agentId + chat` 下的 `cli/get` 与 `cli/pub` 记录，并继续保持统一 `data[]` 时间线输出
- `cli/get.subOps.echo=false` 只是恢复态页面不显示该任务的元数据；Integration 仍照常调度任务、记录 `cli/get` / `cli/pub` 并处理结果。任务与结果保留 `chatId`、`tid`，供页面按 `chatId + tid` 关联
- 合并返回的 CLI 记录会保留原始 `content`，不在 restore 链路中提前裁剪成摘要，便于 site 直接恢复右侧 `CMD` 子任务历史
- 合并排序固定为先按 `createdAt` 升序，再按 `id` 升序，保证前端可以按单一时间线消费消息与 CLI 事件
- `chat_log` 与 `agent_message_log` 都增加了统一的 30 天保留策略
- `integration` 与 `proxy` 在启动完成数据库初始化后，都会使用独立 sqlite 连接异步执行一次过期清理
- 清理条件固定为 `created_at < 当前时间 - 30天`，超过窗口的数据会被物理删除
- 该清理不会复用首屏主链路的共享 sqlite 连接，避免启动阶段阻塞页面初始化与主查询请求
- `GET /api/log_cleanup_status` 可返回本次启动阶段日志清理状态，包括是否已检查、是否仍在清理、cutoff 与实际删除条数

### `http.debug` 明细日志

- 主应用 `config/config.json` 可通过 `http.debug=true` 开启 `cli/get` / `cli/pub` 的详细日志，默认关闭
- 该日志写入 `integration.log` / 标准日志，不额外写入统一 SQLite 日志表
- 开启后会记录：
  - `cli/get` 请求远程主机超时时间，并附带本次耗时和当前 HTTP 超时配置
  - `cli/get` 返回待执行任务时的原始报文和时间
  - `cli/pub` 回传执行结果时的状态、原始结果和时间

## 最近轮次日志导出

- `integration` 提供 `GET /log_round?agentId=xxx&chatId=yyy&round=zzz`
- 同时提供 `GET /log_skill?agentId=xxx&chatId=yyy&round=zzz&start=aaa&close=bbb`
- 以及 `GET /log_skill_status?agentId=xxx&chatId=yyy&round=1`
- 也支持 CLI：

```bash
./integration log-round --agent A --chat chat-001 --round 3
```

- `round` 以 `/v1/chat/completions` 请求为轮次边界
- `round=1` 表示最后一轮
- `round=3` 表示从倒数第三轮开始导出到当前最新日志
- 导出数据包含：
  - 会话请求
  - 所有 SSE 响应
  - `cli/get`
  - `cli/pub`
- 多段 SSE 响应会在导出时合并为一条 Markdown 表格记录
- 导出文件会写入对应 Agent 工作目录下的 `tmp/`，并返回绝对路径
- `/log_skill` 返回导出文件绝对路径与 `sizeK`
- `/log_skill_status` 会检查当前会话最近一轮完整 SSE 响应里的 `cli/get` 次数
- 默认阈值来自主应用 `config/config.json.skill_extract`；未配置时默认值为 `10`
- 如果显式传入 `round`，会把它当作本次检查使用的阈值覆盖默认值
- 导出 Markdown 时，内容列会输出可读结果而不是原始报文：
  - `请求`：优先提取 `/v1/chat/completions` 请求里的 `messages[].content`，兼容单条 `message`
  - `响应`：提取并合并 SSE `delta.content`
  - `工具请求（cli/get）`：从 `cli/get` 返回任务的 `content` JSON 中提取 `cmd`
  - `工具响应（cli/pub）`：提取 `messages[].content`，历史原始执行结果日志则直接输出原文

## Knowledge CLI 收口

按 `integration` 的二进制和 CLI 收口原则，Knowledge 的更新时间写入命令也可以直接从 `integration` 调用：

```bash
./integration knowledge update-time --timestamp 1715337600000 --agentId demo-agent
./integration knowledge update-time --timestamp 1715337600000 --agent-id demo-agent
```

说明：

- 该命令会复用共享 `knowledge` 模块能力，不在 `integration` 内重复实现表结构与状态逻辑
- `update-time` 现在要求同时传 `--timestamp` 和 `--agentId`
- 默认写入当前应用启动目录对应的共享 sqlite：`<app-dir>/data`
- `lastUpdate` 统一使用 Unix 毫秒时间戳
- 成功后会输出当前 Knowledge 状态 JSON，其中包含：
  - `path`
  - `lastUpdate`
- 这也意味着通过 `integration` 更新后的 `lastUpdate`，会被同一启动目录下的 metadata 复用到：
  - `/v1/chat/completions`
  - `cli/get`
  - `cli/pub`
  - cron 执行链路

## 生命周期日志

- `integration start`、`stop`、`restart` 的关键行为都会追加写入 `integration.log`
- 如果后台 `start` 失败，例如端口已被占用、监听失败或其他启动前异常，失败原因会同时出现在：
  - 当前命令的控制台 stderr
  - `integration.log` 中的 `[integration lifecycle] start failed: ...`
- `start` 在等待就绪期间如果子进程提前退出，也会优先透传子进程上报的失败原因，而不是只给出笼统超时
- `stop` 在目标进程已经不存在时仍会按成功处理；如果插件 PID 已缺失、插件进程已退出，生命周期日志会记录 `plugin stop skipped` 或清理陈旧 PID，而不会把整个停止流程判为失败

### 静态 `config/config.json` 与运行状态

- `config/config.json` 是发布包提供的静态默认配置。HTTP 服务启动不会写回 `app`、`app-dir`、`resources-dir`、`db`、PID、日志、端口、超时、缓存、重试或设备等派生值。
- 该文件也是启动必需资源：必须存在、为可读普通文件且包含合法 JSON；Integration 不会创建、复制或从运行目录、当前目录或 Agent 工作目录回退寻找配置。
- 本地 HTTP 端口的优先级为：显式 `--port`、静态 `config/config.json` 的 `port`、默认 `8080`；端口必须介于 `1` 与 `65535` 之间。
- `knowledge` 元数据继续基于 `agent-dir` 和共享 SQLite 解析；知识库目录固定取 `--agent-dir/knowledge`，共享 SQLite 默认取 `<app-dir>/data`。

### `page` 特殊 SSE 页面

`config/config.json` 可声明以下页面协议：

```json
{
  "page": {
    "new_tab": 931,
    "iframe": 932
  }
}
```

- `new_tab` 与 `iframe` 均为正整数 SSE 业务码。`GET /api/runtime_config` 会在受控的 `config` 对象中原样透传完整 `page` 对象，并透传 `chat` 对象供 Site 读取 `chat.wait` 发送前等待时长（毫秒）；该接口不会返回模型密钥或其他未列入白名单的配置。
- `POST /api/browser/open` 仅接受本机 `localhost`、`127.0.0.1` 或 `::1` 的请求。请求体为 `{"url":"https://..."}`，且 URL 必须是带 host 的 `http` 或 `https` 地址。
- 命中 `new_tab` 时，验证通过后 Integration 使用操作系统默认浏览器打开该地址；非 POST、远程访问、非法 JSON 或非 HTTP(S) 地址均会被拒绝；打开失败只返回接口错误，不影响已在 Site 中展示的 SSE 内容。命中 `iframe` 时由 Site 直接在页内展示 URL，不调用该接口。

- 设置页模型配置测试也会识别该协议：Integration 仅把验证通过的匹配特殊包转给 Site，Site 在测试结果区只显示其中的 `message`，不添加“配置错误：”前缀，并按相同规则打开浏览器或覆盖设置页的 iframe。
- `/cli/get` 的 HTTP 状态码或 JSON 业务 `code` 若等于已配置的 `new_tab` 或 `iframe`，会按成功、无任务的心跳处理；不会累积 heartbeat 失败次数，也不会触发远程服务报警。

### macOS `.app` 配置与代码签名保护

macOS `.app` 的 `Contents/Resources/config/config.json` 是签名保护的静态配置，每次启动、重启和 `GET /api/runtime_config` 都从这里读取，绝不可在安装后修改。运行目录不再创建或读取 `config/config.json`；旧版本遗留的同名文件会被忽略，因此升级发布包后的新配置字段能立即生效。

只有用户主动修改的服务地址会持久化到：

```text
~/Library/Containers/cn.deepright.integration/Data/Library/Application Support/deepright/data
```

该 SQLite 数据库中的 `integration_persistent_settings` 表保存 `host` 覆盖项。地址优先级为：显式 `--host` > SQLite `host` > 静态 `config.json.host` > `https://www.deepright.cn`。重置服务地址会删除 SQLite 覆盖项并恢复静态配置地址。

直接运行的 macOS 命令行二进制、WSL 和 Linux 同样从可执行文件同级 `config/config.json` 读取静态默认值；服务启动不写回该文件，用户服务地址存放在共享 SQLite。Agent 工作目录中的 `config.json` 不参与上述规则。

## CLI 示例

Integration 的 CLI 既可以启动统一 HTTP 服务，也支持通过 `cron` 子命令直接创建和查询备忘录（定时任务）数据。

## 统一 metadata

`integration` 会统一复用 `agentcore` 输出 Agent 元数据，不在入口层重复实现字段拼装逻辑。

当前以下链路都会使用同一份 metadata：

- `/v1/chat/completions`
- `cli/get`
- `cli/pub`
- integration 内部发起的 cron 执行请求

其中：

- `plugins` 与 `knowledge` 仍按共享元数据统一输出
- `agents[].skills` 会在每次请求时实时刷新
- `/v1/chat/completions`、`/cli/get` 与 integration 内部 cron 请求发送前，会再按每个 Agent 工作目录实时读取 `Knowledge.md`；若不存在则回退到 `knowledge.md`，并补充到对应的 `agents[].knowledge`
- `/v1/chat/completions`、`/cli/get` 与 integration 内部 cron 请求发送前，还会按当前会话补充 `lastResponse`
- 该字段表示当前 Chat 最近一次收到 SSE 响应的时间，格式为 Unix 毫秒时间戳

如果当前应用启动目录下已存在 `knowledge` 目录，则上述链路中的 metadata 会额外包含：

```json
{
  "knowledge": {
    "path": "/app/knowledge",
    "lastUpdate": 0
  }
}
```

说明：

- `path` 为 `--agent-dir/knowledge` 的绝对路径
- `lastUpdate` 来自 `<app-dir>/data` 中的 `knowledge_runtime.last_update`
- 若知识库尚未初始化，则 metadata 中不会出现 `knowledge`

## `/mapping` 静态映射

`integration` 新增了 `GET /mapping/$agentId/*` 静态资源映射，用来直接暴露每个 Agent 目录下的 `app/` 内容。

目录关系示例：

```text
runtime/
├── agent/
│   ├── agent-a/
│   │   └── app/
│   └── agent-b/
│       └── app/
└── knowledge/
```

访问规则：

- `GET /mapping/<agentId>/`
  - 直接映射到 `<agent-dir>/<agentId>/app/`
- `GET /mapping/<agentId>/<相对路径>`
  - 直接返回对应静态文件内容
- 与 nginx 静态目录映射一致，适合托管静态生成的 HTML、JS、CSS 与图片资源

约束：

- 只支持 `GET` / `HEAD`
- 路径必须包含 `agentId`
- 根目录固定解析为 `filepath.Join(--agent-dir, agentId, "app")`
- 路径不能跳出 `app` 根目录；如 `..` 会返回 `400`
- `app` 目录不存在时返回 `404`，后续补齐目录与文件后可直接访问，无需重启服务

示例：

```bash
curl http://127.0.0.1:8080/mapping/agent-a/
curl http://127.0.0.1:8080/mapping/agent-a/index.html
curl http://127.0.0.1:8080/mapping/agent-a/assets/main.js
```

## `/knowledge` 静态映射

`integration` 也直接收口了 Knowledge 的静态访问入口：

- `GET /knowledge`
  - 返回当前 `--agent-dir/knowledge/` 根目录的树形结构
- `GET /knowledge/<相对路径>`
  - 访问目录时返回该目录的树形结构
  - 访问文件时直接返回文件原始内容

约束：

- 只支持 `GET`
- 根目录固定解析为 `--agent-dir/knowledge`
- 路径不能跳出 `knowledge` 根目录；如 `..` 会返回 `400`
- `knowledge` 目录不存在时返回 `404`

示例：

```bash
curl http://127.0.0.1:8080/knowledge
curl http://127.0.0.1:8080/knowledge/README.md
curl http://127.0.0.1:8080/knowledge/docs/guide.txt
```

## `/knowledge_path`

`integration` 也直接收口了 Knowledge 的真实路径接口：

- `GET /knowledge_path`
  - 未传 `agentId` 时，返回当前 `--agent-dir/knowledge` 根目录的真实文件系统绝对路径
  - 传 `agentId` 时，返回 `--agent-dir/knowledge/<agentId>` 的真实文件系统绝对路径

约束：

- 只支持 `GET`
- 根目录固定解析为 `--agent-dir/knowledge`
- `agentId` 非空时会继续拼接为 `--agent-dir/knowledge/<agentId>`
- `knowledge` 目录不存在时返回 `404`
- 如果该路径存在但不是目录，返回 `500`

示例：

```bash
curl http://127.0.0.1:8080/knowledge_path
curl 'http://127.0.0.1:8080/knowledge_path?agentId=agent-a'
```

## `/knowledge_lastUpdate`

`integration` 也直接收口了 Knowledge 的最后更新时间接口：

- `GET /knowledge_lastUpdate`
  - 返回当前知识库最后更新时间
  - 输出格式为 `yyyy-MM-dd HH:mm`
  - 传 `agentId` 时返回对应 Agent 的知识库最后更新时间
- `./integration knowledge last-update`
  - 返回与 HTTP 接口相同格式的知识库最后更新时间

说明：

- 底层数据来自 `<app-dir>/data` 中按 `agent_id` 保存的 `knowledge_runtime.last_update`
- HTTP 与 CLI 入口复用同一份 integration 内部 `knowledge` 子模块，不再在入口层重复格式化逻辑
- 若知识库尚未初始化，则返回值以当前运行时实现为准

同时也直接收口了 `connect` 与插件相关 CLI，无需单独切换到 `connect` 二进制：

```bash
cd /path/to/deepright/cli/module/integration
./integration list-plugins
./integration connect meta-list
./integration plugins start --name feishu
./integration plugins stop --name feishu
./integration plugins status --name feishu
```

也支持直接查看各层命令帮助：

```bash
./integration help
./integration cron create --help
./integration cron create-cron --help
./integration cron find-meta --help
./integration cron find-detail --help
./integration cron delete-meta --help
./integration cron delete-detail --help
./integration token --help
./integration connect --help
./integration plugins --help
```

说明：

- `integration help` 负责列出所有顶层可直接调用的生命周期、cron、connect、plugins 命令
- `integration token` 可直接读取共享 sqlite 中保存的模型与密钥，不必单独调用 HTTP `/api/token`
- `integration token --agentId A --function 完成任务 --thinking 1 --input 2 --total 3 --cache 4 --model deepseek` 会直接写入一条 Token 消费明细
- 如果不写 `token` 子命令，`integration` 会按默认服务模式解析参数；像 `--agentId`、`--thinking` 这类消费字段必须写在 `integration token` 后面
- Connect 相关 CLI 统一从 `integration connect <subcommand>` 进入，例如 `integration connect meta-create`、`integration connect meta-get`、`integration connect meta-list`
- `integration cron <subcommand> --help` 会给出对应命令的参数说明、注意事项和案例
- `integration plugins --help` 会给出插件 start/stop/status 的说明和案例
- `integration cron create` / `integration cron create-cron` 额外支持 `--schema JSON`
- `integration cron create` / `integration cron create-cron` 使用 `--router_disable[=true|false]`，不传时默认 `true`
- `--schema` 会写入 `task_meta.response_schema`，周期拆分出的每条 `task_detail` 都会继承它
- `cycle=0` 的一次性任务会把 `--schema` 直接继承到首条明细
- `--router_disable` 会写入 `task_meta.router_disable`；创建时同步生成的首批 `task_detail` 也会继承同一值
- cron 执行时如果 `response_schema` 非空，会透传到上游 LLM 请求的 `response_format.type=json_schema`

启动服务示例：

```bash
cd /path/to/deepright/cli/module/integration
./integration --port 8080 --host http://127.0.0.1:9998
```

直接通过 CLI 创建周期任务：

```bash
cd /path/to/deepright/cli/module/integration
./integration cron create --content "每15分钟检查一次上游接口健康" --model "OpenAI" --thinking true --router_disable false --rawTime "2026-05-03 10:00" --cycle 4 --chatId "chat-001" --agent "demo-agent"
./integration cron create --content "整理日报" --schema '{"type":"object","properties":{"summary":{"type":"string"}},"required":["summary"]}' --model "OpenAI" --rawTime "2026-05-08 09:00" --cycle 0 --agent "demo-agent"
```

直接通过 CLI 创建自定义 Cron：

```bash
cd /path/to/deepright/cli/module/integration
./integration cron create-cron --content "工作日中午整理异常日志" --model "OpenAI" --thinking true --router_disable false --cron "10 12 * * 1-5" --chatId "chat-001" --agent "demo-agent"
./integration cron create-cron --content "提取结构化日报" --schema '{"type":"object","properties":{"todo":{"type":"array"}},"required":["todo"]}' --model "OpenAI" --cron "0 18 * * 1-5" --agent "demo-agent"
```

直接通过 CLI 查询任务元数据：

```bash
cd /path/to/deepright/cli/module/integration
./integration cron find-meta --content "每15分钟检查一次上游接口健康" --model "OpenAI" --chatId "chat-001"
```

直接通过 CLI 查询任务明细：

```bash
cd /path/to/deepright/cli/module/integration
./integration cron find-detail --metaId cron_1 --content "每15分钟检查一次上游接口健康" --model "OpenAI" --cycle 4 --chatId "chat-001"
```

直接通过 CLI 删除任务元数据：

```bash
cd /path/to/deepright/cli/module/integration
./integration cron delete-meta --id meta_1
```

直接通过 CLI 删除任务明细：

```bash
cd /path/to/deepright/cli/module/integration
./integration cron delete-detail --detailId detail_1
```

直接通过顶层 CLI 读取模型密钥：

```bash
cd /path/to/deepright/cli/module/integration
./integration token
./integration token --provider deepseek
./integration token --agentId A --function 完成任务 --thinking 1 --input 2 --total 3 --cache 4 --model deepseek
```

输出示例：

```json
[
  {
    "deepseek": {
      "token": "aaa",
      "__url": "https://api.example.com/v1",
      "__model": "deepseek-chat",
      "__model_fast": "deepseek-fast",
      "__model_thinking": "deepseek-reasoner"
    }
  }
]
```

```json
{
  "deepseek": {
    "token": "aaa",
    "__url": "https://api.example.com/v1",
    "__model": "deepseek-chat",
    "__model_fast": "deepseek-fast",
    "__model_thinking": "deepseek-reasoner"
  }
}
```

读取已启用邮件插件的账号配置：

```bash
./integration env --agent cfg --name email
```

邮件插件 `email` 正在运行时，命令按行输出已填写的 `email_address`、`email_pop3`、`email_smtp` 和 `email_password`。`email_address` 对应插件 metadata 的 `email` 字段，其余输出键对应同名字段。未填写的字段不输出；插件未启动时不输出任何邮件配置。`--name email` 可省略 `--agent`，本机管理请求之外不返回这些值，响应设置为不可缓存。

邮件插件已启动时，普通 `./integration env --agent cfg` 输出也会在标准环境字段后附加已填写的邮件配置，格式为 `key=value`。插件未启动时不追加邮件字段。

读取已启用飞书插件配置：

```bash
./integration env --agent cfg --name feishu
```

命令按行输出飞书插件 metadata 中非空的 `appId`、`appSecret` 和 `mcp_url`，键名分别为 `feishu_appId`、`feishu_appSecret` 和 `feishu_mcp_url`。插件未启动时不输出飞书配置；未填写的字段会省略。`--name feishu` 可省略 `--agent`，查询仅限本机，且响应不可缓存。飞书插件已启动时，普通 `./integration env --agent cfg` 输出也会在标准环境字段和邮件字段后追加这些非空值。

查询 Integration 当前有效 DeviceID：

```bash
./integration env --name deviceId
```

命令无需 `--agent`，有值时输出 `deviceId=<值>`。普通 `./integration env --agent cfg` 的默认输出也会包含当前有效 DeviceID。常驻服务运行时返回的值与 `GET /api/deviceId` 一致；服务未运行时优先读取已保存的 DeviceID，再读取主配置 `device`，均不可用时省略该字段。
完整说明见 [iteration/20261230-2/USER_GUIDE.md](iteration/20261230-2/USER_GUIDE.md)。

Integration CLI 根帮助和命令帮助均使用英文。运行 `./integration help` 查看命令列表，或在支持的命令后使用 `--help` / `-h` 查看参数说明。

直接通过顶层 CLI 查看可用插件：

```bash
cd /path/to/deepright/cli/module/integration
./integration list-plugins
```

返回示例：

```json
[
  {
    "key": "email",
    "name": "邮件",
    "param": [
      {
        "email": ""
      },
      {
        "email_pop3": ""
      },
      {
        "email_smtp": ""
      },
      {
        "email_password": ""
      },
      {
        "email_whitelist": ""
      }
    ]
  },
  {
    "key": "feishu",
    "name": "飞书",
    "param": [
      {
        "appId": ""
      },
      {
        "appSecret": ""
      }
    ]
  }
]
```

- `param` 字段和 `/api/plugins/meta` 一致，统一使用对象数组格式

直接通过顶层 CLI 查看已配置插件：

```bash
cd /path/to/deepright/cli/module/integration
./integration connect meta-create --key feishu --meta '{"appId":"cli-app","appSecret":"cli-secret"}' --callback ignored --agent A --chatId chat-001 --model OpenAI
./integration connect meta-update --key feishu --meta '{"appId":"new-app","appSecret":"new-secret"}' --callback ignored --agent A --chatId chat-002 --model OpenAI
./integration connect meta-list
./integration connect meta-get --key feishu
```

直接通过插件命令管理插件进程：

```bash
cd /path/to/deepright/cli/module/integration
./integration plugins start --name feishu --connect-bin ./integration
./integration plugins status --name feishu
./integration plugins stop --name feishu --pid-file ./plugins/feishu.pid
```

返回示例：

```json
[
  {
    "key": "feishu",
    "name": "飞书",
    "meta": {
      "appId": "cli-app",
      "appSecret": "cli-secret"
    },
    "stream": true,
    "callback": "/abs/path/plugins/feishu",
    "agentId": "A",
    "chatId": "chat-001",
    "model": "OpenAI",
    "thinking": true,
    "createdAt": "2026-05-05T10:00:00+08:00",
    "updatedAt": "2026-05-05T10:00:00+08:00"
  }
]
```

说明：

- `key` 是插件运行时主键，后续启动、停止、日志和配置链路应优先使用它
- `name` 是插件展示名，可用于 UI 展示或兼容旧输入
- `meta-create` / `meta-update` 推荐统一使用 `--key <plugin-key>`，`--name` 只保留兼容
- 最终用户优先使用 `./integration connect meta-get --key <plugin-key>` 读取单个插件配置
- `list-plugins` 不依赖 connect 服务是否启动，会直接扫描当前插件目录；macOS `.app` 形态固定为 `integration.app/Contents/Resources/plugins`，其他场景默认是当前启动目录下的 `./plugins`
- `list-plugins` 与 `/api/plugins/meta` 使用同一套本地扫描规则：仅识别无后缀可执行程序，以及 `.py` / `.js` / `.go` 脚本文件；目录和异常文件会被跳过并记录日志
- 在 `integration` 中，`meta-list` 返回的是已配置插件视图，`meta` 已经从 JSON 字符串解析为对象
- 如需查看 Connect 独立二进制的原始数据库记录视图，请直接使用 `./connect meta-list`
- `connect meta-get` 仅作为底层实现与兼容入口保留

直接通过顶层 CLI 写入三方请求：

```bash
cd /path/to/deepright/cli/module/integration
./integration connect add-request --key feishu --externalId msg-1 --content "HELLO WORLD"
./integration connect add-request --key feishu --content "HELLO WORLD" --artifacts "/tmp/a.txt,/tmp/b.txt" --original '{"text":"HELLO WORLD"}'
./integration connect add-request --key feishu --content "HELLO WORLD" --status 1 --created 1777852800
./integration connect add-request --key feishu --content "提取结构化消息" --schema '{"type":"object","properties":{"title":{"type":"string"}},"required":["title"]}'
```

返回示例：

```json
{
  "id": 1,
  "key": "feishu",
  "name": "feishu",
  "externalId": "msg-1",
  "content": "HELLO WORLD",
  "request": "HELLO WORLD",
  "status": 0,
  "createdAt": "2026-05-02T00:00:00Z"
}
```

说明：

- 最终用户主流程优先使用 `./integration connect add-request`
- `--key` 为推荐主参数，表示插件运行时主键；`--name` 仍保留作兼容输入
- `--content` 为推荐主参数；`--request` 仍保留作兼容输入
- `--original` 为推荐主参数；`--raw-request` 仍保留作兼容输入
- `--externalId` 与 `key` 组成唯一键；重复写入会直接报错
- `--status` 支持 `0=待处理`、`1=已启动`、`2=已完成`、`3=已过期`、`4=已回复`
- `--created` 支持 Unix 时间戳或 RFC3339 时间；不传时默认写当前时间
- `--schema` 为新可选参数，值为 Json String
- 该参数会先持久化到 `connect_request.response_schema`
- 在桥接成一次性 cron 任务时，会透传给任务明细的 `task_detail.response_schema`
- 该命令会复用启动时初始化的共享 SQLite 连接，不会为每次请求单独开关数据库

## Response Schema 透传

- `POST /api/connect/request` 支持 `schema` 参数，CLI `integration connect add-request` 支持 `--schema`
- connect 请求桥接为一次性 cron 任务时，会继承最后一条 request 的 `responseSchema`
- `integration cron find-meta` / `integration cron find-detail` 返回结果新增 `responseSchema`
- cron 审计日志同样会记录 `responseSchema`

直接通过顶层 CLI 查询请求与写入响应：

```bash
cd /path/to/deepright/cli/module/integration
./integration connect request-list --name feishu --status 0 --limit 20
./integration connect add-response --name feishu --request-id 1 --response "HELLO BACK"
./integration connect response-list --name feishu --request-id 1 --limit 20
```

说明：

- `request-list` 支持 `--status`、`--after-id`、`--limit`
- `add-response` 成功后，会自动把对应请求状态更新为 `4`
- `response-list` 可按 `--name`、`--request-id`、`--after-id`、`--limit` 查询

直接通过顶层 CLI 启停插件：

```bash
cd /path/to/deepright/cli/module/integration
./integration plugins start --name feishu
./integration plugins stop --name feishu
./integration plugins status --name feishu
```

说明：

- `plugins start` 会自动补齐 `--connect-bin` 指向当前 `integration` 二进制
- `plugins stop` 也会自动补齐 `--connect-bin`，避免 Browser 插件停机时误读错误运行目录而留下 `obscura` / monitor 残留进程
- `--name` 既支持插件 `key`，也兼容展示名或插件路径
- `plugins stop` / `plugins status` 支持额外传入 `--pid-file`

如果你想通过 HTTP API 创建 cron 任务，也可以调用统一接口：

```bash
curl -X POST 'http://127.0.0.1:8080/api/cron/create?agentId=demo-agent' \
  -H 'Content-Type: application/json' \
  -d '{
    "content": "每15分钟检查一次上游接口健康",
    "model": "OpenAI",
    "thinking": true,
    "rawTime": "2026-05-03 10:00",
    "cycle": 4,
    "chatId": "chat-001",
    "type": "cron"
  }'
```

自定义 Cron 示例：

```bash
curl -X POST 'http://127.0.0.1:8080/api/cron/create?agentId=demo-agent' \
  -H 'Content-Type: application/json' \
  -d '{
    "content": "工作日中午整理异常日志",
    "model": "OpenAI",
    "thinking": true,
    "cycle": -1,
    "cron": "10 12 * * 1-5",
    "chatId": "chat-001",
    "type": "cron"
  }'
```

## 服务架构

```
                    ┌─────────────────────────────────┐
                    │     Integration (:8080)          │
                    │                                  │
  POST /v1/chat/ ──►  Proxy 模块                      │
  completions       │  (注入metadata, SSE流式转发)     │──► 上游服务
                    │                                  │
  GET /api/agentId ►  Proxy 模块                      │
                    │  (返回所有AgentId列表)            │
                    │                                  │
  GET /api/deviceId ► Proxy 模块                      │
                    │  (返回共享 deviceId)             │
                    │                                  │
  GET /site/* ──────►  Static 模块                     │
                    │  (静态文件服务)                   │
                    │                                  │
                    │  cli-get 模块 (后台线程)          │
                    │  (心跳上报 + 本地队列 + 执行 +    │
                    │   发布重试)                       │──► 上游服务
                    │                                  │
                    │  cron 模块 (后台线程 + HTTP API)  │
                    │  (定时生成任务 / 执行 / 落库)      │──► 上游服务
                    └─────────────────────────────────┘
```

## HTTP 接口

| 方法 | 路径 | 说明 |
|------|------|------|
| POST | `/v1/chat/completions` | SSE 流式代理，注入 Agent 元数据 |
| GET | `/api/agentId` | 返回所有 Agent ID 的 JSON 数组 |
| GET | `/api/swarm_agent` | 返回当前已开启 SWARM 的 Agent ID 数组 |
| GET | `/api/deviceId` | 返回共享 `deviceId` 的 JSON 对象 |
| GET | `/api/plugins/meta` | 返回当前可用插件的名称、参数定义与已填参数 |
| GET | `/api/plugins/status` | 返回指定插件当前是否已启动 |
| POST | `/api/plugins/config` | 创建或更新指定插件配置 |
| GET | `/api/plugins/log` | 以 SSE 持续返回指定插件日志 |
| POST | `/api/plugins/start` | 启动指定插件 |
| POST | `/api/plugins/stop` | 停止指定插件 |
| POST | `/api/cmd` | 仅本机可调用的命令执行接口 |
| POST | `/api/kill` | 仅本机可调用的命令终止接口 |
| GET | `/api/folder` | 打开 Agent 工作目录 |
| POST | `/api/browser/open` | 仅本机可调用；使用系统默认浏览器打开 HTTP(S) URL |
| GET | `/api/skills` | 获取 Agent 技能列表 |
| GET | `/api/files` | 浏览文件列表 |
| POST | `/api/skill_state` | 按会话切换技能目录禁用状态 |
| GET | `/api/data` | 读取文本文件 |
| GET | `/api/workspace` | 获取 Agent 工作目录路径 |
| POST | `/api/edit` | 写入文本或二进制文件 |
| POST | `/api/agent/audio` | 保存新建流程录制的 WAV 文件 |
| POST | `/api/video_record_convert` | 将受限临时 WebM 转为最终 MP4 |

补充说明：

- 当请求来源不是 `localhost`、`127.0.0.1` 或 `::1` 时，插件管理接口只保留只读能力
- 远程仍可读取 `/api/plugins/meta`、`/api/plugins/status`、`/api/plugins/log`
- 其中 `/api/plugins/meta` 会返回脱敏后的插件列表
- 远程请求会被拒绝访问 `/api/plugins/config`、`/api/plugins/start`、`/api/plugins/stop`、`/api/plugins/exec`
- 这里的“远程请求”以访问入口 Host 为准；通过非 `localhost` / `127.0.0.1` / `::1` 的域名、别名、LAN IP 或反代入口访问时，也会按远程模式处理
- `/api/folder` 在 WSL 场景下会优先尝试 `xdg-open`
- 如果 `xdg-open` 无法把目录窗口带到前台，integration 会继续尝试通过 PowerShell 拉起 Explorer，并按目标目录匹配实际窗口后执行置前
- 如果前台化分支失败，仍会回退到既有 `explorer.exe` / `cmd.exe` 打开链路，避免目录完全打不开
- 站点里的消息路径浮层和左侧虚拟文件系统都复用 `/api/folder`
- 当前端收到 `/api/folder` 成功响应时，会补一个轻提示：`目录已尝试置前打开，若仍未看到请查看任务栏`

如果当前 Agent 工作目录下的 `config.json.router_remote` 已保存有效值，则右侧备忘录生成的任务明细和插件桥接生成的任务明细在真正执行 `/v1/chat/completions` 时，也会额外注入：

```json
{
  "metadata": {
    "router_remote": ["remote_1", "remote_2"]
  }
}
```
| GET | `/api/del` | 删除文件或目录 |
| GET | `/api/raw` | 读取文件 Base64 原文 |
| GET | `/api/heartbeat` | 查看 cli-get 心跳状态 |
| GET | `/api/agent/init` | 新建 Agent 目录，并复制默认模板配置 |
| GET | `/api/copy` | 复制指定 Agent 的工作目录与知识库到另一个已存在 Agent |
| GET | `/api/agent/delete` | 删除 Agent 目录 |
| GET | `/api/agent/create` | 在 Agent 下新建文件或目录 |
| POST | `/api/upload` | 上传文件到 Agent 临时目录；响应返回绝对 `dest` 与相对 `files` |
| POST | `/api/config` | 更新 Agent 配置；也支持删除指定模型配置 |
| GET/POST | `/api/token` | 保存或读取模型密钥 |
| POST | `/api/message_insert/add` | 新增或覆盖一条待上传插入消息 |
| POST | `/api/message_insert/del` | 将指定插入消息标记为取消 |
| POST | `/api/message_insert/delete` | 物理删除指定插入消息的未终态记录 |
| POST | `/api/url_query/claim` | 按全局 `tid` 原子登记 URL 自动发送请求 |
| POST | `/api/cron/create` | 创建定时任务 |
| POST | `/api/cron/detail/metadata` | 查询定时任务元数据 |
| POST | `/api/cron/delete` | 删除定时任务 |
| POST | `/api/cron/detail/delete` | 删除任务明细 |
| POST | `/api/cron/detail/list` | 查询任务明细 |
| POST | `/api/cron/detail/run` | 从明细或元数据创建待执行任务 |
| POST | `/api/cron/detail/status` | 更新任务明细状态 |
| POST | `/api/cancel` | 取消指定会话流 |
| POST | `/api/restore` | 恢复指定会话日志 |
| GET | `/api/session_recovery_candidates` | 分页查询可恢复的普通会话 |
| GET | `/api/download` | 下载文件或目录 |
| GET | `/site/*` | 静态文件服务 |

## /api/agent/init

`GET /api/agent/init?name=xxx`

说明：

- 仅负责创建新的 Agent 目录
- 创建成功后，会把 `--default-dir` 指向目录中除根 `config.json` 外的内容复制到该 Agent 目录，并额外生成空的 `config.json`
- 未显式传 `--default-dir` 时，默认复制当前应用启动目录下的 `config/`
- 如果 `default-dir` 不存在、不是目录或复制失败，会返回错误且不会留下半成品 Agent 目录
- `name` 仍然必须是单段 Agent 名称，不能包含空格或 ` /\\:*?"<>|`

## /api/copy

`GET /api/copy?source_agentId=xxx&target_agentId=yyy`

说明：

- `target_agentId` 必须已经存在；该接口不会自动创建新 Agent
- 会同步 `app/`、`data/`、`skills/`、`SOUL.md`、`USER.md`、`Knowledge.md` / `knowledge.md`，以及同级 `knowledge/<agentId>`
- 如果 source Agent 同时存在 `Knowledge.md` 和 `knowledge.md`，则优先同步 `Knowledge.md`，与运行时透传规则保持一致
- target 上这些路径会先按 source 状态重建；如果 source 缺失某个受管路径，对应 target 路径也会被删除
- 不会覆盖 target Agent 自己的 `config.json`，因此仍可保留 target 通过 `/api/agent/init` 生成的基础配置
- CLI 也提供同一套收口：`integration agent copy --source SOURCE --target TARGET`

## /api/agent/create

`GET /api/agent/create?agentId=xxx&name=yyy&type=zzz`

说明：

- `name` 表示 Agent workspace 内相对路径，支持 `docs/data`、`tmp/a/b` 这类带子目录的路径
- 每个路径段必须非空，且不能为 `.`、`..`
- 路径段中不允许包含空格和 `\:*?"<>|`
- 禁止绝对路径、`~`、`../` 或其他越界写入
- `type=0` 创建目录，`type=1` 创建文件；父目录不存在时会自动补齐
- 已存在、Agent 不存在、参数缺失等返回语义继续保持原样

## /api/restore

`POST /api/restore`

说明：

- 继续沿用现有 `/api/restore` 收口，不新增新的恢复接口；返回结构仍保持当前统一 `data[]` 记录数组格式
- 前向恢复会在原有 `chat_log` 结果之外，继续尝试合并同一 `agentId + chatId` 下的 CLI 事件日志，把 `cli/get`、`cli/pub` 一并返回给前端；`history=1` 冷历史只读取并返回中心正文所需的 `Q`、`A`、`X`
- CLI 日志查询范围会与消息 restore 保持一致；如果本次请求带有 `lastId`，CLI 日志也会按同一增量边界续拉，避免前端重复消费
- 合并返回的 CLI 记录会保留 `id`、`agentId`、`chatId`、`content`、`logType`、`createdAt`，并通过 `role=cli/get`、`role=cli/pub` 明确标识类型
- `cli/get` 的 `content` 会保留原始任务载荷，兼容直接 `cmd` 字段、嵌套 `message`、`messages[].content` 等既有格式
- `cli/pub` 的 `content` 会保留原始执行结果，兼容纯文本输出与 JSON 包裹的消息结构；restore 链路不会额外发明 `cmd restore` 专用字段
- 最终返回结果会统一按 `createdAt` 升序排序；`createdAt` 相同时再按 `id` 升序排序，便于前端按单一时间线配对 `cli/get -> cli/pub`
- 如果当前环境下 CLI 事件日志查询失败，不会影响原有 `chat_log` restore 主流程；接口会按现有容错语义继续返回已拿到的消息记录
- 这次补充只覆盖 restore 对 CLI 子任务 `cmd` 的恢复能力，继续复用现有 CLI 日志写入链路和存储表，不新增新的日志表、消息表或额外后台任务
- 冷历史分页由数据库按 `chatId + createdAt + id` 游标完成：先读取最近一批聊天记录，必要时向前补到该轮 `Q`，再正序返回；不会为冷历史读取、合并或排序 CLI 日志

## /api/session_recovery_candidates

`GET /api/session_recovery_candidates?page=1&exclude=chat-a&exclude=chat-b`

说明：

- 用于历史会话恢复列表；接口只读取现有 `chat_log`，不改变 `/api/restore` 的协议或写入新的日志。
- `page` 从 1 开始；每页固定最多返回 10 条。响应包含 `page`、`pageSize`、`hasMore` 和 `sessions`。
- 可重复传入 `exclude`，服务端会在查询时排除这些 `chatId`，供页面排除当前左侧已经显示的会话。
- 每个候选包含 `agentId`、`chatId`、`lastPrompt`、`completedAt`，只返回普通页面会话中最后一条正常完成（含 `data: [DONE]`）的回答及其对应用户提问。
- 异常、取消、未完成和定时备忘录会话不会进入候选。查询按完成时间、日志 ID 倒序分页，并使用聊天恢复联合索引完成最新回答、排序和关联提问的查找。

## /api/cmd

`POST /api/cmd`

请求体示例：

```json
{
  "agentId": "demo-agent",
  "chatId": "chat_001",
  "cmd": "pwd && ls",
  "timeout": 60000,
  "tid": "optional-task-id"
}
```

说明：

- 仅允许来自 `127.0.0.1`、`::1` 或 `localhost` 的请求执行
- `agentId`、`chatId`、`cmd` 为必填
- Agent 必须存在，已删除目录不会通过校验
- 若当前 `chatId` 会话未开启沙盒，则由当前进程 Shell 执行 `shell -c <cmd>`
- 若当前 `chatId` 会话已配置沙盒模式，则按当前系统改走对应 helper：
  - macOS：`integration.app/Contents/Helpers/<mode>/CLI_SANDBOX.app/Contents/MacOS/CLI_SANDBOX --cmd <cmd>`
  - WSL/Linux：`<integration-exec-dir>/helpers/<mode>/CLI_SANDBOX --cmd <cmd>`
- 若 `cli/get` 返回任务里带有 `subOps.exempted=true`，则即使当前会话已配置沙盒模式，也会直接走原始 Shell 执行链路
- 默认超时 `180000ms`，与 `cli-get` 一致
- 任何包含 `rm` 的命令都会被拒绝
- 执行记录写入共享 SQLite 的 `cmd_log`

## 会话沙盒

- 沙盒状态按 `chatId` 维度保存到共享 SQLite 的 `cli_sandbox_state`
- `chatId` 为空时，`/api/sandbox_status` 与 `/api/sandbox=*` 都会直接报错
- 仅支持 3 个有效模式：
  - `filepick`
  - `net`
  - `filepick_net`
- 读取当前会话沙盒模式：

```text
GET /api/sandbox_status?chatId=chat-001
```

- 读取接口只按 `chatId` 命中；即使请求里携带 `agentId`，也不会参与状态定位
- 写入当前会话沙盒模式：

```text
POST /api/sandbox=filepick?agentId=A&chatId=chat-001
POST /api/sandbox=net?agentId=A&chatId=chat-001
POST /api/sandbox=filepick_net?agentId=A&chatId=chat-001
POST /api/sandbox=filepick?agentId=A&chatId=chat-001&dir=%2FUsers%2Fme%2FDesktop
POST /api/sandbox=off?agentId=A&chatId=chat-001
```

- 写接口仍要求 `agentId` 与 `chatId`；其中 `agentId` 只用于日志，`chatId` 用于定位当前会话沙盒状态
- `filepick` / `filepick_net` 可选传入 `dir`，显式持久化当前 `chatId` 对应的 `allowed_dir`；未传时仍按当前系统走目录选择流程
- `allowed_dir` 表示当前会话的目录白名单路径；只有 `filepick` / `filepick_net` 且该值在 `trim` 后非空时，转发 `/v1/chat/completions`、上报 `cli/get`，以及 integration 内部 `memo`、`email`、`feishu` 等最终聊天请求才会附带顶层 `metadata.sandbox_path`
- `net`、`off`、无记录，或空白 `allowed_dir` 都不会上报 `metadata.sandbox_path`
- `off` 表示关闭沙盒，并直接删除该 `chatId` 的数据库记录
- CLI 也使用同一套协议：

```bash
./integration sandbox --agentId A --chatId chat-001
./integration sandbox --agentId A --chatId chat-001 --sandbox filepick_net
./integration sandbox --agentId A --chatId chat-001 --sandbox filepick --dir /Users/me/Desktop
./integration sandbox --agentId A --chatId chat-001 --sandbox off
```

## /api/kill

`POST /api/kill`

请求体示例：

```json
{
  "agentId": "demo-agent",
  "chatId": "chat_001",
  "cmd": "sleep 10",
  "tid": "optional-task-id"
}
```

说明：

- 仅允许来自 `127.0.0.1`、`::1` 或 `localhost` 的请求执行
- `agentId`、`chatId`、`cmd` 为必填
- Agent 必须存在
- 仅终止当前 Integration 进程内由 `/api/cmd` 启动且仍在运行的命令
- 优先按 `agentId + chatId + tid + cmd` 精确匹配；未提供 `tid` 时回退按 `agentId + chatId + cmd`
- 匹配不到活动命令时返回 `404`
- kill 日志写入共享 SQLite 的 `kill_log`

`kill_log` 结构：

```sql
CREATE TABLE kill_log (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  agent_id TEXT NOT NULL,
  chat_id TEXT NOT NULL,
  tid TEXT NOT NULL,
  cmd TEXT NOT NULL,
  received_at TEXT NOT NULL,
  completed_at TEXT NOT NULL DEFAULT ''
)
```

索引：

```sql
CREATE INDEX IF NOT EXISTS idx_kill_agent_chat_time
ON kill_log(agent_id, chat_id, received_at);
```

## Cron 集成

Integration 已内置 cron 的两部分能力：

- HTTP API：创建、查询、删除和更新 cron 任务
- 后台执行器：每分钟检查未来任务并执行到上游 `/v1/chat/completions`
- CLI 查询支持 `find-meta` 和 `find-detail`
- CLI 删除支持 `delete-meta` 和 `delete-detail`
- cron 的 `task_meta` / `task_detail` 数据库操作会同步写入 `cron_meta_log` / `cron_detail_log`
- `task_meta` / `task_detail` 新增 `type` 字段，默认 `cron`
- `task_detail` 主表索引为 `idx_detail_agent_chat_time_type(agent_id, chat_id, exec_time, task_type)`

## 模型密钥接口

### `/api/token`

Integration 与 proxy 保持一致，统一提供模型密钥读写接口。

`GET /api/token`

响应示例：

```json
{
  "status": 0,
  "models": {
    "openai": {
      "token": "Bearer sk-openai",
      "__url": "https://api.openai.example/v1",
      "__model": "gpt-4.1",
      "__model_fast": "gpt-4.1-mini",
      "__model_thinking": "o3",
      "__model_multi_input": "gpt-4.1-vision",
      "__model_multi_output": "gpt-image-1"
    },
    "kimi": {
      "token": "Bearer sk-kimi",
      "__url": "",
      "__model": "",
      "__model_fast": "",
      "__model_thinking": "",
      "__model_multi_input": "",
      "__model_multi_output": ""
    }
  },
  "updatedAt": {
    "openai": "2026-05-03T14:30:00+08:00",
    "kimi": "2026-05-03T14:30:00+08:00"
  }
}
```

`POST /api/token`

请求体示例：

```json
{
  "models": {
    "openai": {
      "token": "Bearer sk-openai",
      "__url": "https://api.openai.example/v1",
      "__model": "gpt-4.1",
      "__model_fast": "gpt-4.1-mini",
      "__model_thinking": "o3",
      "__model_multi_input": "gpt-4.1-vision",
      "__model_multi_output": "gpt-image-1"
    },
    "kimi": "Bearer sk-kimi"
  }
}
```

行为说明：

- 模型名称为唯一键
- `token` 为必填，`__url`、`__model`、`__model_fast`、`__model_thinking`、`__model_multi_input`、`__model_multi_output` 可为空
- 当请求来源不是 `localhost`、`127.0.0.1` 或 `::1` 时，接口返回中的每个 `token` 都会统一替换成 `**********`，包括 `GET /api/token` 和远程 `POST /api/token` 的响应体
- 这种远程读取掩码只影响接口返回值，不会改写 SQLite 中真实保存的密钥
- 当请求来源不是 `localhost`、`127.0.0.1` 或 `::1` 时，`POST /api/token` 不允许新增模型；只允许更新已存在的模型或删除已有模型
- 已存在模型会更新 token、扩展字段和最后更新时间
- 每次写入都会新增一条更新日志到 `proxy_agent_provider_log`
- 数据库按当前完整 schema 初始化，不会自动改名或迁移旧表
- 数据保存在共享 SQLite `data` 中的 `token_store` 和 `proxy_agent_provider_log` 表
- 模型真实密钥只保存在 SQLite 中；模型真正执行时仍按数据库中的真实 `token` 发起请求，不受远程读取掩码影响

也支持直接通过 CLI 读取：

```bash
./integration token
./integration token --provider deepseek
```

说明：

- `integration token` 会读取主应用 `config/config.json` 中的 `db` / `app-dir` 解析共享 SQLite `data`
- 不带 `--provider` 时输出按模型名排序后的 JSON 数组；每个模型值都是对象，包含 `token`、`__url`、`__model`、`__model_fast`、`__model_thinking`、`__model_multi_input`、`__model_multi_output`
- 带 `--provider` 时输出单个 JSON 对象；模型值同样为上述对象结构
- 如果指定模型不存在，则输出空对象 `{}`
- 当传入 `--agentId`、`--model`、`--function`、`--thinking`、`--input`、`--total`、`--cache` 时，会改为写入 Token 消费明细并返回 `{"status":0,"record":...}`
- 发布目录中的二进制同样要写成 `./integration token ...`；像 `/path/to/deepright/cli/module/release/integration --agentId ...` 这种不带 `token` 子命令的写法，会被当成服务启动参数并报错

## 插入待处理消息接口

### `/api/message_insert/add`

`POST /api/message_insert/add`

请求体示例：

```json
{
  "agentId": "agent-a",
  "chatId": "chat-001",
  "tid": 1718966400000,
  "message": "这是一条待插入的排队消息"
}
```

行为说明：

- 按 `chatId + tid` 作为唯一键写入共享 SQLite `data`
- 已存在同一条记录时，会直接覆盖 `agentId`、`message` 并把状态重置为 `0`
- 状态枚举固定为：
  - `0`：待上传
  - `1`：已上传
  - `2`：取消

### `/api/message_insert/del`

`POST /api/message_insert/del`

请求体示例：

```json
{
  "chatId": "chat-001",
  "tid": 1718966400000
}
```

行为说明：

- 不物理删除记录，而是把该条消息状态更新为 `2`
- 如果对应记录不存在，接口仍返回成功，但 `affected=false`

### `/api/message_insert/delete`

`POST /api/message_insert/delete`

请求体示例：

```json
{
  "chatId": "chat-001",
  "tids": [1718966400000, 1718966400001]
}
```

行为说明：

- 物理删除指定 `chatId` 下、状态仍为未终态的插入消息记录
- 这类删除不会把状态改成 `2`，而是直接从 `message_insert` 表移除
- 主要用于前端在“会话已结束，但仍残留旧的插入跟踪记录”时做恢复清理，防止后续再次切换会话时重复恢复
- 前端待发送队列中的消息如果正式轮到自动发送，或用户明确从队列里删除这条消息，也会先调用这个接口清掉对应 `tid`；只有接口返回成功，前端才会继续出队
- 如果目标记录不存在，接口仍返回成功，只是 `affected=0`

### `cli/pub` 插入消息上报

- `integration` 内部 `cli/get -> exec -> cli/pub` 链路在真正提交 `/cli/pub` 前，会先从本地 `message_insert` 表读取当前 `chatId` 下状态为 `0` 且尚未上报过的记录
- 单次最多附带 `5` 条，写入 `cli/pub` 请求体中的：

```json
{
  "insert": [
    { "tid": "1718966400000", "message": "..." }
  ]
}
```

- `/cli/pub` 返回成功后，这批 `tid` 只会标记为“已上报一次”，后续不再重复通过 `cli/get` 上报
- 只有当 integration 收到响应报文中 `metadata.__PROCESS__ = rag_insert` 且 `metadata.__TID__` 相同，这条消息才会自动更新为 `1`
- 如果上层在会话结束后决定不再把残留插入消息按“插入态”恢复，而是降级回普通待发送消息，应调用 `/api/message_insert/delete` 清掉这些旧记录，避免重复恢复
- 如果读取或回写状态失败，不会中断原有 `cli/pub` 主链路，但会在标准日志里记录错误

### 内置 CLI-Get 队列与重试

- `integration` 内置的 `cli-get` 当前实际为两段式流水线：
  - `cli/get -> taskQueue -> execute workers -> publishQueue -> cli/pub`
- 心跳线程不会因为执行 Worker 正忙而阻塞；只有当本地 `taskQueue` 已满时，才会暂停发新的 `/cli/get`
- 有任一会话、备忘录、飞书或邮件 SSE 未终态时，成功的 `/cli/get` 会立即进行下一轮；任务只入队，不等待执行或 `/cli/pub`
- 所有 SSE 终态后，`cli/get` 仅按是否收到非空 cmd 调度：每个无 cmd 结果都会计入 `config.json.get.check`（当前 `10`），包括网络错误、超时、HTTP 非 `200` 和解析失败。未达到阈值时，成功无 cmd 立即继续、失败按 `config.json.get.sleep`（当前 `15000ms`）指数退避；恰好达到阈值时直接等待 `config.json.get.await`（当前 `30000ms`），不再先 sleep。新的 cmd 会原子重置连续计数
- 本地 `taskQueue` 是纯内存队列，不做持久化恢复
- 执行 Worker 在真正执行前会重新检查任务 `ddl`
- 如果当前时间已超过 `ddl`：
  - 任务会被直接丢弃
  - 不会执行命令
  - 不会提交 `/cli/pub`
  - 会输出包含 `tid` 的日志
- 执行结果会先进入 `publishQueue`，由独立发布 Worker 提交 `/cli/pub`
- `/cli/pub` 返回网络错误、超时、HTTP 非 `200`、或响应解析失败时，会按 `--retry_interval` 与 `--retry_times` 做重试
- 发布重试不会占住执行 Worker
- 发布重试允许同一 `tid` 因超时或网络异常而重复推送

### `/api/plugins/meta`

`GET /api/plugins/meta`

响应示例：

```json
{
  "status": 0,
  "data": [
    {
      "key": "feishu",
      "name": "飞书",
      "param": [
        {
          "appId": ""
        },
        {
          "appSecret": ""
        }
      ],
      "meta": {
        "appId": "cli-app",
        "appSecret": "cli-secret"
      }
    }
  ]
}
```

说明：

- 当请求来源不是 `localhost`、`127.0.0.1` 或 `::1` 时，该接口仍可读取，但会返回脱敏后的插件列表
- 远程响应会保留 `key`、`name`、`scope` 等基础信息，并清空 `param`、`meta`、`callback`、`agentId`、`chatId`、`model` 等运行期配置
- 该接口会把本地实时插件扫描结果与 `connect meta-list` 的已保存配置合并返回
- 不复用 `connect-cache` 的插件发现缓存；每次请求都会实时重新扫描插件并重新读取最新已保存 meta
- 默认扫描当前启动目录下的 `./plugins`，且只扫描当前层，不递归子目录
- 仅识别无后缀可执行程序，以及 `.py` / `.js` / `.go` 脚本文件
- 目录和不符合条件的文件会被直接跳过；单个候选文件探测失败时只记日志并继续处理其他插件
- `key` 字段优先取插件 `name` 输出中的 `key`；未显式提供时回退为文件名，脚本文件会自动去掉扩展名
- `meta` 字段为已配置参数，未配置时返回空对象 `{}`
- `router_disable` 字段来自已保存的 `connect_meta.router_disable`，未配置时默认为 `true`
- 返回结果可用于前端或其他模块动态展示可安装/可配置插件
- `site` 左上角即时通讯扇形菜单会直接消费该接口
- 当前接口只支持 `GET`

### `/api/plugins/config`

`POST /api/plugins/config?key=feishu&agentId=A&model=OpenAI`

请求示例：

```text
POST /api/plugins/config?key=feishu&meta=%7B%22appId%22%3A%22cli-app%22%2C%22appSecret%22%3A%22cli-secret%22%7D&stream=true&agentId=A&chatId=chat-001&model=OpenAI&thinking=true&router_disable=false
```

成功响应示例：

```json
{
  "status": 0,
  "data": {
    "id": 1,
    "name": "feishu",
    "meta": "{\"appId\":\"cli-app\",\"appSecret\":\"cli-secret\"}",
    "stream": true,
    "callback": "/abs/path/plugins/feishu",
    "agentId": "A",
    "chatId": "feishu",
    "model": "OpenAI",
    "thinking": true,
    "router_disable": false,
    "createdAt": "2026-05-05T11:40:00+08:00",
    "updatedAt": "2026-05-05T11:40:00+08:00"
  }
}
```

- `router_disable` 为可选布尔参数，默认 `true`
- 该值会写入共享 `connect_meta.router_disable`
- 当请求来源不是 `localhost`、`127.0.0.1` 或 `::1` 时，该接口会直接返回 `403`
- 对 `key=feishu`：
  - 未传 `chatId` 时，会自动落成固定值 `feishu`
  - 如果页面勾选“复用当前会话”，前端会显式传入当前会话的 `chatId`
  - `agentId` 始终以插件页面当前选中的 Agent 为准，勾选复用也不会自动切换或锁定 Agent

### `/api/plugins/status`

`GET /api/plugins/status?key=feishu`

说明：

- 当请求来源不是 `localhost`、`127.0.0.1` 或 `::1` 时，该接口仍可读取
- 使用插件生命周期链路当前的插件定位逻辑定位插件
- 默认按插件目录下的同名 `.pid` 文件判断插件进程是否仍在运行
- 也支持通过 `pid-file` 查询参数覆盖默认 PID 文件路径

响应示例：

```json
{
  "status": 0,
  "data": {
    "key": "feishu",
    "name": "飞书",
    "path": "/abs/path/plugins/feishu",
    "pid": 12345,
    "pidFile": "/abs/path/plugins/feishu.pid",
    "started": true
  }
}
```

失败响应示例：

```json
{
  "status": 1,
  "content": "agentId is required"
}
```

说明：

- `key` 必填，插件运行时主键，必须能匹配到插件 `name` 命令返回的 `key`
- `name` 仅保留兼容旧调用，展示名不能再作为运行时主键；新调用统一传 `key`
- `meta` 可选，配置表单 JSON 字符串；默认 `{}`，但必须是合法 JSON
- `stream` 可选，是否支持流式回复；默认 `false`
- `agentId` 必填，绑定的 AgentId
- `chatId` 可选，绑定的会话 ID
- `model` 必填，模型名称，且必须已经通过 `/api/token` 注册
- `thinking` 可选，是否深度思考；默认 `false`
- 当前接口只支持 `POST`
- 首次调用时使用 Connect 的 `meta-create --key <plugin-key>` 创建配置
- 当同 key 插件配置已存在时，会自动切换为 `meta-update`
- `callback` 不接受外部传入，始终自动解析为插件可执行文件的绝对路径
- 未传 `chatId` 时，会按插件自身规则归一化；当前 `feishu` 会固定写成 `feishu`
- 创建或更新失败时，会直接返回失败原因，例如缺少参数、插件不存在、Agent 不存在、模型未注册、`meta` 不是合法 JSON

### `/api/plugins/log`

`GET /api/plugins/log?key=feishu&last=10`

响应示例：

```text
event: log
data: 2026-05-05 10:00:00,收到消息 A

event: log
data: 2026-05-05 10:00:03,收到消息 B

event: error
data: log file not found: release/plugins/feishu.log
```

说明：

- `key` 必填，使用插件运行时主键
- `last` 可选，默认先补发最后 `10` 行
- 这是远程请求保留的插件读取接口之一；非 `localhost` / `127.0.0.1` / `::1` 访问不会被拦截
- 插件日志文件路径固定为 `release/plugins/插件名.log`
- 例如 `feishu` 固定读取 `release/plugins/feishu.log`，`email` 固定读取 `release/plugins/email.log`
- 不允许再根据当前工作目录、上级目录或其他候选目录推断日志路径
- 返回协议为 SSE，每一行日志对应一个 `event: log`
- 文件不存在或流式读取过程中被删除时，会先返回一条 `event: error`，然后关闭连接
- 当前接口只支持 `GET`
- 为兼容旧调用，当前也接受 `plugin` 查询参数，但建议统一改为 `key`

### `/api/plugins/start`

`POST /api/plugins/start?key=feishu`

响应示例：

```json
{
  "status": 0,
  "data": {
    "path": "/abs/path/plugins/feishu",
    "command": ["start", "--connect-bin", "./connect"],
    "output": {
      "status": "started",
      "pid": 56157
    }
  }
}
```

说明：

- 当请求来源不是 `localhost`、`127.0.0.1` 或 `::1` 时，该接口会直接返回 `403`

### `/api/plugins/stop`

`POST /api/plugins/stop?key=feishu`

说明：

- 当请求来源不是 `localhost`、`127.0.0.1` 或 `::1` 时，该接口会直接返回 `403`
- `key` 必填，使用插件运行时主键
- 除 `name` 之外的查询参数都会原样透传给插件
- 接口会优先执行 `<plugin> start|stop`，失败后自动兼容 `<plugin> --start|--stop`
- 两个接口都只支持 `POST`

### `/api/cron/create`

`POST /api/cron/create?agentId=xxx`

请求体字段：

| 字段 | 必填 | 说明 |
|------|------|------|
| `content` | 是 | 任务内容 |
| `model` | 是 | 模型名称 |
| `thinking` | 否 | 是否深度思考 |
| `router_disable` | 否 | 是否关闭 router，默认 `true` |
| `rawTime` | `cycle != -1` 时必填 | 首次开始时间，格式 `YYYY-MM-DD HH:MM` |
| `cycle` | 是 | `0=仅一次, 1=工作日, 2=自然日, 3=每小时, 4=每15分钟, 5=每30分钟, -1=自定义Cron` |
| `cron` | `cycle=-1` 时必填 | 自定义 Cron 表达式 |
| `chatId` | 否 | 绑定会话 ID |
| `type` | 否 | 任务类型，默认 `cron`；Connect 场景可传具体模块名，如 `feishu` |

周期任务示例：

```json
{
  "content": "每天上午生成巡检摘要",
  "model": "OpenAI",
  "thinking": true,
  "router_disable": false,
  "rawTime": "2026-05-04 09:30",
  "cycle": 1,
  "chatId": "chat-001"
}
```

高频任务示例：

```json
{
  "content": "每15分钟检查一次上游接口健康",
  "model": "OpenAI",
  "thinking": true,
  "router_disable": false,
  "rawTime": "2026-05-03 10:00",
  "cycle": 4,
  "chatId": "chat-001"
}
```

自定义 Cron 示例：

```json
{
  "content": "工作日中午整理异常日志",
  "model": "OpenAI",
  "thinking": true,
  "router_disable": false,
  "cycle": -1,
  "cron": "10 12 * * 1-5",
  "chatId": "chat-001"
}
```

成功响应：

```json
{
  "status": 0,
  "id": 1,
  "cron": "10 12 * * 1-5",
  "agentId": "demo-agent",
  "type": "cron"
}
```

### `/api/cron/detail/metadata`

`POST /api/cron/detail/metadata`

支持查询参数：

- `agentId` / `agent`
- `chatId` / `chat`
- `model`
- `content`
- `cycle`
- `type`
- `time` / `rawTime` / `date`
- `from` / `to`

返回示例：

```json
{
  "status": 0,
  "data": [
    {
      "id": 1,
      "cycle": 4,
      "rawTime": "2026-05-03 10:00",
      "agentId": "demo-agent",
      "type": "cron",
      "model": "OpenAI",
      "thinking": true,
      "router_disable": false,
      "cron": "*/15 * * * *",
      "content": "每15分钟检查一次上游接口健康",
      "chatId": "chat-001"
    }
  ]
}
```

说明：

- 返回的每条任务元数据都包含 `router_disable` 字段，表示该任务是否关闭 router；未设置时默认为 `true`

### `/api/cron/detail/list`

`POST /api/cron/detail/list`

支持查询参数：

- `metaId` / `meta`
- `agentId` / `agent`
- `chatId` / `chat`
- `model`
- `content`
- `cycle`
- `type`
- `time` / `date`
- `from` / `to`

说明：

- `metaId` 支持传 `1` 或 `cron_1`
- 未指定时间条件时，默认优先返回当前时间之后的明细；已保留的已完成明细也会返回

### `/api/cron/detail/run`

`POST /api/cron/detail/run?agentId=xxx`

从一条任务明细或任务元数据创建当前时间的待执行任务。接口不会直接调用模型；新任务由既有轮询执行器处理。

请求体使用明细来源时：

```json
{
  "sourceType": "detail",
  "detailId": 123,
  "reuseChat": false
}
```

请求体使用元数据来源时：

```json
{
  "sourceType": "meta",
  "metaId": 45,
  "reuseChat": true
}
```

说明：

- `sourceType` 只能是 `detail` 或 `meta`；必须传入与来源类型对应的唯一 ID，`reuseChat` 为必填布尔值。
- 明细来源仅允许 `started = 0`、`2`、`3`；`started = 1` 的已启动任务会被拒绝。
- 新明细继承来源的 Agent、模型、Thinking、校验、SWARM、内容、响应结构、任务类型和 `metaId`。仅在 `reuseChat = true` 时继承 `chatId`；新任务始终以 `started = 0` 创建，不继承结果或完成信息。
- 元数据来源只创建这一条当前时间的明细，不会解析 Cron、展开周期窗口或修改元数据。
- 创建与审计日志在同一事务提交。如同一 `metaId` 的当前秒已有任务，服务端会递增秒级执行时间后重试。

### `/api/cron/delete`

`POST /api/cron/delete`

支持查询参数：

- `id` / `metaId` / `meta`
- 或 `find-meta` 同款过滤条件

说明：

- 删除元数据时会同时删除其关联的“未完成”明细
- `started = 3` 的已完成明细会保留
- 删除操作会写入 `cron_meta_log` 与 `cron_detail_log`

### `/api/cron/detail/delete`

`POST /api/cron/detail/delete`

支持查询参数：

- `detailId` / `detail`
- `metaId` / `meta`
- 或 `find-detail` 同款过滤条件

说明：

- 删除时未指定时间条件，不会默认限制为未来数据

### 行为说明

- `/api/raw` 支持 Agent workspace 下的相对路径，也支持文件系统绝对路径（大小写不敏感匹配）；`~` 路径不支持
- `chatId` 会写入 `task_meta`，并在创建 `task_detail` 时继承下去
- `type` 会写入 `task_meta`，并在创建 `task_detail` 时继承下去；未传时默认 `cron`
- 如果某条待执行明细没有 `chatId`，执行器才会回退生成 `metaId@detailId`
- `cycle=1/2` 会在创建时补齐未来 5 天窗口的任务明细
- `cycle=3/4/5` 会在创建时按小时、15 分钟、30 分钟展开未来 5 天窗口的全部任务明细
- `cycle=-1` 时使用自定义 Cron 表达式，创建元数据时不立即展开首批明细，而由后台检查器持续补齐
- CLI 与 HTTP 创建任务复用同一套元数据写入与明细展开逻辑
- 创建时会检查指定 `agentId` 是否存在
- `--agent-dir` 既支持传 Agent 根目录，也支持直接传某个具体 Agent 目录
- 未显式传入的非 cron 模块必填参数会优先从主应用 `config/config.json` 读取，当前主要用于补全 `agent-dir` 与 `device`
- 创建时还会检查指定 `model` 是否已在 `/api/token` 注册，且 token 非空
- `task_meta` 与 `task_detail` 都不会保存模型 Token
- 后台执行器会在执行时根据 `model` 动态从 SQLite `token_store` 查询对应密钥，并设置到请求头 `Authorization`
- 备忘录、邮件、飞书及其他自动任务在每次执行时，也会按该次任务的 `model` 从同一条 `token_store` 配置读取并补充已配置的模型 URL 与模型参数；创建任务后修改模型配置，下一次执行自动使用新配置，无需重建任务
- 任务元数据查询支持 `AgentId / ChatId / model / content / cycle / 开始执行时间范围`
- 任务元数据查询支持额外按 `type` 过滤
- 任务明细查询支持 `metaId / AgentId / ChatId / model / content / cycle / 执行时间范围`
- 任务明细查询支持额外按 `type` 过滤
- 任务元数据删除支持 `id` 或 `find-meta` 同款过滤条件
- 任务元数据删除同样支持复用 `type` 过滤条件
- 任务明细删除支持 `detailId`、`metaId` 或 `find-detail` 同款过滤条件
- 任务明细删除同样支持复用 `type` 过滤条件
- 删除 Agent 时，会同步删除该 Agent 关联的全部任务元数据和全部任务明细
- 每分钟执行前会先检查 Agent 是否已被删除，以及任务模型是否仍已配置密钥；不满足条件的待运行明细不会执行
- 每分钟检查任务元数据时，如果发现 Agent 已删除，或任务模型不存在/未填写密钥，会清理对应元数据和未完成明细，保留已完成明细
- 每分钟还会检查最近 24 小时内 `started = 3`、`reply_state = pending` 且 `task_type != cron` 的已完成明细，并尝试把任务最终文本结果通过对应插件自动回推给三方
- 如果 `task_detail.result_content` 是 ```json ... ``` 或 ``` ... ``` 包裹的 JSON object / array，integration 会先去掉 Markdown 外壳并标准化为紧凑 JSON，再传给插件 `send`
- 备忘录任务明细执行时，请求 `/v1/chat/completions` 的 metadata 会附带 `cron_type`
- 普通周期任务写入 `cron_type=cron`
- 插件桥接生成的任务写入对应插件 `key`，例如 `cron_type=feishu`
- 自动回推只会处理 connect 原始消息状态仍为“已启动”的记录；成功后当前消息会更新为“已回复”，更早且仍为“已启动”的同插件消息会更新为“已完成”
- 回推以 `task_detail.id` 为幂等边界。原子领取 `pending -> sending` 后才会调用插件，并为飞书 API 传递固定 UUID；同一 detail 不会因重复扫描而重复发送。
- 飞书调用超时、失败或飞书调用后本地状态无法确认时，明细会进入 `unknown`，不再自动回推；人工确认优先于可能重复发送。
- 未指定查询维度表示该维度全部匹配
- 任务明细未指定时间条件时，默认优先返回当前时间之后的数据；已保留的已完成明细也会返回
- 删除任务明细时，如果未指定时间条件，不会默认限制为未来数据

共用的数据表包括：

- `task_meta`
- `task_detail`
- `proxy_agent_provider_log`
- `cron_meta_log`
- `cron_detail_log`
- `chat_log`
- `cmd_log`
- `kill_log`

## 注意事项

- 各模块共享同一份 Agent 元数据缓存
- 共享的 Agent 元数据新增 `git` 字段，表示本机 git 可执行文件绝对路径；macOS/Linux 与 Windows 分别按系统方式探测，失败时返回空字符串
- proxy 和 static 共用同一个 HTTP 端口和路由
- cli-get 以后台 goroutine 运行，不影响 HTTP 服务
- cli-get 后台链路当前实际为“心跳线程 + 本地任务队列 + 执行 Worker + 本地发布队列 + 发布重试”
- cron 也以后台 goroutine 运行，默认每分钟检查和执行一次
- 相同名称的命令行参数（host、device、agent-dir、agent-cache）在所有模块间共享
- 会话日志与恢复接口沿用 proxy 语义：Q 单条写入，A 按 SSE 增量块实时落库，X 表示主动取消；同时记录 `chatType`（用户会话/定时任务）和 `responseType`（正常/异常）
- `integration` 默认不带子命令时仍然启动统一 HTTP 服务
- `integration cron create` / `integration cron create-cron` / `integration cron find-meta` / `integration cron find-detail` / `integration cron delete-meta` / `integration cron delete-detail` 同时兼容 `--key=value` 与 `--key value` 两种传参方式
- HTTP 服务模式下，`--agent-dir` 默认取当前目录下的 `./agent`，不存在时会自动创建；`--site` 默认取当前目录下的 `./site`
- CLI 创建时，Agent 根目录优先取 `--agent-dir`，其次取主应用 `config/config.json` 中的 `agent-dir`，再次取环境变量 `AGENT_DIR`，最后回退当前目录下的 `./agent`
## 查看 SKILL 解析告警

HTTP:

```bash
curl http://127.0.0.1:8080/skills_warning
curl http://127.0.0.1:8080/skills_warning?refresh=1
```

CLI:

```bash
./integration skills-warning
./integration skills-warning --refresh
```

说明：

- `/skills_warning` 与 `integration skills-warning` 都读取共享 sqlite `data` 中的 `skills_warning` 表
- `refresh=1` 或 `--refresh` 会先立即重新扫描，再返回最新结果
- 默认扫描根目录使用当前运行配置里的 `agent-dir/skills`
- 返回结构中的 `path`、`reason`、`time` 分别代表错误文件绝对路径、解析失败原因、最近一次扫描时间
- 文件修复后，对应告警会在下一轮自动同步时删除

## 20260524-1 更新

### /api/agent/create name语义升级
- `name` 升级为 workspace 内相对路径，支持 `docs/data`、`tmp/a/b` 格式
- 每个路径段必须非空、不能为 `.` 或 `..`、不能包含空格和 `\:*?"<>|`
- 禁止绝对路径、`~`、`../` 或其他越界写入
- `type=0` 创建目录，`type=1` 创建文件，父目录不存在自动补齐
- 收口 Proxy 和 Site 两侧行为一致

## 20260524-2 更新

### /api/agent/init 默认模板初始化
- `/api/agent/init` 改为从 `--default-dir` 复制默认模板初始化新 Agent
- 未传 `--default-dir` 时，默认使用应用启动目录下的 `config/`
- `module/build.sh` 会把 `module/config` 一并打包到交付物 `config/`；其中 `config.json` 仅供主应用读取，新 Agent 会改为生成空的 `config.json`
- 复制失败时会回滚新建 Agent 目录，避免留下半初始化目录

## 20260525-1 更新

### 空 Agent 根目录启动补齐
- 启动时如果 `--agent-dir` 指向空目录，会把 `--default-dir` 中除根 `config.json` 外的内容复制到 `DEF_AGENT/`，并生成空的 `DEF_AGENT/config.json`
- 复制完成后仍会确保 `DEF_AGENT/skills` 存在，和 `/api/agent/init` 使用同一套默认模板来源
- `default-dir` 缺失、不是目录或复制失败时，启动会直接报错，避免生成半初始化的默认 Agent
# 2026-05-24 更新

- Integration 模块现在统一使用 `router_disable` 作为 SWARM 对应的规范字段。
- `router_disable=true` 表示关闭，`router_disable=false` 表示开启。
- UI 上仍显示 `SWARM` 这个开关名，但 CLI 与接口统一使用 `router_disable`。
- `/api/cron/create`、插件配置链路、插件元数据返回、以及桥接生成的定时任务都已切到 `router_disable`。
- 历史 `swarm` 字段只作为旧库迁移来源，不再作为 Integration 的新入参。

---

## 迭代 20260603-1：插件文件类型识别收口

- `GET /api/plugins/meta` 改为在 `integration` 模块内直接扫描插件目录
- 顶层 CLI `./integration list-plugins` 已同步使用同一套本地扫描规则
- 候选文件：无后缀且可执行的程序，后缀为 `.py`、`.js`、`.go` 的脚本文件
- 目录、隐藏文件和其他无关文件会被直接跳过
- 单个候选文件失败时只输出日志并跳过，不会让接口报错或崩溃

请求：

```text
GET /api/plugins/meta
```

CLI：

```bash
./integration list-plugins
```

## 迭代 20260610-2：插件参数结构收口

- `GET /api/plugins/meta` 中每个插件的 `param` 已统一改为对象数组格式
- 顶层 CLI `./integration list-plugins` 同步输出相同结构
- 新格式示例：`[{"appId":""},{"appSecret":""}]`
- 对象中的 key 是参数名，value 是占位提示；未提供提示时返回空字符串
- `integration/USER_GUIDE.md` 与本次迭代手册已同步更新

## 迭代 20260605-1：服务启动自动打开浏览器

- integration 服务启动成功后，会在后台延迟约 200ms 异步打开浏览器，不阻塞主服务
- 自动打开地址统一为 `http://localhost:<port>/site/#app`
- 自动打开浏览器时，会优先按操作系统规则查找指定浏览器，并附带最大化参数启动；若无命中则回退到系统默认浏览器
- 浏览器打开失败只记日志，不会让 integration 启动失败

### macOS

- 查找顺序：Google Chrome → Google Chrome for Testing → Microsoft Edge → Brave Browser → Chromium → 回退 `open`

### Linux

- 查找顺序：google-chrome → google-chrome-stable → chromium-browser → chromium → microsoft-edge → microsoft-edge-stable → brave-browser → 回退 `xdg-open`

### Windows（含 WSL）

- 优先从常见安装目录查找 Chrome、Edge、Chromium；若未命中，再从 PATH 中查找；仍不命中回退 `cmd /c start /max`

## 迭代 20260606-1：插件远程执行接口收口

- 新增 `GET /api/plugins/exec`
- 新增 `integration plugins exec` CLI 子命令
- `command` 支持多级子命令文本，例如 `instance init`
- 除 `key`、`command` 之外的 query / CLI 参数都会转成 `--flag value` 透传给插件

请求：

```text
GET /api/plugins/exec?key=browser&command=instance%20init&agentId=A&chatId=chat-001
```

- `key` 必填，`command` 必填，`command` 里的空格需要按 URL 规则转义

CLI：

```bash
./integration plugins exec --key browser --command 'instance init' --agentId A --chatId chat-001
```

## 迭代 20260607-3：macOS 固定运行目录

- macOS 下共享运行时目录固定为 `~/Library/Containers/cn.deepright.integration/Data/Library/Application Support/deepright`
- 共享 sqlite 固定读写 `~/Library/Containers/cn.deepright.integration/Data/Library/Application Support/deepright/data`
- `knowledge` 目录固定为 `~/Library/Containers/cn.deepright.integration/Data/Library/Application Support/deepright/knowledge`
- `--agent-dir` 默认固定为 `~/Library/Containers/cn.deepright.integration/Data/Library/Application Support/deepright/agent`
- 如果 `integration` 以 `.app` 形式运行，插件固定从 `integration.app/Contents/Resources/plugins` 读取
- `config`、`site` 等资源目录也会优先按 `.app` 的 `Contents/Resources` 解析，避免误读 `Contents/MacOS`

---

## 迭代 20260614-1：Agent 导入与导出能力

本次迭代为 `integration` 新增了 Agent 导入与导出能力，便于备份单个 Agent 或在机器间迁移。

## HTTP 接口

- `GET /api/agent/export?agent_id=xxx`
- 返回一个 zip 文件
- zip 内会保留顶层 Agent 目录
- 导出时会过滤该 Agent 一级目录中的 `chrome*`、`data`、`tmp`

- `POST /api/agent/import`
- 支持导入 export 生成的 zip，或导入一个完整 Agent 目录结构
- 如果待导入 Agent 与现有目录重名，会直接拒绝导入，并提示先删除同名 Agent
- zip 导入会先解压，再完成导入，并清理临时 zip 文件

## CLI

- `integration agent export --agent DEF_AGENT --output ./DEF_AGENT.zip`
- `integration agent import --input ./DEF_AGENT.zip`
- `integration agent import --input /path/to/DEF_AGENT`

## 说明

- 导入成功后会刷新 Agent 元数据缓存
- 这次变更不修改现有 Agent 初始化、删除、配置保存等行为

---

## 迭代 20260614-2：/install_app 区分操作系统与已安装检测

`install_app` 按主应用 `config/config.json` 的操作系统结构读取；当前版本不提供 `--install_app` 追加参数。

适用规则：

- Linux 读取 `install_app.linux`
- macOS 读取 `install_app.mac`
- Windows 和 WSL 读取 `install_app.wsl`
- 所有待检查应用均在 `config/config.json` 对应平台数组中配置；服务启动不会写回或覆盖 `install_app` 对象
- 每个 `install_app` 元素都表示一个本地应用名；当前系统如果已安装该应用，就不会出现在 `/install_app` 返回中
- 应用安装状态会缓存 5 分钟

`config/config.json` 示例：

```json
{
  "install_app": {
    "linux": ["node", "python"],
    "wsl": ["node", "python", "docker"],
    "mac": ["node", "python", "xcode-select"]
  }
}
```

查询示例：

```bash
curl http://127.0.0.1:8080/install_app
```

接口返回会合并：

- 当前机器自动探测缺失的 `git`、`python3`
- `config/config.json` 中当前操作系统对应的数组

---

## 迭代 20260614-3：Token 消费记录查询

本次迭代为 `integration token` 增加了本地 Token 用量查询能力，并保持原有模型密钥读取与消费写入模式兼容。

## 查询入口

- 兼容原需求中的顶层写法：

```bash
integration token --n 500
integration token --n 500 --start "2026-06-14 12:00:00" --close "2026-06-14 14:00:00"
```

- 新增独立子命令：

```bash
integration token get --n 500
integration token get --n 500 --start "2026-06-14 12:00:00" --close "2026-06-14 14:00:00"
integration token get --help
```

- 可选参数：
  - `--agentId` / `--agent`：仅查询指定 AgentId
  - `--n`：最近 N 条，默认 `500`
  - `--start`：开始时间
  - `--close`：结束时间，默认当前时间

## 数据来源

- 查询读取的是本地 SQLite 中 `token_consume_log` 表里的 Token 用量数据
- 聚合与过滤规则复用 `/api/consume` 的同一套底层查询逻辑
- CLI 在“最近 N 条”模式下会先取最新记录，再按时间升序输出，便于直接查看时间线

## 时间格式

- `--start` 与 `--close` 支持：
  - `yyyyMMdd-hhmmss`
  - `YYYY-MM-DD HH:MM:SS`

示例：

```bash
integration token get --n 100 --start "20260614-120000" --close "20260614-140000"
integration token get --n 100 --start "2026-06-14 12:00:00" --close "2026-06-14 14:00:00"
```

## 输出结构

- 查询输出与 HTTP `/api/consume` 一致：
  - `status`
  - `details`
  - `summary`

示例输出：

```json
{
  "status": 0,
  "details": [
    {
      "thinking": 12,
      "input": 24,
      "total": 36,
      "cache": 6,
      "model": "deepseek-chat",
      "agentId": "demo-agent",
      "function": "cli/get",
      "timestamp": 1781409720000
    }
  ],
  "summary": [
    {
      "model": "deepseek-chat",
      "thinking": 12,
      "input": 24,
      "total": 36,
      "cache": 6
    }
  ]
}
```

## 兼容性

- 以下旧命令保持不变：

```bash
integration token
integration token --provider deepseek
integration token --agentId demo-agent --model deepseek-chat --function cli/get --thinking 10 --input 20 --total 30 --cache 5
```

- 只有传入 `--n`、`--start`、`--close`，或显式使用 `token get` 时，才进入本地 token 用量查询模式

---

## 迭代 20260614-4：技能动态注入收口

## 本次更新

- `GET /api/skills?agentId=xxx` 仍然先返回 Agent 自身的技能名
- 主应用 `config/config.json.skills` 使用对象数组；每项的 `name` 会追加到技能列表，`alias` 仅用于 `includeAlias=1` 的 `@` 菜单显示
- `__internal_cron` 不再由接口硬编码追加，改为完全由主应用 `config/config.json.skills` 控制
- 当 `browser` 插件处于开启状态时，接口会追加 `__internal_browser`
- 当 `remote` 插件处于开启状态时，接口会追加 `__internal_remote`
- 返回结果会自动去重，保留首次出现的顺序

## 配置方式

主应用 `config/config.json` 示例：

```json
{
  "skills": [
    {"name": "__internal_cron", "alias": "定时任务"},
    {"name": "__internal_demo", "alias": "演示技能"}
  ]
}
```

配置项使用对象格式，不读取旧字符串数组。普通 `/api/skills` 请求返回规范 name；Site 使用 `includeAlias=1` 获取菜单显示名。技能匹配和提交仍使用 name。

## HTTP 用法

请求：

```text
GET /api/skills?agentId=A
```

返回示例：

```json
[
  "__internal_F",
  "__internal_cron",
  "__internal_demo",
  "__internal_browser",
  "__internal_remote"
]
```

说明：

- `agentId` 仍为必填
- `config/config.json.skills` 中声明了什么，接口就追加什么
- 配置项的 `name` 是技能标识，非空 `alias` 只用于 `includeAlias=1` 的菜单显示
- `browser`、`remote` 两个内部技能只会在对应插件实际开启时追加
- 如果 `skills`、Agent 自身技能、插件内部技能之间出现重名，只保留一份

## 同步结果

- `integration/main.go` 已改为本地组装 `/api/skills` 返回结果
- `integration/main_test.go` 已改为覆盖 config 驱动技能和运行中插件技能场景
- 本迭代手册对应当前目录下的 `REQUIREMENT.md`

---

## 迭代 20260615-1：HTTP 转发超时控制

## 本次更新

- `cli-get` 默认 HTTP 总超时从 `60000ms` 调整为 `45000ms`
- 主应用 `config/config.json` 新增 `http` 配置块，可集中配置：
  - `http_connect_timeout`
  - `http_socket_timeout`
  - `http_timeout`
  - `debug`
- 所有运行态启动配置都统一收口到主应用 `config/config.json` 的同名字段
- 以上 HTTP 配置只从主应用 `config/config.json.http` 读取，不再兼容旧的平铺写法，也不再从其他文件回退
- `http.debug=true` 时，会把 `cli/get` / `cli/pub` 明细日志写入 `integration` 标准日志

## 配置示例

```json
{
  "http": {
    "http_connect_timeout": 15000,
    "http_socket_timeout": 45000,
    "http_timeout": 45000,
    "debug": true
  }
}
```

## 明细日志口径

- `cli/get` 请求远程主机超时时间
  - 同时附带本次耗时和当前 HTTP 超时配置，便于区分连接超时、响应头等待超时和总超时
- `cli/get` 返回待执行任务时的原始报文、时间
- `cli/pub` 回传执行结果时的状态、结果、时间

## 同步结果

- `integration/main.go` 已支持从 `config/config.json.http` 读取 `cli-get` HTTP 配置
- `integration/main.go` 已支持 `http.debug` 详细日志
- `integration/main_test.go` 已补充嵌套 `http` 配置和详细日志测试

---

## 迭代 20260615-2：新建 Agent 默认配置与打包逻辑

## 本次更新

- 主应用目录下的 `config/` 现在拆分为两类用途
- `config/config.json` 只用于 `integration` 主应用启动配置
- `config/` 下除 `config.json` 外的模板文件和目录，例如 `SOUL.md`、`USER.md`、`skills/`，用于创建新 Agent 或补齐空 `agent-dir` 时复制到 Agent 工作目录
- 打包脚本会继续把整个 `config/` 目录打包到交付物中，确保主应用配置和 Agent 模板都随应用一起发布
- 新建 Agent 后会单独初始化一个空的 `config.json`，不会继承主应用 `config/config.json` 的内容

## 目录语义

主应用目录示例：

```text
config/
├── config.json
├── SOUL.md
├── USER.md
└── skills/
```

语义说明：

- `config/config.json`
  - 给 `integration` 主程序读取启动参数
  - 打包后保留在应用目录，或 macOS `.app` 的 `Contents/Resources/config/config.json`
- `config/` 中其他文件
  - 作为默认 Agent 模板
  - 在 `GET /api/agent/init?name=...` 或启动时自动补齐 `DEF_AGENT` 时复制到 Agent 目录

## 行为变化

- 创建新 Agent 时，不再把主应用 `config/config.json` 复制进 Agent 工作目录
- 新 Agent 的 `config.json` 会固定初始化为：

```json
{}
```

- 如果 `agent-dir` 为空，启动时自动创建的 `DEF_AGENT/` 也遵循同样规则
- `DEF_AGENT/skills` 仍会自动补齐

## 打包说明

- `build.sh` 会把 `module/config` 整体复制到 release 目录下的 `config/`
- macOS `.app` 打包时，也会把 release 中的 `config/` 复制到 `Contents/Resources/config/`
- 因此同一份 `config/` 同时承载：
  - 主应用启动配置入口 `config/config.json`
  - 默认 Agent 模板资源

## 使用示例

主应用 `config/config.json` 示例：

```json
{
  "host": "https://www.deepright.cn",
  "agentDir": "agent",
  "default_dir": "config",
  "site": "site"
}
```

当调用：

```bash
./integration
```

会发生：

- 主程序从 `config/config.json` 读取启动参数
- 如果 `agent-dir` 为空，会用 `config/` 中除 `config.json` 外的内容创建 `DEF_AGENT/`
- `DEF_AGENT/config.json` 单独写入空对象 `{}`，不会复制主应用配置

## 同步结果

- `integration/main.go` 已区分主应用 `config/config.json` 和 Agent 模板复制逻辑
- `integration/main_test.go` 已覆盖新建 Agent、补齐 `DEF_AGENT` 时不继承主应用 `config.json` 的场景
- `build.sh` 已保持 `config/` 目录进入 release 和 macOS `.app` 资源目录

---

## 迭代 20260615-3：插件 MD5 更新校验

## 变更说明

- `integration.app` 双击启动时，会先检查安装包内 `plugins/` 与运行时 `~/Library/Containers/cn.deepright.integration/Data/Library/Application Support/deepright/plugins/` 的插件二进制是否一致
- 只有插件 `MD5` 不一致时，才会更新运行时插件
- 如果检测到插件需要更新，但当前 `8080` 端口已被占用，则不会覆盖运行中的插件二进制，而是弹窗提示“有插件需要更新，请重启应用”
- 如果检测到插件需要更新，且当前未启动，则会先完成插件同步，再继续启动应用
- 插件更新使用“临时文件 + rename”的原子替换方式，避免运行中可执行文件被直接覆盖

## CLI

新增命令：

```bash
integration plugins sync-bundled --check
integration plugins sync-bundled
```

说明：

- `--check`：只检查安装包插件与运行时插件是否一致，不执行同步
- 不带 `--check`：同步所有 `MD5` 不一致的插件二进制

返回示例：

```json
{
  "status": 0,
  "data": {
    "bundledPluginDir": "/Applications/DeepRight.app/Contents/Resources/plugins",
    "runtimePluginDir": "/Users/demo/Library/Containers/cn.deepright.integration/Data/Library/Application Support/deepright/plugins",
    "needsUpdate": true,
    "pending": [
      {
        "name": "browser",
        "sourcePath": "/Applications/DeepRight.app/Contents/Resources/plugins/browser",
        "targetPath": "/Users/demo/Library/Containers/cn.deepright.integration/Data/Library/Application Support/deepright/plugins/browser",
        "sourceMD5": "xxx",
        "targetMD5": "yyy"
      }
    ],
    "updated": [],
    "checkOnly": true
  }
}
```

## 启动行为

- 双击 `integration.app` 时，如果本机已有运行中的 Integration，并且检测到插件需要更新：
  - 弹窗提醒重启应用
  - 不覆盖运行时插件
  - 仍会打开 `http://localhost:8080/site/#app`
- 双击 `integration.app` 时，如果当前未启动，并且检测到插件需要更新：
  - 先同步插件
  - 再启动 Integration
  - 最后打开 `http://localhost:8080/site/#app`

---

## 迭代 20260615-4：Windows WSL 默认路径规范

本次迭代为 `integration` 补充了 Windows WSL 场景下的统一默认运行目录，避免 `agent`、`plugins`、`knowledge`、`integration.pid`、`integration.log` 分散落在当前启动目录。

## 默认路径

- `--agent-dir` 默认改为 `~/deepright/agent`
- 插件运行目录固定为 `~/deepright/plugins`
- 知识库目录固定为 `~/deepright/knowledge`
- `integration.pid` 固定写入 `~/deepright/integration.pid`
- `integration.log` 固定写入 `~/deepright/integration.log`

## 自动创建

- 当 `~/deepright` 不存在时，启动阶段会自动创建
- 当 `~/deepright/plugins` 不存在时，运行时会自动创建
- 当 `~/deepright/agent` 不存在时，启动阶段会自动创建
- 当知识库运行时初始化时，`~/deepright/knowledge` 也会自动创建

## 说明

- 该行为仅在 `integration` 运行于 Windows WSL 时生效
- macOS 仍保持 `~/Library/Containers/cn.deepright.integration/Data/Library/Application Support/deepright`
- 普通 Linux 仍保持当前应用目录下的相对路径默认值

---

## 迭代 20260618-1：沙盒模式与系统隔离

## 本次更新

- 会话沙盒继续保持 3 种模式：
  - `filepick`
  - `net`
  - `filepick_net`
- macOS 仍然走原有 `CLI_SANDBOX.app` 路径，不改现有 bundle 结构
- WSL/Linux 新增独立 `bubblewrap` helper，发布后位于 `helpers/<mode>/CLI_SANDBOX`
- `GET /api/bubblewrap/check` 仅在 WSL/Linux 检查服务环境能否解析 `bwrap`；成功结果按 `config/config.json.bubblewrap.check`（正整数小时）缓存，失败不缓存。缺少依赖时返回同一配置中的 `bubblewrap.install` 原文供页面发送到当前 Chat，接口不会执行安装；非 Linux 运行环境不需要该依赖并直接返回可用。
- `/api/sandbox=*`、`/api/sandbox_status`、`integration sandbox` CLI 的协议不变
- `integration /api/cmd` 与内部 `cli/get -> exec -> cli/pub` 链路都会按当前系统自动选择对应沙盒 helper

## 运行路径

- macOS：
  - `integration.app/Contents/Helpers/<mode>/CLI_SANDBOX.app/Contents/MacOS/CLI_SANDBOX`
- WSL/Linux：
  - `<integration-exec-dir>/helpers/<mode>/CLI_SANDBOX`

## 同步结果

- `integration/main.go` 已支持双平台 helper 路径解析
- `cli/module/build.sh` 会在 linux 发布物里打包 WSL helper
- `integration/main_test.go` 已补充 linux `helpers/<mode>/CLI_SANDBOX` 解析测试

---

## 迭代 20260704-1：会话级技能目录禁用

## 本次更新

- `integration` 新增了虚拟文件系统技能目录的会话级禁用能力
- 技能目录以“直属包含 `SKILL.md` 的目录”为单位；禁用后，该目录及其全部子孙技能都会在当前 `chatId` 下失效
- 这组状态会持久化到共享 sqlite；刷新页面或重新进入同一会话后仍然生效，但不会影响其他会话
- `GET /api/skills?agentId=xxx&chatId=yyy` 现在会按当前会话的禁用状态过滤返回结果；不传 `chatId` 时保持原有行为
- `GET /api/files?path=xxx&chatId=yyy` 现在会额外返回技能目录状态字段，供前端渲染禁用、继承禁用和普通态
- `POST /api/skill_state` 用于切换某个技能目录在当前会话中的禁用/恢复状态

## `/api/files`

请求示例：

```text
GET /api/files?path=/Users/demo/agent/A/skills&chatId=chat-1
```

目录项会新增以下字段：

- `hasSkill`：当前目录直属是否存在 `SKILL.md`
- `skillDisabled`：当前目录是否处于禁用态
- `skillDisabledSelf`：当前目录是否由自身路径直接禁用
- `skillDisabledInherited`：当前目录是否因父级技能目录被禁用而继承禁用

返回示例：

```json
[
  {
    "name": "alpha",
    "type": "dir",
    "hasSkill": true,
    "skillDisabled": true,
    "skillDisabledSelf": true,
    "skillDisabledInherited": false
  }
]
```

## `/api/skill_state`

请求示例：

```json
{
  "chatId": "chat-1",
  "path": "/Users/demo/agent/A/skills/alpha",
  "disabled": true
}
```

返回示例：

```json
{
  "status": 0,
  "chatId": "chat-1",
  "path": "/Users/demo/agent/A/skills/alpha",
  "disabled": true,
  "disabledSelf": true,
  "disabledInherited": false,
  "disabledPaths": [
    "/Users/demo/agent/A/skills/alpha"
  ]
}
```

说明：

- `path` 必须是一个真实存在、且直属包含 `SKILL.md` 的目录
- 如果父级目录已经禁用，子级目录不会重复写入 `disabledPaths`
- 如果恢复父级目录，原本只是继承禁用的子级目录会自动恢复为普通态

## `/api/skills`

- `GET /api/skills?agentId=xxx&chatId=yyy` 会先取当前 Agent 原本可见的技能，再按 `chatId` 绑定的禁用目录过滤
- 被命中的技能目录以及其子孙技能都不会继续出现在返回数组中
- 不传 `chatId` 时，接口仍返回完整技能列表，兼容旧调用

---

## 迭代 20260705-1：restore 恢复 CLI 子任务历史

## 本次更新

- `/api/restore` 在原有消息恢复之外，会继续合并当前会话下的 `cli/get`、`cli/pub` 日志，供 site 重建右侧 `CMD` 子任务历史
- 返回结构仍保持现有统一 `data[]` 数组格式，不新增新的 restore 接口，也不新增额外的 `cmd restore` 专用字段
- 返回给前端的 CLI 记录会保留原始 `content`，兼容 `cmd`、`message`、`messages[].content` 等既有日志结构
- 合并后的消息记录与 CLI 事件会统一按 `createdAt`、`id` 升序排序，便于前端按单一时间线恢复
- 如果 CLI 事件日志查询失败，接口会继续按现有容错语义返回已拿到的消息记录，不影响原有 `chat_log` restore 主流程

## 相关需求目录

- Integration 主需求：`/path/to/deepright/cli/module/integration/REQUIREMENT.md`
- Integration 手册：`/path/to/deepright/cli/module/integration/USER_GUIDE.md`
- restore 恢复 CLI 子任务历史：`/path/to/deepright/cli/module/integration/iteration/20260705-1/REQUIREMENT.md`

---

## 迭代 20260707-1：会话沙盒改为按 `chatId` 命中

## 本次更新

- 会话沙盒状态从 `agentId + chatId` 改为仅按 `chatId` 保存与命中
- `/api/sandbox_status` 改为只依赖 `chatId`；即使请求里携带 `agentId`，也不会参与状态定位
- `/api/sandbox=*` 写接口仍要求 `agentId` 与 `chatId`；其中 `agentId` 仅用于日志，`chatId` 用于写入当前会话沙盒状态
- `metadata.agent.sandbox` 与 `metadata.agents[].sandbox` 都改为按当前 `chatId` 实时读取共享 sqlite
- `/api/cmd` 与内部 `cli/get -> exec -> cli/pub` 链路的沙盒命中都改为只看 `chatId`
- 跨系统 helper 选择保持不变：macOS 继续走 `CLI_SANDBOX.app`，WSL/Linux 继续走 `helpers/<mode>/CLI_SANDBOX`

## 行为说明

- `chatId` 为空时，读写都会直接报错
- `off` 会删除当前 `chatId` 的记录；无记录视为 `off`
- `filepick` / `filepick_net` 如显式传入 `dir`，会把 `allowed_dir` 按当前 `chatId` 持久化；未传时继续按当前系统走目录选择流程
- 写入日志会输出 `agentId`、`chatId` 以及 `from -> to` 的文本变更信息

---

## 迭代 20260707-2：顶层 `metadata.sandbox_path` 收口

## 本次更新

- `integration` 在转发 `/v1/chat/completions`、上报 `/cli/get`，以及内部 `memo`、`email`、`feishu` 等最终转发到上游 `/v1/chat/completions` 的请求前，会统一按当前 `chatId` 注入顶层 `metadata.sandbox_path`
- `sandbox_path` 与 `knowledge` 同层，只表示当前会话目录白名单路径；不替代 `metadata.agent.sandbox` 或 `metadata.agents[].sandbox` 的模式语义
- 字段值固定来自共享 sqlite 中当前会话的 `allowed_dir`；读取后会先做 `trim`，并按最终生效的 `chatId` 重新计算，不信任外部请求体手工传入的旧值
- 只有 `filepick` / `filepick_net` 且 `allowed_dir` 非空时才会上报；`net`、`off`、无记录、空字符串都会直接不传该字段，并清理残留旧值

## 行为说明

- `sandbox_path` 是会话维度字段，不与 `agentId` 绑定；同一 `chatId` 下切换不同 Agent 时，只要会话目录未变，最终值保持一致
- 该字段只新增在顶层 `metadata`；现有 `metadata.agent.sandbox`、`metadata.agents[].sandbox` 等字段继续保留，避免破坏兼容性
- 外部请求体即使显式传入错误的 `metadata.sandbox_path`，integration 也会在最终转发前按当前会话真实状态覆盖

---

## 日志与会话历史：按 `chat.clean` 小时异步清理

## 本次更新

- `integration` 与 `proxy` 均从各自 `config/config.json.chat.clean` 读取日志保留时长，单位为小时
- 共享 sqlite 中的 `agent_message_log`、`chat_log`、`cmd_log` 与 `chat_history_message` 使用同一清理阈值
- `integration` 与 `proxy` 在启动完成数据库初始化后，都会自动执行一次过期日志检查与物理删除
- 清理任务改为使用独立 sqlite 连接异步执行，不阻塞首屏服务、页面初始化请求和主查询链路
- 新增 `GET /api/log_cleanup_status`，用于查询当前启动阶段日志清理状态
- Site 在检测到清理仍在进行时，会显示统一中心浮层并锁定界面，提示用户稍后再操作

## 行为说明

- 清理范围固定为：
  - `agent_message_log`
  - `chat_log`
  - `cmd_log`
  - `chat_history_message`
- `agent_message_log`、`chat_log` 与 `chat_history_message` 按 `created_at` 判断；`cmd_log` 按 `received_at` 判断
- 删除条件为时间字段早于 `当前时间 - chat.clean 小时`
- 状态接口使用 `retentionHours` 与 `deletedChatHistoryMessage`，不再返回天数语义字段
- 清理失败不会阻塞主服务启动，但会写入状态接口与标准日志，便于排查

## 相关需求目录

- Integration 主需求：`/path/to/deepright/cli/module/integration/REQUIREMENT.md`
- Integration 手册：`/path/to/deepright/cli/module/integration/USER_GUIDE.md`
- 日志表30天保留与启动异步清理：`/path/to/deepright/cli/module/integration/iteration/20260711-1/REQUIREMENT.md`

---

## 迭代 20260716-2：Windows WSL 依赖安装超时与降级

通过 Windows WSL 安装包的 `install.bat` 安装 Integration 时，安装器会在 WSL 发行版内补齐运行依赖。每次 `apt-get update`、以及每个软件包在一个安装源中的单次尝试，最长执行 `10` 分钟。超时后，安装器会先结束命令并在 `30` 秒后强制清理仍存活的子进程，避免残留的 `apt`、`dpkg` 或安装脚本继续占用锁。

### 安装顺序

- 基础软件包会逐个从 Ubuntu apt 安装：`git`、`python3`、`python3-pip`、`curl`、`build-essential`、`bubblewrap`、`xdg-utils`。
- Node.js 按顺序尝试：先安装 NodeSource 的 Node.js `20.x`，失败或超时后立即回退到 Ubuntu apt 的 `nodejs` 与 `npm`。
- 任一基础软件包失败或超时后不会中断后续软件包；Node.js 的两个源都失败后同样继续后续安装流程。

### 日志与后续行为

- NodeSource 首次失败或超时时，控制台显示黄色 fallback 提示，并将软件包、安装源、`10` 分钟阈值和降级结果写入安装包目录的 `install.log`。
- 无 fallback 的基础软件包失败或超时、以及 Node.js 的全部安装源失败时，控制台显示红色错误，同时写入 `install.log`；安装器不会因此提前退出。
- 软件包安装结束后仍会执行既有的工具校验。缺失工具会在校验结果中可见，但不影响应用文件复制、启动脚本生成或后续启动 Integration。

---

## 迭代 20260717-1：自动任务模型配置透传

备忘录、邮件、飞书及其他通过 `task_detail` 自动执行的任务，会在每次实际发送上游请求前，按任务选择的 `model` 读取当前 `token_store` 配置。

- 已配置的非空 `__url`、`__model`、`__model_fast`、`__model_thinking`、`__model_multi_input` 与 `__model_multi_output` 会写入请求 `metadata`，规则与居中对话一致。
- 模型配置在执行时读取；创建任务后更新模型 URL 或模型名称，下一次任务执行立即使用更新后的值，无需重建任务。
- 仅配置 token 时任务仍按原方式执行，不会发送空的模型配置字段；认证及原有 `__provider`、`__token` 行为不变。
- `task_meta`、`task_detail` 不会保存模型客户化配置或 token。

本次迭代的完整说明见 [iteration/20260717-1/USER_GUIDE.md](iteration/20260717-1/USER_GUIDE.md)。

---

## 迭代 20260717-2：会话列表最终一致性刷新

会话列表在同一浏览器配置文件、同一站点的多个窗口间采用最终一致性同步：本窗口写入会立即更新；其他窗口会响应浏览器本地存储变更，并在可见状态下每 30 秒检查一次。页面从后台切回前台时也会立即补拉，因此后台计时器被浏览器降频不会造成长期陈旧。

此能力不覆盖不同浏览器配置文件、无痕窗口、不同 origin 或不同设备。完整说明见 [iteration/20260717-2/USER_GUIDE.md](iteration/20260717-2/USER_GUIDE.md)。

---


## 迭代 20260722-1：立即运行任务明细创建

Integration 新增受保护的单一“立即运行”创建接口 `POST /api/cron/detail/run?agentId=xxx`。接口不直接调用模型或立即启动任务，仅负责在单个事务中创建一条当前时间的待执行明细（`started = 0`）并记录审计日志。

- 接口接收 `sourceType`（`detail` 或 `meta`）、`detailId` 或 `metaId`、`reuseChat` 和 `agentId`。
- 新明细继承源任务或元数据的 Agent、模型、Thinking、校验、SWARM、内容、响应结构和任务类型。
- 源明细仅在 `started` 为 `0`（待执行）、`2`（无需启动）或 `3`（已完成）时允许触发；处于 `1`（已启动）时服务端将拒绝请求。
- `reuseChat = true` 时新明细继承源 `chat_id`；`reuseChat = false` 时新明细 `chat_id` 为空。
- 服务端在同一数据库事务内验证归属、读取继承字段、插入新明细和写入审计记录。若在同一秒发生主键/唯一约束冲突，服务端会在事务内自动以递增秒数重试直至插入成功。

完整说明见 [iteration/20260722-1/USER_GUIDE.md](iteration/20260722-1/USER_GUIDE.md)。

---

## 迭代 20260722-2：模型配置测试

Integration 新增本机接口 `POST /api/model/test`，供设置页测试尚未保存的单行模型配置。接口只读取运行时 `config/config.json.test.content` 和 `config/config.json.test.timeout`，并以 UUID、`metadata.test = true` 的隔离 SSE 请求调用服务商。

- 测试固定使用 `__model`，不回退到快速、思考或多模态模型。
- `__url` 可以为空以使用服务商默认地址；非空时必须是无用户名和密码、带主机名的完整 `http://` 或 `https://` URL；反斜杠、空白、中文标点（如 `、`）和无效百分号编码均会在上游转发前被拒绝。
- 测试配置、Token 与 UUID 均不写入 token_store、Agent 配置、聊天日志、连接表、记忆、技能、任务或通知。
- 测试页面会按与普通会话相同的层级提交 `metadata.device` 与 `metadata.theme`。`theme` 必须为 `cold` 或 `warm`，分别表示冷色和暖色页面模式；二者仅作用于本次测试请求，不会缓存或持久化。
- 测试请求转发到 `/v1/chat/completions` 时，`metadata` 会保留本机运行环境字段：`app`、`workspace`、`terminal`、`Origin`、`device`、`theme`、`chat` 与 `sys`；其中 `chat` 是本次测试专属 UUID。不会附带 Agent、技能、记忆、知识库、路由、任务或媒体上下文。
- 成功必须同时满足 HTTP 200、有效 SSE 业务数据和 `[DONE]`；HTTP/SSE 错误、超时、空流、流中断或缺少 `[DONE]` 都会返回脱敏后的错误。错误 JSON 的 `content`（包括 `choices[].delta.content`）会优先展示，不会回显完整响应；400、401、403、404、429、503 与其他 5xx 会只使用统一中文原因和处理建议，其中 400 提示检查模型地址、模型名称与请求参数，404 提示检查模型 URL 和基础模型；`content` 内如 `(code=401)` 的显式状态码也会识别。接口只返回最终测试结果，页面在对应设置模型行内展示它，不会发送虚拟文件系统 Toast。
- 只有该测试转发携带 `metadata.test = true`，并会原样传至 `--host` 指定的最终处理服务器；普通 `/v1/chat/completions` 会在转发前移除客户端伪造的同名字段。

完整说明见 [iteration/20260722-2/USER_GUIDE.md](iteration/20260722-2/USER_GUIDE.md)。

---

## 迭代 20260723-1：Agent 切换时的备忘录请求隔离

切换 Agent 后，页面按既有 Agent 标识重新读取备忘录任务明细和元数据；Integration 不新增接口、数据库字段或任何持久化状态。

- 连续切换时，浏览器可取消旧的读取请求；服务端只结束对应请求上下文，不写入或修改任务、聊天、Agent、记忆、技能或通知数据。
- 即使旧读取请求在取消后仍返回，页面只会使用最新 Agent 的响应，因此不会覆盖当前备忘录内容。

完整说明见 [iteration/20260723-1/USER_GUIDE.md](iteration/20260723-1/USER_GUIDE.md)。

---

## 迭代 20260718-2：从 Git 安装 Skill

在 Site 的「提炼 Skill」浮层中，点击「从Git安装」并输入 Git 地址后，页面会通过 Integration 的 `/api/runtime_config` 读取主应用静态 `config/config.json` 中的 `skills_git_install` 文案，将其中每一处 `$git_path` 替换为输入的原始文本，并作为当前 Agent 会话的一条消息自动发送。macOS `.app` 始终读取 `Contents/Resources/config/config.json`；WSL 使用可执行文件同级的 `config/config.json`。接口不读取旧运行时配置，因此升级包后的模板会立即生效。

- 页面只负责读取模板、文本替换和发送；仓库拉取、Skill 解析、资源安装与覆盖确认均由 Agent 处理。
- 仅当输入 `trim()` 后为空时会阻止发送。HTTP/HTTPS 地址在会话中按既有样式显示为可点击 URL 气泡；SSH 等其他非空 Git 地址也会原样发送。
- `skills_git_install` 缺失、为空或不含 `$git_path`，以及配置读取失败时，页面会在浮层显示错误且不会发送请求。

详细说明见 [iteration/20260718-2/USER_GUIDE.md](iteration/20260718-2/USER_GUIDE.md)。

---

## 迭代 20260620-1 至 20260718-1：会话与运行维护

- 每个 Agent 可拥有独立知识库和静态应用资源；管理员可通过复制接口迁移 Agent 的必要工作区与知识库内容。
- 会话可按 `chatId` 禁用技能或切换沙盒，恢复时会同时带回按时间排序的 CLI 子任务历史。
- 多个同源窗口的会话列表会通过本地变更、定时补拉和回到前台刷新保持最终一致。
- 自动任务会使用当前模型配置；设备配置支持热更新。日志会定期清理过期数据。
- Integration 启动后会确定唯一服务端口，并在转发请求 metadata 中携带该端口；插件目录也会一并传递给上游。

---

## 迭代 20260620-1 至 20260718-1：资源、会话与运行维护

- 每个 Agent 可通过 `/mapping/$agentId/*` 提供自己的 `app` 静态资源，并可用 `/api/copy` 复制必要工作区与知识库内容。
- 会话支持插入消息确认、按会话禁用技能、恢复 CLI 事件历史，以及按 `chatId` 共享沙盒状态。
- 多窗口会话列表会通过本地存储事件、前台恢复和定时补拉保持最终一致；共享日志会定期清理超过 30 天的数据。
- 转发请求会携带插件目录、最新响应时间、模型客户化字段及生效端口等运行 metadata；Integration 会定期检测配置变更。
- WSL 安装对更新与每个软件包安装设置 10 分钟超时，并在 Node.js 安装失败时自动切换备用来源。

---

## 迭代 20260725-2：Agent 工作区媒体预览

Integration 提供同源只读接口 `GET /api/media_preview?agentId=<agentId>&path=<relativePath>`，供 Site 播放当前 Agent 工作目录内的音频和视频文件。

- `path` 必须是 Agent 工作目录内的相对文件路径；绝对路径、`..` 路径逃逸、目录和非媒体文件会被拒绝。
- 接口仅允许音频和视频预览所支持的扩展名，不会通过预览接口暴露其它 Agent 或任意本机文件。
- 服务以正确的媒体类型、`inline` 响应和 HTTP Range 支持返回文件，因此播放器可读取时长、拖动进度并前进或后退，无需将整份媒体加载为 Base64 JSON。
- 支持 `GET` 与 `HEAD`；Range 请求会返回标准的局部内容响应。接口不写入、转换或修改源文件。

完整说明见 [iteration/20260725-2/USER_GUIDE.md](iteration/20260725-2/USER_GUIDE.md)。

---

## 服务地址持久化

`/api/host` 及 `integration host` 用于查看和修改当前服务地址。修改只接受绝对 `http` 或 `https` URL，且不能包含查询串或片段。

- `POST` 或 `PUT /api/host` 会立即切换当前地址，并将规范化后的地址持久化到共享 SQLite 的 `integration_persistent_settings` 表；绝不修改主应用 `config/config.json` 或应用资源目录。
- `DELETE /api/host` 或 `POST /api/host?reset=true` 会删除 SQLite 覆盖项，并立即恢复静态 `config/config.json.host`；静态值缺失时使用默认地址 `https://www.deepright.cn`。
- 接口仅允许本机管理请求；SQLite 写入失败时不会切换当前地址，并会返回错误。
- CLI 对应为 `integration host get`、`integration host set --value <URL>` 和 `integration host reset`；三者与 HTTP 接口使用相同的持久化语义。

---

## 迭代 20260726-1：预览媒体多坐标提取

Site 的视频和图片预览均可提取一个或多个坐标。该交互完全在浏览器本地完成，不新增 Integration 接口，也不会上传、修改或转换媒体文件。

- 点击坐标图标后，在预览浮层中央输入提取数量；默认 `1`，`Enter` 确认，`Esc` 取消。
- 坐标以视频原始帧或图片原始 Canvas 的左上角为 `(0,0)`，Y 轴向下增长，可直接用于 Canvas / FFmpeg；缩放预览不影响导出的原始像素坐标。
- 多点提取期间会在画面上显示编号标记，并在右下角显示剩余次数；全部完成后才会一次性写入剪贴板。浅色主题使用 `#FF4500` 暖色标记，深色主题使用冷色标记。
- 图片开始坐标提取时会关闭切图工具；完成、取消、按 `Esc`、再次点击坐标图标或关闭预览都会清除标记和临时坐标。

完整说明见 [iteration/20260726-1/USER_GUIDE.md](iteration/20260726-1/USER_GUIDE.md)。

---

## 迭代 20260726-2：新建文件后直接编辑

在 Site 的虚拟文件系统中，选择纯文本文件（例如 `txt`、`json`、`md`、`html`）并创建成功后，页面会以本次提交的 workspace 相对路径自动打开该文件的预览浮层。

- 文本和 HTML 文件会在内容读取完成后直接展示“编辑”页签，不会先渲染文件预览内容。
- 目录创建、创建失败、请求异常，以及图片、音视频、PDF 和其它非纯文本文件的创建，均维持原有行为，不会自动打开文件预览。
- 本次不新增文件格式转换、编辑器或 HTTP 接口。

完整说明见 [iteration/20260726-2/USER_GUIDE.md](iteration/20260726-2/USER_GUIDE.md)。

---

## 迭代 20260726-3：居中浮层期间隐藏 URL 预览

右侧 URL `iframe` 预览打开时，只要页面显示居中、阻断交互的模态浮层（包括虚拟文件系统的“新建文件或目录”和“上传文件或目录”），预览会暂时隐藏。

- 关闭全部此类浮层后，预览会恢复到原来的右侧或页内展开状态；当前地址、已加载页面和会话绑定都会保留，不会重新加载或关闭网站浏览。
- 此行为不会收起右侧边栏，也不会修改用户的右侧栏偏好。
- Toast、非阻断交互的加载提示、左右侧栏锚定浮层、右侧栏内确认框和浏览器原生文件选择器不会触发隐藏。
- 页内展开的网站预览同样会在居中模态显示期间临时隐藏；此时 `Esc` 仅由当前模态浮层处理，不会还原或关闭网站预览。

完整说明见 [iteration/20260726-3/USER_GUIDE.md](iteration/20260726-3/USER_GUIDE.md)。

---

## 迭代 20260726-4：音频裁剪另存为新文件

音频裁剪不新增专用转码接口。Site 在浏览器中生成 WAV，再通过受限 `POST /api/agent/audio?agentId=<agentId>&path=audios/<filename>.wav` 以 Base64 二进制内容保存。

- 页面会先显示文件名输入，默认值为带高精度时间戳的裁剪名称，并固定保存到 `agentId` 对应工作目录的 `audios/` 目录；目录不存在时会创建，响应的 `savedAs` 返回新文件绝对路径，供页面复制到系统剪贴板，且不会覆盖同名历史输出。
- 保存路径只允许 `audios/<filename>.wav`。绝对路径、`~`、`..` 逃逸、其它目录和跨 Agent 路径都会被拒绝。
- 服务端只负责安全地持久化二进制 WAV，不使用 FFmpeg，也不解码、转码或修改裁剪源音频；源文件保持不变。

完整说明见 [iteration/20260726-4/USER_GUIDE.md](iteration/20260726-4/USER_GUIDE.md)。

---

## 迭代 20260726-5：画布文件保存

无限画布使用普通的 `.canvas` UTF-8 JSON 文件保存在当前 Agent 工作区中，继续复用受限的 `POST /api/edit?agentId=<agentId>&path=<relativePath>` 写入语义。

- 首次保存可直接写入尚不存在的相对 `.canvas` 路径；后续保存覆盖同一路径。页面只会提交无后缀自动补充后的 `.canvas` 路径或已带 `.canvas` 的路径，其他后缀会在请求前拒绝。页面负责在覆盖前向用户确认，服务端仍负责校验 Agent、工作区范围和符号链接边界。
- 服务端不解析或转换画布节点（含可选背景色）、图片和连线（含 `forward`、`reverse`、`both` 箭头方向与备注），只原样保存 JSON；绝对路径、`~`、`..` 逃逸、目录和工作区外目标仍会被拒绝。
- 未点击保存的画布仅存在于浏览器，服务端不会创建空文件。PNG/PDF 由浏览器生成后，会通过既有受限 `/api/edit` 写入当前 Agent 工作目录的 `canvas/`；目录不存在时自动创建，使用时间戳另存保留历史文件。服务端返回最终绝对路径，供页面复制到系统剪贴板；不新增画布专用导出接口。

完整说明见 [iteration/20260726-5/USER_GUIDE.md](iteration/20260726-5/USER_GUIDE.md)。

---

## 迭代 20260726-10：视频编辑依赖检查

视频预览进入编辑模式前，Site 会调用同源 `GET /api/ffmpeg/check`。接口只检查本机命令搜索路径中是否同时存在 `ffmpeg` 和 `ffprobe`，不执行安装命令、不创建文件，也不修改视频或 Agent 工作区。

主应用活动 `config/config.json` 必须包含：

```json
{
  "ffmpeg": {
    "check": 120,
    "install": "请安装 ffmpeg 和 ffprobe"
  }
}
```

`check` 是正整数，单位为小时；`install` 必须是非空字符串。配置缺失或无效时接口返回可直接展示的错误，不会使用默认值。仅当两个可执行文件都存在时，Integration 才将成功检查的时间保存在进程内存中，并在 `check` 时长内复用结果；重启 Integration 后缓存失效。依赖未安装、只找到其中一个或查找异常都不会被缓存。依赖缺失时，接口会把已校验的 `install` 文本返回给 Site，由用户确认后发送到当前 Chat。

## 迭代 20260726-6：视频切分另存为 MP4

Integration 提供 `POST /api/video_trim`，供 Site 在当前 Agent 工作目录内切分视频并另存为新文件。请求 JSON 为：

```json
{
  "agentId": "AgentId",
  "path": "media/source.mov",
  "start": 1.5,
  "end": 4.0
}
```

- `path` 必须是当前 Agent 工作目录内、允许预览的视频相对路径；绝对路径、`~`、`..`、目录、音频、跨 Agent 路径与符号链接逃逸都会被拒绝。
- `start`、`end` 必须是非负、以 `0.5` 秒为粒度的有效数值，且结束时间必须大于开始时间。
- 请求可选传入仅含文件名的 `outputName`，用于指定输出名称；未传入时使用带 `_trim` 和高精度时间戳的默认名。无论名称如何，成功时都会在当前 Agent 工作目录的 `videos/` 下创建新 `.mp4`；目录不存在时自动创建，响应的 `savedAs` 返回新文件绝对路径，供页面复制到系统剪贴板。源视频不会被写入、覆盖、删除或改名。
- 服务端使用 FFmpeg 重编码为 H.264 视频和 AAC 音频，以保证 0.5 秒精度并统一 MP4 封装；若 FFprobe 能读取源视频目标码率，会将其用于输出。由于精确重编码与统一格式，不能逐字节保留原编码、封装或码率。
- 服务端仅生成受控命令参数，在工作区内先写临时 MP4、成功后原子改名，并限制转码执行时间。缺少 FFmpeg/FFprobe、转码失败或超时时会返回 JSON 错误，不会留下最终文件。
- Windows 安装包的 WSL 安装流程会自动安装 `ffmpeg` 软件包，其中包含 `ffmpeg` 与 `ffprobe`；升级或修复安装时也会检测该依赖。

完整说明见 [iteration/20260726-6/USER_GUIDE.md](iteration/20260726-6/USER_GUIDE.md)。

---

## 迭代 20260726-7：新建录音 WAV 保存

Integration 提供 `POST /api/agent/audio?agentId=<agentId>&path=<relativePath>`，用于保存 Site 的“新增 → 音频”录音结果。请求体只包含标准 Base64 WAV 内容：

```json
{
  "content": "UklGRiQAAABXQVZF..."
}
```

- 路径必须是该 Agent 工作区内、以 `.wav` 结尾的 `audios/<filename>` 相对路径；`audios` 缺失时自动创建。绝对路径、`~`、`.` / `..` 逃逸、其它目录、跨 Agent 路径和符号链接逃逸都会被拒绝。
- 接口会严格解码 Base64，并校验 RIFF/WAVE、PCM `fmt ` 和非空 `data` 区块；截断、伪造或非 PCM 16-bit WAV 内容不会落盘。
- 录音只会在最终保存时写入。已存在的同名文件始终返回冲突，不会覆盖、删除或改名已有文件。
- 写入先发生在同一受限工作区内的临时文件，再原子创建最终文件；失败不会留下最终文件或工作区外临时文件。
- 服务端不使用 FFmpeg，也不对音频重采样、转码、降噪或修改内容。

完整说明见 [iteration/20260726-7/USER_GUIDE.md](iteration/20260726-7/USER_GUIDE.md)。

---

## 迭代 20260726-9：图片统一另存为 PNG

图片编辑继续复用受限的 `POST /api/edit`，不新增图片专用 HTTP 接口。页面以 `agentId`、`path=images/<filename>.png` 和 `saveAsNew=true` 提交 PNG Base64。

- 服务端仅在当前 Agent 工作区的 `images/` 下写入；目录不存在时自动创建。`saveAsNew=true` 统一由服务端在文件扩展名前追加高精度时间戳，生成的新 PNG 不会覆盖原图或历史文件。
- 返回的 `savedAs` 是最终文件的系统绝对路径，页面据此复制到系统剪贴板。
- PNG 内容按二进制 Base64 解码后写入，不进行文本转换或图像转码。绝对路径、`~`、`..`、目录、跨 Agent 路径和工作区外符号链接仍会被拒绝。

完整说明见 [iteration/20260726-9/USER_GUIDE.md](iteration/20260726-9/USER_GUIDE.md)。

---

## 迭代 20260727-1：Windows WSL Ubuntu 下载加速

Windows 安装包首次创建受管的 `deepright` WSL 发行版时，会要求选择一次 Ubuntu 下载来源：`1` 为 Microsoft 官方，`2` 为清华镜像。选择后整个流程自动完成，包括 Rootfs 下载、`wsl --import`、`deepright` 用户初始化、依赖安装、应用复制和启动；用户不需要手工下载、解压或执行 WSL 命令。

- Microsoft 官方分支优先通过 `wsl --install -d Ubuntu` 安装；失败时自动使用官方 WSL Rootfs 继续导入。
- 清华分支自动下载 Ubuntu 24.04 Base Rootfs，并将 APT 源自动替换为清华镜像：amd64 为 `https://mirrors.tuna.tsinghua.edu.cn/ubuntu/`，arm64 为 `https://mirrors.tuna.tsinghua.edu.cn/ubuntu-ports/`。`ubuntu.sources` 与传统 `sources.list` 都会被处理，修改前会生成 `.deepright.bak` 备份；清华源的更新或任一依赖安装失败时，会自动恢复官方源并重试，后续依赖继续使用官方源。
- 清华 Rootfs 未带 `sudo` 时，安装器会以 root 执行 APT 操作并自动安装 `sudo`，再继续设置 `deepright` 的免密 sudo。
- 内置 HTTPS 下载发生 TLS 或连接错误时，安装器会自动尝试 `curl.exe` 和 Windows BITS；清华镜像的全部 HTTPS 下载器均失败时，会自动回退到 Ubuntu 官方 WSL Rootfs，不使用 HTTP 下载。
- 已存在健康 `deepright` 时仅刷新应用文件；安装器不会操作用户已有的 `Ubuntu` 或其他非 `deepright` WSL 发行版。

完整说明见 [iteration/20260727-1/USER_GUIDE.md](iteration/20260727-1/USER_GUIDE.md)。

---

## 迭代 20260727-2：跨 Agent 附件路径

`POST /api/upload?agentId=<agentId>` 成功后返回绝对 `dest` 和相对于该目录的 `files`，供 Site 生成稳定的附件绝对路径；上传文件仍只写入指定 Agent 的 `tmp/`。`GET /api/workspace?agentId=<agentId>` 返回同一 Agent 的绝对工作区，供 Site 将附件路径安全换算为媒体预览所需的相对路径。

`GET/HEAD /api/media_preview` 的安全边界不变：请求必须携带目标 Agent 和该工作区内的相对媒体路径，绝对路径、跨 Agent 路径、路径逃逸和逃出工作区的符号链接都会被拒绝。

完整说明见 [iteration/20260727-2/USER_GUIDE.md](iteration/20260727-2/USER_GUIDE.md)。

---

## 迭代 20260727-3：Chrome 录屏 WebM 转 MP4

`POST /api/video_record_convert` 只服务于 Site 的“新增 → 录屏”保存链路。为兼容 H.264 编码，奇数宽高的录制会在右侧或底部补一个像素，不裁掉原始画面；若最终 MP4 同名或发生并发冲突，服务会在扩展名前自动追加时间戳：

```json
{
  "agentId": "AgentId",
  "path": "tmp/.screen-recording-<随机值>.webm",
  "outputName": "recording.mp4"
}
```

- 输入必须是当前 Agent 工作区 `tmp/` 内、符合专用临时命名规则的 `.webm` 文件；接口拒绝普通视频、绝对路径、路径逃逸、符号链接、目录、跨 Agent 路径和未知字段，因此不能作为任意文件转码接口使用。
- 输出名称必须是单个安全的 `.mp4` 文件名。输出固定新建在当前 Agent 工作区 `videos/`，同名文件返回冲突且绝不覆盖；成功响应的 `savedAs` 是最终绝对路径。
- 服务端完整读取该录制的可读取视频时间线，不按 0.5 秒粒度截断。FFmpeg 固定输出 H.264 视频、AAC 音频和 MP4 封装；没有音频时仍可生成视频。FFprobe 可读取时会用于确定视频目标码率。
- 转码先生成同目录临时 MP4，成功后原子创建最终文件。无论成功、失败、超时、依赖缺失还是输出冲突，临时输入 WebM 和临时 MP4 都会清理；失败不会留下最终 MP4。
- 运行环境仍需要 `ffmpeg` 与 `ffprobe`，均从受控运行环境查找；接口不执行安装命令。

完整说明见 [iteration/20260727-3/USER_GUIDE.md](iteration/20260727-3/USER_GUIDE.md)。

---

## 迭代 20260727-4：多轨 WAV 混音

`POST /api/audio_mix` 接收当前 Agent 工作区内的受限多轨工程，使用受控 FFmpeg filter graph 合成为双声道 WAV。每段音轨只能引用当前工作区内可由 FFprobe 解析的普通文件，并可声明裁剪、时间轴位置、`0.25–4×` 速率、有限循环、整体/左右声道音量、淡入淡出，以及均衡器、压缩器、混响、延迟四种效果器；任意命令、滤镜字符串、绝对路径和跨 Agent 路径都不接受。

`POST /api/audio_mix_preview` 使用相同的受限工程和校验生成临时 WAV 并以 `audio/wav` 返回，供混音浮层试听。该接口不写入或覆盖 `audios/`，在响应结束、取消或失败时清理临时文件。

- 输出名称必须是安全的单个 `.wav` 文件名，固定创建在当前 Agent 的 `audios/`。目录不存在时会创建；同名和并发冲突返回错误，绝不覆盖或自动改名。
- 采样率仅允许 `44100` / `48000`，位深仅允许 `16` / `24`，输出固定为立体声 PCM WAV。`savedAs` 返回最终绝对路径。
- 服务先生成同目录临时 WAV，再原子提交最终文件。参数、探测、依赖、转码或提交任一失败都会清理临时文件，不修改源文件，也不会留下最终 WAV。
- 该能力要求受控运行环境同时存在 `ffmpeg` 和 `ffprobe`，不会执行安装命令或提供通用转码入口。

完整说明见 [iteration/20260727-4/USER_GUIDE.md](iteration/20260727-4/USER_GUIDE.md)。

---

## 迭代 20260728-1：视频切分画面裁剪

`POST /api/video_trim` 可选接受白名单化 `crop`：`rect`、`ellipse` 或包含 3–48 个归一化点的 `polygon`。坐标必须在源画面比例范围内、形状必须有面积；补边色仅有 `black`（默认）和 `white`。未传 `crop` 时保持原有时间切分行为。

- 服务端仅从校验后的结构化几何数据生成 FFmpeg filter graph，选区内容等比缩放并居中到源画布，比例差与非矩形区域外用所选黑/白色填充；不接收滤镜、命令或客户端路径。
- 时间裁剪与画面裁剪在一次受控 H.264/AAC MP4 转码中完成；接口接受有限的实际媒体时长作为结束时间，即使该值不在前端 `0.5` 秒定位刻度上，因此整段视频可完整导出。输出保持源画布分辨率（H.264 仅会在奇数边向右/下补齐 1 像素），并为高分辨率画面提供最长 `15` 分钟的受控转码时间。文件仅另存当前 Agent 工作目录 `videos/`，同名不覆盖，失败会清理临时输出且源文件不变。

完整说明见 [iteration/20260728-1/USER_GUIDE.md](iteration/20260728-1/USER_GUIDE.md)。

---

## 迭代 20260728-2：虚拟文件系统最后修改时间

`GET /api/files` 的每个文件和目录条目现在都带有 `modifiedAt`，它是服务端文件系统最后修改时间的 Unix 毫秒时间戳。返回顺序固定为目录按名称升序、文件按最后修改时间降序（同一时间按名称升序）。原有的名称、类型、技能目录状态字段和按文件名前缀查询均不变。

Site 使用此字段显示目录和文件的排序，以及最近创建或修改的文件提示；Integration 不保存浏览器侧高亮、已悬停或已点击的状态。目录读取失败等情况仍沿用既有错误响应。

完整说明见 [iteration/20260728-2/USER_GUIDE.md](iteration/20260728-2/USER_GUIDE.md)。

---

## 迭代 20260728-3：视频音频剪辑

`POST /api/video_audio_edit` 接收当前 Agent 工作区的视频相对路径及结构化多轨工程，保留源视频画面，使用受控 FFmpeg graph 合成新的 AAC 音轨并封装新 MP4。工程音轨支持原视频第一音轨（可选）或工作区内新增音频，均可声明裁剪、时间轴位置、`0.25–4×` 速率、有限循环、整体/左右声道音量、淡入淡出和四种白名单效果器；接口不接受命令、滤镜字符串、绝对路径或输出目录。

`POST /api/video_audio_extract_to_audio` 仅接受当前 Agent 工作区内可预览视频的相对路径，并固定将第一音轨提取为 MP3 到 `audios/`。它不接受文件名、输出目录或 FFmpeg 参数；同名和并发竞争自动追加高精度时间戳，不覆盖已有文件或源视频。无音轨、FFmpeg/FFprobe 缺失或提取失败时不创建输出文件。

- 默认输出为 `videos/<源文件名>_edit.mp4`。调用方可提供安全的单个 `.mp4` 文件名；目录已有同名文件或发生并发竞争时，服务端自动在扩展名前追加高精度时间戳，响应以 `renamed` 标识改名，并始终不覆盖已有文件。
- 无原始音轨的视频可以仅使用新增音频导出。若最终没有可用音轨，或轨道范围超过视频时长，服务端返回错误而不创建输出。
- `POST /api/video_audio_edit_preview` 使用相同受限工程生成临时立体声 WAV 并以 `audio/wav` 返回，供前端与视频同步试听。接口不创建 `videos/` 内容；响应结束、取消或失败时清理临时文件。
- 输出先在受限工作区生成临时 MP4，再以原子创建提交最终文件；校验、探测、依赖、转码、超时或提交失败均清理临时文件，源视频与已有文件保持不变。运行环境须同时具备 `ffmpeg` 和 `ffprobe`。

完整说明见 [iteration/20260728-3/USER_GUIDE.md](iteration/20260728-3/USER_GUIDE.md)。

---

## 迭代 20260729-1：应用安装检查

Integration 从主应用活动 `config/config.json.install_app` 读取当前平台的应用列表、扫描间隔和会话请求模板。macOS 使用 `mac`，Windows／WSL 使用 `wsl`，普通 Linux 使用 `linux`；不支持 `--install_app` 参数，且服务启动不会写回或覆盖该对象；只会报告尚未安装的应用，不会执行安装。

`GET /install_app` 保持原有字符串数组响应；`GET /install_app?details=1` 额外返回 `apps`、`interval` 和 `content`，并且不缓存，以便下一周期及时识别刚安装的应用。

完整说明见 [iteration/20260729-1/USER_GUIDE.md](iteration/20260729-1/USER_GUIDE.md)。

---

## 迭代 20260729-2：快捷回复运行配置

`config/config.json` 可选配置 `shortcut` 字符串数组，例如：

```json
"shortcut": ["好的", "同意", "执行"]
```

`GET /api/runtime_config` 会在成功响应的受控 `config` 对象中透传该字段，供 Site 渲染最后一条已完成 SSE 响应的快捷回复列表。该接口不写入配置；字段不存在时保持省略。`provider`、模型密钥和其它未列入白名单的字段不会因为此扩展而暴露。

完整说明见 [iteration/20260729-2/USER_GUIDE.md](iteration/20260729-2/USER_GUIDE.md)。

---

## 迭代 20260730-1：迷你应用运行配置

`config/config.json` 可选配置 `miniapp.build` 和 `miniapp.function`。前者是含 `$name`、`$function` 的构建请求模板，后者是用户未填写任何功能时的默认描述。

`GET /api/runtime_config` 只读地受控透传完整 `miniapp` 对象，供 Site 在确认时读取最新模板。接口不读取 Agent 工作目录配置、不执行 CLI 或构建，也不扩大配置白名单；`provider`、模型密钥和其它非公开字段继续不会返回给浏览器。

完整说明见 [iteration/20260730-1/USER_GUIDE.md](iteration/20260730-1/USER_GUIDE.md)。

---

## 迭代 20260730-3：迷你应用参考文档自动恢复

主应用静态 `config/config.json` 的 `miniapp` 对象新增 `recover`，单位为分钟：

```json
"miniapp": {
  "build": "请使用 [SKILL:__internal_cli] 为 $name 的 $function 构建迷你应用",
  "function": "全部功能",
  "recover": 30
}
```

Integration 启动后会立即检查每个合法 Agent，之后每隔 `recover` 分钟检查一次。检查和恢复仅针对 `app/API.md`、`app/CANVAS.md`、`app/DESIGN.md`；缺失、类型不正确、内容不同或权限不同的单个文件才会从当前 `default-dir/app/` 的对应发布文档恢复。该来源与创建 Agent 时复制的来源相同，因此会保留构建时已替换的文档端口；其它 `app/` 文件和未变化文档不会被写入。

`recover` 必须是正整数。`miniapp` 或 `recover` 缺失、格式错误、为零或超过可表示范围时，该后台任务会禁用并记录日志，不使用隐式默认值。单个文件恢复失败不会中断其它文件或其它 Agent；符号链接逃出 Agent 工作目录会被拒绝并记录。`GET /api/runtime_config` 仍只读地透传完整 `miniapp` 对象，不会报告或修改恢复状态。

完整说明见 [iteration/20260730-3/USER_GUIDE.md](iteration/20260730-3/USER_GUIDE.md)。

---

## 上游 HTTP 超时、连接预热与健康状态

主应用静态 `config/config.json` 使用 `http.timeout.connect` 和 `http.timeout.read` 配置 Integration 的上游连接与 SSE 读取超时，单位均为毫秒。`--connect_timeout`、`--read_timeout` 分别覆盖对应配置。`read` 是 SSE 响应的空闲超时：每次收到数据后重新计时，连续无数据达到该时长才中断，不限制正常持续输出的总时长；普通聊天、模型配置测试和定时任务统一使用该值。配置缺失时 `read` 默认 `300000` 毫秒；显式配置必须是正整数。

`http.warmup.connection` 设置启动时预热并维持的连接数，`http.warmup.keepalive` 设置连接在 HTTP 空闲池中的保留时长，单位均为毫秒。Integration 启动后异步请求上游 `GET /health` 建立这些连接，并按 `http.heartbeat.retry` 的间隔（缺省 `15000` 毫秒）检查和补足；预热失败会记录日志并继续重试。聊天并发超出预热连接数量时会建立临时连接，响应结束后关闭。低功耗模式按顶层 `low_power` 系数计算连接数（向上取整，最少为 1），并将 keepalive 延长为 `(1 + low_power) × 基础值`。

页面按 `http.heartbeat.health` 毫秒间隔（缺省 `30000`）请求本地 `/api/health`；Integration 再通过上游 `GET /health` 判断远端服务，不使用可能阻塞的 `/cli/get`。本地接口请求失败时立即显示“本地应用已关闭”；远端连续 3 次探活失败时显示“远程服务无法连接”。`/api/heartbeat` 继续用于显示 cli-get 队列状态。以 `--low_power` 启动时页面默认开启节能模式，用户已保存的节能偏好优先；健康轮询直接遵循 `http.heartbeat.health`，不再叠加低功耗系数。

定时备忘录出现请求创建或转发失败、SSE 空闲超时、读取错误、非 2xx、业务异常，或者流结束时缺少 `data: [DONE]`，会记录异常聊天日志并将任务状态设为 `4`（失败）。失败是终态，不会被定时扫描自动重试；需要再次执行时可由用户显式创建新的运行任务。备忘录时间线、详情和查询结果都会显示“失败”，且可查看该任务已保存的会话记录。

完整说明见 [iteration/20260730-4/USER_GUIDE.md](iteration/20260730-4/USER_GUIDE.md)。

---

## 迭代 20260731-2：构建迷你应用参考文档

“构建迷你应用”支持一个默认收起的可选参考 Markdown 文档。用户可点击小型虚拟文件系统图标，在当前会话 Agent 的工作区内使用相同的目录浏览方式选择单个 `.md` 文件；也可展开字段后直接填写 `.md` 文件系统绝对路径。选择器不会读取文件内容或修改文件。取消、点击遮罩或按 `Esc` 会保留草稿，成功发送后清空。

静态 `config/config.json.miniapp` 新增 `reference` 模板，且 `build` 可使用 `$reference`。填写参考路径时，Site 先将 `reference` 内的全部 `$reference` 换成该绝对路径，再替换 `build` 内全部 `$reference`；不填写时，`build` 内的全部 `$reference` 置为空字符串。`GET /api/runtime_config` 继续只读透传完整 `miniapp` 对象。

完整说明见 [iteration/20260731-2/USER_GUIDE.md](iteration/20260731-2/USER_GUIDE.md)。

---

## 迭代 20260801-1：技能默认关闭

携带 `chatId` 的技能读取链路现在默认关闭全部技能。Integration 首次发现当前会话的直属 `SKILL.md` 目录时，会在共享 SQLite 中记录为关闭；因此 `GET /api/files?path=...&chatId=...` 会直接返回关闭状态，`GET /api/skills?agentId=...&chatId=...`、`@ 技能` 缓存、聊天元数据和 CLI 元数据都不会暴露未启用技能。

`POST /api/skill_state` 保持原请求格式：`disabled: false` 显式启用当前目录，`disabled: true` 关闭当前目录。状态表也会记录显式启用，因此刷新、重启或后续技能扫描不会覆盖用户选择；之后新发现的目录仍默认关闭。旧的关闭记录保持有效，旧会话中此前未记录的目录会在下一次读取时补齐为关闭。不带 `chatId` 的兼容技能读取仍返回完整列表。

完整说明见 [iteration/20260801-1/USER_GUIDE.md](iteration/20260801-1/USER_GUIDE.md)。

---

## 迭代 20260801-2：Whisper 音频转文字队列

Integration 新增 `GET /api/whisper/check` 与任务接口：`GET/POST /api/whisper/tasks`、`POST /api/whisper/tasks/cancel`、`POST /api/whisper/tasks/restart`、`POST /api/whisper/tasks/delete`、`GET /api/whisper/tasks/log`。任务列表支持按排队中、执行中、已完成、已取消、失败筛选，固定每页 5 条；失败或已取消任务均可删除其任务记录（不删除文件）。活动 `config/config.json` 的 `whisper.check`（正整数小时）和 `whisper.install`（非空安装请求）控制依赖检查与用户确认后的安装消息；接口会验证 `whisper` 命令可启动，并在 macOS 识别用户级 `~/Library/Python/*/bin/whisper` 安装位置，失效时返回安装请求，不会执行安装。Integration、`cmd`、`CLI_SANDBOX` 与 `cli/get` 的普通/沙箱任务均继承同一份规范化命令环境；该环境动态合并当前用户存在的 Python 用户级 `bin` 目录，不依赖硬编码的用户路径或 Python 版本，因此检查和实际执行解析的是同一份 `PATH`。

任务持久化到共享 SQLite，并按创建顺序在全部 Agent 间串行执行。每条任务保存一个受服务端白名单约束的转写场景：默认“中文会议”（`chinese_meeting`），另可选“专业转写”“低延迟”“批量处理”“CPU 轻量”和“中英技术”。场景会决定模型及安全的语言、温度、搜索宽度、上下文和提示词参数；场景与实际参数均写入任务日志。源音频和输出必须位于同一 Agent 工作区；创建接口只接受服务端可预览的音频相对路径，输出固定保存到工作目录下的 `whisper/`，优先使用与源音频同名的 `.txt`，已有同名文本或任务输出时自动追加时间戳，绝不覆盖。任务支持进度和日志持久化、取消、服务重启恢复排队，以及 CUDA、Apple MPS、CPU 的受控优先级回退；GPU 已探测可用但实际运行不兼容时，会自动用 CPU 再尝试一次。

完整说明见 [iteration/20260801-2/USER_GUIDE.md](iteration/20260801-2/USER_GUIDE.md)。

---

## 迭代 20260801-3：rembg 图片主体提取队列

Integration 新增 `rembg` 图片主体提取队列。活动 `config/config.json.rembg` 的 `check`（正整数小时）控制依赖检查缓存，`install`（非空文本）为缺少 `rembg` 时返回给页面的安装请求。`GET /api/rembg/check` 仅验证受控环境的 `rembg` 命令可启动，不执行安装。

图片任务持久化到共享 SQLite，支持查询、创建、取消、重新开始、失败或已取消任务删除和日志读取；状态为 `queued`、`running`、`completed`、`cancelled`、`failed`，列表支持状态筛选且固定每页 5 条。每条任务保存模型与 `alpha matting` 选择，默认模型为通用 `u2net`；未缓存的所选模型由 rembg 在任务执行时自动下载，实时下载过程写入日志。任务只接受当前 Agent 工作区内经内容验证的图片，使用受控的 `rembg i -m <模型> [--alpha-matting]` 串行执行，输出透明 PNG 到该 Agent 的 `images/`，默认命名为 `<源文件名>_subject.png`；冲突时自动追加时间戳，既有文件和源图片均不会被覆盖。

完整说明见 [iteration/20260801-3/USER_GUIDE.md](iteration/20260801-3/USER_GUIDE.md)。

---

## 迭代 20260801-4：VoxCPM 文字转语音队列

Integration 新增 `GET /api/voxcpm/check` 与文字转语音任务接口：`GET/POST /api/voxcpm/tasks`、`POST /api/voxcpm/tasks/cancel`、`POST /api/voxcpm/tasks/restart`、`POST /api/voxcpm/tasks/delete`、`GET /api/voxcpm/tasks/log`。活动配置 `config/config.json.voxcpm` 的 `check` 控制成功检查缓存，`install` 为缺失依赖时返回给页面的安装请求；服务不会执行安装，缺少命令时也不会创建任务。

每条任务仅接受当前 Agent 工作区中非空 UTF-8 文字文件；参考音色和表达风格 `control` 均可不填，且表达风格仅在未选择参考音色的自由生成模式下有效。文本预览入口提交的也只能是当前预览文件的工作区相对路径，服务端始终重新读取已保存文件而不信任浏览器展示内容。任务还持久化一个受控场景：均衡克隆（CFG 2、10 步）、质量优先（CFG 2.5、20 步、文字规范化与参考音频增强）、快速预览（CFG 1.5、4 步、文字规范化）、清晰增强（CFG 2、12 步、文字规范化与参考音频增强）、温暖叙述（CFG 2.5、15 步、增强及温和叙述控制）和轻快表达（CFG 2.5、15 步、文字规范化及轻快控制）。提供参考音色时执行受控 `voxcpm clone --text … --reference-audio …`，此时不会传入 `--control`；不提供时执行受控 `voxcpm design --text …`，可使用表达风格。自由生成的表达风格会折叠空白并限制为 240 个字符，作为一个 `--control` 参数值；填写后覆盖场景内置风格，未填写时再使用场景的内置风格。服务会探测 VoxCPM 所用 Python 环境：检测到 CUDA 或 Apple MPS 时优先指定该 GPU；该次 GPU 执行发生任何错误，都会以受控的 `--device cpu` 自动且仅重试一次，并保留两次输出及回退结果到日志。未检测到或无法验证 GPU 时直接使用 CPU。任务日志会显示参考音色是否选择、实际 `design`/`clone` 模式、场景参数及实际使用的表达风格。任务全局串行、持久化到 SQLite，支持筛选、分页、日志、取消、重新开始和失败或已取消记录删除。输出固定在当前 Agent `audios/`；单条任务使用请求名称，批量任务或任何冲突自动追加时间戳，既有文件和源文件均不会被覆盖。

完整说明见 [iteration/20260801-4/USER_GUIDE.md](iteration/20260801-4/USER_GUIDE.md)。

---

## 迭代 20260802-1：迷你应用调试运行配置

主应用发布包的 `config/config.json.miniapp.debug` 用于生成迷你应用修复请求，默认值为 `请修复 $path，问题是 $reason`。确认调试时，Site 重新读取运行时配置，将全部 `$path` 替换为所选 `app/` 中 HTML 文件的绝对路径，将全部 `$reason` 替换为修复原因和附件气泡文本；该模板必须是同时包含两个变量的非空字符串，否则页面不发送请求。

`GET /api/runtime_config` 继续只读受控透传完整 `miniapp` 对象，读取的是当前发布包配置，而非 Agent 工作目录。Integration 不执行修复命令、不创建调试任务、不访问浏览器传入路径，修复请求及附件仍沿用普通当前会话消息协议。发布时必须同步应用内配置和 Site 资源，并在修改后重新签名验证。

完整说明见 [iteration/20260802-1/USER_GUIDE.md](iteration/20260802-1/USER_GUIDE.md)。

---

## 迭代 20260802-3：RVM 视频主体提取

Integration 提供基于 Robust Video Matting 的持久化视频主体队列。`config/config.json.rvm.check` 为成功预检缓存小时数，`rvm.install` 为依赖缺失时发送至当前 Chat 的安装请求；服务端将该文案中的 `$workspace` 替换为当前页面 Agent 的工作目录。首选代码与模型分别位于 `$workspace/rvm/inference.py` 和 `$workspace/rvm/weights/rvm_mobilenetv3.pth`；同时兼容普通 `git clone` 产生的 `$workspace/rvm/RobustVideoMatting/inference.py`（模型优先使用 `$workspace/rvm/weights/rvm_mobilenetv3.pth`，再尝试克隆目录内的 `weights/`），以及工作区根层的同名克隆目录。预检与任务执行共享同一组有序脚本/权重候选；某组路径在预检或推理时不可用，会继续尝试下一组。为兼容新版 PyAV，Integration 以受控包装器在内存中转换帧率后再执行未修改的上游脚本，绝不写入下载的 RVM 代码。页面入口提交已选择的 Agent ID，服务端解析其工作目录后检查安装；流程不使用会话 UUID 或 VFS 路径。预检执行实际可用 Python 的 `inference.py --help`，成功结果只在进程内缓存，重启后自动失效；无需也不得设置 RVM 环境变量。

接口包括 `GET /api/rvm/check`、`GET/POST /api/rvm/tasks`、`POST /api/rvm/tasks/cancel`、`/restart`、`/delete` 及 `GET /api/rvm/tasks/log`。创建接口为每项视频保存场景：标准主体提取（默认，4 Mbps）、精细边缘提取（完整分辨率，8 Mbps）或快速主体提取（0.25 下采样，2 Mbps）；旧任务没有场景时按标准主体提取执行。任务只接受当前 Agent 工作区中的视频，固定输出到 `videos/<源文件名>_subject.mov`，并生成同名 MP4 预览副本；复制路径仍为透明 MOV，预览使用 MP4，预览中的透明区域填充为纯黑色。任一配对文件重名时自动使用同一时间戳，绝不覆盖源文件或已有输出。每个任务依次用 RVM 生成前景与 alpha 视频，再用 FFmpeg 合成为带透明通道的 ProRes 4444 MOV，随后将透明区域合成为纯黑背景并转码 H.264 MP4 预览副本。因此执行前会再次验证 FFmpeg 与 FFprobe。

在 macOS 上任务优先使用 Apple MPS，其他系统优先 CUDA；GPU/MPS 推理失败时会清理临时输出并自动从头以 CPU 重试一次。任务场景、状态、日志、取消、重新开始和失败或已取消记录删除均保存在共享 SQLite，刷新页面或重启服务不会丢失历史记录。

---

## 迭代 20260803-1：媒体任务重新开始与日志求助

VoxCPM、Whisper、rembg、Wav2Lip 与 RVM 的重启接口均支持失败和已取消任务。任务成功重新入队后会清空旧日志，不显示重新入队提示；原始参数与受控输出分配规则保持不变，新的日志从任务实际执行时开始。

`POST /api/task_help` 接收当前 Agent 的 `agentId`、固定任务类型和任务 ID。服务端验证归属后，将当前日志保存到该 Agent `tmp/` 中的 `<功能名>_YYYYMMDD_HHMMSS.log` 文件；同名时追加安全序号。它每次读取并校验 `config/config.json.seekHelp`，替换 `$function` 和包含日志绝对路径的 `$log` 文件气泡后返回消息文本，前端再将该文本发送至当前会话。

这五类媒体任务还共用 `config/config.json.modelTask.concurrence` 控制的全局等待队列。它是五类任务合计的并发上限，不是每种任务各自的上限；默认 `1` 表示同一时刻只执行一个模型任务。`modelTask.download` 控制单个运行时模型或资源下载的分段数，`modelTask.timeout` 控制每个分段或普通下载的读取无进度超时秒数，`modelTask.retry` 控制每个分段或普通下载失败后的额外重试次数，`0` 表示不重试。每次重试都有独立的连接响应、读取无进度和总时限。尚未取得名额的任务维持 `queued`，取得名额后才改为 `running`。修改配置后重启 Integration 生效；缺失或非法配置会使用安全默认值，并在服务日志中记录原因。

五类任务均已提供 CLI：`integration api whisper|rembg|voxcpm|wav2lip|rvm <check|list|create|cancel|restart|delete|log>`。各功能的 `--help` 列出工作区相对路径参数、模型/场景参数、公共队列语义、状态边界和命令案例；RVM 用 `--path` 与可重复 `--scenario` 创建任务，Wav2Lip 用顺序配对的 `--videoPath` 与 `--audioPath` 创建任务。完整 API 与案例见 `config/app/API.md`。

这五类任务的日志会逐次记录任务目的、实际使用的 Python/CPython 解释器和执行入口/脚本、服务端解析的输入绝对路径、最终输出绝对路径、实际模型/权重和具体参数。下载模型或运行时资源时会先检查 HTTP Range 并使用多线程分段断点续传，不支持时回退普通下载，主源失败后继续尝试备用源；日志会记录检查、回退、源切换、断点恢复、下载源、准备写入的绝对路径、进度及校验结果。失败结束时会记录具体原因和详细错误输出。

完整说明见 [iteration/20260803-1/USER_GUIDE.md](iteration/20260803-1/USER_GUIDE.md)。

完整配置与接口说明见 [iteration/20260802-3/USER_GUIDE.md](iteration/20260802-3/USER_GUIDE.md)。

---

## 迭代 20260802-4：Wav2Lip 人物视频对口型

Integration 新增 Wav2Lip 队列。`config/config.json.wav2lip.check` 控制成功检查缓存，`wav2lip.install` 是依赖缺失时发给当前 Chat 的请求；服务端会用页面提供的 Agent ID 解析工作目录并展开 `$workspace`。上游入口固定为 `$workspace/wav2lip/inference.py`，固定默认模型为 `$workspace/wav2lip/checkpoints/wav2lip_gan.pth`。只有两者非空并且实际执行 `inference.py --help` 成功才可用；不回退搜索环境变量、其它目录、模型或 Agent。下载的 Wav2Lip、模型和第三方包一律只读，兼容逻辑仅在 Integration 自身的子进程包装器中运行。

接口包括 `GET /api/wav2lip/check`、`GET/POST /api/wav2lip/tasks`、取消、重新开始、删除和日志接口。每条任务保存一个当前 Agent 工作区内的视频与音频配对，音频限定 WAV、MP3、M4A、AAC、FLAC 或 OGG，创建和执行都会用 FFprobe 再次验证媒体流，并确认 FFmpeg/FFprobe 已安装。输出固定为 `videos/<视频名>_lip_sync.mp4`，任何冲突均自动追加时间戳，绝不覆盖。任务使用固定 GAN 模型及受控的官方 Wav2Lip 参数；macOS 优先 MPS，其他系统优先 CUDA，失败时清理临时产物并仅用 CPU 从头重试一次，实际设备与回退原因写入日志。任务全局串行、可恢复、可取消；失败和已取消记录可删除而不会删除文件。

原始 Wav2Lip 在最终 FFmpeg 合成时没有引用音频和输出路径。Integration 会先在自身无空格的临时目录中映射这些文件，并固定以 `$workspace/wav2lip` 作为子进程工作目录，成功后才把 MP4 写入 Agent 的 `videos/`，从而避免 macOS `Application Support` 路径被截断及临时目录清理后的 `getcwd` 警告；下载的 Wav2Lip、模型和第三方依赖仍保持只读。

完整说明见 [iteration/20260802-4/USER_GUIDE.md](iteration/20260802-4/USER_GUIDE.md)。

Wav2Lip 执行中如识别到 PyTorch `unexpected EOF`，会将原始堆栈转换为“人脸检测模型缓存不完整或损坏”的持久化失败原因，并指引清理 `~/.cache/torch/hub/checkpoints/s3fd-619a316812.pth` 后重新执行；原始输出仍保留在任务日志中。

---

## 迭代 20260818-1：跨 Agent 媒体文件复制

`POST /api/media/copy` 只接受源 Agent、目标 Agent 和源工作区相对路径。服务端验证两个 Agent、文件类型及路径边界，仅复制图片、音频和视频；客户端提供的绝对路径不会参与解析。源与目标 Agent 必须不同。

目标副本保留源文件的相对目录，缺失目录自动创建；无同名冲突时保留文件名，冲突时在扩展名前追加时间戳，且不覆盖已有文件。该接口只复制，不移动或删除源文件；失败时清除未完成的目标文件。成功响应返回目标 Agent、相对路径和绝对路径，供页面更新文件气泡并重新打开预览。完整说明见 [iteration/20260818-1/USER_GUIDE.md](iteration/20260818-1/USER_GUIDE.md)。

---

## 迭代 20260827-1：按会话注入 OpenAI 历史

Integration 会为每个非空 `chatId` 的成功模型轮次单独保存 OpenAI Chat 兼容的 `user` 与 `assistant` 消息。每条消息带有 64 位毫秒时间戳 `created`：user 使用本地创建上游请求的时间，assistant 使用首次收到该轮 SSE 数据的时间；本次 user 消息也会在上游 `messages` 中带上 `created`。用户 `content` 保留原 JSON 值；assistant 历史只保存 SSE 完成后最终展示给用户的正文，排除思考快照、CLI 子任务、状态提示、文件变更和任务徽标等特殊包，并按重置及响应切换规则保留最终有效回答。

下次由同一 `chatId` 发起的普通页面会话、备忘录任务或 Connect 即时任务（包括飞书）会自动带上此前完成的历史。`config/config.json.history.retrieve` 是最多召回的完整轮数；一轮由一条 Query 和一条 Answer 组成。Integration 按 Query 的 `created` 时间戳选出最新轮次，并按旧到新注入上游 `messages`，每轮 Query 排在对应 Answer 前。请求开头连续的 `system`、`developer` 消息保持最前，本次请求消息位于最后。

只有 HTTP 成功、SSE 正常结束并包含 `data: [DONE]`、且能取得 assistant 文本的轮次才会写入历史。取消、网络失败、异常或不完整 SSE 不会进入下一次请求的上下文。该存储与 `/api/restore`、`/log_round` 使用的原始请求/SSE 日志分离，既有恢复和导出行为不变。完整说明见 [iteration/20260827-1/USER_GUIDE.md](iteration/20260827-1/USER_GUIDE.md)。
