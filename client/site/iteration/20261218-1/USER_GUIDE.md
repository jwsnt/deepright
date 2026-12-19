# 20261218-1 使用说明

## 选择 Thinking 强度

在居中聊天、备忘录、飞书或邮件的 Thinking 开关处开启 Thinking 后，会先显示强度选择面板。选择 `low`、`medium` 或 `high` 后，再选择是否开启目标校验。

- 在强度面板点击“取消”，Thinking 保持关闭。
- 在目标校验面板点击“取消”，Thinking 保持开启，目标校验关闭。
- 在目标校验面板点击“确认”，Thinking 和目标校验都开启。
- 关闭 Thinking 会同时关闭目标校验；已选强度保留供下次开启使用。

## 会话与请求

居中聊天按会话保存 reasoning_effort。切换会话后每个会话保留自己的强度；旧会话或无效存档值按 `medium` 处理。聊天请求将强度放在 `metadata.reasoning_effort`，与 `metadata.thinking` 同级。合法值为 `low`、`medium`、`high`。

备忘录、飞书和邮件入口在创建任务或发起插件请求前也提供相同的强度选择和目标校验步骤。弹层会依据入口位置和可用宽度调整，确保选择项和按钮可见。
