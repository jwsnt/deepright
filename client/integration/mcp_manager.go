package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"integration/mcpproxy"
)

const (
	integrationMCPDefaultInterval = time.Minute
	integrationMCPMaxConnections  = 64
)

type integrationMCPProxySettings struct {
	interval    time.Duration
	connections int
	timeout     mcpproxy.Timeout
}

func sameMCPTimeout(left, right mcpproxy.Timeout) bool {
	return sameMCPTimeoutValue(left.Connect, right.Connect) && sameMCPTimeoutValue(left.Read, right.Read)
}

func sameMCPTimeoutValue(left, right *int64) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

func cloneMCPTimeout(timeout mcpproxy.Timeout) mcpproxy.Timeout {
	return mcpproxy.Timeout{
		Connect: cloneMCPTimeoutValue(timeout.Connect),
		Read:    cloneMCPTimeoutValue(timeout.Read),
	}
}

type integrationMCPProxySource struct {
	path           string
	modTime        int64
	size           int64
	digest         [sha256.Size]byte
	resolvedDigest [sha256.Size]byte
	present        bool
	err            string
}

type integrationMCPProxySourceState struct {
	Path           string `json:"path"`
	ModTime        int64  `json:"modTime"`
	Size           int64  `json:"size"`
	Digest         string `json:"digest"`
	ResolvedDigest string `json:"resolvedDigest,omitempty"`
	Present        bool   `json:"present"`
	Error          string `json:"error,omitempty"`
}

type integrationMCPProxyManager struct {
	mu               sync.RWMutex
	deviceIDProvider func() string
	cachePath        string
	sourcePath       string
	proxy            *mcpproxy.Proxy
	interval         time.Duration
	connections      int
	timeout          mcpproxy.Timeout
	proxyInterval    time.Duration
	proxyConnections int
	proxyTimeout     mcpproxy.Timeout
	source           integrationMCPProxySource
	hasSource        bool
	agentScopes      map[string]*integrationMCPProxyScope
	closed           bool
}

type integrationMCPCallRequest struct {
	Method          string          `json:"method"`
	Server          string          `json:"server"`
	Params          json.RawMessage `json:"params,omitempty"`
	Agent           string          `json:"agent,omitempty"`
	AgentDir        string          `json:"agentDir,omitempty"`
	MCPChat         string          `json:"mcpChat,omitempty"`
	MCPConversation string          `json:"mcpConversation,omitempty"`
	MCPLanguage     string          `json:"mcpLanguage,omitempty"`
	MCPSystem       string          `json:"mcpSystem,omitempty"`
	MCPRegion       string          `json:"mcpRegion,omitempty"`
	MCPBrand        string          `json:"mcpBrand,omitempty"`
	MCPModel        string          `json:"mcpModel,omitempty"`
}

func (request integrationMCPCallRequest) requestHeaders() map[string]string {
	values := []struct {
		name  string
		value string
	}{
		{name: "mcp-chat", value: request.MCPChat},
		{name: "mcp-conversation", value: request.MCPConversation},
		{name: "mcp-language", value: request.MCPLanguage},
		{name: "mcp-system", value: request.MCPSystem},
		{name: "mcp-region", value: request.MCPRegion},
		{name: "mcp-brand", value: request.MCPBrand},
		{name: "mcp-model", value: request.MCPModel},
	}
	headers := make(map[string]string, len(values))
	for _, item := range values {
		if strings.TrimSpace(item.value) != "" {
			headers[item.name] = item.value
		}
	}
	return headers
}

type integrationMCPProxyScope struct {
	mu               sync.RWMutex
	deviceIDProvider func() string
	agentName        string
	agentDir         string
	cachePath        string
	sourcePath       string
	proxy            *mcpproxy.Proxy
	interval         time.Duration
	connections      int
	timeout          mcpproxy.Timeout
	proxyInterval    time.Duration
	proxyConnections int
	proxyTimeout     mcpproxy.Timeout
	source           integrationMCPProxySource
	hasSource        bool
	closed           bool
}

func newIntegrationMCPProxyManager(deviceIDProvider func() string) (*integrationMCPProxyManager, error) {
	_, cachePath, sourcePath, err := integrationMCPProxyPaths()
	if err != nil {
		return nil, err
	}
	manager := &integrationMCPProxyManager{
		deviceIDProvider: deviceIDProvider,
		cachePath:        cachePath,
		sourcePath:       sourcePath,
		interval:         integrationMCPDefaultInterval,
		connections:      1,
		agentScopes:      make(map[string]*integrationMCPProxyScope),
	}
	if source, ok := readIntegrationMCPProxySourceState(manager.sourcePath); ok {
		manager.source = source
		manager.hasSource = true
	}
	return manager, nil
}

