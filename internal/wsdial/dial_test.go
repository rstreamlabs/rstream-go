// See LICENSE file in the project root for license information.

package wsdial

import (
	"context"
	"errors"
	"net"
	"testing"
)

func TestWebSocketEnvironment(t *testing.T) {
	for _, key := range []string{"REQUEST_METHOD", "http_proxy", "https_proxy", "no_proxy", "all_proxy", "NO_PROXY"} {
		t.Setenv(key, "")
	}
	const plain = "http://127.0.0.1:8080"
	const secure = "socks5h://127.0.0.1:1080"
	t.Setenv("HTTP_PROXY", plain)
	t.Setenv("HTTPS_PROXY", secure)
	t.Setenv("ALL_PROXY", "http://127.0.0.1:8000")
	h, s, err := Environment("direct.invalid:80", false)
	if err != nil || h == nil || *h != plain || s != nil {
		t.Fatalf("unexpected ws policy: %v, %v, %v", h, s, err)
	}
	h, s, err = Environment("direct.invalid:443", true)
	if err != nil || h != nil || s == nil || *s != secure {
		t.Fatalf("unexpected wss policy: %v, %v, %v", h, s, err)
	}
	t.Setenv("NO_PROXY", "direct.invalid")
	for _, tls := range []bool{false, true} {
		if h, s, err = Environment("direct.invalid:8443", tls); err != nil || h != nil || s != nil {
			t.Fatal("direct NO_PROXY was ignored")
		}
	}
	t.Setenv("HTTPS_PROXY", "")
	if h, s, err = Environment("other.invalid:443", true); err != nil || h != nil || s != nil {
		t.Fatal("direct WSS inherited ALL_PROXY")
	}
	t.Setenv("HTTPS_PROXY", "unknown://127.0.0.1:8080")
	if _, _, err = Environment("other.invalid:443", true); err == nil {
		t.Fatal("unsupported proxy accepted")
	}
}

func TestTransportDialFailure(t *testing.T) {
	if _, _, err := Dial(t.Context(), "ws://logical.invalid", nil, nil, 0, 0); err == nil {
		t.Fatal("missing transport was accepted")
	}
	sentinel := errors.New("transport stopped")
	for _, url := range []string{"ws://logical.invalid:81", "wss://logical.invalid:81"} {
		calls := 0
		_, _, err := Dial(t.Context(), url, nil, func(ctx context.Context, network, addr string) (net.Conn, error) {
			calls++
			if addr != "logical.invalid:81" || network != "tcp" {
				t.Fatalf("unexpected target %s %s", network, addr)
			}
			return nil, sentinel
		}, 0, 0)
		if !errors.Is(err, sentinel) || calls != 1 {
			t.Fatalf("calls=%d, err=%v", calls, err)
		}
	}
}
