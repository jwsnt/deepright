# 查询 Integration DeviceID

使用以下命令读取当前 Integration 的有效 DeviceID：

```sh
./integration env --name deviceId
```

命令无需 `--agent`，输出格式为 `deviceId=<值>`。普通 `integration env --agent NAME` 的默认输出也会包含当前有效 DeviceID。Integration 服务运行时，CLI 返回该服务当前使用的 DeviceID，与 `GET /api/deviceId` 一致。服务未运行时，CLI 优先读取已保存的 DeviceID，再读取主配置中的 `device`；若两处都没有值，则省略该字段。
