### 第一性原则
+ 仅可以新增/更新/删除proxy（../..）同目录及其子目录下的文件和文件夹

### 技术规范
+ 严格遵守整体设计文档：../../../DESIGN.md
+ 本模块设计文档：../../DESIGN.md

### 迭代要求
+ Proxy介绍：../../REQUIREMENT.md
+ Proxy手册：../../USER_GUIDE.md
+ 不能破坏现有设计和功能

### 需求介绍
+ 新增 `POST /api/asr` 语音识别转发接口，供站点语音输入使用。
+ 接口只接受同源服务提交的 16 位 PCM WAV 或 Ogg Opus 音频，单次请求体不得超过 DeepSeek ASR 的 8 MiB 限制；不接受网页端传入 DeepSeek token。
+ 服务端从共享 token store 读取 `deepseek` 配置中的真实 token，向 `https://api.deepseek.com/v1/tools/asr` 以 `multipart/form-data` 的 `file` 字段转发音频，并透传必要的授权头。
+ 上游成功时向前端返回标准化的识别文本（至少包含 `status:0`、`text`，并保留上游 `request_id`、`duration_ms`）；上游失败、token 缺失、请求格式错误和超限时返回 `status:1` 与可展示的 `content`，不得泄漏 token。
+ 代理请求使用客户端请求上下文；浏览器断开后取消上游请求，并限制上游错误体读取大小，避免异常响应占用过多内存。
+ 仅增加 ASR 能力，不改变既有 `/v1/chat/completions`、`/api/token` 和静态站点行为；integration 统一服务需使用同一接口语义。站点按语音配置的截断时长（默认 15 秒）切段，Proxy 仍按单段请求处理。
+ `/api/asr` 请求必须携带当前会话 Agent 标识；仅在上游成功后按每个成功分段写入一条共享消费明细，模型固定为 `deepseek`，用途固定为 `语音识别`，并记录识别耗时毫秒数。失败分段不得记录费用。
+ `/api/consume` 必须支持模型费用与语音费用按当前时间范围分别查询，并返回该范围是否存在语音费用；语音查询不得返回模型 Token 聚合数据。

### 撰写手册
+ 编写本迭代目录和 `../../USER_GUIDE.md` 中与 `/api/asr`、token 来源、请求格式及错误语义有关的说明。

### 其他要求
+ REQUIREMENT.md为需求文档，禁止编写
