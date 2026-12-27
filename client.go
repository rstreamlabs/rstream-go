// See LICENSE file in the project root for license information.

package rstream

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"uuid"

	"github.com/rstreamlabs/rstream-go/internal/contextsync"
	"github.com/rstreamlabs/rstream-go/internal/fipsprofile"
	"github.com/rstreamlabs/rstream-go/pb"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

type Client struct {
	Transport          Dialer
	TLSClientConfig    *tls.Config
	EngineURL          *string
	MTLSAPIURL         string
	Token              *string
	NoToken            *bool
	ZeroRTT            *bool
	transportMu        sync.Mutex
	apiMu              sync.Mutex
	apiTransport       *http.Transport
	discoveryTransport *http.Transport
	apiDiscovery       engineAPIDiscovery
	apiHTTP3           *apiHTTP3Transport
	discoveryHTTP3     *apiHTTP3Transport
	closeOnce          sync.Once
	closeErr           error
	closed             atomic.Bool
	ownsTransport      bool
	dialMu             sync.Mutex
	dialCancels        map[uint64]context.CancelFunc
	nextDialID         uint64
}

type Config struct {
	EnableHeartbeat   *bool
	HeartbeatInterval *time.Duration
	CloseTimeout      *time.Duration
}

type ControlChannel interface {
	// CreateTunnel waits up to 30 seconds for the Engine when ctx has no deadline.
	// If the response is lost, the Engine may already have allocated the tunnel.
	// An owner replacing that attempt can release its allocations by closing
	// the control channel. Closing a shared channel also affects its other tunnels.
	CreateTunnel(ctx context.Context, props TunnelProperties) (Tunnel, error)
	Close() error
	Done() <-chan error
	Err() error
	ServerDetails() *ServerDetails
}

type ClientDetails struct {
	Agent           *string
	Channel         *string
	Version         *string
	OS              *string
	Arch            *string
	Token           *string
	ProtocolVersion *string
}

type ServerDetails struct {
	GuestMethods []string
	Agent        *string
	Channel      *string
	Version      *string
	Plan         *string
	Provider     *string
	Region       *string
	Update       *string
}

func (c *Client) getEngine() (*string, error) {
	if c == nil || c.closed.Load() {
		return nil, net.ErrClosed
	}
	engine := c.EngineURL
	if engine == nil {
		return nil, errors.New("engine URL is required")
	}
	return engine, nil
}

func (c *Client) getClientDetails(engine *string, token *string) (*ClientDetails, error) {
	if token != nil && *token != "" && tlsConfigHasClientCertificate(c.TLSClientConfig) {
		return nil, errors.New("token and mTLS authentication cannot be used together")
	}
	if engine == nil {
		if _, err := c.getEngine(); err != nil {
			return nil, err
		}
	}
	if token == nil {
		if c.Token != nil && *c.Token != "" && tlsConfigHasClientCertificate(c.TLSClientConfig) {
			return nil, errors.New("token and mTLS authentication cannot be used together")
		}
		noToken := c.NoToken
		if noToken == nil {
			noToken = BoolPtr(false)
		}
		if !*noToken && !tlsConfigHasClientCertificate(c.TLSClientConfig) {
			if c.Token != nil {
				token = c.Token
			} else {
				return nil, errors.New("token is required but not configured")
			}
		}
	}
	return getClientDetails(token)
}

func (c *Client) getProxyClientDetails(engine *string, secret *string) (*ClientDetails, error) {
	if engine == nil {
		if _, err := c.getEngine(); err != nil {
			return nil, err
		}
	}
	return getClientDetails(secret)
}

func tlsConfigHasClientCertificate(cfg *tls.Config) bool {
	return cfg != nil && (len(cfg.Certificates) > 0 || cfg.GetClientCertificate != nil)
}

func toServerDetails(details *pb.ServerDetails) *ServerDetails {
	if details == nil {
		return nil
	}
	return &ServerDetails{
		GuestMethods: append([]string(nil), details.GuestMethods...),
		Agent:        stringPtrFromPbValue(details.Agent),
		Channel:      stringPtrFromPbValue(details.Channel),
		Version:      stringPtrFromPbValue(details.Version),
		Plan:         stringPtrFromPbValue(details.Plan),
		Provider:     stringPtrFromPbValue(details.Provider),
		Region:       stringPtrFromPbValue(details.Region),
		Update:       stringPtrFromPbValue(details.Update),
	}
}

func isNilDialer(d Dialer) bool {
	if d == nil {
		return true
	}
	v := reflect.ValueOf(d)
	switch v.Kind() {
	case reflect.Ptr, reflect.Interface, reflect.Slice, reflect.Map, reflect.Func, reflect.Chan:
		return v.IsNil()
	default:
		return false
	}
}

func (c *Client) dialEngine(ctx context.Context, engine *string, nextProtos *[]string) (net.Conn, error) {
	return c.dialEngineWithTransport(ctx, engine, nextProtos, nil)
}

func (c *Client) DialEngineHTTP1(ctx context.Context, addr string) (net.Conn, error) {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return nil, errors.New("engine address is required")
	}
	nextProtos := []string{"http/1.1"}
	return c.dialEngineWithTransportConfig(ctx, &addr, &nextProtos, c.apiDialer(), c.apiTLSConfig(addr))
}

func (c *Client) dialEngineWithTransport(ctx context.Context, engine *string, nextProtos *[]string, override Dialer) (net.Conn, error) {
	return c.dialEngineWithTransportConfig(ctx, engine, nextProtos, override, c.TLSClientConfig)
}

func (c *Client) dialEngineWithTransportConfig(ctx context.Context, engine *string, nextProtos *[]string, override Dialer, clientTLSConfig *tls.Config) (net.Conn, error) {
	if c == nil || c.closed.Load() {
		return nil, net.ErrClosed
	}
	ctx, finishDial, err := c.beginDial(ctx)
	if err != nil {
		return nil, err
	}
	defer finishDial()
	if engine == nil {
		engine, err = c.getEngine()
		if err != nil {
			return nil, err
		}
	}
	transport := override
	if isNilDialer(transport) {
		transport = c.defaultTunnelTransport()
	}
	if err := validateFIPSClient(transport, clientTLSConfig); err != nil {
		return nil, err
	}
	tlsCfg := clientTLSConfig
	if tlsCfg == nil {
		tlsCfg = &tls.Config{}
	} else {
		tlsCfg = tlsCfg.Clone()
	}
	if tlsCfg.ServerName == "" {
		host, _, err := splitHostPort(*engine)
		if err != nil || host == nil {
			return nil, errors.New("failed to extract host from address")
		}
		tlsCfg.ServerName = *host
	}
	if tlsCfg.NextProtos == nil {
		if nextProtos != nil {
			tlsCfg.NextProtos = *nextProtos
		} else {
			tlsCfg.NextProtos = []string{"rstrm/1"}
		}
	}
	return dialWithECH(ctx, transport, *engine, tlsCfg)
}

// Only pending dials belong to this cancellation registry. Established streams
// keep their existing ownership and are not canceled when a dial completes.
func (c *Client) beginDial(parent context.Context) (context.Context, func(), error) {
	c.dialMu.Lock()
	defer c.dialMu.Unlock()
	if c.closed.Load() {
		return nil, nil, net.ErrClosed
	}
	ctx, cancel := context.WithCancel(parent)
	if c.dialCancels == nil {
		c.dialCancels = make(map[uint64]context.CancelFunc)
	}
	c.nextDialID++
	id := c.nextDialID
	c.dialCancels[id] = cancel
	return ctx, func() {
		c.dialMu.Lock()
		delete(c.dialCancels, id)
		c.dialMu.Unlock()
		cancel()
	}, nil
}

// Close cancels pending dials and releases API pools and owned transports. Transports supplied
// through ClientOptions remain caller-owned unless OwnTransport is true. It is safe
// to call concurrently and repeatedly. A closed client cannot be reused.
func (c *Client) Close() error {
	if c == nil {
		return nil
	}
	c.closeOnce.Do(func() {
		c.closed.Store(true)
		c.dialMu.Lock()
		cancels := c.dialCancels
		c.dialCancels = nil
		c.dialMu.Unlock()
		for _, cancel := range cancels {
			cancel()
		}
		c.CloseIdleConnections()
		c.closeErr = c.closeAPIHTTP3Transports()
		c.transportMu.Lock()
		transport := c.Transport
		owned := c.ownsTransport
		c.transportMu.Unlock()
		if closer, ok := transport.(io.Closer); owned && ok {
			c.closeErr = errors.Join(c.closeErr, closer.Close())
		}
	})
	return c.closeErr
}

func (c *Client) defaultTunnelTransport() Dialer {
	c.transportMu.Lock()
	defer c.transportMu.Unlock()
	if c.closed.Load() {
		return closedClientDialer{}
	}
	if isNilDialer(c.Transport) {
		c.Transport = &AutoTransport{}
		c.ownsTransport = true
	}
	return c.Transport
}

type closedClientDialer struct{}

