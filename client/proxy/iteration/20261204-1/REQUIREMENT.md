### 第一性原则
+ 仅可以新增/更新/删除proxy（../..）同目录及其子目录下的文件和文件夹

### 技术规范
+ 严格遵守整体设计文档：../../../DESIGN.md
+ 本模块设计文档：../../DESIGN.md

### 迭代要求
+ Proxy介绍：../../REQUIREMENT.md
+ Proxy手册：../../USER_GUIDE.md
+ 不能破坏现有设计和功能

### 需求介绍
+ 为每个 Agent 增加 Soul.md 与 User.md 的自动更新锁定配置。锁定只约束服务端通过 CLI 的自动更新行为，不限制用户在虚拟文件系统中的手动编辑和保存。
+ 锁定配置以 Agent 目录下的 `config.json` 为持久化事实源，使用 `soul_update_disable` 与 `user_update_disable` 两个布尔字段；两个字段相互独立。
+ 新建 Agent 默认写入两个锁定字段为 `true`；复制 Agent 时目标 Agent 的两个字段重置为未锁定；升级前已有 Agent 缺少字段时按未锁定处理。
+ Soul.md/User.md 文件名匹配不区分大小写。

### 技术方案
+ 扩展共享 Agent 元数据，使每个 `agents[]` 项实时暴露 `soul_update_disable` 与 `user_update_disable`，供前端渲染状态及服务端按 Agent 注入请求参数。
+ 增加 Agent 级锁定配置更新接口。接口只更新指定文件对应字段，读取并保留 `config.json` 中其他字段，成功后刷新 Agent 元数据缓存。
+ `/v1/chat/completions` 转发在构造最终 `metadata` 时，根据当前请求的 Agent 实时读取锁定状态：锁定 Soul.md 时追加 `metadata.soul_update_disable=true`，锁定 User.md 时追加 `metadata.user_update_disable=true`；未锁定字段完全省略，不覆盖请求中的其他 metadata。
+ 不改写已在执行中的请求；锁定状态只对状态变更后新发起的请求生效。
+ 新建和复制 Agent 的默认状态由服务端落盘，避免仅依赖前端初始状态。

### 验收行为
+ 新建 Agent 的两个锁定字段均为 `true`；复制后的目标 Agent 两个字段均为 `false`；缺少字段的历史 Agent 返回未锁定。
+ 直接调用 `/v1/chat/completions`、定时任务或插件消息对应的请求构造链路时，最终发出的 metadata 只包含当前锁定字段，并保留其他 metadata。
+ 解锁后对应字段不出现在最终 metadata 中。
+ 服务端无法因为锁定状态而阻止 `/api/edit` 对 Soul.md/User.md 的手动保存。

### 撰写手册
+ 补充本目录的 USER_GUIDE.md，说明锁定配置、metadata 规则和 Agent 新建、复制时的默认值。

### 其他要求
+ REQUIREMENT.md为需求文档，禁止编写
