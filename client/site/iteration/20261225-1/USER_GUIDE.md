# 模型列表与默认配置

设置页“模型与密钥”的可选模型来自应用资源目录 `config/config.json` 的 `provider` 对象。每个 key 是模型服务名称；即使对应 value 为空，模型仍会出现在“添加模型”的下拉列表中。

```json
{
  "provider": {
    "deepright": { "token": "YOUR_TOKEN" },
    "volcengine": {
      "__url": "https://example.com/v1/chat/completions",
      "__model": "example-model",
      "__model_fast": "example-fast-model",
      "__model_thinking": "example-thinking-model",
      "__model_multi_input": "example-multimodal-model",
      "token": "YOUR_TOKEN"
    },
    "custom-provider": {}
  }
}
```

`deepright` 只有在 `provider` 中配置时才显示，并始终排在第一位。其他名称按英文字母顺序排列。配置中没有的名称不会作为新模型选项出现。

`__url`、`__model`、`__model_fast`、`__model_thinking`、`__model_multi_input` 和 `__model_multi_output` 分别提供 URL、基础模型、快速模型、思考模型、多模态输入和多模态输出的默认值。已有的模型能力和字段可编辑规则保持不变。

Integration 启动时会处理默认密钥：模型没有已保存配置且 `token` 非空时，服务端用 `provider` 中的密钥及模型默认值初始化该模型；已有配置会原样保留。密钥不会通过模型目录接口返回。

修改 `config/config.json` 后需要重启应用，重新打开设置即可读取新的模型目录。移除某个 provider key 会隐藏该模型，但不会删除已保存的配置；重新添加同名 key 后配置会重新显示。
