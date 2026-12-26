# Iteration 20261226-1：系统环境值、转发 metadata 与 Agent 环境命令

### 第一性原则
+ Integration、Proxy 和共用设置页按同一规则读取、编辑及转发系统环境值；不改动 Java 代码。

### 需求
+ 支持 `language`（系统首选语言）、`region`（系统设置的国家/地区）、`brand`（`windows`、`mac`、`linux`）和 `model`（设备型号）。`region` 必须来自系统设置，不根据 IP 推断。
+ Integration 和 Proxy 启动时各自探测并缓存本机可读取的值。检测不到的字段保持缺省，不发送空字符串或 `null`。
+ 两个服务复用 SQLite 键值设置表 `integration_persistent_settings` 保存用户自定义值。`system_environment.language`、`system_environment.region`、`system_environment.brand`、`system_environment.model` 分别对应四项覆盖值。有效值优先级为用户自定义值，其次为该进程启动时探测到的值。
+ 设置页标题栏的 deviceId 图标右侧增加系统环境图标。打开后以浮层列出四种属性；可通过“+ 添加变量”添加未设置属性、编辑值或删除属性。保存将当前编辑内容完整写入键值表并刷新当前进程缓存；删除并保存会移除该键，恢复使用启动探测值。取消不持久化草稿。保存或取消后返回设置页。
+ Integration 与 Proxy 提供同一 `GET/PUT /api/system_environment` 接口。读取响应提供 `detected`、`overrides`、`effective`；PUT 用请求对象整体替换四项覆盖值，缺少或空字符串的键视为删除。
+ Integration 发往真实模型服务的 `/v1/chat/completions` 请求，以及 Integration 的 `/cli/get` 请求，均在请求体顶层 `metadata` 加入有效的四项字段，与 `deviceId` 同级。Integration 自有的有效值覆盖调用方同名值；有效值缺失时移除同名请求字段，不阻断请求。
+ Proxy 发往真实模型服务的 `/v1/chat/completions` 请求也按本进程的有效值生成四项字段，与 `deviceId` 同级；值缺失时省略。设置页通过 Proxy 保存的值应由同一共享设置库供 Integration 读取。
+ MCP 每种实际调用方法在未显式指定 `--language`、`--region`、`--brand` 或 `--model` 时，使用上述有效值，并映射到对应 MCP HTTP 请求头。显式参数优先；stdio 服务不发送 HTTP 请求头。
+ 新增 `integration env --agent NAME [--name KEY]`。未指定 `--name` 时，命令输出指定 Agent 的 `workspace`、`origin`、`mcp` 及存在的四项有效系统值，每项一行 `key=value`。`--name` 可选值为 `workspace`、`origin`、`mcp`、`language`、`region`、`brand`、`model`；指定后只输出该键对应的一行。`origin` 使用本机 Integration 服务 origin；`mcp` 使用 Agent metadata 中相同的 MCP 配置路径值。缺少值时不输出该行，不输出 `sandbox_path`。未知或空的 `--name` 返回参数错误。

### 技术方案
+ 复用 Integration 已有 `integration_persistent_settings` 表，不另建环境变量表。覆盖值采用命名空间前缀 `system_environment.`，保存和删除在 SQLite 事务中完成。
+ 每个进程在启动阶段完成系统探测并载入覆盖值到内存。设置写入方立即刷新自身缓存；另一个服务进程在后续环境读取时检查共享 SQLite 值并更新本地覆盖缓存。
+ 设置 API 使用完整对象更新四个允许的键，拒绝未知键和非字符串值。API 不把自定义值写入 `config/config.json` 或 Agent 文件。
+ Integration 在聊天、模型配置测试、计划任务/Connect 触发任务和 `/cli/get` 的最终请求序列化前注入有效 metadata。Proxy 在其聊天请求归一化后、最终序列化前注入本机有效值。
+ `integration env` 从 Agent metadata 获取 workspace，并通过与聊天 metadata 相同的 MCP 路径解析逻辑获取 `mcp`；`origin` 为 `http://localhost:<Integration端口>`。所有字段按有效值过滤后逐行输出。指定 `--name` 时从同一结果集中筛选一个键，仅输出该键。

### 验收行为
+ 用户自定义单项后，该值覆盖启动检测值；其他未自定义项继续使用启动检测值。
+ 删除并保存单项后，该项恢复启动检测值；该值启动时不可用则从 metadata 与 `integration env` 输出中省略。
+ 普通模型请求与 `/cli/get` 均能在最终上游 JSON 请求中看到有效四项 metadata，且与 `deviceId` 同级。Proxy 转发也能保留有效值并按 Proxy 的覆盖配置处理。
+ MCP 不指定四个系统参数时会使用有效值；显式 CLI 参数覆盖对应默认值，MCP 其他字段和方法参数不变。
+ `integration env --agent NAME` 只输出非空的 `workspace`、`origin`、`mcp`、`language`、`region`、`brand`、`model`，格式为一行一个 `key=value`，不包含 `sandbox_path`。指定 `--name brand` 时仅输出 `brand=值`；该值为空时不输出内容。
+ 取消环境变量浮层不保存草稿；保存成功后返回设置主面板。
