// See LICENSE file in the project root for license information.

package webtty

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/creack/pty"
	"github.com/gorilla/websocket"
	"google.golang.org/protobuf/proto"

	rstream "github.com/rstreamlabs/rstream-go"
	"github.com/rstreamlabs/rstream-go/webtty/pb"
)

type session struct {
	selection       *pb.CryptoSelection
	conn            messageConn
	cfg             *ServerConfig
	logger          *slog.Logger
	sessionID       string
	transport       WebTTYTransport
	ctx             context.Context
	cancel          context.CancelFunc
	logProto        bool
	mu              sync.Mutex
	writeMu         sync.Mutex
	lifecycleWG     sync.WaitGroup
	closed          bool
	opening         bool
	shutdownReq     bool
	cmd             *exec.Cmd
	processGroup    childProcessGroup
	ptyFile         *os.File
	stdinPipe       io.WriteCloser
	stdoutPipe      io.ReadCloser
	stderrPipe      io.ReadCloser
	stdinClosed     bool
	doneCh          chan struct{}
	openTimer       *time.Timer
	closeTimer      *time.Timer
	heartbeatTicker *time.Ticker
	streamsActive   int
	streamsEnding   map[pb.Data_Type]bool
	streamsOpen     map[pb.Data_Type]bool
	childDone       bool
	childExitCode   int
	childExited     chan struct{}
	terminationReq  bool
	opened          bool
	disconnecting   bool
	closeErr        error
	payloadCrypto   *PayloadCrypto
	serverNonce     []byte
	acceptedAt      time.Time
	authenticatedAt time.Time
	acceptedLogged  bool
	clientPrincipal string
	clientDeviceID  string
	clientBrowserID string
	clientKeyID     string
	serverKeyID     string
}

type sessionCleanup struct {
	logger       *slog.Logger
	conn         messageConn
	cmd          *exec.Cmd
	processGroup childProcessGroup
	ptyFile      *os.File
	stdinPipe    io.WriteCloser
	stdoutPipe   io.ReadCloser
	stderrPipe   io.ReadCloser
	doneCh       chan struct{}
	attrs        []any
	childDone    bool
	closeFrame   []byte
	lifecycleWG  *sync.WaitGroup
}

type sessionOpenResources struct {
	cmd           *exec.Cmd
	processGroup  childProcessGroup
	ptyFile       *os.File
	stdinPipe     io.WriteCloser
	stdout        io.ReadCloser
	stderr        io.ReadCloser
	payloadCrypto *PayloadCrypto
	streamsActive int
	allocateTTY   bool
}

func (r *sessionOpenResources) close() {
	if r == nil {
		return
	}
	if r.cmd != nil && r.cmd.Process != nil {
		if r.processGroup != nil {
			_ = r.processGroup.close()
		} else {
			_ = killChildProcess(r.cmd)
		}
		_ = r.cmd.Wait()
	}
	if r.processGroup != nil {
		_ = r.processGroup.close()
	}
	if r.ptyFile != nil {
		_ = r.ptyFile.Close()
	}
	if r.stdinPipe != nil {
		_ = r.stdinPipe.Close()
	}
	if r.stdout != nil {
		_ = r.stdout.Close()
	}
	if r.stderr != nil {
		_ = r.stderr.Close()
	}
}

const managedAttachUnsupportedMessage = "managed WebTTY attach is handled by the rstream engine; direct WebTTY servers accept only new Open sessions"

var errWebTTYKnownEndpointRequired = errors.New("WebTTY server requires authenticated E2E with a known server endpoint identity and authenticated negotiation")

var errSessionOperationTimeout = errors.New("operation timeout")

func newSession(conn messageConn, cfg *ServerConfig, logger *slog.Logger, sessionID string, transport WebTTYTransport) *session {
	if logger == nil {
		logger = slog.Default()
	}
	if cfg.MaxMessageSize != nil && *cfg.MaxMessageSize > 0 {
		conn.SetReadLimit(*cfg.MaxMessageSize)
	}
	if cfg.EndpointKeyring != nil {
		cfg = cloneServerConfig(cfg)
	}
	sessionCtx, cancel := context.WithCancel(context.Background())
	s := &session{
		conn:          conn,
		cfg:           cfg,
		logger:        logger,
		sessionID:     sessionID,
		transport:     transport,
		ctx:           sessionCtx,
		cancel:        cancel,
		logProto:      strings.EqualFold(strings.TrimSpace(rstream.Channel), "dev"),
		doneCh:        make(chan struct{}),
		childExited:   make(chan struct{}),
		payloadCrypto: cfg.PayloadCrypto,
		acceptedAt:    time.Now(),
	}
	if cfg.HeartbeatInterval != nil && *cfg.HeartbeatInterval > 0 {
		s.heartbeatTicker = time.NewTicker(*cfg.HeartbeatInterval)
	}
	if cfg.SessionOpenDeadline != nil && *cfg.SessionOpenDeadline > 0 {
		timer := time.AfterFunc(*cfg.SessionOpenDeadline, func() {
			s.onOpenTimeout()
		})
		s.mu.Lock()
		if s.closed {
			timer.Stop()
		} else {
			s.openTimer = timer
		}
		s.mu.Unlock()
	}
	return s
}

