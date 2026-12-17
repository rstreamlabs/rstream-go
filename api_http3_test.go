// See LICENSE file in the project root for license information.

package rstream

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"
)

func serveAPIHTTP3(t *testing.T, addr string, cfg *tls.Config, handler http.Handler) {
	t.Helper()
	serveAPIHTTP3Server(t, addr, &http3.Server{TLSConfig: cfg.Clone(), Handler: handler})
}

func serveAPIHTTP3Server(t *testing.T, addr string, server *http3.Server) {
	t.Helper()
	packet, err := net.ListenPacket("udp", addr)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { defer close(done); _ = server.Serve(packet) }()
	t.Cleanup(func() {
		_ = server.Close()
		_ = packet.Close()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Error("HTTP/3 server did not stop")
		}
	})
}

func TestWatchInventoryHTTP3PeerClose(t *testing.T) {
	for _, tc := range []struct {
		name  string
		code  http3.ErrCode
		retry bool
	}{
		{"engine shutdown", 0, true},
		{"HTTP3 shutdown", http3.ErrCodeNoError, true},
		{"protocol error", http3.ErrCodeGeneralProtocolError, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newDiscoveryFixture(t, nil, true, false)
			f.client.MTLSAPIURL = f.dedicated.URL + "/api"
			f.client.Transport = &QUICTransport{}
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			var first atomic.Pointer[quic.Conn]
			var calls atomic.Int32
			serveAPIHTTP3Server(t, f.dedicated.Listener.Addr().String(), &http3.Server{
				TLSConfig: f.dedicated.TLS.Clone(),
				ConnContext: func(ctx context.Context, c *quic.Conn) context.Context {
					first.CompareAndSwap(nil, c)
					return ctx
				},
				Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "text/event-stream")
					payload := `{"type":"state.initial","object":{"tunnels":[]}}`
					if calls.Add(1) == 1 {
						payload = `{"type":"state.initial","object":{"tunnels":[{"id":"old"}]}}`
					}
					if _, err := io.WriteString(w, "data: "+payload+"\n\n"); err != nil {
						t.Error(err)
						return
					}
					w.(http.Flusher).Flush()
					select {
					case <-r.Context().Done():
					case <-ctx.Done():
					}
				}),
			})
			var views []InventorySnapshot
			stop := errors.New("done")
			err := f.client.WatchInventory(ctx, WatchInventoryOptions{Tunnels: &ListTunnelsFilters{}}, func(s InventorySnapshot) error {
				views = append(views, s)
				if len(views) == 1 {
					return first.Load().CloseWithError(quic.ApplicationErrorCode(tc.code), "")
				}
				if !s.Stale {
					return stop
				}
				return nil
			})
			if !tc.retry {
				if !errors.Is(err, &http3.Error{Remote: true, ErrorCode: tc.code}) || calls.Load() != 1 || len(views) != 1 {
					t.Fatalf("err=%v calls=%d snapshots=%d", err, calls.Load(), len(views))
				}
				return
			}
			if !errors.Is(err, stop) || calls.Load() != 2 || len(views) != 3 {
				t.Fatalf("err=%v calls=%d snapshots=%d", err, calls.Load(), len(views))
			}
			if views[0].Stale || !views[1].Stale || views[2].Stale || len(views[2].Tunnels) != 0 {
				t.Fatalf("unexpected snapshot order: %#v", views)
			}
			if len(views[1].Tunnels) != 1 || views[1].Tunnels[0].ID == nil || *views[1].Tunnels[0].ID != "old" {
				t.Fatalf("unexpected inventory across restart: %#v", views)
			}
		})
	}
}

