### 第一性原则
+ 本迭代 Integration 文档和改动限于 integration 模块目录及其子目录。

### 技术规范
+ 遵守整体设计文档 ../../../DESIGN.md 和 Integration 模块设计文档 ../../DESIGN.md。
+ Integration 继续统一承载站点、Proxy 与 Connect 的 HTTP 能力，不新增独立管理服务。
+ Integration 负责聊天请求元数据的兼容透传及备忘录任务强度的持久化、执行。

### 需求介绍
+ Integration 启动时读取应用资源目录 `config/config.json` 中的 `provider`，缓存模型目录默认信息，并以其中每个 key 作为可配置模型名称。
+ provider key 必须保留，即使 value 为空、不是对象或没有任何非空模型默认字段；目录接口不得凭空增加配置文件中不存在的模型。
+ `provider.<model>.token` 是该模型的默认密钥。非空 token 配置要求 Integration 在启动时检查当前模型配置存储：
    + 没有该模型的任何已有记录时，创建记录并写入默认 token、`__url`、`__model`、`__model_fast`、`__model_thinking`、`__model_multi_input` 和 `__model_multi_output`。
    + 已存在该模型记录时，保留现有 token、模型字段和清空状态，不得用启动配置覆盖；用户已修改的配置在重启后继续生效。
    + `token` 缺失、非字符串或去除空白后为空时，不创建模型密钥记录；provider key 仍须出现在目录中。
+ provider 配置只在启动时读取。修改后重启应用才生效；启动默认值不得在每次 `/api/token` 读取或聊天请求时重复写入。
+ `/api/model_provider` 只返回模型目录及非密钥默认参数，不得返回 `provider.<model>.token`。

### 技术方案
+ 从同一份启动配置分别生成对外 provider 目录和仅服务端使用的默认 token 配置；目录白名单包含 URL/模型字段，不含 `token`。
+ Integration 初始化共享 SQLite 模型表后，在开始服务请求前按归一化模型名检查已有记录。对无记录且默认 token 非空的模型，以原子化的“仅插入缺失项”方式写入默认配置；对已有记录不执行更新或删除。
+ 检查已有配置时须兼容模型名称归一化和大小写别名，避免把同一模型的历史记录误判为缺失并再创建一条默认记录。
+ 新初始化记录使用 `provider.<model>` 中的默认 token 和字符串配置字段。密钥不得进入 `/api/model_provider` 响应、普通日志或聊天任务元数据；现有 `/api/token` 的密钥读取行为保持不变。
+ Site 通过 `/api/model_provider` 加载目录，并通过既有 `/api/token` 读取和保存 token_store 配置；现有权限校验、远程 token 脱敏和模型请求 metadata 规则保持不变。

### 验收行为
+ 启动后 `/api/model_provider` 返回所有 provider key，包括值为空的 key；响应不含任何 provider token。
+ 新增 provider 模型若有非空 token 默认值且存储中无该模型记录，首次读取设置时可看到该默认配置。
+ 对已有模型记录，启动不会更改记录中的 token、URL、各模型字段或自定义清空状态。
+ 没有默认 token 的模型仍出现在目录中，但不会仅因目录存在而自动创建密钥记录。
+ 修改 `config.json.provider` 后，当前运行实例继续使用启动时缓存；重启后新目录生效，既有 token_store 配置仍优先于新的默认值。
+ 默认 token 仅写入既有模型配置存储；模型目录响应及无关的任务、聊天持久化数据不得包含密钥。

### 撰写手册
+ 在同目录 USER_GUIDE.md 说明启动读取、默认配置初始化、已有配置优先和密钥保护规则。

### 其他要求
+ 本文件描述需求、接口边界和验收行为，不记录代码实施过程。
