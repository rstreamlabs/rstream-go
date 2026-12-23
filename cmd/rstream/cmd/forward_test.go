// See LICENSE file in the project root for license information.

package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rstreamlabs/rstream-go"
	"github.com/rstreamlabs/rstream-go/config"
	"github.com/rstreamlabs/rstream-go/controlplane"
	"github.com/rstreamlabs/rstream-go/fileserver"
	"github.com/spf13/cobra"
)

func TestForwardStatusTextAndConnectionOutput(t *testing.T) {
	var out bytes.Buffer
	details := &rstream.ServerDetails{
		Version:  rstream.StringPtr("2.3.4"),
		Channel:  rstream.StringPtr("preview"),
		Update:   rstream.StringPtr("available"),
		Plan:     rstream.StringPtr("pro"),
		Provider: rstream.StringPtr("aws"),
		Region:   rstream.StringPtr("eu-west-1"),
	}
	ctx := &forwardCtx{OutputFormat: forwardOutputFormatText, Out: &out, Logger: slog.Default()}
	status := newForwardStatus(details)
	status.Status = rstream.StringPtr("online")
	status.TunnelID = rstream.StringPtr("tun-1")
	status.Forwarding = rstream.StringPtr("https://demo.example.com")
	status.Forwarded = rstream.StringPtr("localhost:8080")
	ctx.setStatus(status)
	wantStatus := fmt.Sprintf("tunnel status\n"+
		"  version    : %s\n"+
		"  update     : available\n"+
		"  plan       : pro\n"+
		"  provider   : aws\n"+
		"  region     : eu-west-1\n"+
		"  status     : online\n"+
		"  tunnel ID  : tun-1\n"+
		"  forwarding : https://demo.example.com\n"+
		"  forwarded  : localhost:8080\n", formatVersion(rstream.Version, rstream.Channel))
	if got := out.String(); got != wantStatus {
		t.Fatalf("status output =\n%s\nwant:\n%s", got, wantStatus)
	}
	ip := net.IPv4(192, 0, 2, 10)
	ctx.addConn(forwardConnInfo{Active: true, Date: time.Date(2026, 5, 8, 1, 2, 3, 4*1e6, time.UTC), StreamID: rstream.StringPtr("stream-1"), SourceIP: &ip})
	ctx.closeConn(3)
	got := out.String()
	for _, want := range []string{"tunnel status", "online", "tun-1", "incoming connection", "192.0.2.10", "connection closed: idx=3"} {
		if !strings.Contains(got, want) {
			t.Fatalf("text output missing %q in:\n%s", want, got)
		}
	}
}

func TestForwardJSONAndNoneOutput(t *testing.T) {
	var out bytes.Buffer
	ctx := &forwardCtx{OutputFormat: forwardOutputFormatJSON, Out: &out, Logger: slog.Default()}
	status := newForwardStatus(&rstream.ServerDetails{Version: rstream.StringPtr("2.3.4")})
	status.Status = rstream.StringPtr("connected")
	ctx.setStatus(status)
	wantStatus := fmt.Sprintf("{\"version\":%q,\"status\":\"connected\"}\n", formatVersion(rstream.Version, rstream.Channel))
	if got := out.String(); got != wantStatus {
		t.Fatalf("JSON status output = %s, want %s", got, wantStatus)
	}
	out.Reset()
	status.Update = rstream.StringPtr("Please update!")
	ctx.setStatus(status)
	if !strings.Contains(out.String(), `"update":"Please update!"`) {
		t.Fatalf("missing plain update in JSON status %q", out.String())
	}
	ctx.addConn(forwardConnInfo{Active: false, Date: time.Unix(0, 0).UTC()})
	ctx.closeConn(2)
	got := out.String()
	for _, want := range []string{`"status":"connected"`, `"active":false`, `"event":"connection_closed"`, `"idx":2`} {
		if !strings.Contains(got, want) {
			t.Fatalf("json output missing %q in:\n%s", want, got)
		}
	}
	out.Reset()
	ctx.OutputFormat = forwardOutputFormatNone
	ctx.setStatus(status)
	ctx.addConn(forwardConnInfo{Active: true, Date: time.Now()})
	ctx.closeConn(1)
	if out.Len() != 0 {
		t.Fatalf("none output wrote %q", out.String())
	}
}

