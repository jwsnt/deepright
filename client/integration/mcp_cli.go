package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func runIntegrationMCPCLI(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printIntegrationMCPHelp(stdout)
		return 0
	}
	if len(args) > 0 {
		switch args[0] {
		case "list":
			return runIntegrationMCPListCLI(args[1:], stdout, stderr)
		case "help":
			if len(args) == 2 && args[1] == "list" {
				printIntegrationMCPListHelp(stdout)
			} else {
				printIntegrationMCPHelp(stdout)
			}
			return 0
		}
	}
	if hasHelpFlag(args) {
		printIntegrationMCPHelp(stdout)
		return 0
	}
	fs := flag.NewFlagSet("integration mcp", flag.ContinueOnError)
	fs.SetOutput(stderr)
	method := fs.String("method", "", "MCP method: tools/list, prompts/list, resources/list, or tools/call")
	param := fs.String("param", "", "JSON object containing MCP method params")
	server := fs.String("server", "", "configured MCP server name from mcp.json")
	agent := fs.String("agent", "", "Agent directory name under the Agent root")
	agentDir := fs.String("agent-dir", "", "Agent root directory; defaults to Integration configuration")
	fs.Usage = func() { printIntegrationMCPHelp(stderr) }
	if err := fs.Parse(args); err != nil {
		return 2
	}
	agentSpecified := false
	fs.Visit(func(parsed *flag.Flag) {
		if parsed.Name == "agent" {
			agentSpecified = true
		}
	})
	if agentSpecified && strings.TrimSpace(*agent) == "" {
		fmt.Fprintln(stderr, "mcp: --agent must not be empty")
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(stderr, "mcp: unexpected positional arguments")
		return 2
	}
	if strings.TrimSpace(*method) == "" {
		fmt.Fprintln(stderr, "mcp: --method is required")
		return 2
	}
	if strings.TrimSpace(*server) == "" {
		fmt.Fprintln(stderr, "mcp: --server is required")
		return 2
	}
	params := json.RawMessage(*param)
	if len(params) > 0 && !json.Valid(params) {
		fmt.Fprintln(stderr, "mcp: --param must be valid JSON")
		return 2
	}
	resolvedAgentDir, err := resolveIntegrationMCPCLIExplicitAgentDir(*agentDir)
	if err != nil {
		fmt.Fprintf(stderr, "mcp: resolve --agent-dir: %v\n", err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	request := integrationMCPCallRequest{
		Method:   strings.TrimSpace(*method),
		Server:   strings.TrimSpace(*server),
		Params:   params,
		Agent:    strings.TrimSpace(*agent),
		AgentDir: resolvedAgentDir,
	}
	result, usedApp, err := callIntegrationMCPApp(ctx, request)
	if !usedApp {
		result, err = callIntegrationMCPDirect(ctx, request.Agent, request.AgentDir, request.Server, request.Method, params)
	}
	if err != nil {
		fmt.Fprintf(stderr, "mcp: %v\n", err)
		return 1
	}
	if _, err := stdout.Write(result); err != nil {
		fmt.Fprintf(stderr, "mcp: write result: %v\n", err)
		return 1
	}
	if _, err := io.WriteString(stdout, "\n"); err != nil {
		fmt.Fprintf(stderr, "mcp: write result: %v\n", err)
		return 1
	}
	return 0
}

func runIntegrationMCPListCLI(args []string, stdout, stderr io.Writer) int {
	if hasHelpFlag(args) {
		printIntegrationMCPListHelp(stdout)
		return 0
	}
	fs := flag.NewFlagSet("integration mcp list", flag.ContinueOnError)
	fs.SetOutput(stderr)
	agent := fs.String("agent", "", "Agent directory name under the Agent root")
	agentDir := fs.String("agent-dir", "", "Agent root directory; defaults to Integration configuration")
	fs.Usage = func() { printIntegrationMCPListHelp(stderr) }
	if err := fs.Parse(args); err != nil {
		return 2
	}
	agentSpecified := false
	fs.Visit(func(parsed *flag.Flag) {
		if parsed.Name == "agent" {
			agentSpecified = true
		}
	})
	if agentSpecified && strings.TrimSpace(*agent) == "" {
		fmt.Fprintln(stderr, "mcp list: --agent must not be empty")
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(stderr, "mcp list: unexpected positional arguments")
		return 2
	}
	resolvedAgentDir, err := resolveIntegrationMCPCLIExplicitAgentDir(*agentDir)
	if err != nil {
		fmt.Fprintf(stderr, "mcp list: resolve --agent-dir: %v\n", err)
		return 1
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	request := integrationMCPCallRequest{
		Method:   "mcp/list",
		Agent:    strings.TrimSpace(*agent),
		AgentDir: resolvedAgentDir,
	}
	result, usedApp, listErr := callIntegrationMCPApp(ctx, request)
	if usedApp {
		if listErr == nil {
			var response struct {
				Servers json.RawMessage `json:"servers"`
				Error   string          `json:"error"`
			}
			if err := json.Unmarshal(result, &response); err != nil {
				fmt.Fprintf(stderr, "mcp list: decode Integration response: %v\n", err)
				return 1
			}
			if len(response.Servers) > 0 && string(response.Servers) != "null" {
				result = response.Servers
			} else {
				result = nil
			}
			if strings.TrimSpace(response.Error) != "" {
				listErr = errors.New(response.Error)
			}
		}
	} else {
		servers, err := listIntegrationMCPDirect(ctx, request.Agent, request.AgentDir)
		listErr = err
		if servers != nil || listErr == nil {
			result, err = json.Marshal(servers)
			if err != nil {
				fmt.Fprintf(stderr, "mcp list: encode result: %v\n", err)
				return 1
			}
		}
	}
	if result != nil {
		var indented bytes.Buffer
		if err := json.Indent(&indented, result, "", "  "); err != nil {
			fmt.Fprintf(stderr, "mcp list: encode result: %v\n", err)
			return 1
		}
		result = indented.Bytes()
	}
	if result != nil {
		if _, err := stdout.Write(result); err != nil {
			fmt.Fprintf(stderr, "mcp list: write result: %v\n", err)
			return 1
		}
		if _, err := io.WriteString(stdout, "\n"); err != nil {
			fmt.Fprintf(stderr, "mcp list: write result: %v\n", err)
			return 1
		}
	}
	if listErr != nil {
		fmt.Fprintf(stderr, "mcp list: %v\n", listErr)
		return 1
	}
	return 0
}

func resolveIntegrationMCPCLIExplicitAgentDir(agentDir string) (string, error) {
	agentDir = strings.TrimSpace(agentDir)
	if agentDir == "" {
		return "", nil
	}
	absolute, err := filepath.Abs(agentDir)
	if err != nil {
		return "", err
	}
	return absolute, nil
}

func callIntegrationMCPApp(ctx context.Context, request integrationMCPCallRequest) ([]byte, bool, error) {
	encoded, err := json.Marshal(request)
	if err != nil {
		return nil, true, fmt.Errorf("encode MCP proxy request: %w", err)
	}
	url := strings.TrimRight(defaultIntegrationHostAPIBase(), "/") + "/api/mcp/call"
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(encoded))
	if err != nil {
		return nil, true, fmt.Errorf("create Integration MCP request: %w", err)
	}
	httpRequest.Header.Set("Content-Type", "application/json")
	client := &http.Client{
		Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment,
			DialContext: (&net.Dialer{
				Timeout:   500 * time.Millisecond,
				KeepAlive: 30 * time.Second,
			}).DialContext,
		},
	}
	response, err := client.Do(httpRequest)
	if err != nil {
		var operationError *net.OpError
		if errors.As(err, &operationError) && operationError.Op == "dial" {
			return nil, false, nil
		}
		return nil, true, fmt.Errorf("call running Integration MCP proxy: %w", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, true, fmt.Errorf("read Integration MCP response: %w", err)
	}
	if response.StatusCode == http.StatusNotFound {
		return nil, false, nil
	}
	if response.StatusCode != http.StatusOK {
		var errorResponse struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(body, &errorResponse) == nil && strings.TrimSpace(errorResponse.Error) != "" {
			return nil, true, errors.New(errorResponse.Error)
		}
		return nil, true, fmt.Errorf("Integration MCP proxy returned %s: %s", response.Status, strings.TrimSpace(string(body)))
	}
	return body, true, nil
}

func printIntegrationMCPListHelp(out io.Writer) {
	fmt.Fprintln(out, "用法：")
	fmt.Fprintln(out, "  integration mcp list [--agent NAME] [--agent-dir DIR]")
	fmt.Fprintln(out)
	fmt.Fprintln(out, "列出选定配置中的 MCP 服务名称和说明，输出 JSON 数组。支持 HTTP 和 stdio；非空的服务 instructions 配置优先于握手说明。")
	fmt.Fprintln(out, "指定 --agent 时，Agent 目录必须存在于选定的 Agent 根目录下。")
	fmt.Fprintln(out, "Agent 存在但没有 mcp.json 时使用全局配置；Agent 不存在时报错。")
	fmt.Fprintln(out, "--agent-dir 指定 Agent 根目录；相对路径按 CLI 当前目录解析。省略时使用 Integration 启动配置、AGENT_DIR 或平台默认目录。")
	fmt.Fprintln(out, "任一服务不可用时，条目会包含 error，命令返回非零状态。")
}

func printIntegrationMCPHelp(out io.Writer) {
	lines := []string{
		"Integration MCP 协议代理工具：通过命令行与 mcp.json 中配置的 MCP 服务交互。",
		"它将支持的 MCP 方法请求代理到 Streamable HTTP 或 stdio 服务，并返回服务结果。",
		"Integration 常驻服务运行时，命令通过本机 API 复用其 MCP 长连接；未运行时直接连接服务。",
		"",
		"用法",
		"  integration mcp",
		"  integration mcp help",
		"  integration mcp help list",
		"  integration mcp list [--agent NAME] [--agent-dir DIR]",
		"  integration mcp --method METHOD --server NAME [--param JSON] [--agent NAME] [--agent-dir DIR]",
		"",
		"命令",
		"  help                 显示本帮助；help list 显示服务列表命令帮助。",
		"  list                 获取服务名称和说明；服务配置中的非空 instructions 优先于握手说明。",
		"",
		"支持的方法",
		"  tools/list           获取服务提供的工具，成功结果会缓存。",
		"  prompts/list         获取服务提供的 prompts，成功结果会缓存。",
		"  resources/list       获取服务提供的 resources，成功结果会缓存。",
		"  tools/call           调用一个工具，不缓存调用结果。",
		"",
		"参数",
		"  --method METHOD      tools/list、prompts/list、resources/list 或 tools/call。",
		"  --server NAME        选中 mcp.json 的 mcpServers 中的服务名称。",
		"  --param JSON         MCP 方法的 params 对象。tools/call 需要 name，可选 arguments。",
		"  --agent NAME         Agent 根目录中的 Agent 子目录名；该目录必须存在。",
		"  --agent-dir DIR      Agent 根目录；相对路径按 CLI 当前目录解析。省略时依次使用启动配置 agent-dir、AGENT_DIR、平台默认目录。",
		"",
		"全局 mcp.json 路径",
		"  macOS:       ~/Library/Containers/cn.deepright.integration/Data/Library/Application Support/deepright/mcp.json",
		"  WSL:         ~/deepright/mcp.json",
		"  Linux:       $XDG_DATA_HOME/deepright/mcp.json；未设置时 ~/.local/share/deepright/mcp.json",
		"  Windows:     %LOCALAPPDATA%\\DeepRight\\mcp.json",
		"",
		"Agent 根目录默认值",
		"  macOS:       ~/Library/Containers/cn.deepright.integration/Data/Library/Application Support/deepright/agent",
		"  WSL:         ~/deepright/agent",
		"  Linux:       Integration 当前应用目录下的 agent",
		"  Windows:     ./agent（相对于当前工作目录）",
		"",
		"配置示例",
		"  将下面内容保存到上方对应系统的全局 mcp.json 路径。示例要求本机已有",
		"  Streamable HTTP MCP 服务监听 http://127.0.0.1:8000/mcp。",
		"",
		"    {",
		"      \"mcpServers\": {",
		"        \"mcp-8000\": {",
		"          \"type\": \"http\",",
		"          \"url\": \"http://127.0.0.1:8000/mcp\",",
		"          \"instructions\": \"Optional description shown by mcp list.\"",
		"        }",
		"      }",
		"    }",
		"",
		"  HTTP 服务使用 type=http、url 和可选 headers。stdio 服务使用 command、可选 args 和 env；",
		"  stdio 是标准 mcpServers 格式，省略 type 即可，也接受 type=stdio。command 按程序直接启动，不经过 shell。",
		"  headers 仅用于 HTTP；instructions 对两种传输都可选，非空时作为 mcp list 的 description，未设置或仅含空白时回退握手响应。",
		"  config/config.json 不再配置 mcp.file；",
		"  mcp.interval 是列表缓存和配置刷新周期，单位秒，缺省时为 60 秒；常驻服务的 mcp.connections 是每个 Agent、每个 HTTP 服务的 session 数，缺省为 1，最多为 64。",
		"  可选缓存设置示例：",
		"    {",
		"      \"mcp\": {",
		"        \"connections\": 1,",
		"        \"interval\": 60",
		"      }",
		"    }",
		"",
		"  stdio 服务配置示例：",
		"    {",
		"      \"mcpServers\": {",
		"        \"open-computer-use\": {",
		"          \"command\": \"open-computer-use\",",
		"          \"args\": [\"mcp\"],",
		"          \"env\": {\"API_TOKEN\": \"YOUR_TOKEN\"},",
		"          \"instructions\": \"Optional local description.\"",
		"        }",
		"      }",
		"    }",
		"  env 中的值会覆盖同名 Integration 环境变量，其它环境变量继承自 Integration 进程。",
		"",
		"Agent 配置规则",
		"  指定 --agent NAME 后，NAME 必须是 Agent 根目录下已存在的目录。",
		"  Agent 目录不存在：命令报错，不会读取全局配置。",
		"  Agent 目录存在且有 mcp.json：使用 Agent 自己的文件。",
		"  Agent 目录存在但没有 mcp.json：回退使用全局 mcp.json。",
		"  Agent 的 mcp.json 无效或不可读：报错，不回退。",
		"  不指定 --agent：直接使用全局 mcp.json。",
		"",
		"从零开始的示例",
		"  1. 启动一个 MCP Streamable HTTP 服务，地址为 http://127.0.0.1:8000/mcp。",
		"  2. 按上方配置示例创建全局 mcp.json。",
		"  3. 查看服务说明（非空的配置 instructions 优先，否则读取握手响应）：",
		"",
		"       ./integration mcp list",
		"",
		"     输出示例（description 可来自服务配置或 MCP 握手响应）：",
		"",
		"       [",
		"         {",
		"           \"name\": \"mcp-8000\",",
		"           \"description\": \"Provides tools for this MCP server.\"",
		"         }",
		"       ]",
		"",
		"  4. 查看服务的工具：",
		"",
		"       ./integration mcp --method tools/list --server mcp-8000",
		"",
		"  5. 如果服务提供 string_length 工具，计算字符串长度：",
		"",
		"       ./integration mcp --method tools/call --server mcp-8000 --param '{\"name\":\"string_length\",\"arguments\":{\"text\":\"你好\"}}'",
		"",
		"  6. Agent 目录已存在但没有自己的 mcp.json 时，可以读取全局配置：",
		"",
		"       mkdir -p ./agent/demo-agent",
		"       ./integration mcp list --agent demo-agent --agent-dir ./agent",
		"",
		"     要使用 Agent 专属配置，将上方同一份 JSON 保存到",
		"     ./agent/demo-agent/mcp.json。demo-agent 目录不存在时命令会报错。",
		"",
		"其它可复制示例",
		"  ./integration mcp list --agent demo-agent --agent-dir ./agent",
		"  ./integration mcp --method prompts/list --server mcp-8000",
		"  ./integration mcp --method resources/list --server mcp-8000",
		"  ./integration mcp --method tools/list --server mcp-8000 --agent demo-agent --agent-dir ./agent",
		"  ./integration mcp --method tools/call --server mcp-8000 --param '{\"name\":\"search\",\"arguments\":{\"query\":\"Go MCP\"}}'",
		"",
		"连接与缓存",
		"  Modern 2026-07-28 和 Legacy 服务由 Go MCP SDK 自动协商。HTTP 和 stdio 使用同一套握手与 MCP 方法。",
		"  mcp list 的 description 优先使用服务配置中非空的 instructions，否则通过握手获得；Modern 使用",
		"  server/discover，Legacy 使用 initialize。它不调用 tools/list。",
		"  tools/list、prompts/list、resources/list 和 mcp list 的成功结果按 mcp.interval 缓存，",
		"  缓存在选中 mcp.json 同目录的 mcp-cache/ 下。命中缓存时不连接远程服务或启动 stdio 子进程。",
		"  常驻服务按 Agent 和服务维护连接：HTTP 使用 mcp.connections 个独立 session，并为每次远程请求随机选择 session；stdio 使用一个 session/子进程。",
		"  mcp.json 更新后按服务配置差异关闭受影响的连接，应用退出时关闭全部连接。",
		"  常驻服务未运行时，命令直接连接 MCP 服务；该次命令结束时关闭 session 和 stdio 子进程。",
		"  一次性 CLI 每个被调用的服务只建立一个 session；mcp.connections 不会让一次性命令创建整个连接池。",
		"",
		"退出状态",
		"  0：成功。1：配置、Agent 目录、连接或远程调用错误。2：参数或 flag 错误。",
	}
	_, _ = fmt.Fprintln(out, strings.Join(lines, "\n"))
}
