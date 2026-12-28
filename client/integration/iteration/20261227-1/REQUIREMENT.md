# Iteration 20261227-1：Skill alias 显示与规范 name 传递

## 第一性原则

技能 `name` 是唯一规范标识，供技能选择、匹配和请求传递使用；`alias` 只是面向用户的显示名。任何 UI 显示别名的变更都不能改写已生成的提交值或常规 Agent metadata。

## 需求

- Integration 扫描 Agent `skills/` 下的 `SKILL.md` 时解析可选 YAML front matter 字段 `alias`。
- 主应用 `config/config.json.skills` 使用对象数组，每项包含 `name` 和 `alias`；配置的 `name` 继续加入运行时技能列表，配置的 `alias` 仅提供给 `includeAlias=1` 的技能菜单响应。
- `GET /api/skills?agentId=...&includeAlias=1` 返回供 Site 菜单使用的对象列表，每项包含规范 `name`，并在有非空别名时包含 `alias`。未带 `includeAlias=1` 时继续返回现有字符串数组，以保持旧调用方兼容。
- 配置文件中的技能项使用 `{ "name": "...", "alias": "..." }` 对象格式。
- 菜单结果继续遵守当前会话的技能禁用过滤、现有排序以及运行时技能合并规则。扫描得到的技能需保留其 alias；没有 SKILL 文件来源的运行时技能按 name 显示。
- alias 不得序列化到常规 Agent metadata，也不得被 Integration 用作聊天、备忘录或其他上游请求的技能标识。
- 在 Integration 文件编辑入口成功更新或删除 `SKILL.md` 后刷新 Agent 和 `@` 菜单缓存；下一次菜单请求使用新扫描结果。

菜单响应示例：

~~~json
[
  {"name":"open-computer-use","alias":"计算机控制"},
  {"name":"skill-without-alias"}
]
~~~

## 技术方案

- `skillscore.Skill` 读取 alias；`agentcore.SkillMenuOptions` 根据已过滤、已排序的规范 name 列表生成菜单项。`SkillNames` 和上游 metadata 仍只使用 `Skill.Name`。
- 常规 `Skill` JSON 不序列化 alias。只有 `/api/skills` 的 `includeAlias=1` 菜单响应提供 alias。
- 配置技能的菜单项按 `name` 匹配并附上主应用配置中的 `alias`；alias 不进入常规 Agent metadata。
- Integration 为会话禁用状态重建技能集合时保留原始 Skill 结构及 alias；新增的运行时 name 映射为无 alias 的 Skill 项。
- 文件编辑成功后沿用 `integrationAtMenuPathIsSkillDefinition` 与 `refreshIntegrationAtMenuCacheAfterWorkspaceMutation` 更新技能扫描快照及会话菜单缓存。

## 验收标准

- 有 alias 的技能可被正常扫描；带 `includeAlias=1` 的响应同时提供 name 和 alias，无 alias 或空白 alias 时仅依靠 name 显示。
- 未带 `includeAlias=1` 的 `/api/skills` 响应结构保持不变。
- 修改并保存 alias 后，下一次菜单请求读取新 alias；已有的会话禁用状态仍生效。
- 聊天、备忘录及其他上游请求继续使用规范 name，常规 Agent metadata 不包含 alias。

## 相关实现位置

- `skills/skillscore/skillscore.go`：SKILL front matter 解析。
- `agent/agentcore/core.go`：规范 name 到菜单 alias 的映射。
- `integration/main.go`：`/api/skills` 响应、会话技能投影和文件保存后的缓存刷新。
