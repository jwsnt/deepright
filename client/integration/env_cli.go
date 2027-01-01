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

	"connect/connectsvc"
)

type integrationEnvironmentAgentDetails struct {
	workspace     string
	mcpPath       string
	knowledgePath string
}

type integrationEnvironmentPluginField struct {
	outputKey string
	metaKey   string
}

var integrationEnvironmentPluginFields = map[string][]integrationEnvironmentPluginField{
	"email": {
		{outputKey: "email_address", metaKey: "email"},
		{outputKey: "email_pop3", metaKey: "email_pop3"},
		{outputKey: "email_smtp", metaKey: "email_smtp"},
		{outputKey: "email_password", metaKey: "email_password"},
	},
	"feishu": {
		{outputKey: "feishu_appId", metaKey: "appId"},
		{outputKey: "feishu_appSecret", metaKey: "appSecret"},
		{outputKey: "feishu_mcp_url", metaKey: "mcp_url"},
	},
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
	if response.StatusCode == http.StatusNotFound || (response.StatusCode == http.StatusBadRequest && (integrationEnvironmentArgsSelectTimezone(args) || integrationEnvironmentArgsSelectDeviceID(args) || integrationEnvironmentArgsSelectName(args, "profile_user") || integrationEnvironmentArgsSelectName(args, "profile_soul"))) {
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

func handleIntegrationEnvironmentCLI(cfg *Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		args := r.URL.Query()["arg"]
		sensitivePlugin := integrationEnvironmentArgsSelectSensitivePlugin(args)
		systemTimezoneQuery := integrationEnvironmentArgsSelectTimezone(args)
		deviceIDQuery := integrationEnvironmentArgsSelectDeviceID(args)
		deviceIDOutput := deviceIDQuery || integrationEnvironmentArgsUseDefaultOutput(args)
		requestIsLocal := isLocalManagementRequest(r)
		if sensitivePlugin != "" || systemTimezoneQuery || deviceIDOutput || requestIsLocal {
			w.Header().Set("Cache-Control", "no-store")
		}
		if sensitivePlugin != "" && !requestIsLocal {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("X-Integration-CLI-Exit-Code", "1")
			w.WriteHeader(http.StatusForbidden)
			_, _ = fmt.Fprintf(w, "env: --name %s is available only to local requests\n", sensitivePlugin)
			return
		}
		var stdout, stderr bytes.Buffer
		effectiveDeviceID := ""
		if deviceIDOutput {
			effectiveDeviceID = integrationEnvironmentEffectiveDeviceID(cfg)
		}
		code := runIntegrationEnvironmentCLILocalWithDefaultPluginValues(args, &stdout, &stderr, requestIsLocal, effectiveDeviceID)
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
	return runIntegrationEnvironmentCLILocalWithDefaultPluginValues(args, stdout, stderr, true, "")
}

func runIntegrationEnvironmentCLILocalWithDefaultPluginValues(args []string, stdout, stderr io.Writer, includePluginValuesInDefault bool, effectiveDeviceID string) int {
	fs := flag.NewFlagSet("integration env", flag.ContinueOnError)
	fs.SetOutput(stderr)
	agentID := fs.String("agent", "", "Agent directory name")
	name := fs.String("name", "", "Print one value or plugin settings: workspace, origin, mcp, git, git_data, knowledge, profile_user, profile_soul, language, region, brand, model, timezone, deviceId, email, or feishu")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "Usage:")
		fmt.Fprintln(stderr, "  integration env --agent NAME [--name KEY]")
		fmt.Fprintln(stderr, "  integration env --name timezone")
		fmt.Fprintln(stderr, "  integration env --name deviceId")
		fmt.Fprintln(stderr, "  integration env --agent NAME --name profile_user")
		fmt.Fprintln(stderr, "  integration env --agent NAME --name profile_soul")
		fmt.Fprintln(stderr, "  integration env [--agent NAME] --name email")
		fmt.Fprintln(stderr, "  integration env [--agent NAME] --name feishu")
		fmt.Fprintln(stderr, "Print the Agent workspace, origin URL, MCP path, Git path, Git data path, knowledge path, profile paths, effective system values, and device ID as key=value lines.")
		fmt.Fprintln(stderr, "When the email or feishu plugin is running, the default output also includes its non-empty settings.")
		fmt.Fprintln(stderr, "Supported --name values: workspace, origin, mcp, git, git_data, knowledge, profile_user, profile_soul, language, region, brand, model, timezone, deviceId, email, and feishu. A specified name prints only that value or group.")
		fmt.Fprintln(stderr, "profile_user and profile_soul print the absolute path to the Agent's USER.md or SOUL.md file when it exists.")
		fmt.Fprintln(stderr, "timezone prints the effective system time zone as an IANA time zone ID, such as Asia/Shanghai; --agent is not required.")
		fmt.Fprintln(stderr, "deviceId prints the effective Integration device ID; --agent is not required.")
		fmt.Fprintln(stderr, "email prints non-empty email_address, email_pop3, email_smtp, and email_password settings from the running email plugin.")
		fmt.Fprintln(stderr, "feishu prints non-empty feishu_appId, feishu_appSecret, and feishu_mcp_url settings from the running feishu plugin.")
		fmt.Fprintln(stderr, "Plugin settings are available only to local requests.")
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
	selectedName := strings.TrimSpace(*name)
	if strings.TrimSpace(*agentID) == "" && selectedName != "timezone" && selectedName != "deviceId" && !integrationEnvironmentCLIIsPluginName(selectedName) {
		fmt.Fprintln(stderr, "env: --agent is required")
		return 2
	}
	resolvedAgentID := strings.TrimSpace(*agentID)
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
		fmt.Fprintf(stderr, "env: unsupported --name %q; choose workspace, origin, mcp, git, git_data, knowledge, profile_user, profile_soul, language, region, brand, model, timezone, deviceId, email, or feishu\n", selectedName)
		return 2
	}

	agentDir := integrationDefaultAgentDir()
	if value, ok := readIntegrationStartupConfigValue("agent-dir"); ok && strings.TrimSpace(value) != "" {
		agentDir = value
	}
	if absolute, err := filepath.Abs(agentDir); err == nil {
		agentDir = absolute
	}
	if integrationEnvironmentCLIIsPluginName(selectedName) {
		values, err := integrationEnvironmentPluginValues(selectedName, agentDir)
		if err != nil {
			fmt.Fprintf(stderr, "env: read %s plugin config: %v\n", selectedName, err)
			return 1
		}
		for _, field := range integrationEnvironmentPluginFields[selectedName] {
			if value := strings.TrimSpace(values[field.outputKey]); value != "" {
				if _, err := fmt.Fprintf(stdout, "%s=%s\n", field.outputKey, value); err != nil {
					fmt.Fprintf(stderr, "env: write output: %v\n", err)
					return 1
				}
			}
		}
		return 0
	}
	if selectedName == "timezone" {
		if timezone := strings.TrimSpace(currentIntegrationSystemInfo().timezone); timezone != "" {
			if _, err := fmt.Fprintf(stdout, "timezone=%s\n", timezone); err != nil {
				fmt.Fprintf(stderr, "env: write output: %v\n", err)
				return 1
			}
		}
		return 0
	}
	if selectedName == "deviceId" {
		deviceID := integrationEnvironmentCLIResolvedDeviceID(effectiveDeviceID)
		if deviceID != "" {
			if _, err := fmt.Fprintf(stdout, "deviceId=%s\n", deviceID); err != nil {
				fmt.Fprintf(stderr, "env: write output: %v\n", err)
				return 1
			}
		}
		return 0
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
	if selectedName == "" {
		if deviceID := integrationEnvironmentCLIResolvedDeviceID(effectiveDeviceID); deviceID != "" {
			values["deviceId"] = deviceID
		}
	}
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
	if selectedName == "" || selectedName == "profile_user" {
		if path := integrationEnvironmentAgentProfilePath(workspace, "USER.md"); path != "" {
			values["profile_user"] = path
		}
	}
	if selectedName == "" || selectedName == "profile_soul" {
		if path := integrationEnvironmentAgentProfilePath(workspace, "SOUL.md"); path != "" {
			values["profile_soul"] = path
		}
	}
	valuesForSystem := systemEnvironmentInfoValues(currentIntegrationSystemInfo())
	for key, value := range valuesForSystem {
		values[key] = value
	}
	if selectedName == "" && includePluginValuesInDefault {
		for _, pluginName := range []string{"email", "feishu"} {
			pluginValues, err := integrationEnvironmentPluginValues(pluginName, agentDir)
			if err != nil {
				fmt.Fprintf(stderr, "env: read %s plugin config: %v\n", pluginName, err)
				return 1
			}
			for key, value := range pluginValues {
				values[key] = value
			}
		}
	}
	outputNames := []string{"workspace", "origin", "mcp", "git", "git_data", "knowledge", "profile_user", "profile_soul", "language", "region", "brand", "model", "timezone", "deviceId"}
	if selectedName == "" && includePluginValuesInDefault {
		for _, pluginName := range []string{"email", "feishu"} {
			outputNames = append(outputNames, integrationEnvironmentPluginOutputNames(pluginName)...)
		}
	}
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

func integrationEnvironmentAgentProfilePath(workspace, filename string) string {
	path := filepath.Join(workspace, filename)
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return ""
	}
	return absolute
}

func integrationEnvironmentEffectiveDeviceID(cfg *Config) string {
	if cfg == nil {
		return ""
	}
	return strings.TrimSpace(cfg.effectiveDeviceID())
}

func integrationEnvironmentCLIResolvedDeviceID(effectiveDeviceID string) string {
	if deviceID := strings.TrimSpace(effectiveDeviceID); deviceID != "" {
		return deviceID
	}
	cfg := &Config{}
	if value, ok := readIntegrationStartupConfigValue("device"); ok {
		cfg.Device = strings.TrimSpace(value)
	}
	return strings.TrimSpace(cfg.effectiveDeviceID())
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
	case "workspace", "origin", "mcp", "git", "git_data", "knowledge", "profile_user", "profile_soul", "language", "region", "brand", "model", "timezone", "deviceId", "email", "feishu":
		return true
	default:
		return false
	}
}

