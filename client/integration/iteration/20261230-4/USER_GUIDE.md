# 20261230-4 使用说明

## 请求转发

聊天请求可在 metadata 中携带 capability_level，它与 metadata.complexity、metadata.reasoning_effort 同级。站点强度流程提供 Fast、Auto、Deep，用户需点击选项（包括默认 Auto）才会进入下一步；点击 Auto 时仍省略 capability_level，Fast/Deep 分别发送 fast/deep。Integration 可接收其他调用方显式传入的 fast、base、deep，但不会发送 Auto 或自行选择档位。

reasoning_effort 继续按原有字段和行为转发，与模型强度设置分别处理。站点开启 Thinking 时总会发送该字段；默认 Medium 即使用户只点击默认项继续，也发送 medium。Thinking 关闭时不向聊天请求转发 reasoning_effort 或 capability_level。

## 备忘录与插件任务

备忘录按任务保存强度设置；飞书和邮件按各自 Connect 插件配置保存。创建或执行任务时，只有 Thinking 和模型强度选择都已开启，Integration 才会在实际聊天请求 metadata 中加入 capability_level。Thinking 关闭时该属性不会出现在转发请求中。居中聊天的设置由站点按 chatId 隔离，Integration 不跨会话共享这些状态。

Integration 负责既有任务和 Connect 请求链路中的保存、透传与执行，不提供模型强度选择界面或 Agent 全局设置。

## 数据库

本迭代按最新 schema 初始化任务表和 Connect 配置表，不包含旧数据库迁移。数据库结构不符合当前版本时，需按部署流程重建后再运行。
