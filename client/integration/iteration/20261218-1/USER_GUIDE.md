# 20261218-1 使用说明

## 变更简介

Integration 的聊天转发链路支持站点传入会话级 `metadata.reasoning_effort`。该值与 `metadata.thinking` 同级，是 `low`、`medium` 或 `high` 字符串。备忘录任务也会保存强度，并在执行时带入聊天请求 metadata。

## 职责边界

- Integration 对三种合法值进行规范化并透传，不将其作为布尔值处理。
- reasoning_effort 缺失时沿用旧请求行为；Integration 不替客户端设置默认强度。
- 聊天会话的强度选择和每会话保存由站点负责；备忘录任务强度存入既有任务定义和详情表，旧任务按 medium 执行。
- Integration 不新增独立端点或 agent 全局配置。