func (closedClientDialer) Dial(context.Context, string, *tls.Config) (net.Conn, error) {
	return nil, net.ErrClosed
}

func selectedTunnelTransport(transport Dialer) Dialer {
	if auto, ok := transport.(*AutoTransport); ok && auto != nil {
		return auto.SelectedTransport()
	}
	return transport
}

func datagramTransport(transport Dialer) (datagramChannelRegistry, DatagramProvider, bool) {
	selected := selectedTunnelTransport(transport)
	registry, registryOK := selected.(datagramChannelRegistry)
	provider, providerOK := selected.(DatagramProvider)
	return registry, provider, registryOK && providerOK
}

type dialType string

const (
	dialTypeProxyReq                  dialType = "proxy_req"
	dialTypeStreamReq                 dialType = "stream_req"
	proxyConnectionDeliveryTimeout             = 5 * time.Second
	proxyConnectionDialAttemptTimeout          = 10 * time.Second
	proxyConnectionDialAttempts                = 2
	proxyConnectionWorkerLimit                 = 64
	proxyConnectionQueueLimit                  = 256
	proxyConnectionResponseQueueLimit          = 256
	defaultCloseTimeout                        = 5 * time.Second
	defaultHeartbeatInterval                   = 5 * time.Second
	minHeartbeatInterval                       = time.Second
	maxHeartbeatInterval                       = 5 * time.Minute
	maxHeartbeatTimeout                        = 15 * time.Minute
	minLegacyHeartbeatWriteTimeout             = time.Minute
)

func (c *Client) dial(ctx context.Context, dialType dialType, raddr Addr, token *string) (net.Conn, error) {
	return c.dialEndpoint(ctx, dialType, nil, raddr, token, nil)
}

func (c *Client) dialEndpoint(ctx context.Context, dialType dialType, endpoint *string, raddr Addr, token *string, transport Dialer) (net.Conn, error) {
	engine := endpoint
	var err error
	if engine == nil {
		engine, err = c.getEngine()
	}
	if err != nil {
		return nil, err
	}
	clientTLSConfig := c.TLSClientConfig
	if endpoint != nil && clientTLSConfig != nil {
		clientTLSConfig = clientTLSConfig.Clone()
		clientTLSConfig.ServerName = ""
	}
	conn, err := c.dialEngineWithTransportConfig(ctx, engine, nil, transport, clientTLSConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to dial engine: %w", err)
	}
	w := bufio.NewWriter(conn)
	r := bufio.NewReader(conn)
	zeroRTT := c.ZeroRTT
	if zeroRTT == nil {
		zeroRTT = BoolPtr(true) // default to true
	}
	var clientDetails *ClientDetails
	var cause error
	if dialType == dialTypeProxyReq {
		clientDetails, cause = c.getProxyClientDetails(engine, token)
	} else {
		clientDetails, cause = c.getClientDetails(engine, token)
	}
	if cause != nil {
		err = fmt.Errorf("failed to get client details: %w", cause)
	}
	if err == nil {
		if dialType == dialTypeProxyReq {
			msg := &pb.Message{
				Payload: &pb.Message_ProxyReq{
					ProxyReq: &pb.ProxyReq{
						ClientDetails: toClientDetailsPb(clientDetails),
						StreamId:      raddr.IdOrName,
						ZeroRtt:       boolPbValueOrNil(zeroRTT),
					},
				},
			}
			if cause := writePbMessage(w, msg); cause != nil {
				err = fmt.Errorf("failed to send ProxyReq: %w", cause)
			}
		} else {
			msg := &pb.Message{
				Payload: &pb.Message_StreamReq{
					StreamReq: &pb.StreamReq{
						ClientDetails: toClientDetailsPb(clientDetails),
						TunnelIdName:  raddr.IdOrName,
						ZeroRtt:       boolPbValueOrNil(zeroRTT),
					},
				},
			}
			if cause := writePbMessage(w, msg); cause != nil {
				err = fmt.Errorf("failed to send StreamReq: %w", cause)
			}
		}
	}
	if err == nil && !*zeroRTT {
		resp, cause := readPbMessage(r)
		if cause != nil {
			err = fmt.Errorf("failed to read response: %w", cause)
		} else {
			if dialType == dialTypeProxyReq {
				proxyRsp, ok := resp.Payload.(*pb.Message_ProxyRsp)
				if !ok {
					err = fmt.Errorf("server did not return a ProxyRsp")
				} else {
					if proxyRsp.ProxyRsp.Error != nil {
						err = newEngineError(proxyRsp.ProxyRsp.Error)
					}
				}
			} else {
				streamRsp, ok := resp.Payload.(*pb.Message_StreamRsp)
				if !ok {
					err = fmt.Errorf("server did not return a StreamRsp")
				} else {
					switch rspPayload := streamRsp.StreamRsp.Payload.(type) {
					case *pb.StreamRsp_Error:
						err = newEngineError(rspPayload.Error)
					case *pb.StreamRsp_StreamId:
					default:
						err = fmt.Errorf("unexpected StreamRsp payload")
					}
				}
			}
		}
		// A framed response and the first application bytes can share one read,
		// especially on multiplexed QUIC streams. Retain only actual read-ahead.
		if err == nil && r.Buffered() > 0 {
			conn = &bufferedReadConn{Conn: conn, reader: r}
		}
	}
	if err != nil {
		conn.Close()
		conn = nil
	}
	return conn, err
}

type bufferedReadConn struct {
	net.Conn
	readMu sync.Mutex
	reader *bufio.Reader
}

func (c *bufferedReadConn) Read(p []byte) (int, error) {
	c.readMu.Lock()
	if c.reader != nil {
		n, err := c.reader.Read(p)
		if c.reader.Buffered() == 0 {
			c.reader = nil
		}
		c.readMu.Unlock()
		return n, err
	}
	c.readMu.Unlock()
	return c.Conn.Read(p)
}

func (c *bufferedReadConn) CloseWrite() error {
	if closer, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return closer.CloseWrite()
	}
	return c.Conn.Close()
}

func (c *bufferedReadConn) Unwrap() net.Conn {
	return c.Conn
}

func (c *Client) Dial(ctx context.Context, raddr Addr) (net.Conn, error) {
	return c.dial(ctx, dialTypeStreamReq, raddr, nil)
}

func (c *Client) PacketDial(ctx context.Context, raddr Addr) (net.PacketConn, error) {
	if FIPSProfileEnabled() {
		return nil, fmt.Errorf("%w; use PacketDialWithProperties for an approved QUIC, HTTP/3, or WebTTY tunnel", fipsprofile.Unavailable("generic datagram dialing"))
	}
	return c.packetDial(ctx, raddr)
}

// PacketDialWithProperties dials a packet tunnel while declaring the expected
// remote tunnel properties. FIPS builds require this explicit declaration and
// accept only the reviewed QUIC, HTTP/3, and WebTTY-over-WebTransport profiles.
// The Engine independently validates the registered tunnel metadata.
func (c *Client) PacketDialWithProperties(ctx context.Context, raddr Addr, props TunnelProperties) (net.PacketConn, error) {
	if FIPSProfileEnabled() {
		if props.Type == nil || *props.Type != TunnelTypeDatagram {
			return nil, fipsprofile.Unavailable("non-datagram packet dialing")
		}
		if err := validateFIPSTunnelProperties(props); err != nil {
			return nil, err
		}
	}
	return c.packetDial(ctx, raddr)
}

func (c *Client) packetDial(ctx context.Context, raddr Addr) (net.PacketConn, error) {
	if conn, ok, err := c.packetDialDatagramChannel(ctx, raddr); ok || err != nil {
		return conn, err
	}
	conn, err := c.Dial(ctx, raddr)
	if err != nil {
		return nil, fmt.Errorf("failed to dial stream: %w", err)
	}
	return PacketConnFromConn(conn, &raddr, PacketModeFramed), nil
}

func tunnelAllowsQUICDatagrams(props TunnelProperties) bool {
	return props.DatagramGuaranteedDelivery == nil || !*props.DatagramGuaranteedDelivery
}

