# 聊天只读 metadata 与邮件凭据查询

## 聊天只读 metadata

Site 为只读会话发送聊天请求时，会在顶层 metadata 中带布尔值 `readonly: true`。Integration 会将它与 `terminal`、`chat`、`agentId` 等字段一起转发给上游。

- 只读关闭时请求不包含 `readonly`，Integration 不会补充 `readonly: false`。
- 该值仅随当前聊天请求转发，不会写入共享 Agent metadata 或持久配置。
- 现有 Agent、workspace、知识库及系统 metadata 注入与 SSE 响应流程保持不变。

## 查询邮件账号

在运行 Integration 的机器上执行：

```bash
integration env --agent cfg --name email
```

邮件插件 `email` 已启动且账号信息已填写时，命令按行输出：

```text
email_address=account@example.com
email_pop3=pop.example.com:995
email_smtp=smtp.example.com:465
email_password=<已配置的密码或授权码>
```

- `email_address` 来源于插件 metadata 的 `email` 字段；其余三个输出键对应同名字段 `email_pop3`、`email_smtp`、`email_password`。
- 只输出非空字段。字段未填写时只省略对应行；插件未启动时不输出任何邮件配置，即使 metadata 仍保存有值也不会返回。
- `--agent cfg` 可与命令一起使用；`--name email` 也支持省略 `--agent`。命令读取当前 Integration/Connect 保存的 `email` 插件配置，不会修改插件配置或加入聊天 metadata。
- 凭据查询限本机使用；远程 HTTP 请求会被拒绝，查询响应设置为不可缓存。

邮件插件已启动时，普通环境查询也会在标准字段后附加已填写的邮件配置：

```bash
integration env --agent cfg
```

这些附加值同样按 `key=value` 输出；插件未启动时普通环境查询不包含邮件字段。

## 查询飞书配置

在飞书插件已启动的 Integration 机器上执行：

```bash
integration env --agent cfg --name feishu
```

命令读取 `feishu` 插件 metadata 中的 `appId`、`appSecret` 和 `mcp_url`，按行输出非空值：

```text
feishu_appId=cli_xxx
feishu_appSecret=<configured secret>
feishu_mcp_url=https://your-feishu-mcp-server.example.com
```

插件未启动时不输出飞书配置，即使 metadata 中仍有值也不会返回。字段未填写时只省略对应行；仅填写 `mcp_url` 且插件已启动时只输出 `feishu_mcp_url`。`--name feishu` 可省略 `--agent`；远程请求无法取得这些值，查询结果不可缓存。

普通环境查询在飞书插件已启动时也会追加上述非空值，按 `key=value` 输出。飞书字段排在标准环境字段和邮件字段之后。

## CLI 帮助

Integration CLI 的根帮助及命令帮助均使用英文。使用 `integration help` 查看命令列表，使用各命令支持的 `--help` 或 `-h` 查看参数说明；例如：

```bash
integration env --help
integration connect --help
```
