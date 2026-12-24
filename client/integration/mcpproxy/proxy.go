// Package mcpproxy calls remote MCP servers over Streamable HTTP.
package mcpproxy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	serverTypeHTTP  = "http"
	cacheVersion    = 1
	maxCacheEntries = 1024
)

var ErrServerNotConnected = errors.New("MCP server does not have an active connection")

// Server describes one remote Streamable HTTP MCP server.
type Server struct {
	Type    string            `json:"type"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers,omitempty"`
}

// Config is the mcpServers section of an MCP client configuration file.
type Config struct {
	Servers map[string]Server
}

// LoadConfig reads a JSON file with an mcpServers object.
func LoadConfig(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read MCP server config: %w", err)
	}
	return ParseConfig(data)
}

// ParseConfig parses the JSON representation of an MCP client configuration.
func ParseConfig(data []byte) (Config, error) {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(data, &root); err != nil {
		return Config{}, fmt.Errorf("parse MCP server config: %w", err)
	}
	if root == nil {
		return Config{}, errors.New("MCP server config must be a JSON object")
	}
	rawServers, ok := root["mcpServers"]
	if !ok {
		if len(root) == 0 {
			return Config{Servers: map[string]Server{}}, nil
		}
		return Config{}, errors.New("MCP server config must contain mcpServers")
	}
	var definitions map[string]json.RawMessage
	if err := json.Unmarshal(rawServers, &definitions); err != nil || definitions == nil {
		return Config{}, errors.New("mcpServers must be a JSON object")
	}
	servers := make(map[string]Server, len(definitions))
	for name, raw := range definitions {
		if strings.TrimSpace(name) == "" || strings.TrimSpace(name) != name {
			return Config{}, errors.New("MCP server names must be non-empty and have no surrounding whitespace")
		}
		var server Server
		if err := json.Unmarshal(raw, &server); err != nil {
			return Config{}, fmt.Errorf("parse MCP server %q: %w", name, err)
		}
		if strings.ToLower(strings.TrimSpace(server.Type)) != serverTypeHTTP {
			return Config{}, fmt.Errorf("MCP server %q must use type http", name)
		}
		server.Type = serverTypeHTTP
		server.URL = strings.TrimSpace(server.URL)
		if err := validateEndpoint(server.URL); err != nil {
			return Config{}, fmt.Errorf("MCP server %q has an invalid URL", name)
		}
		if err := validateHeaders(server.Headers); err != nil {
			return Config{}, fmt.Errorf("MCP server %q has invalid headers: %w", name, err)
		}
		servers[name] = server
	}
	return Config{Servers: servers}, nil
}

func validateEndpoint(raw string) error {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed == nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Fragment != "" {
		return errors.New("endpoint must be an absolute http or https URL")
	}
	return nil
}

func validateHeaders(headers map[string]string) error {
	seen := make(map[string]struct{}, len(headers))
	for name, value := range headers {
		canonical := textproto.CanonicalMIMEHeaderKey(name)
		if canonical == "" || strings.TrimSpace(name) != name {
			return errors.New("header names must be valid HTTP field names")
		}
		key := strings.ToLower(canonical)
		if _, exists := seen[key]; exists {
			return fmt.Errorf("header %q is listed more than once", name)
		}
		seen[key] = struct{}{}
		if strings.ContainsAny(value, "\r\n\x00") {
			return errors.New("header values cannot contain line breaks")
		}
		if isTransportHeader(canonical) {
			return fmt.Errorf("header %q is managed by the MCP transport", name)
		}
	}
	return nil
}

func isTransportHeader(name string) bool {
	switch strings.ToLower(name) {
	case "accept", "connection", "content-length", "content-type", "host", "last-event-id", "mcp-protocol-version", "mcp-session-id", "origin", "transfer-encoding":
		return true
	default:
		return false
	}
}