func (c *Client) packetDialDatagramChannel(ctx context.Context, raddr Addr) (packet net.PacketConn, available bool, err error) {
	ctx, finishDial, err := c.beginDial(ctx)
	if err != nil {
		return nil, true, err
	}
	defer finishDial()
	registry, provider, supported := datagramTransport(c.defaultTunnelTransport())
	auto, isAuto := c.Transport.(*AutoTransport)
	if !supported && (!isAuto || auto.SelectedTransport() != nil) {
		return nil, false, nil
	}
	engine, err := c.getEngine()
	if err != nil {
		return nil, true, err
	}
	conn, err := c.dialEngine(ctx, engine, nil)
	if err != nil {
		return nil, true, fmt.Errorf("failed to dial engine: %w", err)
	}
	interruptDone := make(chan struct{})
	stopInterrupt := context.AfterFunc(ctx, func() { _ = conn.Close(); close(interruptDone) })
	defer func() {
		if !stopInterrupt() {
			<-interruptDone
		}
		if cause := context.Cause(ctx); cause != nil {
			if packet != nil {
				_ = packet.Close()
				packet = nil
			}
			available, err = true, cause
		}
	}()
	if !supported {
		registry, provider, supported = datagramTransport(c.Transport)
		if !supported {
			_ = conn.Close()
			return nil, false, nil
		}
	}
	w := bufio.NewWriter(conn)
	r := bufio.NewReader(conn)
	clientDetails, err := c.getClientDetails(engine, nil)
	if err != nil {
		_ = conn.Close()
		return nil, true, fmt.Errorf("failed to get client details: %w", err)
	}
	msg := &pb.Message{Payload: &pb.Message_StreamReq{StreamReq: &pb.StreamReq{ClientDetails: toClientDetailsPb(clientDetails), TunnelIdName: raddr.IdOrName, ZeroRtt: boolPbValueOrNil(BoolPtr(false)), DatagramChannel: boolPbValueOrNil(BoolPtr(true)), IndependentDatagramChannel: true}}}
	if err := writePbMessage(w, msg); err != nil {
		_ = conn.Close()
		return nil, true, fmt.Errorf("failed to send StreamReq: %w", err)
	}
	resp, err := readPbMessage(r)
	if err != nil {
		_ = conn.Close()
		return nil, true, fmt.Errorf("failed to read response: %w", err)
	}
	streamRsp, ok := resp.Payload.(*pb.Message_StreamRsp)
	if !ok {
		_ = conn.Close()
		return nil, true, fmt.Errorf("server did not return a StreamRsp")
	}
	if streamRsp.StreamRsp == nil {
		_ = conn.Close()
		return nil, true, fmt.Errorf("server returned empty StreamRsp")
	}
	payload, ok := streamRsp.StreamRsp.Payload.(*pb.StreamRsp_StreamId)
	if !ok {
		_ = conn.Close()
		return nil, false, nil
	}
	streamID := payload.StreamId
	channelID, err := dialDatagramChannelID(streamID, streamRsp.StreamRsp.DatagramChannelId)
	if err != nil {
		_ = conn.Close()
		return nil, true, err
	}
	chCtx, chCancel := context.WithCancel(context.WithoutCancel(ctx))
	laddr := &Addr{IdOrName: streamID}
	ch := &quicDatagramChannel{channelID: channelID, provider: provider, laddr: laddr, raddr: &raddr, recvCh: make(chan []byte, datagramReceiveQueueSize), ctx: chCtx, cancel: chCancel, readDeadline: newPacketDeadline(), writeDeadline: newPacketDeadline()}
	ch.onClose = func(ch *quicDatagramChannel) {
		registry.unregisterDatagramChannel(channelID, ch)
		_ = conn.Close()
	}
	if !registry.registerDatagramChannel(channelID, ch) {
		_ = conn.Close()
		ch.Close()
		return nil, true, fmt.Errorf("datagram channel ID collision")
	}
	ch.watchDone = make(chan struct{})
	go watchDatagramChannelMessages(r, streamID, ch)
	return ch, true, nil
}

func watchDatagramChannelMessages(r *bufio.Reader, streamID string, ch *quicDatagramChannel) {
	defer close(ch.watchDone)
	for {
		msg, err := readPbMessage(r)
		if err != nil {
			ch.initiateClose()
			return
		}
		closeMsg := msg.GetDatagramChannelClose()
		if closeMsg == nil {
			continue
		}
		if closeMsg.StreamId != streamID {
			continue
		}
		ch.initiateClose()
		return
	}
}

type pendingOpenTunnelReq struct {
	respCh chan openTunnelResult
}

type openTunnelResult struct {
	tunnel Tunnel
	err    error
}

type contextMutex = contextsync.Mutex

type controlChannelWriteError struct {
	err error
}

func (e *controlChannelWriteError) Error() string {
	return e.err.Error()
}

func (e *controlChannelWriteError) Unwrap() error {
	return e.err
}

type controlChannelImpl struct {
	logger                   *slog.Logger
	client                   *Client
	clientID                 string
	enableHeartbeat          bool
	heartbeatInterval        time.Duration
	heartbeatTimeout         time.Duration
	heartbeatSequence        uint64
	heartbeatAcknowledgement uint64
	conn                     net.Conn
	w                        *bufio.Writer
	r                        *bufio.Reader
	serverDetails            *ServerDetails
	doneCh                   chan error
	closedCh                 chan struct{}
	pendingTunnels           map[string]*pendingOpenTunnelReq
	tunnels                  map[string]*bytestreamTunnelImpl
	proxyTransports          map[string]Dialer
	proxyRequests            chan proxyConnectionRequest
	proxyResponses           chan proxyConnectionResponse
	proxyWorkerLimit         int
	proxyQueueLimit          int
	proxyResponseLimit       int
	closing                  bool
	closed                   bool
	mu                       sync.Mutex
	writeLock                contextMutex
	err                      error
	// QUIC datagram support — non-nil when the transport implements DatagramProvider.
	datagramProvider DatagramProvider
	datagramTunnels  map[string]*quicDatagramListener           // tunnelID -> listener
	datagramChannels map[datagramChannelID]*quicDatagramChannel // channelID -> active channel
	lifecycleCtx     context.Context
	lifecycleCancel  context.CancelFunc
	closeTimeout     time.Duration
	lifecycleWG      sync.WaitGroup
}

type proxyConnectionRequest struct {
	req              *pb.ProxyConnReq
	tunnel           *bytestreamTunnelImpl
	ctx              context.Context
	endpoint         *string
	secret           *string
	transport        Dialer
	datagramListener *quicDatagramListener
	datagramDirect   bool
}

type proxyConnectionResponse struct {
	streamID        string
	err             error
	tunnel          *bytestreamTunnelImpl
	datagramChannel *quicDatagramChannel
}

type controlChannelCleanup struct {
	err              error
	preserveStreams  bool
	pendingTunnels   []*pendingOpenTunnelReq
	tunnels          []*bytestreamTunnelImpl
	datagramTunnels  []*quicDatagramListener
	datagramChannels []*quicDatagramChannel
	proxyTransports  []Dialer
	lifecycleCancel  context.CancelFunc
	conn             net.Conn
	doneCh           chan error
	closedCh         chan struct{}
	lifecycleWG      *sync.WaitGroup
}

type drainingProxyTransport struct {
	dialer    Dialer
	mu        sync.Mutex
	active    int
	detached  bool
	closed    bool
	closeOnce sync.Once
	closeErr  error
}

type drainingProxyConn struct {
	net.Conn
	release func()
	once    sync.Once
	err     error
}

func (t *drainingProxyTransport) Dial(ctx context.Context, addr string, tlsCfg *tls.Config) (net.Conn, error) {
	if t == nil || t.dialer == nil {
		return nil, net.ErrClosed
	}
	t.mu.Lock()
	if t.detached || t.closed {
		t.mu.Unlock()
		return nil, net.ErrClosed
	}
	t.active++
	t.mu.Unlock()
	conn, err := t.dialer.Dial(ctx, addr, tlsCfg)
	if err != nil {
		t.release()
		return nil, err
	}
	t.mu.Lock()
	detached := t.detached || t.closed
	t.mu.Unlock()
	if detached {
		_ = conn.Close()
		t.release()
		return nil, net.ErrClosed
	}
	return &drainingProxyConn{Conn: conn, release: t.release}, nil
}

func (t *drainingProxyTransport) Detach() {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.detached = true
	closeNow := t.active == 0
	t.mu.Unlock()
	if closeNow {
		t.closeUnderlying()
	}
}

func (t *drainingProxyTransport) Close() error {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	t.closed = true
	t.detached = true
	t.mu.Unlock()
	t.closeUnderlying()
	return t.closeErr
}

func (t *drainingProxyTransport) release() {
	if t == nil {
		return
	}
	t.mu.Lock()
	if t.active > 0 {
		t.active--
	}
	closeNow := t.detached && t.active == 0
	t.mu.Unlock()
	if closeNow {
		t.closeUnderlying()
	}
}

func (t *drainingProxyTransport) closeUnderlying() {
	t.closeOnce.Do(func() { t.closeErr = closeAutoTransport(t.dialer) })
}

func (c *drainingProxyConn) Close() error {
	c.once.Do(func() {
		c.err = c.Conn.Close()
		c.release()
	})
	return c.err
}

