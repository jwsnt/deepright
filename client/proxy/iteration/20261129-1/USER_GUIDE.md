# 20261129-1：Proxy 语音识别接口

Proxy 在统一 HTTP 服务中提供 `POST /api/asr`，供 Site 的 DeepSeek 语音输入使用。

## 请求与转发

- 请求体为完整的一段音频，支持 `audio/wav`（16 位、单声道 PCM WAV）或 `audio/ogg` / `application/ogg`（Ogg Opus），单段最大 `8 MiB`。
- Proxy 从共享 token store 读取 `deepseek` token，并用 multipart 的 `file` 字段转发至 `https://api.deepseek.com/v1/tools/asr`。
- 前端不提交 token；转发使用浏览器请求上下文，并限制错误响应读取大小。

## 响应与错误

成功返回 `status: 0`、`text`、`request_id` 和 `duration_ms`。token 缺失、请求方法或音频格式不正确、请求超限、上游错误和超时返回 `status: 1` 及 `content`，不泄露 token。

分段、顺序控制、重试和失败后的草稿保留由 Site 负责；Site 的截断时长可在设置中配置为 1–60 秒整数，默认 15 秒；Proxy 只处理一段完整音频请求。

ASR 请求需携带当前会话 Agent 标识。上游成功后，Proxy 按每个成功分段向共享消费记录写入模型为 `deepseek`、用途为 `语音识别` 的明细，并保存识别耗时 `duration_ms`；失败分段不记录。`/api/consume?kind=voice` 只返回语音费用，`kind=model` 排除语音费用，响应中的 `voiceAvailable` 表示当前时间范围是否存在语音记录。
