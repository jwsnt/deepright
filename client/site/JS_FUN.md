# Site 内置 JS 动作：向当前会话发送消息

本文定义助手/MCP 返回 HTML 可以调用的有限前端动作，以及完整的图文快捷提问 Demo。需求变更时同步维护 [`iteration/20261231-2/REQUIREMENT.md`](iteration/20261231-2/REQUIREMENT.md)、同目录的 `USER_GUIDE.md` 和 Modern MCP 的 [`direct_response.html`](../../right-framework/src/test/resources/mcp/integration/direct_response.html)。

## 1. 内置方法

Site 提供 `sendMessageToCurrentChat(text)`。它将 `text` 加入用户消息并发送到调用时的当前会话，复用 `sendCenterMessage` 的发送链路。

```js
await sendMessageToCurrentChat('今天的天气');
```

方法行为：

- 去掉首尾空白；空消息不发送。
- 使用当前活动会话。如果活动会话不存在或已删除，不发送。
- 遵守输入框的最大字符长度。
- 会话正忙或正在分发请求时，把消息加入该会话的现有待发送队列；队列已满时按现有队列提示处理。
- 不读写输入框草稿，不附加页面标注。
- 返回 `Promise<boolean>`；`await` 后，成功开始发送或成功入队为 `true`，校验失败为 `false`。

该函数供 Site 的可信前端 JavaScript 使用。MCP 返回 HTML 不通过内联脚本直接调用函数，而是声明 `data-action`，由 Site 的事件委托触发。

## 2. HTML 动作协议

控件使用两个数据属性：

| 属性 | 值 | 含义 |
| --- | --- | --- |
| `data-action` | `send-message` | 调用固定的当前会话发送动作 |
| `data-message` | 普通文本 | 作为发送方法的 `text` 参数 |

Site 只处理助手消息中的 `button`、`div`、`img`。普通 `a` 可用于展示安全链接，但不会触发发送动作。其他标签或未登记的动作名称不会触发 JS。`data-message` 按字符串处理，不会二次解析成 HTML 或 JavaScript。

### Button

```html
<button type="button" data-action="send-message" data-message="今天的天气">
  发送：今天的天气
</button>
```

### Div

```html
<div
  role="button"
  tabindex="0"
  data-action="send-message"
  data-message="今天的新闻"
  aria-label="发送：今天的新闻"
>
  点击发送：今天的新闻
</div>
```

### 普通链接

`a` 仍可用于普通网页链接，但不支持 `data-action="send-message"`。需要点击发送时，请使用上面的 `button` 或 `div` 示例。`div` 和 `img` 配置 `role="button" tabindex="0"` 后可用 Enter 或空格操作；原生 `button` 使用浏览器默认键盘行为。

### Image

```html
<img
  src="data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 120 60'%3E%3Crect width='120' height='60' fill='%23dbeafe'/%3E%3Ccircle cx='92' cy='22' r='14' fill='%23fbbf24'/%3E%3C/svg%3E"
  alt="点击发送：今天的天气"
  width="240"
  height="120"
  role="button"
  tabindex="0"
  data-action="send-message"
  data-message="今天的天气"
>
```

图片可直接承载动作，也可以放在有动作的 `div` 里面。图片需要有描述用途的 `alt`；应用保留 `src`、`alt`、`width`、`height`、`loading` 属性。`data:image/*` 可用作离线演示图。

### Form、Label 和 Input

这些标签可以用于展示表单字段。若按钮的用途是发送聊天消息，使用 `type="button"` 配合受限动作；不要依赖 `action` 调用 JS。`data-message` 是发送参数，方法不会自动读取旁边 input 的实时值。

```html
<form aria-label="天气快捷提问">
  <label for="weather-question">快捷问题</label>
  <input id="weather-question" name="question" type="text" value="今天的天气">
  <button
    type="button"
    data-action="send-message"
    data-message="今天的天气"
  >
    发送到当前会话
  </button>
</form>
```

## 3. 九宫格图文 Demo

完整样例用 HTML table 组成 3 行 × 3 列；九个格子各含独立的内嵌 SVG 插画、标题和用途说明。点击相应插画或控件会把对应问题发送到当前会话。消息依次为：“今天的天气”、“今天的新闻”、“今天的赛事”、“今天的直播”、“今天的美食”、“今天的股市”、“今天的债市”、“今天的抖音”、“今天的腾讯”。

九个快捷项统一使用带动作属性的 `div`，内部图片仅负责插画展示。所有图片为 `data:image/svg+xml`，无需外部图片服务。

