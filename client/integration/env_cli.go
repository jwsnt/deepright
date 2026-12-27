package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type integrationEnvironmentAgentDetails struct {
	workspace     string
	mcpPath       string
	knowledgePath string
}

// Cache the Agent metadata fields used by integration env so resident-service
// requests do not rescan all Agent skills and dynamic metadata on every call.
var integrationEnvironmentAgentDetailsCache = struct {
	sync.Mutex
	values map[string]integrationEnvironmentAgentDetails
}{values: make(map[string]integrationEnvironmentAgentDetails)}

func runIntegrationEnvironmentCLI(args []string, stdout, stderr io.Writer) int {
	if hasHelpFlag(args) {
		return runIntegrationEnvironmentCLILocal(args, stdout, stderr)
	}
	if code, handled := runIntegrationEnvironmentCLIFromService(args, stdout, stderr); handled {
		return code
	}
	return runIntegrationEnvironmentCLILocal(args, stdout, stderr)
}

func runIntegrationEnvironmentCLIFromService(args []string, stdout, stderr io.Writer) (int, bool) {
	port := integrationServicePort
	if value, ok := readIntegrationStartupConfigValue("port"); ok {
		if parsed, err := strconv.Atoi(strings.TrimSpace(value)); err == nil && parsed > 0 && parsed <= 65535 {
			port = parsed
		}
	}
	query := url.Values{}
	for _, arg := range args {
		query.Add("arg", arg)
	}
	endpoint := fmt.Sprintf("http://localhost:%d/api/integration/env?%s", port, query.Encode())
	request, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return 0, false
	}
	client := &http.Client{Timeout: 30 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return 0, false
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1024*1024+1))
	if err != nil || len(body) > 1024*1024 {
		return 0, false
	}
	if response.StatusCode == http.StatusNotFound {
		return 0, false
	}
	if codeValue := response.Header.Get("X-Integration-CLI-Exit-Code"); codeValue != "" {
		code, parseErr := strconv.Atoi(codeValue)
		if parseErr != nil {
			return 0, false
		}
		if code != 0 {
			_, _ = stderr.Write(body)
			return code, true
		}
		if _, err := stdout.Write(body); err != nil {
			fmt.Fprintf(stderr, "env: write output: %v\n", err)
			return 1, true
		}
		return 0, true
	}
	if response.StatusCode == http.StatusOK {
		if _, err := stdout.Write(body); err != nil {
			fmt.Fprintf(stderr, "env: write output: %v\n", err)
			return 1, true
		}
		return 0, true
	}
	return 1, true
}

func handleIntegrationEnvironmentCLI() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var stdout, stderr bytes.Buffer
		code := runIntegrationEnvironmentCLILocal(r.URL.Query()["arg"], &stdout, &stderr)
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("X-Integration-CLI-Exit-Code", strconv.Itoa(code))
		if code != 0 {
			if code == 2 {
				w.WriteHeader(http.StatusBadRequest)
			} else {
				w.WriteHeader(http.StatusInternalServerError)
			}
			_, _ = w.Write(stderr.Bytes())
			return
		}
		_, _ = w.Write(stdout.Bytes())
	}
}

func runIntegrationEnvironmentCLILocal(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("integration env", flag.ContinueOnError)
	fs.SetOutput(stderr)
	agentID := fs.String("agent", "", "Agent directory name")
	name := fs.String("name", "", "Only print one value: workspace, origin, mcp, git, git_data, knowledge, language, region, brand, or model")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "用法：")
		fmt.Fprintln(stderr, "  integration env --agent NAME [--name KEY]")
		fmt.Fprintln(stderr, "逐行输出指定 Agent 的工作空间、origin、MCP 配置路径、git 路径、git 数据目录、知识库路径及有效系统环境值，格式为 key=value。")
		fmt.Fprintln(stderr, "--name 可选：workspace、origin、mcp、git、git_data、knowledge、language、region、brand 或 model；指定后只输出该项。")
	}
	if hasHelpFlag(args) {
		fs.Usage()
		return 0
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(stderr, "env: unexpected positional arguments")
		return 2
	}
	if strings.TrimSpace(*agentID) == "" {
		fmt.Fprintln(stderr, "env: --agent is required")
		return 2
	}
	resolvedAgentID := strings.TrimSpace(*agentID)
	selectedName := strings.TrimSpace(*name)
	nameSpecified := false
	fs.Visit(func(parsed *flag.Flag) {
		if parsed.Name == "name" {
			nameSpecified = true
		}
	})
	if nameSpecified && selectedName == "" {
		fmt.Fprintln(stderr, "env: --name must not be empty")
		return 2
	}
	if selectedName != "" && !integrationEnvironmentCLIHasName(selectedName) {
		fmt.Fprintf(stderr, "env: unsupported --name %q; choose workspace, origin, mcp, git, git_data, knowledge, language, region, brand, or model\n", selectedName)
		return 2
	}

	agentDir := integrationDefaultAgentDir()
	if value, ok := readIntegrationStartupConfigValue("agent-dir"); ok && strings.TrimSpace(value) != "" {
		agentDir = value
	}
	if absolute, err := filepath.Abs(agentDir); err == nil {
		agentDir = absolute
	}
	cfg := &Config{AgentDir: agentDir, Port: integrationServicePort, AgentCacheMs: 120000}
	if value, ok := readIntegrationStartupConfigValue("device"); ok {
		cfg.Device = strings.TrimSpace(value)
	}
	if value, ok := readIntegrationStartupConfigValue("port"); ok {
		if port, err := strconv.Atoi(strings.TrimSpace(value)); err == nil && port > 0 && port <= 65535 {
			cfg.Port = port
		}
	}
	if value, ok := readIntegrationStartupConfigValue("agent-cache"); ok {
		if cacheMs, err := strconv.Atoi(strings.TrimSpace(value)); err == nil && cacheMs > 0 {
			cfg.AgentCacheMs = cacheMs
		}
	}
	workspace, err := resolveAgentWorkspace(cfg.AgentDir, resolvedAgentID)
	if err != nil {
		fmt.Fprintf(stderr, "env: resolve Agent workspace: %v\n", err)
		return 1
	}

	values := map[string]string{"origin": modelTestOrigin(cfg)}
	if selectedName == "" || selectedName == "git_data" {
		values["git_data"] = filepath.Join(workspace, "data")
	}
	if selectedName == "" || selectedName == "git" {
		// Git is refreshed for every metadata output; keep env in sync with metadata.git.
		values["git"] = detectGit()
	}
	if selectedName == "" || selectedName == "workspace" || selectedName == "mcp" || selectedName == "knowledge" {
		details, err := integrationEnvironmentAgentDetailsFor(cfg, resolvedAgentID, workspace)
		if err != nil {
			fmt.Fprintf(stderr, "env: read Agent metadata: %v\n", err)
			return 1
		}
		if details.workspace != "" {
			values["workspace"] = details.workspace
		}
		if details.mcpPath != "" {
			values["mcp"] = details.mcpPath
		}
		if details.knowledgePath != "" {
			values["knowledge"] = details.knowledgePath
		}
	}
	valuesForSystem := systemEnvironmentInfoValues(currentIntegrationSystemInfo())
	for key, value := range valuesForSystem {
		values[key] = value
	}
	outputNames := []string{"workspace", "origin", "mcp", "git", "git_data", "knowledge", "language", "region", "brand", "model"}
	if selectedName != "" {
		outputNames = []string{selectedName}
	}
	for _, key := range outputNames {
		if value := strings.TrimSpace(values[key]); value != "" {
			if _, err := fmt.Fprintf(stdout, "%s=%s\n", key, value); err != nil {
				fmt.Fprintf(stderr, "env: write output: %v\n", err)
				return 1
			}
		}
	}
	return 0
}

