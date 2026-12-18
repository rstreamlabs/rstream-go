// See LICENSE file in the project root for license information.

package rstream

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestWatchInventoryDuringMaintenance(t *testing.T) {
	for _, mode := range []string{"sse", "websocket"} {
		t.Run(mode, func(t *testing.T) {
			var handshakes, requests atomic.Int32
			server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				seq := requests.Add(1)
				frame := fmt.Sprintf(`{"type":"state.initial","object":{"clients":[],"tunnels":[{"id":"%d"}]}}`, seq)
				if mode == "websocket" {
					ws, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
					if err != nil {
						t.Error(err)
						return
					}
					defer ws.Close()
					if err := ws.WriteMessage(websocket.TextMessage, []byte(frame)); err != nil {
						t.Error(err)
					}
					return
				}
				w.Header().Set("Content-Type", "text/event-stream")
				w.Header().Set("Connection", "close")
				if _, err := fmt.Fprintf(w, "data: %s\n\n", frame); err != nil {
					t.Error(err)
				}
				w.(http.Flusher).Flush()
			}))
			server.Config.ErrorLog = log.New(io.Discard, "", 0)
			server.TLS = &tls.Config{GetConfigForClient: func(*tls.ClientHelloInfo) (*tls.Config, error) {
				if count := handshakes.Add(1); count == 2 || count == 3 {
					return nil, errors.New("maintenance")
				}
				return nil, nil
			}}
			server.StartTLS()
			defer server.Close()
			pool := x509.NewCertPool()
			pool.AddCert(server.Certificate())
			engine, token := testAPIEngine(server), "token"
			client := &Client{EngineURL: &engine, Token: &token, TLSClientConfig: &tls.Config{RootCAs: pool}}
			defer client.Close()
			ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
			defer cancel()
			var states []string
			stop := errors.New("finished")
			err := client.WatchInventory(ctx, WatchInventoryOptions{Transport: mode}, func(s InventorySnapshot) error {
				if len(s.Tunnels) != 1 || s.Tunnels[0].ID == nil {
					return fmt.Errorf("expected a single identified tunnel, got %v", s.Tunnels)
				}
				states = append(states, fmt.Sprintf("%s:%t", *s.Tunnels[0].ID, s.Stale))
				if len(states) == 3 {
					return stop
				}
				return nil
			})
			if !errors.Is(err, stop) || fmt.Sprint(states) != "[1:false 1:true 2:false]" || requests.Load() != 2 || handshakes.Load() != 4 {
				t.Fatalf("watch %v, states %v, %d requests, %d handshakes", err, states, requests.Load(), handshakes.Load())
			}
		})
	}
}

func TestWatchInventoryTLSFailures(t *testing.T) {
	for _, reason := range []string{"initial", "certificate", "permission"} {
		t.Run(reason, func(t *testing.T) {
			var handshakes, requests atomic.Int32
			server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if requests.Add(1) > 1 {
					http.Error(w, "forbidden", http.StatusForbidden)
					return
				}
				w.Header().Set("Content-Type", "text/event-stream")
				w.Header().Set("Connection", "close")
				if _, err := io.WriteString(w, "data: {\"type\":\"state.initial\",\"object\":{\"tunnels\":[],\"clients\":[]}}\n\n"); err != nil {
					t.Error(err)
				}
			}))
			server.Config.ErrorLog = log.New(io.Discard, "", 0)
			server.TLS = &tls.Config{GetConfigForClient: func(*tls.ClientHelloInfo) (*tls.Config, error) {
				if handshakes.Add(1) == 1 && reason == "initial" {
					return nil, errors.New("route unavailable")
				}
				return nil, nil
			}}
			server.StartTLS()
			defer server.Close()
			pool := x509.NewCertPool()
			pool.AddCert(server.Certificate())
			engine, token := testAPIEngine(server), "token"
			certErr := errors.New("rejected renewed certificate")
			tlsConfig := &tls.Config{RootCAs: pool, VerifyConnection: func(tls.ConnectionState) error {
				if handshakes.Load() > 1 && reason == "certificate" {
					return certErr
				}
				return nil
			}}
			client := &Client{EngineURL: &engine, Token: &token, TLSClientConfig: tlsConfig}
			defer client.Close()
			ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
			defer cancel()
			var stale []bool
			err := client.WatchInventory(ctx, WatchInventoryOptions{}, func(s InventorySnapshot) error {
				stale = append(stale, s.Stale)
				return nil
			})
			if reason == "initial" {
				if err == nil || ctx.Err() != nil || handshakes.Load() != 1 || requests.Load() != 0 || len(stale) != 0 {
					t.Fatalf("first handshake: %v, %d attempts, %v", err, handshakes.Load(), stale)
				}
				return
			}
			if handshakes.Load() != 2 || fmt.Sprint(stale) != "[false true]" {
				t.Fatalf("got %d attempts, %v, %v", handshakes.Load(), stale, err)
			}
			if reason == "certificate" && (!errors.Is(err, certErr) || requests.Load() != 1) {
				t.Fatalf("unexpected certificate handling: %v", err)
			}
			var status *APIError
			if reason == "permission" && (!errors.As(err, &status) || status.StatusCode != http.StatusForbidden || requests.Load() != 2) {
				t.Fatalf("unexpected denial handling: %v", err)
			}
		})
	}
}
