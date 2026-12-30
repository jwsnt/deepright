# Iteration 20261230-1：设置“全面记忆”全局开关

## 第一性原则

“全面记忆”是应用级开关，控制后续发往模型服务的记忆过滤行为。界面变更必须先经过二次确认，且只有点击设置浮层的“保存”才真正更新全局值。真正发请求时由 Proxy/Integration 按已保存值注入 metadata，Site 不在单条聊天或任务草稿中固化此开关。

## 需求

### 设置入口和确认

- 在设置浮层底部，将“全面记忆”勾选框放在“新手引导”右侧，沿用新手引导开关的方框与文字样式。
- 从关闭状态点击“全面记忆”时，收起设置表单并展开居中的二次确认浮层。提示文案为：`开启后将不再过滤噪音记忆`；提供 `确认` 和 `取消` 按钮。
- 点击 `确认` 后关闭确认浮层、重新展开设置浮层，并将“全面记忆”设为已勾选的待保存草稿。此时不得写入持久设置，也不得提前影响模型请求。
- 点击 `取消` 后关闭确认浮层、重新展开设置浮层，保持未勾选。点击确认浮层以外区域按取消处理，并同样返回设置浮层。
- 从开启状态点击开关时，将其改为未勾选的待保存草稿；关闭不需二次确认。
- 确认/取消设置浮层时，所有未保存的“全面记忆”改动都必须丢弃；点击设置浮层的 `保存` 后才提交更改。

### 全局保存与服务端行为

- 开关为应用全局状态，不随 Agent、Chat、备忘录任务、飞书或邮件连接分别设置。
- 打开设置浮层时，从 `GET /api/profile_parity` 读取已保存状态并显示。读取过程中禁用该开关；读取失败时保持禁用并显示错误提示，避免以默认值覆盖未知的已保存设置。
- 保存设置时，仅在草稿值与已保存值不同的情况下，调用 `POST /api/profile_parity`，请求体为 `{"enabled": true|false}`。保存成功后全局设置生效；保存失败时显示错误并保留设置浮层及草稿，供用户重试。
- 远程只读访问时不可修改该全局开关。
- 启用后，Proxy/Integration 在后续聊天、备忘录以及飞书、邮件服务端请求的 metadata 中写入布尔值 `profile_parity: true`，与 `profile_commit` 平级；关闭后省略该字段。任务执行使用当时的已保存全局值。

## 技术方案

- 在设置浮层 footer 的 `.settings-actions-left` 中，于 `settingsOnboardingToggle` 后增加 `settingsProfileParityToggle`，方框状态和 `aria-pressed` 由草稿状态渲染。
- `loadSettingsProfileParity()` 在每次打开设置时读取 `/api/profile_parity`；`settingsProfileParityLoaded` / `settingsProfileParityLoadFailed` 控制开关是否可操作和读取失败提示。
- `settingsProfileParityDraftEnabled` 只保存本次设置浮层中的待保存状态。打开设置时以服务端返回值初始化；`closeSettings()` 清除草稿并关闭二次确认浮层。
- `toggleSettingsProfileParityEnabled()` 在开启时调用 `openSettingsProfileParityConfirm()`；`resolveSettingsProfileParityConfirm()` 对确认/取消统一收起浮层并恢复设置表单，确认只将草稿设为 `true`。
- `saveSettingsAsync()` 在设置校验及其它设置保存流程中提交变更；只有服务端保存成功后才更新前端的当前已保存状态。取消设置不会调用保存接口。
- 持久状态由 Proxy/Integration 共用应用设置数据库保存；请求 metadata 注入在服务端请求派发路径完成，而非仅在当前浏览器注入，确保定时和 Connect 任务也跟随全局状态。
- 二次确认是设置浮层内部子浮层：展开时隐藏/收起设置表单；关闭后恢复表单。支持现有浅色和深色主题。

## 验收标准

- 设置 footer 中“全面记忆”紧邻显示在“新手引导”右侧，并准确呈现已保存的开关状态。
- 首次从关闭切换到开启时，设置表单收起并显示指定提示；确认后仅勾选待保存草稿，取消后保持未勾选；两种操作都会重新展开设置。
- 对开启状态取消设置，或对确认开启后的草稿取消设置，重开设置后都显示原来已保存状态。
- 点击 `保存` 才更新全局设置；保存成功后后续服务端请求采用新状态，保存失败不丢失草稿且不谎报生效。
- 关闭时请求完全省略 `profile_parity`，开启时请求 metadata 中该键为布尔 `true`，与 `profile_commit` 平级。
- 该行为覆盖居中对话、备忘录、飞书和邮件请求，且任务在创建后、执行前切换开关时按照执行时最新的已保存值处理。
- 读取全局状态失败或处于远程只读访问时，用户不能通过未加载默认值意外覆盖该设置。

## 相关实现位置

- `site/index.html`：设置 footer 的全面记忆开关、确认浮层、读取/保存 API 调用及草稿状态管理。
- `proxy/iteration/20261230-1/REQUIREMENT.md`：Proxy 持久化与请求 metadata 注入。
- `integration/iteration/20261230-1/REQUIREMENT.md`：Integration 持久化与请求 metadata 注入。
