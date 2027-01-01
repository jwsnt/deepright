package http11client

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type Options struct {
	Timeout               time.Duration
	ConnectTimeout        time.Duration
	KeepAlive             time.Duration
	MaxIdleConns          int
	MaxIdleConnsPerHost   int
	MaxConnsPerHost       int
	IdleConnTimeout       time.Duration
	ResponseHeaderTimeout time.Duration
	TLSHandshakeTimeout   time.Duration
	TLSClientConfig       *tls.Config
	DisableKeepAlives     bool
	OnConnectionOpen      func(string)
	OnConnectionClose     func(string)
}

func NewClient(opts Options) *http.Client {
	return &http.Client{
		Transport: NewTransport(opts),
		Timeout:   opts.Timeout,
	}
}

func NewTransport(opts Options) *http.Transport {
	connectTimeout := opts.ConnectTimeout
	if connectTimeout <= 0 {
		connectTimeout = 5 * time.Second
	}
	keepAlive := opts.KeepAlive
	if keepAlive <= 0 {
		keepAlive = 60 * time.Second
	}
	maxIdleConns := opts.MaxIdleConns
	if maxIdleConns <= 0 {
		maxIdleConns = 100
	}
	maxIdleConnsPerHost := opts.MaxIdleConnsPerHost
	if maxIdleConnsPerHost <= 0 {
		maxIdleConnsPerHost = 100
	}
	idleConnTimeout := opts.IdleConnTimeout
	if idleConnTimeout <= 0 {
		idleConnTimeout = 90 * time.Second
	}
	tlsHandshakeTimeout := opts.TLSHandshakeTimeout
	if tlsHandshakeTimeout <= 0 {
		tlsHandshakeTimeout = 10 * time.Second
	}

	dialer := &net.Dialer{
		Timeout:   connectTimeout,
		KeepAlive: keepAlive,
	}
	trackConnection := func(conn net.Conn, addr string) net.Conn {
		if opts.OnConnectionOpen != nil {
			opts.OnConnectionOpen(addr)
		}
		return &trackedConn{
			Conn: conn,
			onClose: func() {
				if opts.OnConnectionClose != nil {
					opts.OnConnectionClose(addr)
				}
			},
		}
	}
	dialContext := func(ctx context.Context, network, addr string) (net.Conn, error) {
		conn, err := dialer.DialContext(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		if tc, ok := conn.(*net.TCPConn); ok {
			_ = tc.SetNoDelay(true)
		}
		return trackConnection(conn, addr), nil
	}
	tlsConfig := func(addr string) *tls.Config {
		var config *tls.Config
		if opts.TLSClientConfig != nil {
			config = opts.TLSClientConfig.Clone()
		} else {
			config = &tls.Config{}
		}
		if config.ServerName == "" {
			host, _, err := net.SplitHostPort(addr)
			if err == nil {
				config.ServerName = strings.Trim(host, "[]")
			}
		}
		return config
	}
	transport := &http.Transport{
		DialContext: dialContext,
		DialTLSContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			// Use one deadline for DNS/TCP establishment and the TLS handshake,
			// so connect_timeout bounds the complete connection setup.
			connectCtx, cancel := context.WithTimeout(ctx, connectTimeout)
			defer cancel()
			conn, err := dialer.DialContext(connectCtx, network, addr)
			if err != nil {
				return nil, err
			}
			if tc, ok := conn.(*net.TCPConn); ok {
				_ = tc.SetNoDelay(true)
			}
			conn = trackConnection(conn, addr)
			tlsConn := tls.Client(conn, tlsConfig(addr))
			if err := tlsConn.HandshakeContext(connectCtx); err != nil {
				_ = conn.Close()
				return nil, err
			}
			return tlsConn, nil
		},
		MaxIdleConns:          maxIdleConns,
		MaxIdleConnsPerHost:   maxIdleConnsPerHost,
		MaxConnsPerHost:       opts.MaxConnsPerHost,
		IdleConnTimeout:       idleConnTimeout,
		ResponseHeaderTimeout: opts.ResponseHeaderTimeout,
		TLSHandshakeTimeout:   tlsHandshakeTimeout,
		DisableKeepAlives:     opts.DisableKeepAlives,
		ForceAttemptHTTP2:     false,
		// Keep ALPN from upgrading the client to HTTP/2.
		TLSNextProto: map[string]func(string, *tls.Conn) http.RoundTripper{},
	}
	return transport
}

type trackedConn struct {
	net.Conn
	onClose func()
	once    sync.Once
}

func (c *trackedConn) Close() error {
	err := c.Conn.Close()
	c.once.Do(func() {
		if c.onClose != nil {
			c.onClose()
		}
	})
	return err
}