// Proxy routes supported MCP methods to named remote servers and caches list
// results in a local JSON file for the configured interval.
type Proxy struct {
	config    Config
	interval  time.Duration
	cachePath string
	mu        sync.Mutex
	sessions  map[string]*remoteSession
	closed    bool
}

type remoteSession struct {
	session    *mcp.ClientSession
	httpClient *http.Client
}

// ServerDescription reports a configured server's local name and the
// instructions returned by its MCP handshake. Error is populated when the
// server could not be reached or initialized.
type ServerDescription struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Error       string `json:"error,omitempty"`
}

// New creates a proxy for the supplied servers.
func New(config Config, interval time.Duration, cachePath string) (*Proxy, error) {
	if interval <= 0 {
		return nil, errors.New("MCP cache interval must be positive")
	}
	if strings.TrimSpace(cachePath) == "" {
		return nil, errors.New("MCP cache path is empty")
	}
	return &Proxy{
		config:    config,
		interval:  interval,
		cachePath: cachePath,
		sessions:  make(map[string]*remoteSession, len(config.Servers)),
	}, nil
}

// Connect establishes one persistent MCP session for every configured server.
// A failed server is reported in the returned map while other servers remain
// available.
func (p *Proxy) Connect(ctx context.Context) map[string]error {
	if p == nil {
		return map[string]error{"": errors.New("MCP proxy is not initialized")}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return map[string]error{"": errors.New("MCP proxy is closed")}
	}

	names := make([]string, 0, len(p.config.Servers))
	for name := range p.config.Servers {
		names = append(names, name)
	}
	sort.Strings(names)

	connectErrors := make(map[string]error)
	type connectResult struct {
		name   string
		remote *remoteSession
		err    error
	}
	results := make(chan connectResult, len(names))
	var wg sync.WaitGroup
	for _, name := range names {
		if current := p.sessions[name]; current != nil && current.session != nil {
			continue
		}
		server := p.config.Servers[name]
		base, ok := http.DefaultTransport.(*http.Transport)
		if !ok {
			connectErrors[name] = errors.New("default HTTP transport does not support keep-alive")
			continue
		}
		wg.Add(1)
		go func(name string, server Server, base *http.Transport) {
			defer wg.Done()
			transport := base.Clone()
			httpClient := &http.Client{Transport: headerTransport{base: transport, headers: server.Headers}}
			client := mcp.NewClient(
				&mcp.Implementation{Name: "deepright-integration", Version: "1.0.0"},
				&mcp.ClientOptions{KeepAlive: 30 * time.Second},
			)
			connectCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
			session, err := client.Connect(connectCtx, &mcp.StreamableClientTransport{
				Endpoint:             server.URL,
				HTTPClient:           httpClient,
				DisableStandaloneSSE: true,
			}, nil)
			cancel()
			if err != nil {
				httpClient.CloseIdleConnections()
				results <- connectResult{name: name, err: err}
				return
			}
			results <- connectResult{name: name, remote: &remoteSession{session: session, httpClient: httpClient}}
		}(name, server, base)
	}
	wg.Wait()
	close(results)
	for result := range results {
		if result.err != nil {
			connectErrors[result.name] = result.err
			continue
		}
		p.sessions[result.name] = result.remote
	}
	return connectErrors
}

