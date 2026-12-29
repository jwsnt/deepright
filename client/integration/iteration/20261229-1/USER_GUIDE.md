# Integration 媒体压缩服务

Integration 提供应用级图片、视频和音频压缩配置，所有会话和 Agent 共用。压缩只用于待发送的本地媒体；远程 URL、模型回复中的媒体和未启用的格式会保持原样。

## 配置与接口

三类配置分别保存在共享 SQLite 持久设置中：`image_compression`、`video_compression`、`audio_compression`。Site 使用下列接口读取、保存和处理输入文件：

| 类型 | 设置接口 | 处理接口 | 默认参数 |
| --- | --- | --- | --- |
| 图片 | `GET/POST /api/image_compression/settings` | `POST /api/image_compression/process` | JPEG/WebP 画质 75；PNG 128 色 |
| 视频 | `GET/POST /api/video_compression/settings` | `POST /api/video_compression/process` | 画质 75 |
| 音频 | `GET/POST /api/audio_compression/settings` | `POST /api/audio_compression/process` | 96 kbps |

每个 POST 配置接口独立保存对应媒体类型。新配置默认关闭；格式关闭时页面不会发送质量参数，服务端保留已经保存的参数。

处理请求 JSON 为 `{"agentId":"A","path":"/local/media.mp4"}`。相对路径按指定 Agent 工作区解析；不在工作区内的相对路径不处理。`file://` 本地路径可处理，HTTP/HTTPS 等远程 URL 不会被下载。

## 编码行为

- **JPEG**：Go 标准库 JPEG 有损编码，画质 1–100，默认 75。
- **PNG**：有损调色板量化，颜色数可选 32、64、128、256，默认 128。
- **WebP**：随 Integration 编译的纯 Go WebP 编码器，画质 1–100，默认 75。
- **视频**：H.264/MP4 有损编码，画质 1–100，默认 75；不裁剪、不缩放，保持帧率并复制原音轨。
- **音频**：MP3 有损编码，可选 32、48、64、96、128、192 kbps，默认 96 kbps。

JPEG/WebP、视频画质越低，压缩越强；PNG 颜色数或音频码率越低，保留的细节越少。系统只采用比原文件小的输出；编码结果没有变小时会删除副本并继续使用原文件。

图片编码器随 Go 程序编译。视频和音频使用应用目录内的 FFmpeg 6.1.1 静态二进制：macOS 位于 `Contents/Resources/ffmpeg/`，Linux/WSL 位于 Integration 同级 `ffmpeg/` 目录。运行时按当前程序架构解析绝对路径，不调用 PATH 中的 FFmpeg，因此用户自己安装的版本不会被覆盖或调用。二进制旁带有上游许可证和版本来源信息；发布构建下载时会校验 SHA-256。

每个架构只打包一份 FFmpeg，未压缩二进制体积约为 macOS arm64 45.6 MB、macOS amd64 78.9 MB、Linux arm64 51.1 MB、Linux amd64 79.8 MB。Windows 启动器打包 Linux/WSL 运行文件：x86 约 79.8 MB、ARM64 约 51.1 MB。

## 副本、失败与日志

压缩副本使用唯一名称写入目标 Agent 的 `tmp/`，原文件保留。副本按既有 `config/config.json.temp` 归档和清理策略处理，不单独配置保留时限。处理失败、FFmpeg 缺失或输出无法发布时，接口返回原路径，Integration 记录失败原因并继续处理任务。

成功、失败及“输出不比原文件小”的日志均包含 `original_path`、`compressed_path`、`before_size`、`after_size`。视频/音频日志另外标出媒体类型；失败日志包含错误原因。

居中对话和备忘录将压缩完成后的路径写入文件气泡和实际提交内容。飞书、邮件待处理附件会在 Agent 任务生成前按相同设置处理，正文和附件字段统一引用最终路径，即使正文与附件使用不同目录前缀也会对齐。同一个飞书或邮件附件可能同时出现在正文标记和 `artifacts` 列表中，创建模型任务时只保留一次；通过普通文件附件传入且格式受支持的视频、音频也沿用这条压缩和去重流程。压缩失败或输出未变小时继续使用原路径。
