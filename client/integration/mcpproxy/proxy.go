// Package mcpproxy calls MCP servers over Streamable HTTP or stdio.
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
	"log"
	"math/rand"
	"net"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	serverTypeHTTP  = "http"
	serverTypeStdio = "stdio"
	cacheVersion    = 1
	maxCacheEntries = 1024
)

var ErrServerNotConnected = errors.New("MCP server does not have an active connection")
var ErrReadTimeout = errors.New("MCP response read timed out due to inactivity")
var ErrConnectTimeout = errors.New("MCP connection establishment timed out")

type requestHeadersContextKey struct{}

// WithRequestHeaders adds per-call HTTP headers to the context. Stdio
// transports do not use HTTP and therefore ignore these values.
func WithRequestHeaders(ctx context.Context, headers map[string]string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if len(headers) == 0 {
		return ctx
	}
	cloned := make(map[string]string, len(headers))
	for name, value := range headers {
		if strings.TrimSpace(name) != "" && strings.TrimSpace(value) != "" {
			cloned[name] = value
		}
	}
	if len(cloned) == 0 {
		return ctx
	}
	return context.WithValue(ctx, requestHeadersContextKey{}, cloned)
}

func requestHeadersFromContext(ctx context.Context) map[string]string {
	if ctx == nil {
		return nil
	}
	headers, _ := ctx.Value(requestHeadersContextKey{}).(map[string]string)
	return headers
}

// Timeout contains MCP timeout values in milliseconds. A nil field means the
// value must be inherited from Integration's mcp.timeout defaults.
type Timeout struct {
	Connect *int64 `json:"connect,omitempty"`
	Read    *int64 `json:"read,omitempty"`
}

// Server describes one configured HTTP or stdio MCP server.
type Server struct {
	Type         string            `json:"type"`
	URL          string            `json:"url"`
	Headers      map[string]string `json:"headers,omitempty"`
	Instructions string            `json:"instructions,omitempty"`
	Timeout      Timeout           `json:"timeout,omitempty"`
	TimeoutError string            `json:"-"`
	Command      string            `json:"command,omitempty"`
	Args         []string          `json:"args,omitempty"`
	Env          map[string]string `json:"env,omitempty"`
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
	return ParseConfigWithEnvironment(data, os.LookupEnv)
}

// ParseConfigWithEnvironment parses MCP server configuration and resolves
// complete HTTP header placeholders through lookupEnv. Callers may use this to
// provide exported user shell variables that are not inherited by a GUI app.
func ParseConfigWithEnvironment(data []byte, lookupEnv func(string) (string, bool)) (Config, error) {
	if lookupEnv == nil {
		lookupEnv = os.LookupEnv
	}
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
		var definition struct {
			Type         string            `json:"type"`
			URL          string            `json:"url"`
			Headers      map[string]string `json:"headers,omitempty"`
			Instructions string            `json:"instructions,omitempty"`
			Timeout      json.RawMessage   `json:"timeout,omitempty"`
			Command      string            `json:"command,omitempty"`
			Args         []string          `json:"args,omitempty"`
			Env          map[string]string `json:"env,omitempty"`
		}
		if err := json.Unmarshal(raw, &definition); err != nil {
			return Config{}, fmt.Errorf("parse MCP server %q: %w", name, err)
		}
		resolvedURL, err := parseServerURLAliases(raw, definition.URL)
		if err != nil {
			return Config{}, fmt.Errorf("parse MCP server %q URL: %w", name, err)
		}
		definition.URL = resolvedURL
		server := Server{
			Type:         definition.Type,
			URL:          definition.URL,
			Headers:      definition.Headers,
			Instructions: definition.Instructions,
			Command:      definition.Command,
			Args:         definition.Args,
			Env:          definition.Env,
		}
		if len(definition.Timeout) > 0 && string(definition.Timeout) != "null" {
			server.Timeout, server.TimeoutError = parseTimeout(definition.Timeout)
		}
		server.Type = strings.ToLower(strings.TrimSpace(server.Type))
		if server.Type == "" && strings.TrimSpace(server.Command) != "" {
			// Standard mcpServers stdio entries omit a transport type.
			server.Type = serverTypeStdio
		}
		switch server.Type {
		case serverTypeHTTP, "streamablehttp":
			server.Type = serverTypeHTTP
			if server.Command != "" || server.Args != nil || server.Env != nil {
				return Config{}, fmt.Errorf("MCP server %q using type http cannot specify command, args, or env", name)
			}
			server.URL = strings.TrimSpace(server.URL)
			if err := validateEndpoint(server.URL); err != nil {
				return Config{}, fmt.Errorf("MCP server %q has an invalid URL", name)
			}
			resolvedHeaders, err := resolveHeaderPlaceholders(server.Headers, lookupEnv)
			if err != nil {
				return Config{}, fmt.Errorf("MCP server %q has invalid headers: %w", name, err)
			}
			server.Headers = resolvedHeaders
			if err := validateHeaders(server.Headers); err != nil {
				return Config{}, fmt.Errorf("MCP server %q has invalid headers: %w", name, err)
			}
		case serverTypeStdio:
			if strings.TrimSpace(server.Command) == "" || strings.ContainsRune(server.Command, '\x00') {
				return Config{}, fmt.Errorf("MCP server %q using stdio must specify a valid command", name)
			}
			if server.URL != "" || len(server.Headers) != 0 {
				return Config{}, fmt.Errorf("MCP server %q using stdio cannot specify url or headers", name)
			}
			for _, arg := range server.Args {
				if strings.ContainsRune(arg, '\x00') {
					return Config{}, fmt.Errorf("MCP server %q has an argument containing NUL", name)
				}
			}
			if err := validateEnvironment(server.Env); err != nil {
				return Config{}, fmt.Errorf("MCP server %q has invalid env: %w", name, err)
			}
		default:
			return Config{}, fmt.Errorf("MCP server %q must use type http or specify a stdio command", name)
		}
		servers[name] = server
	}
	return Config{Servers: servers}, nil
}

