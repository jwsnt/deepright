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
