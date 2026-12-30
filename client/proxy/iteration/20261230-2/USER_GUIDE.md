# Integration CLI-only 模式与 Proxy

`--cli_only` 是 Integration 的启动参数，用于只运行 Integration 内置 cli/get 轮询，不启动本地 Integration HTTP 服务。该参数不属于 `proxy`，也不会启动或配置 Proxy HTTP 服务。

```sh
./integration start --cli_only
./integration stop
```

Integration 仍会向其启动配置中的上游 Host 请求 `/cli/get` 和 `/cli/pub`。Proxy 模块本身没有这两个 HTTP 路由；将 Proxy 地址用作上游时，应按 Proxy 已支持的接口使用。Proxy 独立启动、`/v1/chat/completions` 转发和内部 cron 行为保持原样。

cli-only 请求仍沿用现有 Integration metadata，包括配置得到的 `metadata.port`。这个值不会在本机创建监听端口，Proxy 也不会据此启动 Integration HTTP 服务。
