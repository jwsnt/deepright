# 全面记忆：Proxy 行为

在 Site 设置浮层中开启并保存“全面记忆”后，Proxy 后续转发的聊天、备忘录执行，以及飞书、邮件触发的任务请求都会在 `metadata` 中带上 `profile_parity: true`。该键在服务端 `metadata_data` 中与 `profile_commit` 平级。

关闭并保存后，Proxy 会在后续请求中省略此键。该状态为整个应用共享的设置，任务运行时读取当前已保存值，不受 Agent 或任务创建时间影响。

Proxy 将开关保存在共享应用数据库，并通过 `/api/profile_parity` 为设置页面提供读取和保存接口。无需修改 Agent 配置。

完整行为和实现边界见 [REQUIREMENT.md](REQUIREMENT.md)。
