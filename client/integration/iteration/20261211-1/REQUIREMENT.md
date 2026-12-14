### 第一性原则
+ 本迭代 Integration 文档和改动限于 integration 模块目录及其子目录。

### 技术规范
+ 遵守整体设计文档 ../../../DESIGN.md 和 Integration 模块设计文档 ../../DESIGN.md。
+ Integration 继续统一承载站点、Proxy 与 Connect 的 HTTP 能力，不要求用户单独启动新的管理服务。
+ 本地 Java 服务的生命周期由 Integration 管理。ASR 转发仍复用 Integration 已有共享 token store 和 HTTP 客户端配置。

### 需求介绍
远程访问默认以只读方式展示设置。合作模式开启后，远程用户可以编辑配置、配置服务地址，并可通过界面的小眼睛查看已保存模型的真实密钥。

### 技术方案
Integration 在启动时从主程序静态配置 `config/config.json` 的 `cooperation.config` 读取合作模式，缺省为 `false`。`integration serve` 和后台 `integration start` 都支持 `--cooperation_config=true|false`；显式参数覆盖 JSON 值，并由后台启动器传递给服务进程。

新增同源 `GET /api/cooperation`，仅返回当前进程生效的布尔值，不返回配置文件内容。Site 启动时读取该接口。Integration 在 `/api/token`、`/api/config`、`/api/model/test`、`/api/plugins/config`、`/api/host` 和运行时访问模式设置等配置入口按本机访问或合作模式判定权限。合作模式关闭时，远程 token 响应脱敏；开启时，配置接口返回真实 token，供设置面板的密码显示控件使用。插件启停、本地服务生命周期和命令执行继续使用原有本机访问限制。切换为单机模式后，Integration 会按既有行为阻断所有后续远程 HTTP 访问。该功能不改变 Proxy 的转发和服务地址接口。

### 验收行为

- JSON 中 `cooperation.config` 缺失或为 `false` 时，受远程限制的设置保持只读，配置写入接口拒绝远程写入。
- `cooperation.config=true` 时，远程站点可使用模型、Agent、插件配置和服务地址编辑入口；当前仍处于协作访问模式时，也可读取和修改运行时单机/协作访问模式。切换为单机模式后，后续远程访问会被阻断。插件启停和命令执行仍受本机访问限制。
- 合作模式关闭时，远程模型配置读取和保存响应不返回真实密钥；开启时响应可包含真实密钥。提交脱敏占位值不能覆盖数据库中的真实密钥。
- 显式传入 `--cooperation_config=true|false` 后，运行时采用该值，不受 JSON 值影响。
- 远程只读提示文案为“远程访问时配置隐藏”；只读状态不展示重置、清空和保存操作，取消按钮仍可关闭设置面板。

### 撰写手册
同步更新本目录的 USER_GUIDE.md，记录协作配置来源、启动参数优先级、端点合同、端口规则、资源路径、启动器和日志位置。

### 其他要求
本文件描述需求、边界、接口和验收行为，不记录代码实施过程。
