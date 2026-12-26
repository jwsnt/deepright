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

	"integration/mcpproxy"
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
				return 0
			}
			return runIntegrationMCPHelpCLI(args[1:], stdout, stderr)
		}
	}
	if hasHelpFlag(args) {
		printIntegrationMCPHelp(stdout)
		return 0
	}
	fs := flag.NewFlagSet("integration mcp", flag.ContinueOnError)
	fs.SetOutput(stderr)
	method := fs.String("method", "", "MCP method: tools/list, prompts/list, resources/list, resources/templates/list, tools/call, prompts/get, or resources/read")
	param := fs.String("param", "", "JSON object containing MCP method params")
	server := fs.String("server", "", "configured MCP server name from mcp.json")
	agent := fs.String("agent", "", "Agent directory name under the Agent root")
	agentDir := fs.String("agent-dir", "", "Agent root directory; defaults to Integration configuration")
	chat := fs.String("chat", "", "value for the mcp-chat HTTP header")
	conversation := fs.String("conversation", "", "value for the mcp-conversation HTTP header")
	language := fs.String("language", "", "value for the mcp-language HTTP header")
	system := fs.String("system", "", "value for the mcp-system HTTP header")
	region := fs.String("region", "", "value for the mcp-region HTTP header")
	brand := fs.String("brand", "", "value for the mcp-brand HTTP header")
	model := fs.String("model", "", "value for the mcp-model HTTP header")
	fs.Usage = func() { printIntegrationMCPHelp(stderr) }
	if err := fs.Parse(args); err != nil {
		return 2
	}
	agentSpecified := false
	explicitSystemValues := make(map[string]bool, 4)
	fs.Visit(func(parsed *flag.Flag) {
		switch parsed.Name {
		case "agent":
			agentSpecified = true
		case "language", "region", "brand", "model":
			explicitSystemValues[parsed.Name] = true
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
	systemInfo := currentIntegrationSystemInfo()
	resolveSystemValue := func(key, explicit, detected string) string {
		if explicitSystemValues[key] {
			return explicit
		}
		return detected
	}
	request := integrationMCPCallRequest{
		Method:          strings.TrimSpace(*method),
		Server:          strings.TrimSpace(*server),
		Params:          params,
		Agent:           strings.TrimSpace(*agent),
		AgentDir:        resolvedAgentDir,
		MCPChat:         *chat,
		MCPConversation: *conversation,
		MCPLanguage:     resolveSystemValue("language", *language, systemInfo.language),
		MCPSystem:       *system,
		MCPRegion:       resolveSystemValue("region", *region, systemInfo.region),
		MCPBrand:        resolveSystemValue("brand", *brand, systemInfo.brand),
		MCPModel:        resolveSystemValue("model", *model, systemInfo.model),
	}
	requestCtx := mcpproxy.WithRequestHeaders(ctx, request.requestHeaders())
	result, usedApp, err := callIntegrationMCPApp(requestCtx, request)
	if !usedApp {
		result, err = callIntegrationMCPDirect(requestCtx, request.Agent, request.AgentDir, request.Server, request.Method, params)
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

func runIntegrationMCPHelpCLI(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("integration mcp help", flag.ContinueOnError)
	fs.SetOutput(stderr)
	agent := fs.String("agent", "", "Agent name to use in examples")
	fs.Usage = func() { printIntegrationMCPHelp(stderr) }
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(stderr, "mcp help: unexpected positional arguments")
		return 2
	}
	agentSpecified := false
	fs.Visit(func(parsed *flag.Flag) {
		if parsed.Name == "agent" {
			agentSpecified = true
		}
	})
	if agentSpecified && strings.TrimSpace(*agent) == "" {
		fmt.Fprintln(stderr, "mcp help: --agent must not be empty")
		return 2
	}
	printIntegrationMCPHelpForAgent(stdout, strings.TrimSpace(*agent))
	return 0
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
	fmt.Fprintln(out, "Usage:")
	fmt.Fprintln(out, "  integration mcp list [--agent NAME] [--agent-dir DIR]")
	fmt.Fprintln(out)
	fmt.Fprintln(out, "List MCP server names and descriptions from the selected configuration as a JSON array.")
	fmt.Fprintln(out, "HTTP and stdio servers are supported. A non-empty configured instructions value takes precedence over handshake instructions.")
	fmt.Fprintln(out, "When --agent is specified, that Agent directory must exist under the selected Agent root.")
	fmt.Fprintln(out, "If the Agent exists but has no mcp.json, the global configuration is used. A missing Agent is an error.")
	fmt.Fprintln(out, "--agent-dir sets the Agent root. Relative paths are resolved from the CLI working directory. If omitted, Integration startup configuration, AGENT_DIR, or the platform default is used.")
	fmt.Fprintln(out, "If a server is unavailable, its entry includes an error and the command exits with a non-zero status.")
}

func printIntegrationMCPHelp(out io.Writer) {
	printIntegrationMCPHelpForAgent(out, "")
}

func printIntegrationMCPHelpForAgent(out io.Writer, agentName string) {
	agentExample := "CURRENT_AGENT"
	agentDescription := "Replace CURRENT_AGENT with the current Agent's name. Each example explicitly selects that Agent."
	if strings.TrimSpace(agentName) != "" {
		agentExample = shellQuoteMCPHelpValue(strings.TrimSpace(agentName))
		agentDescription = "Examples use the specified Agent name " + agentExample + "."
	}
	lines := []string{
		"Integration MCP protocol proxy.",
		"Supports Streamable HTTP and stdio MCP servers.",
		"",
		"Usage",
		"  integration mcp help [--agent NAME]",
		"  integration mcp --method METHOD --server NAME [--param JSON] [--agent NAME] [--chat VALUE] [--conversation VALUE]",
		"    [--language VALUE] [--system VALUE] [--region VALUE] [--brand VALUE] [--model VALUE]",
		"",
		"MCP request mapping",
		"  --server NAME        Selects the configured MCP service alias. For example, --server sample selects mcpServers.sample.",
		"  --method METHOD      Maps to the MCP JSON-RPC method field.",
		"  --param JSON         Maps to the MCP JSON-RPC params object; see the method examples below.",
		"  --agent NAME         Selects an Agent's MCP configuration.",
		"  --chat VALUE         Optional. Sends mcp-chat on HTTP requests when VALUE is non-empty.",
		"  --conversation VALUE Optional. Sends mcp-conversation on HTTP requests when VALUE is non-empty.",
		"  --language VALUE     Optional. Sends mcp-language on HTTP requests when VALUE is non-empty.",
		"  --system VALUE       Optional. Sends mcp-system on HTTP requests when VALUE is non-empty.",
		"  --region VALUE       Optional. Sends mcp-region on HTTP requests when VALUE is non-empty.",
		"  --brand VALUE        Optional. Sends mcp-brand on HTTP requests when VALUE is non-empty.",
		"  --model VALUE        Optional. Sends mcp-model on HTTP requests when VALUE is non-empty.",
		"  If language, region, brand, or model is omitted, Integration uses its effective system environment value; an explicit option takes precedence.",
		"  These options are ignored for stdio servers.",
		"  Supported methods: tools/list, prompts/list, resources/list, resources/templates/list, tools/call, prompts/get, and resources/read.",
		"  The MCP method result is written to stdout as JSON.",
		"",
		"Examples",
		"  " + agentDescription,
		"",
		"  ./integration mcp --method prompts/list --server sample --agent CURRENT_AGENT",
		"  ./integration mcp --method prompts/get --server sample --param '{\"name\":\"code_review\",\"arguments\":{\"language\":\"Go\"}}' --agent CURRENT_AGENT",
		"  ./integration mcp --method resources/list --server sample --agent CURRENT_AGENT",
		"  ./integration mcp --method resources/templates/list --server sample --agent CURRENT_AGENT",
		"  ./integration mcp --method tools/list --server sample --agent CURRENT_AGENT",
		"  ./integration mcp --method tools/list --server sample --agent CURRENT_AGENT --chat chat-123 --conversation conversation-456 --language zh-CN --system macOS --region us-west --brand DeepRight --model gpt-4o",
		"  ./integration mcp --method tools/call --server sample --param '{\"name\":\"search\",\"arguments\":{\"query\":\"Go MCP\"}}' --agent CURRENT_AGENT",
		"  ./integration mcp --method resources/read --server sample --param '{\"uri\":\"mcp-test://sample/items/42\"}' --agent CURRENT_AGENT",
		"",
		"On-demand discovery",
		"  If the prompt name is unknown, run prompts/list first.",
		"  If the resource URI is unknown, run resources/list first.",
		"  To discover URI templates, run resources/templates/list first.",
		"  Before calling a tool, run tools/list and use the returned tool name and parameter schema.",
		"",
		"MCP field mapping:",
		"  --method becomes the JSON-RPC method; --param becomes the JSON-RPC params object.",
		"  Prompt templates are listed with prompts/list and rendered with prompts/get; there is no separate templatePrompt RPC method.",
		"  Resource templates are listed with resources/templates/list (optional params.cursor); fill the returned uriTemplate variables and pass the URI to resources/read.",
		"  prompts/get params use name and optional arguments; resources/read params use uri.",
		"  MCP names this resource operation resources/read (not resources/get).",
	}
	if agentExample != "CURRENT_AGENT" {
		for index := range lines {
			lines[index] = strings.ReplaceAll(lines[index], "CURRENT_AGENT", agentExample)
		}
	}
	_, _ = fmt.Fprintln(out, strings.Join(lines, "\n"))
}

func shellQuoteMCPHelpValue(value string) string {
	if value != "" && !strings.ContainsAny(value, " \t\r\n'\"\\$`!&();<>|*?[]{}") {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}
