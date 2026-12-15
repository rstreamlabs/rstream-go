// See LICENSE file in the project root for license information.

package rstream

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestWatchInventoryRebuildsAfterDisconnect(t *testing.T) {
	for _, transport := range []string{"sse", "websocket"} {
		t.Run(transport, func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer token" || !strings.Contains(r.URL.Query().Get("params"), "online") {
					http.Error(w, "bad token or filter", http.StatusForbidden)
					return
				}
				number := requests.Add(1)
				var send func(string) error
				if transport == "websocket" {
					upgrader := websocket.Upgrader{}
					ws, err := upgrader.Upgrade(w, r, nil)
					if err != nil {
						return
					}
					defer ws.Close()
					send = func(payload string) error { return ws.WriteMessage(websocket.TextMessage, []byte(payload)) }
				} else {
					w.Header().Set("Content-Type", "text/event-stream")
					send = func(payload string) error {
						_, err := fmt.Fprintf(w, "data: %s\n\n", payload)
						w.(http.Flusher).Flush()
						return err
					}
				}
				if number == 1 {
					for _, frame := range []string{
						`{"type":"state.initial","object":{"clients":[{"id":"other"}],"tunnels":[{"id":"a","labels":{"site":"one"}}]}}`,
						`{"type":"client.updated","object":{"id":"other"}}`,
						`{"type":"tunnel.created","object":{"id":"b"}}`,
						`{"type":"tunnel.updated","object":{"id":"a","name":"new"}}`,
						`{"type":"tunnel.deleted","object":{"id":"a"}}`,
					} {
						if err := send(frame); err != nil {
							return
						}
					}
					if transport == "sse" {
						_, _ = io.WriteString(w, `data: {"type":"tunnel.deleted","object":{"id":"b"}}`)
					}
					return
				}
				_ = send(`{"type":"state.initial","object":{"clients":[],"tunnels":[{"name":"same"},{"name":"same"}]}}`)
			}))
			defer server.Close()
			client := testAPIClient(server, "token")
			defer client.Close()
			var views []InventorySnapshot
			stop := errors.New("stop")
			ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
			defer cancel()
			err := client.WatchInventory(ctx, WatchInventoryOptions{Transport: transport, Tunnels: &ListTunnelsFilters{Status: StringPtr("online")}}, func(s InventorySnapshot) error {
				views = append(views, s)
				if len(views) == 1 {
					s.Tunnels[0].Labels["site"] = "edited"
					*s.Tunnels[0].ID = "edited"
				}
				if len(views) == 6 {
					return stop
				}
				return nil
			})
			if !errors.Is(err, stop) || requests.Load() != 2 || len(views) != 6 {
				t.Fatalf("err=%v requests=%d snapshots=%d", err, requests.Load(), len(views))
			}
			if len(views[1].Clients) != 0 || len(views[1].Tunnels) != 2 || *views[1].Tunnels[0].ID != "a" || views[1].Tunnels[0].Labels["site"] != "one" {
				t.Fatalf("snapshot mutation leaked: %#v", views[1])
			}
			if *views[2].Tunnels[0].Name != "new" || len(views[3].Tunnels) != 1 || *views[3].Tunnels[0].ID != "b" || !views[4].Stale || len(views[4].Tunnels) != 1 {
				t.Fatal("inventory changes or stale snapshot out of order")
			}
			if views[5].Stale || len(views[5].Tunnels) != 2 || views[5].Tunnels[0].ID != nil {
				t.Fatalf("fresh projected rows %#v", views[5])
			}
		})
	}
}

func TestInventoryChangeClientsAndMalformedRows(t *testing.T) {
	for _, test := range []struct {
		kind, object string
		invalid      bool
	}{
		{"state.initial", `{"clients":[{},{}],"tunnels":[]}`, false},
		{"state.initial", `{"clients":null,"tunnels":[]}`, true},
		{"state.initial", `{"clients":[null],"tunnels":[]}`, true},
		{"client.created", `{"id":"client","labels":{"role":"agent"}}`, false},
		{"client.updated", `{"id":null}`, true},
		{"tunnel.deleted", `{}`, true},
	} {
		change, err := (Event{Type: test.kind, Object: json.RawMessage(test.object)}).InventoryChange()
		if (err != nil) != test.invalid {
			t.Fatalf("%s %s: %v", test.kind, test.object, err)
		}
		if change != nil && change.Initial != nil && len(change.Initial.Clients) != 2 {
			t.Fatal("projected clients dropped")
		}
	}
}

func TestWatchInventoryRejectsPolicyAndCancelsIdleReads(t *testing.T) {
	for _, transport := range []string{"sse", "websocket"} {
		t.Run(transport, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				http.Error(w, "forbidden", http.StatusForbidden)
			}))
			defer server.Close()
			client := testAPIClient(server, "token")
			defer client.Close()
			var status *APIError
			err := client.WatchInventory(t.Context(), WatchInventoryOptions{Transport: transport}, func(InventorySnapshot) error { return nil })
			if !errors.As(err, &status) || status.StatusCode != http.StatusForbidden || calls.Load() != 1 {
				t.Fatalf("err=%v calls=%d", err, calls.Load())
			}
		})
	}
	entered := make(chan struct{})
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.(http.Flusher).Flush()
		close(entered)
		<-r.Context().Done()
	}))
	defer server.Close()
	client := testAPIClient(server, "token")
	done := make(chan error, 1)
	go func() {
		done <- client.WatchInventory(t.Context(), WatchInventoryOptions{}, func(InventorySnapshot) error { return nil })
	}()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("watch did not open")
	}
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("close returned %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("client left an idle reader running")
	}
}

func TestInventoryProjectionDoesNotSerializeHiddenFields(t *testing.T) {
	raw := json.RawMessage(`{"clients":[{"region":"one"}],"tunnels":[{"region":"two"}]}`)
	change, err := (Event{Type: "state.initial", Object: raw}).InventoryChange()
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []any{change.Initial.Clients[0], change.Initial.Tunnels[0]} {
		data, err := json.Marshal(row)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), `"id"`) || strings.Contains(string(data), `"status"`) || !strings.Contains(string(data), `"region"`) {
			t.Fatalf("projected data = %s", data)
		}
	}
}
