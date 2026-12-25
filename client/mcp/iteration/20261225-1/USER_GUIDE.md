# MCP 常驻连接池使用指南

## 功能说明

Integration 常驻服务会保留远端 MCP 会话，让多次独立执行的 `integration mcp` 命令复用握手和连接。连接池按全局配置、Agent 根目录、Agent 名称和 MCP 服务名隔离。

Integration 未运行时，CLI 仍可直接连接 MCP 服务；每条命令建立本次需要的会话，并在命令结束时关闭。此模式不需要额外启动本机代理。

## 配置连接数

在应用资源目录的 `config/config.json` 中设置 `mcp.connections`：

```json
{
  "mcp": {
    "interval": 30,
    "connections": 3
  }
}
```

- 缺少 `connections` 时默认为 `1`。
- 合法值为整数 `1` 到 `64`；其它值会导致 MCP 配置读取失败。
- 该值设置 Integration 常驻服务中每个 Agent 的每个 HTTP MCP 服务所持有的独立 session 数。
- stdio 服务固定使用一个 session 和一个子进程，不受 `connections` 影响。
- 修改应用包内静态 `config/config.json` 后，按 Integration 的配置发布规则重新发布/重启应用；远端 `mcp.json` 更新由常驻 MCP 管理器周期检查。

`interval` 仍以秒为单位，并控制列表缓存有效期和 Integration 常驻 MCP 配置检查周期。当前例子中的 `30` 表示最多每 30 秒检查一次；每次本机 MCP CLI API 请求也会检查配置。

## MCP 服务配置与 Agent 隔离

服务连接定义在所选 `mcp.json` 的 `mcpServers` 中。例如 HTTP 服务：

```json
{
  "mcpServers": {
    "search": {
      "type": "http",
      "url": "http://127.0.0.1:8000/mcp",
      "headers": {
        "Authorization": "Bearer YOUR_TOKEN"
      }
    }
  }
}
```

stdio 服务示例：

```json
{
  "mcpServers": {
    "local-tools": {
      "command": "local-mcp-server",
      "args": ["mcp"],
      "env": {
        "API_TOKEN": "YOUR_TOKEN"
      }
    }
  }
}
```

未指定 Agent 时使用全局 `mcp.json`。指定 `--agent NAME` 时，先确认 Agent 目录存在，再使用该目录内的 `mcp.json`；文件缺失时回退全局配置。Agent 不存在或 Agent 配置无效时返回错误，不回退。`--agent-dir DIR` 可指定 Agent 根目录；相对路径以执行 CLI 时的当前目录解析。

Agent 的连接池和缓存作用域按 Agent 根目录及名称共同隔离。同名 Agent 若位于不同的 `--agent-dir`，也不会共用 session。Agent 回退到全局 `mcp.json` 时仍保持 Agent 自己的连接池。

