# Upgrade the QUIC companion libraries together

The SDK and CLI use the versions in [go.mod](../go.mod). Review QUIC,
WebTransport, MASQUE and CONNECT-IP as a set.

For QUIC 0.66, adapt the UDP proxy to the new capsule parser. Check that
the MASQUE server flushes the HTTP/3 response before waiting for traffic.
The CONNECT-UDP client needs the status before it can send a datagram.
Exercise a real proxy exchange with `TestQUICTransportMASQUEProxyToQUICServer`.

Verify stream shutdown, cancellation and interoperability with existing
clients. Check native datagram delivery under reordering separately using
the [datagram tests](../test/performance/000-datagram-qualification.md).