func TestFilesActivityOutputModes(t *testing.T) {
	activity := fileserver.Activity{
		Date: time.Date(2026, 9, 27, 10, 11, 12, 0, time.UTC), Backend: "webdav",
		Operation: "download", Method: "GET", Path: "/reports/result.csv",
		Status: 200, Bytes: 2048, Duration: 17 * time.Millisecond, Outcome: "success",
	}
	var out bytes.Buffer
	ctx := &forwardCtx{OutputFormat: forwardOutputFormatText, Out: &out, Logger: slog.Default()}
	ctx.addFileActivity(activity)
	for _, want := range []string{"file request", "backend=webdav", `path="/reports/result.csv"`, "status=200", "bytes=2048", "duration_ms=17"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("text activity missing %q in %q", want, out.String())
		}
	}

	out.Reset()
	ctx.OutputFormat = forwardOutputFormatJSON
	ctx.addFileActivity(activity)
	for _, want := range []string{`"event":"file_request"`, `"operation":"download"`, `"path":"/reports/result.csv"`, `"status":200`, `"duration_ms":17`} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("JSON activity missing %q in %q", want, out.String())
		}
	}

	out.Reset()
	ctx.OutputFormat = forwardOutputFormatNone
	ctx.addFileActivity(activity)
	if out.Len() != 0 {
		t.Fatalf("none output wrote %q", out.String())
	}
}

func TestFilesStatusTextShowsOnlyActionableFields(t *testing.T) {
	var out bytes.Buffer
	ctx := &forwardCtx{LocalHTTP: &localHTTPService{}, OutputFormat: forwardOutputFormatText, Out: &out, Logger: slog.Default()}
	status := newForwardStatus(&rstream.ServerDetails{
		Update: rstream.StringPtr("up to date"), Plan: rstream.StringPtr("pro"),
		Provider: rstream.StringPtr("aws"), Region: rstream.StringPtr("eu-west-3"),
	})
	status.Status = rstream.StringPtr("online")
	status.TunnelID = rstream.StringPtr("tun-1")
	status.Forwarding = rstream.StringPtr("https://files.example.com")
	status.Forwarded = rstream.StringPtr("/Users/developer/project")
	status.Files = &fileserver.Info{Backend: "webdav", Access: "password", Username: "developer"}
	ctx.setStatus(status)
	want := fmt.Sprintf("file server status\n"+
		"  version    : %s\n"+
		"  update     : up to date\n"+
		"  status     : online\n"+
		"  forwarding : https://files.example.com\n"+
		"  forwarded  : /Users/developer/project\n"+
		"  backend    : webdav\n"+
		"  access     : password\n"+
		"  username   : developer\n"+
		"  mode       : read-only\n", formatVersion(rstream.Version, rstream.Channel))
	if got := out.String(); got != want {
		t.Fatalf("files status output =\n%s\nwant:\n%s", got, want)
	}
	for _, unwanted := range []string{"plan", "provider", "region", "tunnel ID"} {
		if strings.Contains(out.String(), unwanted) {
			t.Fatalf("files status contains irrelevant %q field:\n%s", unwanted, out.String())
		}
	}
}