func readIntegrationMCPProxySourceState(path string) (integrationMCPProxySource, bool) {
	var state integrationMCPProxySourceState
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &state) != nil {
		return integrationMCPProxySource{}, false
	}
	var digest [sha256.Size]byte
	if state.Digest != "" {
		decoded, err := hex.DecodeString(state.Digest)
		if err != nil || len(decoded) != len(digest) {
			return integrationMCPProxySource{}, false
		}
		copy(digest[:], decoded)
	}
	var resolvedDigest [sha256.Size]byte
	if state.ResolvedDigest != "" {
		decoded, err := hex.DecodeString(state.ResolvedDigest)
		if err != nil || len(decoded) != len(resolvedDigest) {
			return integrationMCPProxySource{}, false
		}
		copy(resolvedDigest[:], decoded)
	}
	return integrationMCPProxySource{
		path:           state.Path,
		modTime:        state.ModTime,
		size:           state.Size,
		digest:         digest,
		resolvedDigest: resolvedDigest,
		present:        state.Present,
		err:            state.Error,
	}, true
}

func writeIntegrationMCPProxySourceState(path string, source integrationMCPProxySource) error {
	state := integrationMCPProxySourceState{
		Path:           source.path,
		ModTime:        source.modTime,
		Size:           source.size,
		Digest:         hex.EncodeToString(source.digest[:]),
		ResolvedDigest: hex.EncodeToString(source.resolvedDigest[:]),
		Present:        source.present,
		Error:          source.err,
	}
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".mcp-source-*")
	if err != nil {
		return err
	}
	tempPath := file.Name()
	defer os.Remove(tempPath)
	if err := file.Chmod(0o600); err != nil {
		file.Close()
		return err
	}
	if _, err := file.Write(append(data, '\n')); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(tempPath, path)
}

func readIntegrationMCPProxySettings() (integrationMCPProxySettings, error) {
	settings := integrationMCPProxySettings{interval: integrationMCPDefaultInterval, connections: 1}
	raw, _, err := readIntegrationStartupConfigRaw()
	if err != nil {
		return settings, err
	}
	mcpValue, ok := raw["mcp"]
	if !ok {
		return settings, nil
	}
	mcpSettings, ok := mcpValue.(map[string]interface{})
	if !ok || mcpSettings == nil {
		return settings, errors.New("config/config.json mcp must be an object")
	}
	if intervalValue, ok := mcpSettings["interval"].(json.Number); ok {
		if seconds, err := intervalValue.Int64(); err == nil && seconds > 0 && seconds <= int64((1<<63-1)/int64(time.Second)) {
			settings.interval = time.Duration(seconds) * time.Second
		}
	}
	if connectionsRaw, exists := mcpSettings["connections"]; exists {
		connectionsValue, ok := connectionsRaw.(json.Number)
		if !ok {
			return settings, errors.New("config/config.json mcp.connections must be an integer")
		}
		count, err := connectionsValue.Int64()
		if err != nil || count < 1 || count > integrationMCPMaxConnections {
			return settings, fmt.Errorf("config/config.json mcp.connections must be between 1 and %d", integrationMCPMaxConnections)
		}
		settings.connections = int(count)
	}
	if timeoutRaw, exists := mcpSettings["timeout"]; exists {
		settings.timeout = parseIntegrationMCPTimeoutDefaults(timeoutRaw)
	}
	return settings, nil
}

func parseIntegrationMCPTimeoutDefaults(raw any) mcpproxy.Timeout {
	encoded, err := json.Marshal(raw)
	if err != nil {
		invalid := int64(-1)
		return mcpproxy.Timeout{Connect: &invalid, Read: cloneMCPTimeoutValue(&invalid)}
	}
	if string(encoded) == "null" {
		return mcpproxy.Timeout{}
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &fields); err != nil || fields == nil {
		invalidConnect, invalidRead := int64(-1), int64(-1)
		return mcpproxy.Timeout{Connect: &invalidConnect, Read: &invalidRead}
	}
	var timeout mcpproxy.Timeout
	for name, target := range map[string]**int64{"connect": &timeout.Connect, "read": &timeout.Read} {
		value, ok := fields[name]
		if !ok || string(value) == "null" {
			continue
		}
		var milliseconds int64
		if err := json.Unmarshal(value, &milliseconds); err != nil {
			milliseconds = -1
		}
		*target = &milliseconds
	}
	return timeout
}

func integrationMCPDataDir() (string, error) {
	switch integrationRuntimeGOOS {
	case "darwin":
		home, err := integrationUserHomeFn()
		if err != nil || strings.TrimSpace(home) == "" {
			return "", errors.New("cannot resolve macOS user directory for MCP config")
		}
		return filepath.Join(home, "Library", "Containers", integrationBundleID, "Data", "Library", "Application Support", integrationRuntimeAppDir), nil
	case "linux":
		if integrationBrowserIsWSL() {
			home, err := integrationUserHomeFn()
			if err != nil || strings.TrimSpace(home) == "" {
				return "", errors.New("cannot resolve WSL user directory for MCP config")
			}
			return filepath.Join(home, integrationRuntimeAppDir), nil
		}
		dataHome := strings.TrimSpace(os.Getenv("XDG_DATA_HOME"))
		if filepath.IsAbs(dataHome) {
			return filepath.Join(dataHome, integrationRuntimeAppDir), nil
		}
		home, err := integrationUserHomeFn()
		if err != nil || strings.TrimSpace(home) == "" {
			return "", errors.New("cannot resolve Linux user directory for MCP config")
		}
		return filepath.Join(home, ".local", "share", integrationRuntimeAppDir), nil
	case "windows":
		localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
		if localAppData == "" {
			return "", errors.New("LOCALAPPDATA is not set; cannot resolve Windows MCP config directory")
		}
		return filepath.Join(localAppData, "DeepRight"), nil
	default:
		return "", fmt.Errorf("MCP config directory is unsupported on %s", integrationRuntimeGOOS)
	}
}