全局 `mcp.json` 的平台默认路径和完整配置规则见 [MCP 远程代理使用手册](../../USER_GUIDE.md) 与 [Integration 远程 MCP 代理指南](../../../integration/USER_GUIDE.md#远程-mcp-代理)。

## 请求如何使用 HTTP session

每个 HTTP 服务会创建 `mcp.connections` 个独立 MCP session，每个 session 单独握手并保留自己的 MCP 会话状态。每次实际发往远端的请求，Integration 都会从该 Agent 对应服务的 session 池中等概率随机选择一个 session。因此不会固定使用池中的第一条连接，也不按 Agent、工具或 CLI 进程建立粘滞关系。

随机选择有概率让连续请求落在同一条 session 上；随机不保证任意短时间内每条连接的请求数完全一致。缓存命中的 `tools/list`、`prompts/list`、`resources/list` 和 `mcp list` 不访问远端，所以不会选择 session。`tools/call` 不缓存，每次调用都会选择一个 session。

stdio 服务每个 Agent 只启动一个 session/子进程。Integration 常驻时，多条 CLI 命令复用同一子进程；Integration 未运行时，每条 CLI 命令会启动并在结束时关闭自己的子进程。

## CLI 连接方式

Integration 常驻服务运行时，普通 `integration mcp` 操作和 `integration mcp list` 通过现有 Integration HTTP listener 的 `POST /api/mcp/call` 路由转发。该路由不新增端口；默认 Integration 端口为 `8080`，自定义端口沿用当前 Integration 配置。命令中的 `--agent` 和 `--agent-dir` 会传给常驻服务，用于选择正确配置和连接池。

```bash
# 列出全局 MCP 服务
./integration mcp list

# 查询指定 Agent 的服务和说明
./integration mcp list --agent cfg

# 查看全局服务的工具
./integration mcp --method tools/list --server search

# 通过指定 Agent 的 HTTP session 池调用工具
./integration mcp --method tools/call --server search \
  --param '{"name":"search","arguments":{"query":"MCP"}}' \
  --agent cfg
```

若 Integration 未运行，或本机服务没有 `/api/mcp/call` 路由，CLI 会回退到一次性直连。一次性模式下，一个 `tools/call` 命令只为所选服务建立一个 HTTP session；`mcp list` 缓存未命中或过期时，为每个待列出的服务建立一个 session，命中缓存时不连接服务。命令结束或收到终止信号时，会关闭本次建立的 session、HTTP idle connections 和 stdio 子进程。一次性模式不会按 `mcp.connections` 创建整个池。

## 配置更新与关闭

Integration 常驻服务在启动时加载全局服务，并在首次使用某个 Agent 时按需建立 Agent 连接池。常驻 MCP 管理器按 `mcp.interval` 检查配置；CLI 经本机 API 请求时也会检查一次。

- 删除服务或更改 HTTP URL/header、stdio command/args/env、transport 等连接配置时，只关闭受影响服务的旧连接并按新配置建立连接。
- 未变化服务继续使用原 session。只修改服务 `instructions` 时刷新说明缓存，但保留 transport session。
- `mcp.connections` 增大时只补建缺少的 HTTP session；减小时只关闭超出的 session。stdio 仍保持一个 session。
- 配置文件暂时无法读取或解析时会记录错误并保留现有连接。Agent 目录被删除后，其 Agent 连接池会在配置检查时关闭。
- Integration 退出时关闭全部全局及 Agent HTTP session 和 stdio 子进程。

远端 `mcp.json` 的修改通过 CLI 请求检查或 `mcp.interval` 周期检查发现；如果没有新 CLI 请求，连接回收最迟发生在下一次配置检查周期内。

## 日志与缓存

每次成功创建或关闭/缩减连接池时，Integration 日志记录带时区的时间、Agent 名称（全局池为 `global`）、服务名、HTTP/stdio transport、opened/closed 事件和本次实际建立或关闭的连接数。日志不会包含 HTTP header 或 stdio env 的值。可在 Integration 日志中搜索 `[mcp]` 查看连接池事件。

列表缓存仍写入实际选中的 `mcp.json` 同目录下的 `mcp-cache/`。全局缓存使用 `global.json`；Agent 缓存按 Agent 根目录和名称摘要区分。Agent 回退到全局配置时，缓存仍保存在 Agent 独立作用域。配置指纹文件保存在缓存目录中，通过所选配置路径、文件存在状态、修改时间、大小和 SHA-256 检查变更。工具、prompt、resource 列表缓存过期后通过已有 session 请求远端；`mcp list` 的说明读取当前 session 保存的握手结果。session 和 stdio 进程只保存在 Integration 运行时，不写入缓存文件。

## 实现参考

- [HTTP/stdio session 池与随机分配](../../../integration/mcpproxy/proxy.go)
- [全局和 Agent 连接池管理](../../../integration/mcp_manager.go)
- [CLI 本机 API 复用及一次性回退](../../../integration/mcp_cli.go)
- [Integration API 路由与管理器装配](../../../integration/main.go)
