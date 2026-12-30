# Iteration 20261230-5：Integration 低功耗 cli/get 与元数据缓存

## 目标

降低 Linux 包模式下 Integration 服务和 cli/get 的常态 CPU、内存开销，并避免插件与技能目录扫描阻塞 `/cli/get`。插件、技能缓存是常规运行行为，不依赖 `--low_power`。

## 配置与启动参数

`config/config.json` 使用以下结构：

```json
{
  "thread": { "low_power": 0.2, "worker": 10, "queue": 50 },
  "plugin": { "interval": 120, "cache": 300 },
  "skills": {
    "interval": 120,
    "cache": 300,
    "internal": [{ "name": "__internal_cli_gui", "alias": "为CLI制作图形界面" }]
  }
}
```

- `thread.worker` 和 `thread.queue` 是普通模式的基数；`--thread`、`--queue` 分别覆盖对应基数。
- `worker` 控制并行执行任务的 worker 数量；Integration 为结果发布也启动同数量的 worker。任务队列保存待执行任务，回传队列保存已执行、待上传结果。
- `--low_power` 启用低功耗模式，仅允许 Linux。低功耗下 worker 和两类队列容量分别为 `max(1, ceil(基数 × thread.low_power))`。系数范围为 `[0,1]`。参数非法或环境不支持时启动失败并给出错误。
- `thread.queue` 分别限定 cli/get 任务队列和结果回传队列容量。
- `plugin.interval/cache`、`skills.interval/cache` 均以秒计；`interval` 是异步刷新周期，`cache` 是运行期缓存有效时长。
- 原顶层 `skills` 数组替换为 `skills.internal`。内部技能名称和别名从该字段读取。

## 插件元数据与发现

- 插件目录检测和 `/api/plugins/meta` 共用缓存，定时由后台刷新，不在 cli/get 请求路径同步扫描插件目录或探测插件进程。
- 缓存命中时立即返回可用快照；过期但已有快照时先使用快照并异步刷新；从未取得快照时主动刷新。
- 插件页面通过 `/api/plugins/config` 修改配置后立即刷新插件元数据和运行插件快照。插件启动/停止成功后也刷新运行状态。
- `/api/plugins/meta` 使用同一缓存；远程访问仍应用现有脱敏规则，脱敏不得修改缓存对象。

## 技能元数据

- Agent 的技能目录扫描使用 `skills.cache` 和 `skills.interval` 管理的运行期快照；cli/get 读取快照，不在每次 Agent metadata 缓存命中时重新扫描技能目录。
- 缓存无值时主动扫描；已有旧快照时可先返回旧值，并由后台刷新。
- 技能页通过 `/api/edit` 或 `/api/del` 对任一 Agent `skills/` 目录内容执行成功修改/删除后，立即刷新该 Agent 的技能缓存及依赖的 `@` 菜单缓存。
- 原始内部技能配置从 `skills.internal` 读取。

## cli/get 队列与回传持久化

- worker 和任务队列容量按启动配置创建；`thread.queue` 同时作为任务队列和回传队列容量。
- 任务队列满时记录 WARN 并跳过当前任务，不等待队列空位、不停止 cli/get 后续轮询；上游可按既有机制重试。
- SSE 活跃时 `/cli/get` 立即轮询的既有行为必须保留。
- 已执行结果遇到回传队列满时，将完整结果和 Agent metadata 原子写入应用目录下的 `pub/`，由后台发布 worker 稍后上传。
- `/cli/pub` 重试耗尽的结果同样写入 `pub/`。服务启动后重放该目录中的缓存；上传成功后删除对应文件。
- 创建目录或写入失败时记录 WARN，跳过该结果并继续服务与轮询，不因队列或磁盘错误崩溃、阻塞。

## 不在范围

- 不修改页面功能或页面低功耗行为。
- 不修改服务每 30 秒刷新用户 Shell 环境的现有行为。
- 本迭代不改变 SSE 活跃时 cli/get 轮询策略。

## 验收标准

- Linux 下 `--low_power` 按系数计算 worker/queue；非 Linux 使用时 fail fast；显式 `--thread`、`--queue` 覆盖配置基数。
- 两个队列分别受配置容量约束。任务队列满时有 WARN 且后续轮询继续；回传结果在容量不足或发布重试耗尽时落盘、重放，成功后文件删除。
- Integration 的 cli/get 只读插件与技能缓存；后台刷新按配置间隔运行，首次无缓存时能取得数据，插件配置和技能文件变更立即刷新。
- `/api/plugins/meta` 使用插件缓存且保留远程脱敏。