func (s *session) run() {
	if err := s.cfg.CryptoPolicy.Validate(); err != nil {
		s.error(err)
		return
	}
	initial, err := s.readInitialMessageIfNeeded()
	if err != nil {
		s.error(err)
		return
	}
	if err := s.validateE2EConfig(); err != nil {
		s.error(err)
		return
	}
	if err := s.sendServerHelloIfConfigured(); err != nil {
		s.error(err)
		return
	}
	s.mu.Lock()
	if !s.closed {
		s.startLoopLocked(func() { s.readLoop(initial) })
	}
	s.mu.Unlock()
	<-s.doneCh
}

func (s *session) startLoopLocked(loop func()) {
	s.lifecycleWG.Add(1)
	go func() {
		defer s.lifecycleWG.Done()
		loop()
	}()
}

func (s *session) validateE2EConfig() error {
	if err := validateFIPSWebTTYTransport(s.transport); err != nil {
		return err
	}
	if err := validateFIPSWebTTYServerConfig(s.cfg); err != nil {
		return err
	}
	if s.cfg == nil || s.cfg.PayloadCryptoResolver == nil {
		return nil
	}
	if s.cfg.EndpointIdentity == nil {
		return fmt.Errorf("WebTTY E2E server requires an endpoint identity")
	}
	if s.cfg.RequireClientProof == nil || !*s.cfg.RequireClientProof {
		return fmt.Errorf("WebTTY E2E server requires client proof")
	}
	return nil
}

func (s *session) done() <-chan struct{} {
	return s.doneCh
}

func (s *session) shutdown(ctx context.Context) {
	s.mu.Lock()
	done := s.done()
	if s.closed {
		s.mu.Unlock()
		s.waitForCleanup(ctx, done)
		return
	}
	s.shutdownReq = true
	cmd := s.cmd
	processGroup := s.processGroup
	ptyFile := s.ptyFile
	childDone := s.childDone
	s.mu.Unlock()
	if cmd == nil || cmd.Process == nil {
		s.close()
		return
	}
	if !childDone {
		if err := requestChildShutdown(cmd, ptyFile, processGroup); err != nil {
			s.logger.Debug("failed to request child process shutdown", "error", err)
		} else {
			s.logger.Debug("requested child process shutdown")
		}
	}
	select {
	case <-done:
		return
	case <-ctx.Done():
	}
	s.mu.Lock()
	cmd = s.cmd
	processGroup = s.processGroup
	childDone = s.childDone
	s.mu.Unlock()
	if cmd != nil && cmd.Process != nil && !childDone {
		if err := killOwnedChild(cmd, processGroup); err != nil && !errors.Is(err, os.ErrProcessDone) {
			s.logger.Warn("failed to force kill child process", "error", err)
		}
	}
	s.close()
	s.waitForCleanup(ctx, done)
}

func (s *session) waitForCleanup(ctx context.Context, done <-chan struct{}) {
	select {
	case <-done:
		return
	case <-ctx.Done():
		_ = s.conn.Close()
	}
	timer := time.NewTimer(250 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-done:
	case <-timer.C:
	}
}

func signalChildInterrupt(cmd *exec.Cmd) error {
	if cmd == nil || cmd.Process == nil {
		return nil
	}
	if err := interruptChildProcess(cmd); err != nil {
		return err
	}
	return nil
}

func requestChildShutdown(cmd *exec.Cmd, ptyFile *os.File, group childProcessGroup) error {
	if group != nil {
		return group.interrupt()
	}
	if ptyFile != nil {
		return hangupChildProcess(cmd)
	}
	return signalChildInterrupt(cmd)
}

func (s *session) readLoop(initial *pb.Message) {
	if initial != nil {
		err := s.handleMessage(initial)
		if err != nil {
			s.error(err)
		}
		if err != nil || s.isClosed() {
			return
		}
	}
	for {
		mt, data, err := s.conn.ReadMessage()
		if !s.onIncomingMessage(mt, data, err) {
			return
		}
	}
}

func (s *session) isClosed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}

