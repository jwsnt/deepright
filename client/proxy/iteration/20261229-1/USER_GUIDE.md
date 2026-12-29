# Proxy 与图片压缩请求

Proxy 不提供图片压缩设置或压缩接口。压缩管理由 Site 提供，配置和算法由 Integration 管理。Site/Integration 在提交前将输入图片路径替换为 Agent `tmp/` 中的压缩副本路径；Proxy 按现有聊天转发流程保留该路径和消息内容，不访问本地文件、不下载图片，也不改写回复图片。

图片压缩失败时，Site/Integration 会以原图路径继续请求。Proxy 的模型路由和 SSE 透传行为保持不变。