func TestFilesActivityJSONOutputIsSerializedAcrossRequests(t *testing.T) {
	const requests = 64
	var out bytes.Buffer
	ctx := &forwardCtx{OutputFormat: forwardOutputFormatJSON, Out: &out, Logger: slog.Default()}
	var group sync.WaitGroup
	group.Add(requests)
	for i := 0; i < requests; i++ {
		go func(i int) {
			defer group.Done()
			ctx.addFileActivity(fileserver.Activity{
				Date: time.Unix(int64(i), 0).UTC(), Backend: "webdav",
				Operation: "download", Method: http.MethodGet,
				Path: fmt.Sprintf("/report-%d.csv", i), Status: http.StatusOK,
				Bytes: int64(i), Duration: time.Millisecond, Outcome: "success",
			})
		}(i)
	}
	group.Wait()
	lines := bytes.Split(bytes.TrimSpace(out.Bytes()), []byte("\n"))
	if len(lines) != requests {
		t.Fatalf("JSON lines = %d, want %d", len(lines), requests)
	}
	seen := make(map[string]bool, requests)
	for _, line := range lines {
		var event filesActivityEvent
		if err := json.Unmarshal(line, &event); err != nil {
			t.Fatalf("interleaved JSON output %q: %v", line, err)
		}
		seen[event.Path] = true
	}
	if len(seen) != requests {
		t.Fatalf("unique JSON events = %d, want %d", len(seen), requests)
	}
}

func TestDiagnoseProjectAvailabilityPreservesTransportErrorsUnlessProjectIsUnavailable(t *testing.T) {
	transportErr := errors.New("TLS handshake failed")
	ctx := &forwardCtx{resolveProject: func(context.Context) (controlplane.Project, error) {
		return controlplane.Project{Status: "active"}, nil
	}}
	if got := ctx.diagnoseProjectAvailability(t.Context(), transportErr); !errors.Is(got, transportErr) {
		t.Fatalf("active project error = %v", got)
	}

	ctx.resolveProject = func(context.Context) (controlplane.Project, error) {
		return controlplane.Project{
			Name: "env-dev-pro", Endpoint: "b43462b4", Status: "error",
			Issue: &controlplane.ProjectIssue{Category: "billing", Code: "subscription_canceled", Message: "The project subscription was canceled."},
		}, nil
	}
	got := ctx.diagnoseProjectAvailability(t.Context(), transportErr)
	var engineErr *rstream.EngineError
	if !errors.As(got, &engineErr) || engineErr.Code != rstream.EngineErrorCodeInvalidRequest {
		t.Fatalf("unavailable project error = %T %v", got, got)
	}
	if !strings.Contains(got.Error(), "subscription was canceled") || strings.Contains(got.Error(), "TLS handshake") {
		t.Fatalf("unavailable project message = %q", got)
	}
}

func TestForwardStatusFormattingHelpers(t *testing.T) {
	if got := formatVersion("1.2.3", "dev"); got != "1.2.3 (dev)" {
		t.Fatalf("formatVersion(dev) = %q", got)
	}
	if got := formatVersion("1.2.3", "stable"); got != "1.2.3" {
		t.Fatalf("formatVersion(stable) = %q", got)
	}
	if got := formatStatusError("connection failed", nil); got != "connection failed" {
		t.Fatalf("formatStatusError(nil) = %q", got)
	}
	if got := formatStatusError("connection failed", errors.New("boom")); got != "connection failed (boom)" {
		t.Fatalf("formatStatusError(error) = %q", got)
	}
	err := errors.New("reported")
	wrapped := statusReportedError{err: err}
	if wrapped.Error() != "reported" || !errors.Is(wrapped, err) {
		t.Fatalf("statusReportedError did not wrap correctly")
	}
}

func TestForwardRetryableError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "network error", err: errors.New("connection reset"), want: true},
		{name: "wrapped service unavailable", err: fmt.Errorf("connect: %w", &rstream.EngineError{Code: rstream.EngineErrorCodeServiceUnavailable}), want: true},
		{name: "capacity exhausted", err: &rstream.EngineError{Code: rstream.EngineErrorCodeCapacityExhausted}, want: true},
		{name: "feature unavailable", err: statusReportedError{err: &rstream.EngineError{Code: rstream.EngineErrorCodeFeatureNotAvailable}}},
		{name: "invalid request", err: &rstream.EngineError{Code: rstream.EngineErrorCodeInvalidRequest}},
		{name: "attempt canceled", err: context.Canceled, want: true},
		{name: "attempt deadline", err: context.DeadlineExceeded, want: true},
		{name: "joined rejection", err: errors.Join(context.DeadlineExceeded, &rstream.EngineError{Code: rstream.EngineErrorCodeUnauthorized})},
		{name: "nil"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := forwardRetryableError(tt.err); got != tt.want {
				t.Fatalf("forwardRetryableError(%v) = %t, want %t", tt.err, got, tt.want)
			}
		})
	}
}

