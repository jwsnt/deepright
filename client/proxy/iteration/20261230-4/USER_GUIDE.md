# Proxy 服务端插件与技能缓存使用指南

在 `config/config.json` 配置插件和技能缓存。时间单位均为秒：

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

- `interval` 设置后台异步刷新周期，`cache` 设置运行期缓存时长。
- `/api/plugins/meta` 与 Agent metadata 读取已有插件快照，避免每次请求扫描插件目录或同步探测运行进程。首次没有快照时会主动读取；已有旧快照时先返回并由后台刷新。
- 插件配置页面保存配置后，Proxy 会立即刷新插件信息；插件启动或停止成功后也会刷新运行状态。
- 技能页面通过 `/api/edit` 修改或 `/api/del` 删除某个 Agent `skills/` 目录中的任意文件后，会立即刷新该 Agent 的技能信息。
- 内部技能名称和别名从 `skills.internal` 读取，取代旧的顶层技能数组。

这些缓存行为在普通运行模式下生效，不需要额外启动参数。
