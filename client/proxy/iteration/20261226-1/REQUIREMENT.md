# Iteration 20261226-1：Proxy 系统环境设置与模型请求 metadata

### 第一性原则
+ Proxy 对 Integration 传来的设备字段按运行时环境覆盖规则处理，并在转发请求前输出与 `deviceId` 同级的系统字段；设置页和 SQLite 设置与 Integration 共用。
+ 不修改 Java 代码。

### 需求
+ 支持 `language`、`region`、`brand`、`model` 四项环境信息。`region` 表示系统设置的国家/地区，不使用 IP 推断；`brand` 为 `windows`、`mac` 或 `linux`。
+ Proxy 启动时缓存本机探测到的字段，并复用 SQLite `integration_persistent_settings` 键值表保存用户自定义字段。键名为 `system_environment.<字段名>`。有效值优先级是用户自定义值覆盖启动探测值。
+ Proxy 的 `/api/system_environment` GET/PUT 与 Integration 使用同一接口合同。写入立即刷新当前进程缓存；删除一个覆盖键后恢复其启动探测值。另一个服务进程在后续读取时同步共享 SQLite 的变化。
+ 共用 `site/index.html` 的设置标题栏应在 deviceId 图标右侧提供环境设置图标。浮层支持添加、编辑、删除四项属性；保存后持久化并返回设置主面板，取消不保存草稿。
+ Proxy 转发 `/v1/chat/completions` 时，在顶层请求体 `metadata` 写入四项有效环境值，与 `deviceId` 同级。有效值覆盖请求中的同名字段；有效值缺失时移除该字段。
+ Integration 和 Proxy 的请求通过共用 SQLite 设置获得相同用户覆盖值。Proxy 不丢弃这四项字段，也不将它们移动到 metadata 子对象、顶层其他位置或 HTTP 请求头。

### 技术方案
+ Proxy 使用 `integration_persistent_settings`，不新增独立环境配置表；四项设置以 `system_environment.` 前缀写入。更新完整对象时使用 SQLite 事务删除旧覆盖并保存当前非空覆盖。
+ 启动时探测本机语言、系统地区、操作系统品牌和型号，结果保存在进程内；metadata 读取在短间隔后检查共享 SQLite 覆盖，设置 API 保存后直接重置本地缓存。
+ `GET /api/system_environment` 返回 `detected`、`overrides`、`effective` 三组对象；`PUT` 接受包含四项允许字段的 JSON 对象。不存在或空字符串的字段代表删除覆盖，未知字段及非字符串值返回错误。
+ Proxy 聊天转发在请求归一化后、序列化最终上游 JSON 前覆盖四项 metadata。Integration 发送来的其余 metadata、Proxy 原有 provider、Agent、流式转发逻辑继续由既有流程处理。

### 验收行为
+ Proxy 发往上游的聊天请求包含本机有效 `language`、`region`、`brand`、`model`，与 `metadata.deviceId` 同级；不存在的值省略。
+ 用户覆盖值优先；删除覆盖后回退到 Proxy 启动时探测的值。系统地区不会由 IP 推断。
+ 设置页可在 Integration 或 Proxy 运行界面使用环境设置浮层管理四项值，保存写入共享键值表，取消不持久化。
+ Proxy 发往上游时四项值不被重命名、嵌套或转成 HTTP headers。