func (s *session) readInitialMessageIfNeeded() (*pb.Message, error) {
	negotiated := s.cfg.EndpointKeyring != nil
	if negotiated {
		if s.cfg.EndpointIdentity != nil || s.cfg.PayloadCrypto != nil || s.cfg.PayloadCryptoResolver != nil {
			return nil, ErrInvalidCryptoPolicy
		}
	} else if s.cfg.EndpointIdentity != nil {
		public := s.cfg.EndpointIdentity.Public()
		suite, err := s.cfg.CryptoPolicy.checkIdentity(&public)
		if err != nil {
			return nil, err
		}
		negotiated = suite.ID == CryptoSuiteXWingComposite || suite.Signature == SignatureSuiteECDSAP384SHA384
	} else if s.cfg.CryptoPolicy.configured() {
		return nil, ErrNoCryptoSuite
	}
	if negotiated || s.cfg.CryptoPolicy.configured() {
		if webTTYAuthRequirement(s.cfg) != AuthRequirementClientProof || s.cfg.RequireSessionKeyGrant == nil || !*s.cfg.RequireSessionKeyGrant {
			return nil, ErrInvalidCryptoPolicy
		}
	}
	if !negotiated && (s.transport != WebTTYTransportWebTransport || s.cfg.EndpointIdentity == nil) {
		return nil, nil
	}
	mt, data, err := s.conn.ReadMessage()
	if err != nil {
		return nil, err
	}
	if mt != websocket.BinaryMessage {
		return nil, fmt.Errorf("unexpected message type: %d", mt)
	}
	var msg pb.Message
	if err := proto.Unmarshal(data, &msg); err != nil {
		return nil, fmt.Errorf("failed to unmarshal protobuf: %w", err)
	}
	s.logProtoMessage("received", &msg)
	if negotiated {
		if msg.GetClientHello() == nil {
			_ = s.sendError(errWebTTYKnownEndpointRequired)
			// The WebTransport close capsule can arrive before the stream's last
			// message. Repeat only this public protocol reason on the session.
			if conn, ok := s.conn.(*webTransportMessageConn); ok {
				_ = conn.closeWithReason(errWebTTYKnownEndpointRequired.Error())
			}
			return nil, errWebTTYKnownEndpointRequired
		}
		if err := s.negotiate(msg.GetClientHello(), time.Now()); err != nil {
			if errors.Is(err, ErrInvalidCryptoPolicy) || errors.Is(err, ErrNoCryptoSuite) {
				_ = s.sendError(err)
			}
			return nil, err
		}
		return nil, nil
	}
	if hello := msg.GetClientHello(); hello != nil {
		if hello.Offer != nil || hello.ProtocolVersion != pb.ProtocolVersion_PROTOCOL_VERSION_WEBTTY_1 {
			return nil, ErrInvalidCryptoPolicy
		}
		return nil, nil
	}
	return &msg, nil
}

func (s *session) heartbeatLoop() {
	if s.heartbeatTicker == nil {
		return
	}
	defer s.heartbeatTicker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-s.heartbeatTicker.C:
			if !s.doSendHeartbeat() {
				return
			}
		}
	}
}

func (s *session) copyStreamLoop(r io.Reader, t pb.Data_Type) {
	buf := make([]byte, 4096)
	for {
		n, err := r.Read(buf)
		if n > 0 && !s.onReadStream(t, buf[:n], nil) {
			return
		}
		if err != nil && !s.onReadStream(t, nil, err) {
			return
		}
	}
}

func (s *session) copyStdoutLoop(r io.Reader) {
	s.copyStreamLoop(r, pb.Data_TYPE_STDOUT)
}

func (s *session) copyStderrLoop(r io.Reader) {
	s.copyStreamLoop(r, pb.Data_TYPE_STDERR)
}

func (s *session) waitProcessLoop(cmd *exec.Cmd) {
	err := cmd.Wait()
	exitCode := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			exitCode = ee.ExitCode()
			err = nil
		}
	}
	_ = s.onChildExit(exitCode, err)
}

func (s *session) waitOwnedProcessExit() {
	s.mu.Lock()
	group := s.processGroup
	s.mu.Unlock()
	if group != nil {
		if err := group.waitForExit(); err != nil {
			s.error(fmt.Errorf("failed to clean up WebTTY process group: %w", err))
		}
	}
}

func (s *session) onIncomingMessage(messageType int, p []byte, err error) bool {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return false
	}
	expectedClose := err != nil && (isExpectedWebTTYPeerCloseError(err) || s.disconnecting || s.shutdownReq)
	s.mu.Unlock()
	if expectedClose {
		s.close()
		return false
	}
	if err == nil && messageType != websocket.BinaryMessage {
		err = fmt.Errorf("unexpected message type: %d", messageType)
	}
	var msg pb.Message
	if err == nil {
		if err = proto.Unmarshal(p, &msg); err != nil {
			err = fmt.Errorf("failed to unmarshal protobuf: %w", err)
		}
	}
	if err == nil {
		s.logProtoMessage("received", &msg)
		err = s.handleMessage(&msg)
	}
	if err != nil {
		s.error(err)
	}
	return err == nil
}

func (s *session) doSendHeartbeat() bool {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return false
	}
	s.mu.Unlock()
	err := s.sendHeartbeat()
	if err != nil {
		s.error(err)
	}
	return err == nil
}

