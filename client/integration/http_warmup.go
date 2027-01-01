package main

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"integration/http11client"
)

type integrationConnectionCounter struct {
	mu     sync.Mutex
	counts map[string]int
}

func newIntegrationConnectionCounter() *integrationConnectionCounter {
	return &integrationConnectionCounter{counts: make(map[string]int)}
}

func (c *integrationConnectionCounter) opened(addr string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.counts[normalizeIntegrationConnectionAddress(addr)]++
	c.mu.Unlock()
}

func (c *integrationConnectionCounter) closed(addr string) {
	if c == nil {
		return
	}
	key := normalizeIntegrationConnectionAddress(addr)
	c.mu.Lock()
	if c.counts[key] <= 1 {
		delete(c.counts, key)
	} else {
		c.counts[key]--
	}
	c.mu.Unlock()
}

func (c *integrationConnectionCounter) countForURL(rawURL string) int {
	if c == nil {
		return 0
	}
	u, err := url.Parse(rawURL)
	if err != nil || u.Hostname() == "" {
		return 0
	}
	port := u.Port()
	if port == "" {
		if strings.EqualFold(u.Scheme, "https") {
			port = "443"
		} else {
			port = "80"
		}
	}
	key := normalizeIntegrationConnectionAddress(net.JoinHostPort(u.Hostname(), port))
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.counts[key]
}

func normalizeIntegrationConnectionAddress(addr string) string {
	host, port, err := net.SplitHostPort(strings.TrimSpace(addr))
	if err != nil {
		return strings.ToLower(strings.TrimSpace(addr))
	}
	return net.JoinHostPort(strings.ToLower(strings.Trim(host, "[]")), port)
}

type integrationHTTPTransportSelector struct {
	persistent http.RoundTripper
	temporary  http.RoundTripper
	slots      chan struct{}
}

func (s *integrationHTTPTransportSelector) RoundTrip(req *http.Request) (*http.Response, error) {
	select {
	case s.slots <- struct{}{}:
		resp, err := s.persistent.RoundTrip(req)
		if err != nil {
			<-s.slots
			return nil, err
		}
		if resp.Body == nil {
			<-s.slots
			return resp, nil
		}
		resp.Body = &integrationSlotResponseBody{ReadCloser: resp.Body, release: func() { <-s.slots }}
		return resp, nil
	default:
		return s.temporary.RoundTrip(req)
	}
}

type integrationSlotResponseBody struct {
	io.ReadCloser
	once    sync.Once
	release func()
}

func (b *integrationSlotResponseBody) Close() error {
	err := b.ReadCloser.Close()
	b.once.Do(b.release)
	return err
}

type integrationHTTPManager struct {
	client       *http.Client
	warmupClient *http.Client
	persistent   *http.Transport
	temporary    *http.Transport
	counter      *integrationConnectionCounter
	connections  int
	retry        time.Duration
	readTimeout  time.Duration
	connect      time.Duration
	mu           sync.Mutex
	lastHost     string
}

func newIntegrationHTTPManager(cfg *Config) *integrationHTTPManager {
	connectTimeout := 5 * time.Second
	readTimeout := 300 * time.Second
	keepalive := 120 * time.Second
	connections := 2
	retry := 15 * time.Second
	if cfg != nil {
		if cfg.ConnectTimeoutMs > 0 {
			connectTimeout = time.Duration(cfg.ConnectTimeoutMs) * time.Millisecond
		}
		if cfg.HTTPReadTimeout > 0 {
			readTimeout = cfg.HTTPReadTimeout
		}
		if cfg.WarmupKeepaliveMs > 0 {
			keepalive = time.Duration(cfg.WarmupKeepaliveMs) * time.Millisecond
		}
		if cfg.WarmupConnection > 0 {
			connections = cfg.WarmupConnection
		}
		if cfg.HeartbeatRetryMs > 0 {
			retry = time.Duration(cfg.HeartbeatRetryMs) * time.Millisecond
		}
	}
	counter := newIntegrationConnectionCounter()
	newTransport := func(maxConns int, disableKeepAlives bool, track bool) *http.Transport {
		opts := http11client.Options{
			ConnectTimeout:        connectTimeout,
			KeepAlive:             60 * time.Second,
			MaxIdleConns:          maxConns,
			MaxIdleConnsPerHost:   maxConns,
			MaxConnsPerHost:       maxConns,
			IdleConnTimeout:       keepalive,
			ResponseHeaderTimeout: readTimeout,
			DisableKeepAlives:     disableKeepAlives,
		}
		if track {
			opts.OnConnectionOpen = counter.opened
			opts.OnConnectionClose = counter.closed
		}
		return http11client.NewTransport(opts)
	}
	persistent := newTransport(connections, false, true)
	temporary := newTransport(0, true, false)
	selector := &integrationHTTPTransportSelector{
		persistent: persistent,
		temporary:  temporary,
		slots:      make(chan struct{}, connections),
	}
	client := &http.Client{Transport: selector}
	return &integrationHTTPManager{
		client: client,
		// Warmup probes share the selector so a busy persistent pool is visible
		// to chats, which can then use the temporary transport instead of queuing.
		warmupClient: client,
		persistent:   persistent,
		temporary:    temporary,
		counter:      counter,
		connections:  connections,
		retry:        retry,
		readTimeout:  readTimeout,
		connect:      connectTimeout,
	}
}

