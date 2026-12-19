# 20261218-1 使用说明

## 变更简介

Proxy 的聊天请求支持会话级 `metadata.reasoning_effort`。取值为 `low`、`medium` 或 `high`，并与 `metadata.thinking` 并列发送。

## 使用规则

- Proxy 保留合法的强度字符串，不按 thinking 开关状态删除它。
- 缺少该字段的旧请求继续按原有方式转发。
- 强度状态由站点按会话保存。Proxy 不提供强度配置或额外 API。
- 备忘录任务创建时会保存所选强度；Proxy 在任务触发时将它放回聊天请求 metadata。已有任务使用 medium。
- 飞书、邮件的强度配置随 Connect 插件配置保存；插件入队后，任务沿用配置强度。
