# Iteration 20261230-4：Integration 模型强度透传与任务持久化

## 第一性原则

+ 本迭代 Integration 文档和改动限于 integration 模块及其子目录。
+ Integration 按调用方明确提供的请求、任务或插件配置转发请求；不推导模型强度，也不代替站点管理会话状态。

## 技术规范

+ 遵守整体设计文档 ../../../DESIGN.md 和 Integration 模块设计文档 ../../DESIGN.md。
+ 沿用现有聊天转发、备忘录任务和 Connect 插件任务链路，不新增独立管理服务。
+ reasoning_effort 保持现有字段名、取值和含义，不作改名或语义变更。

## 需求

+ 聊天请求可携带可选的 metadata.capability_level，取值为 fast、base、deep；该值位于 metadata 内，与 metadata.complexity 和 metadata.reasoning_effort 同级。
+ 站点三步设置流程只会发送 Fast/Deep 对应的 fast/deep；选择 Auto 时完全省略 capability_level。Integration 不向站点补发 base。
+ 站点默认显示 Auto，但用户必须点击 Auto 才能进入下一步；点击 Auto 仍表示未指定模型强度，不产生 capability_level。Base 是下游可接受的 metadata 值，不是站点三步浮层中的选项。
+ capability_level 缺失表示调用方未指定模型强度。Integration 不补默认值，不发送 Auto，也不把 capability_level 搬到 metadata 外层。
+ metadata.reasoning_effort 按现有合同接收和转发，不因模型强度开关状态而修改或删除。
+ 站点开启 Thinking 时总会发送 metadata.reasoning_effort；默认 Medium（medium）即使用户未主动选择也会发送。Integration 按现有规则保留有效值，Thinking 关闭时沿用删除该字段的既有规则。
+ 当 metadata.thinking=false 时，Integration 删除 metadata.reasoning_effort 和 metadata.capability_level；模型强度仅在 Thinking 开启时有效。
+ 备忘录创建、更新接口接受 capability_enabled 与 capability_level，使任务能够分别保存是否指定模型强度及所选档位。任务触发时，仅当 Thinking 与 capability_enabled 都为 true，才将 capability_level 加入聊天请求 metadata。
+ 备忘录请求未给出 reasoning_effort 时按 medium 保存；Thinking 开启的任务执行请求将保存值（默认 medium）写入 metadata.reasoning_effort，Thinking 关闭时不写入。
+ Connect 插件配置保存 capability_enabled 与 capability_level。由插件产生并进入任务队列的即时任务及后续执行，沿用配置中的选择；Thinking 关闭或 capability_enabled=false 时，执行请求不包含 metadata.capability_level。
+ 配置作用域由调用入口决定：居中聊天由站点按 chatId 隔离；备忘录强度随各任务保存；飞书和邮件强度随各自 Connect 插件配置保存。Integration 不把这些状态提升为共享的 Agent 配置。
+ 数据库使用当前版本的建表结构，task_meta、task_detail 和 Connect 配置表需包含相应字段。不增加旧库 ALTER TABLE、自动迁移或数据回填；运行旧结构数据库时按部署流程重建数据库。

## 实现约束

+ 聊天转发保留有效的 metadata.capability_level 字符串，并维持 metadata 结构。不得把 Auto、capability_enabled 或单独名为 capability 的属性写入聊天请求 metadata。
+ Integration 可在备忘录和 Connect 的内部请求/持久化模型中使用 capability_enabled 表示选择开关；它是任务状态，不是聊天 metadata 字段。
+ task_meta 与 task_detail 同步保存 reasoning_effort、capability_enabled 和 capability_level，确保重复任务生成详情、任务编辑、立即任务桥接及定时执行都沿用所选状态。
+ Connect 配置表在最新 schema 中保存 capability_enabled 和 capability_level；配置读取、更新及 CLI 均使用同一字段语义。
+ Integration 不实现站点 UI、不保存聊天会话偏好、不引入 Agent 全局模型强度；模型选择由上游既有请求处理链路根据 metadata 完成。

## 验收标准

+ Thinking 开启且聊天 metadata 含 fast、base 或 deep 时，转发后的 metadata 保留相同 capability_level，且它与 complexity、reasoning_effort 同级；Thinking 关闭时删除该字段。
+ 站点点击 Auto 后可继续完成其余设置，但聊天请求中不包含 capability_level；站点选择 Fast/Deep 时才分别发送 fast/deep。Integration 不把默认 Auto 写成 base。
+ 请求不含 capability_level 时，Integration 不添加该字段；Thinking=true 且收到有效 reasoning_effort=medium 时保持该值转发，不要求用户曾主动点选 Medium。Thinking=false 时删除 reasoning_effort。
+ Thinking=false 或 capability_enabled=false 的备忘录或插件任务执行时不发送 metadata.capability_level；两者都为 true 时才发送所选的 fast、base 或 deep。
+ 新建或编辑的备忘录、重复任务详情、Connect 插件配置及即时任务桥接都保存并恢复启用状态和所选档位。
+ Thinking 开启的站点请求总会携带 reasoning_effort；默认 Medium 即使只点击默认项继续也会发送 medium。任务创建未提供 reasoning_effort 时仍按 medium 保存，Thinking 开启的任务执行时发送保存值。
+ 最新 schema 可直接初始化所需字段；代码不尝试迁移或修补旧 schema。

## 相关实现位置

+ main.go：聊天 metadata 转发、备忘录 API、任务表 schema、任务持久化与执行。
+ connect/connectsvc：Connect 配置 schema、读写、CLI 及插件即时任务桥接。