func integrationMCPProxyPaths() (configPath, cachePath, sourcePath string, err error) {
	dataDir, err := integrationMCPDataDir()
	if err != nil {
		return "", "", "", fmt.Errorf("resolve MCP data directory: %w", err)
	}
	dataDir, err = filepath.Abs(dataDir)
	if err != nil {
		return "", "", "", fmt.Errorf("resolve absolute MCP data directory: %w", err)
	}
	return integrationMCPProxyPathsForConfig(filepath.Join(dataDir, "mcp.json"))
}

func integrationMCPProxyPathsForConfig(configPath string) (absoluteConfigPath, cachePath, sourcePath string, err error) {
	return integrationMCPProxyPathsForScope(configPath, "")
}

func integrationMCPProxyPathsForScope(configPath, agentScope string) (absoluteConfigPath, cachePath, sourcePath string, err error) {
	configPath = strings.TrimSpace(configPath)
	if configPath == "" {
		return "", "", "", errors.New("MCP config path is empty")
	}
	absPath, err := filepath.Abs(configPath)
	if err != nil {
		return "", "", "", fmt.Errorf("resolve absolute MCP config path: %w", err)
	}
	cacheDir := filepath.Join(filepath.Dir(absPath), "mcp-cache")
	cacheName := "global"
	if agentScope = strings.TrimSpace(agentScope); agentScope != "" {
		digest := sha256.Sum256([]byte(agentScope))
		cacheName = "agent-" + hex.EncodeToString(digest[:8])
	}
	cachePath = filepath.Join(cacheDir, cacheName+".json")
	return absPath, cachePath, cachePath + ".source.json", nil
}

func integrationMCPConfigPathForAgent(agentName string) (string, error) {
	return integrationMCPConfigPathForAgentDir(agentName, "")
}

func integrationMCPConfigPathForAgentDir(agentName, agentDir string) (string, error) {
	name := strings.TrimSpace(agentName)
	if name == "" {
		configPath, _, _, err := integrationMCPProxyPaths()
		return configPath, err
	}
	if name != agentName || name == "." || name == ".." || strings.ContainsAny(name, `/\\`) {
		return "", errors.New("agent name must be a single directory name")
	}
	agentRoot, err := resolveIntegrationAgentDir(agentDir)
	if err != nil {
		return "", fmt.Errorf("resolve Agent root directory: %w", err)
	}
	agentPath := filepath.Join(agentRoot, name)
	info, err := os.Stat(agentPath)
	if err == nil {
		if !info.IsDir() {
			return "", fmt.Errorf("Agent %q is not a directory under agent-dir %s", name, agentRoot)
		}
	} else if errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("Agent %q does not exist under agent-dir %s", name, agentRoot)
	} else {
		return "", fmt.Errorf("inspect Agent directory %s: %w", agentPath, err)
	}

	agentConfig := filepath.Join(agentPath, "mcp.json")
	info, err = os.Stat(agentConfig)
	if err == nil {
		if !info.Mode().IsRegular() {
			return "", fmt.Errorf("Agent MCP config is not a regular file: %s", agentConfig)
		}
		return filepath.Abs(agentConfig)
	}
	if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("inspect Agent MCP config %s: %w", agentConfig, err)
	}
	configPath, _, _, err := integrationMCPProxyPaths()
	return configPath, err
}

func loadIntegrationMCPProxyConfig() (integrationMCPProxySettings, integrationMCPProxySource, mcpproxy.Config, error) {
	settings, settingsErr := readIntegrationMCPProxySettings()
	configPath, _, _, pathErr := integrationMCPProxyPaths()
	if pathErr != nil {
		return settings, integrationMCPProxySource{err: pathErr.Error()}, mcpproxy.Config{Servers: map[string]mcpproxy.Server{}}, pathErr
	}
	return loadIntegrationMCPProxyConfigAt(settings, configPath, settingsErr)
}

func loadIntegrationMCPProxyConfigForAgent(agentName, agentDir string) (integrationMCPProxySettings, integrationMCPProxySource, mcpproxy.Config, error) {
	settings, settingsErr := readIntegrationMCPProxySettings()
	configPath, pathErr := integrationMCPConfigPathForAgentDir(agentName, agentDir)
	if pathErr != nil {
		return settings, integrationMCPProxySource{err: pathErr.Error()}, mcpproxy.Config{Servers: map[string]mcpproxy.Server{}}, pathErr
	}
	return loadIntegrationMCPProxyConfigAt(settings, configPath, settingsErr)
}

