# Iteration 20261229-2：从便签新建会话并发送内容

## 第一性原则

便签中的临时想法应能直接成为一个独立新会话的第一条请求。创建的新会话沿用便签所属当前会话的 Agent，但不切换当前活动会话；即使当前会话正在执行，也必须保持其选中状态和运行过程。便签内容通过前置校验并写入新 Chat 后，清除本次提交的原便签快照；等待校验期间用户新增或修改的便签内容必须保留。会话列表容量、请求发送、文件气泡和消息历史均复用 Site 现有机制，不另建并行流程。

## 需求

### 操作入口

- 在右下角 Chat 便签底部增加 `新会话` 按钮，顺序为 `新会话`、`对话框`、`备忘录`、`清空`。新按钮紧邻并位于 `对话框` 左侧。
- 按钮仅在便签打开时出现，视觉样式与其余底部操作一致；窄视口下仍需容纳在便签宽度内。
- 防止快速重复点击导致连续创建多个会话；语音输入锁定或新手引导进行时遵守现有输入限制。

### 新建会话和 Agent 绑定

- 点击后，使用便签当前所属 Chat 绑定的 Agent 新建一个 Chat。创建时读取当前 Chat 的 Agent ID 并明确绑定到新 Chat，不依赖切换会话后的异步 UI 状态。
- 新 Chat 使用现有新建会话逻辑生成 ID、绑定当前可用模型、初始化会话开关并写入本地会话列表；新 Chat 在后台创建，不设为活动会话，当前 Chat ID 和页面选中态保持不变。
- 创建和发送不得取消、暂停或覆盖当前活动 Chat 的请求、SSE 连接、输入草稿、消息展示或会话开关。当前 Chat 正在执行时，新 Chat 的首条请求应按新 Chat ID 独立发送。
- 新建会话必须遵守现有最多 10 个会话的限制。达到上限时显示现有“会话数量已达上限（10个）”提示，不创建 Chat、不发送消息、不播放成功动画，原便签内容保持不变。
- 便签内容为空或仅包含空白时不创建会话，并提示没有可发送内容。

### 发送便签内容

- 新会话创建成功后，将点击前捕获的便签内容作为新 Chat 的第一条用户请求，直接通过居中对话框的标准发送流程提交。请求目标显式指定新 Chat ID，不依赖活动会话切换；活动会话保持原值。
- 保留便签中的换行、文件、图片、视频、URL、技能及 Agent 气泡语义。资源气泡按现有请求格式展开为路径或 URL，技能和 Agent 气泡继续使用现有显式 token 格式；文件来源 Agent 继续记录在 Site 本地的 user message 中，供历史气泡和跨 Agent 文件操作使用。
- 自动发送不得把旧 Chat 的待编辑输入或页面标注拼进新 Chat 的请求，也不得从旧 Chat 的可视化开关状态覆盖新 Chat 的默认状态。
- 发送继续使用现有模型选择、Agent 校验、字符数限制、请求 metadata、SSE 流式展示、错误处理和停止机制。
- 如果创建成功但请求在 user message 写入新 Chat 前因 Agent、模型或其它校验失败，保留原便签内容供用户切回原 Chat 后重试。user message 写入新 Chat 后清空原便签；上游随后失败时，失败请求及重试入口仍按居中对话框的现有规则展示。
- 如果前置校验期间便签内容被用户修改，仍发送点击时捕获的快照；仅当源便签未改变时清除它，否则保留更新后的便签内容。

### 成功动画

- 新 Chat 创建成功后播放一段从便签 `新会话` 按钮飞向左侧新 Chat 条目的收起动画；飞行目标为新建 Chat 的列表项。动画只反馈列表中新条目的创建，不触发对条目的点击或会话切换。
- 左侧 Sidebar 收起、列表项不可见时，动画目标回退到左侧 Sidebar 展开按钮。
- 动画为纯展示，不延迟消息创建或发送，不更改 Sidebar 展开状态，不拦截其它操作。系统启用减少动态效果时跳过飞行并保留轻量静态反馈。
- 达到会话上限、便签为空或创建失败时不播放成功动画。

## 技术方案

### 入口与创建

- 在 `site/index.html` 的 `#stickyNoteWidget` footer 中将 `stickyNoteNewChatBtn` 放在现有“对话框”按钮之前，调用 `createChatFromStickyNote(event)`。按钮保持 `type="button"`，使用现有便签按钮布局及主题变量。
- 在点击处理开始时捕获 `sourceChatId`、`getChatAgentId(sourceChatId)`、便签请求文本、`collectFileOwnersFromInput(noteInput)` 和按钮 `getBoundingClientRect()`。先捕获来源，再调用创建函数的 `activate: false` 分支；该分支只添加并渲染新列表项，不切换会话或关闭便签。
- 复用 `createNewChat(undefined, { agentId: sourceAgentId, activate: false, onCreated })`。为 `createNewChat` 增加可选 `agentId`、`activate` 和 `onCreated` 参数：普通调用仍沿用全局当前 Agent 并按原行为切换；便签入口用 `activate: false` 只登记并渲染新列表项，通过 `onCreated` 得到新 Chat ID。会话上限仍由该函数统一检查并调用现有 `showLimitToast()`。
- 创建失败立即结束流程，不删除便签、不触发动画或发送。通过 `stickyNoteNewChatPending` 和按钮 `disabled` 组合防止重复点击；该状态保持到消息写入新 Chat 的 `onDispatched` 回调，或发送在写入消息前失败。创建本身失败时在 `finally` 中恢复状态。

