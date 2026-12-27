// See LICENSE file in the project root for license information.

package webtty

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"
	"github.com/quic-go/webtransport-go"

	rstream "github.com/rstreamlabs/rstream-go"
	"github.com/rstreamlabs/rstream-go/internal/wsdial"
	"github.com/rstreamlabs/rstream-go/webtty/pb"
)

const tunneledWebTransportInitialPacketSize = 1200

var ErrSessionDisconnected = errors.New("WebTTY reader disconnected before native completion")

type SessionConfig struct {
	CryptoPolicy           CryptoPolicy
	Keyrings               *ClientKeyrings
	URL                    string
	Transport              WebTTYTransport
	DialContext            func(context.Context, string, string) (net.Conn, error)
	DialTLSContext         func(context.Context, string, string) (net.Conn, error)
	DialPacketContext      func(context.Context, string) (net.PacketConn, net.Addr, error)
	Interactive            bool
	AllocateTTY            bool
	SendHeartbeat          bool
	Attach                 *AttachConfig
	Managed                *ManagedSessionConfig
	PayloadCrypto          *PayloadCrypto
	EndpointIdentity       *WebTTYEndpointIdentity
	ExpectedServerIdentity *WebTTYEndpointIdentityPublic
	ClientCredential       []byte
	ClientPrincipalID      string
	ClientDeviceID         string
	ClientBrowserID        string
	EnvVars                []string
	Workdir                *string
	Username               *string
	CmdArgs                []string
	AuthToken              *string
	TLSConfig              *tls.Config
	MaxMessageSize         *int64
	ReadBufferSize         *int
	WriteBufferSize        *int
	OpenDeadline           *time.Duration
	CloseDeadline          *time.Duration
	HeartbeatInterval      *time.Duration
	Logger                 *slog.Logger
}

type ClientSessionStream string

const (
	ClientSessionStdout ClientSessionStream = "stdout"
	ClientSessionStderr ClientSessionStream = "stderr"
)

type ClientSessionEvent struct {
	Stream ClientSessionStream
	Data   []byte
}

type clientSessionResult struct {
	exitCode int
	err      error
}

type ClientSession struct {
	cryptoSuite        CryptoSuite
	runtime            *clientRuntime
	loopCancel         context.CancelFunc
	doneRead           chan struct{}
	readDone           chan struct{}
	done               chan struct{}
	events             chan ClientSessionEvent
	closeTransportOnce sync.Once
	finalizeOnce       sync.Once
	loopWG             sync.WaitGroup
	stdinMu            sync.Mutex
	stdinClosed        bool
	resultMu           sync.Mutex
	closeResult        *clientSessionResult
	result             clientSessionResult
	resultReady        bool
	streamEOS          map[ClientSessionStream]bool
}

// CryptoSuite reports the authenticated suite of an opened endpoint session.
func (s *ClientSession) CryptoSuite() (CryptoSuite, bool) {
	if s == nil || s.cryptoSuite.ID == 0 {
		return CryptoSuite{}, false
	}
	return s.cryptoSuite, true
}

func (cfg *ClientConfig) sessionConfig() *SessionConfig {
	if cfg == nil {
		return nil
	}
	return &SessionConfig{
		URL:                    cfg.URL,
		Transport:              cfg.Transport,
		DialContext:            cfg.DialContext,
		DialTLSContext:         cfg.DialTLSContext,
		DialPacketContext:      cfg.DialPacketContext,
		Interactive:            cfg.Interactive,
		AllocateTTY:            cfg.AllocateTTY,
		SendHeartbeat:          cfg.SendHeartbeat,
		Attach:                 cloneAttachConfig(cfg.Attach),
		Managed:                cloneManagedSessionConfig(cfg.Managed),
		CryptoPolicy:           cfg.CryptoPolicy.clone(),
		Keyrings:               cfg.Keyrings.clone(),
		PayloadCrypto:          clonePayloadCrypto(cfg.PayloadCrypto),
		EndpointIdentity:       cloneWebTTYEndpointIdentity(cfg.EndpointIdentity),
		ExpectedServerIdentity: cloneWebTTYEndpointIdentityPublic(cfg.ExpectedServerIdentity),
		ClientCredential:       append([]byte(nil), cfg.ClientCredential...),
		ClientPrincipalID:      cfg.ClientPrincipalID,
		ClientDeviceID:         cfg.ClientDeviceID,
		ClientBrowserID:        cfg.ClientBrowserID,
		EnvVars:                append([]string(nil), cfg.EnvVars...),
		Workdir:                cloneValuePtr(cfg.Workdir),
		Username:               cloneValuePtr(cfg.Username),
		CmdArgs:                append([]string(nil), cfg.CmdArgs...),
		AuthToken:              cloneValuePtr(cfg.AuthToken),
		TLSConfig:              cloneTLSConfig(cfg.TLSConfig),
		MaxMessageSize:         cloneValuePtr(cfg.MaxMessageSize),
		ReadBufferSize:         cloneValuePtr(cfg.ReadBufferSize),
		WriteBufferSize:        cloneValuePtr(cfg.WriteBufferSize),
		OpenDeadline:           cloneValuePtr(cfg.OpenDeadline),
		CloseDeadline:          cloneValuePtr(cfg.CloseDeadline),
		HeartbeatInterval:      cloneValuePtr(cfg.HeartbeatInterval),
		Logger:                 cfg.Logger,
	}
}