```html
<section class="mcp-quick-actions" aria-label="今日快捷提问九宫格">
  <h2>✨ 今日灵感 · 九宫格</h2>
  <p>点击九宫格中的插画或快捷项，把对应问题发送到当前 DeepRight 会话。</p>
  <table class="mcp-quick-actions-grid" aria-label="九个今日快捷功能">
    <tbody>
    <tr>
      <td>
        <div role="button" tabindex="0" data-action="send-message" data-message="今天的天气" aria-label="点击1发送：今天的天气"><img src="data:image/svg+xml,%3Csvg%20xmlns%3D%22http%3A%2F%2Fwww.w3.org%2F2000%2Fsvg%22%20width%3D%22112%22%20height%3D%2264%22%20viewBox%3D%220%200%20112%2072%22%3E%3Crect%20width%3D%22112%22%20height%3D%2272%22%20rx%3D%2212%22%20fill%3D%22%23dbeafe%22%2F%3E%3Ccircle%20cx%3D%2291%22%20cy%3D%2221%22%20r%3D%2212%22%20fill%3D%22%23fbbf24%22%2F%3E%3Cpath%20d%3D%22M35%2052c-7%200-12-5-12-11s5-11%2012-11c3-10%2018-12%2024-3%2010-3%2019%204%2019%2013s-7%2012-15%2012H35Z%22%20fill%3D%22%23fff%22%2F%3E%3Cpath%20d%3D%22M40%2055l-3%206m17-6-3%206m17-6-3%206%22%20stroke%3D%22%2360a5fa%22%20stroke-width%3D%223%22%20stroke-linecap%3D%22round%22%2F%3E%3C%2Fsvg%3E" alt="点击1发送：今天的天气" width="112" height="64"><p><strong>1 · 今天的天气</strong><br><span>查看今天的天气、气温与降水。</span></p></div>
      </td>
      <td>
        <div role="button" tabindex="0" data-action="send-message" data-message="今天的新闻" aria-label="点击2发送：今天的新闻"><img src="data:image/svg+xml,%3Csvg%20xmlns%3D%22http%3A%2F%2Fwww.w3.org%2F2000%2Fsvg%22%20width%3D%22112%22%20height%3D%2264%22%20viewBox%3D%220%200%20112%2072%22%3E%3Crect%20width%3D%22112%22%20height%3D%2272%22%20rx%3D%2212%22%20fill%3D%22%23e0f2fe%22%2F%3E%3Crect%20x%3D%2243%22%20y%3D%228%22%20width%3D%2242%22%20height%3D%2256%22%20rx%3D%225%22%20fill%3D%22%23fff%22%20stroke%3D%22%2364748b%22%20stroke-width%3D%223%22%2F%3E%3Crect%20x%3D%2250%22%20y%3D%2215%22%20width%3D%2228%22%20height%3D%2210%22%20rx%3D%222%22%20fill%3D%22%232563eb%22%2F%3E%3Cpath%20d%3D%22M51%2033h26M51%2041h26M51%2049h17M51%2057h22%22%20stroke%3D%22%2394a3b8%22%20stroke-width%3D%223%22%20stroke-linecap%3D%22round%22%2F%3E%3C%2Fsvg%3E" alt="2号快捷功能插画：今天的新闻" width="112" height="64"><br><strong>2 · 今天的新闻</strong><br><span>浏览今天的热点、财经与科技新闻。</span></div>
      </td>
      <td>
        <div role="button" tabindex="0" data-action="send-message" data-message="今天的赛事" aria-label="点击3发送：今天的赛事"><img src="data:image/svg+xml,%3Csvg%20xmlns%3D%22http%3A%2F%2Fwww.w3.org%2F2000%2Fsvg%22%20width%3D%22112%22%20height%3D%2264%22%20viewBox%3D%220%200%20112%2072%22%3E%3Crect%20width%3D%22112%22%20height%3D%2272%22%20rx%3D%2212%22%20fill%3D%22%23ede9fe%22%2F%3E%3Cpath%20d%3D%22M47%2012h30v8c0%2015-6%2023-15%2023s-15-8-15-23v-8Z%22%20fill%3D%22%23fbbf24%22%20stroke%3D%22%2392400e%22%20stroke-width%3D%223%22%2F%3E%3Cpath%20d%3D%22M47%2018H34v7c0%2010%207%2015%2016%2015m27-22h13v7c0%2010-7%2015-16%2015M62%2043v11m-12%207h24m-20-7h16v7H54z%22%20fill%3D%22none%22%20stroke%3D%22%2392400e%22%20stroke-width%3D%224%22%20stroke-linecap%3D%22round%22%20stroke-linejoin%3D%22round%22%2F%3E%3Cpath%20d%3D%22m62%2020%202%205%205%20.3-4%203.3%201.4%205-4.4-2.8-4.4%202.8%201.4-5-4-3.3%205-.3%202-5Z%22%20fill%3D%22%23fff7ed%22%2F%3E%3C%2Fsvg%3E" alt="3号快捷功能插画：今天的赛事" width="112" height="64"><br><strong>3 · 今天的赛事</strong><br><span>查看今天的重要赛事与赛程。</span></div>
      </td>
    </tr>
    <tr>
      <td>
        <div role="button" tabindex="0" data-action="send-message" data-message="今天的直播" aria-label="点击4发送：今天的直播"><img src="data:image/svg+xml,%3Csvg%20xmlns%3D%22http%3A%2F%2Fwww.w3.org%2F2000%2Fsvg%22%20width%3D%22112%22%20height%3D%2264%22%20viewBox%3D%220%200%20112%2072%22%3E%3Crect%20width%3D%22112%22%20height%3D%2272%22%20rx%3D%2212%22%20fill%3D%22%23ffe4e6%22%2F%3E%3Crect%20x%3D%2227%22%20y%3D%2212%22%20width%3D%2266%22%20height%3D%2248%22%20rx%3D%228%22%20fill%3D%22%231e293b%22%2F%3E%3Crect%20x%3D%2233%22%20y%3D%2218%22%20width%3D%2254%22%20height%3D%2236%22%20rx%3D%224%22%20fill%3D%22%237f1d1d%22%2F%3E%3Cpath%20d%3D%22m55%2027%2017%209-17%209V27Z%22%20fill%3D%22%23fff%22%2F%3E%3Ccircle%20cx%3D%2278%22%20cy%3D%2224%22%20r%3D%224%22%20fill%3D%22%23ef4444%22%2F%3E%3Cpath%20d%3D%22M48%2064h24m-12-4v4%22%20stroke%3D%22%23475569%22%20stroke-width%3D%224%22%20stroke-linecap%3D%22round%22%2F%3E%3C%2Fsvg%3E" alt="4号快捷功能插画：今天的直播" width="112" height="64"><br><strong>4 · 今天的直播</strong><br><span>发现今天正在直播的精彩内容。</span></div>
      </td>
      <td>
        <div role="button" tabindex="0" data-action="send-message" data-message="今天的美食" aria-label="点击5发送：今天的美食"><img src="data:image/svg+xml,%3Csvg%20xmlns%3D%22http%3A%2F%2Fwww.w3.org%2F2000%2Fsvg%22%20width%3D%22112%22%20height%3D%2264%22%20viewBox%3D%220%200%20112%2072%22%3E%3Crect%20width%3D%22112%22%20height%3D%2272%22%20rx%3D%2212%22%20fill%3D%22%23ffedd5%22%2F%3E%3Cpath%20d%3D%22M32%2038h56l-6%2020c-2%207-8%2010-22%2010s-20-3-22-10l-6-20Z%22%20fill%3D%22%23fb923c%22%20stroke%3D%22%239a3412%22%20stroke-width%3D%223%22%2F%3E%3Cpath%20d%3D%22M28%2037h64M45%2029c-5-7%204-9%200-16m16%2016c-5-7%204-9%200-16m16%2016c-5-7%204-9%200-16%22%20fill%3D%22none%22%20stroke%3D%22%239a3412%22%20stroke-width%3D%224%22%20stroke-linecap%3D%22round%22%2F%3E%3Ccircle%20cx%3D%2247%22%20cy%3D%2244%22%20r%3D%223%22%20fill%3D%22%23fff7ed%22%2F%3E%3Ccircle%20cx%3D%2262%22%20cy%3D%2248%22%20r%3D%223%22%20fill%3D%22%23fff7ed%22%2F%3E%3Ccircle%20cx%3D%2276%22%20cy%3D%2243%22%20r%3D%223%22%20fill%3D%22%23fff7ed%22%2F%3E%3C%2Fsvg%3E" alt="5号快捷功能插画：今天的美食" width="112" height="64"><br><strong>5 · 今天的美食</strong><br><span>发现今天值得尝试的美食。</span></div>
      </td>
      <td>
        <div role="button" tabindex="0" data-action="send-message" data-message="今天的股市" aria-label="点击6发送：今天的股市"><img src="data:image/svg+xml,%3Csvg%20xmlns%3D%22http%3A%2F%2Fwww.w3.org%2F2000%2Fsvg%22%20width%3D%22112%22%20height%3D%2264%22%20viewBox%3D%220%200%20112%2072%22%3E%3Crect%20width%3D%22112%22%20height%3D%2272%22%20rx%3D%2212%22%20fill%3D%22%23dcfce7%22%2F%3E%3Cpath%20d%3D%22M30%2057V17m0%2040h62%22%20stroke%3D%22%2364748b%22%20stroke-width%3D%223%22%20stroke-linecap%3D%22round%22%2F%3E%3Cpath%20d%3D%22m38%2049%2014-13%2012%207%2021-21%22%20fill%3D%22none%22%20stroke%3D%22%2316a34a%22%20stroke-width%3D%225%22%20stroke-linecap%3D%22round%22%20stroke-linejoin%3D%22round%22%2F%3E%3Cpath%20d%3D%22M73%2022h12v12%22%20fill%3D%22none%22%20stroke%3D%22%2316a34a%22%20stroke-width%3D%224%22%20stroke-linecap%3D%22round%22%20stroke-linejoin%3D%22round%22%2F%3E%3Ccircle%20cx%3D%2252%22%20cy%3D%2236%22%20r%3D%223%22%20fill%3D%22%23fff%22%2F%3E%3Ccircle%20cx%3D%2264%22%20cy%3D%2243%22%20r%3D%223%22%20fill%3D%22%23fff%22%2F%3E%3C%2Fsvg%3E" alt="6号快捷功能插画：今天的股市" width="112" height="64"><br><strong>6 · 今天的股市</strong><br><span>查看今天的股市行情与关注动态。</span></div>
      </td>
    </tr>
    <tr>
      <td>
        <div role="button" tabindex="0" data-action="send-message" data-message="今天的债市" aria-label="点击7发送：今天的债市"><img src="data:image/svg+xml,%3Csvg%20xmlns%3D%22http%3A%2F%2Fwww.w3.org%2F2000%2Fsvg%22%20width%3D%22112%22%20height%3D%2264%22%20viewBox%3D%220%200%20112%2072%22%3E%3Crect%20width%3D%22112%22%20height%3D%2272%22%20rx%3D%2212%22%20fill%3D%22%23fef3c7%22%2F%3E%3Crect%20x%3D%2237%22%20y%3D%228%22%20width%3D%2248%22%20height%3D%2256%22%20rx%3D%225%22%20fill%3D%22%23fff%22%20stroke%3D%22%2364748b%22%20stroke-width%3D%223%22%2F%3E%3Cpath%20d%3D%22M46%2020h29m-29%209h29m-29%209h17%22%20stroke%3D%22%2394a3b8%22%20stroke-width%3D%223%22%20stroke-linecap%3D%22round%22%2F%3E%3Ccircle%20cx%3D%2272%22%20cy%3D%2249%22%20r%3D%2210%22%20fill%3D%22%23fbbf24%22%20stroke%3D%22%23b45309%22%20stroke-width%3D%222%22%2F%3E%3Cpath%20d%3D%22M72%2042v14m4-10c-1-3-8-3-8%200s8%202%208%205-7%204-9%201%22%20fill%3D%22none%22%20stroke%3D%22%2392400e%22%20stroke-width%3D%222%22%20stroke-linecap%3D%22round%22%2F%3E%3C%2Fsvg%3E" alt="7号快捷功能插画：今天的债市" width="112" height="64"><br><strong>7 · 今天的债市</strong><br><span>了解今天的债券市场行情。</span></div>
      </td>
      <td>
        <div role="button" tabindex="0" data-action="send-message" data-message="今天的抖音" aria-label="点击8发送：今天的抖音"><img src="data:image/svg+xml,%3Csvg%20xmlns%3D%22http%3A%2F%2Fwww.w3.org%2F2000%2Fsvg%22%20width%3D%22112%22%20height%3D%2264%22%20viewBox%3D%220%200%20112%2072%22%3E%3Crect%20width%3D%22112%22%20height%3D%2272%22%20rx%3D%2212%22%20fill%3D%22%23e2e8f0%22%2F%3E%3Cpath%20d%3D%22M61%2013v33a12%2012%200%201%201-9-11V24c7%207%2014%2010%2023%2010V23c-6-1-11-4-14-10Z%22%20fill%3D%22%23111827%22%20stroke%3D%22%23111827%22%20stroke-width%3D%222%22%20stroke-linejoin%3D%22round%22%2F%3E%3Cpath%20d%3D%22M57%2016v31a12%2012%200%200%201-13%2012%22%20fill%3D%22none%22%20stroke%3D%22%2322d3ee%22%20stroke-width%3D%224%22%20stroke-linecap%3D%22round%22%2F%3E%3Cpath%20d%3D%22M66%2014c3%205%207%208%2013%209%22%20fill%3D%22none%22%20stroke%3D%22%23fb7185%22%20stroke-width%3D%224%22%20stroke-linecap%3D%22round%22%2F%3E%3C%2Fsvg%3E" alt="8号快捷功能插画：今天的抖音" width="112" height="64"><br><strong>8 · 今天的抖音</strong><br><span>看看今天抖音上的热门内容。</span></div>
      </td>
      <td>
        <div role="button" tabindex="0" data-action="send-message" data-message="今天的腾讯" aria-label="点击9发送：今天的腾讯"><img src="data:image/svg+xml,%3Csvg%20xmlns%3D%22http%3A%2F%2Fwww.w3.org%2F2000%2Fsvg%22%20width%3D%22112%22%20height%3D%2264%22%20viewBox%3D%220%200%20112%2072%22%3E%3Crect%20width%3D%22112%22%20height%3D%2272%22%20rx%3D%2212%22%20fill%3D%22%23dbeafe%22%2F%3E%3Cellipse%20cx%3D%2261%22%20cy%3D%2237%22%20rx%3D%2222%22%20ry%3D%2227%22%20fill%3D%22%23111827%22%2F%3E%3Cellipse%20cx%3D%2261%22%20cy%3D%2245%22%20rx%3D%2214%22%20ry%3D%2215%22%20fill%3D%22%23fff%22%2F%3E%3Ccircle%20cx%3D%2254%22%20cy%3D%2227%22%20r%3D%223%22%20fill%3D%22%23fff%22%2F%3E%3Ccircle%20cx%3D%2268%22%20cy%3D%2227%22%20r%3D%223%22%20fill%3D%22%23fff%22%2F%3E%3Cpath%20d%3D%22m58%2032%203-3%204%203-4%203-3-3Z%22%20fill%3D%22%23f97316%22%2F%3E%3Cpath%20d%3D%22M45%2062h12l-6%205-7-2m19-3h12l1%203-8%202-5-5Z%22%20fill%3D%22%23f97316%22%2F%3E%3C%2Fsvg%3E" alt="9号快捷功能插画：今天的腾讯" width="112" height="64"><br><strong>9 · 今天的腾讯</strong><br><span>浏览腾讯今天的热点与内容。</span></div>
      </td>
    </tr>
    </tbody>
  </table>
</section>
```

