# Iteration 20261226-2：系统环境值、转发 metadata 与 Agent 环境命令

## 第一性原则

Integration 应为真实模型服务提供稳定的系统环境上下文：默认使用服务启动时探测的值，允许用户自定义覆盖；显式 MCP CLI 参数拥有最高优先级。值缺失时不发送空值。此功能只修改 Integration 及相关文档，不修改 Java 代码。

## 需求

### 系统环境值及优先级

- 支持 language（系统首选语言）、region（操作系统或系统区域设置中的国家/地区）、brand（windows、mac、linux）、model（操作系统可读取的设备型号）和 timezone（系统时区，使用 IANA 标识）。
- region 必须从操作系统区域设置或 locale 信息取得，不得根据 IP 地址推断。
- model 按各操作系统可提供的信息获取。不同系统及硬件可能返回产品名称、型号名称或型号标识，不要求跨平台使用统一格式。系统无法提供时保持缺省。
- 探测到的语言地区按 locale 形式规范化（例如 zh_CN 转为 zh-CN），region 优先规范化为两位大写国家/地区代码。用户覆盖值按输入文本去除首尾空白后保存。
- Integration 启动阶段探测并缓存默认值。设置变更不会重新探测系统默认值。
- Integration 与 Proxy 复用 SQLite 键值表 integration_persistent_settings 保存用户覆盖。键为 system_environment.language、system_environment.region、system_environment.brand、system_environment.model、system_environment.timezone。
- 每项有效值分别计算：用户覆盖值优先于启动探测值。删除覆盖后恢复该项启动探测值；两者均无值时省略该字段。

### 持久化及设置 API

- 提供 GET/PUT /api/system_environment。
- GET 返回 detected、overrides、effective 三组对象，分别表示启动探测值、当前用户覆盖值、按优先级合并后的值。
- PUT 接收五个允许属性组成的完整覆盖集合；未出现在对象中的属性以及空字符串代表删除该属性的覆盖。字段必须是字符串，不接受未知属性；region 接受任意字符串；language、brand、model 非空值只能包含 ASCII 英文字母和数字；timezone 必须是可读取的 IANA 时区标识，例如 Asia/Shanghai，不接受 CST 等缩写。
- 更新应先在事务中替换 system_environment. 命名空间下的现有键，再保存非空值；成功后立即刷新当前进程缓存。
- Integration 和 Proxy 共享同一 SQLite 设置表。另一服务进程从共享表读取最新覆盖后更新本地有效值，不要求重启。

### 请求 metadata

- Integration 转发至真实模型服务的聊天请求，以及 Integration 发出的 /cli/get 请求，必须在请求 JSON 顶层 metadata 中加入有效的 language、region、brand、model 和 timezone；system_environment.timezone 的有效值写入 metadata.timezone。
- 这些键与 deviceId 同级。示例：

~~~json
{
  "metadata": {
    "deviceId": "existing-device-id",
    "language": "zh-CN",
    "region": "CN",
    "brand": "mac",
    "model": "MacBook Pro",
    "timezone": "Asia/Shanghai"
  }
}
~~~

- Integration 的有效值覆盖请求 metadata 中同名的调用方值；没有有效值时删除同名字段，不发送空字符串或 null。其他 metadata 内容及 deviceId 保持原有处理。
- 用户覆盖经共享 SQLite 持久化后，Integration 与 Proxy 都应将各自读到的有效值用于模型请求。

### integration env 命令

- 新增 integration env --agent NAME [--name KEY]。
- --agent 用于 Agent 环境查询，NAME 为 Agent 名称；仅查询邮件配置（--name email）或系统时区（--name timezone）时可省略。
- 不指定 --name 时，依次输出可取得的 workspace、origin、mcp、git、git_data、knowledge、language、region、brand、model、timezone，每项一行 key=value；邮件插件已启动时，在这些字段后追加已填写的 email_address、email_pop3、email_smtp、email_password。
- workspace 输出指定 Agent 的工作区路径，与 Agent metadata 中的 workspace 使用同一 Agent 根目录和名称解析。
- origin 为当前 Integration 服务地址，格式为 http://localhost:<port>，端口使用 Integration 当前配置。
- mcp 输出指定 Agent 的 MCP 配置文件路径；从 Agent metadata 的 MCP 路径解析结果取得，输出键名为 mcp。
- git 输出 metadata.git 中的 Git 可执行文件路径；每次查询实时获取，不使用 Agent metadata 缓存。
- git_data 输出指定 Agent 目录下 data 子目录的路径，格式为 workspace/data；该路径由 Agent 目录计算，不要求 data 目录已经存在。
- knowledge 输出 Agent metadata.knowledge.path 中的知识库路径，键名为 knowledge；与 workspace、mcp 路径一起从 Agent metadata 加载并缓存。
- 系统值使用与 Integration 模型转发相同的有效值。
- --name 可选值为 workspace、origin、mcp、git、git_data、knowledge、language、region、brand、model、timezone、email。指定普通字段后仅输出该项；值为空时不输出。查询 timezone 时 --agent 可省略。
- --name email 仅在邮件插件 email 已启动时读取已保存配置，并按序逐行输出非空的 email_address、email_pop3、email_smtp、email_password；email_address 使用插件字段 email，其余输出键使用同名插件字段。插件未启动或字段未填写时不输出对应行。邮件配置只能通过本机请求获取，不能经远程 HTTP 请求读取。
- 不支持 sandbox_path。未知 --name、空 --name、缺少 Agent 参数（邮件凭据和系统时区查询除外）或多余位置参数应报参数错误。Agent 不存在或无法读取时应返回错误。
- 常驻 Integration 服务运行时，integration env 应请求服务端生成结果并复用其进程内启动探测缓存；服务未运行或不支持该接口时，CLI 可回退到本地查询。