func (cfg *SessionConfig) clientConfig() *ClientConfig {
	if cfg == nil {
		return nil
	}
	return &ClientConfig{
		URL:                    cfg.URL,
		Transport:              cfg.Transport,
		DialContext:            cfg.DialContext,
		DialTLSContext:         cfg.DialTLSContext,
		DialPacketContext:      cfg.DialPacketContext,
		Interactive:            cfg.Interactive,
		AllocateTTY:            cfg.AllocateTTY,
		SendHeartbeat:          cfg.SendHeartbeat,
		Attach:                 cloneAttachConfig(cfg.Attach),
		Managed:                cloneManagedSessionConfig(cfg.Managed),
		CryptoPolicy:           cfg.CryptoPolicy.clone(),
		Keyrings:               cfg.Keyrings.clone(),
		PayloadCrypto:          clonePayloadCrypto(cfg.PayloadCrypto),
		EndpointIdentity:       cloneWebTTYEndpointIdentity(cfg.EndpointIdentity),
		ExpectedServerIdentity: cloneWebTTYEndpointIdentityPublic(cfg.ExpectedServerIdentity),
		ClientCredential:       append([]byte(nil), cfg.ClientCredential...),
		ClientPrincipalID:      cfg.ClientPrincipalID,
		ClientDeviceID:         cfg.ClientDeviceID,
		ClientBrowserID:        cfg.ClientBrowserID,
		EnvVars:                append([]string(nil), cfg.EnvVars...),
		Workdir:                cloneValuePtr(cfg.Workdir),
		Username:               cloneValuePtr(cfg.Username),
		CmdArgs:                append([]string(nil), cfg.CmdArgs...),
		AuthToken:              cloneValuePtr(cfg.AuthToken),
		TLSConfig:              cloneTLSConfig(cfg.TLSConfig),
		MaxMessageSize:         cloneValuePtr(cfg.MaxMessageSize),
		ReadBufferSize:         cloneValuePtr(cfg.ReadBufferSize),
		WriteBufferSize:        cloneValuePtr(cfg.WriteBufferSize),
		OpenDeadline:           cloneValuePtr(cfg.OpenDeadline),
		CloseDeadline:          cloneValuePtr(cfg.CloseDeadline),
		HeartbeatInterval:      cloneValuePtr(cfg.HeartbeatInterval),
		Logger:                 cfg.Logger,
	}
}

