# 邮件账号凭据与 Integration CLI

邮件插件仍使用 Connect metadata 保存现有账号配置。Integration 提供本机查询命令，将邮件账号字段转换为供 shell 使用的环境值格式：

```bash
integration env --agent cfg --name email
```

插件 `email` 已启动且配置了相应字段时，输出示例：

```text
email_address=account@example.com
email_pop3=pop.example.com:995
email_smtp=smtp.example.com:465
email_password=<已配置的密码或授权码>
```

- `email_address` 对应插件 metadata 字段 `email`；其余输出字段 `email_pop3`、`email_smtp`、`email_password` 对应插件 metadata 中的同名字段。
- 只输出非空字段。某项未填写或为空时，该项不出现；所有字段均为空时没有输出。
- 邮件插件必须处于已启动状态。插件停止时，即使 Connect 中仍保存有凭据，命令也不返回这两项值。
- `--agent cfg` 可与命令一起使用；`--name email` 也支持省略 `--agent`。邮件配置来自当前 Integration/Connect 保存的 `email` 插件 metadata。
- 此功能只读取现有配置，不更改插件设置或邮件收发流程。凭据查询限本机 Integration CLI 使用，远程请求会被拒绝。

邮件插件已启动时，普通 `integration env --agent cfg` 也会在标准 Agent/system 字段后显示非空邮件配置，仍按 `key=value` 逐行输出。插件未启动时不追加邮件字段。
