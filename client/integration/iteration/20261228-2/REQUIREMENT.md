# Iteration 20261228-2：聊天只读 metadata 透传与邮件环境命令

## 第一性原则

`readonly` 是 Site 针对单个 Chat 会话发出的请求级标记。Integration 必须与其他客户端 metadata 一起转发它，不得写入 Agent 配置或持久会话状态。

邮件账号凭据属于已配置的 `email` Connect metadata。Integration 只在邮件插件正在运行时允许通过本机 `env` 命令读取非空用户名和密码；关闭插件或字段未填写时不返回对应值。

飞书凭据及 MCP 地址属于已配置的 `feishu` Connect metadata。Integration 只在飞书插件正在运行时允许通过本机 `env` 命令读取非空字段；插件关闭或字段未填写时不返回对应值。

## 需求

### 聊天只读 metadata 透传

- `/v1/chat/completions` 收到 `metadata.readonly: true` 时，转发后的请求 `metadata.readonly` 保持布尔值 `true`。
- `readonly` 保留在 metadata 顶层，与 `terminal`、`chat`、`agentId` 等字段同级；不得移到嵌套对象或请求体的 metadata 外。
- 请求没有 `readonly` 时，Integration 不得自行补充 `readonly: false`；上游 metadata 保持没有该字段。
- `readonly` 只来自当前请求 metadata，不得写入 Agent 配置、共享 Agent metadata、会话数据库或其他持久设置。
- metadata 合并、聊天请求开关同步、敏感字段清理和请求规范化流程不得丢弃或改写 `readonly`。
- 保持其他 metadata 字段、模型请求内容及 SSE 响应流程不变。

### 邮件凭据环境命令

- 新增或扩展 `integration env --agent NAME --name email`，按组查询邮件插件环境值；为兼容本机简短调用，`--agent` 可省略。
- 命令从 Connect 中 `email` 插件的已保存 metadata 读取四个字段：`email` 映射为 `email_address`，`email_pop3`、`email_smtp`、`email_password` 使用同名输出键。
- 仅当邮件插件状态为已启动时读取并返回配置。插件未启动、插件 metadata 不存在或字段为空时，不输出对应键；插件未启动时不输出任何邮件配置。
- 每个非空值单独按 `key=value` 输出一行；只输出 `email_address`、`email_pop3`、`email_smtp` 和 `email_password`，不返回白名单、扫描间隔或其他 metadata。
- 未指定 `--name` 的 `integration env --agent NAME` 在邮件插件已启动时，也在标准 Agent/system 字段后追加上述非空邮件字段；插件未启动时不改变原有输出。
- 邮件凭据查询仅供本机 Integration CLI 使用。远程请求不得取得凭据；邮件查询响应设置 `Cache-Control: no-store`。
- 查询只读取现有 Connect metadata，不改变插件配置、不将凭据加入聊天 metadata，也不新增凭据持久化或缓存。

### 飞书配置环境命令

- 新增 `integration env --agent NAME --name feishu`，按组查询飞书插件配置；`--agent` 可省略。
- 命令从 Connect 中 `feishu` 插件的已保存 metadata 读取 `appId`、`appSecret`、`mcp_url`，分别输出为 `feishu_appId`、`feishu_appSecret`、`feishu_mcp_url`。
- 仅当飞书插件状态为已启动时读取并返回配置。插件未启动、metadata 不存在或字段为空时不输出对应值；未启动时不输出任何飞书字段。
- 每个非空字段按 `feishu_appId`、`feishu_appSecret`、`feishu_mcp_url` 的顺序单独输出为 `key=value`。仅配置 `mcp_url` 且插件已启动时，只返回 `feishu_mcp_url`。
- 未指定 `--name` 的普通环境查询在飞书插件已启动时，也在标准环境字段及邮件字段后追加上述非空字段。
- 飞书配置查询仅供本机 Integration CLI 使用。远程请求不得取得这些值；飞书查询响应设置 `Cache-Control: no-store`。
- 查询只读取现有 Connect metadata，不改变插件配置、不将凭据加入聊天 metadata，也不新增凭据持久化或缓存。

### CLI 帮助语言

- Integration 提供的 CLI 帮助文本统一使用英文，包括根命令帮助以及各命令支持的 `help`、`--help` 和 `-h` 入口。
- `integration env --help` 应使用英文说明标准环境查询、邮件字段、输出格式和邮件插件运行条件。

示例：

~~~text
$ integration env --agent cfg --name email
email_address=account@example.com
email_pop3=pop.example.com:995
email_smtp=smtp.example.com:465
email_password=<已配置的密码或授权码>
~~~

