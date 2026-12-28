# Skill alias 显示与规范 name 传递

Agent 的 `skills/<技能名>/SKILL.md` 可在 YAML front matter 中设置可选 `alias`。主应用 `config/config.json.skills` 也可为运行时技能设置别名：每项使用 `name` 和 `alias` 字段。Integration 会读取这些别名，仅用于 Site 的技能菜单显示。

- Site 以 `includeAlias=1` 请求 `/api/skills` 时，响应为对象列表，包含规范 `name`，有非空别名时额外包含 `alias`。
- `config/config.json.skills` 示例：`{"name":"__internal_cli_gui","alias":"为CLI制作图形界面"}`。运行时列表和请求仍使用 `name`；配置项使用对象格式。
- 同名技能同时在 `SKILL.md` 和主应用配置中设置 alias 时，菜单使用主应用配置中的 alias。
- 不带 `includeAlias=1` 时仍返回原有字符串数组，兼容其他调用方。
- 会话技能禁用过滤、排序及内部运行时技能合并仍按规范 name 处理；没有 SKILL 文件来源的运行时技能不附带 alias。
- 普通 Agent metadata、聊天和备忘录请求继续使用规范 name，不会带入 alias。
- 在 Integration 文件编辑入口保存或删除 `SKILL.md` 后，技能和菜单缓存会刷新，后续菜单请求读取新内容。
