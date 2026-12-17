### 第一性原则
+ 本迭代 Integration 文档和改动限于 integration 模块目录及其子目录。

### 技术规范
+ 遵守整体设计文档 ../../../DESIGN.md 和 Integration 模块设计文档 ../../DESIGN.md。
+ Integration 继续统一承载站点、Proxy 与 Connect 的 HTTP 能力，不要求用户单独启动新的管理服务。
+ 本地 Java 服务的生命周期由 Integration 管理。ASR 转发仍复用 Integration 已有共享 token store 和 HTTP 客户端配置。

### 需求介绍
+ Integration 对上游聊天 SSE 响应中的 `choices[].metadata.__PROCESS__ = "CHANGE"` 及其 `delta.content` 不做业务改写；按现有流式响应和会话记录链路透传/保存，使前端实时展示与 `/api/restore` 恢复使用同一报文数据。
+ Integration 的 SSE 路径不解析 JSON array 或生成文件变更 UI。文件读取仍使用现有文件 API 及其 Agent/workspace 路径权限校验。

### 技术方案
+ 保持响应 SSE 的 metadata、delta.content、事件顺序和结束标记原样传递；已有通用 JSON 解码/编码不应丢弃 `__PROCESS__` metadata 或改写 `CHANGE` 内容。
+ 会话持久化及恢复记录须保留原始 SSE 事件内容，确保前端重载后仍可重建变更列表；不新增数据库字段、端点或后台任务。

### 验收行为
+ `CHANGE` 事件经 Integration 转发时 metadata 和 JSON array 内容不变，后续 SSE 事件及 `[DONE]` 仍按原顺序到达。
+ 会话恢复仍可取得该事件原始内容；非法或空 array 的展示判断由前端负责，Integration 不过滤该事件。

### 撰写手册
同步更新本目录的 USER_GUIDE.md，记录本迭代 SSE 透传与文件读取职责边界。

### 其他要求
本文件描述需求、边界、接口和验收行为，不记录代码实施过程。