func integrationEnvironmentArgsSelectTimezone(args []string) bool {
	return integrationEnvironmentArgsSelectName(args, "timezone")
}

func integrationEnvironmentArgsSelectDeviceID(args []string) bool {
	return integrationEnvironmentArgsSelectName(args, "deviceId")
}

func integrationEnvironmentArgsUseDefaultOutput(args []string) bool {
	for _, arg := range args {
		if arg == "--name" || arg == "-name" || strings.HasPrefix(arg, "--name=") || strings.HasPrefix(arg, "-name=") {
			return false
		}
	}
	return true
}

func integrationEnvironmentArgsSelectName(args []string, name string) bool {
	for index, arg := range args {
		for _, prefix := range []string{"--name=", "-name="} {
			if strings.HasPrefix(arg, prefix) && strings.TrimSpace(strings.TrimPrefix(arg, prefix)) == name {
				return true
			}
		}
		if (arg == "--name" || arg == "-name") && index+1 < len(args) && strings.TrimSpace(args[index+1]) == name {
			return true
		}
	}
	return false
}

func integrationEnvironmentCLIIsPluginName(name string) bool {
	_, ok := integrationEnvironmentPluginFields[name]
	return ok
}

func integrationEnvironmentPluginOutputNames(pluginName string) []string {
	fields := integrationEnvironmentPluginFields[pluginName]
	outputNames := make([]string, 0, len(fields))
	for _, field := range fields {
		outputNames = append(outputNames, field.outputKey)
	}
	return outputNames
}

