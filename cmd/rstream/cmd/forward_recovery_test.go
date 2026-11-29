// See LICENSE file in the project root for license information.

package cmd

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rstreamlabs/rstream-go"
	"github.com/rstreamlabs/rstream-go/cmd/rstream/internal/testengine"
	"github.com/rstreamlabs/rstream-go/fileserver"
)

type recoveryUI struct {
	*forwardLifecycleTestUI
	online chan struct{}
}

func (ui *recoveryUI) SetStatus(s forwardStatus) {
	if s.Status != nil && *s.Status == "online" {
		close(ui.online)
	}
}

type recoveryDialer struct {
	failure  error
	attempts atomic.Int32
	opened   chan struct{}
	closed   chan error
}

func (d *recoveryDialer) Dial(ctx context.Context, _ string, _ *tls.Config) (net.Conn, error) {
	if d.attempts.Add(1) == 1 {
		return nil, d.failure
	}
	c, s := net.Pipe()
	go func() { defer s.Close(); d.closed <- testengine.ServeTunnel(s, d.opened) }()
	return c, nil
}

func TestForwardTransportRecovery(t *testing.T) {
	deadline := errors.Join(errors.New("QUIC transport unavailable"), fmt.Errorf("TLS setup: %w", context.DeadlineExceeded))
	rejection := errors.Join(deadline, &rstream.EngineError{Code: rstream.EngineErrorCodeUnauthorized})
	for _, tc := range []struct {
		name                  string
		failure               error
		retry, files, recover bool
	}{
		{"forward", deadline, true, false, true},
		{"files", deadline, true, true, true},
		{"child canceled", context.Canceled, true, false, true},
		{"retry disabled", deadline, false, false, false},
		{"Engine rejection", rejection, true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			dialer := &recoveryDialer{failure: tc.failure, opened: make(chan struct{}), closed: make(chan error, 1)}
			client, err := rstream.NewClient(rstream.ClientOptions{Engine: "engine.example:443", Token: "test", Transport: dialer})
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			delay := time.Millisecond
			ui := &recoveryUI{forwardLifecycleTestUI: newForwardLifecycleTestUI(), online: make(chan struct{})}
			s := &forwardCtx{UI: ui, Client: client, Props: &rstream.TunnelProperties{Type: rstream.TunnelTypePtr(rstream.TunnelTypeBytestream)}, Host: "localhost", Port: "8080", AutoReconnect: &tc.retry, ReconnectTimeout: &delay, OutputFormat: forwardOutputFormatXTerm, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
			if tc.files {
				root := t.TempDir()
				service, err := fileserver.New(fileserver.Config{Root: root})
				if err != nil {
					t.Fatal(err)
				}
				defer service.Close()
				s.LocalHTTP = &localHTTPService{Server: service, Root: root}
			}
			done := make(chan error, 1)
			go func() { done <- s.run(ctx) }()
			if !tc.recover {
				if err := <-done; !errors.Is(err, tc.failure) || dialer.attempts.Load() != 1 {
					t.Fatalf("attempts=%d, error=%v", dialer.attempts.Load(), err)
				}
				return
			}
			select {
			case <-ui.online:
			case err := <-done:
				t.Fatalf("runner exited before opening tunnel: %v", err)
			case <-ctx.Done():
				t.Fatal("tunnel never opened")
			}
			cancel()
			<-done
			if err := <-dialer.closed; err != nil {
				t.Fatal(err)
			}
			if dialer.attempts.Load() != 2 {
				t.Fatalf("dials = %d, want 2", dialer.attempts.Load())
			}
		})
	}
}