func loadIntegrationMCPProxyConfigAt(settings integrationMCPProxySettings, configPath string, settingsErr error) (integrationMCPProxySettings, integrationMCPProxySource, mcpproxy.Config, error) {
	source := integrationMCPProxySource{path: configPath}
	emptyConfig := mcpproxy.Config{Servers: map[string]mcpproxy.Server{}}
	if settingsErr != nil {
		source.err = settingsErr.Error()
		return settings, source, emptyConfig, settingsErr
	}
	info, err := os.Stat(configPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			source.err = "MCP config file does not exist"
			return settings, source, emptyConfig, nil
		}
		source.err = err.Error()
		return settings, source, emptyConfig, fmt.Errorf("stat MCP config %s: %w", configPath, err)
	}
	if !info.Mode().IsRegular() {
		source.err = "mcp.json is not a regular file"
		return settings, source, emptyConfig, errors.New(source.err)
	}
	data, err := os.ReadFile(configPath)
	if err != nil {
		source.err = err.Error()
		return settings, source, emptyConfig, fmt.Errorf("read MCP config %s: %w", configPath, err)
	}
	if latestInfo, statErr := os.Stat(configPath); statErr == nil {
		info = latestInfo
	}
	source.present = true
	source.modTime = info.ModTime().UnixNano()
	source.size = info.Size()
	source.digest = sha256.Sum256(data)
	config, err := mcpproxy.ParseConfigWithEnvironment(data, integrationUserEnvironmentLookup)
	if err != nil {
		// Treat an unreadable MCP definition as no configured services so refresh
		// closes stale sessions instead of retaining connections from old data.
		source = integrationMCPProxySource{path: configPath, err: err.Error()}
		return settings, source, emptyConfig, nil
	}
	for name, server := range config.Servers {
		if server.TimeoutError != "" {
			server.TimeoutError = fmt.Sprintf("mcpServers.%s: %s", name, server.TimeoutError)
		} else {
			if server.Timeout.Connect == nil {
				server.Timeout.Connect = cloneMCPTimeoutValue(settings.timeout.Connect)
			}
			if server.Timeout.Read == nil {
				server.Timeout.Read = cloneMCPTimeoutValue(settings.timeout.Read)
			}
			var problems []string
			if err := server.Timeout.Validate(); err != nil {
				problems = append(problems, fmt.Sprintf("resolved service/config timeout: %v", err))
			}
			var missing []string
			if server.Timeout.Connect == nil {
				missing = append(missing, "timeout.connect")
			}
			if server.Timeout.Read == nil {
				missing = append(missing, "timeout.read")
			}
			if len(missing) > 0 {
				problems = append(problems, fmt.Sprintf("%s is missing from service mcp.json and config/config.json mcp.timeout", strings.Join(missing, " and ")))
			}
			if len(problems) > 0 {
				server.TimeoutError = strings.Join(problems, "; ")
			}
		}
		config.Servers[name] = server
	}
	for name, server := range config.Servers {
		if server.Type != "stdio" {
			continue
		}
		if resolved, resolveErr := integrationCommandLookPath(server.Command); resolveErr == nil {
			server.Command = resolved
			config.Servers[name] = server
		}
	}
	resolvedConfig, err := json.Marshal(config)
	if err != nil {
		return settings, source, emptyConfig, fmt.Errorf("fingerprint resolved MCP configuration: %w", err)
	}
	source.resolvedDigest = sha256.Sum256(resolvedConfig)
	return settings, source, config, nil
}

