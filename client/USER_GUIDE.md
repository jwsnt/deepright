# CLI 项目使用手册

## 简介

当前目录是多模块 CLI/HTTP 集成工程，主要能力集中在 `module/` 下。

本次已完成并联动更新的核心模块：

- `module/agent`
- `module/skills`
- `module/proxy`
- `module/integration`
- `module/site`

推荐最终使用入口是 `module/integration`，它会把代理服务、站点、定时任务、Connect 能力统一收口到一个主二进制。

## 目录说明

```text
module/
├── skills/        SKILL.md 扫描与解析告警
├── proxy/         独立代理服务与本地接口
├── integration/   最终统一主程序
└── site/          前端单页站点
```

## DeepSeek 语音输入

在 `site` 设置中配置非空 `deepseek` token 后，主输入框下方会显示小尺寸麦克风按钮。悬停会立即提示“长按录音”；按住采集、松开结束，最长 60 秒并按语音配置的截断时长提交分段识别（默认 15 秒）。结果按录音顺序追加到原有输入，全部成功后自动发送；每段最多重试 3 次，失败会停止采集、保留草稿并在虚拟文件系统 tips 提示。

语音请求只经过同源 `/api/asr`，由 `integration` 或 `proxy` 从共享 token store 转发到 DeepSeek。每个成功分段记录一条 `deepseek`/`语音识别` 费用明细；Token 用量页面在查询范围内存在记录时显示“语音”，进入后只展示时间、Agent、模型、用途和耗时。设置页可在“服务地址”左侧打开语音配置，调整 1–60 秒整数截断时长（默认 15 秒）和最多 2 个按键且必须含修饰键的快捷键；快捷键仅在主页面生效，长按录音、释放任意组合键结束。

## 推荐启动方式

优先使用 `integration`：

```bash
cd /path/to/deepright/cli/module/integration
go build -o integration ./
./integration --agent-dir ./agent --site ../site
```

启动后主要入口包括：

- 聊天与本地接口：`http://127.0.0.1:8080`
- 前端站点：`http://127.0.0.1:8080/site/#app`
- 知识库：`http://127.0.0.1:8080/knowledge`
- SKILL 告警：`http://127.0.0.1:8080/skills_warning`
- 已安装应用：`http://127.0.0.1:8080/install_app`

## 本次联动更新

### Soul.md / User.md 自动更新锁定

虚拟文件系统根目录中的 `Soul.md` 或 `User.md`（文件名不区分大小写）支持按 Agent 独立锁定“禁止自动更新”。在预览/编辑页文件名左侧、复制路径按钮右侧点击锁定按钮，或直接点击对应文件图标，确认后即可切换锁定状态；确认框支持“取消”/“确定”，也支持 `Esc` 取消和 `Enter` 确定。解锁时再次点击同一按钮并确认即可。

锁定状态持久化在对应 Agent 目录的 `config.json`：

```json
{
  "soul_update_disable": true,
  "user_update_disable": true
}
```

这两个字段分别对应 `Soul.md` 与 `User.md`，互不影响。锁定只提示服务端不要通过 CLI 自动修改对应文件，不会阻止用户在虚拟文件系统中预览、编辑和手动保存。状态变更只影响后续请求；未锁定时，转发 metadata 中完全省略对应字段。聊天、备忘录定时任务和飞书/邮件等插件消息会在请求生成时实时读取当前 Agent 状态，并按需携带 `soul_update_disable: true` 或 `user_update_disable: true`。

默认规则：新建 Agent 两个文件均为锁定，复制 Agent 后目标 Agent 两个文件均为未锁定；升级前已有且缺少字段的 Agent 按未锁定处理。

- `agent`
  - Agent metadata 中的 `git` 路径改为每次实时探测，不再跟随共享缓存返回旧值
  - Agent metadata 中的 `skills[].compatibility` 兼容字符串和数组两种写法，并统一输出为字符串
- `proxy`
  - `/v1/chat/completions` 注入的 metadata 会自动继承实时 `git`
  - 注入的 `metadata.agents[].skills[].compatibility` 统一为字符串格式
  - 新增 `GET /install_app`
  - `GET /api/plugins/meta` 不再复用插件发现缓存，每次请求都会实时重新扫描插件并读取最新已保存 meta
  - 新增会话级技能目录禁用链路：`GET /api/skills?chatId=...` 按会话过滤技能，`GET /api/files?chatId=...` 返回技能目录禁用状态，`POST /api/skill_state` 切换禁用/恢复
