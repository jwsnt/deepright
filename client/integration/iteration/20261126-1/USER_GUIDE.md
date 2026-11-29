# 20261126-1：Integration 语音识别接口

Integration 在统一 HTTP 服务中提供 `POST /api/asr`，供 Site 的 DeepSeek 语音输入使用，不需要启动独立的 ASR 服务。

## 请求

- 请求体为完整的一段音频，支持 `audio/wav`（16 位、单声道 PCM WAV）或 `audio/ogg` / `application/ogg`（Ogg Opus）。单段最大 `8 MiB`。
- Integration 从共享 token store 读取 `deepseek` token，服务端以 `multipart/form-data` 的 `file` 字段转发到 DeepSeek 官方 ASR 接口：`https://api.deepseek.com/v1/tools/asr`。
- 浏览器请求不得携带 DeepSeek token；上游请求继承浏览器请求上下文，客户端断开时会取消转发。

## 响应

成功返回 `status: 0`、`text`，并保留上游的 `request_id` 和 `duration_ms`。缺少 token、音频格式错误、超过大小限制、上游失败或超时返回 `status: 1` 与可展示的 `content`；不会返回 token。

Integration 只负责单段转发。Site 按语音配置的截断时长切段（默认 15 秒，范围 1–60 秒），顺序排队、最多三次重试、失败终止和自动发送由 Site 负责。

ASR 请求需携带当前会话 Agent 标识。上游成功后，Integration 按每个成功分段向共享 `token_consume_log` 写入一条记录，模型为 `deepseek`、用途为 `语音识别`，并保存 `duration_ms`；失败分段不写入。`/api/consume?kind=voice` 只返回语音明细，`kind=model` 排除语音明细，响应中的 `voiceAvailable` 表示当前时间范围是否存在语音费用。
