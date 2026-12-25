# Provider 目录与默认模型配置

Integration 在启动时读取应用资源目录 `config/config.json` 中的 `provider` 配置，并缓存模型目录。修改该配置后需要重启应用。

每个 `provider` key 都会成为可选模型名称。即使 value 是空对象或没有有效默认字段，该名称仍会出现在 Site 的模型配置列表中。`deepright` 只有在配置中存在时才显示；显示时排在第一位，其他名称按字母顺序排列。

```json
{
  "provider": {
    "deepright": {
      "token": "YOUR_TOKEN"
    },
    "volcengine": {
      "__url": "https://example.com/v1/chat/completions",
      "__model": "example-model",
      "__model_fast": "example-fast-model",
      "__model_thinking": "example-thinking-model",
      "__model_multi_input": "example-multimodal-model",
      "token": "YOUR_TOKEN"
    }
  }
}
```

对于包含非空 `token` 的模型，启动时 Integration 会检查当前 `token_store`：

- 没有该模型记录时，将 `token` 和已提供的默认 URL、模型参数写入模型配置。
- 已有记录时完整保留当前配置，包括用户修改过的密钥、URL 和模型名称。
- `token` 缺失或为空时，不自动创建密钥记录；模型仍会出现在目录中，用户可以在设置里自行配置。

`/api/model_provider` 提供模型目录和非密钥默认字段，不会返回 `provider.<model>.token`。默认密钥写入现有模型配置存储后，由既有 `/api/token` 设置流程显示、修改和保存，并继续遵守远程访问的密钥脱敏规则。
