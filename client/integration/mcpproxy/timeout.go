package mcpproxy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type idleTimeoutBody struct {
	body      io.ReadCloser
	timeout   time.Duration
	ctx       context.Context
	cancel    context.CancelCauseFunc
	state     *readTimeoutState
	closeOnce sync.Once
	closeErr  error
}

type readTimeoutState struct {
	mu       sync.Mutex
	timedOut bool
	done     chan struct{}
	once     sync.Once
}

func (s *readTimeoutState) markTimedOut() {
	s.once.Do(func() {
		s.mu.Lock()
		s.timedOut = true
		s.mu.Unlock()
		close(s.done)
	})
}

func (s *readTimeoutState) hasTimedOut() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.timedOut
}

func (b *idleTimeoutBody) Read(buffer []byte) (int, error) {
	if b.timeout <= 0 {
		return b.body.Read(buffer)
	}
	timer := time.AfterFunc(b.timeout, func() {
		b.state.markTimedOut()
		b.cancel(ErrReadTimeout)
	})
	var n int
	var err error
	for {
		n, err = b.body.Read(buffer)
		if n > 0 || err != nil {
			break
		}
	}
	if !timer.Stop() {
		<-b.state.done
	}
	if b.state.hasTimedOut() || errors.Is(context.Cause(b.ctx), ErrReadTimeout) {
		return n, errors.Join(ErrReadTimeout, err)
	}
	return n, err
}

func (b *idleTimeoutBody) Close() error {
	b.closeOnce.Do(func() {
		b.cancel(nil)
		b.closeErr = b.body.Close()
	})
	return b.closeErr
}

type idleTimeoutReader struct {
	reader   io.ReadCloser
	timeout  time.Duration
	mu       sync.Mutex
	active   int
	timedOut bool
	closed   bool
	timer    *time.Timer
	closeErr error
}

func newIdleTimeoutReader(reader io.ReadCloser, timeout time.Duration) *idleTimeoutReader {
	return &idleTimeoutReader{reader: reader, timeout: timeout}
}

func (r *idleTimeoutReader) begin() func() {
	if r == nil || r.timeout <= 0 {
		return func() {}
	}
	r.mu.Lock()
	started := !r.closed && !r.timedOut
	if started {
		r.active++
		r.resetTimerLocked()
	}
	r.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			if !started {
				return
			}
			r.mu.Lock()
			if r.active > 0 {
				r.active--
			}
			if r.active == 0 && r.timer != nil {
				r.timer.Stop()
			}
			r.mu.Unlock()
		})
	}
}

func (r *idleTimeoutReader) resetTimerLocked() {
	if r.timer == nil {
		r.timer = time.AfterFunc(r.timeout, r.expire)
		return
	}
	r.timer.Reset(r.timeout)
}

func (r *idleTimeoutReader) expire() {
	r.mu.Lock()
	if r.closed || r.timedOut || r.active == 0 {
		r.mu.Unlock()
		return
	}
	r.timedOut = true
	reader := r.reader
	r.mu.Unlock()
	_ = reader.Close()
}

func (r *idleTimeoutReader) Read(buffer []byte) (int, error) {
	n, err := r.reader.Read(buffer)
	r.mu.Lock()
	if n > 0 && r.active > 0 && !r.timedOut {
		r.resetTimerLocked()
	}
	timedOut := r.timedOut
	r.mu.Unlock()
	if timedOut {
		return n, errors.Join(ErrReadTimeout, err)
	}
	return n, err
}

func (r *idleTimeoutReader) Close() error {
	r.mu.Lock()
	if r.closed {
		err := r.closeErr
		r.mu.Unlock()
		return err
	}
	r.closed = true
	if r.timer != nil {
		r.timer.Stop()
	}
	r.mu.Unlock()

	err := r.reader.Close()
	if errors.Is(err, os.ErrClosed) {
		err = nil
	}
	r.mu.Lock()
	r.closeErr = err
	r.mu.Unlock()
	return err
}

func (r *idleTimeoutReader) hasTimedOut() bool {
	if r == nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.timedOut
}

type managedCommandTransport struct {
	command     *exec.Cmd
	readTimeout time.Duration
	mu          sync.Mutex
	reader      *idleTimeoutReader
	process     *managedCommandProcess
	connection  *managedCommandConnection
	stopConnect func() bool
}

func (t *managedCommandTransport) Connect(ctx context.Context) (mcp.Connection, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	stdout, err := t.command.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stdin, err := t.command.StdinPipe()
	if err != nil {
		_ = stdout.Close()
		return nil, err
	}
	if err := t.command.Start(); err != nil {
		_ = stdout.Close()
		_ = stdin.Close()
		return nil, err
	}
	process := &managedCommandProcess{command: t.command}
	reader := newIdleTimeoutReader(stdout, t.readTimeout)
	endConnectRead := reader.begin()
	t.mu.Lock()
	t.reader = reader
	t.process = process
	t.mu.Unlock()
	base, err := (&mcp.IOTransport{Reader: reader, Writer: stdin}).Connect(ctx)
	if err != nil {
		endConnectRead()
		_ = reader.Close()
		_ = stdin.Close()
		_ = process.terminate(true)
		return nil, err
	}
	connection := &managedCommandConnection{Connection: base, process: process, reader: reader}
	t.mu.Lock()
	t.connection = connection
	t.stopConnect = context.AfterFunc(ctx, func() { _ = reader.Close() })
	t.mu.Unlock()
	return connection, nil
}

