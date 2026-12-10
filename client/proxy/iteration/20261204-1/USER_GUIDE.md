# 20261204-1：Agent 文件自动更新锁定

## 配置含义

每个 Agent 的 config.json 分别保存 Soul.md 与 User.md 的自动更新锁定状态：

- soul_update_disable 对应 Soul.md。
- user_update_disable 对应 User.md。

字段值为 true 时，服务端自动更新对应文件会被禁止。字段值为 false 或缺失时，自动更新按原有流程执行。两个字段互相独立，更新其中一个字段时需保留 config.json 中其他配置。

锁定只约束通过 CLI 发起的自动更新，不限制用户在虚拟文件系统中的手动编辑和保存。

## 请求行为

Proxy 在生成新的聊天请求 metadata 时，读取当前 Agent 的锁定状态。锁定 Soul.md 时追加 soul_update_disable=true，锁定 User.md 时追加 user_update_disable=true。未锁定的字段不写入 metadata，也不发送 false。

现有 metadata 中的其他字段保持不变。状态变更只影响之后构造的请求，不会中断或改写已经开始执行的请求。聊天、cron 和 Connect 插件请求均应使用对应 Agent 当前的锁定状态。

## Agent 默认状态

- 新建 Agent 的两个字段都为 true。
- 复制 Agent 时，目标 Agent 的两个字段都重置为 false。
- 历史 Agent 缺少字段时按 false 处理。
- Soul.md 和 User.md 可独立锁定或解锁。
