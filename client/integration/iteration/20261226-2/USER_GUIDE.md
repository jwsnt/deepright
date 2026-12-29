# Integration 系统环境值与 Agent 环境查询

## 系统环境值

Integration 支持以下环境字段：

| 字段 | 含义 | 说明 |
| --- | --- | --- |
| language | 系统首选语言 | 使用操作系统提供的首选语言值 |
| region | 国家/地区 | 使用系统区域或 locale 信息，不根据 IP 推断 |
| brand | 操作系统品牌 | windows、mac 或 linux |
| model | 系统型号 | 使用操作系统能够读取的设备型号；不同平台的名称格式可能不同 |
| timezone | 系统时区 | 使用 IANA 时区标识，例如 Asia/Shanghai；不使用 CST 等缩写 |

服务启动时会探测并缓存默认值。用户可以在设置页顶部 deviceId 图标右侧的系统环境图标中添加自定义值。自定义值会持久化，优先于启动探测值；只编辑某一项不会改变其他项的默认值。删除某项并保存后，该项回退到启动探测值。默认值也不可用时，该字段会从请求中省略。

Integration 服务正在运行时，integration env 会请求该常驻服务并复用其启动探测缓存。首次需要 workspace 或 mcp 时会读取目标 Agent metadata，后续查询会复用缓存；服务未运行或版本不支持该接口时，CLI 会在本地查询。

Integration 转发的聊天请求及 /cli/get 请求会在 JSON 顶层 metadata 中携带有效字段，与 deviceId 同级：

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

设置中的 `timezone` 值会覆盖请求 metadata 中的 `timezone` 字段。

Integration 的有效值会覆盖请求中同名的系统字段；其他 metadata 按既有流程保留。

## 设置 API

GET /api/system_environment 返回启动探测值 detected、持久化自定义值 overrides 和最终生效值 effective。

PUT /api/system_environment 用完整对象替换当前覆盖集合。例如：

~~~json
{
  "language": "zh-CN",
  "region": "CN"
}
~~~

以上请求会设置 language 和 region 覆盖，并删除未列出的 brand、model、timezone 覆盖。传入空字符串也会删除该字段覆盖。允许的键只有 language、region、brand、model、timezone，值必须是字符串；region 接受任意字符串，language、brand、model 非空值只能包含 ASCII 英文字母和数字；timezone 必须是有效的 IANA 时区标识，例如 Asia/Shanghai。设置由 Integration 和 Proxy 复用的 SQLite 键值表保存。

## MCP CLI

integration mcp 的 --language、--region、--brand、--model 在未指定时采用当前有效环境值；显式参数覆盖对应单项。Streamable HTTP MCP 服务收到的请求头分别为 mcp-language、mcp-region、mcp-brand、mcp-model。没有可用值的字段不发送。stdio MCP 服务不使用 HTTP 请求头。

通过 integration mcp --help 查看参数说明。MCP 具体传递规则见 MCP 迭代用户指南。

## 查询 Agent 环境

~~~sh
integration env --agent demo-agent
~~~

命令按行输出可取得的 workspace、origin、mcp、git、git_data、knowledge、language、region、brand、model 和 timezone，格式为 key=value。例如：

~~~text
workspace=/path/to/agent/workspace
origin=http://localhost:8080
mcp=/path/to/agent/mcp.json
git=/usr/bin/git
git_data=/path/to/agent/workspace/data
knowledge=/path/to/knowledge.db
language=zh-CN
region=CN
brand=mac
model=MacBook Pro
timezone=Asia/Shanghai
~~~

workspace、origin、mcp 分别表示 Agent 工作区路径、当前 Integration 服务地址和该 Agent 的 MCP 配置文件路径。git 是 metadata.git 中的 Git 可执行文件路径，每次查询都会实时获取。git_data 是 Agent 工作区下 data 子目录的路径。knowledge 对应 Agent metadata.knowledge.path；metadata 不含该路径时省略此项。没有值的项目会省略；命令不输出 sandbox_path。

使用 --name 只查询一个支持的字段：

~~~sh
integration env --agent demo-agent --name brand
~~~

有值时仅输出 brand=值；值为空时不输出内容。普通字段支持 workspace、origin、mcp、git、git_data、knowledge、language、region、brand、model、timezone。例如 `integration env --agent demo-agent --name git` 输出 `git=/usr/bin/git`，`integration env --agent demo-agent --name git_data` 输出 `git_data=/path/to/agent/workspace/data`，`integration env --agent demo-agent --name knowledge` 输出 `knowledge=metadata.knowledge.path` 中的路径。查询 Agent 字段时 `--agent` 必填；`timezone` 是系统级字段，可以省略 `--agent`。空名称或不支持的 --name 会报错。

单独读取时区：

~~~sh
integration env --name timezone
~~~

有值时仅输出 `timezone=Asia/Shanghai` 这样的非空行；系统未能检测到时区且没有自定义值时不输出内容。

查询已启用邮件插件的配置：

~~~sh
integration env --agent cfg --name email
~~~

邮件插件 `email` 正在运行时，命令按序逐行输出已填写的 `email_address`、`email_pop3`、`email_smtp` 和 `email_password`。`email_address` 对应插件 metadata 的 `email` 字段，其余输出键对应同名字段。未填写的字段不输出；插件未启动时不返回任何邮件配置。`--name email` 可省略 `--agent`；本机管理请求之外不返回这些值，响应设置为不可缓存。

邮件插件已启动时，普通 `integration env --agent NAME` 输出也会在标准 Agent/system 字段后附加已填写的邮件配置，格式仍为 `key=value`。插件未启动时不追加邮件字段。