// DescribeServers returns cached handshake instructions when valid; otherwise
// it connects to each configured server. Connect failures are included per
// server and joined into the returned error so callers can report partial results.
func (p *Proxy) DescribeServers(ctx context.Context) ([]ServerDescription, error) {
	if p == nil {
		return nil, errors.New("MCP proxy is not initialized")
	}
	key, err := makeServerDescriptionsCacheKey(p.config)
	if err != nil {
		return nil, err
	}

	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil, errors.New("MCP proxy is closed")
	}
	if cached, ok := p.cached(key, time.Now()); ok {
		var descriptions []ServerDescription
		if json.Unmarshal(cached, &descriptions) == nil && validServerDescriptions(descriptions, p.config) {
			p.mu.Unlock()
			return descriptions, nil
		}
	}
	p.mu.Unlock()

	connectErrors := p.Connect(ctx)

	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil, errors.New("MCP proxy is closed")
	}

	names := make([]string, 0, len(p.config.Servers))
	for name := range p.config.Servers {
		names = append(names, name)
	}
	sort.Strings(names)

	descriptions := make([]ServerDescription, 0, len(names))
	var failures []error
	for _, name := range names {
		item := ServerDescription{Name: name}
		if err := connectErrors[name]; err != nil {
			item.Error = err.Error()
			failures = append(failures, fmt.Errorf("MCP server %q: %w", name, err))
			descriptions = append(descriptions, item)
			continue
		}
		remote := p.sessions[name]
		if remote == nil || remote.session == nil {
			err := errors.New("server handshake did not create a session")
			item.Error = err.Error()
			failures = append(failures, fmt.Errorf("MCP server %q: %w", name, err))
			descriptions = append(descriptions, item)
			continue
		}
		if result := remote.session.InitializeResult(); result != nil {
			item.Description = result.Instructions
		}
		descriptions = append(descriptions, item)
	}
	if err := errors.Join(failures...); err != nil {
		return descriptions, err
	}
	encoded, err := json.Marshal(descriptions)
	if err != nil {
		return descriptions, fmt.Errorf("encode MCP server descriptions: %w", err)
	}
	if err := p.store(key, encoded, time.Now()); err != nil {
		return descriptions, fmt.Errorf("MCP handshakes succeeded but description cache could not be saved: %w", err)
	}
	return descriptions, nil
}