func resolveSessionConfig(cfg *SessionConfig) (*SessionConfig, error) {
	cfg = cloneSessionConfig(cfg)
	if err := cfg.CryptoPolicy.Validate(); err != nil {
		return nil, err
	}
	if cfg.PayloadCrypto != nil && cfg.PayloadCrypto.SessionKeyGrant != nil && cfg.Attach == nil {
		if cfg.ExpectedServerIdentity == nil {
			return nil, fmt.Errorf("WebTTY E2E requires a known server endpoint identity")
		}
		if cfg.EndpointIdentity == nil {
			return nil, fmt.Errorf("WebTTY E2E requires a client endpoint identity")
		}
	}
	if cfg.URL == "" {
		cfg.URL = "ws://127.0.0.1:8080"
	}
	if cfg.MaxMessageSize == nil {
		value := defaultMaxMessageSize
		cfg.MaxMessageSize = &value
	}
	if cfg.ReadBufferSize == nil {
		value := defaultReadBufferSize
		cfg.ReadBufferSize = &value
	}
	if cfg.WriteBufferSize == nil {
		value := defaultWriteBufferSize
		cfg.WriteBufferSize = &value
	}
	if cfg.OpenDeadline == nil {
		value := defaultClientOpenDeadline
		cfg.OpenDeadline = &value
	}
	if cfg.CloseDeadline == nil {
		value := defaultClientCloseDeadline
		cfg.CloseDeadline = &value
	}
	if cfg.HeartbeatInterval == nil {
		value := defaultHeartbeatInterval
		cfg.HeartbeatInterval = &value
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	return cfg, nil
}

func OpenClientSession(ctx context.Context, cfg *SessionConfig) (*ClientSession, error) {
	resolved, err := resolveSessionConfig(cfg)
	if err != nil {
		return nil, err
	}
	endpoint, err := resolveWebTTYEndpointWithTransport(resolved.URL, resolved.Transport)
	if err != nil {
		return nil, err
	}
	if err := validateFIPSWebTTYTransport(endpoint.Transport); err != nil {
		return nil, err
	}
	if err := validateFIPSWebTTYClientConfig(resolved, resolved.TLSConfig); err != nil {
		return nil, err
	}
	if err := prepareManagedSession(resolved, endpoint); err != nil {
		return nil, err
	}
	conn, err := dialWebTTYMessageConn(ctx, resolved, endpoint)
	if err != nil {
		return nil, err
	}
	runtimeCfg := resolved.clientConfig()
	if *resolved.MaxMessageSize > 0 {
		conn.SetReadLimit(*resolved.MaxMessageSize)
	}
	runtime := &clientRuntime{
		ctx:      ctx,
		conn:     conn,
		cfg:      runtimeCfg,
		logger:   runtimeCfg.Logger.With("component", "webtty.client"),
		logProto: stringsEqualFoldTrimmed(rstream.Channel, "dev"),
	}
	hello, err := runtime.clientHello(endpoint.Transport)
	if err != nil {
		runtime.closeConn()
		return nil, err
	}
	if hello != nil {
		if err := runtime.writeMessage(ctx, &pb.Message{Payload: &pb.Message_ClientHello{ClientHello: hello}}); err != nil {
			runtime.closeConn()
			return nil, fmt.Errorf("failed to send WebTTY client hello: %w", err)
		}
	}
	doneRead := make(chan struct{})
	readDone := make(chan struct{})
	readEvents := make(chan clientEvent, 1)
	go func() {
		defer close(readDone)
		runtime.readLoop(doneRead, readEvents)
	}()
	opened := false
	defer func() {
		if opened {
			return
		}
		close(doneRead)
		runtime.closeConn()
		<-readDone
	}()
	var serverHello *pb.ServerHello
	if runtime.cfg.ExpectedServerIdentity != nil || runtime.offer != nil {
		event, err := waitForClientEvent(ctx, runtime.cfg.OpenDeadline, readEvents)
		if err != nil {
			return nil, err
		}
		msg := event.msg
		if protocolError := msg.GetProtocolError(); protocolError != nil {
			return nil, webTTYProtocolError(protocolError)
		}
		if msg == nil || msg.GetServerHello() == nil {
			return nil, fmt.Errorf("%w: expected WebTTY server hello", errClientUnexpected)
		}
		serverHello = msg.GetServerHello()
		if err := runtime.acceptSelection(serverHello, time.Now()); err != nil {
			return nil, err
		}
		if err := runtime.verifyServerHello(serverHello, endpoint.Transport); err != nil {
			return nil, err
		}
		if err := runtime.prepareGrant(serverHello, time.Now()); err != nil {
			return nil, err
		}
	}
	handshakeMessage, err := runtime.buildHandshakeMessage(endpoint.Transport, serverHello)
	if err != nil {
		return nil, err
	}
	if err := runtime.writeMessage(ctx, handshakeMessage); err != nil {
		return nil, fmt.Errorf("failed to send WebTTY handshake message: %w", err)
	}
	if err := runtime.waitForOpen(ctx, readEvents); err != nil {
		return nil, err
	}
	loopCtx, loopCancel := context.WithCancel(ctx)
	session := &ClientSession{
		runtime:    runtime,
		loopCancel: loopCancel,
		doneRead:   doneRead,
		readDone:   readDone,
		done:       make(chan struct{}),
		events:     make(chan ClientSessionEvent, 128),
	}
	if serverHello != nil && handshakeMessage.GetOpen().GetClientProof() != nil && handshakeMessage.GetOpen().GetSessionKeyGrant() != nil {
		session.cryptoSuite, _ = runtime.cfg.CryptoPolicy.checkIdentity(runtime.cfg.ExpectedServerIdentity)
	}
	loopErrCh := make(chan error, 1)
	loopCount := 2
	if resolved.SendHeartbeat {
		loopCount++
	}
	session.loopWG.Add(loopCount)
	go session.runOwnedLoop(func() { session.run(loopCtx, readEvents, loopErrCh) })
	if resolved.SendHeartbeat {
		go session.runOwnedLoop(func() { runtime.heartbeatLoop(loopCtx, loopErrCh) })
	}
	go session.runOwnedLoop(func() {
		select {
		case <-ctx.Done():
			session.requestClose(-1, ctx.Err(), true)
		case <-session.done:
		}
	})
	opened = true
	return session, nil
}

func webSocketTransport(cfg *SessionConfig, endpoint *clientEndpoint) (wsdial.Connect, error) {
	if endpoint.RequiresCustomDial {
		if cfg.DialContext == nil {
			return nil, fmt.Errorf("websocket url scheme %q requires a custom dialer", "rstrm")
		}
		return cfg.DialContext, nil
	}
	secure := strings.HasPrefix(endpoint.URL, "wss://")
	if secure && cfg.DialTLSContext != nil {
		return cfg.DialTLSContext, nil
	}
	// An external URL has its own HTTP(S) policy, independent of Engine credentials.
	return func(ctx context.Context, _ string, addr string) (net.Conn, error) {
		proxyHTTP, proxySOCKS5, err := wsdial.Environment(addr, secure)
		if err != nil {
			return nil, err
		}
		transport := &rstream.Transport{ProxyHTTP: proxyHTTP, ProxySOCKS5: proxySOCKS5}
		var tlsCfg *tls.Config
		if secure {
			tlsCfg = cloneTLSConfig(cfg.TLSConfig)
			if tlsCfg == nil {
				tlsCfg = &tls.Config{}
			}
			if tlsCfg.ServerName == "" {
				tlsCfg.ServerName = endpointTLSServerName(addr)
			}
		}
		return transport.Dial(ctx, addr, tlsCfg)
	}, nil
}

func dialWebTTYMessageConn(ctx context.Context, cfg *SessionConfig, endpoint *clientEndpoint) (messageConn, error) {
	if endpoint.Transport == WebTTYTransportPlain {
		return dialPlainWebTTYMessageConn(ctx, cfg, endpoint)
	}
	if endpoint.Transport == WebTTYTransportWebTransport {
		return dialWebTransportWebTTYMessageConn(ctx, cfg, endpoint)
	}
	connect, err := webSocketTransport(cfg, endpoint)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	header := http.Header{}
	if cfg.AuthToken != nil && strings.TrimSpace(*cfg.AuthToken) != "" {
		header.Set("Authorization", "Bearer "+strings.TrimSpace(*cfg.AuthToken))
	}
	conn, resp, err := wsdial.Dial(ctx, endpoint.URL, header, connect, *cfg.ReadBufferSize, *cfg.WriteBufferSize)
	if err != nil {
		if resp != nil {
			statusCode := resp.StatusCode
			_ = resp.Body.Close()
			return nil, fmt.Errorf("websocket dial failed with status %d", statusCode)
		}
		return nil, fmt.Errorf("websocket dial failed: %w", err)
	}
	return conn, nil
}

func dialPlainWebTTYMessageConn(ctx context.Context, cfg *SessionConfig, endpoint *clientEndpoint) (messageConn, error) {
	if cfg.AuthToken != nil && strings.TrimSpace(*cfg.AuthToken) != "" {
		return nil, fmt.Errorf("plain WebTTY transport does not support HTTP bearer tokens")
	}
	dialContext := cfg.DialContext
	if endpoint.RequiresCustomDial {
		if dialContext == nil {
			return nil, fmt.Errorf("plain rstrm WebTTY transport requires a custom dialer")
		}
	} else if dialContext == nil {
		dialer := &net.Dialer{}
		dialContext = dialer.DialContext
	}
	conn, err := dialContext(ctx, "tcp", endpoint.Address)
	if err != nil {
		return nil, fmt.Errorf("plain WebTTY dial failed: %w", err)
	}
	if endpoint.TLS {
		tlsConfig := cloneTLSConfigWithWebTTYDefaults(cfg.TLSConfig)
		if strings.TrimSpace(tlsConfig.ServerName) == "" {
			tlsConfig.ServerName = endpointTLSServerName(endpoint.Address)
		}
		tlsConn := tls.Client(conn, tlsConfig)
		if err := tlsConn.HandshakeContext(ctx); err != nil {
			_ = conn.Close()
			return nil, fmt.Errorf("plain WebTTY TLS handshake failed: %w", err)
		}
		conn = tlsConn
	}
	return newPlainMessageConn(conn), nil
}

func dialWebTransportWebTTYMessageConn(ctx context.Context, cfg *SessionConfig, endpoint *clientEndpoint) (messageConn, error) {
	tlsConfig := cloneTLSConfigWithWebTTYDefaults(cfg.TLSConfig)
	tlsConfig.NextProtos = ensureTLSNextProto(tlsConfig.NextProtos, http3.NextProtoH3)
	if strings.TrimSpace(tlsConfig.ServerName) == "" {
		tlsConfig.ServerName = webTransportTLSServerName(endpoint.URL)
	}
	header := http.Header{}
	if cfg.AuthToken != nil && strings.TrimSpace(*cfg.AuthToken) != "" {
		header.Set("Authorization", "Bearer "+strings.TrimSpace(*cfg.AuthToken))
	}
	dialer := &webtransport.Dialer{
		TLSClientConfig: tlsConfig,
		QUICConfig:      webTransportClientQUICConfig(endpoint.RequiresCustomDial),
	}
	if endpoint.RequiresCustomDial {
		if cfg.DialPacketContext == nil {
			return nil, fmt.Errorf("WebTransport rstrm WebTTY transport requires a custom packet dialer")
		}
		dialer.DialAddr = func(ctx context.Context, addr string, tlsCfg *tls.Config, quicCfg *quic.Config) (*quic.Conn, error) {
			pc, remoteAddr, err := cfg.DialPacketContext(ctx, addr)
			if err != nil {
				return nil, err
			}
			qconn, err := quic.DialEarly(ctx, pc, remoteAddr, tlsCfg, quicCfg)
			if err != nil {
				_ = pc.Close()
				return nil, err
			}
			go func() {
				<-qconn.Context().Done()
				_ = pc.Close()
			}()
			return qconn, nil
		}
	}
	resp, session, err := dialer.Dial(ctx, endpoint.URL, header)
	if err != nil {
		if resp != nil {
			statusCode := resp.StatusCode
			_ = resp.Body.Close()
			return nil, fmt.Errorf("WebTransport dial failed with status %d", statusCode)
		}
		return nil, fmt.Errorf("WebTransport dial failed: %w", err)
	}
	stream, err := session.OpenStreamSync(ctx)
	if err != nil {
		_ = session.CloseWithError(0, "stream open failed")
		return nil, fmt.Errorf("WebTransport stream open failed: %w", err)
	}
	return newWebTransportMessageConn(session, stream), nil
}

func webTransportClientQUICConfig(tunneled bool) *quic.Config {
	cfg := &quic.Config{
		EnableDatagrams:                  true,
		EnableStreamResetPartialDelivery: true,
	}
	if tunneled {
		cfg.InitialPacketSize = tunneledWebTransportInitialPacketSize
		cfg.DisablePathMTUDiscovery = true
	}
	return cfg
}

func endpointTLSServerName(address string) string {
	host, _, err := net.SplitHostPort(address)
	if err == nil {
		return host
	}
	return address
}

func webTransportTLSServerName(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || strings.TrimSpace(u.Hostname()) == "" {
		return ""
	}
	return u.Hostname()
}

func cloneTLSConfig(cfg *tls.Config) *tls.Config {
	if cfg == nil {
		return nil
	}
	return cfg.Clone()
}

func cloneAttachConfig(cfg *AttachConfig) *AttachConfig {
	if cfg == nil {
		return nil
	}
	cloned := *cfg
	cloned.AttachGrant = cloneBytes(cfg.AttachGrant)
	cloned.Capabilities = append([]AttachCapability(nil), cfg.Capabilities...)
	return &cloned
}

func cloneValuePtr[T any](value *T) *T {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

func clonePayloadCrypto(value *PayloadCrypto) *PayloadCrypto {
	if value == nil {
		return nil
	}
	cloned := *value
	cloned.Capabilities = append([]OpenCapability(nil), value.Capabilities...)
	cloned.SessionKeyGrant = sessionKeyGrantFromProto(sessionKeyGrantToProto(value.SessionKeyGrant))
	return &cloned
}

func cloneWebTTYEndpointIdentity(value *WebTTYEndpointIdentity) *WebTTYEndpointIdentity {
	if value == nil {
		return nil
	}
	return &WebTTYEndpointIdentity{
		Encryption: E2EIdentity{KeyEnvelopeSuite: value.Encryption.KeyEnvelopeSuite, KeyID: cloneBytes(value.Encryption.KeyID), PublicKey: cloneBytes(value.Encryption.PublicKey), PrivateKey: cloneBytes(value.Encryption.PrivateKey)},
		Signing:    WebTTYSigningIdentity{KeyID: cloneBytes(value.Signing.KeyID), PublicKey: cloneBytes(value.Signing.PublicKey), PrivateKey: cloneBytes(value.Signing.PrivateKey)},
	}
}

func cloneWebTTYEndpointIdentityPublic(value *WebTTYEndpointIdentityPublic) *WebTTYEndpointIdentityPublic {
	if value == nil {
		return nil
	}
	return &WebTTYEndpointIdentityPublic{
		KeyEnvelopeSuite:    value.KeyEnvelopeSuite,
		EncryptionKeyID:     cloneBytes(value.EncryptionKeyID),
		EncryptionPublicKey: cloneBytes(value.EncryptionPublicKey),
		SigningKeyID:        cloneBytes(value.SigningKeyID),
		SigningPublicKey:    cloneBytes(value.SigningPublicKey),
	}
}

func cloneSessionConfig(value *SessionConfig) *SessionConfig {
	if value == nil {
		return &SessionConfig{}
	}
	cloned := *value
	cloned.Attach = cloneAttachConfig(value.Attach)
	cloned.Managed = cloneManagedSessionConfig(value.Managed)
	cloned.CryptoPolicy = value.CryptoPolicy.clone()
	cloned.Keyrings = value.Keyrings.clone()
	cloned.PayloadCrypto = clonePayloadCrypto(value.PayloadCrypto)
	cloned.EndpointIdentity = cloneWebTTYEndpointIdentity(value.EndpointIdentity)
	cloned.ExpectedServerIdentity = cloneWebTTYEndpointIdentityPublic(value.ExpectedServerIdentity)
	cloned.ClientCredential = cloneBytes(value.ClientCredential)
	cloned.EnvVars = append([]string(nil), value.EnvVars...)
	cloned.Workdir = cloneValuePtr(value.Workdir)
	cloned.Username = cloneValuePtr(value.Username)
	cloned.CmdArgs = append([]string(nil), value.CmdArgs...)
	cloned.AuthToken = cloneValuePtr(value.AuthToken)
	cloned.TLSConfig = cloneTLSConfig(value.TLSConfig)
	cloned.MaxMessageSize = cloneValuePtr(value.MaxMessageSize)
	cloned.ReadBufferSize = cloneValuePtr(value.ReadBufferSize)
	cloned.WriteBufferSize = cloneValuePtr(value.WriteBufferSize)
	cloned.OpenDeadline = cloneValuePtr(value.OpenDeadline)
	cloned.CloseDeadline = cloneValuePtr(value.CloseDeadline)
	cloned.HeartbeatInterval = cloneValuePtr(value.HeartbeatInterval)
	return &cloned
}

func cloneClientConfig(value *ClientConfig) *ClientConfig {
	if value == nil {
		return &ClientConfig{}
	}
	cloned := *value
	cloned.Attach = cloneAttachConfig(value.Attach)
	cloned.Managed = cloneManagedSessionConfig(value.Managed)
	cloned.CryptoPolicy = value.CryptoPolicy.clone()
	cloned.Keyrings = value.Keyrings.clone()
	cloned.PayloadCrypto = clonePayloadCrypto(value.PayloadCrypto)
	cloned.EndpointIdentity = cloneWebTTYEndpointIdentity(value.EndpointIdentity)
	cloned.ExpectedServerIdentity = cloneWebTTYEndpointIdentityPublic(value.ExpectedServerIdentity)
	cloned.ClientCredential = cloneBytes(value.ClientCredential)
	cloned.EnvVars = append([]string(nil), value.EnvVars...)
	cloned.Workdir = cloneValuePtr(value.Workdir)
	cloned.Username = cloneValuePtr(value.Username)
	cloned.CmdArgs = append([]string(nil), value.CmdArgs...)
	cloned.AuthToken = cloneValuePtr(value.AuthToken)
	cloned.TLSConfig = cloneTLSConfig(value.TLSConfig)
	cloned.MaxMessageSize = cloneValuePtr(value.MaxMessageSize)
	cloned.ReadBufferSize = cloneValuePtr(value.ReadBufferSize)
	cloned.WriteBufferSize = cloneValuePtr(value.WriteBufferSize)
	cloned.OpenDeadline = cloneValuePtr(value.OpenDeadline)
	cloned.CloseDeadline = cloneValuePtr(value.CloseDeadline)
	cloned.HeartbeatInterval = cloneValuePtr(value.HeartbeatInterval)
	return &cloned
}

func cloneTLSConfigWithWebTTYDefaults(cfg *tls.Config) *tls.Config {
	tlsConfig := cloneTLSConfig(cfg)
	if tlsConfig == nil {
		return &tls.Config{MinVersion: tls.VersionTLS13}
	}
	if tlsConfig.MinVersion == 0 || tlsConfig.MinVersion < tls.VersionTLS13 {
		tlsConfig.MinVersion = tls.VersionTLS13
	}
	return tlsConfig
}

func ensureTLSNextProto(values []string, proto string) []string {
	for _, value := range values {
		if value == proto {
			return values
		}
	}
	return append(append([]string(nil), values...), proto)
}

func (s *ClientSession) Events() <-chan ClientSessionEvent { return s.events }

// ManagedSessionID returns the confirmed detached execution ID or the attached
// session ID. It is empty for a direct or ordinary connection-bound command.
func (s *ClientSession) ManagedSessionID() string {
	if s == nil || s.runtime == nil {
		return ""
	}
	return s.runtime.managedSessionID
}

// CanTerminate reports native and configured Engine support, not current control authority.
func (s *ClientSession) CanTerminate() bool {
	return s != nil && s.runtime != nil && s.runtime.canTerminate
}

// RequestTermination sends an explicit stop request without disconnecting.
// Only Wait returning a native result confirms process completion. Keep draining Events.
// Earlier writes finish before the stop frame within the caller/CloseDeadline budget.
// Cancelling an in-flight write closes the transport because a partial frame cannot be retried.
func (s *ClientSession) RequestTermination(ctx context.Context) error {
	if !s.CanTerminate() {
		return ErrTerminationUnsupported
	}
	select {
	case <-s.done:
		_, err := s.Wait()
		return err
	default:
	}
	return s.runtime.writeTermination(ctx)
}

func (s *ClientSession) Wait() (int, error) {
	if s == nil || s.done == nil {
		return -1, io.EOF
	}
	<-s.done
	s.loopWG.Wait()
	if s.readDone != nil {
		<-s.readDone
	}
	s.resultMu.Lock()
	defer s.resultMu.Unlock()
	if !s.resultReady {
		return -1, io.EOF
	}
	return s.result.exitCode, s.result.err
}

func (s *ClientSession) SendInput(data []byte) error {
	return s.SendInputContext(context.Background(), data)
}

func (s *ClientSession) SendInputContext(ctx context.Context, data []byte) error {
	if len(data) == 0 {
		return nil
	}
	s.stdinMu.Lock()
	defer s.stdinMu.Unlock()
	if s.stdinClosed {
		return fmt.Errorf("WebTTY stdin is already closed")
	}
	msg, err := s.runtime.stdinDataMessage(ctx, data)
	if err != nil {
		return err
	}
	return s.runtime.writeStdinMessage(ctx, msg)
}

func (s *ClientSession) SendText(text string) error {
	if text == "" {
		return nil
	}
	return s.SendInput([]byte(text))
}

func (s *ClientSession) SendEOF() error {
	s.stdinMu.Lock()
	defer s.stdinMu.Unlock()
	if s.stdinClosed {
		return nil
	}
	s.stdinClosed = true
	return s.runtime.writeStdinMessage(s.runtime.ctx, &pb.Message{
		Payload: &pb.Message_Data{
			Data: &pb.Data{Type: pb.Data_TYPE_STDIN, Payload: &pb.Data_Eos{Eos: &pb.EndOfStream{}}},
		},
	})
}

func (s *ClientSession) Resize(rows, cols int) error {
	if rows <= 0 || cols <= 0 {
		return nil
	}
	return s.runtime.writeMessage(s.runtime.ctx, &pb.Message{
		Payload: &pb.Message_Parameter{
			Parameter: &pb.Parameter{
				Parameter: &pb.Parameter_TerminalSize{
					TerminalSize: &pb.TerminalSize{Row: uint32(rows), Col: uint32(cols)},
				},
			},
		},
	})
}

func (s *ClientSession) Close() error {
	s.requestClose(-1, nil, false)
	_, _ = s.Wait()
	return nil
}

// Disconnect finishes a managed reader's transport before releasing it. It
// preserves queued stdin frames, including SendEOF, on an orderly peer close.
// Keep draining Events. The wait is bounded by ctx and CloseDeadline (5s by
// default); a timeout forces Close and does not confirm delivery or process exit.
// Close remains the immediate, unconditional reader release operation.
func (s *ClientSession) Disconnect(ctx context.Context) error {
	if s.ManagedSessionID() == "" {
		return fmt.Errorf("orderly disconnect requires a managed WebTTY reader")
	}
	ctx, cancel := context.WithDeadline(ctx, s.runtime.closeWriteDeadline())
	defer cancel()
	defer s.Close()
	if err := ctx.Err(); err != nil {
		return err
	}
	cancelled := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		defer close(cancelled)
		_ = s.runtime.conn.Close()
	})
	defer func() {
		if !stop() {
			<-cancelled
		}
	}()
	if err := s.runtime.writeMu.Lock(ctx); err != nil {
		return err
	}
	if !s.runtime.closing.Swap(true) {
		deadline, _ := ctx.Deadline()
		err := s.runtime.conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, "reader disconnected"), deadline)
		s.runtime.writeMu.Unlock()
		if err != nil {
			return err
		}
	} else {
		s.runtime.writeMu.Unlock()
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-s.done:
		_, err := s.Wait()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var sessionError *webtransport.SessionError
		if errors.Is(err, io.EOF) || websocket.IsCloseError(err, websocket.CloseNormalClosure) || (errors.As(err, &sessionError) && sessionError.Remote && sessionError.ErrorCode == 0) {
			return nil
		}
		return err
	}
}

