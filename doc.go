// See LICENSE file in the project root for license information.

// Package rstream opens outbound tunnels for public and private services
// over byte streams or datagrams.
//
// A server calls [Client.Connect] to open a control channel to the Engine,
// then [ControlChannel.CreateTunnel] to register a service. A [BytestreamTunnel]
// implements [net.Listener], so an [http.Server] can serve requests directly
// on the tunnel without opening a local TCP port.
//
// For a private tunnel, give the service a name in [TunnelProperties] and
// set Publish to BoolPtr(false). An authorized client passes the name in
// [Addr.IdOrName] to [Client.Dial] and gets a [net.Conn].
//
// For datagrams, use [DatagramTunnel] on the server and [Client.PacketDial]
// on the private client. To serve HTTP/3, [PacketConnFromPacketListener]
// presents the accepted sessions as a single [net.PacketConn].
//
// See the [Go SDK guide] for project configuration and complete programs.
//
// [Go SDK guide]: https://github.com/rstreamlabs/rstream-go/blob/main/docs/003-go-sdk.md
package rstream