func TestRunForwardWithUIRestoresTerminalAfterNonRetryableError(t *testing.T) {
	ui := newForwardLifecycleTestUI()
	wantErr := statusReportedError{err: &rstream.EngineError{
		Code:    rstream.EngineErrorCodeInvalidRequest,
		Message: "Custom hostname is not verified for this project.",
	}}

	err := runForwardWithUI(context.Background(), ui, func(context.Context) error {
		return wantErr
	})
	if !errors.Is(err, wantErr.err) {
		t.Fatalf("runForwardWithUI() error = %v, want %v", err, wantErr)
	}
	ui.assertStopped(t)
}

func TestRunForwardWithUIRestoresTerminalAfterUserExit(t *testing.T) {
	ui := newForwardLifecycleTestUI()

	err := runForwardWithUI(context.Background(), ui, func(ctx context.Context) error {
		close(ui.exit)
		<-ctx.Done()
		return ctx.Err()
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("runForwardWithUI() error = %v, want context.Canceled", err)
	}
	ui.assertStopped(t)
}

type forwardLifecycleTestUI struct {
	exit      chan struct{}
	done      chan struct{}
	stopCount int
}

func newForwardLifecycleTestUI() *forwardLifecycleTestUI {
	return &forwardLifecycleTestUI{
		exit: make(chan struct{}),
		done: make(chan struct{}),
	}
}

func (u *forwardLifecycleTestUI) Start(ctx context.Context) <-chan struct{} {
	go func() {
		select {
		case <-ctx.Done():
		case <-u.exit:
		}
		close(u.done)
	}()
	return u.done
}

func (u *forwardLifecycleTestUI) Stop() error {
	u.stopCount++
	return nil
}

func (u *forwardLifecycleTestUI) SetStatus(forwardStatus) {}

func (u *forwardLifecycleTestUI) AddConn(forwardConnInfo) int { return 0 }

func (u *forwardLifecycleTestUI) CloseConn(int) {}

func (u *forwardLifecycleTestUI) assertStopped(t *testing.T) {
	t.Helper()
	if u.stopCount != 1 {
		t.Fatalf("UI Stop() calls = %d, want 1", u.stopCount)
	}
	select {
	case <-u.done:
	case <-time.After(time.Second):
		t.Fatal("UI context was not canceled")
	}
}

func TestNewForwardCtxBuildsRuntimeAndOutputConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := config.WriteAtomic(path, config.Config{
		Defaults: config.Defaults{Context: &config.DefaultContext{Name: "dev"}},
		Contexts: []config.Context{{
			Name:   "dev",
			Engine: "engine.example.com:443",
			Auth: &config.Auth{Token: &config.Token{Storage: &config.TokenStorage{
				Kind:  config.TokenStorageInline,
				Value: "token",
			}}},
		}},
	}); err != nil {
		t.Fatalf("WriteAtomic() error = %v", err)
	}
	command := forwardCtxTestCommand()
	mustSetFlag(t, command, "config", path)
	mustSetFlag(t, command, "output", "none")
	mustSetFlag(t, command, "no-retry", "true")
	mustSetFlag(t, command, "retry-interval", "1234")
	ctx, err := newForwardCtx(command, "localhost", "8080")
	if err != nil {
		t.Fatalf("newForwardCtx() error = %v", err)
	}
	if ctx.OutputFormat != forwardOutputFormatNone || ctx.AutoReconnect == nil || *ctx.AutoReconnect || ctx.ReconnectTimeout == nil || *ctx.ReconnectTimeout != 1234*time.Millisecond {
		t.Fatalf("unexpected forward ctx: %#v", ctx)
	}
	if ctx.Client == nil || ctx.Client.EngineURL == nil || *ctx.Client.EngineURL != "engine.example.com:443" {
		t.Fatalf("client not configured from runtime: %#v", ctx.Client)
	}
	command = forwardCtxTestCommand()
	mustSetFlag(t, command, "config", path)
	mustSetFlag(t, command, "output", "xml")
	if _, err := newForwardCtx(command, "localhost", "8080"); err == nil || !strings.Contains(err.Error(), "invalid output") {
		t.Fatalf("newForwardCtx(invalid output) = %v, want invalid output error", err)
	}
	command = forwardCtxTestCommand()
	mustSetFlag(t, command, "config", path)
	mustSetFlag(t, command, "retry-interval", "0")
	if _, err := newForwardCtx(command, "localhost", "8080"); err == nil || !strings.Contains(err.Error(), "--retry-interval") {
		t.Fatalf("newForwardCtx(invalid retry interval) = %v, want retry interval error", err)
	}
	command = forwardCtxTestCommand()
	mustSetFlag(t, command, "config", path)
	mustSetFlag(t, command, "retry", "false")
	ctx, err = newForwardCtx(command, "localhost", "8080")
	if err != nil {
		t.Fatalf("newForwardCtx(retry=false) error = %v", err)
	}
	if ctx.AutoReconnect == nil || *ctx.AutoReconnect {
		t.Fatalf("retry=false should disable reconnect: %#v", ctx.AutoReconnect)
	}
}

