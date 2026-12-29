# Integration 图片压缩服务

Integration 保存应用级 JPEG、PNG、WebP 压缩配置，所有会话和 Agent 共用。三种格式默认关闭。JPEG 与 WebP 画质可设为 1–100（默认 75）；PNG 使用有损调色板量化，可选 32、64、128 或 256 色（默认 128）。画质越低或颜色数越少，丢失的图像细节越多。

Site 通过 `GET/POST /api/image_compression/settings` 读取和保存设置，通过 `POST /api/image_compression/process` 为 Agent 输入图片创建压缩副本。未启用格式的质量参数不会由保存请求更新。JPEG 使用 Go 内置编码，PNG 使用 Go 调色板量化，WebP 使用随 Integration 编译的纯 Go 编码器，不依赖系统程序或图像库。

压缩仅针对本地待发送的 JPEG、PNG、WebP 图片。远程 URL、模型回复及未启用格式的图片保持原样。副本使用 `image_compression_` 前缀写入目标 Agent 的 `tmp/`，原图保留；清理与归档沿用 `config/config.json.temp` 的现有策略。压缩失败会回退到原图，并在 Integration 日志记录原图路径、压缩图路径、压缩前后字节数及错误原因。

飞书和邮件中的本地图片附件会在 Agent 任务创建前处理。压缩成功时，传入任务的正文路径和附件路径都指向压缩副本；原始请求快照保留原始内容。
