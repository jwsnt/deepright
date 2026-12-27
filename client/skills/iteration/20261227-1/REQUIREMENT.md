### 第一性原则
+ 仅可以新增/更新/删除skills（../..）同目录及其子目录下的文件和文件夹

### 技术规范
+ 严格遵守整体设计文档：../../../DESIGN.md
+ 本模块设计文档：../../DESIGN.md

### 迭代要求
+ skills介绍：../../REQUIREMENT.md
+ skills手册：../../USER_GUIDE.md
+ 不能破坏现有设计和功能

### 同步代码
+ ../../../integration/REQUIREMENT.md
+ 所以设计/编译都需要遵守integration的二进制和CLI收口原则

### 需求介绍

- `SKILL.md` YAML front matter 可选配置字符串字段 `alias`，作为菜单和新建技能输入气泡的显示名。
- `name` 继续作为技能唯一规范标识。Alias 只影响显示，不得参与技能去重、排序、启用状态、查找或上游请求值。
- Alias 展示前去除首尾空白；缺失或空白时回退显示 `name`。无 SKILL 文件来源的运行时技能也以 name 显示。
- 常规 Agent metadata 不对外序列化 alias；Site 仅从技能菜单专用响应读取 alias。

### 编写代码

- 在 `skillscore.Skill` 增加 `yaml:"alias"` 字段，并设置 `json:"-"`，使 SKILL 扫描器能读取别名而常规 Skill JSON/Agent metadata 不包含别名。
- 复用 `agentcore.SkillMenuOptions` 将已过滤、已排序的规范 name 列表映射为菜单项。菜单项始终包含 name，仅在 alias 非空时包含 alias；不得改变已有 name 顺序或过滤结果。
- 菜单 API 通过 `includeAlias=1` 返回包含 name 与可选 alias 的列表；不带该参数的既有 name 字符串列表保持兼容。跨模块接口和缓存刷新行为由对应 Integration、Proxy 及 Site 迭代需求规定。

### 验收测试

- 有 `alias: 计算机控制` 的 `SKILL.md` 可正常解析并生成带 name/alias 的菜单项。
- 缺少 alias 或 alias 去除首尾空白后为空时，技能仍正常解析，菜单显示 name。
- 对非法 YAML 或无法解析为字符串的 alias，沿用现有解析错误告警链路；不改变现有 name、description 等必填校验。
- 普通 Agent metadata JSON 不包含 alias；既有 name 列表调用方及技能过滤、排序、启用状态不受影响。

### 撰写手册
+ 编写USER_GUIDE.md

### 其他要求
+ 本文件只描述本迭代需求、技术方案和验收条件，不代替源代码文件。
