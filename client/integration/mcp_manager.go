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

const integrationMCPDefaultInterval = time.Minute

type integrationMCPProxySettings struct {
	interval time.Duration
}

type integrationMCPProxySource struct {
	path    string
	modTime int64
	size    int64
	digest  [sha256.Size]byte
	present bool
	err     string
}

type integrationMCPProxySourceState struct {
	Path    string `json:"path"`
	ModTime int64  `json:"modTime"`
	Size    int64  `json:"size"`
	Digest  string `json:"digest"`
	Present bool   `json:"present"`
	Error   string `json:"error,omitempty"`
}

type integrationMCPProxyManager struct {
	mu            sync.RWMutex
	cachePath     string
	sourcePath    string
	proxy         *mcpproxy.Proxy
	interval      time.Duration
	proxyInterval time.Duration
	source        integrationMCPProxySource
	hasSource     bool
	closed        bool
}

type integrationMCPCallRequest struct {
	Method string          `json:"method"`
	Server string          `json:"server"`
	Params json.RawMessage `json:"params,omitempty"`
}

func newIntegrationMCPProxyManager() (*integrationMCPProxyManager, error) {
	_, cachePath, sourcePath, err := integrationMCPProxyPaths()
	if err != nil {
		return nil, err
	}
	manager := &integrationMCPProxyManager{
		cachePath:  cachePath,
		sourcePath: sourcePath,
		interval:   integrationMCPDefaultInterval,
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
	return integrationMCPProxySource{
		path:    state.Path,
		modTime: state.ModTime,
		size:    state.Size,
		digest:  digest,
		present: state.Present,
		err:     state.Error,
	}, true
}

func writeIntegrationMCPProxySourceState(path string, source integrationMCPProxySource) error {
	state := integrationMCPProxySourceState{
		Path:    source.path,
		ModTime: source.modTime,
		Size:    source.size,
		Digest:  hex.EncodeToString(source.digest[:]),
		Present: source.present,
		Error:   source.err,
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
	settings := integrationMCPProxySettings{interval: integrationMCPDefaultInterval}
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
	return settings, nil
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
	config, err := mcpproxy.ParseConfig(data)
	if err != nil {
		source.err = err.Error()
		return settings, source, emptyConfig, err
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
	return settings, source, config, nil
}

func prepareIntegrationMCPProxyCache(source integrationMCPProxySource, agentName string) (string, error) {
	_, cachePath, sourcePath, err := integrationMCPProxyPathsForScope(source.path, agentName)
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
	cachePath, err := prepareIntegrationMCPProxyCache(source, agentName)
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
	proxy, err := mcpproxy.New(selectedConfig, settings.interval, cachePath)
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
	cachePath, err := prepareIntegrationMCPProxyCache(source, agentName)
	if err != nil {
		return nil, err
	}
	if loadErr != nil {
		return nil, loadErr
	}
	proxy, err := mcpproxy.New(config, settings.interval, cachePath)
	if err != nil {
		return nil, fmt.Errorf("initialize MCP client: %w", err)
	}
	defer proxy.Close()
	return proxy.DescribeServers(ctx)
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
	m.refresh(ctx)
	timer := time.NewTimer(m.currentInterval())
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			_ = m.Close()
			return
		case <-timer.C:
			m.refresh(ctx)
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

func (m *integrationMCPProxyManager) refresh(ctx context.Context) {
	if m == nil {
		return
	}
	settings, source, config, loadErr := loadIntegrationMCPProxyConfig()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	m.interval = settings.interval
	if m.interval <= 0 {
		m.interval = integrationMCPDefaultInterval
	}
	changed := !m.hasSource || source != m.source
	if !changed {
		if m.proxy == nil {
			m.proxy = m.newProxy(ctx, config)
			m.proxyInterval = m.interval
		} else {
			if m.proxyInterval != m.interval {
				if err := m.proxy.SetInterval(m.interval); err != nil {
					log.Printf("[mcp] update cache interval failed: %v", err)
				}
				m.proxyInterval = m.interval
			}
			for name, connectErr := range m.proxy.Connect(ctx) {
				log.Printf("[mcp] reconnect remote server %q failed: %v", name, connectErr)
			}
		}
		return
	}
	if loadErr != nil {
		log.Printf("[mcp] config reload failed; clearing remote services: %v", loadErr)
	}
	oldProxy := m.proxy
	m.proxy = nil
	if oldProxy != nil {
		if err := oldProxy.Close(); err != nil {
			log.Printf("[mcp] close old remote sessions failed: %v", err)
		}
	}
	if err := mcpproxy.ClearCache(m.cachePath); err != nil {
		log.Printf("[mcp] clear list cache failed: %v", err)
	}

	m.proxy = m.newProxy(ctx, config)
	m.proxyInterval = m.interval
	m.source = source
	m.hasSource = true
	if err := writeIntegrationMCPProxySourceState(m.sourcePath, source); err != nil {
		log.Printf("[mcp] save configuration fingerprint failed: %v", err)
	}
	if m.proxy == nil {
		return
	}
	if len(config.Servers) == 0 {
		log.Printf("[mcp] no remote services configured")
	} else {
		log.Printf("[mcp] loaded %d remote service(s) from %s", len(config.Servers), source.path)
	}
}

func (m *integrationMCPProxyManager) newProxy(ctx context.Context, config mcpproxy.Config) *mcpproxy.Proxy {
	proxy, err := mcpproxy.New(config, m.interval, m.cachePath)
	if err != nil {
		log.Printf("[mcp] initialize proxy failed: %v", err)
		return nil
	}
	for name, connectErr := range proxy.Connect(ctx) {
		log.Printf("[mcp] connect remote server %q failed: %v", name, connectErr)
	}
	return proxy
}

func (m *integrationMCPProxyManager) Call(ctx context.Context, server, method string, params json.RawMessage) (json.RawMessage, error) {
	if m == nil {
		return nil, errors.New("MCP proxy manager is not initialized")
	}
	m.mu.RLock()
	needsInitialLoad := !m.hasSource || m.proxy == nil
	m.mu.RUnlock()
	if needsInitialLoad {
		m.refresh(ctx)
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.closed {
		return nil, errors.New("MCP proxy manager is closed")
	}
	if m.proxy == nil {
		return nil, errors.New("MCP services are still loading")
	}
	return m.proxy.Call(ctx, server, method, params)
}

func (m *integrationMCPProxyManager) Close() error {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil
	}
	m.closed = true
	if m.proxy == nil {
		return nil
	}
	proxy := m.proxy
	m.proxy = nil
	return proxy.Close()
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
		result, err := manager.Call(r.Context(), request.Server, request.Method, request.Params)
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
