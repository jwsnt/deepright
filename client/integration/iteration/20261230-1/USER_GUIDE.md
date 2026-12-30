# 全面记忆：Integration 行为

在 Site 设置浮层中开启并保存“全面记忆”后，Integration 后续转发的聊天请求，以及之后执行的备忘录、飞书和邮件请求，都会在 `metadata` 中带上 `profile_parity: true`。此字段在服务端的 `metadata_data` 中与 `profile_commit` 平级。

关闭并保存后，后续请求会省略 `profile_parity`。状态是应用级全局设置，不按 Agent、会话或单条任务区分；任务执行时读取当前已保存状态。

Integration 通过共享应用数据库保存开关，并提供 `/api/profile_parity` 供设置页面读取和保存。无需单独修改 Agent 配置。

完整行为和实现边界见 [REQUIREMENT.md](REQUIREMENT.md)。