// Connect opens a control channel. The context bounds transport establishment
// and the opening handshake; canceling it after success does not close the
// returned channel. Without a caller deadline the opening handshake has a
// 30-second timeout. Callers must close the channel when it is no longer needed.
func (c *Client) Connect(ctx context.Context, cfg *Config) (ControlChannel, error) {
	if cause := context.Cause(ctx); cause != nil {
		return nil, cause
	}
	enableHeartbeat, heartbeatInterval, closeTimeout, err := resolveControlChannelConfig(cfg)
	if err != nil {
		return nil, err
	}
	engine, err := c.getEngine()
	if err != nil {
		return nil, err
	}
	conn, err := c.dialEngine(ctx, engine, nil)
	var ch *controlChannelImpl = nil
	if err != nil {
		return nil, fmt.Errorf("failed to dial engine: %w", err)
	}
	// Dial cancellation alone does not interrupt the protocol exchange on an
	// established transport. Own cancellation until the handshake completes,
	// then detach it before handing the connection to the channel lifecycle.
	ctx, cancelSetup := dialSetupContext(ctx)
	defer cancelSetup()
	interruptDone := make(chan struct{})
	stopInterrupt := context.AfterFunc(ctx, func() {
		_ = conn.Close()
		close(interruptDone)
	})
	ClientDetails, cause := c.getClientDetails(engine, nil)
	if cause != nil {
		err = fmt.Errorf("failed to get client details: %w", cause)
	} else {
		w := bufio.NewWriter(conn)
		r := bufio.NewReader(conn)
		ch = &controlChannelImpl{
			logger:            slog.With("component", "control-channel"),
			client:            c,
			enableHeartbeat:   enableHeartbeat,
			heartbeatInterval: heartbeatInterval,
			closeTimeout:      closeTimeout,
			conn:              conn,
			w:                 w,
			r:                 r,
			doneCh:            make(chan error, 1),
			closedCh:          make(chan struct{}),
			pendingTunnels:    make(map[string]*pendingOpenTunnelReq),
			tunnels:           make(map[string]*bytestreamTunnelImpl),
			proxyTransports:   make(map[string]Dialer),
		}
		var liveness *pb.ControlChannelLiveness
		if enableHeartbeat && heartbeatInterval > 0 {
			liveness = &pb.ControlChannelLiveness{HeartbeatIntervalMs: uint32(heartbeatInterval / time.Millisecond)}
		}
		msg := &pb.Message{
			Payload: &pb.Message_OpenControlChannelReq{
				OpenControlChannelReq: &pb.OpenControlChannelReq{
					ClientDetails: toClientDetailsPb(ClientDetails),
					Liveness:      liveness,
				},
			},
		}
		if cause := writePbMessage(ch.w, msg); cause != nil {
			err = fmt.Errorf("failed to send OpenControlChannelReq: %w", cause)
		}
	}
	if err == nil {
		resp, cause := readPbMessage(ch.r)
		if cause != nil {
			err = fmt.Errorf("failed to read response: %w", cause)
		} else {
			openControlChannelRsp, ok := resp.Payload.(*pb.Message_OpenControlChannelRsp)
			if !ok {
				err = fmt.Errorf("server did not return a OpenControlChannelRsp")
			} else {
				switch rspPayload := openControlChannelRsp.OpenControlChannelRsp.Payload.(type) {
				case *pb.OpenControlChannelRsp_Error:
					err = newEngineError(rspPayload.Error)
				case *pb.OpenControlChannelRsp_Ok_:
					if rspPayload.Ok == nil {
						err = errors.New("server returned empty OpenControlChannelRsp payload")
					} else {
						ch.clientID = rspPayload.Ok.ClientId
						ch.serverDetails = toServerDetails(rspPayload.Ok.ServerDetails)
						ch.heartbeatTimeout, err = validateNegotiatedControlLiveness(enableHeartbeat, heartbeatInterval, rspPayload.Ok.Liveness)
					}
				default:
					err = fmt.Errorf("unexpected OpenControlChannelRsp payload")
				}
			}
		}
	}
	interrupted := !stopInterrupt()
	if interrupted {
		<-interruptDone
	}
	if cause := context.Cause(ctx); cause != nil {
		err = fmt.Errorf("control channel handshake: %w", cause)
	}
	if err == nil {
		if ch.heartbeatTimeout > 0 {
			if cause := ch.conn.SetReadDeadline(time.Now().Add(ch.heartbeatTimeout)); cause != nil {
				err = fmt.Errorf("failed to arm control channel liveness deadline: %w", cause)
			}
		}
	}
	if err == nil {
		ch.lifecycleCtx, ch.lifecycleCancel = context.WithCancel(context.Background())
		// Enable QUIC datagram mode if the transport supports it.
		if _, dp, ok := datagramTransport(c.Transport); ok {
			ch.datagramProvider = dp
			ch.datagramTunnels = make(map[string]*quicDatagramListener)
			ch.datagramChannels = make(map[datagramChannelID]*quicDatagramChannel)
		}
		loopCount := 1
		startDatagramLoop := ch.datagramProvider != nil
		if _, ok := ch.datagramProvider.(datagramChannelRegistry); ok {
			startDatagramLoop = false
		}
		if startDatagramLoop {
			loopCount++
		}
		if ch.enableHeartbeat && ch.heartbeatInterval > 0 {
			loopCount++
		}
		ch.lifecycleWG.Add(loopCount)
		go ch.runLifecycleLoop(ch.readLoop)
		if startDatagramLoop {
			go ch.runLifecycleLoop(ch.datagramReadLoop)
		}
		if ch.enableHeartbeat && ch.heartbeatInterval > 0 {
			go ch.runLifecycleLoop(ch.heartbeatLoop)
		}
	}
	if err != nil {
		if !interrupted {
			_ = conn.Close()
		}
		return nil, err
	}
	return ch, nil
}

func resolveControlChannelConfig(cfg *Config) (bool, time.Duration, time.Duration, error) {
	enableHeartbeat := true
	heartbeatInterval := defaultHeartbeatInterval
	closeTimeout := defaultCloseTimeout
	if cfg != nil {
		if cfg.EnableHeartbeat != nil {
			enableHeartbeat = *cfg.EnableHeartbeat
		}
		if cfg.HeartbeatInterval != nil {
			heartbeatInterval = *cfg.HeartbeatInterval
		}
		if cfg.CloseTimeout != nil && *cfg.CloseTimeout > 0 {
			closeTimeout = *cfg.CloseTimeout
		}
	}
	if enableHeartbeat && heartbeatInterval > 0 {
		if heartbeatInterval < minHeartbeatInterval || heartbeatInterval > maxHeartbeatInterval {
			return false, 0, 0, fmt.Errorf("heartbeat interval must be between %s and %s", minHeartbeatInterval, maxHeartbeatInterval)
		}
		if heartbeatInterval%time.Millisecond != 0 {
			return false, 0, 0, errors.New("heartbeat interval must use whole milliseconds")
		}
	}
	return enableHeartbeat, heartbeatInterval, closeTimeout, nil
}

func validateNegotiatedControlLiveness(enabled bool, interval time.Duration, negotiated *pb.ControlChannelLiveness) (time.Duration, error) {
	if negotiated == nil {
		return 0, nil
	}
	if !enabled || interval <= 0 {
		return 0, errors.New("server enabled control-channel liveness without a client request")
	}
	if negotiated.HeartbeatIntervalMs != uint32(interval/time.Millisecond) {
		return 0, errors.New("server returned a different control-channel heartbeat interval")
	}
	timeout := time.Duration(negotiated.HeartbeatTimeoutMs) * time.Millisecond
	if timeout < interval || timeout > maxHeartbeatTimeout {
		return 0, errors.New("server returned an invalid control-channel heartbeat timeout")
	}
	return timeout, nil
}

func (c *controlChannelImpl) runLifecycleLoop(loop func()) {
	defer c.lifecycleWG.Done()
	loop()
}

func (c *controlChannelImpl) CreateTunnel(ctx context.Context, props TunnelProperties) (Tunnel, error) {
	ctx, cancel := dialSetupContext(ctx)
	defer cancel()
	if err := validateFIPSTunnelProperties(props); err != nil {
		return nil, err
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil, errors.New("control channel is closed")
	}
	if c.closing {
		c.mu.Unlock()
		return nil, errors.New("control channel is closing")
	}
	var err error
	props, err = normalizeCreateTunnelProperties(props)
	if err != nil {
		c.mu.Unlock()
		return nil, err
	}
	guest, err := props.guestRequest(c.serverDetails)
	if err != nil {
		c.mu.Unlock()
		return nil, err
	}
	requestID := uuid.New().String()
	pending := &pendingOpenTunnelReq{respCh: make(chan openTunnelResult, 1)}
	c.pendingTunnels[requestID] = pending
	c.mu.Unlock()
	msg := &pb.Message{
		Payload: &pb.Message_OpenTunnelReq{
			OpenTunnelReq: &pb.OpenTunnelReq{
				Guest:            guest,
				RequestId:        requestID,
				TunnelProperties: toTunnelPropertiesPb(props),
			},
		},
	}
	if err := c.writePbMessageContext(ctx, msg); err != nil {
		c.mu.Lock()
		if c.pendingTunnels[requestID] == pending {
			delete(c.pendingTunnels, requestID)
		}
		c.mu.Unlock()
		failedErr := fmt.Errorf("failed to send OpenTunnelReq: %w", err)
		var writeErr *controlChannelWriteError
		if errors.As(err, &writeErr) {
			c.onError(failedErr)
		}
		if cause := context.Cause(ctx); cause != nil {
			return nil, cause
		}
		return nil, failedErr
	}
	tunnel, err := c.awaitOpenTunnelResult(ctx, requestID, pending)
	if err != nil || guest == nil {
		return tunnel, err
	}
	expected, validationErr := props.GuestMethod()
	effective, propertiesErr := tunnel.Properties()
	if validationErr != nil || propertiesErr != nil || effective.GuestAuth == nil || *effective.GuestAuth != expected {
		_ = tunnel.Close()
		return nil, errors.New("the Engine did not confirm the requested guest method")
	}
	return tunnel, nil
}

