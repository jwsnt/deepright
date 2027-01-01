### 第一性原则
+ 仅可以新增/更新/删除 `cli-get`（`../../`）目录及其子目录下的文件和文件夹。

### 技术规范
+ 严格遵守整体设计文档：../../../DESIGN.md
+ 本模块设计文档：../../DESIGN.md

### 迭代要求
+ Cli-Get介绍：../../REQUIREMENT.md
+ Cli-Get手册：../../USER_GUIDE.md
+ 不能破坏现有设计和功能

### 同步代码
+ ../../../integration/REQUIREMENT.md
+ 所以设计/编译都需要遵守integration的二进制和CLI收口原则

### 需求介绍

统一 Integration 内嵌 cli/get 的低功耗系数配置位置，并明确新增 HTTP 超时和预热功能与 cli/get 轮询链路的边界。

+ 低功耗系数从 thread.low_power 移到 config/config.json 顶层 low_power；thread 只保留 worker 和 queue。
+ 在 Linux 上启用 --low_power 时，worker、任务队列及结果回传队列均按 max(1, ceil(基础值 × low_power)) 计算。系数有效范围为 0 到 1。
+ /cli/get 仍使用已有的长轮询、失败等待、任务执行与 /cli/pub 回传流程。新增 http.timeout.read 是 SSE 响应的连续无数据超时，不得将它用作 /cli/get 长轮询的总超时。
+ 独立 cli-get 二进制已有的 HTTP 参数保持既有行为；本次 Integration 的 --connect_timeout、--read_timeout 和 HTTP 预热参数属于 Integration 服务启动配置。

### 技术细节

+ config/config.json 中 low_power 是顶层数值配置，thread.worker 与 thread.queue 提供普通模式基数；--low_power 是启用开关，不取代 low_power 系数。
+ 低功耗容量在启动时计算，worker、任务队列和结果回传队列的结果最少为 1。显式启动参数覆盖相应基础值后再应用低功耗计算。
+ Integration 内嵌 cli/get 使用 Integration 的连接超时设置；http.timeout.read 只约束聊天、模型测试和定时任务 SSE 的连续无数据间隔，不截断 /cli/get 长轮询。cli/get 的 http_timeout、http_socket_timeout 和 idle_timeout 继续分别控制原有总超时、响应头等待和空闲连接时长。
+ HTTP 预热连接池服务于 Integration 的聊天代理，不替代独立 cli-get 二进制原有的客户端连接池和启动参数。
+ http.warmup.connection 的低功耗缩放由 Integration HTTP 连接管理器执行，不改变 cli/get 心跳协议或任务队列行为。

### 验收标准

+ config/config.json 能从顶层读取 low_power；thread.low_power 不再作为系数来源。
+ Linux 上 Integration 启用 --low_power 后，worker、任务队列和结果回传队列按系数缩减并且容量至少为 1；普通模式使用配置基数。
+ /cli/get 长轮询在没有任务时仍可按原机制等待和重试，不受 SSE read idle timeout 截断。
+ 独立 cli-get 的既有启动参数和请求协议不因 Integration 的新增 HTTP 配置而变化。

### 撰写手册

+ 更新本目录 USER_GUIDE.md，说明顶层 low_power 与 --low_power 的关系、容量计算方式，以及 Integration SSE 超时和独立 cli-get HTTP 参数的边界。

### 相关实现

+ ../../../integration/main.go：Integration 启动配置、低功耗容量计算和 cli/get 运行时。
+ ../../../integration/http_read_timeout.go：SSE 连续无数据超时。

### 其他要求
+ REQUIREMENT.md 为需求文档，禁止记录实现过程。
