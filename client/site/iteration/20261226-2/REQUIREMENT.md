# Iteration 20261226-2：URL query 自动发送、会话选择与 TID 去重

## 第一性原则

带 query 的 URL 是一次有来源标识的聊天提交：Site 必须把 query 发送到指定或页面打开时默认的 Agent + Chat，并确保全局 tid 最多处理一次。验证失败时不得登记；一旦开始发送或成功入队，即使后续请求失败也视为已处理。

## 需求

### URL 参数与读取

- 支持从页面 URL 的 search 部分和 #app fragment 读取 query、agent、chat、tid、create。fragment 中同名参数优先于 search 参数。
- 典型地址：

~~~text
http://localhost:57896/site/#app&query=你好&tid=xxx
~~~

- query 通过 UTF-8 URL 解码，可包含中文。
- 没有 query 时不触发自动发送，页面沿用现有逻辑。
- 出现 query 时 tid 必填且去除首尾空白后不能为空；query 去除首尾空白后不能为空。
- agent、chat 可选。没有 agent/chat 时分别使用页面打开时捕获的默认 Agent 和默认 Chat。
- `create` 可选；只有值为 `force` 时有效。出现 `create` 但值不是 `force`（包括空值）时显示“参数错误”，不发送、不入队、不登记 tid。
- 未提供 `create` 时沿用原有 Chat 选择和会话数量限制。
- `create=force` 时强制确保指定 Chat 可用，并绕过 10 个会话数量限制：若指定 ID 已存在，则复用；若已存在但不在会话展示列表中，则将其重新加入列表并展示；若不存在，则按用户提供的原 ID 创建，不替换或改写该参数。没有提供 chat 时新建一个会话。
- 对被转义的 fragment 分隔符也要兼容，例如 Markdown 链接产生的 \& 或 %5C&。
- 必须同时处理首次加载和已打开 Site 中的同页 hashchange。后者只变化 fragment、不触发完整页面加载，不能被 hash 锁定逻辑清除 query 或其余参数。

### Agent 和 Chat 选择

- URL 提供 agent 时，检查它是否存在；匹配时大小写不敏感。不存在时居中提示错误，不发送、不入队、不登记 tid。
- 没有 agent 时使用页面打开时默认 Chat 绑定的 Agent；若未绑定，则使用页面打开时的默认 Agent。
- URL 提供 chat 时且未提供 `create=force`：已存在则复用；不存在则按指定 ID 创建，并遵守最多 10 个会话的限制。
- 没有 chat 时使用页面打开时默认 Chat；没有可用默认 Chat 时创建新会话并遵守同一数量上限。
- `create=force` 搭配已存在但未展示的 chat ID 时，将该 ID 加回会话列表并展示；ID 不存在时按原 ID 创建。此参数不改写用户提供的 chat ID；未提供 chat ID 时创建新会话。
- 如果指定 ID 在页面本地没有会话数据或没有可展示消息，按“恢复历史会话”相同的本地会话登记、切换会话与现有历史恢复流程恢复服务端历史，再发送 URL query；恢复失败时提示错误，不发送 query、不登记 `tid`。这包括用户此前从页面删除了该 ID、但服务端仍保存历史的情况。
- `create=force` 创建新会话时跳过 10 个会话上限；常规 URL 创建和手动新建仍遵守上限。
- 如果 URL 指定 Agent 与复用 Chat 当前绑定不一致，将 Chat 绑定切换为 URL 指定 Agent 后发送。

### 设置中的 URL 会话说明

- 在设置标题栏的系统环境变量图标右侧增加 URL 图标。
- 点击后显示适配暖色和冷色主题的说明浮层，只用 `query=你好`、`tid=xxx` 动画演示 URL 参数，不展示模拟会话页面。
- 浮层以表格说明 `query`、`tid`、`agent`、`chat`、`create` 的必填状态及作用；动画与表格当前讲解的参数同步高亮。

### 自动发送、待发送队列与 TID

