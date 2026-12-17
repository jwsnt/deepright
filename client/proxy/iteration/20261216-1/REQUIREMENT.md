### 第一性原则
+ 本迭代文档和 Proxy 模块改动限于 proxy 模块目录及其子目录。

### 技术规范
+ 遵守整体设计文档 ../../../DESIGN.md 和 Proxy 模块设计文档 ../../DESIGN.md。
+ 不改变既有 HTTP 转发协议、流式响应和服务地址管理合同。

### 需求介绍
+ Proxy 对上游聊天 SSE 响应中的 `choices[].metadata.__PROCESS__ = "CHANGE"` 及其 `delta.content` 保持透明转发，不将该文件变更 JSON array 合并进普通响应文本或改写其结构。
+ 本迭代不新增 Proxy API；文件变更展示由站点负责，文件内容仍经 Integration 现有文件 API 读取。

### 技术方案
+ 复用现有 SSE 流式代理和记录机制，保留事件边界、metadata、delta.content、顺序及终止事件；不新增 Proxy 侧业务解析、缓存或文件访问。

### 验收行为
+ 含 `__PROCESS__ = "CHANGE"` 的 SSE 事件可透传且内容不变，普通 SSE 响应行为不受影响。
+ Proxy 日志/恢复所依赖的原始响应记录仍包含 CHANGE 事件，供站点历史恢复逻辑消费。

### 撰写手册
同步更新本目录的 USER_GUIDE.md，说明本迭代 SSE 透明转发和模块职责边界。

### 其他要求
本文件记录需求、兼容合同、边界和验收行为。Proxy 本身没有本轮代码改动。