func cloneMCPTimeoutValue(value *int64) *int64 {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func prepareIntegrationMCPProxyCache(source integrationMCPProxySource, agentName, agentDir string) (string, error) {
	cacheScope := ""
	if strings.TrimSpace(agentName) != "" {
		root, err := resolveIntegrationAgentDir(agentDir)
		if err != nil {
			return "", fmt.Errorf("resolve Agent root directory for MCP cache: %w", err)
		}
		cacheScope = filepath.Clean(root) + "\x00" + strings.TrimSpace(agentName)
	}
	_, cachePath, sourcePath, err := integrationMCPProxyPathsForScope(source.path, cacheScope)
	if err != nil {
		return "", err
	}
	previous, hasPrevious := readIntegrationMCPProxySourceState(sourcePath)
	if !hasPrevious || previous != source {
		if err := mcpproxy.ClearCache(cachePath); err != nil {
			return "", fmt.Errorf("clear MCP cache after configuration change: %w", err)
		}
		if err := writeIntegrationMCPProxySourceState(sourcePath, source); err != nil {
			return "", fmt.Errorf("save MCP configuration fingerprint: %w", err)
		}
	}
	return cachePath, nil
}

func callIntegrationMCPDirect(ctx context.Context, agentName, agentDir, serverName, method string, params json.RawMessage) (json.RawMessage, error) {
	settings, source, config, loadErr := loadIntegrationMCPProxyConfigForAgent(agentName, agentDir)
	if source.path == "" {
		return nil, loadErr
	}
	cachePath, err := prepareIntegrationMCPProxyCache(source, agentName, agentDir)
	if err != nil {
		return nil, err
	}
	if loadErr != nil {
		return nil, loadErr
	}
	serverName = strings.TrimSpace(serverName)
	server, ok := config.Servers[serverName]
	if !ok {
		if !source.present {
			return nil, fmt.Errorf("MCP configuration does not exist: %s", source.path)
		}
		return nil, fmt.Errorf("MCP server %q is not configured", serverName)
	}
	selectedConfig := mcpproxy.Config{Servers: map[string]mcpproxy.Server{serverName: server}}
	deviceIDProvider, err := currentIntegrationMCPDeviceIDProvider()
	if err != nil {
		return nil, err
	}
	proxy, err := mcpproxy.NewForAgentWithDeviceIDProvider(selectedConfig, settings.interval, cachePath, agentName, 1, deviceIDProvider)
	if err != nil {
		return nil, fmt.Errorf("initialize MCP client: %w", err)
	}
	defer proxy.Close()

	result, err := proxy.Call(ctx, serverName, method, params)
	if !errors.Is(err, mcpproxy.ErrServerNotConnected) {
		return result, err
	}
	if connectErr := proxy.Connect(ctx)[serverName]; connectErr != nil {
		return nil, fmt.Errorf("connect MCP server %q: %w", serverName, connectErr)
	}
	return proxy.Call(ctx, serverName, method, params)
}

func listIntegrationMCPDirect(ctx context.Context, agentName, agentDir string) ([]mcpproxy.ServerDescription, error) {
	settings, source, config, loadErr := loadIntegrationMCPProxyConfigForAgent(agentName, agentDir)
	if source.path == "" {
		return nil, loadErr
	}
	cachePath, err := prepareIntegrationMCPProxyCache(source, agentName, agentDir)
	if err != nil {
		return nil, err
	}
	if loadErr != nil {
		return nil, loadErr
	}
	deviceIDProvider, err := currentIntegrationMCPDeviceIDProvider()
	if err != nil {
		return nil, err
	}
	proxy, err := mcpproxy.NewForAgentWithDeviceIDProvider(config, settings.interval, cachePath, agentName, 1, deviceIDProvider)
	if err != nil {
		return nil, fmt.Errorf("initialize MCP client: %w", err)
	}
	defer proxy.Close()
	return proxy.DescribeServers(ctx)
}

// currentIntegrationMCPDeviceIDProvider resolves the active device ID from
// the saved Integration setting, bundled config, or generated system ID.
func currentIntegrationMCPDeviceIDProvider() (func() string, error) {
	configuredDevice, found, err := readIntegrationPersistentDeviceID()
	if err != nil {
		return nil, fmt.Errorf("read saved Integration device ID: %w", err)
	}
	if !found {
		configuredDevice, err = readIntegrationConfiguredDevice()
		if err != nil {
			return nil, fmt.Errorf("read Integration device configuration: %w", err)
		}
	}
	state := newIntegrationDeviceState("", configuredDevice, integrationGenerateDeviceID())
	if found {
		state.setSavedDeviceID(configuredDevice)
	}
	deviceID := strings.TrimSpace(state.effectiveDeviceID())
	if deviceID == "" {
		return nil, errors.New("Integration device ID is empty")
	}
	return func() string {
		if savedDeviceID, found, err := readIntegrationPersistentDeviceID(); err == nil && found {
			state.setSavedDeviceID(savedDeviceID)
		}
		return strings.TrimSpace(state.effectiveDeviceID())
	}, nil
}

func integrationMCPListJSONForAgent(ctx context.Context, agentName, agentDir string) string {
	agentName = strings.TrimSpace(agentName)
	if agentName == "" {
		return ""
	}
	servers, err := listIntegrationMCPDirect(ctx, agentName, agentDir)
	if err != nil || len(servers) == 0 {
		return ""
	}
	encoded, err := json.Marshal(servers)
	if err != nil {
		return ""
	}
	return string(encoded)
}

func (m *integrationMCPProxyManager) Run(ctx context.Context) {
	if m == nil {
		return
	}
	_ = m.refresh(ctx)
	m.refreshAgentScopes(ctx)
	timer := time.NewTimer(m.currentInterval())
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			_ = m.Close()
			return
		case <-timer.C:
			_ = m.refresh(ctx)
			m.refreshAgentScopes(ctx)
			timer.Reset(m.currentInterval())
		}
	}
}

func (m *integrationMCPProxyManager) currentInterval() time.Duration {
	if m == nil {
		return integrationMCPDefaultInterval
	}
	settings, err := readIntegrationMCPProxySettings()
	if err == nil && settings.interval > 0 {
		return settings.interval
	}
	m.mu.RLock()
	interval := m.interval
	m.mu.RUnlock()
	if interval <= 0 {
		return integrationMCPDefaultInterval
	}
	return interval
}