func makeServerDescriptionsCacheKey(config Config) (string, error) {
	data, err := json.Marshal(struct {
		Method  string            `json:"method"`
		Servers map[string]Server `json:"servers"`
	}{Method: "mcp/list", Servers: config.Servers})
	if err != nil {
		return "", fmt.Errorf("build MCP server description cache key: %w", err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func validServerDescriptions(descriptions []ServerDescription, config Config) bool {
	if descriptions == nil || len(descriptions) != len(config.Servers) {
		return false
	}
	names := make([]string, 0, len(config.Servers))
	for name := range config.Servers {
		names = append(names, name)
	}
	sort.Strings(names)
	for i, name := range names {
		if descriptions[i].Name != name || descriptions[i].Error != "" {
			return false
		}
	}
	return true
}

// SetInterval updates the lifetime used to validate cached list results.
func (p *Proxy) SetInterval(interval time.Duration) error {
	if p == nil {
		return errors.New("MCP proxy is not initialized")
	}
	if interval <= 0 {
		return errors.New("MCP cache interval must be positive")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return errors.New("MCP proxy is closed")
	}
	p.interval = interval
	return nil
}

// Close releases every persistent MCP session and its HTTP connection pool.
func (p *Proxy) Close() error {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil
	}
	p.closed = true
	var closeErrors []error
	for name, remote := range p.sessions {
		if remote.session != nil {
			if err := remote.session.Close(); err != nil {
				closeErrors = append(closeErrors, fmt.Errorf("close MCP server %q session: %w", name, err))
			}
		}
		if remote.httpClient != nil {
			remote.httpClient.CloseIdleConnections()
		}
		delete(p.sessions, name)
	}
	return errors.Join(closeErrors...)
}

// ClearCache removes all cached MCP list results. It is called when the
// selected mcp.json file or its contents change.
func ClearCache(cachePath string) error {
	if strings.TrimSpace(cachePath) == "" {
		return errors.New("MCP cache path is empty")
	}
	if err := os.Remove(cachePath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

type cacheEntry struct {
	CachedAt time.Time       `json:"cachedAt"`
	Result   json.RawMessage `json:"result"`
}

type cacheFile struct {
	Version int                   `json:"version"`
	Entries map[string]cacheEntry `json:"entries"`
}

type cacheKeyData struct {
	Server string          `json:"server"`
	Config Server          `json:"config"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

// Call invokes one of tools/list, prompts/list, resources/list, or tools/call.
// The params argument must be a JSON object. List-method results are cached.
func (p *Proxy) Call(ctx context.Context, serverName, method string, params json.RawMessage) (json.RawMessage, error) {
	if p == nil {
		return nil, errors.New("MCP proxy is not initialized")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	serverName = strings.TrimSpace(serverName)
	method = strings.TrimSpace(method)
	server, ok := p.config.Servers[serverName]
	if !ok {
		return nil, fmt.Errorf("MCP server %q is not configured", serverName)
	}
	if p.closed {
		return nil, errors.New("MCP proxy is closed")
	}
	normalizedParams, err := normalizeParams(params)
	if err != nil {
		return nil, err
	}
	if method != "tools/list" && method != "prompts/list" && method != "resources/list" && method != "tools/call" {
		return nil, fmt.Errorf("unsupported MCP method %q", method)
	}

	cacheable := method == "tools/list" || method == "prompts/list" || method == "resources/list"
	key, err := makeCacheKey(serverName, server, method, normalizedParams)
	if err != nil {
		return nil, err
	}
	if cacheable {
		if result, ok := p.cached(key, time.Now()); ok {
			return result, nil
		}
	}
	remote := p.sessions[serverName]
	if remote == nil || remote.session == nil {
		return nil, fmt.Errorf("MCP server %q: %w", serverName, ErrServerNotConnected)
	}

	result, err := callRemote(ctx, remote.session, method, normalizedParams)
	if err != nil {
		return nil, fmt.Errorf("MCP server %q method %q failed: %w", serverName, method, err)
	}
	if cacheable {
		if err := p.store(key, result, time.Now()); err != nil {
			return nil, fmt.Errorf("MCP call succeeded but cache could not be saved: %w", err)
		}
	}
	return result, nil
}

func normalizeParams(params json.RawMessage) (json.RawMessage, error) {
	if len(bytes.TrimSpace(params)) == 0 {
		return json.RawMessage(`{}`), nil
	}
	decoder := json.NewDecoder(bytes.NewReader(params))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, fmt.Errorf("--param must be a JSON object: %w", err)
	}
	if _, ok := value.(map[string]any); !ok {
		return nil, errors.New("--param must be a JSON object")
	}
	if err := ensureJSONEOF(decoder); err != nil {
		return nil, fmt.Errorf("--param must contain one JSON value: %w", err)
	}
	canonical, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("encode --param: %w", err)
	}
	return canonical, nil
}

func ensureJSONEOF(decoder *json.Decoder) error {
	var extra any
	if err := decoder.Decode(&extra); err == io.EOF {
		return nil
	} else if err != nil {
		return err
	}
	return errors.New("unexpected data after JSON value")
}

func makeCacheKey(serverName string, server Server, method string, params json.RawMessage) (string, error) {
	data, err := json.Marshal(cacheKeyData{Server: serverName, Config: server, Method: method, Params: params})
	if err != nil {
		return "", fmt.Errorf("build MCP cache key: %w", err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func (p *Proxy) cached(key string, now time.Time) (json.RawMessage, bool) {
	state := p.readCache()
	entry, ok := state.Entries[key]
	if !ok || now.Before(entry.CachedAt) || now.Sub(entry.CachedAt) >= p.interval || !json.Valid(entry.Result) {
		return nil, false
	}
	return append(json.RawMessage(nil), entry.Result...), true
}

func (p *Proxy) store(key string, result json.RawMessage, cachedAt time.Time) error {
	state := p.readCache()
	if state.Entries == nil {
		state.Entries = make(map[string]cacheEntry)
	}
	for entryKey, entry := range state.Entries {
		if cachedAt.Before(entry.CachedAt) || cachedAt.Sub(entry.CachedAt) >= p.interval || !json.Valid(entry.Result) {
			delete(state.Entries, entryKey)
		}
	}
	state.Entries[key] = cacheEntry{CachedAt: cachedAt, Result: append(json.RawMessage(nil), result...)}
	if len(state.Entries) > maxCacheEntries {
		keys := make([]string, 0, len(state.Entries))
		for entryKey := range state.Entries {
			keys = append(keys, entryKey)
		}
		sort.Slice(keys, func(i, j int) bool {
			return state.Entries[keys[i]].CachedAt.Before(state.Entries[keys[j]].CachedAt)
		})
		for _, entryKey := range keys[:len(keys)-maxCacheEntries] {
			delete(state.Entries, entryKey)
		}
	}
	return p.writeCache(state)
}

func (p *Proxy) readCache() cacheFile {
	state := cacheFile{Version: cacheVersion, Entries: make(map[string]cacheEntry)}
	data, err := os.ReadFile(p.cachePath)
	if err != nil {
		return state
	}
	var stored cacheFile
	if err := json.Unmarshal(data, &stored); err != nil || stored.Version != cacheVersion || stored.Entries == nil {
		return state
	}
	return stored
}

func (p *Proxy) writeCache(state cacheFile) error {
	dir := filepath.Dir(p.cachePath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".mcp-cache-*")
	if err != nil {
		return err
	}
	tempPath := file.Name()
	defer os.Remove(tempPath)
	if err := file.Chmod(0o600); err != nil {
		file.Close()
		return err
	}
	if err := json.NewEncoder(file).Encode(state); err != nil {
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
	return os.Rename(tempPath, p.cachePath)
}

func callRemote(ctx context.Context, session *mcp.ClientSession, method string, params json.RawMessage) (json.RawMessage, error) {
	var result any
	var err error
	switch method {
	case "tools/list":
		var request *mcp.ListToolsParams
		if err := decodeParams(params, &request); err != nil {
			return nil, err
		}
		result, err = session.ListTools(ctx, request)
	case "prompts/list":
		var request *mcp.ListPromptsParams
		if err := decodeParams(params, &request); err != nil {
			return nil, err
		}
		result, err = session.ListPrompts(ctx, request)
	case "resources/list":
		var request *mcp.ListResourcesParams
		if err := decodeParams(params, &request); err != nil {
			return nil, err
		}
		result, err = session.ListResources(ctx, request)
	case "tools/call":
		var request *mcp.CallToolParams
		if err := decodeParams(params, &request); err != nil {
			return nil, err
		}
		if request == nil || strings.TrimSpace(request.Name) == "" {
			return nil, errors.New("tools/call params.name is required")
		}
		result, err = session.CallTool(ctx, request)
	default:
		return nil, fmt.Errorf("unsupported MCP method %q", method)
	}
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		return nil, fmt.Errorf("encode MCP result: %w", err)
	}
	return encoded, nil
}

func decodeParams(params json.RawMessage, out any) error {
	decoder := json.NewDecoder(bytes.NewReader(params))
	decoder.UseNumber()
	if err := decoder.Decode(out); err != nil {
		return fmt.Errorf("decode MCP method params: %w", err)
	}
	return nil
}

type headerTransport struct {
	base    http.RoundTripper
	headers map[string]string
}

func (t headerTransport) CloseIdleConnections() {
	if transport, ok := t.base.(interface{ CloseIdleConnections() }); ok {
		transport.CloseIdleConnections()
	}
}

func (t headerTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}
	clone := request.Clone(request.Context())
	clone.Header = request.Header.Clone()
	if clone.Header == nil {
		clone.Header = make(http.Header)
	}
	for name, value := range t.headers {
		canonical := textproto.CanonicalMIMEHeaderKey(name)
		clone.Header.Set(canonical, value)
	}
	return base.RoundTrip(clone)
}
