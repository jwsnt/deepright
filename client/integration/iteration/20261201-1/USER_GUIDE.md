# 20261201-1：Integration Agent 文件锁定状态

## 状态保存

Integration 按 Agent 保存 Soul.md 和 User.md 的自动更新锁定配置，字段位于 Agent 目录下的 config.json：

- soul_update_disable 控制 Soul.md。
- user_update_disable 控制 User.md。

更新某个文件的锁定状态时只修改对应字段，并保留 config.json 的其他配置。字段状态通过共享 Agent 元数据提供给站点和请求构造链路。

新建 Agent 的两个字段默认设为 true。复制 Agent 后目标 Agent 的两个字段设为 false。历史 Agent 缺少字段时按未锁定处理。

## 请求传递

新的站点聊天、Cron 任务和 Connect 插件消息在生成最终 metadata 时读取当前 Agent 的锁定状态。

锁定字段值为 true 时，Integration 在 metadata 中写入对应字段。未锁定时省略该字段，不发送 false。合并时保留请求原有 metadata 以及其他任务信息。

状态更新成功后刷新 Agent 元数据缓存，之后发起的请求读取新状态。已经开始执行的聊天、任务或插件消息不会被中断，也不会在执行中途改变锁定值。

## 文件名和编辑行为

Soul.md 与 User.md 通过不区分大小写的文件名分别映射到两个字段。锁定只约束服务端自动更新，不阻止用户从虚拟文件系统手动编辑和保存。
