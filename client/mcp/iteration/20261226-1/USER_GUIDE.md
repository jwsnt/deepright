# MCP 调用的系统环境参数

Integration 的 MCP CLI 会将系统环境上下文传给 Streamable HTTP MCP 服务。支持系统语言、系统设置的国家/地区、操作系统品牌和设备型号。

## 默认值和命令行覆盖

未写某项参数时，Integration 使用当前有效值：用户在系统环境设置中保存的自定义值优先；没有自定义值时使用 Integration 启动时探测到的值。只显式指定的字段会被覆盖。

例如：

~~~sh
integration mcp --method tools/list --server sample
integration mcp --method tools/list --server sample --region US
~~~

这些上下文参数都是可选参数。第二条命令只把 region 指定为 US；language、brand 和 model 仍使用当前有效系统值。运行 integration mcp --help 可查看全部参数。

## HTTP MCP 服务

非空值通过 Streamable HTTP 请求头发送：

| 参数 | 请求头 |
| --- | --- |
| --language | mcp-language |
| --region | mcp-region |
| --brand | mcp-brand |
| --model | mcp-model |

例如，系统语言为 zh-CN、国家/地区为 CN、品牌为 mac、型号可读为 MacBook Pro 时，未传入显式参数的请求会携带：

~~~http
mcp-language: zh-CN
mcp-region: CN
mcp-brand: mac
mcp-model: MacBook Pro
~~~

没有探测值也没有自定义值的字段会省略。显式传入空值也会省略对应请求头。显式 CLI 参数会覆盖 mcp.json 中同名的请求头配置；mcp-device 仍由 Integration 提供的当前 device ID 管理。

这些值属于 MCP 远端 HTTP 请求上下文，不会放入 MCP 方法参数，也不会作为本地管理请求的 HTTP 请求头。

## stdio MCP 服务

stdio 不使用 HTTP transport，因此没有 mcp-language、mcp-region、mcp-brand 或 mcp-model 请求头。上述系统参数对 stdio 服务不生效。
