# Iteration 20261226-2：Proxy 系统环境设置与模型请求 metadata

## 第一性原则

Proxy 应在本进程启动时读取并缓存系统默认环境信息，并通过用户自定义覆盖值决定最终发往真实模型服务的 metadata。Integration 与 Proxy 通过共享 SQLite 设置表读取相同的自定义值；不修改 Java 代码。

## 需求

- 支持 language（系统首选语言）、region（系统设置或区域 locale 中的国家/地区）、brand（windows、mac、linux）、model（操作系统可读取的设备型号）和 timezone（系统时区，使用 IANA 标识）。
- region 不通过 IP 推断。型号值依操作系统和设备可用信息而异，无法读取时为空。
- 探测到的语言地区按 locale 形式规范化，region 优先转为两位大写国家/地区代码；用户覆盖值去除首尾空白后保存。
- Proxy 启动时探测并缓存本机默认值。用户自定义值逐项覆盖默认值；删除覆盖后回到 Proxy 进程启动时的探测值。
- 复用 SQLite 键值表 integration_persistent_settings，使用 system_environment.language、system_environment.region、system_environment.brand、system_environment.model、system_environment.timezone 保存覆盖。设置页经 Integration 或 Proxy 保存后，两个服务都从共享表读取覆盖值。
- 提供 GET/PUT /api/system_environment，与 Integration 使用相同 API 合同。GET 返回 detected、overrides、effective；PUT 接收完整覆盖对象，未提供或空字符串的字段用于删除覆盖。
- Proxy 转发至真实模型服务的 /v1/chat/completions 请求，在 JSON 顶层 metadata 中写入有效的 language、region、brand、model 和 timezone，与 deviceId 同级。
- Proxy 有效值覆盖收到请求 metadata 中同名字段；某字段没有用户覆盖值或默认值时删除同名字段，不发送空字符串或 null。其余 metadata 及 deviceId 仍按原有流程处理。

## 技术方案

### 探测、设置与缓存

- 品牌由运行时平台标识映射为 windows、mac 或 linux。
- macOS 从系统语言列表、AppleLocale 及硬件信息读取语言、地区和型号；型号优先采用 system_profiler 提供的产品或型号名称，必要时使用 sysctl 型号标识。返回名称由设备和 macOS 提供，例如 MacBook Pro。
- Windows 从用户语言列表、系统区域/地理位置和计算机系统型号读取相关值。
- Linux 从 LANGUAGE、LC_*、LANG 和系统 locale 配置读取语言和地区，从 DMI 或设备树读取型号。
- timezone 从系统时区配置或系统时区链接读取；Windows 时区映射为 IANA 标识。只接受 IANA 时区名，不回退到 CST 等缩写；系统无法提供时保持空值。
- 系统检测值在 Proxy 启动阶段形成进程快照。有效值在每个字段上分别按用户覆盖值优先、启动探测值其次的顺序合并。
- Proxy 设置 API 与 Integration 使用相同 SQLite 键值表和 system_environment. 命名空间。完整更新在 SQLite 事务中替换旧覆盖，成功后立即刷新写入进程的缓存。
- 另一服务进程读取共享 SQLite 覆盖并更新本地缓存，不需要重新启动。没有探测值和覆盖值的字段保持缺省。

### 设置 API 和转发

- GET /api/system_environment 返回 JSON 对象，包含 status、detected、overrides、effective。
- PUT /api/system_environment 只接受 language、region、brand、model、timezone 五个字符串属性；非字符串值和未知属性返回错误。region 接受任意字符串；language、brand、model 非空值只能包含 ASCII 英文字母和数字；timezone 必须是有效的 IANA 时区标识，例如 Asia/Shanghai，不接受 CST 等缩写。缺省属性、空字符串属性删除对应自定义值。
- Proxy 在最终上游 JSON 请求序列化前，先从 metadata 中清除受管理的系统字段，再写入本进程有效值。该处理保证 Integration 传来的值不会取代 Proxy 的本机有效值；字段无有效值时省略。
- Proxy 侧系统设置 API 供共用设置界面访问；用户操作时浮层通过同源请求读写当前连接服务的设置端点。

## 验收标准

- Proxy 转发聊天请求时，有效系统字段和 timezone 位于顶层 metadata，并与 deviceId 同级。
- Proxy 自定义字段优先于启动检测字段，删除自定义字段后回退到启动检测字段。
- 缺少有效值的字段不会出现在转发 metadata 中；调用方同名字段也不会被当作 Proxy 有效值透传。
- GET 和 PUT API 的响应及输入语义与 Integration 一致，保存后可从两个服务读取共享覆盖值。
- 地区来源为操作系统或区域 locale 设置，不基于 IP。
- 更新范围限于 Proxy Go 实现和共用前端交互，不修改 Java 代码。

## 相关实现位置

- proxy/system_metadata.go：操作系统探测及聊天 metadata 注入。
- proxy/environment_settings.go：共享 SQLite 设置、缓存及 API。
- proxy/main.go：设置 API 路由和模型请求转发入口。
