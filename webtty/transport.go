// See LICENSE file in the project root for license information.

package webtty

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/quic-go/webtransport-go"
)

type WebTTYTransport string

const (
	WebTTYTransportWebSocket    WebTTYTransport = "websocket"
	WebTTYTransportPlain        WebTTYTransport = "plain"
	WebTTYTransportWebTransport WebTTYTransport = "webtransport"
)

type messageConn interface {
	Close() error
	ReadMessage() (int, []byte, error)
	SetReadLimit(int64)
	SetWriteDeadline(time.Time) error
	WriteControl(int, []byte, time.Time) error
	WriteMessage(int, []byte) error
}

type plainMessageConn struct {
	conn      net.Conn
	readLimit int64
}

func newPlainMessageConn(conn net.Conn) *plainMessageConn {
	return &plainMessageConn{conn: conn}
}

func (c *plainMessageConn) Close() error {
	return c.conn.Close()
}

func (c *plainMessageConn) ReadMessage() (int, []byte, error) {
	var header [4]byte
	if _, err := io.ReadFull(c.conn, header[:]); err != nil {
		return 0, nil, err
	}
	size := binary.BigEndian.Uint32(header[:])
	if c.readLimit > 0 && int64(size) > c.readLimit {
		return 0, nil, fmt.Errorf("plain WebTTY message size %d exceeds read limit %d", size, c.readLimit)
	}
	maxInt := int(^uint(0) >> 1)
	if uint64(size) > uint64(maxInt) {
		return 0, nil, fmt.Errorf("plain WebTTY message size %d exceeds platform limit", size)
	}
	payload := make([]byte, int(size))
	if _, err := io.ReadFull(c.conn, payload); err != nil {
		return 0, nil, err
	}
	return websocket.BinaryMessage, payload, nil
}

func (c *plainMessageConn) SetReadLimit(limit int64) {
	c.readLimit = limit
}

func (c *plainMessageConn) SetWriteDeadline(deadline time.Time) error {
	return c.conn.SetWriteDeadline(deadline)
}

func (c *plainMessageConn) WriteControl(_ int, _ []byte, _ time.Time) error {
	// Plain sessions have no transport-level control frame. The protobuf Close
	// message is their terminal record, so the sender must keep the transport
	// open until the peer consumes that record and closes its side. Closing or
	// half-closing here can discard buffered terminal frames inside a tunnel.
	return nil
}

func (c *plainMessageConn) WriteMessage(messageType int, payload []byte) error {
	switch messageType {
	case websocket.BinaryMessage:
		if uint64(len(payload)) > uint64(^uint32(0)) {
			return fmt.Errorf("plain WebTTY message size %d exceeds uint32 frame limit", len(payload))
		}
		var header [4]byte
		binary.BigEndian.PutUint32(header[:], uint32(len(payload)))
		if _, err := c.conn.Write(header[:]); err != nil {
			return err
		}
		_, err := c.conn.Write(payload)
		return err
	case websocket.CloseMessage:
		return c.conn.Close()
	default:
		return fmt.Errorf("plain WebTTY transport only supports binary messages, got type %d", messageType)
	}
}

type webTransportMessageConn struct {
	session   webTransportSession
	stream    *webtransport.Stream
	readLimit int64
	closeOnce sync.Once
}

type webTransportSession interface {
	CloseWithError(webtransport.SessionErrorCode, string) error
}

func newWebTransportMessageConn(session *webtransport.Session, stream *webtransport.Stream) *webTransportMessageConn {
	return &webTransportMessageConn{session: session, stream: stream}
}

func (c *webTransportMessageConn) Close() error {
	return c.closeWithReason("")
}

func (c *webTransportMessageConn) closeWithReason(reason string) error {
	var err error
	c.closeOnce.Do(func() {
		if c.stream != nil {
			err = c.stream.Close()
		}
		if c.session != nil {
			// CloseWithError waits for the peer to acknowledge the WebTransport
			// session close. The transport owns that eventual teardown; a message
			// connection Close must release WebTTY lifecycle cleanup immediately.
			go func() { _ = c.session.CloseWithError(0, reason) }()
		}
	})
	return err
}

func (c *webTransportMessageConn) ReadMessage() (int, []byte, error) {
	var header [4]byte
	if _, err := io.ReadFull(c.stream, header[:]); err != nil {
		return 0, nil, err
	}
	size := binary.BigEndian.Uint32(header[:])
	if c.readLimit > 0 && int64(size) > c.readLimit {
		return 0, nil, fmt.Errorf("WebTransport WebTTY message size %d exceeds read limit %d", size, c.readLimit)
	}
	maxInt := int(^uint(0) >> 1)
	if uint64(size) > uint64(maxInt) {
		return 0, nil, fmt.Errorf("WebTransport WebTTY message size %d exceeds platform limit", size)
	}
	payload := make([]byte, int(size))
	if _, err := io.ReadFull(c.stream, payload); err != nil {
		return 0, nil, err
	}
	return websocket.BinaryMessage, payload, nil
}

func (c *webTransportMessageConn) SetReadLimit(limit int64) {
	c.readLimit = limit
}

func (c *webTransportMessageConn) SetWriteDeadline(deadline time.Time) error {
	return c.stream.SetWriteDeadline(deadline)
}

func (c *webTransportMessageConn) WriteControl(messageType int, _ []byte, deadline time.Time) error {
	if err := c.stream.SetWriteDeadline(deadline); err != nil {
		return err
	}
	if messageType == websocket.CloseMessage {
		return c.stream.Close()
	}
	return nil
}

func (c *webTransportMessageConn) WriteMessage(messageType int, payload []byte) error {
	switch messageType {
	case websocket.BinaryMessage:
		if uint64(len(payload)) > uint64(^uint32(0)) {
			return fmt.Errorf("WebTransport WebTTY message size %d exceeds uint32 frame limit", len(payload))
		}
		var header [4]byte
		binary.BigEndian.PutUint32(header[:], uint32(len(payload)))
		if _, err := c.stream.Write(header[:]); err != nil {
			return err
		}
		_, err := c.stream.Write(payload)
		return err
	case websocket.CloseMessage:
		return c.Close()
	default:
		return fmt.Errorf("WebTransport WebTTY transport only supports binary messages, got type %d", messageType)
	}
}