- `integration`
  - `/v1/chat/completions`、`cli/get`、`cli/pub` 以及 cron 执行链路都会继承实时 `git`
  - 最终对外暴露的 `skills[].compatibility` 已统一规范为字符串
  - 新增统一收口接口 `GET /install_app`
  - `GET /api/plugins/meta` 与 `proxy` 保持一致，改为每次请求实时重新扫描插件并读取最新已保存 meta
  - 集成态下同步支持会话级技能目录禁用，服务与站点都通过同一套共享 sqlite 状态工作
- `site`
  - 左上角即时通讯插件入口在页面可见时会每 `30` 秒自动重新请求 `/api/plugins/meta`
  - 自动刷新会同步插件列表变化，并刷新插件入口与扇形按钮的运行状态展示
  - 左侧虚拟文件系统新增技能目录禁用/恢复开关，并补充首次禁用引导

如果只想单独调试代理层，也可以使用 `proxy`：

```bash
cd /path/to/deepright/cli/module/proxy
go build -o proxy ./
./proxy --agent-dir ./agent --site ../site
```

## Skills Warning 链路

这次新增了一条从扫描到前端展示的完整链路：

1. `skills` 每次实时扫描 `SKILL.md`，并支持把解析失败写入 `data` sqlite 的 `skills_warning` 表。
2. `proxy` 提供 `GET /skills_warning` 和 `proxy skills-warning`。
3. `integration` 提供 `GET /skills_warning` 和 `integration skills-warning`，作为统一对外入口。
4. `site` 左侧虚拟文件系统每 `30` 秒轮询一次 `/skills_warning`，并高亮错误路径与错误文件。

## 会话级技能目录禁用链路

这次还新增了一条按会话生效的技能目录禁用链路：

1. `proxy / integration` 会把技能目录禁用状态持久化到共享 sqlite，并按 `chatId` 隔离。
2. `GET /api/files?path=...&chatId=...` 会返回 `hasSkill`、`skillDisabled`、`skillDisabledSelf`、`skillDisabledInherited`。
3. `POST /api/skill_state` 用于切换某个直属包含 `SKILL.md` 的目录在当前会话中的禁用或恢复状态。
4. `GET /api/skills?agentId=...&chatId=...` 会自动过滤被禁用目录及其子孙技能。
5. `site` 左侧虚拟文件系统据此渲染普通态、禁用态和继承禁用态，并在首次真实禁用时播放独立引导。

另外，`SKILL.md` 中的 `compatibility` 现在支持两种写法：

```yaml
compatibility: macOS (Darwin)
```

```yaml
compatibility:
  - macOS (Darwin)
  - zsh shell
```

无论原始写法如何，最终在 `skills / agent / proxy / integration` 的 JSON 输出中都会统一变成：

```json
"compatibility": "macOS (Darwin); zsh shell"
```

告警字段包括：

- `path`：错误 `SKILL.md` 绝对路径
- `reason`：解析失败原因
- `time`：最近一次扫描时间

## 常用命令

`skills`：

```bash
cd /path/to/deepright/cli/module/skills
./skill-scanner ./test-case
./skill-scanner warning-scan --interval 0 ./test-case
./skill-scanner warning-list
```

`proxy`：

```bash
cd /path/to/deepright/cli/module/proxy
./proxy --help
./proxy skills-warning
./proxy skills-warning --refresh --root ./agent
```

`integration`：

```bash
cd /path/to/deepright/cli/module/integration
./integration --help
./integration skills-warning
./integration skills-warning --refresh
```

## 相关手册

详细模块说明请继续查看：

- [skills/USER_GUIDE.md](module/skills/USER_GUIDE.md)
- [proxy/USER_GUIDE.md](module/proxy/USER_GUIDE.md)
- [integration/USER_GUIDE.md](module/integration/USER_GUIDE.md)
- [site/USER_GUIDE.md](module/site/USER_GUIDE.md)