// parseServerURLAliases accepts both url and baseUrl. Since the aliases may
// both appear in one definition, read the object members in source order so
// the last one wins, matching ordinary JSON duplicate-field behavior.
func parseServerURLAliases(raw json.RawMessage, fallback string) (string, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	first, err := decoder.Token()
	if err != nil {
		return "", err
	}
	if delimiter, ok := first.(json.Delim); !ok || delimiter != '{' {
		return fallback, nil
	}

	resolved := fallback
	found := false
	for decoder.More() {
		keyToken, err := decoder.Token()
		if err != nil {
			return "", err
		}
		key, ok := keyToken.(string)
		if !ok {
			return "", errors.New("server definition contains a non-string field name")
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return "", err
		}
		switch strings.ToLower(key) {
		case "url", "baseurl":
			if err := json.Unmarshal(value, &resolved); err != nil {
				return "", fmt.Errorf("field %q must be a string: %w", key, err)
			}
			found = true
		}
	}
	if _, err := decoder.Token(); err != nil {
		return "", err
	}
	if !found {
		return fallback, nil
	}
	return resolved, nil
}

func validateTimeout(timeout Timeout) error {
	if err := validateTimeoutValue(timeout.Connect, "connect"); err != nil {
		return err
	}
	return validateTimeoutValue(timeout.Read, "read")
}

func parseTimeout(raw json.RawMessage) (Timeout, string) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return Timeout{}, "timeout must be an object with positive integer millisecond values"
	}
	var timeout Timeout
	var invalidFields []string
	for _, field := range []struct {
		name   string
		target **int64
	}{{"connect", &timeout.Connect}, {"read", &timeout.Read}} {
		name, target := field.name, field.target
		value, ok := fields[name]
		if !ok || string(value) == "null" {
			continue
		}
		var milliseconds int64
		if err := json.Unmarshal(value, &milliseconds); err != nil {
			invalidFields = append(invalidFields, fmt.Sprintf("timeout.%s must be an integer number of milliseconds: %v", name, err))
			continue
		}
		*target = &milliseconds
		if err := validateTimeoutValue(&milliseconds, name); err != nil {
			invalidFields = append(invalidFields, err.Error())
		}
	}
	return timeout, strings.Join(invalidFields, "; ")
}

// Validate checks every explicitly configured timeout value. Missing fields
// are allowed here because callers may fill them from Integration defaults.
func (timeout Timeout) Validate() error {
	return validateTimeout(timeout)
}

func validateTimeoutValue(value *int64, name string) error {
	if value == nil {
		return nil
	}
	if *value <= 0 {
		return fmt.Errorf("timeout.%s must be a positive integer number of milliseconds", name)
	}
	if *value > int64((1<<63-1)/int64(time.Millisecond)) {
		return fmt.Errorf("timeout.%s exceeds the supported duration", name)
	}
	return nil
}

func timeoutDuration(value *int64, name string) (time.Duration, error) {
	if value == nil {
		return 0, fmt.Errorf("timeout.%s is not configured", name)
	}
	if err := validateTimeoutValue(value, name); err != nil {
		return 0, err
	}
	return time.Duration(*value) * time.Millisecond, nil
}

func configuredTimeoutError(server Server) error {
	if server.TimeoutError != "" {
		return errors.New(server.TimeoutError)
	}
	if _, err := timeoutDuration(server.Timeout.Connect, "connect"); err != nil {
		return err
	}
	if _, err := timeoutDuration(server.Timeout.Read, "read"); err != nil {
		return err
	}
	return nil
}