func isExpectedWebTTYPeerCloseError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, io.EOF) || errors.Is(err, os.ErrClosed) || isRemoteWebTTYStreamClose(err) {
		return true
	}
	return websocket.IsCloseError(
		err,
		websocket.CloseNormalClosure,
		websocket.CloseGoingAway,
		websocket.CloseAbnormalClosure,
	)
}

func (s *session) onReadStream(t pb.Data_Type, p []byte, err error) bool {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return false
	}
	eos := isStreamEOS(err, s.ptyFile != nil)
	if eos && s.streamsOpen != nil {
		if !s.streamsOpen[t] || s.streamsEnding[t] {
			s.mu.Unlock()
			return false
		}
		s.streamsEnding[t] = true
	}
	s.mu.Unlock()
	if err != nil {
		s.logger.Debug("stream closed", "stream", t.String(), "eos", eos, "error", err)
	}
	if eos {
		err = s.sendEOS(t)
		if err == nil {
			s.mu.Lock()
			if s.streamsOpen != nil {
				delete(s.streamsOpen, t)
				delete(s.streamsEnding, t)
				s.streamsActive = len(s.streamsOpen)
			} else if s.streamsActive > 0 {
				s.streamsActive--
			}
			shouldClose := s.streamsActive == 0 && s.childDone
			s.mu.Unlock()
			if shouldClose {
				err = s.doClose()
			}
		}
	} else if err == nil {
		chunk := append([]byte(nil), p...)
		err = s.sendData(t, chunk)
	}
	if err != nil {
		s.error(err)
	}
	return err == nil && !eos
}

func (s *session) onChildExit(exitCode int, err error) bool {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return false
	}
	if err == nil {
		if !s.childDone && s.childExited != nil {
			close(s.childExited)
		}
		s.childDone = true
		s.childExitCode = exitCode
		shouldClose := s.streamsActive == 0
		s.mu.Unlock()
		s.logger.Info("child process exited", "exit_code", exitCode)
		if shouldClose {
			err = s.doClose()
		}
	} else {
		s.mu.Unlock()
	}
	if err != nil {
		s.error(err)
	}
	return err == nil
}

func (s *session) handleMessage(m *pb.Message) error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return errors.New("session is closed")
	}
	s.mu.Unlock()
	if m == nil {
		return errors.New("missing message")
	}
	switch payload := m.Payload.(type) {
	case *pb.Message_Open:
		return s.handleOpen(payload.Open)
	case *pb.Message_Attach:
		err := errors.New(managedAttachUnsupportedMessage)
		_ = s.sendError(err)
		return err
	case *pb.Message_Data:
		return s.handleData(payload.Data)
	case *pb.Message_Terminate:
		return s.handleTerminate()
	case *pb.Message_Error:
		if payload.Error == nil || strings.TrimSpace(payload.Error.Msg) == "" {
			return fmt.Errorf("client error")
		}
		return fmt.Errorf("client error (%s)", payload.Error.Msg)
	case *pb.Message_Heartbeat:
		return nil
	case *pb.Message_ClientHello:
		return ErrInvalidCryptoPolicy
	case *pb.Message_Parameter:
		if payload.Parameter == nil {
			return fmt.Errorf("missing parameter")
		}
		switch parameter := payload.Parameter.Parameter.(type) {
		case *pb.Parameter_TerminalSize:
			return s.doResize(parameter.TerminalSize)
		default:
			return fmt.Errorf("unexpected parameter type: %T", parameter)
		}
	default:
		return fmt.Errorf("unexpected message payload type: %T", payload)
	}
}

func (s *session) waitPipedProcessLoop(cmd *exec.Cmd, stdout, stderr io.Reader) {
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		s.copyStdoutLoop(stdout)
	}()
	go func() {
		defer wg.Done()
		s.copyStderrLoop(stderr)
	}()
	s.waitOwnedProcessExit()
	wg.Wait()
	s.waitProcessLoop(cmd)
}

func usernameVariantFromProto(username *pb.Username) *UsernameVariant {
	if username == nil {
		return nil
	}
	switch p := username.Payload.(type) {
	case *pb.Username_Name:
		return &UsernameVariant{Name: &p.Name}
	case *pb.Username_Id:
		id := p.Id
		return &UsernameVariant{UID: &id}
	default:
		return nil
	}
}