func (s *ClientSession) CloseWithError(err error) error {
	s.requestClose(-1, err, true)
	_, _ = s.Wait()
	return nil
}

func (s *ClientSession) runOwnedLoop(loop func()) {
	defer s.loopWG.Done()
	loop()
}

func (s *ClientSession) run(ctx context.Context, readEvents <-chan clientEvent, loopErrCh <-chan error) {
	for {
		select {
		case <-ctx.Done():
			s.finalize(-1, ctx.Err())
			return
		case event, ok := <-readEvents:
			if !ok {
				s.finalize(-1, io.EOF)
				return
			}
			if event.err != nil {
				s.finalize(-1, event.err)
				return
			}
			if event.msg == nil {
				s.finalize(-1, errClientProtocol)
				return
			}
			switch payload := event.msg.Payload.(type) {
			case *pb.Message_Data:
				sessionEvent, ok, err := s.decodeEvent(ctx, payload.Data)
				if err != nil {
					s.finalize(-1, err)
					return
				}
				if !ok {
					continue
				}
				select {
				case s.events <- sessionEvent:
				case <-ctx.Done():
					s.finalize(-1, ctx.Err())
					return
				}
			case *pb.Message_Close:
				if payload.Close == nil {
					s.finalize(-1, errClientProtocol)
					return
				}
				s.finalize(int(payload.Close.ReturnCode), nil)
				return
			case *pb.Message_Heartbeat:
			case *pb.Message_Error:
				if payload.Error != nil && stringsTrimSpace(payload.Error.Msg) != "" {
					msg := stringsTrimSpace(payload.Error.Msg)
					s.finalize(-1, fmt.Errorf("%w: %s", errClientServer, msg))
				} else {
					s.finalize(-1, errClientServer)
				}
				return
			case *pb.Message_ProtocolError:
				s.finalize(-1, webTTYProtocolError(payload.ProtocolError))
				return
			default:
				s.finalize(-1, fmt.Errorf("%w: %T", errClientUnexpected, payload))
				return
			}
		case err := <-loopErrCh:
			if err != nil {
				s.finalize(-1, err)
				return
			}
		}
	}
}