func TestForwardProxyTCPForwardsBytes(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	defer listener.Close()
	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatalf("SplitHostPort() error = %v", err)
	}
	serverErr := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			serverErr <- err
			return
		}
		defer conn.Close()
		buf := make([]byte, 4)
		if _, err := io.ReadFull(conn, buf); err != nil {
			serverErr <- err
			return
		}
		if string(buf) != "ping" {
			serverErr <- errors.New("unexpected tcp payload")
			return
		}
		_, err = conn.Write([]byte("pong"))
		serverErr <- err
	}()
	client, inbound := net.Pipe()
	defer client.Close()
	if err := client.SetDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatalf("SetDeadline() error = %v", err)
	}
	ctx := &forwardCtx{Host: "127.0.0.1", Port: port, OutputFormat: forwardOutputFormatNone, Logger: slog.Default()}
	sessions := newForwardSessionGroup(t.Context())
	defer sessions.Close()
	ctx.proxyTCP(sessions, inbound)
	if _, err := client.Write([]byte("ping")); err != nil {
		t.Fatalf("client Write() error = %v", err)
	}
	buf := make([]byte, 4)
	if _, err := io.ReadFull(client, buf); err != nil {
		t.Fatalf("client Read() error = %v", err)
	}
	if string(buf) != "pong" {
		t.Fatalf("client read %q, want pong", buf)
	}
	if err := <-serverErr; err != nil {
		t.Fatalf("server error = %v", err)
	}
}

func TestForwardProxyUDPForwardsPackets(t *testing.T) {
	server, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("ListenPacket() error = %v", err)
	}
	defer server.Close()
	_, port, err := net.SplitHostPort(server.LocalAddr().String())
	if err != nil {
		t.Fatalf("SplitHostPort() error = %v", err)
	}
	serverErr := make(chan error, 1)
	go func() {
		buf := make([]byte, 32)
		n, addr, err := server.ReadFrom(buf)
		if err != nil {
			serverErr <- err
			return
		}
		_, err = server.WriteTo(append([]byte("echo:"), buf[:n]...), addr)
		serverErr <- err
	}()
	inbound := newForwardUDPProxyPacketConn(forwardStubAddr("client"))
	inbound.reads <- []byte("ping")
	ctx := &forwardCtx{Host: "127.0.0.1", Port: port, OutputFormat: forwardOutputFormatNone, Logger: slog.Default()}
	sessions := newForwardSessionGroup(t.Context())
	defer sessions.Close()
	ctx.proxyUDP(sessions, inbound, forwardStubAddr("client"))
	select {
	case got := <-inbound.writes:
		if string(got) != "echo:ping" {
			t.Fatalf("udp response = %q, want echo:ping", got)
		}
	case <-time.After(time.Second):
		t.Fatalf("timed out waiting for UDP response")
	}
	if err := <-serverErr; err != nil {
		t.Fatalf("udp server error = %v", err)
	}
}