func (m *integrationMCPProxyManager) refresh(ctx context.Context) error {
	if m == nil {
		return nil
	}
	settings, source, config, loadErr := loadIntegrationMCPProxyConfig()
	if loadErr != nil {
		log.Printf("[mcp] global config reload failed; retaining existing connections: %v", loadErr)
		return loadErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return errors.New("MCP proxy manager is closed")
	}
	m.interval = settings.interval
	if m.interval <= 0 {
		m.interval = integrationMCPDefaultInterval
	}
	m.connections = settings.connections
	if m.connections <= 0 {
		m.connections = 1
	}
	m.timeout = cloneMCPTimeout(settings.timeout)
	changed := !m.hasSource || source != m.source
	if source.err != "" && (changed || m.proxy == nil) {
		log.Printf("[mcp] global MCP config unavailable; using no services: path=%s reason=%q", source.path, source.err)
	}
	if changed {
		if err := mcpproxy.ClearCache(m.cachePath); err != nil {
			log.Printf("[mcp] clear list cache failed: %v", err)
		}
	}
	if m.proxy == nil {
		m.proxy = m.newProxy(ctx, config)
		m.proxyInterval = m.interval
		m.proxyConnections = m.connections
		m.proxyTimeout = cloneMCPTimeout(m.timeout)
	} else {
		if changed || m.proxyConnections != m.connections || !sameMCPTimeout(m.proxyTimeout, m.timeout) {
			if err := m.proxy.Reconfigure(config, m.connections); err != nil {
				log.Printf("[mcp] reconcile global MCP services failed: %v", err)
			}
			m.proxyConnections = m.connections
			m.proxyTimeout = cloneMCPTimeout(m.timeout)
		}
		if m.proxyInterval != m.interval {
			if err := m.proxy.SetInterval(m.interval); err != nil {
				log.Printf("[mcp] update cache interval failed: %v", err)
			}
			m.proxyInterval = m.interval
		}
		for name, connectErr := range m.proxy.Connect(ctx) {
			log.Printf("[mcp] reconnect global remote server %q failed: %v", name, connectErr)
		}
	}
	m.source = source
	m.hasSource = true
	if changed {
		if err := writeIntegrationMCPProxySourceState(m.sourcePath, source); err != nil {
			log.Printf("[mcp] save configuration fingerprint failed: %v", err)
		}
	}
	if m.proxy != nil {
		if len(config.Servers) > 0 {
			log.Printf("[mcp] loaded %d global remote service(s) from %s", len(config.Servers), source.path)
		}
	}
	return nil
}

func (m *integrationMCPProxyManager) refreshForRequest(ctx context.Context) error {
	if m == nil {
		return errors.New("MCP proxy manager is not initialized")
	}
	settings, source, _, err := loadIntegrationMCPProxyConfig()
	if err != nil {
		log.Printf("[mcp] global config check failed; retaining existing connections: %v", err)
		return err
	}
	m.mu.RLock()
	needsRefresh := !m.closed && (!m.hasSource || m.proxy == nil || source != m.source || settings.interval != m.interval || settings.connections != m.connections || !sameMCPTimeout(settings.timeout, m.timeout))
	m.mu.RUnlock()
	if needsRefresh {
		if err := m.refresh(ctx); err != nil {
			return err
		}
	}
	return nil
}

func (m *integrationMCPProxyManager) newProxy(ctx context.Context, config mcpproxy.Config) *mcpproxy.Proxy {
	proxy, err := mcpproxy.NewForAgentWithDeviceIDProvider(config, m.interval, m.cachePath, "global", m.connections, m.deviceIDProvider)
	if err != nil {
		log.Printf("[mcp] initialize proxy failed: %v", err)
		return nil
	}
	for name, connectErr := range proxy.Connect(ctx) {
		log.Printf("[mcp] connect global remote server %q failed: %v", name, connectErr)
	}
	return proxy
}

