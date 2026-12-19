// See LICENSE file in the project root for license information.

//go:build !rstream_fips

package rstream

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestWatchWSProxyPolicy(t *testing.T) {
	for _, mode := range []string{"https-only", "explicit", "explicit-no-proxy", "disabled", "exclude-engine", "exclude-alias", "all-enabled", "all-unset", "socks5"} {
		t.Run(mode, func(t *testing.T) {
			for _, key := range []string{"http_proxy", "https_proxy", "no_proxy", "all_proxy", "HTTP_PROXY", "NO_PROXY", "ALL_PROXY"} {
				t.Setenv(key, "")
			}
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if req.TLS.ServerName != "example.com" || req.Header.Get("Authorization") != "Bearer fixture" || req.Header.Get("Proxy-Authorization") != "" {
					t.Error("unexpected identity or credentials")
				}
				c, err := (&websocket.Upgrader{}).Upgrade(w, req, nil)
				if err != nil {
					t.Error(err)
					return
				}
				defer c.Close()
				if err := c.WriteJSON(Event{Type: "fixture"}); err != nil {
					t.Error(err)
				}
			}))
			defer server.Close()
			_, port, err := net.SplitHostPort(server.Listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			// Force target resolution via the local DNS fixture, preserving the
			// original authority for NO_PROXY and certificate verification.
			tr := &Transport{DNSOverride: StringPtr(startDNSResolutionTestServer(t, dnsAnswerAllA("127.0.0.1"))), ForceIPv4: BoolPtr(true)}
			roots := x509.NewCertPool()
			roots.AddCert(server.Certificate())
			client := &Client{EngineURL: StringPtr("example.com:" + port), Token: StringPtr("fixture"), Transport: tr, TLSClientConfig: &tls.Config{RootCAs: roots}}
			defer client.Close()
			var count atomic.Int32
			forward := forwardHTTPConnect(t)
			proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				count.Add(1)
				if req.Method != "CONNECT" || req.Host != server.Listener.Addr().String() || req.Header.Get("Authorization") != "" || req.Header.Get("Proxy-Authorization") != "" || req.Header.Get("X-Private") != "" {
					t.Error("unexpected proxy destination or credentials")
					http.Error(w, "bad request", 400)
					return
				}
				forward(w, req)
			}))
			defer proxy.Close()
			t.Setenv("HTTPS_PROXY", proxy.URL)
			want := int32(1)
			switch mode {
			case "https-only":
				tr.ProxyUsername, tr.ProxyPassword = StringPtr("fixture"), StringPtr("private")
				tr.ProxyHTTPHeaders = map[string]string{"X-Private": "fixture"}
			case "explicit", "explicit-no-proxy":
				tr.ProxyHTTP = &proxy.URL
				t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
				if mode == "explicit-no-proxy" {
					t.Setenv("NO_PROXY", "example.com")
				}
			case "disabled":
				tr.ProxyFromEnvironment = BoolPtr(false)
				want = 0
			case "exclude-engine":
				t.Setenv("NO_PROXY", "example.com")
				want = 0
			case "exclude-alias":
				t.Setenv("NO_PROXY", "alias.invalid")
			case "all-enabled", "all-unset":
				t.Setenv("HTTPS_PROXY", "")
				t.Setenv("ALL_PROXY", proxy.URL)
				if mode == "all-enabled" {
					tr.ProxyFromEnvironment = BoolPtr(true)
				} else {
					want = 0
				}
			case "socks5":
				socks := newForwardingSOCKS5Proxy(t)
				defer socks.close()
				tr.ProxySOCKS5 = StringPtr("socks5://" + socks.addr)
				want = 0
			}
			stop := errors.New("received event")
			err = client.WatchWS(ctx, nil, func(event Event) error {
				if event.Type != "fixture" {
					t.Errorf("unexpected event %q", event.Type)
				}
				return stop
			})
			if !errors.Is(err, stop) || count.Load() != want {
				t.Fatalf("WatchWS = %v, CONNECT count = %d, want %d", err, count.Load(), want)
			}
		})
	}
}