func (c *controlChannelImpl) awaitOpenTunnelResult(ctx context.Context, requestID string, pending *pendingOpenTunnelReq) (Tunnel, error) {
	select {
	case result, ok := <-pending.respCh:
		return tunnelFromOpenResult(result, ok)
	case <-ctx.Done():
		c.mu.Lock()
		if c.pendingTunnels[requestID] == pending {
			delete(c.pendingTunnels, requestID)
			c.mu.Unlock()
			return nil, context.Cause(ctx)
		}
		c.mu.Unlock()
		result, ok := <-pending.respCh
		return tunnelFromOpenResult(result, ok)
	}
}

func tunnelFromOpenResult(result openTunnelResult, ok bool) (Tunnel, error) {
	if !ok {
		return nil, errors.New("control channel closed unexpectedly")
	}
	return result.tunnel, result.err
}

func (c *controlChannelImpl) Close() error {
	c.mu.Lock()
	if c.closed {
		closedCh := c.ensureClosedSignalLocked()
		c.mu.Unlock()
		<-closedCh
		return c.Err()
	}
	closedCh := c.ensureClosedSignalLocked()
	sendClose := !c.closing
	if !c.closing {
		c.closing = true
	}
	c.mu.Unlock()
	ctx, cancel := c.newCloseContext()
	defer cancel()
	if sendClose {
		msg := &pb.Message{Payload: &pb.Message_CloseControlChannelReq{CloseControlChannelReq: &pb.CloseControlChannelReq{}}}
		if err := c.writePbMessageContext(ctx, msg); err != nil {
			closeErr := fmt.Errorf("failed to send CloseControlChannelReq: %w", err)
			c.onError(closeErr)
			<-closedCh
			return c.Err()
		}
	}
	select {
	case <-closedCh:
		return c.Err()
	case <-ctx.Done():
		select {
		case <-closedCh:
			return c.Err()
		default:
		}
		closeErr := fmt.Errorf("timed out waiting for control channel to close: %w", context.Cause(ctx))
		c.onError(closeErr)
		<-closedCh
		return c.Err()
	}
}

func (c *controlChannelImpl) Done() <-chan error {
	return c.doneCh
}

func (c *controlChannelImpl) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

func (c *controlChannelImpl) ServerDetails() *ServerDetails {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.serverDetails == nil {
		return nil
	}
	return &ServerDetails{
		GuestMethods: append([]string(nil), c.serverDetails.GuestMethods...),
		Agent:        clonePtr(c.serverDetails.Agent),
		Channel:      clonePtr(c.serverDetails.Channel),
		Version:      clonePtr(c.serverDetails.Version),
		Plan:         clonePtr(c.serverDetails.Plan),
		Provider:     clonePtr(c.serverDetails.Provider),
		Region:       clonePtr(c.serverDetails.Region),
		Update:       clonePtr(c.serverDetails.Update),
	}
}

func (c *controlChannelImpl) readLoop() {
	var err error = nil
	c.mu.Lock()
	for {
		c.mu.Unlock()
		msg, cause := readPbMessage(c.r)
		var deadlineErr error
		if cause == nil && c.heartbeatTimeout > 0 {
			deadlineErr = c.conn.SetReadDeadline(time.Now().Add(c.heartbeatTimeout))
		}
		c.mu.Lock()
		if cause != nil {
			err = fmt.Errorf("failed to read message: %w", cause)
		}
		if c.closed || err != nil {
			break
		}
		if deadlineErr != nil {
			if _, closing := msg.Payload.(*pb.Message_CloseControlChannelRsp); !closing {
				err = fmt.Errorf("failed to refresh control channel liveness deadline: %w", deadlineErr)
				break
			}
		}
		closeChannel, cleanup, cause := c.handleMessage(msg)
		if cause != nil {
			err = fmt.Errorf("failed to handle message: %w", cause)
		}
		if cleanup != nil {
			c.mu.Unlock()
			cleanup()
			c.mu.Lock()
		}
		if closeChannel {
			err = nil
			break
		}
		if err != nil {
			break
		}
	}
	c.mu.Unlock()
	c.onError(err)
}

func (c *controlChannelImpl) heartbeatLoop() {
	c.mu.Lock()
	lifecycleCtx := c.lifecycleCtx
	c.mu.Unlock()
	if lifecycleCtx == nil {
		c.onError(errors.New("control channel lifecycle context is not initialized"))
		return
	}
	t := time.NewTicker(c.heartbeatInterval)
	defer t.Stop()
	for {
		if err := c.sendHeartbeat(); err != nil {
			c.onError(fmt.Errorf("failed to send heartbeat: %w", err))
			return
		}
		select {
		case <-lifecycleCtx.Done():
			return
		case <-t.C:
		}
	}
}

func (c *controlChannelImpl) sendHeartbeat() error {
	c.mu.Lock()
	heartbeat := &pb.Heartbeat{}
	if c.heartbeatTimeout > 0 {
		c.heartbeatSequence++
		if c.heartbeatSequence == 0 {
			c.heartbeatSequence = 1
		}
		heartbeat.Sequence = c.heartbeatSequence
	}
	ctx := c.lifecycleCtx
	writeTimeout := c.heartbeatTimeout
	if writeTimeout <= 0 {
		writeTimeout = c.heartbeatInterval * 3
		if writeTimeout < minLegacyHeartbeatWriteTimeout {
			writeTimeout = minLegacyHeartbeatWriteTimeout
		}
		if writeTimeout > maxHeartbeatTimeout {
			writeTimeout = maxHeartbeatTimeout
		}
	}
	c.mu.Unlock()
	writeCtx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	return c.writePbMessageContext(writeCtx, &pb.Message{Payload: &pb.Message_Heartbeat{Heartbeat: heartbeat}})
}

func (c *controlChannelImpl) handleMessage(msg *pb.Message) (bool, func(), error) {
	if c.closed {
		return true, nil, nil
	}
	switch payload := msg.Payload.(type) {
	case *pb.Message_OpenTunnelRsp:
		return false, nil, c.handleOpenTunnelRsp(payload.OpenTunnelRsp)
	case *pb.Message_CloseTunnelRsp:
		return false, c.handleCloseTunnelRsp(payload.CloseTunnelRsp), nil
	case *pb.Message_ProxyConnReq:
		return false, nil, c.handleProxyConnReq(payload.ProxyConnReq)
	case *pb.Message_DatagramChannelClose:
		return false, c.handleDatagramChannelClose(payload.DatagramChannelClose), nil
	case *pb.Message_CloseControlChannelRsp:
		return true, nil, nil
	case *pb.Message_Heartbeat:
		return false, nil, c.handleHeartbeat(payload.Heartbeat)
	default:
		return false, nil, nil
	}
}

func (c *controlChannelImpl) handleHeartbeat(heartbeat *pb.Heartbeat) error {
	if c.heartbeatTimeout <= 0 {
		return errors.New("server sent a heartbeat without negotiated control-channel liveness")
	}
	if heartbeat == nil || heartbeat.Sequence != 0 || heartbeat.Acknowledgement == 0 || heartbeat.Acknowledgement <= c.heartbeatAcknowledgement || heartbeat.Acknowledgement > c.heartbeatSequence {
		return errors.New("server sent an invalid heartbeat acknowledgement")
	}
	c.heartbeatAcknowledgement = heartbeat.Acknowledgement
	return nil
}

func (c *controlChannelImpl) handleDatagramChannelClose(msg *pb.DatagramChannelClose) func() {
	if msg == nil {
		return nil
	}
	channelID, err := datagramChannelIDFromStreamID(msg.StreamId)
	if err != nil {
		c.logger.Warn("invalid datagram channel close", "stream_id", msg.StreamId, "error", err)
		return nil
	}
	ch := c.datagramChannels[channelID]
	if ch == nil {
		return nil
	}
	delete(c.datagramChannels, channelID)
	return func() { ch.initiateClose() }
}

func (c *controlChannelImpl) handleOpenTunnelRsp(rsp *pb.OpenTunnelRsp) error {
	if rsp == nil {
		return errors.New("received empty OpenTunnelRsp")
	}
	requestID := rsp.RequestId
	pending, found := c.pendingTunnels[requestID]
	if !found {
		c.logger.Warn("unexpected OpenTunnelRsp", "request_id", requestID)
		return nil
	}
	delete(c.pendingTunnels, requestID)
	pending.respCh <- c.openTunnelResultLocked(rsp)
	return nil
}