func integrationEnvironmentAgentDetailsFor(cfg *Config, agentID, resolvedWorkspace string) (integrationEnvironmentAgentDetails, error) {
	mcpConfig, hasMCPConfig := readIntegrationMCPConfig()
	appDir := integrationAppDir()
	if absolute, err := filepath.Abs(appDir); err == nil {
		appDir = absolute
	}
	cacheKeyParts := []string{
		filepath.Clean(cfg.AgentDir),
		filepath.Clean(appDir),
		agentID,
		filepath.Clean(resolvedWorkspace),
		strconv.FormatBool(hasMCPConfig),
		mcpConfig.interval.String(),
		filepath.Clean(mcpConfig.defaultPath),
	}
	if hasMCPConfig {
		cacheKeyParts = append(cacheKeyParts, integrationEnvironmentMCPFileFingerprint(resolvedWorkspace, mcpConfig.defaultPath))
	}
	cacheKey := strings.Join(cacheKeyParts, "\x00")

	integrationEnvironmentAgentDetailsCache.Lock()
	defer integrationEnvironmentAgentDetailsCache.Unlock()
	if details, ok := integrationEnvironmentAgentDetailsCache.values[cacheKey]; ok {
		return details, nil
	}

	metadata, err := getAgentOutput(cfg.AgentDir, cfg.effectiveDeviceID(), time.Duration(cfg.AgentCacheMs)*time.Millisecond)
	if err != nil {
		return integrationEnvironmentAgentDetails{}, err
	}
	agent := findAgent(metadata.Agents, agentID)
	if agent == nil {
		return integrationEnvironmentAgentDetails{}, fmt.Errorf("Agent %q was not found", agentID)
	}
	workspace := strings.TrimSpace(agent.Workspace)
	if workspace == "" {
		workspace = resolvedWorkspace
	}
	mcpMetadata := map[string]interface{}{"agentId": agentID}
	injectMCPMetadataForAgent(cfg, metadata, mcpMetadata, agentID)
	details := integrationEnvironmentAgentDetails{workspace: workspace}
	if metadata.Knowledge != nil {
		details.knowledgePath = strings.TrimSpace(metadata.Knowledge.Path)
	}
	if mcpPath, ok := mcpMetadata["mcp"].(string); ok {
		details.mcpPath = strings.TrimSpace(mcpPath)
	}
	integrationEnvironmentAgentDetailsCache.values[cacheKey] = details
	return details, nil
}

func integrationEnvironmentMCPFileFingerprint(workspace, defaultPath string) string {
	paths := []string{filepath.Join(workspace, "mcp.json")}
	defaultPath = strings.TrimSpace(defaultPath)
	if defaultPath != "" {
		if !filepath.IsAbs(defaultPath) {
			defaultPath = filepath.Join(workspace, defaultPath)
		}
		paths = append(paths, defaultPath)
	}
	fingerprints := make([]string, 0, len(paths))
	for _, path := range paths {
		path = filepath.Clean(path)
		info, err := os.Stat(path)
		if err != nil {
			fingerprints = append(fingerprints, path+":missing")
			continue
		}
		fingerprints = append(fingerprints, fmt.Sprintf("%s:%d:%d", path, info.Size(), info.ModTime().UnixNano()))
	}
	return strings.Join(fingerprints, "\x00")
}

func integrationEnvironmentCLIHasName(name string) bool {
	switch name {
	case "workspace", "origin", "mcp", "git", "git_data", "knowledge", "language", "region", "brand", "model":
		return true
	default:
		return false
	}
}
