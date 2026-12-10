### 第一性原则
+ 仅可以新增、更新或删除 integration（../..）同目录及其子目录下的文件和文件夹。

### 技术规范
+ 严格遵守整体设计文档：../../../DESIGN.md。
+ 本模块设计文档：../../DESIGN.md。

### 迭代要求
+ integration 统一承载站点、proxy 与 connect HTTP 能力；不能要求用户单独启动新的 ASR 服务。
+ 不得破坏现有设计和功能；ASR 转发必须复用 integration 现有共享 token store 和 HTTP 客户端配置。

### 需求介绍
+ integration 统一提供 Agent 锁定配置的读写能力，并在站点聊天、cron 备忘录和 connect 插件消息转发时携带锁定 metadata。
+ 锁定配置按 Agent 隔离并持久化于 Agent 目录 `config.json`：`soul_update_disable` 与 `user_update_disable` 分别对应 Soul.md 和 User.md。
+ 新建 Agent 默认锁定，复制 Agent 默认未锁定；历史 Agent 缺少字段时默认为未锁定。字段更新不能覆盖 config.json 中的其他配置。

### 技术方案
+ 复用共享 Agent 元数据扫描结果暴露两个锁定字段，并在当前请求/任务执行前实时读取对应 Agent 状态。
+ 增加 Agent 锁定状态更新 HTTP 接口，按 Agent ID 和目标文件更新单个字段，成功后刷新 `agent` 与 `@` 菜单相关缓存。
+ 普通 `/v1/chat/completions`、cron 执行和 connect 插件消息都在各自生成最终 metadata 的位置调用同一套锁定字段合并逻辑。
+ 合并规则为保留已有 metadata，仅对锁定字段追加 `true`；未锁定字段不写入，不发送 `false`。已开始执行的任务不因状态变化而中断。
+ Agent 复制流程在目标 Agent 的 config.json 中显式重置两个字段为 `false`；新建流程显式写入两个字段为 `true`。

### 验收行为
+ 站点或其他调用方更新锁定状态后，下一次聊天、cron 或插件消息请求即可读取最新状态。
+ 同时锁定两个文件时最终 metadata 同时包含两个字段；只锁定其中一个时只包含对应字段。
+ 原有 metadata 字段、模型配置、插件配置和任务信息保持不变。

### 编写代码

### 撰写手册
+ 补充本目录的 USER_GUIDE.md，说明锁定状态持久化、聊天/cron/connect 传递规则和生效时机。

### 其他要求
+ `REQUIREMENT.md` 仅描述需求、边界和验收行为，不记录实现过程。