func validateEnvironment(environment map[string]string) error {
	for name, value := range environment {
		if name == "" || strings.ContainsAny(name, "=\x00") {
			return errors.New("environment variable names must be non-empty and cannot contain '=' or NUL")
		}
		if strings.ContainsRune(value, '\x00') {
			return fmt.Errorf("environment variable %q contains NUL", name)
		}
	}
	return nil
}

func commandEnvironment(overrides map[string]string) []string {
	if len(overrides) == 0 {
		return nil
	}
	type variable struct {
		name  string
		value string
	}
	variables := make(map[string]variable, len(os.Environ())+len(overrides))
	var special []string
	normalizeName := func(name string) string {
		if runtime.GOOS == "windows" {
			return strings.ToUpper(name)
		}
		return name
	}
	for _, entry := range os.Environ() {
		name, value, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		if name == "" {
			special = append(special, entry)
			continue
		}
		variables[normalizeName(name)] = variable{name: name, value: value}
	}
	for name, value := range overrides {
		variables[normalizeName(name)] = variable{name: name, value: value}
	}
	names := make([]string, 0, len(variables))
	for name := range variables {
		names = append(names, name)
	}
	sort.Strings(names)
	result := append([]string(nil), special...)
	for _, name := range names {
		entry := variables[name]
		result = append(result, entry.name+"="+entry.value)
	}
	return result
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

func resolveHeaderPlaceholders(headers map[string]string, lookupEnv func(string) (string, bool)) (map[string]string, error) {
	if headers == nil {
		return nil, nil
	}
	keys := make([]string, 0, len(headers))
	for name := range headers {
		keys = append(keys, name)
	}
	sort.Strings(keys)

	resolved := make(map[string]string, len(headers))
	seen := make(map[string]string, len(headers))
	for _, originalName := range keys {
		name := resolveHeaderPlaceholder(originalName, lookupEnv)
		value := resolveHeaderPlaceholder(headers[originalName], lookupEnv)
		canonical := strings.ToLower(textproto.CanonicalMIMEHeaderKey(name))
		if previous, exists := seen[canonical]; exists {
			return nil, fmt.Errorf("header %q and header %q resolve to the same field name", previous, originalName)
		}
		seen[canonical] = originalName
		resolved[name] = value
	}
	return resolved, nil
}

func resolveHeaderPlaceholder(value string, lookupEnv func(string) (string, bool)) string {
	if len(value) < 2 || value[0] != '$' {
		return value
	}
	if replacement, exists := lookupEnv(value[1:]); exists {
		return replacement
	}
	return value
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
	config           Config
	interval         time.Duration
	connections      int
	cachePath        string
	agentName        string
	deviceIDProvider func() string
	mu               sync.RWMutex
	cacheMu          sync.Mutex
	sessions         map[string][]*remoteSession
	closed           bool
}

type remoteSession struct {
	session     *mcp.ClientSession
	httpClient  *http.Client
	stdioReader *idleTimeoutReader
	done        chan struct{}
}

func (r *remoteSession) beginReadTimeout() func() {
	if r == nil || r.stdioReader == nil {
		return func() {}
	}
	return r.stdioReader.begin()
}

func (r *remoteSession) readTimedOut() bool {
	return r != nil && r.stdioReader != nil && r.stdioReader.hasTimedOut()
}

func (r *remoteSession) isDone() bool {
	if r == nil || r.session == nil {
		return true
	}
	if r.done == nil {
		return false
	}
	select {
	case <-r.done:
		return true
	default:
		return false
	}
}

// ServerDescription reports a configured server's local name and description.
// A non-empty configured instructions value takes precedence over the MCP
// handshake instructions. Error is populated when the server could not be
// reached or initialized.
type ServerDescription struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Error       string `json:"error,omitempty"`
}

// New creates a proxy for the supplied servers.
func New(config Config, interval time.Duration, cachePath string) (*Proxy, error) {
	return NewForAgent(config, interval, cachePath, "global", 1)
}

// NewForAgent creates a proxy whose persistent MCP sessions are isolated by
// Agent. HTTP services get the requested number of sessions; stdio always gets
// exactly one child process and session per configured service.
func NewForAgent(config Config, interval time.Duration, cachePath, agentName string, connections int) (*Proxy, error) {
	return NewForAgentWithDeviceIDProvider(config, interval, cachePath, agentName, connections, nil)
}