func (c *controlChannelImpl) openTunnelResultLocked(rsp *pb.OpenTunnelRsp) openTunnelResult {
	switch payload := rsp.Payload.(type) {
	case *pb.OpenTunnelRsp_Error:
		return openTunnelResult{err: newEngineError(payload.Error)}
	case *pb.OpenTunnelRsp_TunnelProperties:
		return c.openTunnelFromPropertiesLocked(toTunnelProperties(payload.TunnelProperties))
	default:
		return openTunnelResult{err: errors.New("unexpected OpenTunnelRsp payload")}
	}
}

func (c *controlChannelImpl) openTunnelFromPropertiesLocked(props TunnelProperties) openTunnelResult {
	if props.ID == nil || strings.TrimSpace(*props.ID) == "" {
		return openTunnelResult{err: errors.New("engine did not return a tunnel ID")}
	}
	if c.closed || c.closing {
		return openTunnelResult{err: errors.New("control channel closed while opening tunnel")}
	}
	if c.lifecycleCtx == nil {
		return openTunnelResult{err: errors.New("control channel lifecycle context is not initialized")}
	}
	tunnelID := *props.ID
	if c.tunnels[tunnelID] != nil {
		return openTunnelResult{err: fmt.Errorf("engine returned duplicate tunnel ID %q", tunnelID)}
	}
	tunnelCtx, tunnelCancel := context.WithCancel(c.lifecycleCtx)
	tunnel := &bytestreamTunnelImpl{props: props, ctrl: c, tunnelID: tunnelID, closedCh: make(chan struct{}), conns: make(chan net.Conn, 10), ctx: tunnelCtx, cancel: tunnelCancel}
	isDatagram := props.Type != nil && *props.Type == TunnelTypeDatagram
	if isDatagram && c.datagramProvider != nil && tunnelAllowsQUICDatagrams(props) {
		dlCtx, dlCancel := context.WithCancel(tunnelCtx)
		listener := &quicDatagramListener{conns: make(chan net.PacketConn, 10), ctx: dlCtx, cancel: dlCancel, laddr: &Addr{IdOrName: tunnelID}}
		c.tunnels[tunnelID] = tunnel
		c.datagramTunnels[tunnelID] = listener
		return openTunnelResult{tunnel: &datagramTunnelImpl{inner: tunnel, pl: listener}}
	}
	c.tunnels[tunnelID] = tunnel
	if isDatagram {
		return openTunnelResult{tunnel: &datagramTunnelImpl{inner: tunnel, pl: PacketListenerFromListener(tunnel)}}
	}
	return openTunnelResult{tunnel: tunnel}
}

func (c *controlChannelImpl) handleCloseTunnelRsp(rsp *pb.CloseTunnelRsp) func() {
	tunnelId := rsp.TunnelId
	tunnel, found := c.tunnels[tunnelId]
	if found {
		delete(c.tunnels, tunnelId)
		tunnelCleanup := tunnel.onCloseLocked()
		listener := c.datagramTunnels[tunnelId]
		if listener != nil {
			delete(c.datagramTunnels, tunnelId)
		}
		channels := c.detachDatagramChannelsForTunnelLocked(tunnelId)
		return func() {
			tunnelCleanup.run()
			if listener != nil {
				_ = listener.Close()
			}
			for _, channel := range channels {
				channel.initiateClose()
			}
		}
	} else {
		c.logger.Warn("unexpected CloseTunnelRsp", "tunnel_id", tunnelId)
	}
	return nil
}

func (c *controlChannelImpl) handleProxyConnReq(req *pb.ProxyConnReq) error {
	if req == nil {
		return errors.New("received empty ProxyConnReq")
	}
	if strings.TrimSpace(req.StreamId) == "" {
		return errors.New("received ProxyConnReq without a stream ID")
	}
	if err := c.startProxyRuntimeLocked(); err != nil {
		return err
	}
	tunnelId := req.TunnelId
	tunnel, found := c.tunnels[tunnelId]
	if !found {
		c.logger.Warn("unexpected ProxyConnReq", "tunnel_id", tunnelId, "stream_id", req.StreamId)
		return c.rejectProxyConnReqLocked(req.StreamId, nil, errors.New("proxy connection references an unknown tunnel"))
	}
	proxyCtx := tunnel.ctx
	if proxyCtx == nil {
		err := errors.New("tunnel lifecycle context is not initialized")
		c.logger.Error("rejected proxy connection request", "tunnel_id", tunnelId, "stream_id", req.StreamId, "error", err)
		return c.rejectProxyConnReqLocked(req.StreamId, tunnel, err)
	}
	proxyEndpoint := stringPtrFromPbValue(req.ProxyEndpoint)
	proxySecret := stringPtrFromPbValue(req.Secret)
	if proxyEndpoint != nil && (strings.TrimSpace(*proxyEndpoint) == "" || proxySecret == nil || strings.TrimSpace(*proxySecret) == "") {
		return c.rejectProxyConnReqLocked(req.StreamId, tunnel, errors.New("redirected proxy connection requires a non-empty endpoint and stream credential"))
	}
	task := proxyConnectionRequest{
		req:              req,
		tunnel:           tunnel,
		ctx:              proxyCtx,
		endpoint:         proxyEndpoint,
		secret:           proxySecret,
		transport:        c.proxyTransportLocked(proxyEndpoint),
		datagramListener: c.datagramTunnels[tunnelId],
		datagramDirect:   proxyEndpoint == nil && c.datagramProvider != nil && tunnel.props.Type != nil && *tunnel.props.Type == TunnelTypeDatagram && tunnelAllowsQUICDatagrams(tunnel.props),
	}
	select {
	case c.proxyRequests <- task:
		tunnel.addProxyResponseLocked()
		return nil
	default:
		return c.rejectProxyConnReqLocked(req.StreamId, tunnel, errors.New("proxy connection request queue is full"))
	}
}

func (c *controlChannelImpl) startProxyRuntimeLocked() error {
	if c.proxyRequests != nil {
		return nil
	}
	if c.lifecycleCtx == nil {
		return errors.New("control channel lifecycle context is not initialized")
	}
	workerLimit := c.proxyWorkerLimit
	if workerLimit <= 0 {
		workerLimit = proxyConnectionWorkerLimit
	}
	queueLimit := c.proxyQueueLimit
	if queueLimit <= 0 {
		queueLimit = proxyConnectionQueueLimit
	}
	c.proxyRequests = make(chan proxyConnectionRequest, queueLimit)
	responseLimit := c.proxyResponseLimit
	if responseLimit <= 0 {
		responseLimit = proxyConnectionResponseQueueLimit
	}
	c.proxyResponses = make(chan proxyConnectionResponse, responseLimit)
	c.lifecycleWG.Add(workerLimit + 1)
	for range workerLimit {
		go c.runLifecycleLoop(c.proxyConnectionWorkerLoop)
	}
	go c.runLifecycleLoop(c.proxyConnectionResponseLoop)
	return nil
}

func (c *controlChannelImpl) rejectProxyConnReqLocked(streamID string, tunnel *bytestreamTunnelImpl, responseErr error) error {
	select {
	case c.proxyResponses <- proxyConnectionResponse{streamID: streamID, err: responseErr, tunnel: tunnel}:
		if tunnel != nil {
			tunnel.addProxyResponseLocked()
		}
		return nil
	default:
		return errors.New("proxy connection response queue is full")
	}
}

func (c *controlChannelImpl) proxyConnectionWorkerLoop() {
	for {
		if c.lifecycleCtx.Err() != nil {
			return
		}
		select {
		case <-c.lifecycleCtx.Done():
			return
		case task := <-c.proxyRequests:
			if c.lifecycleCtx.Err() != nil {
				return
			}
			channel, responseErr := c.processProxyConnectionRequest(task)
			if !c.queueProxyConnRsp(task.req.StreamId, task.tunnel, channel, responseErr) {
				return
			}
		}
	}
}

func (c *controlChannelImpl) processProxyConnectionRequest(task proxyConnectionRequest) (*quicDatagramChannel, error) {
	if task.datagramDirect {
		channel, ok := c.handleDatagramProxyConnReq(task.req, task.tunnel)
		if !ok {
			return nil, errors.New("failed to establish datagram proxy connection")
		}
		return channel, nil
	}
	laddr := Addr{IdOrName: task.req.StreamId, SourceIP: NetIPFromPbValue(task.req.SourceIp)}
	raddr := Addr{IdOrName: task.req.TunnelId}
	conn, err := c.dialProxyConnection(task.ctx, task.endpoint, laddr, task.secret, task.transport)
	if err != nil {
		c.logger.Error("failed to dial proxy connection", "error", err)
		return nil, err
	}
	proxyConn := &bytestreamConn{conn: conn, laddr: laddr, raddr: raddr}
	if task.datagramListener != nil {
		packetConn := PacketConnFromConn(proxyConn, &laddr, PacketModeFramed)
		err = c.deliverDatagramProxyConnection(task.ctx, task.tunnel, task.datagramListener, packetConn)
	} else {
		err = c.deliverProxyConnection(task.ctx, task.tunnel, proxyConn)
	}
	if err != nil {
		_ = conn.Close()
	}
	return nil, err
}

