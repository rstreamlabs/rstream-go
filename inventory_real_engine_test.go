//go:build integration

// See LICENSE file in the project root for license information.

package rstream

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"os"
	"testing"
	"time"
	"uuid"
)

func TestRealEngineWatchInventoryLifecycle(t *testing.T) {
	engine := requiredRealEngineEnvironment(t, "RSTREAM_GO_E2E_ENGINE")
	token := requiredRealEngineEnvironment(t, "RSTREAM_GO_E2E_TOKEN")
	for _, transport := range []string{"sse", "websocket"} {
		t.Run(transport, func(t *testing.T) {
			client := newRealEngineControlClient(t, engine, token, false)
			defer client.Close()
			if path := os.Getenv("RSTREAM_GO_E2E_TLS_CA_FILE"); path != "" {
				pem, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				roots := x509.NewCertPool()
				if !roots.AppendCertsFromPEM(pem) {
					t.Fatal("invalid fixture CA")
				}
				client.TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
			}
			ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
			defer cancel()
			ctrl, err := client.Connect(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer ctrl.Close()
			name := "go-watch-" + uuid.New().String()[:12]
			filter := &ListTunnelsFilters{Name: &name, Status: StringPtr("online")}
			snapshots := make(chan InventorySnapshot)
			done := make(chan error, 1)
			go func() {
				done <- client.WatchInventory(ctx, WatchInventoryOptions{Tunnels: filter, Transport: transport}, func(s InventorySnapshot) error {
					select {
					case snapshots <- s:
						return nil
					case <-ctx.Done():
						return ctx.Err()
					}
				})
			}()
			defer func() {
				cancel()
				if err := <-done; err != nil && !errors.Is(err, context.Canceled) {
					t.Errorf("watch: %v", err)
				}
			}()
			next := func() InventorySnapshot {
				t.Helper()
				select {
				case s := <-snapshots:
					return s
				case err := <-done:
					done <- err
					t.Fatalf("watch closed: %v", err)
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				}
				return InventorySnapshot{}
			}
			if len(next().Tunnels) != 0 {
				t.Fatal("unexpected initial tunnel")
			}
			created, err := ctrl.CreateTunnel(ctx, TunnelProperties{Name: &name, Type: TunnelTypePtr(TunnelTypeBytestream), Publish: BoolPtr(false)})
			if err != nil {
				t.Fatal(err)
			}
			tunnel := created.(BytestreamTunnel)
			defer tunnel.Close()
			view := next()
			list, err := client.ListTunnels(ctx, &ListTunnelsParams{Filters: filter})
			if err != nil {
				t.Fatal(err)
			}
			if len(*list) != 1 || len(view.Tunnels) != 1 || (*list)[0].ID == nil || view.Tunnels[0].ID == nil || *(*list)[0].ID != *view.Tunnels[0].ID {
				t.Fatalf("watch/list mismatch: %#v %#v", view, list)
			}
			if err := tunnel.Close(); err != nil {
				t.Fatal(err)
			}
			if len(next().Tunnels) != 0 {
				t.Fatal("closed tunnel remained in inventory")
			}
		})
	}
}