// NewForAgentWithDeviceIDProvider creates a proxy that injects the current
// device ID into every Streamable HTTP request. The provider is evaluated for
// each outbound HTTP request so a refreshed Integration device ID is used by
// existing sessions as well as newly connected sessions.
func NewForAgentWithDeviceIDProvider(config Config, interval time.Duration, cachePath, agentName string, connections int, deviceIDProvider func() string) (*Proxy, error) {
	if interval <= 0 {
		return nil, errors.New("MCP cache interval must be positive")
	}
	if strings.TrimSpace(cachePath) == "" {
		return nil, errors.New("MCP cache path is empty")
	}
	if connections <= 0 {
		connections = 1
	}
	agentName = strings.TrimSpace(agentName)
	if agentName == "" {
		agentName = "global"
	}
	proxy := &Proxy{
		config:           cloneConfig(config),
		interval:         interval,
		connections:      connections,
		cachePath:        cachePath,
		agentName:        agentName,
		deviceIDProvider: deviceIDProvider,
		sessions:         make(map[string][]*remoteSession, len(config.Servers)),
	}
	return proxy, nil
}

func cloneConfig(config Config) Config {
	servers := make(map[string]Server, len(config.Servers))
	for name, server := range config.Servers {
		server.Headers = cloneStringMap(server.Headers)
		server.Env = cloneStringMap(server.Env)
		server.Args = append([]string(nil), server.Args...)
		server.Timeout.Connect = cloneInt64(server.Timeout.Connect)
		server.Timeout.Read = cloneInt64(server.Timeout.Read)
		servers[name] = server
	}
	return Config{Servers: servers}
}

