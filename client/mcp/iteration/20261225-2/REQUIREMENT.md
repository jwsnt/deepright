### 第一性原则

+ 在现有 MCP 代理边界内补充 MCP 资源模板列表，不改变 HTTP 与 stdio 两种传输的连接生命周期。
+ MCP RPC 方法名和参数遵循服务端协议；CLI 仅把 `--method` 和 `--param` 映射为 JSON-RPC `method` 与 `params`。
+ 列表缓存命中时直接返回磁盘结果，不选择 session、不连接远端，也不启动 stdio 子进程。
+ 连接失效恢复只重试可安全重复的读取请求；工具调用等可能产生副作用的请求不得自动重放。
+ 不增加 Integration HTTP 监听端口；连接和读取超时由所选 MCP 配置按字段确定，不能静默退回无期限调用。

### 技术规范

+ 遵守 MCP 模块总需求：`../../REQUIREMENT.md`。
+ 用户操作与配置规则参考：`../../USER_GUIDE.md`。
+ Integration MCP 代理实现位于：`../../../integration/mcpproxy/proxy.go`、`../../../integration/mcp_cli.go`。
+ 测试服务位于：`../../../../right-framework/src/test/resources/mcp/integration/`。

### 需求介绍

#### MCP 方法支持与字段映射

+ `integration mcp --method METHOD --server NAME [--param JSON] [--agent CURRENT_AGENT]` 支持：
  + `tools/list`
  + `tools/call`
  + `prompts/list`
  + `prompts/get`
  + `resources/list`
  + `resources/read`
  + `resources/templates/list`
+ `--method` 对应 MCP JSON-RPC `method`；`--param` 对应该方法的 `params` 对象，不是完整 JSON-RPC 报文。
+ `--server` 选择当前所用 `mcp.json` 的 `mcpServers` 中同名服务。
+ 所有示例和调用均允许使用 `--agent CURRENT_AGENT` 选择当前 Agent；省略 Agent 的全局配置选择规则沿用 MCP 模块已有规则。
+ Prompt 模板使用 MCP 已有的 `prompts/list` 和 `prompts/get`。协议没有单独的 `templatePrompt` 方法。
+ Resource template 使用 `resources/templates/list` 列出。客户端以返回的 `uriTemplate` 填入变量，再将展开后的 URI 传给 `resources/read`；读取方法名是 `resources/read`，不是 `resources/get`。
+ `resources/templates/list` 接受可选的 `cursor` 分页参数，并经 Go MCP SDK `ClientSession.ListResourceTemplates` 调用远端服务。

#### 资源模板列表缓存

+ `resources/templates/list` 的成功响应纳入现有列表磁盘缓存，与 `tools/list`、`prompts/list`、`resources/list` 使用相同的有效期规则。
+ 缓存键由服务名、完整服务配置、MCP 方法和规范化后的 params JSON 组成；不同 cursor 的分页请求使用不同缓存项。
+ 缓存保存到实际选中的 `mcp.json` 同目录 `mcp-cache/` 下，并遵守全局与 Agent 作用域隔离规则。Agent 回退到全局配置时仍使用该 Agent 自己的缓存作用域。
+ 缓存有效时直接返回已缓存的 MCP 结果，不向服务发请求。缓存未命中、过期或结果无效时，才选择可用 session 并向服务请求；成功结果写回缓存。
+ 缓存过期按下一次相同方法请求被动刷新，不由计时器主动请求远端。
+ `tools/call`、`prompts/get`、`resources/read` 不纳入列表结果缓存。

#### 失效 session 恢复

+ 常驻代理监视 MCP ClientSession 的结束状态。配置刷新或请求前发现 session 已结束时，移除并关闭失效 session，释放对应 HTTP idle connection；HTTP 连接关闭后可由代理按配置重新建立 session。
+ MCP 方法调用返回 Go SDK `mcp.ErrConnectionClosed` 或 `mcp.ErrSessionMissing` 时，代理关闭并替换当前 Agent、当前服务的失效 session。未受影响的服务及其 session 保持不变。
+ 新 session 建立成功后，以下读取类方法最多自动重试一次：`tools/list`、`prompts/list`、`resources/list`、`resources/templates/list`、`prompts/get`、`resources/read`。
+ `tools/call` 遇到失效 session 时可以重建连接供后续请求使用，但当前工具调用不自动重放，以避免远端已执行、仅响应丢失时产生重复副作用。
+ 重新握手失败或读取类方法重试失败时，当前命令返回错误；后续请求仍可再次触发连接恢复。
+ 连接建立和恢复使用服务解析后的 `timeout.connect`，不再使用固定 20 秒 deadline。该值限制完整握手/连接建立，不是 MCP 方法调用的整体超时时间。

#### 超时配置与实际调用边界

