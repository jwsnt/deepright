# 20261216-1 使用说明

## 变更简介

Proxy 继续透明转发聊天 SSE。`metadata.__PROCESS__ = "CHANGE"` 事件和其中的文件变更 JSON array 不会被改写或合并进普通 assistant 文本。

## 职责边界

- 事件顺序、metadata、delta.content 和流结束标记遵循现有 SSE 转发合同。
- Proxy 不解析变更列表，不提供文件预览或下载接口。
- 站点负责呈现变更列表；文件读取复用 Integration 提供的现有文件 API。
- 本迭代不新增 Proxy API、地址或配置项。
