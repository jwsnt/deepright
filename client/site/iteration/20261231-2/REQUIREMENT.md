# Site MCP HTML 交互控件与快捷消息发送

本迭代记录 AI/MCP 返回 HTML 的安全展示和用户点击发送能力。页面健康探测需求见 [20261231-1/REQUIREMENT.md](../20261231-1/REQUIREMENT.md)。控件调用协议、示例 HTML 和完整使用方法见 [JS_FUN.md](../../JS_FUN.md)；修改本文件中的调用协议、安全边界或交互方式时，必须同步更新 JS_FUN.md 和对应示例。

## 第一性原则

AI/MCP 返回的 HTML 是不可信展示内容。页面只允许经过白名单过滤的 HTML，以及用户明确点击或键盘激活后调用的固定应用动作；不执行返回内容中的任意 JavaScript。

## 需求

### HTML 展示

- MCP `content[].type="text"` 可以包含 HTML 字符串。消息仍经过 Markdown 解析和 HTML 白名单过滤后展示；`type="text"` 本身不代表执行 HTML 或脚本。
- 支持展示 `form`、`label`、`input`、`button`、`div`、`a` 和 `img`，以及现有白名单中的其他结构标签。
- 仅保留按标签声明的安全属性。`on*` 事件属性、`style`、`srcdoc`、脚本标签和任意生成的 JS 不执行。
- 表单 `action` 只接受当前站点的 HTTP/HTTPS 同源地址；表单 `method` 只接受 GET/POST。`javascript:` 和跨站 action 必须被过滤。
- 图片保留 `src`、`alt`、`width`、`height`、`loading`；允许受限的 `data:image/*` 内嵌图片用于离线示例。可点击图片必须提供有意义的 `alt`。

### 用户点击发送

- 提供固定应用动作 `sendMessageToCurrentChat(text)`，将参数作为一条用户消息加入点击时的当前会话并按现有 `sendCenterMessage` 流程发送。
- HTML 使用 `data-action="send-message"` 和 `data-message="消息文本"` 声明动作和参数。只有助手消息中明确支持的 `button`、`div`、`img` 控件由用户点击或键盘激活后会触发该动作；普通 `a` 仅用于安全链接展示，不触发发送动作；未知动作不执行。
- `button`、`div`、`img` 都支持点击。`div`、`img` 要支持键盘操作时，需用 `role="button" tabindex="0"`；Enter 和空格键触发发送。原生 button 继续采用浏览器键盘行为。
- 点击后只发送 `data-message` 的纯文本，不把参数解析为 HTML 或 JavaScript。发送到点击时的当前会话，不受助手消息中其他会话 ID 影响。
- 空消息被拒绝；文本长度遵守现有输入上限。会话忙时进入现有待发送队列，遵守队列上限；调用不清空用户正在编辑的草稿。
- HTML 中不得通过 `onclick`、`href="javascript:..."`、`eval` 或脚本标签调用该方法。应用代码用委托事件把受限的 `data-action` 映射到固定函数。

### MCP 直返示例

- Modern MCP 的 `direct_response_with_memory` 和 `direct_response_without_memory` 返回同一份图文 HTML；metadata `right/code=916` 和两种 memory 行为保持不变。
- Modern MCP 直返 HTML 以 3 行 × 3 列展示九个可点击功能，依次发送“今天的天气”“今天的新闻”“今天的赛事”“今天的直播”“今天的美食”“今天的股市”“今天的债市”“今天的抖音”“今天的腾讯”。
- 九个格子各有一张离线可用的 SVG 插画和文字说明；每项统一由 div 承载发送动作，Site 的 JS_FUN.md 另提供 button 和 img 示例。
- `mcp_smoke_test.py` 校验两种直返工具的 HTML 内容、3×3 布局、九个 `data-message` 参数、九张图片和九个受限发送动作。

## 技术方案与实现约束

- `sanitizeHtmlFragment` 继续作为所有消息内嵌 HTML 的唯一清洗入口，允许标签与属性采用显式白名单。未知标签只移除标签，不能因此执行其属性或代码。
- `data-*` 属性作为静态动作参数使用；`data-on*` 仍拒绝。委托事件只查找 `#chatContainer .message-wrap.assistant` 下的 `button|div|img[data-action="send-message"]`。`a` 不参与发送动作委托。
- 将 payload 作为普通字符串传给 `sendMessageToCurrentChat`；复用现有发送和待发送队列，不新增网络接口、不拼装请求元数据、不重置输入草稿。
- `sendMessageToCurrentChat` 负责当前会话存在性、空消息和字符上限检查；如果会话忙或正在分发，调用 `queueCenterMessageAfterBusy` 并保留 composer 草稿。
- 用户点击 HTML 表单的 submit 按钮仍可能向同源 action 发 GET/POST。限制同源可以避免跨站外传，但不能阻止误触发本站有副作用的接口；部署方必须对状态修改接口做 CSRF/授权校验，只向可信端点提供表单 action。密码类控件和诱导点击属于 UI 欺骗风险。
- MCP HTML 测试使用单一 `direct_response.html` 文件作为服务端和 smoke test 的共享 fixture，避免期望字符串与实际响应样例不一致。

## 验收标准

- 回复 HTML 中可见表单控件、div、链接、按钮和图片；过滤器拒绝内联 JS、事件属性、`style`、`srcdoc`、`javascript:` URL 和跨站 form action。
- `button`、`div`、`img` 声明 `data-action="send-message"` 后，只能在助手消息中由用户点击触发当前会话发送；div、img 的 `role=button` 和 `tabindex=0` 支持 Enter/空格操作。`a` 上的发送动作不触发。
- `data-message` 被作为纯文本加入当前 Chat 的用户消息并自动发送；空文本和超长文本不发送；会话忙时排队；现有草稿不被覆盖或清空。
- 无 `data-action` 或 action 值不是 `send-message` 的元素不触发应用函数；消息文本中的 HTML/JS 字符串不会被二次解析执行。
- Modern MCP 两个直返工具返回 3×3 九宫格插画快捷操作；Smoke test 校验九个动作文本和九张配图。
- `USER_GUIDE.md` 说明使用步骤、可用标签、键盘操作、数据参数格式和安全限制；本需求变化时同步更新 [JS_FUN.md](../../JS_FUN.md) 的协议和完整 Demo。

## 相关实现位置

- [site/index.html](../../index.html)：HTML 标签/属性清洗、同源 form action 校验、发送动作委托和 `sendMessageToCurrentChat`。
- [JS_FUN.md](../../JS_FUN.md)：内置发送动作协议、单标签示例和图文三动作完整 Demo。
- [USER_GUIDE.md](USER_GUIDE.md)：面向使用者的快捷发送说明。
- `../../../../right-framework/src/test/resources/mcp/integration/direct_response.html`：Modern MCP 直返图文 HTML fixture。
- `../../../../right-framework/src/test/resources/mcp/integration/server.py` 和 `mcp_smoke_test.py`：MCP 直返工具及返回内容检查。
