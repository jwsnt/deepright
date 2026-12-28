# Skill alias 显示与规范 name 传递

Agent 工作区中的 `skills/<技能名>/SKILL.md` 可以在 YAML front matter 中设置可选 `alias`。Proxy 将别名用于技能菜单显示，实际选择与请求仍使用技能规范 name。

```markdown
---
alias: 计算机控制
---
```

- Site 使用 `includeAlias=1` 请求 `/api/skills` 时，响应是包含规范 `name` 的对象列表；有非空 alias 时对象额外包含 `alias`。
- 不带 `includeAlias=1` 时，接口仍返回原有字符串数组，兼容其他调用方。
- 无 alias 的技能及没有 `SKILL.md` 来源的内部运行时技能按规范 name 显示。
- 会话技能禁用过滤、内部运行时技能合并和原有排序规则继续生效。
- Proxy 的 Agent metadata、聊天、备忘录及其他上游请求始终使用规范 name，不会把 alias 用作技能 key 或请求标记。
- 通过 Proxy 文件编辑入口修改或删除 `SKILL.md` 后，技能缓存失效；后续菜单查询会读取新 alias 或更新后的技能列表。
