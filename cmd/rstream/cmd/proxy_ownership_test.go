// See LICENSE file in the project root for license information.

//go:build !rstream_fips

package cmd

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	r "github.com/rstreamlabs/rstream-go"
	"github.com/rstreamlabs/rstream-go/controlplane"
	"github.com/rstreamlabs/rstream-go/pb"
	"github.com/rstreamlabs/rstream-go/webtty"
	"google.golang.org/protobuf/proto"
)

// Each case needs a fresh http.ProxyFromEnvironment cache.
func TestProxyOwnership(t *testing.T) {
	for _, name := range []string{"WebTTY", "BypassAlias", "NoOuterProxy", "DirectWS", "DirectWSS", "ProxyWS", "ProxyWSS", "SocksWSS", "Control", "Inventory", "WatchExplicit", "WatchEnv"} {
		t.Run(name, func(t *testing.T) {
			if os.Getenv("RSTREAM_TEST_PROXY_CASE") == name {
				checkProxyOwnership(t, name)
				return
			}
			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(t.Context(), exe, "-test.run=^TestProxyOwnership$/^"+name+"$", "-test.timeout=12s")
			cmd.Env = append(os.Environ(), "RSTREAM_TEST_PROXY_CASE="+name)
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v\n%s", err, output)
			}
		})
	}
}