func integrationEnvironmentPluginValues(pluginName, agentDir string) (map[string]string, error) {
	status, err := runConnectPluginStatus(pluginName, nil)
	if err != nil || status == nil || !status.Started {
		return nil, nil
	}

	svc, err := connectsvc.NewService(connectsvc.Options{
		DBPath:   resolveIntegrationDBPath(),
		AgentDir: agentDir,
		CacheTTL: time.Nanosecond,
	})
	if err != nil {
		return nil, err
	}
	defer svc.Close()

	config, err := svc.GetMetaConfig(pluginName, false)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "connect meta not found") {
			return nil, nil
		}
		return nil, err
	}
	if config == nil {
		return nil, nil
	}
	values := make(map[string]string, len(integrationEnvironmentPluginFields[pluginName]))
	for _, field := range integrationEnvironmentPluginFields[pluginName] {
		if value, ok := config.Meta[field.metaKey].(string); ok && strings.TrimSpace(value) != "" {
			values[field.outputKey] = value
		}
	}
	return values, nil
}

func integrationEnvironmentArgsSelectSensitivePlugin(args []string) string {
	for i, raw := range args {
		arg := strings.TrimSpace(raw)
		if !strings.HasPrefix(arg, "-") {
			continue
		}
		arg = strings.TrimLeft(arg, "-")
		key, value, hasValue := strings.Cut(arg, "=")
		if !strings.EqualFold(key, "name") {
			continue
		}
		if hasValue {
			if pluginName := integrationEnvironmentCanonicalPluginName(strings.TrimSpace(value)); pluginName != "" {
				return pluginName
			}
			continue
		}
		if i+1 < len(args) {
			if pluginName := integrationEnvironmentCanonicalPluginName(strings.TrimSpace(args[i+1])); pluginName != "" {
				return pluginName
			}
		}
	}
	return ""
}

func integrationEnvironmentCanonicalPluginName(name string) string {
	for pluginName := range integrationEnvironmentPluginFields {
		if strings.EqualFold(name, pluginName) {
			return pluginName
		}
	}
	return ""
}