func (m *integrationMCPProxyManager) Call(ctx context.Context, server, method string, params json.RawMessage) (json.RawMessage, error) {
	if m == nil {
		return nil, errors.New("MCP proxy manager is not initialized")
	}
	if err := m.refreshForRequest(ctx); err != nil {
		return nil, err
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.closed {
		return nil, errors.New("MCP proxy manager is closed")
	}
	if m.proxy == nil {
		return nil, errors.New("MCP services are still loading")
	}
	return callIntegrationMCPProxy(ctx, m.proxy, server, method, params)
}

func callIntegrationMCPProxy(ctx context.Context, proxy *mcpproxy.Proxy, server, method string, params json.RawMessage) (json.RawMessage, error) {
	result, err := proxy.Call(ctx, server, method, params)
	if !errors.Is(err, mcpproxy.ErrServerNotConnected) {
		return result, err
	}
	server = strings.TrimSpace(server)
	if connectErr := proxy.Connect(ctx)[server]; connectErr != nil {
		return nil, fmt.Errorf("connect MCP server %q: %w", server, connectErr)
	}
	return proxy.Call(ctx, server, method, params)
}

func (m *integrationMCPProxyManager) CallForAgent(ctx context.Context, agentName, agentDir, server, method string, params json.RawMessage) (json.RawMessage, error) {
	if strings.TrimSpace(agentName) == "" {
		return m.Call(ctx, server, method, params)
	}
	scope, key, err := m.agentScope(agentName, agentDir)
	if err != nil {
		return nil, err
	}
	result, callErr := scope.Call(ctx, server, method, params)
	if scope.isClosed() {
		m.removeAgentScope(key, scope)
	}
	return result, callErr
}

func (m *integrationMCPProxyManager) DescribeServersForAgent(ctx context.Context, agentName, agentDir string) ([]mcpproxy.ServerDescription, error) {
	if m == nil {
		return nil, errors.New("MCP proxy manager is not initialized")
	}
	if strings.TrimSpace(agentName) == "" {
		if err := m.refreshForRequest(ctx); err != nil {
			return nil, err
		}
		m.mu.RLock()
		defer m.mu.RUnlock()
		if m.closed {
			return nil, errors.New("MCP proxy manager is closed")
		}
		if m.proxy == nil {
			return nil, errors.New("MCP services are still loading")
		}
		return m.proxy.DescribeServers(ctx)
	}
	scope, key, err := m.agentScope(agentName, agentDir)
	if err != nil {
		return nil, err
	}
	servers, listErr := scope.DescribeServers(ctx)
	if scope.isClosed() {
		m.removeAgentScope(key, scope)
	}
	return servers, listErr
}

func (m *integrationMCPProxyManager) agentScope(agentName, agentDir string) (*integrationMCPProxyScope, string, error) {
	if m == nil {
		return nil, "", errors.New("MCP proxy manager is not initialized")
	}
	agentName = strings.TrimSpace(agentName)
	if agentName == "" {
		return nil, "", errors.New("Agent name must not be empty")
	}
	root, err := resolveIntegrationAgentDir(agentDir)
	if err != nil {
		return nil, "", fmt.Errorf("resolve Agent root directory: %w", err)
	}
	if _, err := integrationMCPConfigPathForAgentDir(agentName, root); err != nil {
		return nil, "", err
	}
	key := filepath.Clean(root) + "\x00" + agentName
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil, "", errors.New("MCP proxy manager is closed")
	}
	if m.agentScopes == nil {
		m.agentScopes = make(map[string]*integrationMCPProxyScope)
	}
	scope := m.agentScopes[key]
	if scope == nil {
		scope = &integrationMCPProxyScope{
			deviceIDProvider: m.deviceIDProvider,
			agentName:        agentName,
			agentDir:         root,
			interval:         integrationMCPDefaultInterval,
			connections:      1,
		}
		m.agentScopes[key] = scope
	}
	return scope, key, nil
}

func (m *integrationMCPProxyManager) removeAgentScope(key string, scope *integrationMCPProxyScope) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.agentScopes[key] == scope {
		delete(m.agentScopes, key)
	}
}

func (m *integrationMCPProxyManager) refreshAgentScopes(ctx context.Context) {
	m.mu.RLock()
	scopes := make([]*integrationMCPProxyScope, 0, len(m.agentScopes))
	for _, scope := range m.agentScopes {
		scopes = append(scopes, scope)
	}
	m.mu.RUnlock()
	for _, scope := range scopes {
		if err := scope.refresh(ctx); err != nil {
			log.Printf("[mcp] Agent %q proxy refresh failed: %v", scope.agentName, err)
			if scope.isClosed() {
				m.removeAgentScope(filepath.Clean(scope.agentDir)+"\x00"+scope.agentName, scope)
			}
			continue
		}
		scope.connect(ctx)
	}
}

func (s *integrationMCPProxyScope) refresh(ctx context.Context) error {
	if s == nil {
		return errors.New("MCP Agent proxy scope is not initialized")
	}
	settings, source, config, loadErr := loadIntegrationMCPProxyConfigForAgent(s.agentName, s.agentDir)
	if loadErr != nil {
		if strings.Contains(loadErr.Error(), "does not exist under agent-dir") || strings.Contains(loadErr.Error(), "is not a directory under agent-dir") {
			_ = s.Close()
		}
		return loadErr
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errors.New("MCP Agent proxy scope is closed")
	}
	cachePath, err := prepareIntegrationMCPProxyCache(source, s.agentName, s.agentDir)
	if err != nil {
		return err
	}
	s.interval = settings.interval
	if s.interval <= 0 {
		s.interval = integrationMCPDefaultInterval
	}
	s.connections = settings.connections
	if s.connections <= 0 {
		s.connections = 1
	}
	s.timeout = cloneMCPTimeout(settings.timeout)
	changed := !s.hasSource || source != s.source
	if source.err != "" && (changed || s.proxy == nil) {
		log.Printf("[mcp] Agent %q MCP config unavailable; using no services: path=%s reason=%q", s.agentName, source.path, source.err)
	}
	if s.proxy == nil {
		s.proxy = mcpproxyForScope(config, s.interval, s.connections, cachePath, s.agentName, s.deviceIDProvider, ctx)
		s.proxyInterval = s.interval
		s.proxyConnections = s.connections
		s.proxyTimeout = cloneMCPTimeout(s.timeout)
	} else {
		needsConnect := false
		if changed || s.proxyConnections != s.connections || !sameMCPTimeout(s.proxyTimeout, s.timeout) {
			if err := s.proxy.Reconfigure(config, s.connections); err != nil {
				log.Printf("[mcp] Agent %q service reconciliation failed: %v", s.agentName, err)
			}
			s.proxyConnections = s.connections
			s.proxyTimeout = cloneMCPTimeout(s.timeout)
			needsConnect = true
		}
		if s.proxyInterval != s.interval {
			if err := s.proxy.SetInterval(s.interval); err != nil {
				log.Printf("[mcp] Agent %q update cache interval failed: %v", s.agentName, err)
			}
			s.proxyInterval = s.interval
		}
		if needsConnect {
			for name, connectErr := range s.proxy.Connect(ctx) {
				log.Printf("[mcp] Agent %q connect remote server %q failed: %v", s.agentName, name, connectErr)
			}
		}
	}
	s.source = source
	s.hasSource = true
	s.cachePath = cachePath
	s.sourcePath = cachePath + ".source.json"
	return nil
}

