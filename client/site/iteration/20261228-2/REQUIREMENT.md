# Iteration 20261228-2：会话级只读模式

## 第一性原则

只读状态属于单个 Chat 会话。切换会话或刷新页面后状态仍应恢复，并在该会话的每次聊天转发请求中通过顶层 `metadata.readonly` 传递。Integration 和 Proxy 合并并转发该请求字段时必须保留它。

## 需求

- 在居中会话工具栏的 ChatID 按钮与清空会话按钮之间增加只读图标；没有当前会话时禁用该按钮。
- 点击图标只切换当前会话的只读状态。开启时图标高亮，关闭时恢复普通颜色，并更新可访问名称和悬停提示。
- 每个 Chat 分别保存只读状态。切换会话、刷新页面或恢复会话后，应恢复各自状态。
- 只读开启时，发送到聊天接口的请求在顶层 `metadata` 中包含布尔值 `readonly: true`；关闭时删除该字段，不发送 `readonly: false`。
- 手动发送、排队后实际发送、重试及编辑后重发都按目标 Chat 当前状态生成请求 metadata。切换状态后，随后实际发出的请求使用最新值。
- 每次切换后，通过左侧虚拟文件系统 Tips 显示“已开启只读模式”或“已关闭只读模式”。
- `readonly` 是请求级字段，与 `terminal`、`chat`、`agentId` 等字段同处聊天请求的顶层 metadata；不得写入 Agent metadata 或共享持久配置。

## 技术方案

- 在居中会话工具栏中放置锁形按钮，并通过会话切换同步按钮的高亮、禁用、`title`、`aria-label` 和 `aria-pressed` 状态。
- 将 `chatReadonly` 按 ChatID 保存到现有聊天存储 payload，并纳入单会话保存、恢复、压缩及运行时同步流程。
- 在聊天请求的最终组装阶段，以目标 `chatId` 读取当前 `chatReadonly`：开启则写入布尔值 `true`，关闭则删除已有的 `readonly`。这样排队请求不会依赖入队时捕获的旧开关值。
- 状态切换时调用虚拟文件系统的 Tips 提示，不改变其他开关及请求流程。
- Integration 和 Proxy 保留通用请求 metadata 合并逻辑，不将 `readonly` 当作顶层请求字段别名处理，也不写入 Agent 配置。

## 验收标准

- 只读图标位于 ChatID 图标右侧、清空会话按钮左侧；开启时高亮，无会话时禁用。
- 在会话 A 开启只读后切换到会话 B，B 保持关闭；切回 A 后仍为开启。刷新后各会话状态仍正确。
- 开启时请求 JSON 的 `metadata.readonly` 是布尔值 `true`，与其他 metadata 字段同级；关闭时请求中没有 `readonly`。
- 排队、重试及编辑后重发最终发送时使用目标会话当时的开关值；切换开关影响后续请求。
- 切换开关时左侧虚拟文件系统区域出现对应提示。
- Integration 和 Proxy 收到 `metadata.readonly: true` 后原样保留该布尔值；字段缺省时不新增 `readonly: false`，且不持久化该字段。

## 实现位置

- `site/index.html`：会话工具栏按钮、`chatReadonly` 状态、聊天存储 payload、切换提示及请求 metadata 组装。
- `integration/main.go`：`handleChatCompletions` 的请求 metadata 合并、清理与转发。
- `proxy/main.go`：`HandleChatCompletions` 的请求 metadata 合并与上游转发。
- `connect/sharedutil/convert.go`：`MergeMetadataFields` 通用 metadata 合并。
