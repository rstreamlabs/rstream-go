// See LICENSE file in the project root for license information.

package runengine

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/rstreamlabs/rstream-go"
	"github.com/rstreamlabs/rstream-go/cmd/rstream/internal/runmodel"
	"github.com/rstreamlabs/rstream-go/cmd/rstream/internal/sessiongroup"
	"github.com/rstreamlabs/rstream-go/config"
	"github.com/rstreamlabs/rstream-go/pb"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

const runEngineTestTimeout = 10 * time.Second

type lifecycleDialer struct {
	started   chan struct{}
	startOnce sync.Once
	closed    atomic.Int32
	tlsConfig *tls.Config
}

func (d *lifecycleDialer) Dial(ctx context.Context, _ string, tlsConfig *tls.Config) (net.Conn, error) {
	d.startOnce.Do(func() { d.tlsConfig = tlsConfig; close(d.started) })
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestRunnerPropagatesExternalIdentityWithoutToken(t *testing.T) {
	dialer := &lifecycleDialer{started: make(chan struct{})}
	runner := New(withTransportFactory(func(*config.TransportConfig) (rstream.Dialer, error) { return dialer, nil }))
	identity := &tls.Config{GetClientCertificate: func(*tls.CertificateRequestInfo) (*tls.Certificate, error) { return &tls.Certificate{}, nil }}
	h, err := runner.Start(t.Context(), runmodel.DesiredTunnel{Name: "web", Context: runmodel.ResolvedContext{Engine: "engine.example:443", TLSClientConfig: identity, CredentialID: "pin"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.Stop() })
	select {
	case <-dialer.started:
	case <-time.After(runEngineTestTimeout):
		t.Fatal("mTLS-only runner did not dial")
	}
	if dialer.tlsConfig == nil || dialer.tlsConfig.GetClientCertificate == nil {
		t.Fatal("runner discarded the client certificate callback")
	}
	if err := h.Stop(); err != nil {
		t.Fatal(err)
	}
}

func (d *lifecycleDialer) Close() error {
	d.closed.Add(1)
	return nil
}

func TestRunnerStartValidation(t *testing.T) {
	runner := New()
	_, err := runner.Start(t.Context(), runmodel.DesiredTunnel{})
	if err == nil || !strings.Contains(err.Error(), "tunnel name is required") {
		t.Fatalf("Start() missing name error = %v", err)
	}
	_, err = runner.Start(t.Context(), runmodel.DesiredTunnel{Name: "web"})
	if err == nil || !strings.Contains(err.Error(), "engine is required") {
		t.Fatalf("Start() missing engine error = %v", err)
	}
	_, err = runner.Start(t.Context(), runmodel.DesiredTunnel{Name: "web", Context: runmodel.ResolvedContext{Engine: "engine.example.com:443"}})
	if err == nil || !strings.Contains(err.Error(), "token or mTLS identity is required") {
		t.Fatalf("Start() missing token error = %v", err)
	}
	var nilRunner *Runner
	runHandle, err := nilRunner.Start(t.Context(), runmodel.DesiredTunnel{})
	if err != nil || runHandle == nil {
		t.Fatalf("nil runner Start() = %v, %v", runHandle, err)
	}
	if err := runHandle.Stop(); err != nil {
		t.Fatalf("nil runner handle Stop() error = %v", err)
	}
	var nilHandle *handle
	if err := nilHandle.Stop(); err != nil {
		t.Fatalf("nil handle Stop() error = %v", err)
	}
	configured := New(WithRetry(2*time.Millisecond, 8*time.Millisecond))
	if configured.retryInitial != 2*time.Millisecond || configured.retryMax != 8*time.Millisecond {
		t.Fatalf("WithRetry not applied: %#v", configured)
	}
}

func TestRunnerOwnsTransportAndStopIsConcurrentRepeatSafe(t *testing.T) {
	dialer := &lifecycleDialer{started: make(chan struct{})}
	var created atomic.Int32
	runner := New(withTransportFactory(func(*config.TransportConfig) (rstream.Dialer, error) {
		created.Add(1)
		return dialer, nil
	}))
	h, err := runner.Start(context.Background(), runmodel.DesiredTunnel{Name: "web", Context: runmodel.ResolvedContext{Engine: "engine.example.com:443", Token: "token"}})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-dialer.started:
	case <-time.After(runEngineTestTimeout):
		t.Fatal("transport dial did not start")
	}
	const callers = 64
	var wg sync.WaitGroup
	errs := make(chan error, callers)
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- h.Stop()
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if got := created.Load(); got != 1 {
		t.Fatalf("transport creations = %d, want 1", got)
	}
	if got := dialer.closed.Load(); got != 1 {
		t.Fatalf("transport closes = %d, want 1", got)
	}
}

func TestServeWithCtxCancellationAndServeError(t *testing.T) {
	runner := New()
	ctx, cancel := context.WithCancel(t.Context())
	started := make(chan struct{})
	closed := make(chan struct{})
	resultCh := make(chan error, 1)
	go func() {
		resultCh <- runner.serveWithCtx(ctx, func() error {
			close(closed)
			return nil
		}, func() error {
			close(started)
			<-closed
			return errors.New("serve returned after close")
		})
	}()
	<-started
	cancel()
	if err := <-resultCh; !errors.Is(err, context.Canceled) {
		t.Fatalf("serveWithCtx(cancel) = %v, want context.Canceled", err)
	}
	sentinel := errors.New("serve failed")
	err := runner.serveWithCtx(t.Context(), func() error {
		t.Fatalf("closeFn should not run when serve exits first")
		return nil
	}, func() error {
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("serveWithCtx(error) = %v, want sentinel", err)
	}
}

func TestProxyTCPForwardsBytes(t *testing.T) {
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
	go New(WithLogger(slog.Default())).proxyTCP(t.Context(), inbound, runmodel.ForwardTarget{Host: "127.0.0.1", Port: port}, slog.Default())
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

func TestProxyUDPForwardsPackets(t *testing.T) {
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
	inbound := newUDPProxyPacketConn(stubAddr("client"))
	inbound.reads <- []byte("ping")
	done := make(chan struct{})
	go func() {
		New().proxyUDP(t.Context(), inbound, stubAddr("client"), runmodel.ForwardTarget{Host: "127.0.0.1", Port: port}, slog.Default())
		close(done)
	}()
	select {
	case got := <-inbound.writes:
		if string(got) != "echo:ping" {
			t.Fatalf("udp response = %q, want echo:ping", got)
		}
	case <-time.After(time.Second):
		t.Fatalf("timed out waiting for UDP response")
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatalf("proxyUDP did not return")
	}
	if err := <-serverErr; err != nil {
		t.Fatalf("udp server error = %v", err)
	}
}

func TestTCPAndUDPProxiesStopOnContextCancellation(t *testing.T) {
	tcpListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer tcpListener.Close()
	_, tcpPort, err := net.SplitHostPort(tcpListener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	tcpAccepted := make(chan net.Conn, 1)
	go func() {
		conn, acceptErr := tcpListener.Accept()
		if acceptErr == nil {
			tcpAccepted <- conn
		}
	}()
	tcpCtx, cancelTCP := context.WithCancel(t.Context())
	tcpClient, tcpInbound := net.Pipe()
	tcpDone := make(chan struct{})
	go func() {
		New().proxyTCP(tcpCtx, tcpInbound, runmodel.ForwardTarget{Host: "127.0.0.1", Port: tcpPort}, slog.Default())
		close(tcpDone)
	}()
	var backend net.Conn
	select {
	case backend = <-tcpAccepted:
	case <-time.After(time.Second):
		t.Fatal("TCP proxy did not connect to backend")
	}
	defer backend.Close()
	cancelTCP()
	select {
	case <-tcpDone:
	case <-time.After(time.Second):
		t.Fatal("TCP proxy did not stop after cancellation")
	}
	_ = tcpClient.Close()
	udpServer, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer udpServer.Close()
	_, udpPort, err := net.SplitHostPort(udpServer.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	udpCtx, cancelUDP := context.WithCancel(t.Context())
	udpInbound := newUDPProxyPacketConn(stubAddr("client"))
	udpDone := make(chan struct{})
	go func() {
		New().proxyUDP(udpCtx, udpInbound, stubAddr("client"), runmodel.ForwardTarget{Host: "127.0.0.1", Port: udpPort}, slog.Default())
		close(udpDone)
	}()
	cancelUDP()
	select {
	case <-udpDone:
	case <-time.After(time.Second):
		t.Fatal("UDP proxy did not stop after cancellation")
	}
}

func TestServeTCPAndUDPReturnAcceptErrors(t *testing.T) {
	runner := New()
	sessions := sessiongroup.New(t.Context())
	defer sessions.Close()
	tcpErr := errors.New("tcp closed")
	tcpListener := &errorListener{err: tcpErr}
	if err := runner.serveTCP(t.Context(), tcpListener, runmodel.ForwardTarget{Host: "127.0.0.1", Port: "1"}, slog.Default(), sessions); !errors.Is(err, tcpErr) {
		t.Fatalf("serveTCP() = %v, want %v", err, tcpErr)
	}
	udpErr := errors.New("udp closed")
	packetListener := &errorPacketListener{err: udpErr}
	if err := runner.serveUDP(t.Context(), packetListener, runmodel.ForwardTarget{Host: "127.0.0.1", Port: "1"}, slog.Default(), sessions); !errors.Is(err, udpErr) {
		t.Fatalf("serveUDP() = %v, want %v", err, udpErr)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	runner.run(ctx, runmodel.DesiredTunnel{Name: "web", Forward: runmodel.ForwardTarget{Host: "127.0.0.1", Port: "1"}})
}

func TestServeTCPKeepsAcceptedRelayAliveAfterListenerGenerationEnds(t *testing.T) {
	backendListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen backend: %v", err)
	}
	defer backendListener.Close()
	_, backendPort, err := net.SplitHostPort(backendListener.Addr().String())
	if err != nil {
		t.Fatalf("split backend address: %v", err)
	}
	generationListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen tunnel generation: %v", err)
	}
	sessions := sessiongroup.New(t.Context())
	defer sessions.Close()
	serveErr := make(chan error, 1)
	go func() {
		serveErr <- New().serveTCP(t.Context(), generationListener, runmodel.ForwardTarget{Host: "127.0.0.1", Port: backendPort}, slog.Default(), sessions)
	}()
	clientConn, err := net.Dial("tcp", generationListener.Addr().String())
	if err != nil {
		t.Fatalf("dial tunnel generation: %v", err)
	}
	defer clientConn.Close()
	backendConn, err := backendListener.Accept()
	if err != nil {
		t.Fatalf("accept backend relay: %v", err)
	}
	defer backendConn.Close()
	if err := generationListener.Close(); err != nil {
		t.Fatalf("close tunnel generation listener: %v", err)
	}
	select {
	case err := <-serveErr:
		if !errors.Is(err, net.ErrClosed) {
			t.Fatalf("serveTCP() generation error = %v, want net.ErrClosed", err)
		}
	case <-time.After(time.Second):
		t.Fatal("serveTCP() did not release the ended generation")
	}
	deadline := time.Now().Add(time.Second)
	if err := clientConn.SetDeadline(deadline); err != nil {
		t.Fatalf("set client deadline: %v", err)
	}
	if err := backendConn.SetDeadline(deadline); err != nil {
		t.Fatalf("set backend deadline: %v", err)
	}
	if _, err := clientConn.Write([]byte("request-after-control-loss")); err != nil {
		t.Fatalf("write after listener generation ended: %v", err)
	}
	request := make([]byte, len("request-after-control-loss"))
	if _, err := io.ReadFull(backendConn, request); err != nil {
		t.Fatalf("read after listener generation ended: %v", err)
	}
	if string(request) != "request-after-control-loss" {
		t.Fatalf("relayed request = %q", request)
	}
	if _, err := backendConn.Write([]byte("response-after-control-loss")); err != nil {
		t.Fatalf("write response after listener generation ended: %v", err)
	}
	response := make([]byte, len("response-after-control-loss"))
	if _, err := io.ReadFull(clientConn, response); err != nil {
		t.Fatalf("read response after listener generation ended: %v", err)
	}
	if string(response) != "response-after-control-loss" {
		t.Fatalf("relayed response = %q", response)
	}
	sessions.Close()
	if _, err := clientConn.Read(make([]byte, 1)); err == nil {
		t.Fatal("root session shutdown left the accepted relay open")
	}
}

func TestRunnerRunOnceCreatesTunnelAndClosesOnContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	tunnelReady := make(chan struct{})
	dialer := newRunEnginePipeDialer(func(conn net.Conn) error {
		return serveRunEngineTunnelLifecycle(conn, tunnelReady)
	})
	desired := runmodel.DesiredTunnel{
		Name:    "web",
		Forward: runmodel.ForwardTarget{Host: "127.0.0.1", Port: "1"},
		Context: runmodel.ResolvedContext{
			Engine:    "engine.example.com:443",
			Token:     "token",
			Transport: dialer,
		},
		Props: rstream.TunnelProperties{Type: rstream.TunnelTypePtr(rstream.TunnelTypeBytestream)},
	}
	errCh := make(chan error, 1)
	go func() {
		errCh <- New(WithLogger(slog.Default())).runOnce(ctx, desired, slog.Default())
	}()
	select {
	case <-tunnelReady:
	case <-time.After(runEngineTestTimeout):
		t.Fatalf("timed out waiting for tunnel creation")
	}
	time.Sleep(20 * time.Millisecond)
	cancel()
	err := <-errCh
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("runOnce() error = %v, want context.Canceled", err)
	}
	dialer.wait(t)
}

func TestRunnerReopensTunnelAfterTransportAttemptDeadline(t *testing.T) {
	tunnelOpened := make(chan struct{}, 1)
	delegate := newRunEnginePipeDialer(func(conn net.Conn) error {
		return serveRunEngineTunnelLifecycle(conn, make(chan struct{}))
	})
	dialer := &flakyRunEngineDialer{
		remaining: 1,
		delegate:  delegate,
		failure: errors.Join(
			errors.New("QUIC tunnel transport failed: no recent network activity"),
			fmt.Errorf("TLS tunnel transport failed: %w", context.DeadlineExceeded),
		),
	}
	desired := runmodel.DesiredTunnel{
		Name:    "web",
		Forward: runmodel.ForwardTarget{Host: "127.0.0.1", Port: "1"},
		Context: runmodel.ResolvedContext{Engine: "engine.example:443", Token: "token", Transport: dialer},
		Props:   rstream.TunnelProperties{Type: rstream.TunnelTypePtr(rstream.TunnelTypeBytestream)},
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{
		ReplaceAttr: func(_ []string, attr slog.Attr) slog.Attr {
			if attr.Key == slog.MessageKey && attr.Value.String() == "Tunnel created" {
				select {
				case tunnelOpened <- struct{}{}:
				default:
				}
			}
			return attr
		},
	}))
	h, err := New(WithLogger(logger), WithRetry(time.Millisecond, time.Millisecond)).Start(t.Context(), desired)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.Stop() })
	select {
	case <-tunnelOpened:
	case <-h.(*handle).done:
		t.Fatal("the runner abandoned a watched tunnel after a transport attempt timed out")
	case <-time.After(runEngineTestTimeout):
		t.Fatal("timed out waiting for the retry to open the tunnel")
	}
	if err := h.Stop(); err != nil {
		t.Fatal(err)
	}
	delegate.wait(t)
}

func TestRunnerStopsAfterLifecycleDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var logs bytes.Buffer
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		dialer := &lifecycleDialer{started: make(chan struct{})}
		runner := New(WithLogger(slog.New(slog.NewTextHandler(&logs, nil))),
			withTransportFactory(func(*config.TransportConfig) (rstream.Dialer, error) { return dialer, nil }))
		h, err := runner.Start(ctx, runmodel.DesiredTunnel{
			Name: "web", Context: runmodel.ResolvedContext{Engine: "engine.example:443", Token: "token"},
		})
		if err != nil {
			t.Fatal(err)
		}
		<-dialer.started
		<-h.(*handle).done
		if !errors.Is(ctx.Err(), context.DeadlineExceeded) || dialer.closed.Load() != 1 {
			t.Fatalf("deadline did not end the worker cleanly: context=%v, transport closes=%d", ctx.Err(), dialer.closed.Load())
		}
		if strings.Contains(logs.String(), "Tunnel unavailable; retrying") {
			t.Fatal("the runner retried after its lifecycle ended")
		}
	})
}

func TestRunnerRunCoalescesRetryFailuresAndLogsRecovery(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	tunnelReady := make(chan struct{})
	delegate := newRunEnginePipeDialer(func(conn net.Conn) error { return serveRunEngineTunnelLifecycle(conn, tunnelReady) })
	dialer := &flakyRunEngineDialer{remaining: 3, delegate: delegate, failure: errors.New("temporary dial failure")}
	desired := runmodel.DesiredTunnel{Name: "web", Forward: runmodel.ForwardTarget{Host: "127.0.0.1", Port: "1"}, Context: runmodel.ResolvedContext{Engine: "engine.example.com:443", Token: "token", Transport: dialer}, Props: rstream.TunnelProperties{Type: rstream.TunnelTypePtr(rstream.TunnelTypeBytestream)}}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		New(WithLogger(logger), WithRetry(time.Millisecond, 2*time.Millisecond)).run(ctx, desired)
		close(done)
	}()
	select {
	case <-tunnelReady:
	case <-time.After(runEngineTestTimeout):
		t.Fatal("timed out waiting for retry recovery")
	}
	time.Sleep(20 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(runEngineTestTimeout):
		t.Fatal("runner did not stop after cancellation")
	}
	dialer.delegate.wait(t)
	warnings := 0
	recoveries := 0
	scanner := bufio.NewScanner(&logs)
	for scanner.Scan() {
		var entry struct {
			Message        string `json:"msg"`
			FailedAttempts uint64 `json:"failed_attempts"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &entry); err != nil {
			t.Fatalf("decode log entry: %v", err)
		}
		if entry.Message == "Tunnel unavailable; retrying" {
			warnings++
		}
		if entry.Message == "Tunnel connection recovered" {
			recoveries++
			if entry.FailedAttempts != 3 {
				t.Fatalf("recovery failed_attempts = %d, want 3", entry.FailedAttempts)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("scan logs: %v", err)
	}
	if warnings != 1 || recoveries != 1 {
		t.Fatalf("retry transition logs = %d warnings, %d recoveries, want 1 and 1", warnings, recoveries)
	}
}

func TestBackoffAndStringHelpers(t *testing.T) {
	backoff := newBackoff(10*time.Millisecond, 25*time.Millisecond)
	values := []time.Duration{backoff.Next(), backoff.Next(), backoff.Next(), backoff.Next()}
	want := []time.Duration{10 * time.Millisecond, 20 * time.Millisecond, 25 * time.Millisecond, 25 * time.Millisecond}
	for i := range want {
		if values[i] != want[i] {
			t.Fatalf("backoff[%d] = %s, want %s", i, values[i], want[i])
		}
	}
	backoff.Reset()
	if got := backoff.Next(); got != 10*time.Millisecond {
		t.Fatalf("backoff after Reset() = %s, want 10ms", got)
	}
	defaulted := newBackoff(0, 0)
	if got := defaulted.Next(); got != time.Second {
		t.Fatalf("default backoff first value = %s, want 1s", got)
	}
	normalized := newBackoff(20*time.Millisecond, 10*time.Millisecond)
	if got := normalized.Next(); got != 20*time.Millisecond {
		t.Fatalf("normalized backoff first value = %s, want 20ms", got)
	}
	overflowSafe := newBackoff(time.Duration(1<<62+1), time.Duration(1<<63-1))
	if first, second := overflowSafe.Next(), overflowSafe.Next(); first <= 0 || second != time.Duration(1<<63-1) {
		t.Fatalf("overflow-safe backoff values = %s, %s", first, second)
	}
	for range 100 {
		got := jitterRetry(100 * time.Millisecond)
		if got < 80*time.Millisecond || got > 100*time.Millisecond {
			t.Fatalf("jitterRetry() = %s, want [80ms, 100ms]", got)
		}
	}
	if got := jitterRetry(time.Nanosecond); got != time.Nanosecond {
		t.Fatalf("jitterRetry(1ns) = %s, want 1ns", got)
	}
	value := "id"
	if str(nil) != "" || str(&value) != "id" {
		t.Fatalf("str helper returned unexpected values")
	}
}

func TestRetryableTunnelError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "network error", err: errors.New("connection reset"), want: true},
		{name: "service unavailable", err: fmt.Errorf("create tunnel: %w", &rstream.EngineError{Code: rstream.EngineErrorCodeServiceUnavailable}), want: true},
		{name: "resource conflict", err: fmt.Errorf("create tunnel: %w", &rstream.EngineError{Code: rstream.EngineErrorCodeResourceConflict}), want: true},
		{name: "legacy hostname conflict", err: fmt.Errorf("create tunnel: %w", &rstream.EngineError{Code: rstream.EngineErrorCodeInvalidRequest, Message: "Hostname is already in use."}), want: true},
		{name: "legacy TCP conflict", err: &rstream.EngineError{Code: rstream.EngineErrorCodeInvalidRequest, Message: "TCP port is already in use."}, want: true},
		{name: "legacy WebTTY conflict", err: &rstream.EngineError{Code: rstream.EngineErrorCodeInvalidRequest, Message: "Registered WebTTY server is already online."}, want: true},
		{name: "other invalid request", err: &rstream.EngineError{Code: rstream.EngineErrorCodeInvalidRequest, Message: "Invalid hostname."}},
		{name: "internal", err: &rstream.EngineError{Code: rstream.EngineErrorCodeInternal}, want: true},
		{name: "feature unavailable", err: &rstream.EngineError{Code: rstream.EngineErrorCodeFeatureNotAvailable}},
		{name: "unauthorized", err: &rstream.EngineError{Code: rstream.EngineErrorCodeUnauthorized}},
		{name: "attempt deadline", err: context.DeadlineExceeded, want: true},
		{name: "deadline with unauthorized Engine rejection", err: errors.Join(context.DeadlineExceeded, &rstream.EngineError{Code: rstream.EngineErrorCodeUnauthorized})},
		{name: "nil"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := retryableTunnelError(tt.err); got != tt.want {
				t.Fatalf("retryableTunnelError(%v) = %t, want %t", tt.err, got, tt.want)
			}
		})
	}
}

type stubAddr string

func (a stubAddr) Network() string { return "stub" }
func (a stubAddr) String() string  { return string(a) }

type errorListener struct {
	err error
}

func (l *errorListener) Accept() (net.Conn, error) { return nil, l.err }
func (l *errorListener) Close() error              { return nil }
func (l *errorListener) Addr() net.Addr            { return stubAddr("listener") }

type errorPacketListener struct {
	err error
}

func (l *errorPacketListener) Accept() (net.PacketConn, net.Addr, error) {
	return nil, nil, l.err
}

func (l *errorPacketListener) Close() error   { return nil }
func (l *errorPacketListener) Addr() net.Addr { return stubAddr("packet-listener") }

type udpProxyPacketConn struct {
	laddr       net.Addr
	reads       chan []byte
	writes      chan []byte
	releaseRead chan struct{}
	closed      chan struct{}
	releaseOnce sync.Once
	closeOnce   sync.Once
}

func newUDPProxyPacketConn(laddr net.Addr) *udpProxyPacketConn {
	return &udpProxyPacketConn{
		laddr:       laddr,
		reads:       make(chan []byte, 1),
		writes:      make(chan []byte, 1),
		releaseRead: make(chan struct{}),
		closed:      make(chan struct{}),
	}
}

func (c *udpProxyPacketConn) ReadFrom(p []byte) (int, net.Addr, error) {
	select {
	case data := <-c.reads:
		return copy(p, data), c.laddr, nil
	case <-c.releaseRead:
		return 0, nil, io.EOF
	case <-c.closed:
		return 0, nil, net.ErrClosed
	}
}

func (c *udpProxyPacketConn) WriteTo(p []byte, _ net.Addr) (int, error) {
	c.writes <- append([]byte(nil), p...)
	c.releaseOnce.Do(func() { close(c.releaseRead) })
	return len(p), nil
}

func (c *udpProxyPacketConn) Close() error {
	c.closeOnce.Do(func() { close(c.closed) })
	return nil
}

func (c *udpProxyPacketConn) LocalAddr() net.Addr              { return c.laddr }
func (c *udpProxyPacketConn) SetDeadline(time.Time) error      { return nil }
func (c *udpProxyPacketConn) SetReadDeadline(time.Time) error  { return nil }
func (c *udpProxyPacketConn) SetWriteDeadline(time.Time) error { return nil }

type runEnginePipeDialer struct {
	serve func(net.Conn) error
	errCh chan error
}

type flakyRunEngineDialer struct {
	mu        sync.Mutex
	remaining int
	delegate  *runEnginePipeDialer
	failure   error
}

func (d *flakyRunEngineDialer) Dial(ctx context.Context, addr string, tlsConfig *tls.Config) (net.Conn, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.remaining > 0 {
		d.remaining--
		return nil, d.failure
	}
	return d.delegate.Dial(ctx, addr, tlsConfig)
}

func newRunEnginePipeDialer(serve func(net.Conn) error) *runEnginePipeDialer {
	return &runEnginePipeDialer{serve: serve, errCh: make(chan error, 1)}
}

func (d *runEnginePipeDialer) Dial(_ context.Context, _ string, _ *tls.Config) (net.Conn, error) {
	client, server := net.Pipe()
	go func() {
		defer server.Close()
		d.errCh <- d.serve(server)
	}()
	return client, nil
}

func (d *runEnginePipeDialer) wait(t *testing.T) {
	t.Helper()
	select {
	case err := <-d.errCh:
		if err != nil {
			t.Fatalf("engine server error = %v", err)
		}
	case <-time.After(runEngineTestTimeout):
		t.Fatalf("timed out waiting for engine server")
	}
}

func serveRunEngineTunnelLifecycle(conn net.Conn, tunnelReady chan<- struct{}) error {
	reader := bufio.NewReader(conn)
	writer := bufio.NewWriter(conn)
	msg, err := readRunEnginePBMessage(reader)
	if err != nil {
		return err
	}
	if msg.GetOpenControlChannelReq() == nil {
		return errors.New("expected OpenControlChannelReq")
	}
	if err := writeRunEnginePBMessage(writer, &pb.Message{Payload: &pb.Message_OpenControlChannelRsp{OpenControlChannelRsp: &pb.OpenControlChannelRsp{
		Payload: &pb.OpenControlChannelRsp_Ok_{Ok: &pb.OpenControlChannelRsp_Ok{
			ClientId: "client-1",
			ServerDetails: &pb.ServerDetails{
				Agent: wrapperspb.String("engine"),
			},
		}},
	}}}); err != nil {
		return err
	}
	msg, err = readRunEngineNonHeartbeatMessage(reader)
	if err != nil {
		return err
	}
	openTunnelReq := msg.GetOpenTunnelReq()
	if openTunnelReq == nil {
		return errors.New("expected OpenTunnelReq")
	}
	if err := writeRunEnginePBMessage(writer, &pb.Message{Payload: &pb.Message_OpenTunnelRsp{OpenTunnelRsp: &pb.OpenTunnelRsp{
		RequestId: openTunnelReq.RequestId,
		Payload: &pb.OpenTunnelRsp_TunnelProperties{TunnelProperties: &pb.TunnelProperties{
			Id:   wrapperspb.String("tun-1"),
			Name: wrapperspb.String("web"),
			Type: wrapperspb.String(string(rstream.TunnelTypeBytestream)),
		}},
	}}}); err != nil {
		return err
	}
	close(tunnelReady)
	msg, err = readRunEngineNonHeartbeatMessage(reader)
	if err != nil {
		return err
	}
	closeTunnelReq := msg.GetCloseTunnelReq()
	if closeTunnelReq == nil || closeTunnelReq.TunnelId != "tun-1" {
		return errors.New("expected CloseTunnelReq for tun-1")
	}
	if err := writeRunEnginePBMessage(writer, &pb.Message{Payload: &pb.Message_CloseTunnelRsp{CloseTunnelRsp: &pb.CloseTunnelRsp{TunnelId: "tun-1"}}}); err != nil {
		return err
	}
	msg, err = readRunEngineNonHeartbeatMessage(reader)
	if err != nil {
		return err
	}
	if msg.GetCloseControlChannelReq() == nil {
		return errors.New("expected CloseControlChannelReq")
	}
	return writeRunEnginePBMessage(writer, &pb.Message{Payload: &pb.Message_CloseControlChannelRsp{CloseControlChannelRsp: &pb.CloseControlChannelRsp{}}})
}

func readRunEnginePBMessage(r *bufio.Reader) (*pb.Message, error) {
	lengthBytes := make([]byte, 4)
	if _, err := io.ReadFull(r, lengthBytes); err != nil {
		return nil, err
	}
	msgBytes := make([]byte, binary.BigEndian.Uint32(lengthBytes))
	if _, err := io.ReadFull(r, msgBytes); err != nil {
		return nil, err
	}
	msg := &pb.Message{}
	if err := proto.Unmarshal(msgBytes, msg); err != nil {
		return nil, err
	}
	return msg, nil
}

func readRunEngineNonHeartbeatMessage(r *bufio.Reader) (*pb.Message, error) {
	for {
		msg, err := readRunEnginePBMessage(r)
		if err != nil {
			return nil, err
		}
		if msg.GetHeartbeat() == nil {
			return msg, nil
		}
	}
}

func writeRunEnginePBMessage(w *bufio.Writer, msg *pb.Message) error {
	msgBytes, err := proto.Marshal(msg)
	if err != nil {
		return err
	}
	lengthBytes := make([]byte, 4)
	binary.BigEndian.PutUint32(lengthBytes, uint32(len(msgBytes)))
	if _, err := w.Write(lengthBytes); err != nil {
		return err
	}
	if _, err := w.Write(msgBytes); err != nil {
		return err
	}
	return w.Flush()
}
