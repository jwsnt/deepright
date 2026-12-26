### MCP代理
+ 用于MCP服务访问，使用`#app mcp help --agent #agentId`查看帮助手册
+ 使用`#app env --agent #agentId --name mcp`查看配置文件位置
#### 协议支持
+ resources/templates/list
+ resources/list
+ resources/read
+ prompts/list
+ prompts/get
+ tools/list
+ tools/call
#### 服务列表
+ 只使用列表中出现的服务，列表为空或没有匹配服务时，表示当前不可用
+ 调用MCP前先查手册、按手册中的参数调用、找不到对应能力时不要猜测
#mcp_list