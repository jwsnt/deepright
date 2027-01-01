---
name: __internal_options
alias: 用户选项控件
description: 当用户需要在多个候选项中选择或澄清时，直接输出可点击的三列HTML选项表，每行各列点击都发送同一选项
---

### 如何使用
+ 用户需要从两个或以上候选项中选择、确认或澄清时，直接输出HTML卡片，不加代码围栏，不要用纯文本或Markdown列表/表格替代，用户明确要求纯文本时除外
+ 每项占一行，表格固定为「编号、标题、理由」三列；卡片含问题图标、简短标题和一句点击提示，编号从1连续递增，并放进`<span class="mcp-option-number">`徽标中，理由简短具体
+ 每个数据单元格都用独立的`<div role="button" tabindex="0">`发送动作，三列均可点击。同一行各单元格的`data-message`完全相同，表达包含标题和理由的完整选择，`aria-label`标明序号和列名。不要使用链接、脚本或内联事件
+ 使用`mcp-option-picker`、`mcp-option-heading`、`mcp-option-icon`、`mcp-option-prompt`、`mcp-option-table`、`mcp-option-cell`、`mcp-option-cell--number`、`mcp-option-number`、`mcp-option-cell--title`和`mcp-option-cell--reason`样式类，不要写内联样式

```HTML
<section class="mcp-option-picker" aria-label="快捷提问">
  <div class="mcp-option-heading">
    <span class="mcp-option-icon" aria-hidden="true">?</span>
    <strong>问题</strong>
  </div>
  <p class="mcp-option-prompt">点击任一行中的编号、标题或理由，即可选择并发送该方案：</p>
  <table class="mcp-option-table" aria-label="旅行方案选项">
    <thead>
      <tr><th scope="col">编号</th><th scope="col">标题</th><th scope="col">理由</th></tr>
    </thead>
    <tbody>
      <tr>
        <td><div class="mcp-option-cell mcp-option-cell--number" role="button" tabindex="0" data-action="send-message" data-message="我选择避寒躺平：三亚 / 万宁；暖和、飞行短、纯放松，适合3天" aria-label="选择第1项，编号"><span class="mcp-option-number">1</span></div></td>
        <td><div class="mcp-option-cell mcp-option-cell--title" role="button" tabindex="0" data-action="send-message" data-message="我选择避寒躺平：三亚 / 万宁；暖和、飞行短、纯放松，适合3天" aria-label="选择第1项，标题"><strong>避寒躺平 · 三亚 / 万宁</strong></div></td>
        <td><div class="mcp-option-cell mcp-option-cell--reason" role="button" tabindex="0" data-action="send-message" data-message="我选择避寒躺平：三亚 / 万宁；暖和、飞行短、纯放松，适合3天" aria-label="选择第1项，理由">暖和、飞行短、纯放松，适合3天</div></td>
      </tr>
      <tr>
        <td><div class="mcp-option-cell mcp-option-cell--number" role="button" tabindex="0" data-action="send-message" data-message="我选择温泉古镇：腾冲；温泉 + 和顺古镇，冬天对味，节奏慢" aria-label="选择第2项，编号"><span class="mcp-option-number">2</span></div></td>
        <td><div class="mcp-option-cell mcp-option-cell--title" role="button" tabindex="0" data-action="send-message" data-message="我选择温泉古镇：腾冲；温泉 + 和顺古镇，冬天对味，节奏慢" aria-label="选择第2项，标题"><strong>温泉古镇 · 腾冲</strong></div></td>
        <td><div class="mcp-option-cell mcp-option-cell--reason" role="button" tabindex="0" data-action="send-message" data-message="我选择温泉古镇：腾冲；温泉 + 和顺古镇，冬天对味，节奏慢" aria-label="选择第2项，理由">温泉 + 和顺古镇，冬天对味，节奏慢</div></td>
      </tr>
      <tr>
        <td><div class="mcp-option-cell mcp-option-cell--number" role="button" tabindex="0" data-action="send-message" data-message="我选择看雪：哈尔滨；冰雪大世界 + 中央大街，冰雪体验最集中" aria-label="选择第3项，编号"><span class="mcp-option-number">3</span></div></td>
        <td><div class="mcp-option-cell mcp-option-cell--title" role="button" tabindex="0" data-action="send-message" data-message="我选择看雪：哈尔滨；冰雪大世界 + 中央大街，冰雪体验最集中" aria-label="选择第3项，标题"><strong>看雪 · 哈尔滨</strong></div></td>
        <td><div class="mcp-option-cell mcp-option-cell--reason" role="button" tabindex="0" data-action="send-message" data-message="我选择看雪：哈尔滨；冰雪大世界 + 中央大街，冰雪体验最集中" aria-label="选择第3项，理由">冰雪大世界 + 中央大街，冰雪体验最集中</div></td>
      </tr>
    </tbody>
  </table>
</section>
```
