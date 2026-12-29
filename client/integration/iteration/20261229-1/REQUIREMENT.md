# Iteration 20261229-1：应用级输入图片压缩

## 第一性原则

降低发送给多模态模型的输入图片体积和细节，同时保留原图。压缩由 Integration 内的 Go 算法完成，不调用操作系统工具，也不依赖系统安装的图像库。

## 需求

- JPEG、PNG、WebP 的压缩配置为应用级共享设置，对所有会话和 Agent 生效。JPEG、WebP 默认画质为 75，PNG 默认颜色数为 128；三种格式默认均关闭。JPEG 与 WebP 画质范围为 1–100；PNG 有损调色板量化颜色数可选 32、64、128 或 256。
- 只处理待发送内容中的本地图片。远程图片 URL、模型回复图片以及其它非输入图片不处理。支持 JPEG、PNG、WebP；未启用对应格式或格式不受支持时使用原图。
- JPEG 使用 Go 内置 JPEG 有损编码，画质由配置控制；WebP 使用编译进 Integration 的纯 Go WebP 编码器，画质由配置控制；PNG 使用有损调色板量化，并将颜色限制到配置档位。不得依赖外部命令、系统编解码器或操作系统特定图像库。
- 压缩副本写入当前目标 Agent 工作区的 `tmp/`，保留原图，使用唯一文件名，不能覆盖已有文件。副本逐文件沿用 Integration 现有 `tmp` 打包、清理策略及 `config/config.json.temp` 时限，不新增单独保留时限配置。
- 压缩失败时记录错误并使用原图继续处理。日志记录原图路径、压缩图路径、压缩前大小和压缩后大小；成功与失败均须能对应到本次压缩尝试。
- 飞书和邮件待处理请求中的本地图片附件必须在创建 Agent 任务前压缩。实际任务正文和附件列表中引用的图片路径都必须替换为压缩路径；保留原始请求快照用于追溯，不将其作为模型输入图片路径。

## 技术方案

- 配置通过共享 SQLite 持久设置表 `integration_persistent_settings` 保存，键为 `image_compression`。设置 JSON 字段为 `jpeg.enabled`、`jpeg.quality`、`png.enabled`、`png.colors`、`webp.enabled`、`webp.quality`；提供 `GET/POST /api/image_compression/settings`。当某格式未启用时，POST 不更新该格式的质量参数，即使请求意外带入参数也保留原值。压缩接口为 `POST /api/image_compression/process`，请求含 `agentId` 与 `path`，响应返回实际使用路径及是否压缩成功。
- 仅解析本地路径或 `file://` 路径；远程 URL 不访问、不下载。按解码得到的图片格式匹配格式开关。未知、损坏、不可读或压缩失败时返回原路径。
- JPEG 采用 Go 标准库 `image/jpeg` 编码；PNG 使用基于颜色直方图分箱和加权中位切分的调色板量化，按最近调色板颜色映射像素；WebP 使用 `github.com/SeriousBug/webp-go-pure/std` 纯 Go 编码器。编码算法随 Integration 一起编译和发布。
- 压缩副本使用 `image_compression_` 前缀及随机唯一文件名写入 Agent `tmp/`，以独占创建避免覆盖。Connect 批次内重复引用同一图片时复用同一压缩副本。
- 压缩失败和成功日志包含 `original_path`、`compressed_path`、`before_size`、`after_size`；失败日志另含错误原因。

## 验收标准

- 新安装或未保存配置时三个格式均关闭；保存后重启或切换会话、Agent，仍读取同一份配置。
- 关闭某格式时该格式路径保持原样；启用后 JPEG/WebP 画质及 PNG 颜色档位影响对应输出。
- 压缩输出位于目标 Agent 的 `tmp/`，与原图路径不同；已有同名输出不会被覆盖，清理行为遵循现有 `tmp` 策略。
- 输入远程 URL 不产生网络下载或本地副本；损坏图片、读写失败或编码失败时，任务仍引用原图并有失败日志。
- 飞书和邮件任务生成前，正文与附件字段引用同一压缩路径；压缩关闭或失败时仍引用原图。
- 成功及失败日志均提供原图路径、压缩图路径和压缩前后大小。

## 相关实现位置

- `integration/image_compression.go`：配置持久化、格式编码、输入路径处理及 Connect 附件路径替换。
- `integration/main.go`：压缩 API 路由及飞书、邮件待处理任务接入。
- `../../../site/index.html`：Site 输入图片压缩调用与气泡路径更新。
