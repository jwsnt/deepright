# 20261216-1 使用说明

## 变更简介

Integration 保持聊天 SSE 中 `metadata.__PROCESS__ = "CHANGE"` 事件及其 JSON array 内容原样转发和记录。SSE 路径不解析变更列表；文件预览与下载仍沿用既有文件 API。

## 职责边界

- SSE 的 metadata、内容片段、事件顺序和结束标记沿用现有聊天转发链路。
- 会话恢复数据保留原始 SSE 事件，供站点重建文件变更列表。
- 站点点击文件名后继续通过现有文件预览/下载 API 访问文件，遵守已有 Agent/workspace 路径规则。
- 本迭代没有新增 Integration 端点或配置项。
