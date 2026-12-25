### 第一性原则
+ 本迭代文档和 Proxy 模块改动限于 proxy 模块目录及其子目录。

### 技术规范
+ 遵守整体设计文档 ../../../DESIGN.md 和 Proxy 模块设计文档 ../../DESIGN.md。
+ 保持既有聊天转发、SSE 响应和服务地址合同。

### 需求介绍
+ 模型配置目录由应用的 `config/config.json.provider` 定义；Site 只允许用户新增目录中存在的模型。
+ Proxy 继续通过既有模型配置存储读取 token、URL 和模型能力字段，并按请求中的模型名称查找对应记录；不得根据另一个模型的配置进行回退。
+ provider key 被从配置中移除时，Site 隐藏该模型，但不能因此删除 Proxy 的 `token_store` 记录。重新加入同名 key 后，保存的配置仍可复用。
+ provider 中的默认 token 和模型字段由 Integration 启动初始化到当前应用的模型配置存储。Proxy 的聊天转发和模型配置接口不得反复以启动默认值覆盖已保存的配置。

### 技术方案
+ 不新增 Proxy HTTP/CLI 参数或模型目录接口；模型目录及配置文件缓存由 Integration 的 `/api/model_provider` 提供。
+ `/api/token` 继续管理模型配置记录；单条记录以归一化后的模型名为键，包含 `token`、`__url`、`__model`、`__model_fast`、`__model_thinking`、`__model_multi_input`、`__model_multi_output` 与清空状态。
+ `/v1/chat/completions` 按请求 `model` 查找该模型的当前配置，沿用现有认证和非空模型元数据注入规则。
+ 目录变化与记录生命周期分离：隐藏模型不等于删除配置。仅用户显式执行删除模型操作时，才能按既有接口删除对应持久化记录。
+ `provider.token` 是默认密钥来源；不得通过模型目录接口或聊天响应回传配置文件中的默认密钥。`/api/token` 继续使用既有请求与响应格式。

### 验收行为
+ 某模型配置存在于 `token_store` 时，Proxy 请求使用该模型本身的 token 和模型参数；其他模型的记录不参与匹配。
+ provider key 从目录移除后，Proxy 不因目录变化自动删除记录；模型重新加入后原记录仍可读取。
+ 用户通过既有模型配置接口修改后的值在后续请求中生效，不被 `config.json` 默认值重置。
+ Proxy 对外接口、聊天 SSE 格式、认证和模型元数据注入兼容既有行为。

### 撰写手册
+ 在同目录 USER_GUIDE.md 说明 Proxy 与模型目录、默认值初始化及持久化模型配置之间的职责边界。

### 其他要求
+ 本文件记录需求、兼容合同、边界和验收行为。
