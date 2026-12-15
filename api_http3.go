// See LICENSE file in the project root for license information.

package rstream

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"
)

// Only a failed handshake can select TCP: an HTTP response failure may follow
// an executed mutation and must never cause transport fallback.
type apiQUICDialError struct{ err error }

func (e *apiQUICDialError) Error() string { return e.err.Error() }
func (e *apiQUICDialError) Unwrap() error { return e.err }

// A response keeps its pool alive through Body.Close, including SSE streams.
type apiHTTP3Pool struct {
	*http3.Transport
	active int // protected by apiHTTP3Transport.mu
}

type apiHTTP3Body struct {
	io.Reader
	close func() error
}

func (b *apiHTTP3Body) Close() error { return b.close() }

type apiHTTP3Transport struct {
	pool          *apiHTTP3Pool
	config        *tls.Config
	client        *Client
	template      *QUICTransport
	fallback      http.RoundTripper
	fallbackDelay time.Duration
	useTCP        atomic.Bool
	mu            sync.Mutex
	closed        bool
	dialers       map[*QUICTransport]struct{}
	workers       sync.WaitGroup
}

func newAPIHTTP3Transport(client *Client, template *QUICTransport, cfg *tls.Config, fallback http.RoundTripper, delay time.Duration) *apiHTTP3Transport {
	return &apiHTTP3Transport{client: client, template: template, config: cfg, fallback: fallback, fallbackDelay: delay, dialers: make(map[*QUICTransport]struct{})}
}

func (t *apiHTTP3Transport) acquirePool() *apiHTTP3Pool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return nil
	}
	if t.pool == nil {
		t.pool = &apiHTTP3Pool{Transport: &http3.Transport{TLSClientConfig: t.config, MaxResponseHeaderBytes: 64 * 1024, Dial: t.dial}}
	}
	t.pool.active++
	return t.pool
}

func (t *apiHTTP3Transport) releasePool(pool *apiHTTP3Pool, ctx context.Context) {
	t.mu.Lock()
	pool.active--
	// A restarted peer may have lost the connection without sending a close.
	// Give the existing read retry a fresh pool without disrupting other users.
	if !t.closed && pool == t.pool && context.Cause(ctx) == errAPIReadAttemptTimeout {
		t.pool = nil
	}
	drained := pool != t.pool && pool.active == 0
	t.mu.Unlock()
	if drained {
		_ = pool.Close()
	}
}

func (t *apiHTTP3Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	if t.useTCP.Load() {
		return t.fallback.RoundTrip(req)
	}
	pool := t.acquirePool()
	if pool == nil {
		if req.Body != nil {
			_ = req.Body.Close()
		}
		return nil, net.ErrClosed
	}
	response, err := pool.RoundTrip(req)
	if err == nil {
		body := response.Body
		response.Body = &apiHTTP3Body{Reader: body, close: sync.OnceValue(func() error {
			err := body.Close()
			t.releasePool(pool, req.Context())
			return err
		})}
		return response, nil
	}
	t.releasePool(pool, req.Context())
	var dialError *apiQUICDialError
	if t.fallback == nil || !errors.As(err, &dialError) || !retryableAPITransportError(req.Context(), 0, dialError.err) {
		return response, err
	}
	if req.Body != nil && req.Body != http.NoBody {
		if req.GetBody == nil {
			return response, err
		}
		body, bodyErr := req.GetBody()
		if bodyErr != nil {
			return nil, bodyErr
		}
		req = req.Clone(req.Context())
		req.Body = body
	}
	t.useTCP.Store(true)
	return t.fallback.RoundTrip(req)
}

func (t *apiHTTP3Transport) dial(ctx context.Context, addr string, cfg *tls.Config, _ *quic.Config) (*quic.Conn, error) {
	ctx, finish, err := t.client.beginDial(ctx)
	if err != nil {
		return nil, err
	}
	defer finish()
	if t.fallback != nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, t.fallbackDelay)
		defer cancel()
	}
	owned := cloneQUICTransport(t.template)
	if err := validateFIPSClient(owned, cfg); err != nil {
		return nil, err
	}
	if err := validateFIPSQUICConfig(cfg); err != nil {
		return nil, err
	}
	t.mu.Lock()
	if t.closed || len(t.dialers) >= 4 {
		t.mu.Unlock()
		return nil, net.ErrClosed
	}
	t.dialers[owned] = struct{}{}
	t.workers.Add(1)
	t.mu.Unlock()
	conn, err := dialWithECHResult(ctx, addr, cfg, echResolverOptions(owned), func(ctx context.Context, addr string, cfg *tls.Config) (*quic.Conn, error) {
		origin, err := quicTransportOrigin(addr, cfg)
		if err != nil {
			return nil, err
		}
		return owned.connection(ctx, addr, cfg, origin)
	})
	if err != nil {
		t.release(owned)
		return nil, &apiQUICDialError{err: err}
	}
	go func() { <-conn.Context().Done(); t.release(owned) }()
	return conn, nil
}

func (t *apiHTTP3Transport) release(owned *QUICTransport) {
	_ = owned.Close()
	t.mu.Lock()
	delete(t.dialers, owned)
	t.mu.Unlock()
	t.workers.Done()
}

func (t *apiHTTP3Transport) CloseIdleConnections() {
	t.mu.Lock()
	pool := t.pool
	if t.closed || pool == nil || pool.active != 0 {
		t.mu.Unlock()
		return
	}
	t.pool = nil
	t.mu.Unlock()
	_ = pool.Close()
}

func (t *apiHTTP3Transport) Close() error {
	t.mu.Lock()
	t.closed = true
	pool := t.pool
	dialers := make([]*QUICTransport, 0, len(t.dialers))
	for dialer := range t.dialers {
		dialers = append(dialers, dialer)
	}
	t.mu.Unlock()
	for _, dialer := range dialers {
		_ = dialer.Close()
	}
	var err error
	if pool != nil {
		err = pool.Close()
	}
	t.workers.Wait()
	return err
}

func (c *Client) apiQUICOptions() (*QUICTransport, bool, time.Duration) {
	c.transportMu.Lock()
	transport := c.Transport
	c.transportMu.Unlock()
	switch t := transport.(type) {
	case *QUICTransport:
		return cloneQUICTransport(t), false, 0
	case *AutoTransport:
		if t == nil || (c.TLSClientConfig != nil && c.TLSClientConfig.MaxVersion != 0 && c.TLSClientConfig.MaxVersion < tls.VersionTLS13) {
			return nil, false, 0
		}
		delay := defaultAutoTransportFallbackDelay
		if t.FallbackDelay != nil && *t.FallbackDelay > 0 {
			delay = *t.FallbackDelay
		}
		return cloneQUICTransport(t.QUIC), true, delay
	default:
		return nil, false, 0
	}
}

func (c *Client) closeAPIHTTP3Transports() error {
	c.apiMu.Lock()
	api, discovery := c.apiHTTP3, c.discoveryHTTP3
	c.apiHTTP3 = nil
	c.discoveryHTTP3 = nil
	c.apiMu.Unlock()
	var err error
	if api != nil {
		err = api.Close()
	}
	if discovery != nil {
		err = errors.Join(err, discovery.Close())
	}
	return err
}