func (t *headerTransport) roundTripWithReadTimeout(request *http.Request, base http.RoundTripper) (*http.Response, error) {
	ctx, cancel := context.WithCancelCause(request.Context())
	clone := request.Clone(ctx)
	state := &readTimeoutState{done: make(chan struct{})}
	response, err := base.RoundTrip(clone)
	if err != nil {
		cancel(nil)
		if request.Context().Err() != nil {
			return nil, err
		}
		if strings.Contains(strings.ToLower(err.Error()), "tls handshake timeout") {
			return nil, errors.Join(ErrConnectTimeout, err)
		}
		var networkError net.Error
		if !errors.Is(err, ErrConnectTimeout) && errors.As(err, &networkError) && networkError.Timeout() {
			return nil, errors.Join(ErrReadTimeout, err)
		}
		return nil, err
	}
	if response == nil || response.Body == nil {
		cancel(nil)
		return response, nil
	}
	response.Body = &idleTimeoutBody{
		body:    response.Body,
		timeout: t.readTimeout,
		ctx:     ctx,
		cancel:  cancel,
		state:   state,
	}
	return response, nil
}

func (t *managedCommandTransport) endConnectRead() {
	t.mu.Lock()
	reader := t.reader
	stop := t.stopConnect
	t.stopConnect = nil
	t.mu.Unlock()
	if stop != nil {
		stop()
	}
	if reader != nil {
		reader.endConnectRead()
	}
}

func (t *managedCommandTransport) readController() *idleTimeoutReader {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.reader
}

func (r *idleTimeoutReader) endConnectRead() {
	r.mu.Lock()
	if r.active > 0 {
		r.active--
	}
	if r.active == 0 && r.timer != nil {
		r.timer.Stop()
	}
	r.mu.Unlock()
}

func (t *managedCommandTransport) Close() error {
	t.endConnectRead()
	t.mu.Lock()
	connection := t.connection
	reader := t.reader
	process := t.process
	t.mu.Unlock()
	if connection != nil {
		return connection.Close()
	}
	var closeErr error
	if reader != nil {
		closeErr = reader.Close()
	}
	return errors.Join(closeErr, process.terminate(false))
}

func (t *managedCommandTransport) abort() error {
	t.endConnectRead()
	t.mu.Lock()
	connection := t.connection
	reader := t.reader
	process := t.process
	t.mu.Unlock()
	var closeErr error
	if connection != nil {
		closeErr = connection.Connection.Close()
	} else if reader != nil {
		closeErr = reader.Close()
	}
	return errors.Join(closeErr, process.terminate(true))
}

type managedCommandConnection struct {
	mcp.Connection
	process   *managedCommandProcess
	reader    *idleTimeoutReader
	closeOnce sync.Once
	closeErr  error
}

func (c *managedCommandConnection) Close() error {
	c.closeOnce.Do(func() {
		connectionErr := c.Connection.Close()
		c.closeErr = errors.Join(connectionErr, c.process.terminate(c.reader.hasTimedOut()))
	})
	return c.closeErr
}

type managedCommandProcess struct {
	command  *exec.Cmd
	waitOnce sync.Once
	done     chan struct{}
	waitErr  error
}

func (p *managedCommandProcess) terminate(force bool) error {
	if p == nil || p.command == nil || p.command.Process == nil {
		return nil
	}
	p.waitOnce.Do(func() {
		p.done = make(chan struct{})
		go func() {
			p.waitErr = p.command.Wait()
			close(p.done)
		}()
	})
	wait := func() (error, bool) {
		select {
		case <-p.done:
			return p.waitErr, true
		case <-time.After(5 * time.Second):
			return nil, false
		}
	}
	if force {
		forcedWaitError := func(err error) error {
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) {
				return nil
			}
			return err
		}
		if err := p.command.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
			if waitErr, ok := wait(); ok {
				return errors.Join(err, forcedWaitError(waitErr))
			}
			return errors.Join(err, errors.New("unresponsive MCP subprocess after kill failure"))
		}
		if err, ok := wait(); ok {
			return forcedWaitError(err)
		}
		return fmt.Errorf("unresponsive MCP subprocess after kill")
	}
	if err, ok := wait(); ok {
		return err
	}
	if err := p.command.Process.Signal(os.Interrupt); err == nil {
		if err, ok := wait(); ok {
			return err
		}
	}
	if err := p.command.Process.Kill(); err != nil {
		return err
	}
	if err, ok := wait(); ok {
		return err
	}
	return fmt.Errorf("unresponsive MCP subprocess")
}
