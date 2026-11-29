// See LICENSE file in the project root for license information.

// Package testengine implements the control exchanges used by CLI lifecycle tests.
package testengine

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"net"

	"github.com/rstreamlabs/rstream-go"
	"github.com/rstreamlabs/rstream-go/pb"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

// ServeTunnel accepts one bytestream tunnel and acknowledges its graceful closure.
func ServeTunnel(conn net.Conn, tunnelReady chan<- struct{}) error {
	return serveTunnel(conn, tunnelReady, nil)
}

// DropOpenAcknowledgement allocates the requested tunnel on this control channel
// but withholds its response until the owner releases the channel.
func DropOpenAcknowledgement(conn net.Conn, released chan<- struct{}) error {
	return serveTunnel(conn, nil, released)
}

func serveTunnel(conn net.Conn, tunnelReady, releaseOnClose chan<- struct{}) error {
	reader := bufio.NewReader(conn)
	writer := bufio.NewWriter(conn)
	msg, err := readMessage(reader)
	if err != nil {
		return err
	}
	if msg.GetOpenControlChannelReq() == nil {
		return errors.New("expected OpenControlChannelReq")
	}
	if err := writeMessage(writer, &pb.Message{Payload: &pb.Message_OpenControlChannelRsp{OpenControlChannelRsp: &pb.OpenControlChannelRsp{
		Payload: &pb.OpenControlChannelRsp_Ok_{Ok: &pb.OpenControlChannelRsp_Ok{
			ClientId: "client-1",
			ServerDetails: &pb.ServerDetails{
				Agent: wrapperspb.String("engine"),
			},
		}},
	}}}); err != nil {
		return err
	}
	msg, err = readNonHeartbeat(reader)
	if err != nil {
		return err
	}
	openTunnelReq := msg.GetOpenTunnelReq()
	if openTunnelReq == nil {
		return errors.New("expected OpenTunnelReq")
	}
	if releaseOnClose != nil {
		return acknowledgeControlClose(reader, writer, releaseOnClose)
	}
	if err := writeMessage(writer, &pb.Message{Payload: &pb.Message_OpenTunnelRsp{OpenTunnelRsp: &pb.OpenTunnelRsp{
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
	msg, err = readNonHeartbeat(reader)
	if err != nil {
		return err
	}
	closeTunnelReq := msg.GetCloseTunnelReq()
	if closeTunnelReq == nil || closeTunnelReq.TunnelId != "tun-1" {
		return errors.New("expected CloseTunnelReq for tun-1")
	}
	if err := writeMessage(writer, &pb.Message{Payload: &pb.Message_CloseTunnelRsp{CloseTunnelRsp: &pb.CloseTunnelRsp{TunnelId: "tun-1"}}}); err != nil {
		return err
	}
	return acknowledgeControlClose(reader, writer, nil)
}

func acknowledgeControlClose(reader *bufio.Reader, writer *bufio.Writer, released chan<- struct{}) error {
	msg, err := readNonHeartbeat(reader)
	if err != nil {
		return err
	}
	if msg.GetCloseControlChannelReq() == nil {
		return errors.New("expected CloseControlChannelReq")
	}
	if released != nil {
		close(released)
	}
	return writeMessage(writer, &pb.Message{Payload: &pb.Message_CloseControlChannelRsp{CloseControlChannelRsp: &pb.CloseControlChannelRsp{}}})
}

func readMessage(r *bufio.Reader) (*pb.Message, error) {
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

func readNonHeartbeat(r *bufio.Reader) (*pb.Message, error) {
	for {
		msg, err := readMessage(r)
		if err != nil {
			return nil, err
		}
		if msg.GetHeartbeat() == nil {
			return msg, nil
		}
	}
}

func writeMessage(w *bufio.Writer, msg *pb.Message) error {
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
