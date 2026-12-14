### 第一性原则
+ 本迭代文档和 Proxy 模块改动限于 proxy 模块目录及其子目录。

### 技术规范
+ 遵守整体设计文档 ../../../DESIGN.md 和 Proxy 模块设计文档 ../../DESIGN.md。
+ 不改变既有 HTTP 转发协议、流式响应和服务地址管理合同。

### 需求介绍
记录 Proxy 与本轮远程配置协作模式之间的职责边界，避免将 Integration 的合作开关误认为 Proxy 的转发或地址配置。

### 技术方案
本轮不修改 Proxy 代码。合作模式配置由 Integration 从其主程序 `config/config.json` 读取，并通过 Integration 的同源接口供 Site 查询；Proxy 不读取该配置，也不负责向 Site 提供合作模式状态。

Proxy 继续使用自身当前服务地址作为上游，并保留已有本机受限 `/api/host` 合同：`GET` 查询，`POST` 或 `PUT` 校验并持久化，`DELETE` 恢复默认地址。绝对 HTTP/HTTPS 地址有效，`http://127.0.0.1:<端口>` 是合法本地地址。Proxy 只更新自身运行时上游地址，不代替 Integration 启停本地服务或检测目标健康状态。

### 验收行为
- 本轮不新增 Proxy 配置字段、启动参数或 HTTP 路由。
- `/api/host` 的方法、请求体、校验和持久化行为不变；本地回环地址仍可作为 Proxy 上游地址。
- Proxy 普通对话转发、SSE 流及定时任务继续使用 Proxy 自身当前上游地址；不依赖 Integration 的合作模式状态。
- Integration 的 `cooperation.config` 与 Proxy 的 `config.json.host` 分属各自模块，不互相写入或同步。

### 撰写手册
同步更新本目录的 USER_GUIDE.md，说明 Proxy 地址接口、本地地址格式和模块职责边界。

### 其他要求
本文件记录需求、兼容合同、边界和验收行为。Proxy 本身没有本轮代码改动。
