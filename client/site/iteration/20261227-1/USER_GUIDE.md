# Skill alias 菜单与输入气泡显示

居中对话输入框和右上角备忘录输入框的 `@` 技能菜单会显示技能别名。Agent 工作区技能使用 `SKILL.md` front matter 中的 `alias`；主应用 `config/config.json.skills` 中配置的运行时技能使用对应对象的 `alias`。别名为空或未提供时显示规范 name。

同名技能同时有两处别名配置时，菜单使用主应用 `config/config.json` 中的别名。

主应用 `config/config.json` 的 `skills` 使用对象数组：

~~~json
{
  "skills": [
    {"name":"__internal_cli_gui","alias":"为CLI制作图形界面"}
  ]
}
~~~

- 选择技能后，新建的技能输入气泡显示创建时的标签，例如 `[SKILL:计算机控制]`；没有别名时显示 `[SKILL:open-computer-use]`。
- `name` 是匹配和提交标识，`alias` 只改变显示文本。菜单选中值、气泡提交值和实际请求始终使用规范标识 `[SKILL:name]`。
- 创建气泡后修改 `SKILL.md` 或主应用配置中的技能 alias 不会改写已有气泡；之后新建的气泡会采用最新别名。
- 键盘选择、引导流程、会话技能禁用过滤和内部运行时技能选择仍使用规范 name。
- Site 通过带 `includeAlias=1` 的 `/api/skills` 请求获取菜单显示信息，并使用 `cache: 'no-store'` 请求最新菜单数据；后端未返回 alias 时按 name 显示。