func (s *ClientSession) decodeEvent(ctx context.Context, data *pb.Data) (ClientSessionEvent, bool, error) {
	if data == nil {
		return ClientSessionEvent{}, false, fmt.Errorf("received empty data message")
	}
	var stream ClientSessionStream
	switch data.Type {
	case pb.Data_TYPE_STDOUT:
		stream = ClientSessionStdout
	case pb.Data_TYPE_STDERR:
		stream = ClientSessionStderr
	default:
		return ClientSessionEvent{}, false, fmt.Errorf("unexpected data stream type: %v", data.Type)
	}
	if s.streamEOS == nil {
		s.streamEOS = make(map[ClientSessionStream]bool, 2)
	}
	if _, eos := data.Payload.(*pb.Data_Eos); eos {
		if s.streamEOS[stream] {
			return ClientSessionEvent{}, false, fmt.Errorf("received duplicate WebTTY %s end of stream", stream)
		}
		s.streamEOS[stream] = true
		return ClientSessionEvent{}, false, nil
	}
	if s.streamEOS[stream] {
		return ClientSessionEvent{}, false, fmt.Errorf("received WebTTY %s data after end of stream", stream)
	}
	return s.runtime.decodeClientSessionEvent(ctx, data)
}

func (s *ClientSession) requestClose(exitCode int, err error, sendError bool) {
	if err == nil {
		err = ErrSessionDisconnected
	}
	s.closeTransportOnce.Do(func() {
		s.resultMu.Lock()
		s.closeResult = &clientSessionResult{exitCode: exitCode, err: err}
		s.resultMu.Unlock()
		s.loopCancel()
		if sendError && err != nil {
			_ = s.runtime.sendClientError(err)
		}
		s.runtime.closeConn()
	})
}

func (s *ClientSession) finalize(exitCode int, err error) {
	s.finalizeOnce.Do(func() {
		s.loopCancel()
		close(s.doneRead)
		if s.runtime != nil {
			s.runtime.closeConn()
		}
		result := clientSessionResult{exitCode: exitCode, err: err}
		s.resultMu.Lock()
		if err != nil && s.closeResult != nil {
			result = *s.closeResult
		}
		s.result = result
		s.resultReady = true
		s.resultMu.Unlock()
		close(s.events)
		close(s.done)
	})
}

func decodeClientSessionEvent(data *pb.Data) (ClientSessionEvent, bool, error) {
	return (&clientRuntime{cfg: &ClientConfig{}}).decodeClientSessionEvent(context.Background(), data)
}

func stringsEqualFoldTrimmed(value, target string) bool {
	return stringsTrimSpaceFold(value) == stringsTrimSpaceFold(target)
}

func stringsTrimSpaceFold(value string) string {
	return strings.ToLower(stringsTrimSpace(value))
}

func stringsTrimSpace(value string) string {
	return strings.TrimSpace(value)
}
