# Upgrade the QUIC companion libraries together

The SDK and CLI use the versions in [go.mod](../go.mod). Review QUIC,
WebTransport, MASQUE and CONNECT-IP as a set. With QUIC 0.66, taking
ownership of an HTTP/3 stream leaves the response headers buffered until
the handler flushes them. Verify that a client receives the status before
either peer waits for the first datagram.

Test proxy sessions, stream shutdown, cancellation and interoperability
with existing clients. Verify native datagram delivery under reordering
separately using the [datagram tests](../test/performance/000-datagram-qualification.md).
