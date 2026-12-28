# Iteration 20261228-2：Skill alias 显示与规范 name 传递

## 第一性原则

技能 `name` 是后端及请求中的规范标识；`alias` 只供用户界面显示。菜单标签和输入气泡可以显示 alias，但技能元数据与实际提交值必须始终使用 name。

## 需求

- 扫描 Agent 工作区 `skills/` 下的 `SKILL.md` 时解析可选 YAML front matter 字段 `alias`。
- `GET /api/skills?agentId=...&includeAlias=1` 返回技能菜单项对象，包含规范 `name` 和可选 `alias`。不带该参数时继续返回原有字符串数组，兼容既有调用方。
- 菜单响应继续遵守会话技能禁用过滤、内部运行时技能合并和既有排序规则；没有 `SKILL.md` 文件来源的运行时技能使用 name 作为显示名。
- Proxy 的 Agent metadata、普通聊天、备忘录及其他上游请求一律继续传递规范 name；alias 不得作为技能 key、路由值或请求标记。
- 通过 Proxy 文件编辑入口成功更新或删除 `skills/` 下的 `SKILL.md` 后，使对应 Agent 技能缓存失效，后续菜单查询读取最新 alias 或技能列表。

菜单响应示例：

~~~json
[
  {"name":"open-computer-use","alias":"计算机控制"},
  {"name":"skill-without-alias"}
]
~~~

## 技术方案

- 复用 `skillscore.Skill` 对 `SKILL.md` YAML front matter 的 alias 解析，以及 `agentcore.SkillMenuOptions` 的菜单映射。常规技能 JSON 不包含 alias；只有菜单查询带 `includeAlias=1` 时才返回显示字段。
- `/api/skills` 的带别名响应保留规范 `name`。缺少或空白 alias 时不返回 alias，由前端回退显示 name。
- 菜单查询仍应用会话禁用过滤、内部运行时技能合并和原有排序；没有技能文件来源的运行时技能仅以 name 显示。
- `HandleEdit` 和 `HandleDel` 仅在实际变更 Agent 工作区中的 `SKILL.md` 后触发技能缓存失效；编辑其他文件不触发该逻辑。
- 上游 metadata 和请求构造继续以规范 name 为准，alias 不进入技能选择、存储 key 或请求协议。

## 验收标准

- 带 `includeAlias=1` 时，有非空 alias 的技能返回 name 与 alias；没有 alias 的技能返回 name，供 UI 作为显示回退。
- 不带 `includeAlias=1` 时，`/api/skills` 的响应仍为既有字符串数组结构。
- 菜单结果继续应用会话禁用规则、内部运行时技能合并及既有排序。
- 保存 alias 后，后续菜单查询显示新值；删除技能定义后，后续菜单不再返回该技能。
- Proxy 发出的 Agent metadata、聊天、备忘录及其他上游请求仍使用规范 name，不包含 alias。

## 相关实现位置

- `proxy/main.go`：`/api/skills` 菜单响应及技能文件变更后的缓存失效。
- `agent/agentcore/core.go`：菜单项 name/alias 映射。
- `skills/skillscore/skillscore.go`：`SKILL.md` front matter 解析。
