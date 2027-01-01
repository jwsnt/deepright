package main

import (
	"errors"
	"io"
	"sync"
	"time"
)

var errIntegrationHTTPReadIdleTimeout = errors.New("SSE response read idle timeout")

type integrationHTTPReadResult struct {
	data []byte
	err  error
}

// integrationIdleTimeoutBody applies a timeout between received body chunks.
// It leaves the request context unbounded so a healthy SSE stream can run for
// as long as needed.
type integrationIdleTimeoutBody struct {
	body       io.ReadCloser
	timeout    time.Duration
	results    chan integrationHTTPReadResult
	closed     chan struct{}
	closeOnce  sync.Once
	current    []byte
	pendingErr error
	timer      *time.Timer
	timerC     <-chan time.Time
}

func newIntegrationIdleTimeoutBody(body io.ReadCloser, timeout time.Duration) io.ReadCloser {
	if body == nil || timeout <= 0 {
		return body
	}
	reader := &integrationIdleTimeoutBody{
		body:    body,
		timeout: timeout,
		results: make(chan integrationHTTPReadResult, 1),
		closed:  make(chan struct{}),
		timer:   time.NewTimer(timeout),
	}
	reader.timerC = reader.timer.C
	go reader.readLoop()
	return reader
}

func (b *integrationIdleTimeoutBody) readLoop() {
	buffer := make([]byte, 32*1024)
	for {
		n, err := b.body.Read(buffer)
		if n > 0 || err != nil {
			result := integrationHTTPReadResult{err: err}
			if n > 0 {
				result.data = append([]byte(nil), buffer[:n]...)
			}
			select {
			case b.results <- result:
			case <-b.closed:
				return
			}
		}
		if err != nil {
			return
		}
	}
}

func (b *integrationIdleTimeoutBody) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for {
		if len(b.current) > 0 {
			n := copy(p, b.current)
			b.current = b.current[n:]
			return n, nil
		}
		if b.pendingErr != nil {
			err := b.pendingErr
			b.pendingErr = nil
			return 0, err
		}
		select {
		case result := <-b.results:
			if len(result.data) > 0 {
				b.resetTimer()
				b.current = result.data
			}
			if result.err != nil {
				b.pendingErr = result.err
			}
		case <-b.timerC:
			_ = b.body.Close()
			return 0, errIntegrationHTTPReadIdleTimeout
		case <-b.closed:
			return 0, errors.New("response body closed")
		}
	}
}

func (b *integrationIdleTimeoutBody) resetTimer() {
	if !b.timer.Stop() {
		select {
		case <-b.timer.C:
		default:
		}
	}
	b.timer.Reset(b.timeout)
	b.timerC = b.timer.C
}

func (b *integrationIdleTimeoutBody) Close() error {
	b.closeOnce.Do(func() {
		close(b.closed)
		if b.timer != nil {
			b.timer.Stop()
		}
	})
	return b.body.Close()
}
