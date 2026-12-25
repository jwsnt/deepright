### 第一性原则
+ 仅可以新增、更新或删除 `../../` 目录及其子目录下的文件和文件夹。
+ `mcp_list` 是当前 Agent 的运行时元数据，只在发往后端模型服务的请求中按需生成。

### 技术规范
+ 严格遵守整体设计文档：`../../../DESIGN.md`。
+ MCP 模块总需求和用户指南：`../../REQUIREMENT.md`、`../../USER_GUIDE.md`。
+ Integration 代理与 CLI 实现遵守 `../../../integration/REQUIREMENT.md` 中的二进制和 CLI 收口原则。
+ 不破坏现有 MCP 配置选择、握手、缓存和请求转发行为。

### 需求介绍

#### 目标
+ Integration 将聊天请求转发到后端模型服务时，读取该请求当前 Agent 的 MCP 服务列表，并在顶层 `metadata` 中增加 Agent 级别字段 `mcp_list`。
+ `metadata.mcp_list` 与 `metadata.plugins_dir`、`metadata.mcp` 等字段同级。
+ 列表值必须是 JSON 字符串，而不是嵌套 JSON 数组。下游如需遍历列表，应先解析该字符串。

#### 生效场景
+ 居中对话框的模型请求。
+ 备忘录任务，以及由同一任务转发链路处理的飞书和邮件任务。
+ 每个请求均使用实际发送该请求的 Agent；不同 Agent 不得共用另一 Agent 的 MCP 服务列表。

#### Agent 与配置选择
+ Agent 名称取自最终转发 metadata 中的 `agentId`。居中对话框未提供 `agentId` 且扫描结果恰好只有一个 Agent 时，沿用现有 MCP metadata 逻辑，使用该唯一 Agent；无法确定当前 Agent 时不添加 `mcp_list`。
+ 按 `integration mcp list --agent <Agent名称>` 的配置选择规则加载列表：先验证 Agent 目录存在；使用 Agent 工作目录中的 `mcp.json`；仅当 Agent 目录存在且该文件不存在时回退到全局 `mcp.json`。
+ Agent 不存在、Agent 配置存在但无法读取或解析、全局配置无法读取或解析时，视为读取失败，不添加字段。
+ 运行时直接复用 Integration 内部 MCP 列表读取逻辑，不启动 CLI 子进程，也不依赖 Integration 的本机 `/api/mcp/call` 路由。

#### 列表内容与格式
+ 列表内容与 `integration mcp list --agent <Agent名称>` 一致，按配置服务名升序排列。每项包含 `name` 和 `description`。
+ `name` 是 `mcp.json` 中 `mcpServers` 的服务配置名；`description` 优先采用该服务配置中非空的 `instructions`，否则读取 MCP 握手中的 `instructions`。现代协议通过 `server/discover` 握手，Legacy 协议通过 `initialize` 握手。
+ 序列化后将整个数组编码为 `metadata.mcp_list` 的字符串值。例如：
```json
{
  "metadata": {
    "agentId": "cfg",
    "plugins_dir": "/path/to/plugins",
    "mcp_list": "[{\"name\":\"mcp-8000\",\"description\":\"一个字符测试服务\"}]"
  }
}
```
+ 该字段只出现在顶层 `metadata`。不得将其放入 `metadata.agents[]`，不得展开为嵌套数组，也不得改变列表项结构。

#### 空值、错误及请求来源控制
+ MCP 服务列表为空时，不添加 `metadata.mcp_list`。
+ 配置读取或 JSON 解析失败、Agent 不存在、握手失败、任一服务导致列表读取整体返回错误，均视为读取失败；不附加部分结果。
+ 每次准备上游请求时先删除请求 metadata 中已有的 `mcp_list`，再按当前 Agent 重新生成。不得把客户端传入的同名字段当作可信列表透传。
+ 不因 MCP 列表读取失败而中止模型请求；请求继续转发，只是不带 `mcp_list`。
+ 列表只在构造上游请求时加入，不写入 Agent 配置、任务数据库或聊天历史。

#### 缓存
+ 复用 `integration mcp list` 的服务说明缓存策略，不另建内存缓存或另一套有效期。
+ 缓存有效期由应用资源配置 `config/config.json` 的 `mcp.interval` 控制，单位为秒；缺少 `mcp` 或 `interval` 时默认 60 秒，非法、非正数或超范围的间隔使用默认值。`mcp` 存在但不是对象或启动配置无法读取时，按列表读取失败处理。
+ 有效缓存命中时直接使用缓存列表，未命中或过期时通过现有 MCP 代理逻辑刷新。
+ 缓存落在所选 `mcp.json` 同目录的 `mcp-cache/` 中，并按全局配置和 Agent 作用域隔离。Agent 缺少自身配置并回退全局配置时，仍使用该 Agent 独立的缓存作用域。
+ 配置内容变化（包括服务名或 `instructions` 变化）按现有配置指纹逻辑清理对应缓存，之后按当前配置重新读取。

### 常驻 MCP 连接池
+ Integration 常驻服务在运行期间持有 MCP session；全局配置和每个 Agent 分别隔离连接池。Agent 作用域由 Agent 根目录与名称共同确定。
+ `config/config.json` 的 `mcp.connections` 为每个 Agent 的每个 HTTP MCP 服务指定独立 session 数，缺省为 1，有效范围为 1 到 64；每个实际发往远端的请求在该池中等概率随机选择 session。stdio MCP 服务始终只有一个 session 和一个子进程。
+ 常驻服务收到 `integration mcp` CLI 请求时，CLI 通过 Integration 已有 HTTP listener 的 `/api/mcp/call` 路由转发操作，复用相应作用域的连接池；`--agent` 和 `--agent-dir` 一并传给该路由。此路由不新增监听端口。
+ Integration 未运行或该路由不可用时，CLI 在自身进程中一次性连接服务，并在命令结束时关闭 session、HTTP client 或 stdio 子进程。
+ `mcp.interval` 同时控制磁盘列表缓存有效期和常驻服务的配置检查周期。CLI 请求也会检查当前配置。配置变化时只关闭被删除或连接配置发生变化的服务；其他服务保留原有 session。HTTP pool 数变化时按新值扩容或缩容。应用退出时关闭所有全局及 Agent 连接池。
+ 每次服务连接池建立或关闭时记录日志，包含时间、Agent、服务名、HTTP/stdio 传输类型和建立或关闭的连接数。

### 实现位置与调用要求
+ MCP 列表读取复用 `integration/mcp_manager.go` 中的直接列表逻辑及其磁盘缓存。
+ 普通聊天在 `handleChatCompletions` 合并请求 metadata 后，根据最终 Agent 注入 `mcp_list`。
+ 备忘录、飞书和邮件任务在 `cronExecuteOnce` 构造最终模型请求 metadata 时，根据任务的 `AgentID` 注入 `mcp_list`。
+ 两条调用链均使用相同的注入规则；不得仅在普通聊天链路生效。

### 撰写手册
+ 在本目录 `USER_GUIDE.md` 记录字段位置、字符串格式、Agent 配置选择、缓存行为、失败行为和检查方式。

### 其他要求
+ 本文件记录需求与技术约束，不在需求文档中放置实现代码。
