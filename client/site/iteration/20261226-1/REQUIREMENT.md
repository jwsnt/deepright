# Iteration 20261226-1：设置页系统环境变量浮层

## 第一性原则

在共用设置面板中提供清晰、可撤销的系统环境值编辑入口。用户自定义值只覆盖相同字段，保存后持久化并立即用于后续 Integration、Proxy 和 MCP 请求；取消编辑不产生持久化副作用。

## 需求介绍

- 在设置面板标题栏中，于复制 deviceId 的图标右侧新增系统环境变量图标。
- 点击图标后打开环境变量浮层；浮层属于设置面板内的子面板，编辑完成或取消后返回设置主面板。
- 管理 language（系统语言）、region（国家/地区）、brand（系统品牌）、model（系统型号）、timezone（时区）五项自定义值。
- region 是可填写任意文本的国家/地区名称或代码；language、brand、model 自定义值仅允许 ASCII 英文字母和数字。timezone 使用有效的 IANA 时区标识，例如 Asia/Shanghai，不使用 CST 等缩写。空值仍表示清除对应覆盖。
- 通过“+ 添加变量”添加尚未显示的属性；每项可编辑和删除。每个属性最多出现一次。
- 浮层展示启动检测值作为输入提示；用户只录入覆盖值，不需要把系统默认值复制进输入框。
- 保存时持久化所有非空输入值并覆盖旧的自定义集合。删除或留空并保存代表清除该项自定义值，恢复使用启动时检测值。取消、关闭按钮或点浮层背景均丢弃未保存草稿。
- 保存成功后关闭浮层并返回设置面板；保存失败时保留浮层和草稿并显示错误，允许用户继续处理。
- language、region、brand、model、timezone 的最终取值和请求转发由 Integration 与 Proxy 负责；前端只管理用户自定义覆盖，不探测或推断系统值。

## 接口边界

- 浮层使用当前 Integration 或 Proxy 的同源 GET/PUT /api/system_environment 接口。
- GET 返回 detected、overrides、effective；界面以 overrides 初始化编辑草稿，并以 detected 展示缺省值提示。
- PUT 以 JSON 对象整体替换五项覆盖值。界面只提交非空的 language、region、brand、model、timezone 属性；未提交属性用于清除旧覆盖。region 接受任意字符串；language、brand、model 非空值只能包含 ASCII 英文字母和数字；timezone 必须是有效的 IANA 时区标识。
- 保存成功后服务返回更新后的设置结构。允许字段仅有 language、region、brand、model、timezone。

## 验收行为

- 系统环境图标位于 deviceId 复制图标右侧，具有可识别的标题和辅助标签。
- 初次打开时展示当前自定义项；未自定义项可通过“+ 添加变量”添加。
- 删除单项并保存后，该项自定义值被清除；取消或关闭不保存任何改动。
- 保存成功后返回设置主面板；保存失败时草稿仍在浮层内且有错误提示。
- 浮层不提供 sandbox_path 或其他环境属性，不自行决定模型请求、MCP 请求头的取值。
