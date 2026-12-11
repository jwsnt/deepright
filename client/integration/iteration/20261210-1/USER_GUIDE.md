# 20261210-1：Integration 本地服务管理

## 端口和服务资源

本地服务默认使用 HTTP 端口 19876，Redis 使用该端口加 100。可配置的 HTTP 端口范围为 1 到 65435。

发布包携带 deepright-1.0.jar 和启动脚本。Integration 将它们同步到可写的用户数据目录。下载的 Java 22 运行时和服务日志保存在同一目录中。

- macOS App 使用 Integration 管理的用户运行目录。普通 macOS 运行时使用用户 Application Support 目录。
- Windows 使用 LOCALAPPDATA/DeepRight/server。
- Linux 使用 XDG_DATA_HOME/deepright/server，未设置时使用 ~/.local/share/deepright/server。

首次启动时，平台对应的启动器会自动准备 Java 22 运行时。Linux/WSL 优先使用华为云镜像，macOS 优先使用 Adoptium 官方源；下载文件会先校验 SHA-256。页面会显示运行环境准备状态，首次下载可能需要几分钟。

如果 macOS/Linux/WSL 上次启动被中断，下一次启动会自动清理遗留的下载锁和临时文件并重试，无需手动删除目录。服务输出追加到 `logs/deepright-server.log`。

## 管理接口

本地服务接口只允许本机管理请求。成功响应使用 status 为 0 的 JSON 结果。参数和服务操作错误响应包含非零 status 和 content，不支持的 HTTP 方法返回 405。

| 方法和路径 | 用途 | 主要参数 |
| --- | --- | --- |
| GET /api/local_server/status | 查询端口、启动状态、进程和资源信息 | 查询参数 port、previousPort |
| POST /api/local_server/start | 启动或重启服务 | JSON port、previousPort、startIfFree |
| POST /api/local_server/stop | 停止指定服务端口及当前进程托管的服务 | JSON ports 数组 |
| GET /api/local_server/log | 读取服务日志尾部 | 无 |

status 返回当前 HTTP 端口及 Redis 端口、occupiedPorts、activeServicePorts、pids、starting 和 assetsAvailable。启动接口可能以 HTTP 202 返回，表示客户端应继续查询状态。

设置 startIfFree 为 true 用于应用启动时恢复服务。若目标端口已占用，接口保留占用进程并返回已有服务状态。用户主动选择重启时，接口会释放目标 HTTP 和 Redis 端口上的进程，再运行启动脚本。

停止接口会处理请求中的端口和 Integration 当前记录的已启动或正在启动端口。端口释放等待超过 5 秒时返回失败。

日志接口最多返回最后 128 KiB。日志不存在时返回空内容。

## 服务地址持久化

GET /api/host 读取当前地址。POST 或 PUT /api/host 保存新的绝对 HTTP 或 HTTPS 地址。DELETE /api/host 删除自定义地址并恢复默认地址。

地址写入共享 SQLite 的 integration_persistent_settings 表。Integration 再次启动时，用户保存的地址会优先于 config/config.json 中的默认地址。显式启动参数仍具有最高优先级。

## 关闭和故障排查

Integration 处理 /api/shutdown 或正常退出时，会停止其管理的本地服务。端口状态接口显示占用时，可查看 pids 和本地服务日志定位问题。

如果本地服务启动失败，先检查服务端 JAR 和启动脚本是否随安装包提供，再检查端口范围、Java 运行时下载日志和用户数据目录的写入权限。端口冲突时，自动启动会保留已有进程；手动重启会尝试终止目标端口的占用进程。
