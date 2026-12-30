# Iteration 20261230-3：Proxy 模型强度透传与任务执行

## 第一性原则

+ 本迭代 Proxy 文档和改动限于 proxy 模块及其子目录。
+ Proxy 根据请求中显式提供的 metadata 或已保存的任务/插件配置转发模型强度；会话选择状态由调用方维护。

## 技术规范

+ 遵守整体设计文档 ../../../DESIGN.md 和 Proxy 模块设计文档 ../../DESIGN.md。
+ 保持现有聊天转发、SSE 响应、备忘录 API 和 Connect 桥接合同。
+ reasoning_effort 保持原字段和既有处理方式。

## 需求

+ Proxy 接受可选的 metadata.capability_level，合法值为 fast、base、deep。该字段位于 metadata 内，与 metadata.complexity 和 metadata.reasoning_effort 同级。
+ 站点的强度配置流程只发送 fast 或 deep；Auto 表示未指定并省略 capability_level。Proxy 不为站点补发 base。
+ 站点默认显示 Auto，但用户必须点击 Auto 才能进入下一步；点击 Auto 仍表示未指定模型强度，不产生 capability_level。Base 是 Proxy 可接受的下游 metadata 值，不是站点浮层选项。
+ 未提供 capability_level 表示未指定模型强度；Proxy 不补 Auto 或默认值，不从 thinking、reasoning_effort 或 complexity 推断该字段。
+ 聊天转发保留 metadata.capability_level，不将它移至顶层、不改名、不作为 Proxy 全局配置。reasoning_effort 继续按既有合同透传。
+ 站点开启 Thinking 时总会发送 metadata.reasoning_effort；默认 Medium（medium）即使用户未主动选择也会发送。Proxy 保持既有处理：有效值透传，Thinking 关闭时移除 reasoning_effort。
+ 当 metadata.thinking=false 时，Proxy 同时删除 metadata.reasoning_effort 和 metadata.capability_level；模型强度仅在 Thinking 开启时有效。
+ 备忘录创建、更新与任务详情接口保存 capability_enabled 和 capability_level。定时及即时任务执行时，仅在 Thinking 与 capability_enabled 都为 true 时，将 capability_level 放入实际聊天请求的 metadata。
+ 备忘录请求未给出 reasoning_effort 时按 medium 保存；Thinking 开启的任务执行请求将保存值（默认 medium）写入 metadata.reasoning_effort，Thinking 关闭时不写入。
+ Proxy 承载的 Connect 配置和 pending request 到任务表的即时任务链路，需保留启用状态及所选档位；Thinking 或模型强度未启用时不在下游请求 metadata 中传入 capability_level。
+ 配置作用域由调用入口决定：居中聊天由站点按 chatId 隔离；备忘录强度随各任务保存；飞书和邮件强度随各自 Connect 插件配置保存。Proxy 不把这些状态提升为共享的 Agent 配置。
+ 当前 SQLite 建表 schema 包含任务和 Connect 配置所需字段。不添加旧库 schema 迁移、自动回填或兼容层；使用当前版本的数据库结构运行。

## 实现约束

+ 对话请求的 capability_level 仅在 metadata 中传递，并保持 fast、base、deep 字符串值。
+ capability_enabled 是任务或插件配置中的持久化状态，不是聊天 metadata 字段；不得把 Auto 写入 metadata，也不得另发名为 capability 的属性。
+ task_meta 与 task_detail 都保存 capability_enabled 和 capability_level，保证任务编辑、周期任务详情补齐、Connect 即时任务落库及任务执行使用同一选择。
+ Proxy 不实现选择 UI、会话状态管理或 Agent 全局配置。模型档位到具体模型的选择由下游既有请求处理逻辑负责。

## 验收标准

+ Thinking 开启且输入 metadata.capability_level 为 fast、base 或 deep 时，聊天代理请求保留相同字段和值，且它与 complexity、reasoning_effort 同级；Thinking 关闭时删除该字段。
+ 站点点击 Auto 后可继续完成其余设置，但请求中不包含 capability_level；站点选择 Fast/Deep 时才分别发送 fast/deep。Proxy 不把默认 Auto 写成 base。
+ 缺少 capability_level 的聊天请求不会被 Proxy 补上字段；Thinking=true 且收到有效 reasoning_effort=medium 时照常透传，无论用户是否主动选择过 Medium。Thinking=false 时删除 reasoning_effort。
+ Thinking 开启的站点请求总会携带 reasoning_effort；默认 Medium 即使用户只点击默认项继续也会发送 medium。任务创建未提供 reasoning_effort 时仍按 medium 保存，Thinking 开启的任务执行时发送保存值。
+ Thinking=false 或 capability_enabled=false 的任务执行请求不含 metadata.capability_level；两者都为 true 时才包含所选档位。
+ 备忘录、重复任务详情、Connect 配置和 Connect 即时任务链路都能保存并使用启用状态及档位。
+ 新 schema 支持所有读写路径；启动和运行过程中没有旧库自动迁移或字段回填。

## 相关实现位置

+ main.go：聊天转发、Cron API 与执行、SQLite schema、Connect 路由和即时任务桥接。
+ connect/connectsvc：Connect 配置及请求状态读写。