func (s *session) handleOpen(openCfg *pb.Open) error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return errors.New("session is closed")
	}
	if s.cmd != nil || s.opening {
		s.mu.Unlock()
		return errors.New("process already started")
	}
	s.opening = true
	s.mu.Unlock()
	resources, err := s.prepareOpen(openCfg)
	if err != nil {
		s.mu.Lock()
		s.opening = false
		closed := s.closed
		s.mu.Unlock()
		s.logSessionRejected(err)
		if closed {
			return err
		}
		if sendErr := s.sendError(err); sendErr != nil {
			return sendErr
		}
		s.startCloseHandshake()
		return nil
	}
	s.mu.Lock()
	s.opening = false
	if s.closed {
		s.mu.Unlock()
		resources.close()
		return errors.New("session is closed")
	}
	s.payloadCrypto = resources.payloadCrypto
	s.ptyFile = resources.ptyFile
	s.stdinPipe = resources.stdinPipe
	s.stdoutPipe = resources.stdout
	s.stderrPipe = resources.stderr
	s.cmd = resources.cmd
	s.processGroup = resources.processGroup
	s.streamsActive = resources.streamsActive
	s.streamsEnding = make(map[pb.Data_Type]bool, resources.streamsActive)
	s.streamsOpen = make(map[pb.Data_Type]bool, resources.streamsActive)
	s.streamsOpen[pb.Data_TYPE_STDOUT] = true
	if !resources.allocateTTY {
		s.streamsOpen[pb.Data_TYPE_STDERR] = true
	}
	s.opened = true
	if s.openTimer != nil {
		s.openTimer.Stop()
		s.openTimer = nil
	}
	shutdownReq := s.shutdownReq
	startHeartbeat := s.heartbeatTicker != nil
	allocateTTY := resources.allocateTTY
	s.mu.Unlock()
	// Publish process state before the ACK so client input is safe, but do not let output overtake the ACK on the wire.
	if err := s.sendAck(); err != nil {
		return err
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		resources.close()
		return errors.New("session is closed")
	}
	if allocateTTY {
		s.startLoopLocked(func() {
			s.waitOwnedProcessExit()
			s.waitProcessLoop(resources.cmd)
		})
		s.startLoopLocked(func() { s.copyStdoutLoop(resources.ptyFile) })
	} else {
		s.startLoopLocked(func() { s.waitPipedProcessLoop(resources.cmd, resources.stdout, resources.stderr) })
	}
	if startHeartbeat {
		s.startLoopLocked(s.heartbeatLoop)
	}
	s.mu.Unlock()
	if shutdownReq {
		if err := requestChildShutdown(resources.cmd, resources.ptyFile, resources.processGroup); err != nil {
			s.logger.Debug("failed to request child process shutdown", "error", err)
		} else {
			s.logger.Debug("requested child process shutdown")
		}
	}
	return nil
}

func (s *session) prepareOpen(openCfg *pb.Open) (*sessionOpenResources, error) {
	if openCfg == nil || openCfg.Config == nil {
		return nil, fmt.Errorf("missing open config")
	}
	if err := s.verifyClientProof(s.ctx, openCfg); err != nil {
		return nil, err
	}
	s.logSessionAccepted()
	uv := usernameVariantFromProto(openCfg.Config.Username)
	identity, err := resolveExecutionIdentity(s.cfg, uv)
	if err != nil {
		return nil, err
	}
	resources := &sessionOpenResources{}
	requireSessionKeyGrant := s.cfg.RequireSessionKeyGrant != nil && *s.cfg.RequireSessionKeyGrant
	if openCfg.SessionKeyGrant == nil && requireSessionKeyGrant {
		return nil, fmt.Errorf("E2E session key grant is required")
	}
	if openCfg.SessionKeyGrant != nil && s.cfg.PayloadCryptoResolver == nil {
		return nil, fmt.Errorf("E2E session key grant was provided but no resolver is configured")
	}
	if openCfg.SessionKeyGrant != nil {
		resources.payloadCrypto, err = s.cfg.PayloadCryptoResolver(s.ctx, sessionKeyGrantFromProto(openCfg.SessionKeyGrant))
		if err != nil {
			return nil, fmt.Errorf("failed to resolve session key grant: %w", err)
		}
	} else {
		resources.payloadCrypto = s.cfg.PayloadCrypto
	}
	ui := identity.userInfo
	workdir := ui.Home
	if wd := openCfg.Config.Workdir; wd != nil && wd.Value != "" {
		workdir = wd.Value
	}
	cmdArgs := openCfg.Config.CmdArgs
	if len(cmdArgs) == 0 {
		cmdArgs = []string{ui.Shell}
	}
	exe, args := cmdArgs[0], cmdArgs[1:]
	resources.allocateTTY = openCfg.Config.Options.GetAllocateTty()
	backend := "pipe"
	if resources.allocateTTY {
		backend = "tty"
	}
	s.logger.Info("starting child process", "backend", backend, "exe", exe, "args_count", len(args), "workdir", workdir, "execution_mode", executionModeLogValue(s.cfg))
	exePath, err := resolveExecutable(exe, workdir)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(exePath, args...)
	cmd.Dir = workdir
	env := BuildEnvironment(openCfg.Config.EnvVars)
	addExecutionEnvironment(&env, identity)
	for key, value := range *s.cfg.EnvVars {
		AddEnvironmentVariable(&env, key, value, false)
	}
	cmd.Env = env
	if identity.credentialRequired {
		if err := SetupCredential(cmd, ui); err != nil {
			return nil, fmt.Errorf("failed to switch user: %w", err)
		}
	}
	resources.cmd = cmd
	prepareChildProcess(cmd, resources.allocateTTY)
	if resources.allocateTTY {
		resources.ptyFile, err = pty.Start(cmd)
		if err != nil {
			resources.close()
			return nil, err
		}
		resources.streamsActive = 1
		resources.processGroup = ownChildProcess(cmd)
		return resources, nil
	}
	resources.stdout, err = cmd.StdoutPipe()
	if err != nil {
		resources.close()
		return nil, err
	}
	resources.stderr, err = cmd.StderrPipe()
	if err != nil {
		resources.close()
		return nil, err
	}
	resources.stdinPipe, err = cmd.StdinPipe()
	if err != nil {
		resources.close()
		return nil, err
	}
	resources.processGroup, err = startChildProcess(cmd)
	if err != nil {
		resources.close()
		return nil, err
	}
	resources.streamsActive = 2
	return resources, nil
}

