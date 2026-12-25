# Agent MCP 列表转发说明

Integration 将模型请求转发到后端时，会按当前 Agent 读取 MCP 服务名称和说明。读取成功且列表非空时，服务列表以 `metadata.mcp_list` 字段附加到转发请求中。

## 字段格式

`mcp_list` 是 JSON 字符串，与 `plugins_dir`、`mcp` 等字段同级。它的字符串内容是一个服务数组：

```json
{
  "model": "example-model",
  "metadata": {
    "agentId": "cfg",
    "plugins_dir": "/path/to/plugins",
    "mcp_list": "[{\"name\":\"mcp-7999\",\"description\":\"服务说明\"},{\"name\":\"mcp-8000\",\"description\":\"一个字符测试服务\"}]"
  }
}
```

下游程序读取时需要先读取 `metadata.mcp_list` 字符串，再将字符串解析为 JSON 数组。成功列表中每项包含：

- `name`：该 Agent 生效的 `mcp.json` 中的服务配置名称。
- `description`：服务配置中的非空 `instructions`；未配置时使用 MCP 握手返回的说明。

现代协议 `2026-07-28` 从 `server/discover` 响应读取握手说明；Legacy 协议从 `initialize` 响应读取。服务配置中的非空 `instructions` 优先于两种握手响应中的说明。

如需展示列表，可用以下命令查看同一 Agent 的服务描述：

```bash
./integration mcp list --agent cfg
```

命令会输出 JSON 数组，例如：

```json
[
  {
    "name": "mcp-8000",
    "description": "一个字符测试服务"
  }
]
```

注意：CLI 的输出是 JSON 数组；转发请求中的 `metadata.mcp_list` 是该数组序列化后得到的 JSON 字符串。

## Agent 配置和缓存

列表使用当前请求的 `agentId`。先读取 Agent 工作目录自己的 `mcp.json`；Agent 目录存在但文件不存在时，使用全局 `mcp.json`。Agent 不存在或配置读取失败时视为读取失败，不会因读取列表而中断模型请求。

读取列表复用 `integration mcp list` 的磁盘缓存。缓存位于实际使用的 `mcp.json` 同目录下的 `mcp-cache/`，按 Agent 作用域隔离；有效期由 `config/config.json` 中的 `mcp.interval` 控制，单位为秒，缺少该值时默认为 60 秒。缓存过期后，在下一次转发时重新读取服务说明并更新缓存。

## Integration 常驻连接池

Integration 常驻服务运行时，会按全局配置及 Agent 作用域保持 MCP session。Agent 作用域由 Agent 根目录和 Agent 名称共同区分，避免不同 Agent 共用连接。

在 `config/config.json` 中，`mcp.connections` 设置每个 Agent 的每个 HTTP MCP 服务建立的独立 session 数，缺省为 1，有效范围为 1 到 64；每次实际发送到远端的 HTTP 请求都会从池中等概率随机选择一个 session。缓存命中的列表请求不访问远端，也不选择 session。stdio 服务固定使用一个 session 和一个子进程。

多次独立执行 `integration mcp` CLI 时，如果 Integration 服务在运行，CLI 会通过 Integration 已有的 HTTP listener 调用 `/api/mcp/call`，复用连接池，不需要额外端口。`--agent` 与 `--agent-dir` 会传给常驻服务，以选择正确的配置和连接池。Integration 未运行或没有此 API 路由时，CLI 会在本次进程内建立一次性连接，并在命令结束时关闭它。

`mcp.interval` 同时控制缓存有效期和常驻服务的配置检查周期；每次 CLI 操作也会检查配置变化。删除服务或修改服务连接配置后，受影响的连接会关闭；未改变的服务继续复用原 session。修改 HTTP pool 数量时会调整对应池的大小。Integration 退出时会关闭所有池及其 stdio 子进程。建立和关闭连接池的日志会记录时间、Agent、服务、传输类型和连接数。

## 字段何时省略

以下情况不会向上游添加 `metadata.mcp_list`：

- 当前 Agent 无法确定。
- MCP 服务列表为空。
- Agent 不存在，或所选配置文件无法读取、无法解析。
- 任一 MCP 服务握手失败，导致列表读取返回错误。

注入前会清除请求中已有的 `mcp_list`，因此上游拿到的是 Integration 根据当前 Agent 和当前 MCP 配置生成的值，不会沿用客户端提交的旧值。

## 生效的转发场景

- 居中对话框的模型请求。
- 备忘录任务。
- 飞书和邮件任务。

这些场景在构造发往后端模型服务的请求时，都会依据实际任务 Agent 重新读取或命中该 Agent 的 MCP 列表缓存。

## 相关文档

- MCP 模块总手册：[`../../USER_GUIDE.md`](../../USER_GUIDE.md)
- MCP 模块总需求：[`../../REQUIREMENT.md`](../../REQUIREMENT.md)
- Integration 代理实现：[`../../../integration/mcp_manager.go`](../../../integration/mcp_manager.go)
