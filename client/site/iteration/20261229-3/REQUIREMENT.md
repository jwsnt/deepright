# Iteration 20261229-3：从 SSE 选区追加到 Chat 便签

## 第一性原则

从 SSE 助手回复中摘录的内容应能直接保存到当前会话的便签，避免手动复制并重新定位输入框。追加需保留选区可见文字及 Chat 归属；便签数据、展开状态和动画仍由 Site 管理。

## 需求

### 入口与选区内容

- 在现有 SSE 回复选区工具栏的“标注”按钮右侧增加 `便签` 按钮。若选区已存在标注而按钮显示“修改”，`便签` 仍保持可见；原有“删除”按钮继续工作。
- 入口沿用现有可标注的已完成 SSE 助手回复选区。点击后将选区中用户可见的文字作为纯文本追加到当前 Chat 便签；不复制 Markdown/HTML 标记，不把链接、文件等渲染内容转换为资源气泡。
- 单独点击 SSE 助手回复中的文件或 URL 后，在现有操作浮层中于 `复制` 按钮之后增加 `便签`，后续 `预览`、`下载文件`、`打开目录` 或 `打开` 操作仍按原顺序保留。
- 文件或 URL 的 `便签` 操作追加与同一浮层 `复制` 操作相同的完整路径或 URL，并按输入区现有规则立即转换为文件或 URL 气泡；气泡保留完整原始值，显示标签沿用现有摘要规则。
- 便签已有有效内容时，在其后换行再追加；选区自带的换行需要保留。空白选区不执行追加。
- 追加只作用于选区所属的当前 Chat，不切换会话，不修改居中输入框或备忘录，也不写入其他 Chat 的便签。

### 便签状态与持久化

- 点击 `便签` 后，如果便签收起则展开；如果已经展开则保持展开，不重复切换开合状态。
- 追加后将焦点移到便签末尾并滚动到最新内容，便于继续编辑。
- 复用现有 Chat 便签 HTML 草稿、本地保存与刷新恢复机制；不新增 storage key、服务端 API 或便签数据结构。

### 字符限制

- 追加沿用便签现有 `5000` 字符上限。
- 如果本次追加将导致便签超限，显示现有输入长度提示，不追加部分文字，原有便签内容保持不变。

### 收缩飞入动画

- 点击后，从原选区或文件/URL 锚点位置显示所选文字、路径或 URL 的短预览，并将其向右下角便签编辑区平移、缩小并淡出；结束后对编辑区提供到达反馈。
- 动画沿用便签 `新会话` 按钮飞向左侧会话列表的 `760ms` 时长和 `cubic-bezier(.2,.8,.24,1)` 曲线。
- 动画仅作反馈，不延迟持久化或影响文本内容。系统启用 `prefers-reduced-motion` 时跳过飞行，追加内容仍立即可见。
- 原有 `标注`、`修改`、`删除`、标注新手引导、标注数据和高亮展示行为保持不变。

## 技术方案

### 选区捕获与便签追加