func (s *session) handleData(d *pb.Data) error {
	if d == nil {
		return errors.New("missing data message")
	}
	if d.Type != pb.Data_TYPE_STDIN {
		return fmt.Errorf("unexpected data type: %v", d.Type)
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return errors.New("session is closed")
	}
	ptyFile := s.ptyFile
	stdinPipe := s.stdinPipe
	stdinClosed := s.stdinClosed
	payloadCrypto := s.payloadCrypto
	ctx := s.ctx
	if _, ok := d.Payload.(*pb.Data_Eos); ok && ptyFile == nil && !stdinClosed && stdinPipe != nil {
		s.stdinClosed = true
		s.stdinPipe = nil
	}
	s.mu.Unlock()
	switch payload := d.Payload.(type) {
	case *pb.Data_Eos:
		if ptyFile != nil {
			return nil
		}
		if stdinClosed {
			return nil
		}
		if stdinPipe != nil {
			s.logger.Debug("closing stdin after receiving eos from peer")
			if err := stdinPipe.Close(); err != nil && !errors.Is(err, os.ErrClosed) && !errors.Is(err, io.ErrClosedPipe) {
				return err
			}
			return nil
		}
	case *pb.Data_Data:
		if stdinClosed {
			return nil
		}
		return s.writeStdinPayload(ptyFile, stdinPipe, payload.Data)
	case *pb.Data_EncryptedData:
		if stdinClosed {
			return nil
		}
		if payloadCrypto == nil || payloadCrypto.DecryptStdin == nil {
			return fmt.Errorf("encrypted WebTTY stdin payload requires a decrypt hook")
		}
		decrypted, err := payloadCrypto.DecryptStdin(ctx, encryptedPayloadFromProto(payload.EncryptedData))
		if err != nil {
			return fmt.Errorf("failed to decrypt stdin payload: %w", err)
		}
		return s.writeStdinPayload(ptyFile, stdinPipe, decrypted)
	default:
		return fmt.Errorf("unexpected data payload type: %T", payload)
	}
	return errors.New("no PTY and no stdin pipe")
}

func (s *session) writeStdinPayload(ptyFile *os.File, stdinPipe io.WriteCloser, payload []byte) error {
	if ptyFile != nil {
		_, err := ptyFile.Write(payload)
		return err
	}
	if stdinPipe != nil {
		_, err := stdinPipe.Write(payload)
		if err == nil || !isPipeWriteClosed(err) {
			return err
		}
		s.mu.Lock()
		s.stdinClosed = true
		s.stdinPipe = nil
		s.mu.Unlock()
		if err := stdinPipe.Close(); err != nil && !isPipeWriteClosed(err) {
			return err
		}
		return nil
	}
	return errors.New("no PTY and no stdin pipe")
}

func (s *session) doResize(ts *pb.TerminalSize) error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return errors.New("session is closed")
	}
	ptyFile := s.ptyFile
	s.mu.Unlock()
	if ts == nil {
		return fmt.Errorf("missing terminal size")
	}
	if ptyFile == nil {
		return fmt.Errorf("no PTY file descriptor")
	}
	return pty.Setsize(ptyFile, &pty.Winsize{Rows: uint16(ts.Row), Cols: uint16(ts.Col)})
}

func (s *session) doClose() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return errors.New("session is closed")
	}
	if !s.childDone {
		s.mu.Unlock()
		return errors.New("child process is still running")
	}
	if s.streamsActive > 0 {
		s.mu.Unlock()
		return errors.New("streams are still active")
	}
	exitCode := s.childExitCode
	s.mu.Unlock()
	err := s.sendClose(exitCode)
	if err == nil {
		s.startCloseHandshake()
	}
	return err
}

func (s *session) error(err error) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	if s.closeErr == nil {
		s.closeErr = err
	}
	s.mu.Unlock()
	s.logger.Warn("session error", "reason_code", webTTYSessionErrorReasonCode(err), "error", err)
	s.close()
}

func (s *session) close() {
	s.mu.Lock()
	cleanup := s.detachCleanupLocked()
	s.mu.Unlock()
	if cleanup != nil {
		cleanup.run()
	}
}