- Site 可在 Agent、Chat 校验前执行 checkOnly=true 的只读重复预检；该检查不登记 tid。
- Agent、Chat 和容量校验成功后，Site 才能正式登记 tid，并在开始发送前检查登记结果。
- 若目标 Chat 正忙或正在分发消息，将 query 放入该 Agent + Chat 的现有待发送队列，并遵守队列最多 10 条的限制。
- 只有成功开始发送或成功入队后，才正式调用 /api/url_query/claim 登记 tid。失败的校验、达到容量上限或入队失败不得登记。
- 发送场景必须在请求分发前登记；队列场景必须先确认队列项创建成功，再登记。重复或登记失败时不得继续发送/出队。
- 登记成功后，即使模型调用失败、取消或断开，也保留 tid 处理记录。
- Site 本地用户消息保存 urlQueryTid，并在聊天请求 metadata 中添加 url_query_tid。

### 重复提交和错误提示

- 已存在的 tid 显示居中“重复提交”提示，不再发送或入队。
- 重复提示持续 3 秒后移除 URL search 与 #app fragment 中的 query、agent、chat、tid、create 参数并刷新页面；其他 URL 参数（如 v）保留。
- 重复提示的小字只显示刷新倒计时，例如“2 秒后自动刷新”。
- 缺少 tid、空 query、无效 create 参数、不存在的 Agent、会话数量或待发送队列达到上限等错误均显示居中提示，不登记失败请求。
- 普通 URL 创建会话触及上限时，提示标题为“会话已达上限”，内容为“无法创建会话”。
- URL 请求通过同源 POST /api/url_query/claim 访问服务端。提供 Site 的服务必须实现此端点；当前 Proxy 路由需要补齐与 Integration 一致的接口。

## 技术方案

- 使用 URLSearchParams 解析 search 与 fragment；统一识别 #app、#app& 和 #app? 形式，并清理由外部链接编码产生的反斜杠分隔符。
- hash 锁定逻辑遇到 URL 自动发送参数时保留完整 fragment；hashchange 时重新解析当前 URL 并进入同一处理流程。
- 页面初始化时保存默认 Agent 和默认 Chat 快照，供没有 agent/chat 的请求使用。
- 复用现有 switchChat、createNewChat、队列和 sendCenterMessage 流程，不另建消息执行通道。
- 重复预检使用 checkOnly=true；真正开始发送或队列接收成功后调用正式 claim。服务端以 SQLite 全局 tid 主键提供跨页面、跨 Agent、跨 Chat 的原子去重。
- 重复错误走 3 秒计时器；正常错误按现有错误通知生命周期显示。

## 验收标准

- 首次加载 URL 与已打开页面发生 hashchange 两种情况，都能保留并处理 query、agent、chat、tid。
- URL hash 含 UTF-8 percent-encoded 中文 query 时，聊天内容解码正确。
- 缺少 tid、空 query、无效 create 参数、无效 Agent、普通 URL 创建时会话数达到 10、队列达到 10 时显示错误，且没有正式登记 tid。
- 指定 Agent 与 Chat 正常复用；指定不存在的 Chat 能在上限允许时按指定 ID 创建；Agent 不同时正确重绑。
- `create` 缺失时行为不变；`create` 为非 `force` 值时显示参数错误；`create=force` 在上限外创建指定 ID 的新会话，并复用或重新展示同 ID 的已有会话。
- 页面删除过的 ID 通过 `create=force` 重新使用时，先恢复服务端已有历史，再发送 query；若历史恢复失败，则 query 不发送且 `tid` 不登记。
- URL 创建会话触及普通 10 个会话上限时显示“会话已达上限 / 无法创建会话”；强制创建跳过上限。
- Chat 忙时请求进入该 Chat 的队列，空闲时直接开始发送；已达队列上限时不登记。
- 正式发送或成功入队后，tid 在服务端共享 SQLite 全局登记；重试同一 tid 不再发送。
- 重复提示文案仅显示“X 秒后自动刷新”；倒计时结束后清除 query、agent、chat、tid、create 五个 URL 参数并刷新。
- 没有 query 的 URL 不改变既有页面流程。

## 相关实现位置

- site/index.html：URL 参数解析、hashchange/hash 锁定、Agent/Chat 选择、发送/排队、错误及重复提交提示。
- Integration：/api/url_query/claim 的全局 TID 检查与登记。
- Proxy：Proxy 承载 Site 时的同源 claim API 兼容和聊天 metadata 透传。
