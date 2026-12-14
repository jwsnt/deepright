# Integration 迭代 20261211-1 使用手册

## 合作模式配置

Integration 在启动时从主程序资源中的 `config/config.json` 读取合作模式开关：

```json
{
  "cooperation": {
    "config": false
  }
}
```

缺省或设置为 `false` 时，远程设置保持只读，已保存模型 token 脱敏。显式设为 `true` 后，站点开放模型、Agent、插件配置和服务地址编辑入口；已保存 token 会返回给设置面板，默认遮挡显示，点击小眼睛可查看。提交脱敏占位值时，Integration 会保留 token store 中的真实密钥。当前仍处于协作访问模式时，也允许远程切换运行时单机/协作访问模式；切换到单机模式后，后续远程 HTTP 访问会被阻断，需要本机访问才能切回协作模式。插件启停、本地服务生命周期和命令执行仍按本机访问限制处理。

### 启动参数优先级

前台运行和后台启动都接受 `--cooperation_config=true|false`：

```sh
integration serve --cooperation_config=true
integration start --cooperation_config=true
```

显式启动参数覆盖 JSON 中的 `cooperation.config`，包括显式传入 `false` 的情况。未传参数时采用 JSON 值；字段缺失时为 `false`。后台启动器会把显式参数传给服务进程。

## 接口

- `GET /api/cooperation` 返回当前 Integration 进程生效的合作配置，例如 `{"status":0,"config":{"config":true}}`。响应只提供布尔开关，不返回整份启动配置。
- 合作模式关闭时，远程 `GET /api/token` 和配置保存响应会脱敏 token；开启时可读取真实 token。远程 `POST /api/token`、`POST /api/config`、`POST /api/model/test`、`POST /api/plugins/config` 和 `/api/host` 修改操作仅在合作模式启用时允许。当前仍处于协作访问模式时，`/api/standalone` 的运行时访问模式读取和修改也允许远程执行。
- `/api/host` 管理 Integration 的运行服务地址，本机可始终使用，远程访问需开启合作模式。

## 端口、资源和日志

- Integration 优先使用资源 `config/config.json` 顶层的 `port`；未配置时默认监听 `8080`。显式 `--port` 覆盖 JSON 值。
- `config/config.json` 和 `site/` 从应用资源目录解析。可用 `--site` 显式指定站点目录。
- `integration start` 在后台启动服务，`integration serve` 在前台运行；`stop` 和 `restart` 管理后台服务。
- 后台日志默认写入应用目录下的 `integration.log`，可用 `--log-file` 指定。PID 文件默认是应用目录下的 `integration.pid`，可用 `--pid-file` 指定。

## 相关文档

- [本次需求](REQUIREMENT.md)
- [Integration 主手册](../../USER_GUIDE.md)