func (s *session) detachCleanupLocked() *sessionCleanup {
	if s.closed {
		return nil
	}
	s.closed = true
	s.cancel()
	if s.openTimer != nil {
		s.openTimer.Stop()
	}
	if s.closeTimer != nil {
		s.closeTimer.Stop()
	}
	if s.heartbeatTicker != nil {
		s.heartbeatTicker.Stop()
	}
	attrs := s.sessionAuditAttrsLocked()
	attrs = append(attrs,
		"duration_ms", time.Since(s.acceptedAt).Milliseconds(),
		"opened", s.opened,
		"authenticated", !s.authenticatedAt.IsZero(),
		"child_done", s.childDone,
	)
	if s.childDone {
		attrs = append(attrs, "exit_code", s.childExitCode)
	}
	attrs = appendSessionPolicyAttrs(attrs, s.cfg)
	if s.closeErr != nil {
		attrs = append(attrs, "reason_code", webTTYSessionErrorReasonCode(s.closeErr), "error", s.closeErr)
	}
	return &sessionCleanup{
		logger:       s.logger,
		conn:         s.conn,
		cmd:          s.cmd,
		processGroup: s.processGroup,
		ptyFile:      s.ptyFile,
		stdinPipe:    s.stdinPipe,
		stdoutPipe:   s.stdoutPipe,
		stderrPipe:   s.stderrPipe,
		doneCh:       s.doneCh,
		attrs:        attrs,
		childDone:    s.childDone,
		closeFrame:   websocket.FormatCloseMessage(websocket.CloseNormalClosure, "finished"),
		lifecycleWG:  &s.lifecycleWG,
	}
}

func (c *sessionCleanup) run() {
	if c.cmd != nil && c.cmd.Process != nil && !c.childDone {
		if err := killOwnedChild(c.cmd, c.processGroup); err != nil && !errors.Is(err, os.ErrProcessDone) {
			c.logger.Debug("failed to kill child on close", "error", err)
		}
	}
	if c.processGroup != nil {
		if err := c.processGroup.close(); err != nil {
			c.logger.Warn("failed to close WebTTY process group", "error", err)
		}
	}
	if c.ptyFile != nil {
		_ = c.ptyFile.Close()
	}
	if c.stdinPipe != nil {
		_ = c.stdinPipe.Close()
	}
	if c.stdoutPipe != nil {
		_ = c.stdoutPipe.Close()
	}
	if c.stderrPipe != nil {
		_ = c.stderrPipe.Close()
	}
	_ = c.conn.WriteControl(websocket.CloseMessage, c.closeFrame, time.Now().Add(time.Second))
	_ = c.conn.Close()
	go c.finish()
}

func (c *sessionCleanup) finish() {
	if c.lifecycleWG != nil {
		c.lifecycleWG.Wait()
	}
	c.logger.Info("session closed", c.attrs...)
	close(c.doneCh)
}

func (s *session) onOpenTimeout() {
	s.mu.Lock()
	if s.closed || s.opened {
		s.mu.Unlock()
		return
	}
	if s.closeErr == nil {
		s.closeErr = errSessionOperationTimeout
	}
	err := s.closeErr
	s.mu.Unlock()
	s.logger.Warn("session open timeout", "error", err)
	s.close()
}

func (s *session) onCloseTimeout() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	if s.closeErr == nil {
		s.closeErr = errSessionOperationTimeout
	}
	err := s.closeErr
	s.mu.Unlock()
	s.logger.Warn("session close timeout", "error", err)
	s.close()
}

func (s *session) startCloseHandshake() {
	s.mu.Lock()
	if s.closed || s.disconnecting {
		s.mu.Unlock()
		return
	}
	s.disconnecting = true
	closeDeadline := time.Duration(0)
	if s.cfg != nil && s.cfg.SessionCloseDeadline != nil {
		closeDeadline = *s.cfg.SessionCloseDeadline
	}
	if closeDeadline > 0 {
		s.closeTimer = time.AfterFunc(closeDeadline, s.onCloseTimeout)
	}
	deadline := time.Now().Add(time.Second)
	if closeDeadline > 0 {
		deadline = time.Now().Add(closeDeadline)
	}
	s.mu.Unlock()
	if err := s.conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, "finished"), deadline); err != nil {
		s.close()
	}
}

func (s *session) sendAck() error {
	s.mu.Lock()
	ack := &pb.Ack{}
	if s.processGroup != nil {
		ack.Capabilities = []pb.SessionCapability{pb.SessionCapability_SESSION_CAPABILITY_TERMINATE}
	}
	s.mu.Unlock()
	msg := &pb.Message{Payload: &pb.Message_Ack{Ack: ack}}
	return s.writeMessage(msg)
}