- 在 `#pageAnnotationToolbar` 中紧邻 `pageAnnotationToolbarBtn` 增加 `pageAnnotationToolbarNoteBtn`，点击调用 `appendPageAnnotationSelectionToStickyNote()`。由现有工具栏 `pointerdown` 处理阻止焦点切换提前清除选区。
- 复用 `pageAnnotationState.selection` 中的 `quote` 和 `chatId`，并记录选区矩形供动画使用。执行前校验所选 Chat 与当前活动 Chat 一致，避免把旧选区写入别的会话。
- 扩展 `buildMessageFileActionItems()` 和 `buildMessageHttpActionItems()`，仅从 SSE 消息路径锚点操作浮层启用 `便签` 动作，并放在 `复制` 之后；捕获打开浮层时的 Chat ID 和路径锚点矩形。居中输入框内的文件气泡菜单不增加此动作。
- 将两类入口汇入 `appendTextToStickyNote(text, sourceRect, expectedChatId, options)`，统一复用本地便签展开、Chat 校验、字符数检查、插入、持久化、焦点定位和飞入动画；选区文字保持纯文本，文件/URL 操作入口按现有输入气泡规则把匹配到的目标转成气泡。
- 调用 `syncStickyNoteView()` 获取当前 Chat 的便签编辑区；通过 `extractContent(input, true)` 检查当前内容和追加后长度。超限时调用 `showEditableInputLimitToast()` 并退出，不修改原内容。
- 便签尚未展开时设置 `stickyNoteState.open = true` 并同步视图；已展开时保持 `true`，不调用会反转状态的 `toggleStickyNote()`。
- 以文本节点插入选区字符串；在原便签已有有效内容且没有尾部换行时插入一个 `<br>`，将选区内的 CR/LF 换行逐个转换为 `<br>`。避免将 SSE 文本解释为 HTML 或转换成资源气泡。
- 追加后调用 `persistStickyNote()` 同步保存，通过 `focusEditableInput()` 将编辑光标移至末尾，并将便签输入区滚动到最新内容。

### 动画

- `capturePageAnnotationSelection()` 额外记录 `Range.getBoundingClientRect()` 的坐标，点击时若原 Range 仍有效则优先取实时坐标。
- `showMessagePathActionsForAnchor()` 为文件/URL 操作保存链接矩形和来源 Chat ID，并传给对应的便签动作；点击后使用链接所在位置作为飞入起点。
- `animateStickyNoteSelectionFlight()` 创建 `aria-hidden` 的临时文字预览元素，使用 Web Animations API 向便签编辑区中心移动；该元素复用 `.sticky-note-new-chat-flight` 的视觉样式与相同的收缩、淡出关键帧参数。
- 动画使用与新会话相同的 `760ms` 和 `cubic-bezier(.2,.8,.24,1)`。结束时移除临时元素并短暂高亮便签编辑区。启用减少动态效果时不执行飞行；DOM 插入和保存不依赖动画完成事件。

### 服务端边界

- 选区追加是浏览器本地编辑，不触发 Integration/Proxy 请求，不写入聊天日志或 SSE 事件。
- 用户稍后手动发送便签内容时，仍通过既有标准聊天流程提交；本迭代不改请求合同、metadata 或上游服务。

## 验收标准

- 框选有效的 SSE 助手回复文字后，工具栏在“标注”右侧显示 `便签`；已有标注时，修改/删除入口仍正常显示和工作。
- 单独点击 SSE 回复中的文件或 URL 后，操作浮层按钮顺序为 `复制`、`便签`，随后保持原有预览、下载、打开目录或打开按钮；点击 `便签` 追加同一复制操作使用的完整值，并立即转换为对应气泡。
- 点击后，所选可见文字以纯文本追加到该 Chat 的便签末尾，已有内容保留，换行保留，并能在刷新后恢复。
- 收起的便签自动展开；已展开便签保持展开。追加后焦点与滚动位置到便签末尾。
- 预计追加内容超过 `5000` 字符时，出现现有长度提示且不写入任何部分内容。
- 正常动画从文字选区或文件/URL 链接收缩飞入便签输入区；启用减少动态效果时，文字仍追加并立即显示。
- 不发生跨 Chat 追加，不触发聊天网络请求，不影响 SSE 状态、现有标注行为或后续普通聊天请求。

## 相关实现位置

- `site/index.html`：`#pageAnnotationToolbar`、`capturePageAnnotationSelection()`、`appendPageAnnotationSelectionToStickyNote()`、`animateStickyNoteSelectionFlight()`、`syncStickyNoteView()` 与 `persistStickyNote()`。
- `site/USER_GUIDE.md`：Chat 便签及选区工具栏使用说明。
- `integration/iteration/20261229-3/REQUIREMENT.md`、`proxy/iteration/20261229-3/REQUIREMENT.md`：选区追加的服务端职责边界。
