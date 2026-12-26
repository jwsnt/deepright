# 系统环境信息与转发

Integration 和 Proxy 会在进程启动时读取设备环境信息，并在转发请求时将有效值放入顶层 `metadata`。支持的字段如下：

| 字段 | 含义 | 示例 |
| --- | --- | --- |
| `language` | 系统首选语言 | `zh-CN` |
| `region` | 系统设置的国家/地区，不通过 IP 推断 | `CN` |
| `brand` | 操作系统家族 | `mac`、`windows`、`linux` |
| `model` | 系统可读取到的设备型号 | `MacBook Pro` |

例如：

```json
{
  "metadata": {
    "deviceId": "existing-device-id",
    "language": "zh-CN",
    "region": "CN",
    "brand": "mac",
    "model": "MacBook Pro"
  }
}
```

普通聊天请求、Integration 发往上游的 `/cli/get` 请求，以及 Proxy 发往上游的聊天请求都会带上能取得的字段。某项既没有系统检测值也没有用户自定义值时，该键会省略。Integration/Proxy 会以当前进程的有效值覆盖请求中的同名字段。

## 编辑环境值

在设置面板顶部找到 deviceId 图标右侧的系统环境图标。打开后通过“+ 添加变量”添加要自定义的属性，填写值后点“保存”。保存后该属性立即覆盖启动时的检测值，并写入复用的 SQLite 键值设置表。一个服务实例修改后，另一个服务实例会在后续读取环境值时同步共享表中的覆盖内容。

删除某项并保存会清除它的用户覆盖值，之后恢复使用服务启动时检测到的值。取消或关闭浮层会丢弃未保存的编辑并回到设置页。未添加的属性保持自动检测值。

设置 API 为 `GET/PUT /api/system_environment`。GET 返回 `detected`（启动检测值）、`overrides`（自定义值）和 `effective`（最终值）；PUT 请求对象整体替换覆盖项。例如：

```json
{
  "language": "zh-CN",
  "region": "CN"
}
```

没有列出的属性会删除其自定义覆盖值。

## MCP 环境参数

MCP 调用未指定 `--language`、`--region`、`--brand`、`--model` 时，会使用有效系统值，并分别传到 MCP Streamable HTTP 服务的 `mcp-language`、`mcp-region`、`mcp-brand`、`mcp-model` 请求头。显式 CLI 参数优先，例如：

```sh
integration mcp --method tools/list --server sample --region US
```

这里的系统环境信息通过 MCP 请求头传递，不属于 `/v1/chat/completions` 请求体 metadata。stdio MCP 服务没有 HTTP 请求头。

## 查询指定 Agent 环境

```sh
integration env --agent demo-agent
```

命令逐行输出非空的 `key=value`。可能出现的键为：

```text
workspace=/path/to/agent/workspace
origin=http://localhost:8080
mcp=/path/to/agent/mcp.json
language=zh-CN
region=CN
brand=mac
model=MacBook Pro
```

`origin` 使用当前 Integration 服务端口；`mcp` 与 Agent metadata 使用相同的 MCP 配置路径。没有可用值的键不输出；此命令不输出 `sandbox_path`。

可通过 `--name` 只查询一个键。支持 `workspace`、`origin`、`mcp`、`language`、`region`、`brand` 和 `model`；未知名称会返回参数错误。例如：

```sh
integration env --agent demo-agent --name brand
```

如果有值，输出示例为 `brand=mac`；该项没有值时不输出内容。
