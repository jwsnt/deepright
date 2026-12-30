# Iteration 20261230-4：Proxy 插件与技能元数据缓存

## 目标

减少 Proxy 的常规 Agent metadata 与插件 API 请求中重复扫描插件/技能目录造成的 CPU、I/O 开销。此迭代聚焦服务端，不涉及页面低功耗模式。

## 配置

从 `config/config.json` 读取：

```json
{
  "plugin": { "interval": 120, "cache": 300 },
  "skills": {
    "interval": 120,
    "cache": 300,
    "internal": [{ "name": "__internal_cli_gui", "alias": "为CLI制作图形界面" }]
  }
}
```

- `plugin.interval/cache` 与 `skills.interval/cache` 单位均为秒。
- `interval` 决定异步刷新周期，`cache` 决定运行期缓存有效时长。
- 内部技能列表从 `skills.internal` 读取，取代旧的顶层 `skills` 数组。

## 插件元数据

- `/api/plugins/meta` 使用插件元数据运行期缓存，避免每次请求扫描插件目录。
- 后台按 `plugin.interval` 异步刷新；缓存存在时请求优先读取快照，过期快照可在后台更新；从未取得缓存时主动刷新。
- `/api/plugins/config` 成功修改插件配置后立即刷新缓存；插件启动/停止成功后立即刷新运行状态。
- Agent metadata 中的运行插件发现从后台快照读取，不同步扫描插件目录或探测进程。

## Agent 技能元数据

- Agent 技能扫描使用 `skills.cache`、`skills.interval` 管理缓存；常规 Agent metadata 请求不反复扫描技能目录。
- 缓存为空时主动扫描；已有旧值时可先返回旧值并异步更新。
- 技能页通过 `/api/edit` 或 `/api/del` 成功修改或删除 Agent `skills/` 目录内任意内容后，立即刷新该 Agent 的技能缓存。
- 内部技能名称和别名从 `skills.internal` 读取。

## 约束与验收

- 插件与技能缓存行为在普通模式下也生效。
- 异步扫描失败时保留现有快照，并记录错误；后续刷新继续运行。
- API 响应结构、插件配置和 Agent 技能可见性规则保持既有行为。