func mcpproxyForScope(config mcpproxy.Config, interval time.Duration, connections int, cachePath, agentName string, deviceIDProvider func() string, ctx context.Context) *mcpproxy.Proxy {
	proxy, err := mcpproxy.NewForAgentWithDeviceIDProvider(config, interval, cachePath, agentName, connections, deviceIDProvider)
	if err != nil {
		log.Printf("[mcp] Agent %q initialize proxy failed: %v", agentName, err)
		return nil
	}
	for name, connectErr := range proxy.Connect(ctx) {
		log.Printf("[mcp] Agent %q connect remote server %q failed: %v", agentName, name, connectErr)
	}
	return proxy
}

func (s *integrationMCPProxyScope) Call(ctx context.Context, server, method string, params json.RawMessage) (json.RawMessage, error) {
	if err := s.refresh(ctx); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return nil, errors.New("MCP Agent proxy scope is closed")
	}
	if s.proxy == nil {
		return nil, errors.New("MCP Agent services are still loading")
	}
	return callIntegrationMCPProxy(ctx, s.proxy, server, method, params)
}

func (s *integrationMCPProxyScope) connect(ctx context.Context) {
	if s == nil {
		return
	}
	s.mu.RLock()
	if s.closed || s.proxy == nil {
		s.mu.RUnlock()
		return
	}
	proxy := s.proxy
	agentName := s.agentName
	s.mu.RUnlock()
	for name, err := range proxy.Connect(ctx) {
		log.Printf("[mcp] Agent %q reconnect remote server %q failed: %v", agentName, name, err)
	}
}

func (s *integrationMCPProxyScope) DescribeServers(ctx context.Context) ([]mcpproxy.ServerDescription, error) {
	if err := s.refresh(ctx); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return nil, errors.New("MCP Agent proxy scope is closed")
	}
	if s.proxy == nil {
		return nil, errors.New("MCP Agent services are still loading")
	}
	return s.proxy.DescribeServers(ctx)
}

func (s *integrationMCPProxyScope) isClosed() bool {
	if s == nil {
		return true
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.closed
}

func (s *integrationMCPProxyScope) Close() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	if s.proxy == nil {
		return nil
	}
	proxy := s.proxy
	s.proxy = nil
	return proxy.Close()
}

func (m *integrationMCPProxyManager) Close() error {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil
	}
	m.closed = true
	proxy := m.proxy
	m.proxy = nil
	scopes := make([]*integrationMCPProxyScope, 0, len(m.agentScopes))
	for _, scope := range m.agentScopes {
		scopes = append(scopes, scope)
	}
	m.agentScopes = make(map[string]*integrationMCPProxyScope)
	m.mu.Unlock()
	var closeErrors []error
	if proxy != nil {
		closeErrors = append(closeErrors, proxy.Close())
	}
	for _, scope := range scopes {
		closeErrors = append(closeErrors, scope.Close())
	}
	return errors.Join(closeErrors...)
}

func handleIntegrationMCPCall(manager *integrationMCPProxyManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !isLocalManagementRequest(r) {
			http.Error(w, "MCP proxy calls are available to local clients only", http.StatusForbidden)
			return
		}
		defer r.Body.Close()
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
		decoder.DisallowUnknownFields()
		var request integrationMCPCallRequest
		if err := decoder.Decode(&request); err != nil {
			http.Error(w, "invalid MCP request: "+err.Error(), http.StatusBadRequest)
			return
		}
		if err := ensureIntegrationMCPJSONEOF(decoder); err != nil {
			http.Error(w, "invalid MCP request: "+err.Error(), http.StatusBadRequest)
			return
		}
		var result []byte
		var err error
		if request.Method == "mcp/list" {
			servers, listErr := manager.DescribeServersForAgent(r.Context(), request.Agent, request.AgentDir)
			listResponse := struct {
				Servers []mcpproxy.ServerDescription `json:"servers"`
				Error   string                       `json:"error,omitempty"`
			}{Servers: servers}
			if listErr != nil {
				listResponse.Error = listErr.Error()
			}
			result, err = json.Marshal(listResponse)
			if err == nil {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(result)
				return
			}
		} else {
			callCtx := mcpproxy.WithRequestHeaders(r.Context(), request.requestHeaders())
			result, err = manager.CallForAgent(callCtx, request.Agent, request.AgentDir, request.Server, request.Method, request.Params)
		}
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadGateway)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(result)
	}
}

func ensureIntegrationMCPJSONEOF(decoder *json.Decoder) error {
	var extra json.RawMessage
	if err := decoder.Decode(&extra); err == io.EOF {
		return nil
	} else if err != nil {
		return err
	}
	return errors.New("unexpected data after JSON value")
}
