# MCP 资源模板与连接恢复指南

## 支持的 MCP 方法

`integration mcp` 是 MCP 协议代理工具，支持 Streamable HTTP 和 stdio 服务。CLI 将 `--method` 映射到 MCP JSON-RPC `method`，将 `--param` 映射到对应的 `params` 对象；`--server` 选择 `mcp.json` 中配置的服务名。

每个服务可在其 `mcp.json` 配置项中设置连接和读取超时，单位为毫秒：

```json
{
  "mcpServers": {
    "sample": {
      "type": "http",
      "url": "http://127.0.0.1:8000/mcp",
      "timeout": {
        "connect": 1000,
        "read": 60000
      }
    }
  }
}
```

Agent 调用优先读取 Agent 自己的 `mcp.json`；该文件不存在时按现有规则读取全局 `mcp.json`。每个服务缺少的 timeout 字段分别回退到应用 `config/config.json` 的 `mcp.timeout`：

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

服务配置的字段优先级高于全局默认。例如服务只配置 `timeout.connect` 时，`timeout.read` 单独从 `config.json` 取得。只对缺少或为 `null` 的字段执行回退；服务项显式提供的无效值会直接报错，不由全局默认掩盖。两处都没有有效值的字段会报错，该服务不会连接或执行请求；超时必须是正整数。

以下示例中的 `sample` 是 `mcpServers` 中的服务别名。将 `CURRENT_AGENT` 替换为当前 Agent 名称：

```bash
# 列出当前 Agent 的工具
./integration mcp --method tools/list --server sample --agent CURRENT_AGENT

# 调用工具；--param 是 MCP tools/call 的 params 对象
./integration mcp --method tools/call --server sample \
  --param '{"name":"string_length","arguments":{"text":"你好"}}' \
  --agent CURRENT_AGENT

# 列出 prompts，并获取 prompt 模板渲染结果
./integration mcp --method prompts/list --server sample --agent CURRENT_AGENT
./integration mcp --method prompts/get --server sample \
  --param '{"name":"string_length_prompt","arguments":{"text":"你好"}}' \
  --agent CURRENT_AGENT

# 列出静态 resources
./integration mcp --method resources/list --server sample --agent CURRENT_AGENT

# 列出 resource templates
./integration mcp --method resources/templates/list --server sample --agent CURRENT_AGENT

# 填入模板变量后，用 resources/read 读取展开后的 URI
./integration mcp --method resources/read --server sample \
  --param '{"uri":"mcp-test://modern/items/42"}' \
  --agent CURRENT_AGENT
```

MCP prompt 模板没有单独的 `templatePrompt` RPC：通过 `prompts/list` 查找，并通过 `prompts/get` 传入 `name` 和可选 `arguments` 获取。Resource template 通过 `resources/templates/list` 查找；有分页时可在 `--param` 中传 `cursor`。将返回的 `uriTemplate` 变量展开后，使用 `resources/read`，参数名为 `uri`。MCP 没有 `resources/get` 方法。

## Resource template 测试服务

测试资源位于 `right-framework/src/test/resources/mcp/integration/`。三组测试服务都提供 `resources/templates/list`，并可用 `resources/read` 读取模板生成的内容：

| 服务 | URI template | 展开后读取 URI | 返回文本 |
| --- | --- | --- | --- |
| Modern Streamable HTTP | `mcp-test://modern/items/{item_id}` | `mcp-test://modern/items/42` | `modern resource template: item_id=42` |
| Legacy Streamable HTTP | `mcp-test://legacy/items/{item_id}` | `mcp-test://legacy/items/42` | `legacy resource template: item_id=42` |
| Modern stdio | `mcp-test://stdio/items/{item_id}` | `mcp-test://stdio/items/42` | `stdio resource template: item_id=42` |

各服务还提供 `string_length_prompt`。调用 `prompts/get` 时，响应文本分别带有 `modern`、`legacy` 或 `stdio` 标记；静态 resource 也以相同标记标识来源。HTTP 服务回显请求 headers，stdio 服务没有 HTTP headers。

## 列表缓存

`resources/templates/list` 与 `tools/list`、`prompts/list`、`resources/list` 使用相同的磁盘缓存策略。缓存键包含服务、服务配置、方法及规范化后的 params；因此不同 `cursor` 页使用不同缓存结果。缓存按当前 `mcp.json` 的全局或 Agent 作用域保存在同目录的 `mcp-cache/` 中。

命中有效缓存时，代理直接返回结果，不发起远程请求、不选择连接池 session，也不启动 stdio 子进程。缓存过期后，在下一次相应列表请求时才连接服务并刷新；`mcp.interval` 是缓存有效期和常驻配置检查周期，单位为秒，不是调用超时。`tools/call`、`prompts/get` 和 `resources/read` 不使用列表结果缓存。

## 远端 session 关闭或重启

常驻 Integration 会观察 session 是否结束。发现 `connection closed` 或 `session not found` 时，代理关闭并替换受影响 Agent、受影响 MCP 服务的失效 session，未变化的服务继续使用原 session。

重建 session 后，列表方法、`prompts/get` 和 `resources/read` 最多自动重试一次。`tools/call` 不会自动重放：远端可能已经执行工具，只是响应在连接断开时丢失。当前调用会返回错误，后续调用可使用重建后的 session。

## MCP 调用超时

`timeout.connect` 限制建立可用 MCP session 的过程，包括 HTTP TCP/TLS 连接、stdio 子进程启动、Modern `server/discover` 或 Legacy `initialize` 握手，以及失效后的重连。

`timeout.read` 限制连续没有响应数据的时间。读取到新数据后重新计时；远端持续返回数据的长调用不会因为超过一个固定总时长而结束。HTTP Streamable 响应和 stdio 输出都使用该规则，等待 HTTP 响应头也受读取超时限制。超时会结束当前读取并回收失效 session。安全读取方法在重建后最多重试一次；`tools/call` 不自动重放，避免远端已经执行时重复产生副作用。

CLI 探测本机 Integration API 时的 `500ms` 只限制本机 HTTP 连接的 TCP 拨号。`/api/mcp/call` 与 Integration 现有 HTTP listener 共用端口，没有新增端口；该 500ms 不影响远端 MCP timeout。

## CLI 帮助

`integration mcp`、`integration mcp help` 或 `integration mcp --help` 可查看英文方法映射和调用示例。支持的方法为 `tools/list`、`tools/call`、`prompts/list`、`prompts/get`、`resources/list`、`resources/templates/list` 和 `resources/read`。

## Site API 来源

Site 通过当前 HTTP(S) 页面来源访问本机 API。页面没有 HTTP(S) 来源时，不会尝试固定的 `http://localhost:8080` 回退地址，也不会启动额外 listener。
