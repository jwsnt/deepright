# MCP HTML 快捷发送

MCP 工具可以在 `content[].text` 中返回 HTML。Site 会清洗 HTML 后展示。用户点击带有受限动作标记的控件时，Site 会把控件上的消息文本作为用户消息发送到当前会话。

## 编写一个快捷发送控件

将动作写成 `data-action="send-message"`，把要发送的文本放在 `data-message`：

```html
<button type="button" data-action="send-message" data-message="今天的天气">
  点击发送：今天的天气
</button>
```

目前支持 `button`、`div` 和 `img` 作为发送控件。普通 `a` 可展示安全链接，但不触发发送动作。例如，图片本身可以触发发送：

```html
<img
  src="data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 120 60'%3E%3Crect width='120' height='60' fill='%23dbeafe'/%3E%3Ccircle cx='92' cy='22' r='14' fill='%23fbbf24'/%3E%3C/svg%3E"
  alt="点击发送：今天的天气"
  role="button"
  tabindex="0"
  data-action="send-message"
  data-message="今天的天气"
>
```

对 `div`、`img`，若需要键盘操作，请设置 `role="button" tabindex="0"`。Enter 和空格可以触发发送；图片还应提供描述用途的 `alt`。

`form`、`label` 和 `input` 可用于展示表单字段。聊天快捷发送按钮用 `type="button"`，并把要发送的固定文本放在 `data-message`：

```html
<form aria-label="天气快捷提问">
  <label for="weather-question">快捷问题</label>
  <input id="weather-question" name="question" type="text" value="今天的天气">
  <button type="button" data-action="send-message" data-message="今天的天气">
    发送到当前会话
  </button>
</form>
```

该动作发送 `data-message` 的值，不会读取 input 当前被用户编辑后的内容。

## 发送行为

- 消息发到用户点击时的当前会话。方法会走 Site 现有发送流程，不需要在 HTML 中写脚本。
- 当前会话正在生成时，消息会加入待发送队列。已有的输入草稿会保留。
- 空消息和超过输入长度上限的消息不会发送。
- `data-message` 是纯文本参数。不要把 HTML、JS 代码或 `onclick` 写进参数。
- 只有助手回复里的 `button`、`div`、`img` 会响应这个动作；`a` 不支持发送动作，未知 `data-action` 也不会调用方法。

## 安全边界

不要使用 `<script>`、`onclick`、`onsubmit` 或 `href="javascript:..."`。Site 不执行这些代码。需要触发 JS 时使用受限的 `data-action`，不要让模型生成任意函数名或代码字符串。

表单的 `action` 只允许本站地址，但同源限制不能阻止表单误触发本站有副作用的接口。需要提交表单时，只使用可信端点，并确保服务端做授权和 CSRF 校验。不要让 AI 表单收集密码或其他敏感凭据。

九宫格九项图文快捷动作的完整 HTML Demo 见 [JS_FUN.md](../../JS_FUN.md)。Modern MCP 直返测试样例位于 `../../../../right-framework/src/test/resources/mcp/integration/direct_response.html`。
