### 第一性原则
+ 本迭代文档和 Proxy 模块改动限于 proxy 模块目录及其子目录。

### 技术规范
+ 遵守整体设计文档 ../../../DESIGN.md 和 Proxy 模块设计文档 ../../DESIGN.md。
+ 保持既有聊天转发、SSE 响应和服务地址合同。

### 需求介绍
+ Proxy 接受居中聊天、备忘录和插件请求携带的会话级 `metadata.reasoning_effort` 字段。
+ reasoning_effort 与 metadata.thinking 同级，允许值为 `low`、`medium`、`high`。Proxy 不据此推断 thinking 是否开启。
+ 未提供该字段的既有客户端和非聊天接口维持原有行为。

### 技术方案
+ 聊天请求转发时保留 metadata 中的 reasoning_effort 字符串，不按布尔值字段同步，不从 metadata 移除，也不将其转换为 Proxy 配置或 agent 全局设置。
+ reasoning_effort 不引入新的顶层请求字段；如客户端错误地在顶层传入，该字段按既有未知字段策略处理，不改变已有协议。
+ Proxy 接收备忘录创建 API 的 reasoning_effort，并在任务定义、待执行详情中持久化；定时任务执行时将值写入聊天请求 metadata。
+ 既有 task_meta 和 task_detail 表通过兼容迁移增加 reasoning_effort 列，旧任务默认 medium。Proxy 不新增独立 API 或 agent 全局配置。
+ 插件容器配置的持久化由 Connect 现有配置服务负责；插件入队的立即任务在进入 Proxy 任务表时沿用该 reasoning_effort。
+ Proxy 不新增强度选择 UI、聊天会话状态存储或 provider 专属参数转换。上游参数适配由既有代理链路负责。

### 验收行为
+ `metadata.reasoning_effort` 为 low、medium、high 时，代理请求中的 metadata 保持相同字符串值并与 thinking 同级。
+ thinking 为 false 不会导致 reasoning_effort 丢失；是否使用该参数由客户端请求明确决定。
+ 不含 reasoning_effort 的旧请求、SSE 分块和响应行为保持兼容。
+ 新建备忘录任务的强度被持久化并随该任务执行；旧任务升级后使用 medium。Proxy 不新增管理接口或全局强度配置。

### 撰写手册
+ 同步更新本目录的 USER_GUIDE.md，说明字段合同、允许值及 Proxy 的透传职责。

### 其他要求
+ 本文件记录需求、兼容合同、边界和验收行为。
