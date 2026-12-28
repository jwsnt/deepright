# Iteration 20261228-1：邮件账号凭据本机查询

## 第一性原则
+ 仅可以新增/更新/删除email（../..）同目录及其子目录下`的文件和文件夹

## 技术规范
+ 严格遵守整体设计文档：../../../../DESIGN.md
+ 本模块设计文档：../../../DESIGN.md

## 迭代要求
+ Connect介绍：../../../REQUIREMENT.md
+ Connect手册：../../../USER_GUIDE.md
+ 不能破坏现有设计和功能

## 同步代码
+ ../../../../integration/REQUIREMENT.md
+ 所以设计/编译都需要遵守integration的二进制和CLI收口原则

## 重要提示
+ 设计前需要仔细阅读Connect的设计，需要兼容方案
    + Connect介绍：../../../REQUIREMENT.md
+ 严格遵守测试必过集：../../TEST_CASE.md

## 需求介绍

本迭代明确邮件插件账号字段供 Integration 的本机 `env` 命令读取。邮件插件继续通过 Connect 保存既有配置；Integration 使用这些字段为本机自动化提供邮件账号用户名和密码。

- 邮件账号用户名使用 metadata 字段 `email`，密码或授权码使用 `email_password`。
- Integration 执行 `integration env --agent cfg --name email` 时，只有邮件插件 `email` 当前处于已启动状态才返回邮件配置；`--agent` 可省略。
- 已启动且字段非空时，Integration 将 `email` 映射为 `email_address`，并从插件 metadata 读取 `email_pop3`、`email_smtp`、`email_password`，按 `key=value` 一项一行输出。
- 字段未填写或值为空时不输出对应项；邮件插件未启动时四项都不输出，即使已有配置仍保存在 Connect metadata 中。
- 该读取功能不修改邮件插件的配置、启动流程、邮件收发行为或既有 metadata 存储，不新增凭据存储。
- 账号凭据只可通过本机 Integration CLI 查询；远程 Integration 管理请求不得返回凭据。

## 技术细节

- Integration 通过 Connect 插件状态中的 `Started` 判断邮件插件是否启用，只有值为 `true` 才继续读取 `email` 插件 metadata。
- `email_address` 来源于 metadata 字符串 `email`；`email_pop3`、`email_smtp` 和 `email_password` 来源于同名 metadata 字段。仅在去除空白后仍非空时输出，且保留已保存的原值。
- `integration env --agent cfg --name email` 按 `email_address`、`email_pop3`、`email_smtp`、`email_password` 的顺序输出。除这四项以外，不输出白名单、扫描间隔或其他插件 metadata。
- 邮件插件已启动时，未指定 `--name` 的 `integration env --agent NAME` 也在标准环境字段后追加已填写的邮件配置，并按相同顺序以 `key=value` 输出。
- 通过本机管理 HTTP 路由提供服务时，远程请求被拒绝，并设置 `Cache-Control: no-store`；CLI 输出作为查询结果返回，不进入聊天 metadata。
- 若未启动、没有配置或值为空，查询成功但不打印相应的 `key=value` 行；普通 `env` 参数行为保持不变。

## 验收标准

- 邮件插件已启动且四项均填写时，命令按固定顺序输出 `email_address`、`email_pop3`、`email_smtp`、`email_password`。
- 只配置部分字段时只输出非空字段；空字符串、全空白值和未配置字段均被省略。
- 邮件插件未启动时无论配置中是否留有账号信息，命令都不返回邮件配置。
- 普通 `integration env --agent NAME` 在插件已启动时追加非空邮件配置，在插件未启动时保持原有标准字段输出。
- 查询不修改 Connect metadata、不写入新的凭据副本、不将凭据加入聊天 metadata；远程管理请求不能通过该接口读取凭据。

## 相关实现位置

- Integration 查询入口：`../../../../integration/env_cli.go`。
- 邮件插件的账号参数说明：`../../USER_GUIDE.md` 与 `../../../USER_GUIDE.md`。

## 同步代码
+ ../../../email/REQUIREMENT.md
+ 所以设计/编译都需要遵守email的二进制和CLI收口原则

## 编写代码
+ 以Golang编写以上代码，要求：
    + 编译应用名：email
    + 能用开源包的就用开源包
    + 代码简洁，包体积越小越好
+ 作为其他模块可以调用的子模块和可独立运行的CLI命令来编写

## 撰写手册
+ 编写USER_GUIDE.md

## 其他要求
+ REQUIREMENT.md为需求文档，禁止编写
+ 复制至Plugin：../../../../plugins/
