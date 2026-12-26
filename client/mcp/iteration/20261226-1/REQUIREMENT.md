# Iteration 20261226-1：MCP 系统环境参数

## 目标与范围

为 MCP 调用补充系统环境上下文。Integration 的 MCP CLI 在调用方没有显式指定系统环境参数时，使用 Integration 当前有效的系统环境值；调用方显式指定的单项参数优先。Streamable HTTP MCP 服务通过请求头接收这些值，stdio MCP 服务不使用 HTTP 请求头。

本迭代沿用 MCP 既有传输规则：device ID 仍使用 mcp-device 请求头；本迭代增加的 language、region、brand、model 使用各自的 mcp-* 请求头，不放入 MCP 方法参数或聊天请求 metadata。

## 需求逻辑

- 支持 language、region、brand、model 四项值。有效值来源于 Integration 启动时读取的系统信息及用户通过系统环境设置保存的覆盖值。
- Integration mcp 支持 --language、--region、--brand、--model。未在命令行中出现的参数采用对应有效系统值；显式提供的参数只覆盖该字段，其他字段仍按各自规则取值。
- 非空值按原值发送。字段没有有效值时省略对应请求头；显式参数传入空值时也不发送该字段。
- HTTP 请求头映射如下：

| CLI 参数 | Streamable HTTP 请求头 |
| --- | --- |
| --language | mcp-language |
| --region | mcp-region |
| --brand | mcp-brand |
| --model | mcp-model |

- 系统环境参数适用于 integration mcp 发起的各类 MCP 方法，包括列表、读取、调用和获取方法，并由 Streamable HTTP transport 加到本次调用相关的远端请求中。若该次 CLI 调用需要新建一次性连接，其初始化请求也使用本次上下文；已有持久会话不会因单次调用重新连接。
- 命令行参数优先于 mcp.json 中同名配置请求头；运行时 mcp-device 仍由 Integration 的有效 device ID 决定。
- stdio 服务没有 HTTP transport，因此忽略这些请求头上下文，不向子进程标准输入或环境变量注入它们。
- --chat、--conversation、--system 等已有上下文参数保持原有行为。integration mcp --help 必须将 --chat、--conversation、--language、--system、--region、--brand、--model 明确标注为可选参数；同时说明省略四项系统参数时使用有效系统值。

## 技术方案

- Integration 启动时探测系统语言、系统设置的国家/地区、操作系统品牌和可读取的设备型号；运行时从复用的 SQLite 键值设置表 integration_persistent_settings 读取 system_environment.language、system_environment.region、system_environment.brand、system_environment.model 覆盖值。
- 有效值按单字段合并：用户覆盖值优先，其次为启动探测值。检测不到且没有覆盖值时为空，不构造请求头。
- MCP CLI 解析器通过检查 flag 是否实际出现来区分“未指定”与“显式空值”，然后把每项最终值写入本次 MCP 调用上下文。Integration 的本地 CLI 到服务调用仅传递调用上下文数据；mcp-* 请求头只在远端 Streamable HTTP transport 发出。
- MCP proxy 将调用上下文合并到远端 HTTP 请求。调用上下文与 mcp.json 中同名 header 冲突时调用上下文优先；mcp-device 仍使用单独的运行时 device ID 提供器并覆盖配置中的同名 header。
- 与上下文请求头有关的列表缓存身份应包含最终请求头集合，避免不同语言、地区、品牌或型号上下文复用不匹配的列表结果。

## 验收标准

- integration mcp --help 展示四个新增参数及省略时使用系统有效值的说明。
- 不指定四个参数时，Streamable HTTP 请求分别携带可用的 mcp-language、mcp-region、mcp-brand、mcp-model。
- 显式指定一个或多个参数时，只覆盖对应字段；未提供字段继续使用有效系统值。
- 某项没有有效值或显式传入空值时，不发送该项请求头；非空值保持原样。
- 请求上下文覆盖 mcp.json 中同名 header，mcp-device 仍由 Integration 当前有效 device ID 覆盖。
- stdio MCP 服务不接收上述 HTTP 请求头。
- 不同有效上下文的列表请求不会共用错误的缓存结果。

## 实现边界

- integration/mcp_cli.go：参数解析、帮助文本、默认值和显式参数优先级。
- integration/mcp_manager.go：调用上下文转为 mcp-* 请求头并传递到 MCP proxy。
- integration/mcpproxy/proxy.go：远端 Streamable HTTP 请求头合并和请求缓存上下文。
- integration/environment_settings.go、integration/system_metadata.go：有效系统环境值读取。