## 技术方案

### 系统探测与缓存

- 系统探测在 Integration 进程启动时完成并缓存。运行时有效值由探测快照与 SQLite 覆盖合并。
- 品牌由运行时平台标识归一化为 windows、mac 或 linux。
- macOS 使用系统语言列表与 AppleLocale 读取语言和地区；型号优先读取 system_profiler 提供的产品或型号名称，必要时回退到 sysctl 型号标识。系统返回值可能类似 MacBook Pro，具体名称由 macOS 和设备决定。
- Windows 使用用户语言列表、区域设置/地理位置和计算机系统型号信息。
- Linux 使用 LANGUAGE、LC_*、LANG 和系统 locale 配置文件，并从 DMI 或设备树读取型号。
- timezone 从系统时区配置或系统时区链接读取；Windows 时区映射为 IANA 标识。只接受 IANA 时区名，不回退到 CST 等缩写；系统无法提供时保持空值。
- 系统命令或系统文件无法提供值时保留空值；不猜测或通过网络推断。

### 存储、API 与调用链

- 设置写入复用 integration_persistent_settings，不新建独立环境变量表。五个覆盖值使用 system_environment. 前缀，并通过事务整体替换。
- 启动时预热探测和覆盖缓存。当前进程保存后立即刷新缓存；其他服务进程通过共享表重新读取覆盖值。
- GET 返回 {status: 0, detected: {...}, overrides: {...}, effective: {...}}。PUT 成功后返回更新后的同结构；请求只接受单个 JSON 对象。
- Integration 在真实模型请求最终序列化前，将 metadata 中五个受管理字段替换为有效值；/cli/get 走相同规则。
- integration env 首次需要 workspace、mcp 或 knowledge 时加载指定 Agent metadata，并缓存所需的 workspace、mcp、knowledge 路径；后续查询复用该缓存，不重复扫描 skills、刷新 Git 和插件信息。Agent 根目录、工作区、MCP 配置或 mcp.json 文件版本变化时使用新的缓存项。language、region、brand、model、timezone 每次从常驻服务当前有效值读取。
- CLI 优先将原始参数发送至本机 Integration 的 /api/integration/env，由常驻服务进程使用自身的探测快照处理；连接失败或旧服务返回 404 时沿用本地查询路径。

## 验收标准

- 用户自定义某一字段后，仅该字段覆盖启动检测值，其他字段仍使用各自探测值。
- 删除并保存覆盖值后，该字段恢复启动探测值；默认值也不可用时不输出、不发送该字段。
- Integration 普通模型转发与 /cli/get 的最终请求 JSON 均在顶层 metadata 中带有有效字段，且 language、region、brand、model、timezone 与 deviceId 同级。
- 调用方提供的同名字段由 Integration 有效值替换；没有有效值时同名字段被省略。
- 系统环境设置 API 返回并更新 detected、overrides、effective；未知键或非字符串值被拒绝。
- integration env --agent NAME 输出非空 key=value 行，键名包括 workspace、origin、mcp、git、git_data、knowledge、language、region、brand、model、timezone；邮件插件已启动时还包含非空邮件配置，不包含 sandbox_path。
- integration env --name timezone 无需 --agent，仅输出非空的 timezone=<IANA 时区标识>。
- integration env --name email 不要求 --agent；邮件插件未启动或字段为空时不输出该字段，插件启动后只输出已填写的 email_address、email_pop3、email_smtp、email_password。
- integration env --agent NAME --name git_data 仅输出 git_data=<Agent目录>/data。
- integration env --agent NAME --name brand 仅输出 brand=值；brand 无值时没有标准输出。
- integration env --agent NAME --name knowledge 仅输出 knowledge=metadata.knowledge.path；metadata 不含知识库路径时没有标准输出。

## 相关实现位置

- integration/system_metadata.go：操作系统值探测及 metadata 注入。
- integration/environment_settings.go：SQLite 覆盖、缓存和设置 API。
- integration/env_cli.go：integration env 参数解析和输出。
- integration/env_cli.go、integration/main.go：integration env 的本机服务查询接口、Agent metadata 缓存及 CLI 回退逻辑。
- integration/mcp_cli.go、integration/mcp_manager.go、integration/mcpproxy/proxy.go：MCP CLI 默认环境值与请求头传递。
- integration/main.go：设置 API 路由及模型请求链路。