func TestMTLSAPIHTTP3DiscoveryInventoryAndSSE(t *testing.T) {
	for _, mode := range []string{"quic", "auto"} {
		t.Run(mode, func(t *testing.T) {
			f := newDiscoveryFixture(t, nil, true, false)
			if mode == "quic" {
				f.client.Transport = &QUICTransport{}
			} else {
				f.client.Transport = &AutoTransport{}
			}
			var ordinaryH3, dedicatedH3 atomic.Int32
			serveAPIHTTP3(t, f.ordinary.Listener.Addr().String(), f.ordinary.TLS, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.ProtoMajor != 3 {
					t.Error("discovery did not use HTTP/3")
				}
				ordinaryH3.Add(1)
				f.ordinary.Config.Handler.ServeHTTP(w, r)
			}))
			serveAPIHTTP3(t, f.dedicated.Listener.Addr().String(), f.dedicated.TLS, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.ProtoMajor != 3 {
					t.Error("API did not use HTTP/3")
				}
				dedicatedH3.Add(1)
				f.dedicated.Config.Handler.ServeHTTP(w, r)
			}))
			if _, err := f.client.ListClients(t.Context(), nil); err != nil {
				t.Fatal(err)
			}
			if _, err := f.client.ListTunnels(t.Context(), nil); err != nil {
				t.Fatal(err)
			}
			if err := f.client.WatchSSE(t.Context(), nil, func(Event) error { return io.EOF }); !errors.Is(err, io.EOF) {
				t.Fatal(err)
			}
			if ordinaryH3.Load() != 1 || dedicatedH3.Load() != 3 || f.connections.Load() != 0 || f.certificates.Load() != 1 {
				t.Fatalf("discovery=%d API=%d TCP=%d certificate callbacks=%d", ordinaryH3.Load(), dedicatedH3.Load(), f.connections.Load(), f.certificates.Load())
			}
			api, discovery := f.client.apiHTTP3, f.client.discoveryHTTP3
			if err := f.client.Close(); err != nil {
				t.Fatal(err)
			}
			for _, pool := range []*apiHTTP3Transport{api, discovery} {
				pool.mu.Lock()
				remaining := len(pool.dialers)
				pool.mu.Unlock()
				if remaining != 0 {
					t.Fatal("Close leaked QUIC socket owners")
				}
			}
		})
	}
}

func TestAPIHTTP3AutoDoesNotFallbackAfterSendingMutation(t *testing.T) {
	f := newDiscoveryFixture(t, nil, true, false)
	f.client.MTLSAPIURL = f.dedicated.URL + "/api"
	var sent atomic.Int32
	serveAPIHTTP3(t, f.dedicated.Listener.Addr().String(), f.dedicated.TLS, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		sent.Add(1)
		panic(http.ErrAbortHandler)
	}))
	_, _, err := f.client.apiDo(t.Context(), http.MethodPost, "/mutation", nil, strings.NewReader(`{"ttlSeconds":600}`), nil, nil)
	if err == nil || sent.Load() != 1 || f.client.apiHTTP3.useTCP.Load() {
		t.Fatalf("ambiguous mutation was replayed or lost: sent=%d err=%v", sent.Load(), err)
	}
}

func TestAPIHTTP3AutoDoesNotFallbackOnUntrustedServer(t *testing.T) {
	f := newDiscoveryFixture(t, nil, true, false)
	f.client.TLSClientConfig.RootCAs = x509.NewCertPool()
	serveAPIHTTP3(t, f.ordinary.Listener.Addr().String(), f.ordinary.TLS, f.ordinary.Config.Handler)
	if _, err := f.client.EngineAPIURL(t.Context()); err == nil {
		t.Fatal("untrusted HTTP/3 discovery accepted")
	}
	if f.connections.Load() != 0 || f.discoveries.Load() != 0 || f.certificates.Load() != 0 {
		t.Fatal("TLS validation failure retried over TCP or disclosed identity")
	}
}

func TestAPIHTTP3AutoFallbackPreservesMutationBody(t *testing.T) {
	f := newDiscoveryFixture(t, nil, true, false)
	f.client.MTLSAPIURL = f.dedicated.URL + "/api"
	var calls atomic.Int32
	f.dedicated.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil || string(body) != `{"ttlSeconds":600}` {
			t.Errorf("body=%q err=%v", body, err)
		}
		calls.Add(1)
		_, _ = io.WriteString(w, `{"ok":true}`)
	})
	_, status, err := f.client.apiDo(t.Context(), http.MethodPost, "/mutation", nil, strings.NewReader(`{"ttlSeconds":600}`), nil, nil)
	if err != nil || status != 200 || calls.Load() != 1 || !f.client.apiHTTP3.useTCP.Load() {
		t.Fatalf("fallback failed: calls=%d status=%d err=%v", calls.Load(), status, err)
	}
}

func TestAPIHTTP3CloseCancelsPendingHandshake(t *testing.T) {
	f := newDiscoveryFixture(t, nil, true, false)
	f.client.Transport = &QUICTransport{}
	packet, err := net.ListenPacket("udp", f.ordinary.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer packet.Close()
	started := make(chan struct{})
	go func() { buffer := make([]byte, 2048); _, _, _ = packet.ReadFrom(buffer); close(started) }()
	done := make(chan error, 1)
	go func() { _, err := f.client.EngineAPIURL(context.Background()); done <- err }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("QUIC handshake did not start")
	}
	if err := f.client.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("closed handshake succeeded")
		}
	case <-time.After(time.Second):
		t.Fatal("Close left QUIC handshake running")
	}
}