## 技术方案

### 聊天 metadata

- `handleChatCompletions` 将 Agent 输出转换为 map 后，通过 `sharedutil.MergeMetadataFields` 合并请求中的 `metadata`，使布尔 `readonly` 保持在 metadata 顶层。
- `syncForwardedChatRequestFlags` 继续只同步现有顶层 Thinking、Verify、SITE 和 SWARM 兼容字段；不得将 `readonly` 作为请求体顶层别名迁移或删除。
- `pruneForwardedChatMetadata` 只清理明确列出的内部/受限字段，清理列表不得包含 `readonly`。Agent workspace、配置、知识库、会话历史及系统 metadata 注入后，最终请求仍保留原始字段；缺省时不注入默认值。

### 邮件环境值

- 在 Integration `env` CLI 参数解析中将 `email` 加入允许的 `--name` 值，并允许此选择省略 `--agent`。
- 调用 Connect 插件状态查询，仅在 `email` 的 `Started` 为 true 时继续读取 metadata；再通过 Connect service 查询 `email` 配置。
- 将 `Meta["email"]` 映射到 `email_address`；并从 `Meta["email_pop3"]`、`Meta["email_smtp"]`、`Meta["email_password"]` 读取其余三个字符串字段。以去除空白后的内容判断是否为空，输出配置的原值；字段为空时省略整行。
- 按固定顺序输出 `email_address`、`email_pop3`、`email_smtp`、`email_password`。
- 未指定 `--name` 时，仅当邮件插件已启动才查询并追加上述非空邮件值；邮件插件未启动时不改变标准环境查询结果。
- 本地管理 HTTP 路由识别 `--name email` 请求并拒绝非本机管理请求，同时为该响应设置 `Cache-Control: no-store`。普通 `env` 键及其他 `--name` 规则保持不变。

## 验收标准

### 聊天 metadata

- 输入 metadata 含布尔值 `readonly: true` 时，Integration 发往上游 `/v1/chat/completions` 的 JSON metadata 顶层仍包含该字段和值。
- `readonly` 与 `terminal` 同处一个 metadata 对象，不出现在 metadata 外层或 Agent 子对象中。
- 输入 metadata 不含 `readonly` 时，Integration 不新增该字段。
- 注入 Agent、workspace、知识库、会话历史及系统 metadata 后，`readonly` 仍保留，其他字段和 SSE 行为不变；只读值不写入共享配置或持久化数据。

### 邮件凭据命令

- 插件已启动且四项均非空时，`integration env --agent cfg --name email` 按 `email_address`、`email_pop3`、`email_smtp`、`email_password` 的顺序各输出一行。
- 插件已启动时，普通 `integration env --agent cfg` 也在标准环境值后按相同顺序输出非空邮件值，格式为 `key=value`；未启动时标准环境输出保持不变。
- 只填写部分字段时只输出非空字段；邮件插件未启动时即使 Connect metadata 中仍有值也不输出任何邮件配置。
- `--name email` 可省略 `--agent`；其他 `env` 查询的参数和行为不变。
- 本机命令可查询；远程请求被拒绝且响应不可缓存。凭据不写入新持久化数据、聊天 metadata 或查询缓存。
- Integration 根帮助及各 CLI 命令的帮助输出均为英文；`env --help` 明确说明 email 查询行为。

### 飞书配置命令

- 飞书插件已启动且三项均非空时，`integration env --agent cfg --name feishu` 按 `feishu_appId`、`feishu_appSecret`、`feishu_mcp_url` 的顺序各输出一行。
- 飞书插件已启动时，普通 `integration env --agent cfg` 也按相同顺序追加非空飞书值；未启动时不输出飞书字段。
- 只填写部分字段时只输出非空字段；未启动时即使 Connect metadata 仍有值也不输出任何飞书配置。
- `--name feishu` 可省略 `--agent`。本机请求可查询；远程请求被拒绝且响应不可缓存。
- `appSecret` 不写入新持久化数据、聊天 metadata 或查询缓存。

## 相关实现位置

- `integration/main.go`：`handleChatCompletions`、`syncForwardedChatRequestFlags`、`pruneForwardedChatMetadata`、`isLocalManagementRequest`。
- `integration/env_cli.go`：`integration env --name email|feishu` 参数、插件状态与 metadata 读取、输出和本机 HTTP 限制。
- `connect/sharedutil/convert.go`：`MergeMetadataFields` 的请求 metadata 合并。
- `connect/connectsvc`：读取已保存的 `email` 与 `feishu` 插件 metadata。