func cloneInt64(value *int64) *int64 {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func cloneStringMap(input map[string]string) map[string]string {
	if input == nil {
		return nil
	}
	copy := make(map[string]string, len(input))
	for key, value := range input {
		copy[key] = value
	}
	return copy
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
	for name, pool := range p.sessions {
		live := make([]*remoteSession, 0, len(pool))
		var ended []*remoteSession
		for _, remote := range pool {
			if remote == nil || remote.session == nil || remote.isDone() {
				ended = append(ended, remote)
				continue
			}
			live = append(live, remote)
		}
		if len(ended) == 0 {
			continue
		}
		p.sessions[name] = live
		if err := p.closeServerSessionsLocked(name, ended); err != nil {
			log.Printf("[mcp] agent=%q server=%q close ended session warning: %v", p.agentName, name, err)
		}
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
	pending := 0
	for _, name := range names {
		server := p.config.Servers[name]
		if err := configuredTimeoutError(server); err != nil {
			connectErrors[name] = err
			continue
		}
		if missing := p.desiredConnections(server) - len(p.sessions[name]); missing > 0 {
			pending += missing
		}
	}
	results := make(chan connectResult, pending)
	var wg sync.WaitGroup
	for _, name := range names {
		server := p.config.Servers[name]
		if connectErrors[name] != nil {
			continue
		}
		target := p.desiredConnections(server)
		missing := target - len(p.sessions[name])
		for range missing {
			wg.Add(1)
			go func(name string, server Server, target int) {
				defer wg.Done()
				connectTimeout, err := timeoutDuration(server.Timeout.Connect, "connect")
				if err != nil {
					results <- connectResult{name: name, err: err}
					return
				}
				connectCtx, cancel := context.WithTimeout(ctx, connectTimeout)
				remote, err := connectRemoteWithDeviceIDProvider(connectCtx, server, p.deviceIDProvider)
				cancel()
				results <- connectResult{name: name, remote: remote, err: err}
			}(name, server, target)
		}
	}
	wg.Wait()
	close(results)
	newSessions := make(map[string]int)
	for result := range results {
		if result.err != nil {
			connectErrors[result.name] = errors.Join(connectErrors[result.name], result.err)
			continue
		}
		if result.remote == nil || result.remote.session == nil {
			connectErrors[result.name] = errors.Join(connectErrors[result.name], errors.New("MCP handshake returned an empty session"))
			continue
		}
		p.sessions[result.name] = append(p.sessions[result.name], result.remote)
		newSessions[result.name]++
	}
	for _, name := range names {
		if opened := newSessions[name]; opened > 0 {
			server := p.config.Servers[name]
			logMCPPoolEvent(p.agentName, name, server.Type, "opened", len(p.sessions[name]), p.desiredConnections(server))
			if err := connectErrors[name]; err != nil {
				log.Printf("[mcp] agent=%q server=%q pool partially established: %v", p.agentName, name, err)
			}
		}
	}
	return connectErrors
}

func (p *Proxy) desiredConnections(server Server) int {
	if server.Type == serverTypeStdio {
		return 1
	}
	if p.connections <= 0 {
		return 1
	}
	return p.connections
}

func logMCPPoolEvent(agentName, serverName, transport, event string, connections, desired int) {
	agentName = strings.TrimSpace(agentName)
	if agentName == "" {
		agentName = "global"
	}
	log.Printf("[mcp] time=%s agent=%q server=%q transport=%s pool=%s connections=%d configured=%d",
		time.Now().Format(time.RFC3339Nano), agentName, serverName, transport, event, connections, desired)
}

// Reconfigure retains sessions for services whose transport configuration is
// unchanged, closes removed or changed services, and applies a new HTTP pool
// size without disturbing unaffected sessions.
func (p *Proxy) Reconfigure(config Config, connections int) error {
	if p == nil {
		return errors.New("MCP proxy is not initialized")
	}
	if connections <= 0 {
		connections = 1
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return errors.New("MCP proxy is closed")
	}
	nextConfig := cloneConfig(config)
	var closeErrors []error
	for name, sessions := range p.sessions {
		previous, hadPrevious := p.config.Servers[name]
		updated, remains := nextConfig.Servers[name]
		if hadPrevious && remains && sameTransportConfig(previous, updated) {
			continue
		}
		closeErrors = append(closeErrors, p.closeServerSessionsLocked(name, sessions)...)
		delete(p.sessions, name)
	}
	p.config = nextConfig
	p.connections = connections
	for name, server := range p.config.Servers {
		target := p.desiredConnections(server)
		sessions := p.sessions[name]
		if len(sessions) <= target {
			continue
		}
		closeErrors = append(closeErrors, p.closeServerSessionsLocked(name, sessions[target:])...)
		p.sessions[name] = sessions[:target]
	}
	return errors.Join(closeErrors...)
}

func sameTransportConfig(left, right Server) bool {
	left.Instructions = ""
	right.Instructions = ""
	return reflect.DeepEqual(left, right)
}

func (p *Proxy) closeServerSessionsLocked(name string, sessions []*remoteSession) []error {
	if len(sessions) == 0 {
		return nil
	}
	var closeErrors []error
	for _, remote := range sessions {
		if remote == nil {
			continue
		}
		if remote.session != nil {
			if err := remote.session.Close(); err != nil {
				closeErrors = append(closeErrors, fmt.Errorf("close MCP server %q session: %w", name, err))
			}
		}
		if remote.httpClient != nil {
			remote.httpClient.CloseIdleConnections()
		}
	}
	serverType := "unknown"
	desired := len(sessions)
	if server, ok := p.config.Servers[name]; ok {
		serverType = server.Type
		desired = p.desiredConnections(server)
	}
	logMCPPoolEvent(p.agentName, name, serverType, "closed", len(sessions), desired)
	return closeErrors
}

func connectRemote(ctx context.Context, server Server) (*remoteSession, error) {
	return connectRemoteWithDeviceIDProvider(ctx, server, nil)
}

func connectRemoteWithDeviceIDProvider(ctx context.Context, server Server, deviceIDProvider func() string) (*remoteSession, error) {
	connectTimeout, err := timeoutDuration(server.Timeout.Connect, "connect")
	if err != nil {
		return nil, fmt.Errorf("MCP server timeout configuration: %w", err)
	}
	readTimeout, err := timeoutDuration(server.Timeout.Read, "read")
	if err != nil {
		return nil, fmt.Errorf("MCP server timeout configuration: %w", err)
	}
	client := mcp.NewClient(
		&mcp.Implementation{Name: "deepright-integration", Version: "1.0.0"},
		&mcp.ClientOptions{KeepAlive: 30 * time.Second},
	)
	var transport mcp.Transport
	var httpClient *http.Client
	var commandTransport *managedCommandTransport
	switch server.Type {
	case serverTypeHTTP:
		base, ok := http.DefaultTransport.(*http.Transport)
		if !ok {
			return nil, errors.New("default HTTP transport does not support keep-alive")
		}
		httpTransport := configuredHTTPTransport(base, connectTimeout, readTimeout)
		httpClient = &http.Client{Transport: headerTransport{base: httpTransport, headers: server.Headers, readTimeout: readTimeout, deviceIDProvider: deviceIDProvider}}
		transport = &mcp.StreamableClientTransport{
			Endpoint:             server.URL,
			HTTPClient:           httpClient,
			DisableStandaloneSSE: true,
		}
	case serverTypeStdio:
		command := exec.Command(server.Command, server.Args...)
		command.Env = commandEnvironment(server.Env)
		command.Stderr = os.Stderr
		commandTransport = &managedCommandTransport{command: command, readTimeout: readTimeout}
		transport = commandTransport
	default:
		return nil, fmt.Errorf("unsupported MCP transport type %q", server.Type)
	}
	session, err := client.Connect(ctx, transport, nil)
	if commandTransport != nil {
		commandTransport.endConnectRead()
	}
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			err = errors.Join(ErrConnectTimeout, err)
		}
		if commandTransport != nil {
			_ = commandTransport.abort()
		}
		if httpClient != nil {
			httpClient.CloseIdleConnections()
		}
		return nil, fmt.Errorf("connect using %s transport: %w", server.Type, err)
	}
	var stdioReader *idleTimeoutReader
	if commandTransport != nil {
		stdioReader = commandTransport.readController()
	}
	remote := &remoteSession{
		session:     session,
		httpClient:  httpClient,
		done:        make(chan struct{}),
		stdioReader: stdioReader,
	}
	go func() {
		_ = session.Wait()
		close(remote.done)
	}()
	return remote, nil
}

