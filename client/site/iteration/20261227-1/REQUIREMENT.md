# Iteration 20261227-1：Skill alias 菜单与输入气泡显示

## 第一性原则

`name` 是唯一提交和匹配标识；`alias` 只改变创建时的可见标签。alias 可来自 Agent 技能的 `SKILL.md` front matter，也可来自主应用 `config/config.json.skills`。alias 更新不得改写已创建的输入气泡，也不得改变提交给服务端的技能值。

## 需求

- 居中对话输入框和右上角备忘录输入框的 `@` 技能菜单：有非空 alias 时显示 alias，否则显示 name。
- 新建的技能输入小气泡显示创建时的别名，例如 `[SKILL:计算机控制]`；无 alias 时显示 `[SKILL:open-computer-use]`。
- 小气泡的可见标签在创建时确定。创建气泡后修改 `SKILL.md` 中的 alias，不自动刷新或改写已有气泡；之后新选中的技能使用新 alias。
- 菜单选择值、气泡的提交值及实际提交内容始终使用规范 name。发往 Integration、Proxy 或模型的技能标记为 `[SKILL:name]`，不能以 alias 代替 name。
- 键盘选择、引导流程、会话技能禁用过滤及内部运行时技能选择继续使用规范 name，保持现有行为。
- 主应用 `config/config.json.skills` 使用对象数组；每项的 `name` 对应技能规范 name，`alias` 对应菜单和新气泡的显示别名。该配置技能即使没有 Agent 工作区中的 `SKILL.md`，也能在菜单中按配置别名显示。
- 同名技能同时在 `SKILL.md` 和主应用配置中设置 alias 时，菜单采用主应用配置中的 alias。

## 技术方案

- Site 请求 `/api/skills` 时附加 `includeAlias=1`，读取每项的规范 name 和可选 alias；菜单请求使用 `cache: 'no-store'`。服务端未返回 alias 时以前端 name 回退。
- Integration 与 Proxy 在 `includeAlias=1` 响应中合并 `config/config.json.skills` 的 alias；普通 `/api/skills` 响应继续提供规范 name 列表。
- 前端保留规范 `_skillList` 供键盘选择、引导流程及后续逻辑使用；菜单标签与输入气泡显示名从 alias/name 生成。
- 调用 `insertBubbleAtCursor` 创建技能气泡时，可见参数使用 `[SKILL:显示名]`，`data-value` 仍保存 name，`data-prefix` 与 `data-suffix` 仍为 `[SKILL:` 和 `]`。
- 序列化气泡时继续通过 `data-prefix + data-value + data-suffix` 产生提交文本 `[SKILL:name]`。气泡只保存创建时的显示文本，不绑定到可变的 alias 列表。

主应用配置示例：

~~~json
{
  "skills": [
    {"name":"__internal_cli_gui","alias":"为CLI制作图形界面"}
  ]
}
~~~

菜单响应示例：

~~~json
[
  {"name":"open-computer-use","alias":"计算机控制"},
  {"name":"skill-without-alias"}
]
~~~

## 验收标准

- 居中对话与备忘录菜单均以 alias 显示有别名技能，以 name 显示无 alias 或空白 alias 技能。
- 新建气泡显示当时的 alias；修改 `SKILL.md` 或主应用配置中的 alias 不回写已有气泡，新建气泡读取更新后的 alias。
- 有 alias 的技能提交后，消息内容和上游请求仍使用原始 `[SKILL:name]`；alias 不成为技能标识。
- 通过键盘或引导流程选择技能时，最终选择值仍为 name；技能禁用状态与现有筛选结果不变。

## 相关实现位置

- `site/index.html`：技能菜单请求和标签、居中与备忘录输入气泡生成、输入内容序列化。
- Integration 与 Proxy 的 `GET /api/skills?includeAlias=1`：提供菜单显示数据。