+ 对每个当前选中的 MCP 服务，先读取该服务所在的 `mcp.json` 服务项 `timeout.connect` 和 `timeout.read`；Agent 调用使用 Agent 自己的配置文件，Agent 文件缺失而回退全局文件时使用全局文件中的服务项。
+ 每个缺少的超时字段独立从应用 `config/config.json` 的 `mcp.timeout` 读取。服务级值优先，未配置的字段单独回退；两处均无法提供某字段的有效值时，返回带服务名和字段名的配置错误，禁止连接或调用该服务。一个服务超时无效不影响其它服务。
+ `timeout.connect`、`timeout.read` 都是正整数毫秒。非整数、零、负数或超出可表示范围的值属于无效配置；有效服务级字段覆盖默认配置中对应字段。
+ `timeout.connect` 覆盖 HTTP TCP/TLS 连接、stdio 子进程启动以及完整的 MCP 会话初始化握手（Modern `server/discover` 或 Legacy `initialize`）；session 恢复和重新建立也使用同一连接超时。
+ `timeout.read` 是读取空闲超时，而不是整次调用的固定总时限。远端连续没有返回数据达到该时长时，当前响应读取取消，失效 session 被回收；后续收到响应数据会重新计时。HTTP Streamable 响应正文和 stdio 输出都遵循此规则，HTTP 等待响应头也受读取超时限制。
+ 读取超时导致 session 失效时，安全读取方法可在重建后最多重试一次；`tools/call` 不重放当前请求，只为后续调用重建 session。CLI 收到 interrupt 或 SIGTERM 时仍会取消请求。
+ CLI 尝试联系本机 Integration 常驻服务时，`500ms` 仅用于本机 HTTP API 的 TCP 拨号；它不是远端 MCP 请求的超时时间。该 API 与 Integration 现有 HTTP listener 共用端口，路径为 `POST /api/mcp/call`，不新增监听端口。
+ `mcp.interval` 仍然表示列表缓存有效期和常驻 MCP 配置检查周期，单位为秒；它不是请求超时。

#### 测试服务用例

+ Modern Streamable HTTP、Legacy Streamable HTTP 和 Modern stdio 三组测试服务均暴露：`string_length` 工具、`string_length_prompt` prompt、静态 resource，以及参数化 resource template。
+ 三组服务的 prompt 通过 `prompts/list` 和 `prompts/get` 验证，并在返回文本中用 `modern`、`legacy` 或 `stdio` 标记服务来源。
+ 三组服务的模板通过 `resources/templates/list` 列出，之后以 `resources/read` 读取展开的 URI：

| 测试服务 | Resource template | 示例读取 URI | 预期文本 |
| --- | --- | --- | --- |
| Modern HTTP | `mcp-test://modern/items/{item_id}` | `mcp-test://modern/items/42` | `modern resource template: item_id=42` |
| Legacy HTTP | `mcp-test://legacy/items/{item_id}` | `mcp-test://legacy/items/42` | `legacy resource template: item_id=42` |
| stdio | `mcp-test://stdio/items/{item_id}` | `mcp-test://stdio/items/42` | `stdio resource template: item_id=42` |

+ HTTP 测试服务保留请求 header 回显行为；stdio 没有 HTTP header。
+ 测试服务目录的 `README.md` 说明 prompt、静态 resource、resource template 及脚本启动方式。

#### CLI 帮助

+ `integration mcp help`、`integration mcp --help` 和未带子命令的 `integration mcp` 输出英文帮助。
+ 帮助说明这是支持 Streamable HTTP 或 stdio 服务的 MCP 协议代理工具，并列出协议方法与参数映射。
+ 帮助示例统一使用 `sample` 作为服务别名，使用 `--agent CURRENT_AGENT` 显式表示当前 Agent；resource 模板示例使用 `resources/templates/list` 后再以 `resources/read` 读取。
+ 帮助需明确不存在独立 prompt-template RPC，且 resource 读取方法为 `resources/read`。

#### Web 页面 API 来源

+ Site 的本机 API 请求目标取当前 HTTP(S) 页面来源；当页面没有 HTTP(S) 来源时不再回退到固定的 `http://localhost:8080`。
+ standalone tour 的来源不可用时不构造固定 localhost URL。
+ 此变更不创建或启动备用 listener。

### 验收要求

+ CLI 可将 `resources/templates/list`、分页 `cursor` 和结果正确映射到远端 MCP SDK 方法，成功响应按列表规则缓存。
+ 缓存命中不连接服务；参数或服务配置变化会命中对应独立缓存键。
+ HTTP 和 stdio 连接关闭后，读取类方法可在重建 session 后最多重试一次；工具调用不会被代理自动重放。
+ 服务级与全局默认 timeout 按字段优先级解析；任一必需字段无法得到有效毫秒值时，该服务不得执行远程操作。
+ `timeout.connect` 覆盖连接、stdio 启动和完整握手；`timeout.read` 按连续无数据时间计时并在新数据到达后重置。
+ 超时关闭 session 后，安全读取方法至多重试一次，`tools/call` 不重放；`mcp.interval` 和本机 API 拨号 timeout 不替代远端 MCP timeout。
+ 三组测试服务都能列出并读取对应 resource template，prompt 与文本结果包含各自的传输标记。
+ CLI 帮助输出为英文并包含全部受支持方法的映射示例。
+ Site 无 HTTP(S) 来源时不请求固定 `localhost:8080`。
+ MCP API 继续与现有 Integration HTTP listener 共用端口。

### 实现位置

+ `../../../integration/mcpproxy/proxy.go`：协议方法映射、列表缓存、session 状态检查、连接重建及安全重试。
+ `../../../integration/mcpproxy/timeout.go`：HTTP/stdio 读取空闲超时、超时取消和受管 stdio 子进程生命周期。
+ `../../../integration/mcp_cli.go`：MCP CLI 英文帮助和协议调用参数映射。
+ `../../../site/index.html`：本机 Site API 来源解析。
+ `../../../../right-framework/src/test/resources/mcp/integration/`：三组 HTTP/stdio 测试服务及其说明。

### 撰写手册

+ 在本目录 `USER_GUIDE.md` 提供方法使用示例、resource template 工作方式、超时边界和测试服务返回值。
