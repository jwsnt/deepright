# Iteration 20261227-1：Skill alias 显示与规范 name 传递

## 第一性原则

技能 `name` 是后端及请求中的规范标识；`alias` 只供用户界面显示。菜单标签和输入气泡可以显示 alias，但技能元数据与实际提交值必须始终使用 name。

## 需求

- 扫描 Agent 工作区 `skills/` 下的 `SKILL.md` 时解析可选 YAML front matter 字段 `alias`。
- 主应用 `config/config.json.skills` 使用对象数组，每项包含 `name` 和 `alias`；配置的 `name` 继续加入运行时技能列表，配置的 `alias` 仅提供给 `includeAlias=1` 的技能菜单响应。
- `GET /api/skills?agentId=...&includeAlias=1` 返回技能菜单项对象，包含规范 `name` 和可选 `alias`。不带该参数时保留既有字符串数组响应。
- 配置文件中的技能项使用 `{ "name": "...", "alias": "..." }` 对象格式。
- 返回结果继续遵守会话技能禁用过滤、内部运行时技能合并和原有排序规则；没有 SKILL 文件来源的运行时技能使用 name 作为显示名。
- Proxy 的 Agent metadata、普通聊天、备忘录以及其他上游请求一律继续传递 name；alias 不作为技能 key、路由值或请求标记。
- 通过 Proxy 文件编辑入口更新或删除 `skills/` 下的 `SKILL.md` 后，刷新 Agent 技能缓存，使后续菜单查询取得最新 alias。

菜单响应示例：

~~~json
[
  {"name":"open-computer-use","alias":"计算机控制"},
  {"name":"skill-without-alias"}
]
~~~

## 技术方案

- 复用 `skillscore.Skill` 的 alias 解析和 `agentcore.SkillMenuOptions` 菜单映射。常规 Skill JSON 忽略 alias；只有带 `includeAlias=1` 的菜单响应包含该显示字段。
- 配置技能的菜单项按 `name` 匹配并附上主应用配置中的 `alias`；alias 不进入 Proxy Agent metadata。
- `HandleEdit` 和 `HandleDel` 在实际变更 Agent 工作区内的 `SKILL.md` 后调用 Agent 缓存失效逻辑。其他文件变更不触发技能缓存失效。
- Proxy 读取菜单时仍按既有路径刷新当前技能扫描结果，并应用会话禁用和内部运行时技能过滤；alias 不改变既有模型转发协议。

## 验收标准

- 带 `includeAlias=1` 时，有 alias 的技能返回 name 与 alias；缺省或空白 alias 的技能可按 name 显示。
- 不带该参数时，`/api/skills` 的响应结构与现有调用方兼容。
- 保存 alias 后，后续技能菜单请求显示新值；删除技能定义后，后续菜单不再返回该技能。
- Proxy 发出的 Agent metadata、聊天、备忘录及其他上游请求仍以 name 标识技能，不向这些请求传入 alias。

## 相关实现位置

- `proxy/main.go`：`/api/skills` 菜单响应及技能文件变更后的缓存失效。
- `agent/agentcore/core.go`：菜单项 name/alias 映射。
- `skills/skillscore/skillscore.go`：`SKILL.md` front matter 解析。
