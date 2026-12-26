# Proxy 转发的系统环境信息

Proxy 发往上游模型服务的 `/v1/chat/completions` 请求会在顶层 `metadata` 中包含有效的系统环境信息。字段与 `deviceId` 同级：

```json
{
  "metadata": {
    "deviceId": "existing-device-id",
    "language": "zh-CN",
    "region": "CN",
    "brand": "mac",
    "model": "MacBook Pro"
  }
}
```

`language` 是系统首选语言，`region` 是系统设置的国家/地区，`brand` 是 `windows`、`mac` 或 `linux`，`model` 是系统可读取到的设备型号。Proxy 会在最终转发前以有效值覆盖请求 metadata 中相同字段；没有可用值时省略对应键。地区值来自系统设置，不通过 IP 推断。

Proxy 在启动时探测并缓存本机值。Integration 与 Proxy 复用 SQLite 键值表 `integration_persistent_settings` 保存用户自定义覆盖值。设置面板标题栏里，deviceId 图标右侧的系统环境图标可以打开编辑浮层；添加、编辑或删除后点“保存”即可持久化。删除并保存会清除对应自定义值，回退到启动探测值；点“取消”则丢弃草稿并回到设置页。

`GET/PUT /api/system_environment` 可读取或替换环境覆盖设置。读取结果包含 `detected`、`overrides` 和 `effective`。PUT 对象中省略某项或传入空字符串都会移除该项覆盖值。Integration 发来的聊天请求和 Proxy 使用相同设置表；Proxy 会在 metadata 最终序列化前应用其有效值。

Integration 发来的 `/cli/get` 请求由 Integration 负责添加这些字段；Proxy 没有独立的 `/cli/get` 心跳链路。MCP 的 `--language`、`--region`、`--brand`、`--model` 使用 MCP 服务 HTTP 请求头，与 Proxy 的聊天请求体 metadata 是不同的传递通道。