func (s *session) sendError(err error) error {
	if protocolError, ok := webTTYProtocolErrorForError(err); ok {
		msg := &pb.Message{Payload: &pb.Message_ProtocolError{ProtocolError: protocolError}}
		return s.writeMessage(msg)
	}
	msg := &pb.Message{Payload: &pb.Message_Error{Error: &pb.Error{Msg: err.Error()}}}
	return s.writeMessage(msg)
}

func webTTYProtocolErrorForError(err error) (*pb.ProtocolError, bool) {
	switch {
	case errors.Is(err, errWebTTYKnownEndpointRequired):
		return &pb.ProtocolError{Code: pb.ProtocolErrorCode_PROTOCOL_ERROR_CODE_UNKNOWN_SERVER, Msg: err.Error()}, true
	case errors.Is(err, ErrInvalidCryptoPolicy), errors.Is(err, ErrNoCryptoSuite):
		return &pb.ProtocolError{Code: pb.ProtocolErrorCode_PROTOCOL_ERROR_CODE_UNSUPPORTED_SUITE, Msg: err.Error()}, true
	case errors.Is(err, errWebTTYClientProofRequired):
		return &pb.ProtocolError{
			Code: pb.ProtocolErrorCode_PROTOCOL_ERROR_CODE_CLIENT_PROOF_REQUIRED,
			Msg:  err.Error(),
		}, true
	case errors.Is(err, errWebTTYClientProofInvalid):
		return &pb.ProtocolError{
			Code: pb.ProtocolErrorCode_PROTOCOL_ERROR_CODE_CLIENT_PROOF_INVALID,
			Msg:  err.Error(),
		}, true
	case errors.Is(err, errWebTTYClientProofUnauthorized):
		return &pb.ProtocolError{
			Code: pb.ProtocolErrorCode_PROTOCOL_ERROR_CODE_CLIENT_UNAUTHORIZED,
			Msg:  err.Error(),
		}, true
	default:
		return nil, false
	}
}

func (s *session) sendHeartbeat() error {
	msg := &pb.Message{Payload: &pb.Message_Heartbeat{Heartbeat: &pb.Heartbeat{}}}
	return s.writeMessage(msg)
}

func (s *session) sendData(t pb.Data_Type, chunk []byte) error {
	msg, err := s.dataMessage(s.ctx, t, chunk)
	if err != nil {
		return err
	}
	return s.writeMessage(msg)
}

func (s *session) dataMessage(ctx context.Context, t pb.Data_Type, chunk []byte) (*pb.Message, error) {
	var encrypt PayloadEncryptFunc
	s.mu.Lock()
	payloadCrypto := s.payloadCrypto
	s.mu.Unlock()
	if payloadCrypto != nil {
		switch t {
		case pb.Data_TYPE_STDOUT:
			encrypt = payloadCrypto.EncryptStdout
		case pb.Data_TYPE_STDERR:
			encrypt = payloadCrypto.EncryptStderr
		}
	}
	if encrypt == nil {
		return &pb.Message{Payload: &pb.Message_Data{Data: &pb.Data{Type: t, Payload: &pb.Data_Data{Data: cloneBytes(chunk)}}}}, nil
	}
	encrypted, err := encrypt(ctx, cloneBytes(chunk))
	if err != nil {
		return nil, fmt.Errorf("failed to encrypt %s payload: %w", t.String(), err)
	}
	return &pb.Message{Payload: &pb.Message_Data{Data: &pb.Data{Type: t, Payload: &pb.Data_EncryptedData{EncryptedData: encryptedPayloadToProto(encrypted)}}}}, nil
}

func (s *session) sendEOS(t pb.Data_Type) error {
	msg := &pb.Message{Payload: &pb.Message_Data{Data: &pb.Data{Type: t, Payload: &pb.Data_Eos{Eos: &pb.EndOfStream{}}}}}
	return s.writeMessage(msg)
}

func (s *session) sendClose(code int) error {
	msg := &pb.Message{Payload: &pb.Message_Close{Close: &pb.Close{ReturnCode: int32(code)}}}
	return s.writeMessage(msg)
}

func (s *session) writeMessage(m *pb.Message) error {
	s.logProtoMessage("sending", m)
	data, err := proto.Marshal(m)
	if err != nil {
		return fmt.Errorf("failed to marshal protobuf: %w", err)
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return errors.New("session is closed")
	}
	closeDeadline := time.Duration(0)
	if s.cfg != nil && s.cfg.SessionCloseDeadline != nil {
		closeDeadline = *s.cfg.SessionCloseDeadline
	}
	s.mu.Unlock()
	if closeDeadline > 0 {
		if err := s.conn.SetWriteDeadline(time.Now().Add(closeDeadline)); err != nil {
			return err
		}
		defer s.conn.SetWriteDeadline(time.Time{})
	}
	return s.conn.WriteMessage(websocket.BinaryMessage, data)
}

func (s *session) logProtoMessage(direction string, m *pb.Message) {
	if !s.logProto {
		return
	}
	s.logger.Debug("protobuf message", "direction", direction, "payload_type", webTTYMessageType(m))
}
