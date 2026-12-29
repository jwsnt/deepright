# Proxy 与媒体压缩请求

Proxy 不提供图片、视频或音频压缩设置与处理接口。压缩管理界面由 Site 提供；应用级配置、算法、FFmpeg 和压缩副本由 Integration 管理。

Site/Integration 在提交前将已压缩的待发送本地媒体路径写入聊天内容。Proxy 按既有聊天消息和 SSE 转发流程保留该路径及内容，不访问本地文件、不下载媒体，也不改写模型回复媒体。

未启用压缩或压缩失败时，Site/Integration 会以原路径继续请求。Proxy 的模型路由、其它请求字段及 SSE 顺序保持不变。