func checkProxyOwnership(t *testing.T, name string) {
	for _, key := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY", "http_proxy", "https_proxy", "all_proxy", "no_proxy", "REQUEST_METHOD"} {
		t.Setenv(key, "")
	}
	// Neither the synthetic Engine nor the alias is a DNS destination here.
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(context.Context, string, string) (net.Conn, error) {
		return nil, fmt.Errorf("unexpected DNS lookup")
	}}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	// Use the standard httptest certificate, trusted only by this fixture.
	cert := httptest.NewTLSServer(http.NotFoundHandler())
	defer cert.Close()
	roots := x509.NewCertPool()
	roots.AddCert(cert.Certificate())
	tlsConfig := &tls.Config{RootCAs: roots, ServerName: "example.com"}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	proxy := "http://" + ln.Addr().String()
	if name != "NoOuterProxy" && name != "WatchExplicit" {
		t.Setenv("HTTP_PROXY", proxy)
		t.Setenv("HTTPS_PROXY", proxy)
	}
	if name == "SocksWSS" {
		t.Setenv("HTTPS_PROXY", "socks5://"+ln.Addr().String())
	}
	if name == "BypassAlias" {
		t.Setenv("NO_PROXY", "alias.invalid")
	}
	const engine = "engine.invalid:443"
	direct := strings.HasPrefix(name, "Direct")
	stream := name == "WebTTY" || name == "BypassAlias" || name == "NoOuterProxy"
	jsonAPI := name == "Inventory" || name == "Control"
	observation := make(chan string, 1)
	go func() {
		c, e := ln.Accept()
		if e != nil {
			observation <- e.Error()
			return
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(4 * time.Second))
		trace := ""
		if name == "SocksWSS" {
			if err := acceptWebSocketSOCKS(c); err != nil {
				observation <- err.Error()
				return
			}
			trace = "SOCKS5 " + engine + " | "
		} else if !direct {
			req, e := http.ReadRequest(bufio.NewReader(c))
			if e != nil {
				observation <- "outer: " + e.Error()
				return
			}
			trace = req.Method + " " + req.Host + " | "
			if req.Method != "CONNECT" || req.Host != engine {
				io.WriteString(c, "HTTP/1.1 400 Bad Request\r\nContent-Length: 0\r\n\r\n")
				observation <- trace
				return
			}
			io.WriteString(c, "HTTP/1.1 200 OK\r\n\r\n")
		}
		if name != "DirectWS" && name != "ProxyWS" {
			s := tls.Server(c, &tls.Config{Certificates: cert.TLS.Certificates, NextProtos: []string{"rstrm/1", "http/1.1"}})
			if e := s.HandshakeContext(ctx); e != nil {
				observation <- trace + e.Error()
				return
			}
			c = s
		}
		br := bufio.NewReader(c)
		if stream {
			var n uint32
			if binary.Read(br, binary.BigEndian, &n) != nil || n > 65536 {
				observation <- trace + "invalid frame"
				return
			}
			data := make([]byte, n)
			_, e := io.ReadFull(br, data)
			var msg pb.Message
			if e != nil || proto.Unmarshal(data, &msg) != nil || msg.GetStreamReq() == nil {
				observation <- trace + "missing StreamReq"
				return
			}
			trace += "tunnel=" + msg.GetStreamReq().GetTunnelIdName() + " | "
		}
		req, e := http.ReadRequest(br)
		if e != nil {
			observation <- trace + e.Error()
			return
		}
		target := req.URL.Path
		if req.Method == "CONNECT" {
			target = req.Host
		}
		trace += req.Method + " " + target
		if jsonAPI {
			body := "[]"
			if name == "Control" {
				body = "{}"
			}
			io.WriteString(c, "HTTP/1.1 200 OK\r\nContent-Length: 2\r\nConnection: close\r\n\r\n"+body)
		} else {
			if req.Header.Get("Upgrade") == "websocket" {
				trace += " Upgrade"
			}
			io.WriteString(c, "HTTP/1.1 400 Bad Request\r\nContent-Length: 0\r\n\r\n")
		}
		observation <- trace
	}()
	client := &r.Client{EngineURL: r.StringPtr(engine), Token: r.StringPtr("fixture"), TLSClientConfig: tlsConfig, Transport: &r.Transport{ProxyHTTP: &proxy}}
	defer client.Close()
	if name == "WebTTY" || name == "BypassAlias" {
		client.Transport = &r.Transport{ProxyFromEnvironment: r.BoolPtr(true)}
	}
	want := "CONNECT " + engine + " | "
	switch {
	case name == "Control":
		// Only in this subprocess, trust the test certificate on the cloned default transport.
		tr := http.DefaultTransport.(*http.Transport).Clone()
		tr.TLSClientConfig = tlsConfig.Clone()
		http.DefaultTransport = tr
		cp := controlplane.NewClient("https://"+engine, "fixture")
		defer cp.CloseIdleConnections()
		_, err = cp.Whoami(ctx)
		want += "GET /api/whoami"
	case name == "Inventory":
		_, err = client.ListTunnels(ctx, nil)
		want += "GET /api/tunnels"
	case strings.HasPrefix(name, "Watch"):
		err = client.WatchWS(ctx, nil, func(r.Event) error { return nil })
		want += "GET /api/websocket Upgrade"
	default:
		cfg := &webtty.SessionConfig{URL: "rstrm://alias.invalid/", DialContext: newWebTTYClientDialContext(client)}
		if direct || strings.HasPrefix(name, "Proxy") || name == "SocksWSS" {
			if name == "SocksWSS" {
				want = "SOCKS5 " + engine + " | "
			}
			scheme := "ws"
			if strings.HasSuffix(name, "WSS") {
				scheme = "wss"
			}
			addr := engine
			if direct {
				addr = ln.Addr().String()
				want = ""
			}
			cfg.URL = fmt.Sprintf("%s://%s/", scheme, addr)
			cfg.TLSConfig = tlsConfig
			cfg.DialContext = func(context.Context, string, string) (net.Conn, error) {
				return nil, fmt.Errorf("direct URL used logical dialer")
			}
		} else {
			want += "tunnel=alias.invalid | "
		}
		_, err = webtty.OpenClientSession(ctx, cfg)
		want += "GET / Upgrade"
	}
	ln.Close()
	got := <-observation
	if got != want {
		t.Fatalf("want %q, got %q, client: %v", want, got, err)
	}
	if jsonAPI {
		if err != nil {
			t.Fatal(err)
		}
	} else if err == nil || !strings.Contains(err.Error(), "400") {
		t.Fatalf("expected deliberate HTTP 400 after GET, got %v", err)
	}
}

// Only accept an anonymous CONNECT carrying the unresolved fixture hostname.
func acceptWebSocketSOCKS(c net.Conn) error {
	for _, step := range []struct{ request, reply string }{
		{"\x05\x01\x00", "\x05\x00"},
		{"\x05\x01\x00\x03\x0eengine.invalid\x01\xbb", "\x05\x00\x00\x01\x7f\x00\x00\x01\x00\x00"},
	} {
		data := make([]byte, len(step.request))
		if _, err := io.ReadFull(c, data); err != nil {
			return err
		}
		if string(data) != step.request {
			return fmt.Errorf("unexpected SOCKS frame %x", data)
		}
		if _, err := io.WriteString(c, step.reply); err != nil {
			return err
		}
	}
	return nil
}
