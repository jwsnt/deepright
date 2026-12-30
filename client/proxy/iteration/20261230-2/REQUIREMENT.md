# Iteration 20261230-2：Integration CLI-only 模式的 Proxy 边界

## 第一性原则

- `--cli_only` 是 Integration 本地进程的启动模式，不改变 Proxy 的独立服务职责。
- 不为没有实现的 `/cli/get`、`/cli/pub` 路由添加 Proxy 行为，也不改变既有上游报文合同。

## 需求

- Integration 启用 `--cli_only` 后只在本地运行 cli/get 轮询、任务执行和 cli/pub 回传，不启动 Integration HTTP 主服务。
- 该开关不启动 Proxy HTTP 服务，不改变 Proxy 的 `proxy serve`、`/v1/chat/completions`、内部 cron 执行或其他现有路由行为。
- Integration cli/get 客户端继续按其启动配置向上游 Host 请求 `/cli/get` 和 `/cli/pub`；Proxy 模块不新增对应路由，也不承担本地 cli-get 轮询。
- 若 Proxy 独立运行且其 HTTP 地址被配置为上游，Proxy 按现有路由处理其支持的请求；cli-only 不会因启动 Integration 而在 Proxy 进程中产生或启停任务。

## 技术方案

- `cli_only` 仅由 Integration CLI 参数解析与生命周期管理，不能进入 Proxy 启动配置、HTTP 请求 metadata 或 Proxy 持久化设置。
- cli/get 和 cli/pub 请求体、metadata、状态码处理、日志类别及发布重试保持 `cli-get` / Integration 现有合同。
- Proxy 不增加 `/cli/get`、`/cli/pub` 路由、监听器、轮询器或转发 middleware；Proxy 已有的 chat completion 和 cron 上游链路保持独立。
- Integration cli-only 模式仍沿用现有 `metadata.port` 字段值，但不会创建本地 HTTP listener；Proxy 不据此推断或启动本地 Integration 服务。

## 验收标准

- 使用 `integration serve --cli_only` 或 `integration start --cli_only` 不会启动本地 Proxy/Integration HTTP 路由集合。
- cli/get 请求仍发送至配置的上游 Host，既有 cli/get 与 cli/pub 请求格式不变。
- Proxy 独立 `serve` 行为及 `/v1/chat/completions`、内部 cron 请求处理不因 Integration cli-only 参数改变。
- Proxy 代码不新增 `/cli/get` 或 `/cli/pub` 路由。

## 相关实现位置

- `../../../integration/main.go`：Integration cli-only 启动和 cli/get 请求编排。
- `../../../proxy/main.go`：Proxy 独立 HTTP 路由；不包含 cli/get/cli/pub 路由。
- `../../../cli-get/iteration/20261230-1/REQUIREMENT.md`：cli/get 客户端行为约束。