### 实际 MCP 直返样例

Modern MCP 两个直返工具共用 [direct_response.html](../../right-framework/src/test/resources/mcp/integration/direct_response.html)。`server.py` 在启动时读取这份 HTML；修改后需重启 MCP 服务。`mcp_smoke_test.py` 校验 3×3 布局、九个消息文本和九张插画。

## 4. 清洗与安全约束

- `sanitizeHtmlFragment` 只保留显式白名单标签与属性。`script`、`on*`、`style`、`srcdoc` 不执行或保留。
- `form action` 只接受当前站点的 HTTP/HTTPS 同源地址；`javascript:` 和跨站 action 会被移除。HTML 表单仍可向同源 endpoint 提交 GET/POST；同源限制不能替代服务端授权和 CSRF 校验。
- 不要在 HTML 的 `onclick` 或 `href="javascript:..."` 中调用 `sendMessageToCurrentChat`。用 `data-action` 协议即可。
- 这个发送动作由用户点击或键盘激活触发，但 `data-message` 由返回 HTML 提供。若消息属于高影响操作，应在应用动作层增加二次确认或内容预览。
- 不要使用 AI 表单收集密码、访问令牌或其他敏感凭据。

## 5. 维护同步

修改允许的控件、动作名称、消息参数、队列行为或安全边界时，同步更新：

1. [本迭代需求](iteration/20261231-2/REQUIREMENT.md)
2. [本迭代用户指南](iteration/20261231-2/USER_GUIDE.md)
3. MCP fixture 与 `mcp_smoke_test.py`