func (c *controlChannelImpl) queueProxyConnRsp(streamID string, tunnel *bytestreamTunnelImpl, channel *quicDatagramChannel, responseErr error) bool {
	select {
	case c.proxyResponses <- proxyConnectionResponse{streamID: streamID, err: responseErr, tunnel: tunnel, datagramChannel: channel}:
		return true
	case <-c.lifecycleCtx.Done():
		return false
	}
}

func (c *controlChannelImpl) proxyConnectionResponseLoop() {
	for {
		if c.lifecycleCtx.Err() != nil {
			return
		}
		select {
		case <-c.lifecycleCtx.Done():
			return
		case response := <-c.proxyResponses:
			if c.lifecycleCtx.Err() != nil {
				return
			}
			if err := c.writeProxyConnRsp(response.streamID, response.err); err != nil {
				c.onError(fmt.Errorf("failed to send ProxyConnRsp: %w", err))
				return
			}
			if response.datagramChannel != nil {
				response.datagramChannel.markProxyResponseWritten()
			}
			c.mu.Lock()
			if response.tunnel != nil {
				response.tunnel.completeProxyResponseLocked()
			}
			c.mu.Unlock()
		}
	}
}

func (c *controlChannelImpl) dialProxyConnection(ctx context.Context, endpoint *string, laddr Addr, secret *string, transport Dialer) (net.Conn, error) {
	return c.dialProxyConnectionWithPolicy(ctx, endpoint, laddr, secret, transport, proxyConnectionDialAttemptTimeout, proxyConnectionDialAttempts)
}

func (c *controlChannelImpl) dialProxyConnectionWithPolicy(ctx context.Context, endpoint *string, laddr Addr, secret *string, transport Dialer, attemptTimeout time.Duration, attempts int) (net.Conn, error) {
	if attempts < 1 {
		attempts = 1
	}
	var lastErr error
	for attempt := 1; attempt <= attempts; attempt++ {
		attemptCtx, cancel := context.WithTimeout(ctx, attemptTimeout)
		conn, err := c.client.dialEndpoint(attemptCtx, dialTypeProxyReq, endpoint, laddr, secret, transport)
		cancel()
		if err == nil {
			return conn, nil
		}
		lastErr = err
		if ctx.Err() != nil || attempt == attempts || !isRetryableProxyDialError(err) {
			break
		}
		if c.logger != nil {
			c.logger.Warn("retrying proxy connection dial", "stream_id", laddr.IdOrName, "attempt", attempt+1, "error", err)
		}
	}
	return nil, lastErr
}

func isRetryableProxyDialError(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var networkErr net.Error
	return errors.As(err, &networkErr) && networkErr.Timeout()
}

func (c *controlChannelImpl) deliverDatagramProxyConnection(ctx context.Context, tunnel *bytestreamTunnelImpl, listener *quicDatagramListener, conn net.PacketConn) error {
	c.mu.Lock()
	if tunnel.closing || tunnel.closed {
		c.mu.Unlock()
		return errors.New("tunnel is closing or closed")
	}
	closedCh := tunnel.ensureClosedSignalLocked()
	c.mu.Unlock()
	timer := time.NewTimer(proxyConnectionDeliveryTimeout)
	defer timer.Stop()
	select {
	case listener.conns <- conn:
		c.mu.Lock()
		closed := tunnel.closed
		c.mu.Unlock()
		if closed || listener.ctx.Err() != nil {
			_ = conn.Close()
			return errors.New("tunnel is closing or closed")
		}
		return nil
	case <-ctx.Done():
		return errors.New("tunnel is closing or closed")
	case <-closedCh:
		return errors.New("tunnel is closing or closed")
	case <-listener.ctx.Done():
		return errors.New("datagram listener is closed")
	case <-timer.C:
		return errors.New("tunnel connection queue remained full")
	}
}

func (c *controlChannelImpl) deliverProxyConnection(ctx context.Context, tunnel *bytestreamTunnelImpl, conn net.Conn) error {
	c.mu.Lock()
	if tunnel.closing || tunnel.closed {
		c.mu.Unlock()
		return errors.New("tunnel is closing or closed")
	}
	closedCh := tunnel.ensureClosedSignalLocked()
	c.mu.Unlock()
	timer := time.NewTimer(proxyConnectionDeliveryTimeout)
	defer timer.Stop()
	select {
	case tunnel.conns <- conn:
		c.mu.Lock()
		closed := tunnel.closed
		c.mu.Unlock()
		if closed {
			_ = conn.Close()
			return errors.New("tunnel is closing or closed")
		}
		return nil
	case <-ctx.Done():
		return errors.New("tunnel is closing or closed")
	case <-closedCh:
		return errors.New("tunnel is closing or closed")
	case <-timer.C:
		return errors.New("tunnel connection queue remained full")
	}
}

func (c *controlChannelImpl) proxyTransportLocked(endpoint *string) Dialer {
	if endpoint == nil {
		return nil
	}
	key := strings.TrimSpace(*endpoint)
	if transport := c.proxyTransports[key]; transport != nil {
		return transport
	}
	selected := selectedTunnelTransport(c.client.defaultTunnelTransport())
	quicTransport, ok := selected.(*QUICTransport)
	if !ok || quicTransport == nil {
		return selected
	}
	if c.proxyTransports == nil {
		c.proxyTransports = make(map[string]Dialer)
	}
	transport := &drainingProxyTransport{dialer: cloneQUICTransport(quicTransport)}
	c.proxyTransports[key] = transport
	return transport
}

func (c *controlChannelImpl) sendProxyConnRsp(streamID string, responseErr error) {
	if err := c.writeProxyConnRsp(streamID, responseErr); err != nil {
		c.onError(fmt.Errorf("failed to send ProxyConnRsp: %w", err))
	}
}

func (c *controlChannelImpl) writeProxyConnRsp(streamID string, responseErr error) error {
	var response *pb.Error
	if responseErr != nil {
		response = &pb.Error{Code: pb.ErrorCode_ERROR_CODE_SERVICE_UNAVAILABLE, Message: wrapperspb.String(responseErr.Error())}
	}
	msg := &pb.Message{
		Payload: &pb.Message_ProxyConnRsp{
			ProxyConnRsp: &pb.ProxyConnRsp{
				StreamId: streamID,
				Error:    response,
			},
		},
	}
	return c.writePbMessage(msg)
}

// handleDatagramProxyConnReq creates a quicDatagramChannel for a datagram
// tunnel connection request and delivers it to the appropriate listener.
func (c *controlChannelImpl) handleDatagramProxyConnReq(req *pb.ProxyConnReq, tunnel *bytestreamTunnelImpl) (*quicDatagramChannel, bool) {
	if tunnel.ctx == nil {
		c.logger.Error("rejected datagram proxy connection request", "tunnel_id", tunnel.tunnelID, "stream_id", req.StreamId, "error", "tunnel lifecycle context is not initialized")
		return nil, false
	}
	channelID, err := datagramChannelIDFromStreamID(req.StreamId)
	if err != nil {
		c.logger.Warn("invalid datagram stream ID", "tunnelID", tunnel.tunnelID, "streamID", req.StreamId, "error", err)
		return nil, false
	}
	laddr := &Addr{IdOrName: tunnel.tunnelID}
	raddr := &Addr{IdOrName: req.StreamId, SourceIP: NetIPFromPbValue(req.SourceIp)}
	registry, _ := c.datagramProvider.(datagramChannelRegistry)
	chCtx, chCancel := context.WithCancel(context.WithoutCancel(tunnel.ctx))
	ch := &quicDatagramChannel{
		channelID:      channelID,
		provider:       c.datagramProvider,
		laddr:          laddr,
		raddr:          raddr,
		recvCh:         make(chan []byte, datagramReceiveQueueSize),
		ctx:            chCtx,
		cancel:         chCancel,
		readDeadline:   newPacketDeadline(),
		writeDeadline:  newPacketDeadline(),
		proxyRspDone:   make(chan struct{}),
		registryBacked: registry != nil,
		onClose: func(ch *quicDatagramChannel) {
			if registry != nil {
				registry.unregisterDatagramChannel(channelID, ch)
			}
			c.unregisterDatagramChannel(channelID, ch)
		},
		onLocalClose: func(channel *quicDatagramChannel) error {
			if tunnel.ctx.Err() != nil {
				return nil
			}
			return c.notifyDatagramChannelClose(channel, req.StreamId)
		},
	}
	c.mu.Lock()
	// Guard against a race with onError which sets datagramChannels to nil.
	if c.closed {
		c.mu.Unlock()
		ch.initiateClose()
		return nil, false
	}
	if existing := c.datagramChannels[channelID]; existing != nil {
		c.mu.Unlock()
		c.logger.Warn("datagram channel ID collision", "tunnelID", tunnel.tunnelID, "streamID", req.StreamId, "channelID", channelID)
		ch.initiateClose()
		return nil, false
	}
	c.datagramChannels[channelID] = ch
	listener := c.datagramTunnels[tunnel.tunnelID]
	c.mu.Unlock()
	if registry != nil && !registry.registerDatagramChannel(channelID, ch) {
		c.unregisterDatagramChannel(channelID, ch)
		c.logger.Warn("datagram channel ID collision", "tunnelID", tunnel.tunnelID, "streamID", req.StreamId, "channelID", channelID)
		ch.initiateClose()
		return nil, false
	}
	if listener != nil {
		select {
		case listener.conns <- ch:
			return ch, true
		default:
			c.logger.Warn("datagram tunnel conns channel full", "tunnelID", tunnel.tunnelID)
			ch.initiateClose()
		}
	} else {
		c.logger.Warn("no datagram listener for tunnel", "tunnelID", tunnel.tunnelID)
		ch.initiateClose()
	}
	return nil, false
}

