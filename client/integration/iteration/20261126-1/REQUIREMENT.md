### 第一性原则
+ 仅可以新增、更新或删除 integration（../..）同目录及其子目录下的文件和文件夹。

### 技术规范
+ 严格遵守整体设计文档：../../../DESIGN.md。
+ 本模块设计文档：../../DESIGN.md。

### 迭代要求
+ integration 统一承载站点、proxy 与 connect HTTP 能力；不能要求用户单独启动新的 ASR 服务。
+ 不得破坏现有设计和功能；ASR 转发必须复用 integration 现有共享 token store 和 HTTP 客户端配置。

### 需求介绍
+ 新增 `POST /api/asr` 语音识别转发接口，供站点语音输入使用。
+ 接口只接受 16 位 PCM WAV 或 Ogg Opus 音频，单次请求体不得超过 8 MiB；网页端不得传入 DeepSeek token。
+ 服务端从 integration 共享 token store 读取 `deepseek` 配置中的真实 token，向 `https://api.deepseek.com/v1/tools/asr` 以 `multipart/form-data` 的 `file` 字段转发音频。
+ 上游成功时返回 `status:0`、识别 `text`、`request_id` 和 `duration_ms`；缺失 token、格式错误、超限、上游错误和超时返回 `status:1` 与可读 `content`，不得泄漏 token。
+ 上游请求必须继承浏览器请求上下文，客户端断开时及时取消；请求和错误体均需要有大小边界。
+ 该接口只负责单段完整音频识别。站点按用户配置的截断时长（默认 15 秒）切段，严格顺序、最多三次重试、失败终止、草稿保留和统一发送由站点负责。
+ `/api/asr` 请求必须携带当前会话 Agent 标识；上游成功且识别返回 `duration_ms` 后，Integration 必须按一次成功分段向共享消费记录写入一条费用明细：模型为 `deepseek`，用途为 `语音识别`，保存 Agent、时间和识别耗时毫秒数。失败分段不得写入费用。
+ `/api/consume` 支持按 `model` 或 `voice` 查询；查询响应须告知当前时间范围内是否存在语音费用。`voice` 查询只返回语音明细，模型查询不得混入语音明细。

### 编写代码
+ 以现有 Golang HTTP handler 和 integration 的统一静态站点收口方式实现，不引入新的运行时依赖或独立监听端口。
+ 将路由注册在 integration 主 HTTP mux 中，并使用启动时已有的 HTTP client；token 只能由服务端从共享数据库读取。
+ 增补 handler 级验证，覆盖成功转发、token 缺失、上游错误、请求大小限制和客户端取消。

### 撰写手册
+ 编写本迭代目录和 `../../USER_GUIDE.md`，说明 `/api/asr` 的前端用途、请求体、token 来源、返回字段和错误语义。

### 其他要求
+ `REQUIREMENT.md` 仅描述需求、边界和验收行为，不记录实现过程。
