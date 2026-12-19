// See LICENSE file in the project root for license information.

//go:build !rstream_fips

package webtty

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/rstreamlabs/rstream-go/webtty/pb"
)

func TestWebSocketTransportSession(t *testing.T) {
	for _, mode := range []string{"ws", "wss", "proxy-ws", "proxy-wss", "custom-wss", "untrusted-wss"} {
		t.Run(mode, func(t *testing.T) {
			for _, key := range []string{"HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "http_proxy", "https_proxy", "no_proxy", "REQUEST_METHOD"} {
				t.Setenv(key, "")
			}
			secure := strings.HasSuffix(mode, "wss")
			proxied := strings.HasPrefix(mode, "proxy-")
			token := "fixture"
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			var upgrades, connects atomic.Int32
			server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer fixture" || r.Header.Get("Proxy-Authorization") != "" {
					t.Error("unexpected destination credentials")
				}
				if secure && proxied && r.TLS.ServerName != "example.com" {
					t.Errorf("SNI = %q", r.TLS.ServerName)
				}
				conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
				if err != nil {
					t.Error(err)
					return
				}
				defer conn.Close()
				upgrades.Add(1)
				if err := conn.SetReadDeadline(time.Now().Add(4 * time.Second)); err != nil {
					t.Error(err)
					return
				}
				if readWebTTYMessage(t, conn).GetOpen() == nil {
					t.Error("missing WebTTY Open")
					return
				}
				writeWebTTYMessage(t, conn, &pb.Message{Payload: &pb.Message_Ack{Ack: &pb.Ack{}}})
				writeWebTTYMessage(t, conn, &pb.Message{Payload: &pb.Message_Close{Close: &pb.Close{ReturnCode: 7}}})
			}))
			if secure {
				server.StartTLS()
			} else {
				server.Start()
			}
			defer server.Close()
			cfg := &SessionConfig{URL: testWebTTYURL(server.URL), AuthToken: &token}
			if secure {
				roots := x509.NewCertPool()
				if mode != "untrusted-wss" {
					roots.AddCert(server.Certificate())
				}
				cfg.TLSConfig = &tls.Config{RootCAs: roots}
			}
			if proxied {
				scheme, key, port := "ws", "HTTP_PROXY", "80"
				if secure {
					scheme, key, port = "wss", "HTTPS_PROXY", "443"
				}
				cfg.URL = scheme + "://fixture.invalid/"
				if secure {
					cfg.TLSConfig.ServerName = "example.com"
				}
				// The proxy only ever forwards to this test's loopback server.
				proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					connects.Add(1)
					if r.Method != "CONNECT" || r.Host != "fixture.invalid:"+port || r.Header.Get("Authorization") != "" || r.Header.Get("Proxy-Authorization") != "Basic dTpw" {
						t.Error("unexpected proxy request or credentials")
						http.Error(w, "bad proxy request", 400)
						return
					}
					upstream, err := (&net.Dialer{}).DialContext(ctx, "tcp", server.Listener.Addr().String())
					if err != nil {
						t.Error(err)
						return
					}
					defer upstream.Close()
					downstream, _, err := w.(http.Hijacker).Hijack()
					if err != nil {
						t.Error(err)
						return
					}
					defer downstream.Close()
					deadline, _ := ctx.Deadline()
					if err := downstream.SetDeadline(deadline); err != nil {
						t.Error(err)
						return
					}
					if err := upstream.SetDeadline(deadline); err != nil {
						t.Error(err)
						return
					}
					if _, err := io.WriteString(downstream, "HTTP/1.1 200 OK\r\n\r\n"); err != nil {
						t.Error(err)
						return
					}
					done := make(chan struct{})
					go func() { defer close(done); _, _ = io.Copy(upstream, downstream); _ = upstream.Close() }()
					_, _ = io.Copy(downstream, upstream)
					_ = downstream.Close()
					<-done
				}))
				defer proxy.Close()
				t.Setenv(key, strings.Replace(proxy.URL, "://", "://u:p@", 1))
			}
			if mode == "custom-wss" {
				cfg.URL = "wss://custom.invalid/"
				t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
				cfg.DialTLSContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
					if addr != "custom.invalid:443" {
						return nil, fmt.Errorf("custom dialer got %q", addr)
					}
					d := tls.Dialer{Config: cfg.TLSConfig}
					return d.DialContext(ctx, network, server.Listener.Addr().String())
				}
			}
			initialName := ""
			if secure {
				initialName = cfg.TLSConfig.ServerName
			}
			session, err := OpenClientSession(ctx, cfg)
			if mode == "untrusted-wss" {
				var trustErr x509.UnknownAuthorityError
				if !errors.As(err, &trustErr) || upgrades.Load() != 0 {
					t.Fatalf("expected certificate rejection before upgrade, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			if code, err := session.Wait(); err != nil || code != 7 {
				t.Fatalf("Wait = %d, %v", code, err)
			}
			want := int32(0)
			if proxied {
				want = 1
			}
			if connects.Load() != want || upgrades.Load() != 1 {
				t.Fatalf("CONNECT=%d Upgrade=%d", connects.Load(), upgrades.Load())
			}
			if secure && cfg.TLSConfig.ServerName != initialName {
				t.Error("mutated caller TLS configuration")
			}
		})
	}
}

func TestWebSocketCancelUpgrade(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	exited := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(exited)
		cancel()
		select {
		case <-r.Context().Done():
		case <-time.After(3 * time.Second):
			t.Error("cancelled request remained open")
		}
	}))
	defer server.Close()
	_, err := OpenClientSession(ctx, &SessionConfig{URL: testWebTTYURL(server.URL)})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("upgrade returned %v", err)
	}
	select {
	case <-exited:
	case <-time.After(2 * time.Second):
		t.Fatal("upgrade connection still open")
	}
}