func (c *controlChannelImpl) notifyDatagramChannelClose(channel *quicDatagramChannel, streamID string) error {
	c.mu.Lock()
	closed := c.closed
	c.mu.Unlock()
	if closed {
		return nil
	}
	ctx, cancel := c.newCloseContext()
	defer cancel()
	if channel.proxyRspDone != nil {
		select {
		case <-channel.proxyRspDone:
		case <-c.lifecycleCtx.Done():
			return nil
		case <-ctx.Done():
			closeErr := fmt.Errorf("timed out waiting to close datagram channel %q: %w", streamID, context.Cause(ctx))
			c.onError(closeErr)
			return closeErr
		}
	}
	msg := &pb.Message{Payload: &pb.Message_DatagramChannelClose{DatagramChannelClose: &pb.DatagramChannelClose{StreamId: streamID}}}
	err := c.writePbMessageContext(ctx, msg)
	if err == nil {
		return nil
	}
	closeErr := fmt.Errorf("failed to notify engine that datagram channel %q closed: %w", streamID, err)
	var writeErr *controlChannelWriteError
	if errors.As(err, &writeErr) {
		c.onError(closeErr)
	}
	return closeErr
}

// datagramReadLoop reads QUIC datagrams, strips the stream-derived channel ID
// prefix, and routes the payload to the appropriate quicDatagramChannel.
func (c *controlChannelImpl) datagramReadLoop() {
	for {
		data, err := c.datagramProvider.ReceiveDatagram(c.lifecycleCtx)
		if err != nil {
			if c.lifecycleCtx.Err() == nil {
				c.logger.Error("datagram read loop terminated unexpectedly", "error", err)
			}
			return
		}
		if len(data) < datagramChannelIDSize {
			continue
		}
		var channelID datagramChannelID
		copy(channelID[:], data[:datagramChannelIDSize])
		payload := data[datagramChannelIDSize:]
		c.mu.Lock()
		ch := c.datagramChannels[channelID]
		c.mu.Unlock()
		if ch != nil {
			ch.enqueue(payload)
		}
	}
}

func (c *controlChannelImpl) unregisterDatagramChannel(channelID datagramChannelID, ch *quicDatagramChannel) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.datagramChannels == nil {
		return
	}
	if c.datagramChannels[channelID] == ch {
		delete(c.datagramChannels, channelID)
	}
}

func (c *controlChannelImpl) detachDatagramChannelsForTunnelLocked(tunnelID string) []*quicDatagramChannel {
	var channels []*quicDatagramChannel
	for channelID, ch := range c.datagramChannels {
		if ch.laddr != nil && ch.laddr.String() == tunnelID {
			delete(c.datagramChannels, channelID)
			channels = append(channels, ch)
		}
	}
	return channels
}

func (c *controlChannelImpl) writePbMessage(msg *pb.Message) error {
	c.mu.Lock()
	ctx := c.lifecycleCtx
	c.mu.Unlock()
	if ctx == nil {
		return errors.New("control channel lifecycle context is not initialized")
	}
	return c.writePbMessageContext(ctx, msg)
}

func (c *controlChannelImpl) newCloseContext() (context.Context, context.CancelFunc) {
	c.mu.Lock()
	timeout := c.closeTimeout
	c.mu.Unlock()
	if timeout <= 0 {
		timeout = defaultCloseTimeout
	}
	return context.WithTimeout(context.Background(), timeout)
}

func (c *controlChannelImpl) writePbMessageContext(ctx context.Context, msg *pb.Message) error {
	if ctx == nil {
		return errors.New("write context is required")
	}
	if err := c.writeLock.Lock(ctx); err != nil {
		return err
	}
	defer c.writeLock.Unlock()
	if cause := context.Cause(ctx); cause != nil {
		return cause
	}
	c.mu.Lock()
	conn := c.conn
	w := c.w
	c.mu.Unlock()
	if w == nil {
		return errors.New("control channel writer is not initialized")
	}
	var stop func() bool
	var interruptDone chan struct{}
	deadline, hasDeadline := ctx.Deadline()
	if conn != nil {
		if hasDeadline {
			if err := conn.SetWriteDeadline(deadline); err != nil {
				return &controlChannelWriteError{err: fmt.Errorf("failed to set control channel write deadline: %w", err)}
			}
		}
		interruptDone = make(chan struct{})
		stop = context.AfterFunc(ctx, func() {
			_ = conn.SetWriteDeadline(time.Now())
			close(interruptDone)
		})
	}
	err := writePbMessage(w, msg)
	if stop != nil {
		if !stop() {
			<-interruptDone
		}
		if clearErr := conn.SetWriteDeadline(time.Time{}); err == nil && clearErr != nil && !errors.Is(clearErr, net.ErrClosed) && !errors.Is(clearErr, io.ErrClosedPipe) {
			err = fmt.Errorf("failed to clear control channel write deadline: %w", clearErr)
		}
	}
	if cause := context.Cause(ctx); cause != nil {
		return &controlChannelWriteError{err: cause}
	}
	if err != nil && hasDeadline && !time.Now().Before(deadline) {
		<-ctx.Done()
		return &controlChannelWriteError{err: context.Cause(ctx)}
	}
	if err != nil {
		return &controlChannelWriteError{err: err}
	}
	return nil
}

func (c *controlChannelImpl) onError(err error) {
	c.mu.Lock()
	cleanup := c.detachCleanupLocked(err)
	c.mu.Unlock()
	if cleanup != nil {
		cleanup.run()
	}
}

func (c *controlChannelImpl) detachCleanupLocked(err error) *controlChannelCleanup {
	if c.closed {
		return nil
	}
	c.closed = true
	c.err = err
	cleanup := &controlChannelCleanup{
		err:             err,
		preserveStreams: err != nil && !c.closing,
		lifecycleCancel: c.lifecycleCancel,
		conn:            c.conn,
		doneCh:          c.doneCh,
		closedCh:        c.ensureClosedSignalLocked(),
		lifecycleWG:     &c.lifecycleWG,
	}
	for _, p := range c.pendingTunnels {
		cleanup.pendingTunnels = append(cleanup.pendingTunnels, p)
	}
	for _, t := range c.tunnels {
		cleanup.tunnels = append(cleanup.tunnels, t)
	}
	c.pendingTunnels = nil
	c.tunnels = nil
	for _, l := range c.datagramTunnels {
		cleanup.datagramTunnels = append(cleanup.datagramTunnels, l)
	}
	c.datagramTunnels = nil
	for _, ch := range c.datagramChannels {
		cleanup.datagramChannels = append(cleanup.datagramChannels, ch)
	}
	c.datagramChannels = nil
	for _, transport := range c.proxyTransports {
		cleanup.proxyTransports = append(cleanup.proxyTransports, transport)
	}
	c.proxyTransports = nil
	c.lifecycleCancel = nil
	return cleanup
}

func (c *controlChannelCleanup) run() {
	for _, p := range c.pendingTunnels {
		close(p.respCh)
	}
	for _, t := range c.tunnels {
		tunnelErr := c.err
		if c.err != nil {
			tunnelErr = fmt.Errorf("control channel closed: %w", c.err)
		}
		t.onError(tunnelErr)
	}
	if c.lifecycleCancel != nil {
		c.lifecycleCancel()
	}
	for _, listener := range c.datagramTunnels {
		_ = listener.Close()
	}
	for _, channel := range c.datagramChannels {
		if !c.preserveStreams || !channel.registryBacked || !channel.accepted() {
			channel.initiateClose()
		}
	}
	for _, transport := range c.proxyTransports {
		if c.preserveStreams {
			if draining, ok := transport.(*drainingProxyTransport); ok {
				draining.Detach()
				continue
			}
		}
		_ = closeAutoTransport(transport)
	}
	if c.conn != nil {
		_ = c.conn.Close()
	}
	go c.finish()
}

func (c *controlChannelCleanup) finish() {
	if c.lifecycleWG != nil {
		c.lifecycleWG.Wait()
	}
	c.doneCh <- c.err
	close(c.doneCh)
	close(c.closedCh)
}

func (c *controlChannelImpl) ensureClosedSignalLocked() chan struct{} {
	if c.closedCh == nil {
		c.closedCh = make(chan struct{})
	}
	return c.closedCh
}
