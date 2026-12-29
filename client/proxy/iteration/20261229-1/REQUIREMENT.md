# Iteration 20261229-1：透传已压缩的媒体输入路径

## 第一性原则

Proxy 透明转发聊天请求。待发送图片、视频和音频的设置、压缩算法、FFmpeg 打包及本地文件生命周期由 Site 与 Integration 在请求提交前完成；Proxy 不处理媒体文件。

## 需求

- 聊天消息、媒体路径、附件文本和消息顺序按既有代理协议转发。调用方传入压缩副本路径时，上游收到的路径保持一致。
- Proxy 不读取 Integration 的图片/视频/音频压缩设置，不解码、压缩、下载或改写输入媒体路径，也不处理模型回复媒体。
- Proxy 不新增图像/视频/音频依赖、系统程序调用、临时文件、保留时限或压缩配置。
- 压缩失败回退原路径由 Site/Integration 在代理转发前完成。
- 保持既有模型路由、OpenAI Chat 请求字段和 SSE 流式转发行为。

## 技术方案

- Site/Integration 在消息提交前将输入媒体路径替换为对应 Agent `tmp/` 中的压缩副本路径；成功压缩的路径在既有通用消息序列化中原样传递。
- Proxy 不解析 `image_compression`、`video_compression` 或 `audio_compression` 设置，不访问 Agent `tmp/`，也无需知道压缩算法、FFmpeg 二进制位置及副本清理规则。
- 请求正文中带 `[FILE:...]`、`[image]...` 或普通本地文件路径时，Proxy 继续执行既有消息解析和转发规则，不根据扩展名重写内容。

## 验收标准

- 带有 JPEG、PNG、WebP、视频或音频压缩副本路径的聊天消息转发后，消息内容及路径不变。
- 未启用压缩或 Site/Integration 回退到原文件时，原路径按原代理行为转发。
- Proxy 不创建媒体副本、不发起下载、不调用 FFmpeg/图像编码工具。
- 媒体压缩变更不改变模型路由、其它请求字段或 SSE 事件内容与顺序。

## 相关实现位置

- `proxy/main.go`：聊天请求规范化与上游转发。
- `../../../integration/iteration/20261229-1/REQUIREMENT.md`：媒体配置、算法、打包与 Connect 处理职责。
- `../../../site/iteration/20261229-1/REQUIREMENT.md`：设置面板与待发送输入预处理。
