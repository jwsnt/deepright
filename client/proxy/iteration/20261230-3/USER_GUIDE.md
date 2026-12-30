# 20261230-3 使用说明

## 聊天请求

Proxy 支持 metadata.capability_level，并将它与 metadata.complexity、metadata.reasoning_effort 一起留在 metadata 中转发。站点强度流程提供 Fast、Auto、Deep，用户需点击选项（包括默认 Auto）才会进入下一步；点击 Auto 时省略该属性，Fast/Deep 分别发送 fast/deep。Proxy 也接受其他调用方显式传入的 fast、base、deep。Thinking 开启时，站点总会发送 reasoning_effort；默认 Medium 即使用户只点击默认项继续，也发送 medium。Thinking 关闭时同时清除 reasoning_effort 和 capability_level。

## 备忘录和 Connect 任务

备忘录任务及 Connect 插件配置保存 capability_enabled 和 capability_level。Thinking 与模型强度选择都开启时，任务执行才会把所选档位写入聊天请求 metadata；Thinking 关闭时不发送 capability_level。设置范围为：居中聊天按 chatId 隔离、备忘录按任务保存、飞书和邮件按各自插件配置保存；Proxy 不跨范围共享设置。

Proxy 负责现有任务存储、执行和 Connect 即时任务桥接，不提供模型强度 UI 或全局配置。

## 数据库

任务表和 Connect 配置按当前版本 schema 创建，不执行旧库迁移。旧结构数据库需按部署流程重建。