func TestAPIHTTP3ReadRetryLeavesActiveStreamIntact(t *testing.T) {
	for _, stage := range []string{"headers", "body"} {
		t.Run(stage, func(t *testing.T) {
			t.Parallel()
			f := newDiscoveryFixture(t, nil, true, false)
			f.client.MTLSAPIURL = f.dedicated.URL + "/api"
			if stage == "headers" {
				f.client.Transport = &QUICTransport{}
			} else {
				f.client.Transport = &AutoTransport{}
			}
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			var streamAddr atomic.Value
			var attempts atomic.Int32
			resume := make(chan struct{})
			serveAPIHTTP3(t, f.dedicated.Listener.Addr().String(), f.dedicated.TLS, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/sse" {
					streamAddr.Store(r.RemoteAddr)
					w.Header().Set("Content-Type", "text/event-stream")
					_, _ = io.WriteString(w, "data: {\"type\":\"ready\"}\n\n")
					w.(http.Flusher).Flush()
					select {
					case <-resume:
						_, _ = io.WriteString(w, "data: {\"type\":\"resumed\"}\n\n")
					case <-ctx.Done():
					case <-r.Context().Done():
					}
					return
				}
				attempt := attempts.Add(1)
				if r.RemoteAddr == streamAddr.Load() {
					if stage == "body" {
						w.WriteHeader(http.StatusOK)
						w.(http.Flusher).Flush()
					}
					select {
					case <-r.Context().Done():
					case <-ctx.Done():
					}
					return
				}
				if attempt != 2 {
					t.Errorf("fresh connection on attempt %d, want the second", attempt)
				}
				f.dedicated.Config.Handler.ServeHTTP(w, r)
			}))
			ready := make(chan struct{}, 1)
			done := make(chan error, 1)
			go func() {
				done <- f.client.WatchSSE(ctx, nil, func(e Event) error {
					if e.Type == "ready" {
						ready <- struct{}{}
						return nil
					}
					if e.Type != "resumed" {
						return errors.New("unexpected event")
					}
					return io.EOF
				})
			}()
			select {
			case <-ready:
			case err := <-done:
				t.Fatalf("watch startup: %v", err)
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			f.client.CloseIdleConnections()
			_, err := f.client.ListTunnels(ctx, nil)
			close(resume)
			if err != nil {
				t.Errorf("list after stalled %s: %v", stage, err)
			}
			select {
			case err := <-done:
				if !errors.Is(err, io.EOF) {
					t.Fatalf("watch interrupted: %v", err)
				}
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			if attempts.Load() != 2 || f.certificates.Load() != 2 || f.connections.Load() != 0 {
				t.Fatalf("requests=%d QUIC handshakes=%d TCP connections=%d", attempts.Load(), f.certificates.Load(), f.connections.Load())
			}
			pool := f.client.apiHTTP3
			if err := f.client.Close(); err != nil {
				t.Fatal(err)
			}
			pool.mu.Lock()
			defer pool.mu.Unlock()
			if len(pool.dialers) != 0 {
				t.Fatal("client retained QUIC sockets")
			}
		})
	}
}

func TestAPIHTTP3CallerCancellationKeepsConnection(t *testing.T) {
	f := newDiscoveryFixture(t, nil, true, false)
	f.client.MTLSAPIURL = f.dedicated.URL + "/api"
	f.client.Transport = &QUICTransport{}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var requests atomic.Int32
	serveAPIHTTP3(t, f.dedicated.Listener.Addr().String(), f.dedicated.TLS, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) == 1 {
			cancel()
			return
		}
		f.dedicated.Config.Handler.ServeHTTP(w, r)
	}))
	if _, err := f.client.ListTunnels(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled read: %v", err)
	}
	if _, err := f.client.ListClients(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if requests.Load() != 2 || f.certificates.Load() != 1 {
		t.Fatalf("requests=%d QUIC handshakes=%d", requests.Load(), f.certificates.Load())
	}
	f.client.CloseIdleConnections()
	if _, err := f.client.ListTunnels(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if requests.Load() != 3 || f.certificates.Load() != 2 {
		t.Fatalf("after idle close: requests=%d QUIC handshakes=%d", requests.Load(), f.certificates.Load())
	}
}
