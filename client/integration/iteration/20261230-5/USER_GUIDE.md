# Integration 服务端低功耗与缓存使用指南

## cli/get 低功耗模式

Linux 包的 `config/config.json` 在顶层配置低功耗系数，`thread` 只配置 worker 和队列基数：

```json
"low_power": 0.2,
"thread": {
  "worker": 10,
  "queue": 50
}
```

启动时增加 `--low_power`：

```sh
integration start --low_power
```

低功耗模式仅支持 Linux。顶层 `low_power` 必须在 `0` 到 `1` 之间。示例配置会将 worker 计算为 `ceil(10 × 0.2) = 2`，任务队列和回传队列分别计算为 `ceil(50 × 0.2) = 10`；计算结果最少为 `1`。

`--thread` 和 `--queue` 可覆盖 `worker` 与 `queue` 基数，再乘低功耗系数：

```sh
integration start --low_power --thread 5 --queue 20
```

该例使用 1 个 worker、4 个任务队列槽位和 4 个回传队列槽位。普通模式不乘系数。

`worker` 控制并行执行任务的 worker 数量，Integration 也会启动同数量的结果发布 worker。任务队列保存待执行任务，回传队列保存已执行、待上传结果。`thread.queue` 分别限制这两个队列。任务队列满时服务记录 WARN、跳过当前任务并继续轮询；回传队列满时结果写入应用目录的 `pub/`，后台会在运行中重放。服务启动时也会重放该目录里的结果。上传成功后对应缓存文件会删除。若创建目录或写入失败，服务记录 WARN 并跳过该结果，继续运行。

SSE 活跃时 cli/get 仍按原逻辑立即轮询。

`http.warmup.connection` 也按 `ceil(connection × low_power)` 缩减，最少保留 1 条预热连接。`http.warmup.keepalive` 在低功耗模式下按 `(1 + low_power) × 基础值` 延长。页面随低功耗启动时默认开启节能模式；页面心跳间隔仍直接使用 `http.heartbeat.health`。

## 插件和技能缓存

插件和技能缓存无论是否启用 `--low_power` 都生效。下面的时间单位是秒：

```json
"plugin": {
  "interval": 120,
  "cache": 300
},
"skills": {
  "interval": 120,
  "cache": 300,
  "internal": [
    { "name": "__internal_cli_gui", "alias": "为CLI制作图形界面" }
  ]
}
```

- `interval` 是后台异步刷新周期；`cache` 是运行期缓存时长。
- cli/get 和 Agent metadata 优先读取已有快照，不会因每次请求重新扫描插件或技能目录。首次没有快照时会主动读取；已有旧快照时先返回快照并异步更新。
- `/api/plugins/meta` 使用相同插件缓存。插件配置页面保存配置后，Integration 会立即刷新插件信息；启动或停止插件成功后也会刷新状态。
- 技能页面通过 `/api/edit` 修改或 `/api/del` 删除某个 Agent `skills/` 目录中的文件后，会立即刷新该 Agent 的技能信息。
- 内部技能配置从 `skills.internal` 读取，不再使用旧的顶层技能数组。