func (m *integrationHTTPManager) startWarmup(ctx context.Context, host func() string) {
	if m == nil {
		log.Printf("[http] warmup failed: manager is nil")
		return
	}
	if ctx == nil {
		log.Printf("[http] warmup failed: context is nil")
		return
	}
	if host == nil {
		log.Printf("[http] warmup failed: upstream host resolver is nil")
		return
	}
	go func() {
		m.replenish(ctx, host)
		ticker := time.NewTicker(m.retry)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				m.replenish(ctx, host)
			}
		}
	}()
}

func (m *integrationHTTPManager) replenish(ctx context.Context, hostFn func() string) {
	if m == nil {
		log.Printf("[http] warmup failed: manager is nil")
		return
	}
	if ctx == nil {
		log.Printf("[http] warmup failed: context is nil")
		return
	}
	if hostFn == nil {
		log.Printf("[http] warmup failed: upstream host resolver is nil")
		return
	}
	base := strings.TrimRight(strings.TrimSpace(hostFn()), "/")
	if base == "" {
		log.Printf("[http] warmup failed: upstream host is empty")
		return
	}
	healthURL := base + "/health"
	parsed, err := url.Parse(healthURL)
	if err != nil || parsed.Hostname() == "" {
		log.Printf("[http] warmup failed: invalid health URL %q", healthURL)
		return
	}
	port := parsed.Port()
	if port == "" {
		port = defaultPortForScheme(parsed.Scheme)
	}
	hostKey := normalizeIntegrationConnectionAddress(net.JoinHostPort(parsed.Hostname(), port))
	m.mu.Lock()
	if m.lastHost != "" && m.lastHost != hostKey {
		m.persistent.CloseIdleConnections()
	}
	m.lastHost = hostKey
	m.mu.Unlock()

	active := m.counter.countForURL(healthURL)
	log.Printf("[http] warmup checking host=%s active=%d target=%d", parsed.Host, active, m.connections)
	var wg sync.WaitGroup
	// Probe the whole warm pool each retry interval. Besides replenishing
	// sockets that expired from the idle pool, this discovers connections the
	// remote side closed without a local close notification.
	for i := 0; i < m.connections; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			timeout := m.connect + m.readTimeout
			if timeout < time.Second {
				timeout = time.Second
			}
			requestCtx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()
			req, err := http.NewRequestWithContext(requestCtx, http.MethodGet, healthURL, nil)
			if err != nil {
				log.Printf("[http] warmup failed: create request host=%s err=%v", parsed.Host, err)
				return
			}
			resp, err := m.warmupClient.Do(req)
			if err != nil {
				log.Printf("[http] warmup failed: host=%s err=%v", parsed.Host, err)
				return
			}
			if _, err := io.Copy(io.Discard, io.LimitReader(resp.Body, 64*1024)); err != nil {
				log.Printf("[http] warmup failed: read response body host=%s err=%v", parsed.Host, err)
			}
			if err := resp.Body.Close(); err != nil {
				log.Printf("[http] warmup failed: close response body host=%s err=%v", parsed.Host, err)
			}
			if resp.StatusCode < 200 || resp.StatusCode >= 300 {
				log.Printf("[http] warmup failed: host=%s status=%d", parsed.Host, resp.StatusCode)
			}
		}()
	}
	wg.Wait()
	active = m.counter.countForURL(healthURL)
	if active < m.connections {
		log.Printf("[http] warmup incomplete: host=%s active=%d target=%d", parsed.Host, active, m.connections)
	}
}

func defaultPortForScheme(scheme string) string {
	if strings.EqualFold(scheme, "https") {
		return "443"
	}
	return "80"
}

func (m *integrationHTTPManager) closeIdleConnections() {
	if m == nil {
		return
	}
	m.persistent.CloseIdleConnections()
	m.temporary.CloseIdleConnections()
}

func handleUpstreamHealth(cfg *Config, client *http.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		base := strings.TrimRight(cfg.currentHost(), "/")
		timeout := time.Duration(cfg.ConnectTimeoutMs)*time.Millisecond + cfg.HTTPReadTimeout
		if timeout < time.Second {
			timeout = time.Second
		}
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/health", nil)
		if err != nil {
			writeUpstreamHealth(w, false)
			return
		}
		resp, err := client.Do(req)
		if err != nil {
			log.Printf("[http] remote health check failed: host=%s err=%v", base, err)
			writeUpstreamHealth(w, false)
			return
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64*1024))
		_ = resp.Body.Close()
		writeUpstreamHealth(w, resp.StatusCode >= 200 && resp.StatusCode < 300)
	}
}

func writeUpstreamHealth(w http.ResponseWriter, healthy bool) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"remoteHealthy": healthy,
	})
}
