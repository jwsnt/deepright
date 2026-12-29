# Proxy 系统环境信息与转发

Proxy 发往真实模型服务的 /v1/chat/completions 请求会在顶层 metadata 中携带有效系统环境字段，并与 deviceId 同级：

~~~json
{
  "metadata": {
    "deviceId": "existing-device-id",
    "language": "zh-CN",
    "region": "CN",
    "brand": "mac",
    "model": "MacBook Pro",
    "timezone": "Asia/Shanghai"
  }
}
~~~

字段含义如下：

| 字段 | 含义 |
| --- | --- |
| language | 系统首选语言 |
| region | 系统设置或区域 locale 中的国家/地区，不通过 IP 推断 |
| brand | windows、mac 或 linux |
| model | 操作系统可读取的设备型号，格式随平台和设备而异 |
| timezone | 系统时区的 IANA 标识，例如 Asia/Shanghai；不使用 CST 等缩写 |

设置中的 `timezone` 值会覆盖请求 metadata 中的 `timezone` 字段。

Proxy 在启动时探测并缓存默认值。用户自定义值会覆盖对应的默认值；其他未自定义字段继续使用各自默认值。没有自定义值且系统检测不到的字段会从请求中省略。Integration 转来的同名系统字段由 Proxy 的当前有效值替换。

## 编辑与持久化

在设置页顶部找到 deviceId 图标右侧的系统环境图标。通过“+ 添加变量”添加 language、region、brand、model 或 timezone，输入值后保存。region 可填写国家/地区名称或代码，例如“上海”或 `CN`；language、brand、model 自定义值只允许英文字母和数字；timezone 必须使用有效的 IANA 时区标识，例如 Asia/Shanghai。自定义值保存在 Integration 和 Proxy 共用的 SQLite 键值表中，并覆盖相应字段的启动探测值。

删除某项并保存会清除该项覆盖，随后回退到 Proxy 启动时探测的默认值；点取消或关闭浮层会放弃未保存的编辑。另一服务进程会从共享数据库读取更新后的覆盖值，无需重启。

## 设置 API

GET /api/system_environment 返回 detected、overrides 和 effective 三组值。PUT /api/system_environment 使用完整对象替换当前覆盖集合；没有列出的属性或空字符串会删除对应覆盖。只允许 language、region、brand、model、timezone，属性值必须为字符串；region 接受任意字符串，language、brand、model 非空值只能包含 ASCII 英文字母和数字；timezone 必须是有效的 IANA 时区标识。

Integration 转发的 /cli/get 请求由 Integration 添加系统字段；Proxy 的聊天转发则应用 Proxy 当前有效值。MCP 的 mcp-language 等请求头属于 MCP Streamable HTTP 调用，不是模型聊天请求 metadata。