type forwardTestCloser struct {
	closed chan struct{}
	once   sync.Once
}

func (c *forwardTestCloser) Close() error {
	c.once.Do(func() { close(c.closed) })
	return nil
}

func TestForwardSessionGroupCloseJoinsActiveSessions(t *testing.T) {
	sessions := newForwardSessionGroup(t.Context())
	closer := &forwardTestCloser{closed: make(chan struct{})}
	started := make(chan struct{})
	stopped := make(chan struct{})
	if !sessions.Start(closer, func(ctx context.Context) {
		close(started)
		<-ctx.Done()
		<-closer.closed
		close(stopped)
	}) {
		t.Fatal("start() rejected an active session group")
	}
	<-started
	sessions.Close()
	select {
	case <-stopped:
	default:
		t.Fatal("close() returned before the active session stopped")
	}
	late := &forwardTestCloser{closed: make(chan struct{})}
	if sessions.Start(late, func(context.Context) {}) {
		t.Fatal("start() accepted a session after close")
	}
	select {
	case <-late.closed:
	default:
		t.Fatal("rejected session connection was not closed")
	}
}

type forwardStubAddr string

func (a forwardStubAddr) Network() string { return "stub" }
func (a forwardStubAddr) String() string  { return string(a) }

type forwardUDPProxyPacketConn struct {
	laddr       net.Addr
	reads       chan []byte
	writes      chan []byte
	releaseRead chan struct{}
	closed      chan struct{}
	releaseOnce sync.Once
	closeOnce   sync.Once
}

func newForwardUDPProxyPacketConn(laddr net.Addr) *forwardUDPProxyPacketConn {
	return &forwardUDPProxyPacketConn{
		laddr:       laddr,
		reads:       make(chan []byte, 1),
		writes:      make(chan []byte, 1),
		releaseRead: make(chan struct{}),
		closed:      make(chan struct{}),
	}
}

func (c *forwardUDPProxyPacketConn) ReadFrom(p []byte) (int, net.Addr, error) {
	select {
	case data := <-c.reads:
		return copy(p, data), c.laddr, nil
	case <-c.releaseRead:
		return 0, nil, io.EOF
	case <-c.closed:
		return 0, nil, net.ErrClosed
	}
}

func (c *forwardUDPProxyPacketConn) WriteTo(p []byte, _ net.Addr) (int, error) {
	c.writes <- append([]byte(nil), p...)
	c.releaseOnce.Do(func() { close(c.releaseRead) })
	return len(p), nil
}

func (c *forwardUDPProxyPacketConn) Close() error {
	c.closeOnce.Do(func() { close(c.closed) })
	return nil
}

func (c *forwardUDPProxyPacketConn) LocalAddr() net.Addr              { return c.laddr }
func (c *forwardUDPProxyPacketConn) SetDeadline(time.Time) error      { return nil }
func (c *forwardUDPProxyPacketConn) SetReadDeadline(time.Time) error  { return nil }
func (c *forwardUDPProxyPacketConn) SetWriteDeadline(time.Time) error { return nil }

func forwardCtxTestCommand() *cobra.Command {
	command := tunnelFlagsCommand()
	command.Flags().String("config", "", "")
	command.Flags().String("api-url", "", "")
	command.Flags().String("context", "", "")
	command.Flags().String("output", "", "")
	command.Flags().Bool("retry", true, "")
	command.Flags().Bool("no-retry", false, "")
	command.Flags().Int64("retry-interval", 5000, "")
	return command
}
