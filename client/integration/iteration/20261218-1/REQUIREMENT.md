### 第一性原则
+ 本迭代 Integration 文档和改动限于 integration 模块目录及其子目录。

### 技术规范
+ 遵守整体设计文档 ../../../DESIGN.md 和 Integration 模块设计文档 ../../DESIGN.md。
+ Integration 继续统一承载站点、Proxy 与 Connect 的 HTTP 能力，不新增独立管理服务。
+ Integration 负责聊天请求元数据的兼容透传及备忘录任务强度的持久化、执行。

### 需求介绍
+ 支持站点为每个会话选择 reasoning_effort：low、medium 或 high。
+ 上游聊天请求的 `metadata.reasoning_effort` 与 `metadata.thinking` 并列。该值是会话级参数，不写入 agent 全局配置。
+ 既有请求没有该字段时保持兼容，不应由 Integration 强制添加默认值。

### 技术方案
+ 在现有聊天请求接收、构造及转发链路中保留 `metadata.reasoning_effort` 字段和值，不将其挪到 metadata 外层、不改写为 thinking，也不把它视为布尔开关。
+ `low`、`medium`、`high` 原样作为字符串透传。旧客户端未传此字段时遵循既有行为。
+ 备忘录创建请求接受 reasoning_effort，并存入任务定义和待执行详情；任务触发时将该值放在聊天请求 metadata 中。
+ 既有任务表通过兼容迁移增加 `reasoning_effort` 列；老任务默认 medium，不新增独立端点。
+ 聊天会话记录与 `/api/restore` 沿用现有机制，不新增会话级存储字段。Integration 不负责强度选择 UI、聊天会话状态存储、目标校验交互或 provider 特定参数转换。

### 验收行为
+ 输入 metadata 包含 `thinking` 与 `reasoning_effort` 时，上游收到二者同级且值不变的 metadata。
+ 三种合法强度均不会被按布尔值解析、删除或移出 metadata。
+ 缺失 reasoning_effort 的旧请求继续通过现有链路处理。
+ 已有会话记录和恢复功能不因本字段产生不兼容；旧备忘录任务升级后按 medium 执行。Integration 不增加独立 API 或 agent 全局配置。

### 撰写手册
+ 同步更新本目录的 USER_GUIDE.md，说明 reasoning_effort 的透传合同及模块职责边界。

### 其他要求
+ 本文件描述需求、接口边界和验收行为，不记录代码实施过程。