### 内容提取与发送

- 在创建新 Chat 前调用 `extractRequestContent(noteInput).trim()` 固化便签内容。该方法会按请求格式展开文件和 URL 资源气泡，同时保留技能及 Agent token；使用文件气泡的 `fileOwners` 映射保留跨 Agent 附件归属。
- 不依赖新 Chat 的居中编辑框完成交接，直接调用 `sendCenterMessage(message, options)` 并显式传入新 Chat ID、`fileOwners`、`includePageAnnotations: false`、`clearInputAfterSend: false` 和 `skipSyncToggles: true`。这样既不会切换或清空当前 Chat 的编辑框，也避免当前 Chat 的标注或 UI 开关进入新 Chat 请求。
- `sendCenterMessage` 使用显式新 Chat ID 作为发送目标；目标 Chat 处于非活动状态时，消息与 SSE 状态保存在新 Chat 下，左侧列表更新新会话摘要，当前中央对话、输入草稿和运行中请求不变。用户之后手动点开新 Chat 时，继续使用现有历史/流状态恢复逻辑。
- 保留 `sendCenterMessage` 内建的 5000 字符校验、模型/Token 检查、Agent 有效性检查、metadata 生成、消息保存、SSE 发送及失败恢复流程；不另造 fetch 或 SSE 通道。
- 通过 `sendCenterMessage` 的 `onDispatched` 回调，在新 Chat 的 user message 写入后比较源便签的持久化 HTML 与点击时快照：仍相同时删除 `chatStickyNotes[sourceChatId]` 并清空仍绑定源 Chat 的输入；若等待期间内容已变化，则保留并立即持久化新内容。前置校验失败、不写入 user message 时不清除便签。

### 动画与会话定位

- 使用捕获的按钮矩形创建一个 `aria-hidden` 的临时视觉元素，采用 Web Animations API 将其平移至 `.chat-item[data-chat-id]` 的中心，同时缩小并淡出；结束后移除临时元素，并短暂高亮目标会话。
- 不通过拼接用户提供的 Chat ID 构造 CSS 选择器；从现有 `.chat-item` 节点按 `dataset.chatId` 匹配目标，避免转义问题。
- 找不到可见列表项时定位 `.sidebar-toggle`。检测 `prefers-reduced-motion` 后跳过飞行，确保动画失败不影响创建或请求。

### 持久化与职责

- Chat 列表、活动 Chat、会话 Agent/模型和便签内容继续走现有 `saveChats()` 本地持久化结构。便签只有在标准发送流程将 user message 写入新 Chat 后才从源 Chat 的持久化数据中删除。
- 新 Chat ID 由 Site 的现有 UUID 逻辑产生。Integration 和 Proxy 通过标准请求 metadata 接收 `agentId`、`chat` 和 `type: page_session`，无需新增“创建 Chat”API、服务端会话表或容量配置。

## 验收标准

- 便签底部按钮顺序正确，新会话按钮位于“对话框”左侧，四个按钮在固定便签宽度内可见且可点击。
- 活动 Chat 已绑定 Agent A 时点击新会话，新 Chat 和请求均绑定 Agent A，即使页面 Agent/UI 正在切换也不串用其它 Agent。
- 新 Chat 创建后，便签文本自动成为其首条 user message 并通过居中对话框的标准发送流程提交；当前对话视图不变，选中新 Chat 后可在其历史中查看消息和 SSE 响应。
- 文件、图片、视频、URL、技能和 Agent 气泡按现有格式发送，文件来源 Agent 随消息保留。
- 会话数达到 10 时不创建或发送，显示原有上限提示；便签保留，且没有成功动画。
- 空便签不会创建 Chat；重复快速点击最多只创建一个 Chat。
- user message 写入新 Chat 后，未变化的源便签快照会清空且重启后不恢复；前置校验失败时保留便签，校验期间新增的便签内容也会保留。
- 创建后活动 Chat ID 保持不变；当前 Chat 正在执行时，它的 SSE、停止控件、消息区、输入草稿和会话状态继续正常工作，新 Chat 的首条请求在独立 Chat ID 下发送。
- 成功动画由按钮飞向新 Chat 条目并收起；动画期间及结束后都不会自动选中新 Chat。Sidebar 收起时使用展开按钮作为目标。减少动态效果偏好下不播放飞行动画，功能仍可用。
- 居中对话框中已有草稿、旧 Chat 的页面标注或开关状态不会被错误带入新 Chat 的自动请求。

## 相关实现位置

- `site/index.html`：便签 UI、`createChatFromStickyNote`、`animateStickyNoteNewChatFlight`、`createNewChat` 和 `sendCenterMessage`。
- `site/USER_GUIDE.md`：Chat 便签的现行功能说明。
- `integration/iteration/20261229-2/REQUIREMENT.md`、`proxy/iteration/20261229-2/REQUIREMENT.md`：两种服务承载方式下的请求合同与职责。