// DescribeServers returns cached handshake instructions when valid; otherwise
// it connects to each configured server. Connect failures are included per
// server and joined into the returned error so callers can report partial results.
func (p *Proxy) DescribeServers(ctx context.Context) ([]ServerDescription, error) {
	if p == nil {
		return nil, errors.New("MCP proxy is not initialized")
	}
	p.mu.RLock()
	if p.closed {
		p.mu.RUnlock()
		return nil, errors.New("MCP proxy is closed")
	}
	config := cloneConfig(p.config)
	cacheable := true
	for _, server := range config.Servers {
		if configuredTimeoutError(server) != nil {
			cacheable = false
			break
		}
	}
	key, err := makeServerDescriptionsCacheKey(config)
	if err != nil {
		p.mu.RUnlock()
		return nil, err
	}
	if cacheable {
		p.cacheMu.Lock()
		if cached, ok := p.cached(key, time.Now()); ok {
			var descriptions []ServerDescription
			if json.Unmarshal(cached, &descriptions) == nil && validServerDescriptions(descriptions, config) {
				p.cacheMu.Unlock()
				p.mu.RUnlock()
				return descriptions, nil
			}
		}
		p.cacheMu.Unlock()
	}
	p.mu.RUnlock()

	connectErrors := p.Connect(ctx)

	p.mu.RLock()
	defer p.mu.RUnlock()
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
		server := p.config.Servers[name]
		item := ServerDescription{Name: name}
		if strings.TrimSpace(server.Instructions) != "" {
			item.Description = server.Instructions
		}
		if err := connectErrors[name]; err != nil {
			item.Error = err.Error()
			failures = append(failures, fmt.Errorf("MCP server %q: %w", name, err))
			descriptions = append(descriptions, item)
			continue
		}
		pool := p.sessions[name]
		if len(pool) == 0 || pool[0] == nil || pool[0].session == nil {
			err := errors.New("server handshake did not create a session")
			item.Error = err.Error()
			failures = append(failures, fmt.Errorf("MCP server %q: %w", name, err))
			descriptions = append(descriptions, item)
			continue
		}
		if item.Description == "" {
			if result := pool[0].session.InitializeResult(); result != nil {
				item.Description = result.Instructions
			}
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
	p.cacheMu.Lock()
	storeErr := p.store(key, encoded, time.Now())
	p.cacheMu.Unlock()
	if storeErr != nil {
		return descriptions, fmt.Errorf("MCP handshakes succeeded but description cache could not be saved: %w", storeErr)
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

// Close releases every persistent MCP session, stdio process, and HTTP connection pool.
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
	for name, pool := range p.sessions {
		closeErrors = append(closeErrors, p.closeServerSessionsLocked(name, pool)...)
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
	Server        string            `json:"server"`
	Config        Server            `json:"config"`
	Method        string            `json:"method"`
	Params        json.RawMessage   `json:"params"`
	RequestHeader map[string]string `json:"requestHeaders,omitempty"`
}

// Call invokes a supported MCP method. The params argument must be a JSON
// object. List-method results are cached.
func (p *Proxy) Call(ctx context.Context, serverName, method string, params json.RawMessage) (json.RawMessage, error) {
	if p == nil {
		return nil, errors.New("MCP proxy is not initialized")
	}
	serverName = strings.TrimSpace(serverName)
	method = strings.TrimSpace(method)
	normalizedParams, err := normalizeParams(params)
	if err != nil {
		return nil, err
	}
	if method != "tools/list" && method != "prompts/list" && method != "resources/list" && method != "resources/templates/list" && method != "tools/call" && method != "prompts/get" && method != "resources/read" {
		return nil, fmt.Errorf("unsupported MCP method %q", method)
	}

	var (
		server    Server
		remote    *remoteSession
		cacheable bool
		key       string
		result    json.RawMessage
		callErr   error
		cacheHit  bool
	)
	func() {
		p.mu.RLock()
		defer p.mu.RUnlock()
		if p.closed {
			callErr = errors.New("MCP proxy is closed")
			return
		}
		var ok bool
		server, ok = p.config.Servers[serverName]
		if !ok {
			callErr = fmt.Errorf("MCP server %q is not configured", serverName)
			return
		}
		if err := configuredTimeoutError(server); err != nil {
			callErr = fmt.Errorf("MCP server %q timeout configuration: %w", serverName, err)
			return
		}
		cacheable = method == "tools/list" || method == "prompts/list" || method == "resources/list" || method == "resources/templates/list"
		key, callErr = makeCacheKey(serverName, server, method, normalizedParams, requestHeadersFromContext(ctx))
		if callErr != nil {
			return
		}
		if cacheable {
			p.cacheMu.Lock()
			result, cacheHit = p.cached(key, time.Now())
			p.cacheMu.Unlock()
			if cacheHit {
				return
			}
		}
		pool := p.sessions[serverName]
		if len(pool) == 0 {
			callErr = fmt.Errorf("MCP server %q: %w", serverName, ErrServerNotConnected)
			return
		}
		remote = pool[rand.Intn(len(pool))]
		if remote == nil || remote.session == nil {
			callErr = fmt.Errorf("MCP server %q: %w", serverName, ErrServerNotConnected)
			return
		}
		result, callErr = callRemoteWithReadTimeout(ctx, remote, method, normalizedParams)
	}()
	if cacheHit {
		return result, nil
	}
	if callErr != nil && (isStaleSessionError(callErr) || remote != nil && remote.readTimedOut()) {
		replacement, rebuildErr := p.rebuildServerSession(ctx, serverName, server, remote)
		if rebuildErr != nil {
			return nil, fmt.Errorf("MCP server %q method %q failed and its session could not be rebuilt: %w", serverName, method, errors.Join(callErr, rebuildErr))
		}
		if !isSafeToRetry(method) {
			return nil, fmt.Errorf("MCP server %q method %q failed; its session was rebuilt, but the request was not replayed: %w", serverName, method, callErr)
		}
		result, callErr = p.callOnSession(ctx, serverName, server, replacement, method, normalizedParams)
		if callErr != nil {
			if isStaleSessionError(callErr) {
				if _, rebuildErr := p.rebuildServerSession(ctx, serverName, server, replacement); rebuildErr != nil {
					callErr = errors.Join(callErr, rebuildErr)
				}
			}
			return nil, fmt.Errorf("MCP server %q method %q retry failed: %w", serverName, method, callErr)
		}
	}
	if callErr != nil {
		return nil, fmt.Errorf("MCP server %q method %q failed: %w", serverName, method, callErr)
	}
	if cacheable {
		p.cacheMu.Lock()
		storeErr := p.store(key, result, time.Now())
		p.cacheMu.Unlock()
		if storeErr != nil {
			return nil, fmt.Errorf("MCP call succeeded but cache could not be saved: %w", storeErr)
		}
	}
	return result, nil
}

func isStaleSessionError(err error) bool {
	return errors.Is(err, mcp.ErrConnectionClosed) || errors.Is(err, mcp.ErrSessionMissing) || errors.Is(err, ErrReadTimeout)
}

func isSafeToRetry(method string) bool {
	return method == "tools/list" || method == "prompts/list" || method == "resources/list" || method == "resources/templates/list" || method == "prompts/get" || method == "resources/read"
}

func (p *Proxy) callOnSession(ctx context.Context, serverName string, server Server, remote *remoteSession, method string, params json.RawMessage) (json.RawMessage, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.closed {
		return nil, errors.New("MCP proxy is closed")
	}
	currentServer, ok := p.config.Servers[serverName]
	if !ok || !sameTransportConfig(currentServer, server) {
		return nil, fmt.Errorf("MCP server %q configuration changed during session recovery: %w", serverName, ErrServerNotConnected)
	}
	if remote == nil || remote.session == nil || remote.isDone() {
		return nil, fmt.Errorf("MCP server %q: %w", serverName, ErrServerNotConnected)
	}
	current := false
	for _, candidate := range p.sessions[serverName] {
		if candidate == remote {
			current = true
			break
		}
	}
	if !current {
		return nil, fmt.Errorf("MCP server %q session was replaced during recovery: %w", serverName, ErrServerNotConnected)
	}
	return callRemoteWithReadTimeout(ctx, remote, method, params)
}

func (p *Proxy) rebuildServerSession(ctx context.Context, serverName string, expected Server, failed *remoteSession) (*remoteSession, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil, errors.New("MCP proxy is closed")
	}
	server, ok := p.config.Servers[serverName]
	if !ok {
		return nil, fmt.Errorf("MCP server %q is no longer configured", serverName)
	}
	if !sameTransportConfig(server, expected) {
		return nil, fmt.Errorf("MCP server %q configuration changed during session recovery", serverName)
	}

	pool := p.sessions[serverName]
	live := make([]*remoteSession, 0, len(pool))
	var ended []*remoteSession
	failedFound := false
	for _, remote := range pool {
		if remote == failed {
			failedFound = true
			ended = append(ended, remote)
			continue
		}
		if remote == nil || remote.session == nil || remote.isDone() {
			ended = append(ended, remote)
			continue
		}
		live = append(live, remote)
	}
	if len(ended) > 0 {
		p.sessions[serverName] = live
		if err := p.closeServerSessionsLocked(serverName, ended); err != nil {
			log.Printf("[mcp] agent=%q server=%q close stale session warning: %v", p.agentName, serverName, err)
		}
	}
	if !failedFound && len(live) > 0 {
		return live[rand.Intn(len(live))], nil
	}
	if len(live) >= p.desiredConnections(server) {
		return live[rand.Intn(len(live))], nil
	}

	connectTimeout, err := timeoutDuration(server.Timeout.Connect, "connect")
	if err != nil {
		return nil, fmt.Errorf("MCP server %q timeout configuration: %w", serverName, err)
	}
	connectCtx, cancel := context.WithTimeout(ctx, connectTimeout)
	remote, err := connectRemoteWithDeviceIDProvider(connectCtx, server, p.deviceIDProvider)
	cancel()
	if err != nil {
		return nil, fmt.Errorf("reconnect using %s transport: %w", server.Type, err)
	}
	if remote == nil || remote.session == nil {
		return nil, errors.New("MCP handshake returned an empty session")
	}
	p.sessions[serverName] = append(live, remote)
	logMCPPoolEvent(p.agentName, serverName, server.Type, "opened", len(p.sessions[serverName]), p.desiredConnections(server))
	return remote, nil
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

func makeCacheKey(serverName string, server Server, method string, params json.RawMessage, requestHeaders map[string]string) (string, error) {
	data, err := json.Marshal(cacheKeyData{Server: serverName, Config: server, Method: method, Params: params, RequestHeader: requestHeaders})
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
	case "resources/templates/list":
		var request *mcp.ListResourceTemplatesParams
		if err := decodeParams(params, &request); err != nil {
			return nil, err
		}
		result, err = session.ListResourceTemplates(ctx, request)
	case "tools/call":
		var request *mcp.CallToolParams
		if err := decodeParams(params, &request); err != nil {
			return nil, err
		}
		if request == nil || strings.TrimSpace(request.Name) == "" {
			return nil, errors.New("tools/call params.name is required")
		}
		result, err = session.CallTool(ctx, request)
	case "prompts/get":
		var request *mcp.GetPromptParams
		if err := decodeParams(params, &request); err != nil {
			return nil, err
		}
		if request == nil || strings.TrimSpace(request.Name) == "" {
			return nil, errors.New("prompts/get params.name is required")
		}
		result, err = session.GetPrompt(ctx, request)
	case "resources/read":
		var request *mcp.ReadResourceParams
		if err := decodeParams(params, &request); err != nil {
			return nil, err
		}
		if request == nil || strings.TrimSpace(request.URI) == "" {
			return nil, errors.New("resources/read params.uri is required")
		}
		result, err = session.ReadResource(ctx, request)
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

func callRemoteWithReadTimeout(ctx context.Context, remote *remoteSession, method string, params json.RawMessage) (json.RawMessage, error) {
	if remote == nil || remote.session == nil {
		return nil, ErrServerNotConnected
	}
	if remote.readTimedOut() {
		return nil, ErrReadTimeout
	}
	if remote.isDone() {
		return nil, ErrServerNotConnected
	}
	stopCancellation := func() bool { return true }
	if remote.stdioReader != nil {
		stopCancellation = context.AfterFunc(ctx, func() { _ = remote.stdioReader.Close() })
	}
	defer stopCancellation()
	endRead := remote.beginReadTimeout()
	defer endRead()
	return callRemote(ctx, remote.session, method, params)
}

func configuredHTTPTransport(base *http.Transport, connectTimeout, readTimeout time.Duration) *http.Transport {
	transport := base.Clone()
	transport.ResponseHeaderTimeout = readTimeout
	if transport.TLSHandshakeTimeout <= 0 || transport.TLSHandshakeTimeout > connectTimeout {
		transport.TLSHandshakeTimeout = connectTimeout
	}
	originalDialContext := transport.DialContext
	dialer := &net.Dialer{KeepAlive: 30 * time.Second}
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		dialCtx, cancel := context.WithTimeout(ctx, connectTimeout)
		defer cancel()
		var conn net.Conn
		var err error
		if originalDialContext != nil {
			conn, err = originalDialContext(dialCtx, network, address)
		} else {
			conn, err = dialer.DialContext(dialCtx, network, address)
		}
		if errors.Is(dialCtx.Err(), context.DeadlineExceeded) {
			return nil, errors.Join(ErrConnectTimeout, err)
		}
		return conn, err
	}
	return transport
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
	base             http.RoundTripper
	headers          map[string]string
	readTimeout      time.Duration
	deviceIDProvider func() string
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
	for name, value := range requestHeadersFromContext(request.Context()) {
		canonical := textproto.CanonicalMIMEHeaderKey(name)
		clone.Header.Set(canonical, value)
	}
	if t.deviceIDProvider != nil {
		clone.Header.Set("mcp-device", strings.TrimSpace(t.deviceIDProvider()))
	}
	if t.readTimeout > 0 {
		return t.roundTripWithReadTimeout(clone, base)
	}
	return base.RoundTrip(clone)
}
