# Iteration 20261230-2：env CLI 查询 DeviceID

## 需求

- 增加 `integration env --name deviceId`，按 `key=value` 格式输出当前有效 DeviceID，例如 `deviceId=...`。
- `deviceId` 是 Integration 全局值，命令不要求 `--agent`；指定 `--agent` 时仍查询同一个全局值。
- Integration 常驻服务运行时，CLI 应复用该服务当前的有效 DeviceID，与 `GET /api/deviceId` 返回的 `deviceId` 相同，包括服务启动时生成且尚未持久化的系统 DeviceID。
- 常驻服务未运行时，CLI 使用现有持久化 DeviceID 或主配置 `device` 值；两者均不可用时不输出该行，不另行生成一个可能与服务不一致的 ID。
- 默认 `integration env --agent NAME` 输出中增加当前有效 `deviceId`；`--name deviceId` 仍只输出 DeviceID。空名称、未知名称和额外位置参数继续按现有 env CLI 规则报错。
- 默认输出和 `--name deviceId` 的查询结果不可缓存。该字段不属于邮件/飞书配置，不新增本机访问限制、接口、配置项或数据库字段。

## 实现约束

- 将 `deviceId` 纳入 env CLI 支持名称和帮助文案，并允许省略 `--agent`。
- 常驻服务处理 `/api/integration/env` 时，传入服务配置的当前 `effectiveDeviceID()`；本地 CLI 回退使用现有 `Config.effectiveDeviceID()` 解析持久化值和主配置值。
- `--name deviceId` 的成功非空输出为 `deviceId=<有效值>`；无可解析值时标准输出为空。
- `/api/integration/env` 对 deviceId 查询返回 `Cache-Control: no-store`。

## 验收标准

- `integration env --name deviceId` 可在不提供 Agent 名称时执行，并按 `deviceId=<值>` 输出。
- 默认 `integration env --agent NAME` 在有有效 DeviceID 时也输出 `deviceId=<值>`。
- 常驻服务运行时，CLI 输出与 `GET /api/deviceId` 中的 DeviceID 相同，包括自动生成的运行期 ID。
- 常驻服务未运行时，已保存值优先于配置值；两者都不存在时不伪造新的 DeviceID。
- 其他 `env` 名称及插件配置本机访问规则保持原行为。

## 相关实现

- `integration/env_cli.go`：名称解析、DeviceID 输出、帮助与 HTTP no-store 处理。
- `integration/main.go`：将当前 Integration 配置提供给 `/api/integration/env` 处理器。
- `integration/USER_GUIDE.md`：命令用法说明。
