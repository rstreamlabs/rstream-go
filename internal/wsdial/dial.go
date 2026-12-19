// See LICENSE file in the project root for license information.

// Package wsdial upgrades a stream opened by the destination's transport.
package wsdial

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"

	"github.com/gorilla/websocket"
	"golang.org/x/net/http/httpproxy"
)

// Connect returns the final stream, including any proxy negotiation and TLS.
// A logical stream must receive its original authority, never a proxy address.
type Connect func(context.Context, string, string) (net.Conn, error)

// Dial gives Gorilla only the upgrade and framing. Cancellation also interrupts
// a blocked upgrade, but must not close a successfully handed-off connection.
func Dial(ctx context.Context, rawURL string, header http.Header, connect Connect, readSize, writeSize int) (*websocket.Conn, *http.Response, error) {
	if connect == nil {
		return nil, nil, fmt.Errorf("missing WebSocket transport")
	}
	var stop func() bool
	done := make(chan struct{})
	open := func(ctx context.Context, network, addr string) (net.Conn, error) {
		conn, err := connect(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		stop = context.AfterFunc(ctx, func() {
			_ = conn.Close()
			close(done)
		})
		return conn, nil
	}
	d := websocket.Dialer{NetDialContext: open, NetDialTLSContext: open, ReadBufferSize: readSize, WriteBufferSize: writeSize}
	conn, resp, err := d.DialContext(ctx, rawURL, header)
	if stop != nil && !stop() {
		<-done
		return nil, resp, context.Cause(ctx)
	}
	return conn, resp, err
}

// Environment selects a network proxy for a direct WebSocket authority.
// ALL_PROXY is an Engine-specific opt-in, outside this HTTP(S) policy.
func Environment(addr string, secure bool) (httpProxy, socksProxy *string, err error) {
	scheme := "http"
	if secure {
		scheme = "https"
	}
	u, err := httpproxy.FromEnvironment().ProxyFunc()(&url.URL{Scheme: scheme, Host: addr})
	if err != nil || u == nil {
		return nil, nil, err
	}
	raw := u.String()
	switch u.Scheme {
	case "http", "https":
		return &raw, nil, nil
	case "socks5", "socks5h":
		return nil, &raw, nil
	default:
		return nil, nil, fmt.Errorf("unsupported WebSocket proxy scheme %q", u.Scheme)
	}
}
