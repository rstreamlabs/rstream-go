# WebTTY Go package

Use the [Go WebTTY guide](../docs/webtty/003-go-runtime.md) for commands,
streaming sessions and managed execution. The package also implements the
terminal payload and key-envelope formats below.

## WebSocket routing

A direct `ws://` URL uses `HTTP_PROXY`. A direct `wss://` URL uses
`HTTPS_PROXY`. Both honor `NO_PROXY` for the URL host and port, independently
of the Engine proxy settings. A custom `DialTLSContext` for `wss://` must
return the final TLS stream after proxy negotiation and certificate verification.

For `rstrm://`, `DialContext` receives the tunnel name and port. The Engine
transport applies its [proxy policy](../docs/020-agent-transport.md#connect-through-a-proxy-or-a-private-ca)
to the Engine address. For example, with `rstrm://shell` and an Engine at
`engine.example.invalid:443`, an environment proxy exclusion applies to
`engine.example.invalid`. Adding `shell` to `NO_PROXY` has no effect.

## Encryption formats

Select a profile when creating an identity. Existing identities keep their original suite.

| Profile | Terminal payload suite | Session-key envelope suite | Availability |
| --- | --- | --- | --- |
| `classical` | `aes-256-gcm`, fresh 96-bit nonce per message | `hpke-x25519-hkdf-sha256-aes-256-gcm` | Standard build; X25519 encryption identity. |
| `hybrid` (standard default) | `aes-256-gcm`, fresh 96-bit nonce per message | `hpke-xwing-hkdf-sha256-aes-256-gcm` | Standard build with an X-Wing recipient identity. |
| `fips-compatible` | `aes-256-gcm-random-nonce` | `p256-hkdf-sha256-aes-256-gcm-random-nonce` | Standard and FIPS builds; P-256 ECDH, HKDF-SHA256, internally generated nonces. |

For [explicit endpoint trust](../docs/webtty/001-server-trust.md#require-end-to-end-terminal-encryption),
use `GenerateWebTTYEndpointIdentity()` to create a new identity for this
build. On a standard build the two endpoints sign with ML-DSA-65 and ECDSA
P-384. For a classical signature with X-Wing, use
`GenerateEndpoint(CryptoSuiteXWingP384)`. The older
`GenerateWebTTYEndpointIdentityForSuite` helper always pairs the supplied
envelope with ECDSA P-256.

The
[HPKE hybrid specification](https://datatracker.ietf.org/doc/draft-ietf-hpke-pq/)
is still a draft. Test both endpoints and recording replay before upgrades.
X-Wing combines ML-KEM-768 and X25519 in HPKE
base mode with HKDF-SHA256 and AES-256-GCM. It uses a 1216-byte public
key, a 32-byte private seed and a 1120-byte encapsulation. Keep the suite
with the private seed when storing it. The length alone is ambiguous.

The server signs its advertised suite. The client checks the pinned public
identity and binds the grant to the selected suite. Every recipient of a
session key must use the same suite. Terminal encryption uses AES-256-GCM
in every profile. Set `SessionConfig.Keyrings` and `ServerConfig.EndpointKeyring`
to negotiate among provisioned keys. `CryptoPolicy` limits eligible suites.
See [negotiated sessions](../docs/webtty/001-server-trust.md#negotiated-sessions)
for the suite IDs. After `OpenClientSession` succeeds, `ClientSession.CryptoSuite`
reports the suite for an authenticated, encrypted opening.

ChaCha20-Poly1305 identifiers are reserved. A FIPS build accepts only
`fips-compatible` over WebTransport. Protocol interoperability, including browser WebCrypto, does not attest a CMVP-validated deployment. See the [FIPS profile](../docs/017-fips-140-3-profile.md) for artifact and transport boundaries.

Recorded E2E events expose both `key_context` and `key_context_raw`.
`key_context` is for inspection and may be represented as JSON. Consumers that
reconstruct an E2E session envelope for replay, join, or decrypt-material flows
must use `key_context_raw`, which is the unpadded base64url encoding of the
exact key-envelope/AAD context bytes used by the endpoint.

## Key exchange and authentication policies

`CryptoSuites()` lists complete envelope, signature and payload combinations.
Use `SelectCryptoSuite(server, client, policies...)` to check two offers
against local requirements. Include only trusted, provisioned keys and
exclude any suite unavailable to even one recipient.

```go
suite, err := webtty.SelectCryptoSuite(
    []webtty.CryptoSuiteID{webtty.CryptoSuiteX25519P384, webtty.CryptoSuiteXWingP384},
    []webtty.CryptoSuiteID{webtty.CryptoSuiteXWingP384},
    webtty.CryptoPolicy{KeyExchange: webtty.PostQuantumRequired},
)
```

The example requires hybrid key exchange and accepts classical authentication.
Set `Authentication` independently to require hybrid endpoint proofs. Each
policy can further restrict `Suites`. A malformed list or a conflict returns
an error. Authenticate the remote offer before relying on the result.

New session policies do not change the grant of a recording. Retain the
original authorized recipient key and suite for replay.

## Identity history and recording access

[Create or import a keyring](../docs/webtty/001-server-trust.md#versioned-endpoint-keys)
and call `LoadKeyring` for an owner-only file. `Endpoint` resolves a copy
of a current pair by envelope suite and time. With multiple signers, use
`Select` with the complete suite ID. `AddSessionSignerForSuite` adds an
independent ECDSA signer to a composite identity. The original
`AddSessionSigner` method selects P-256. `PublicJSON` exports the
signed public history. An enrollment must bind the ID, usage and initial
fingerprint to the authorized principal through a trusted channel.

Call `ParsePublicKeyring` to verify a history. On updates, call the
**stored** record's `AcceptUpdate` and persist the accepted result with
the authorization before using it. The history must extend the exact
trusted prefix. Recheck `Active` at admission and attachment. The last
generation alone can authorize a replacement and a signed revocation is
terminal. Expiry never reactivates an older signer.

For authorized replay, resolve `ArchiveRecipient` by the original envelope
suite and key ID. The retained key and grant allow later decryption, even
for an observer who saved both and subsequently obtained the private key.
Keep this path separate from live admission and limit access to backups.

## Attach to a live managed session

Use an Engine and session that support live attachment. With an authorized
`rstream.Client`, call `GetWebTTYSession` for the session and
`AttachWebTTYParticipant` to obtain a participant ID and attach grant.
Use the returned role when opening the stream. A spectator can read live
output and needs a separate control grant to send input.

Resolve the verified base URL with `Client.EngineAPIURL(ctx)`. The participant
stream uses WebSocket on that authority at
`/api/webtty/sessions/<session-id>/participants/<participant-id>/stream`.
Escape each identifier as a URL path segment. Use the Engine credential
for this HTTP connection. A `SessionConfig.DialTLSContext` adapter can
call `Client.DialEngineHTTP1` to reuse the Engine's TLS trust and identity.

Supply a `SessionConfig.Attach` with the session, workspace, project and
server IDs and the returned participant ID, role and `AttachGrant`. Set the
attach transport to WebSocket and include `AttachCapabilityReadStream`.
Pass the Engine's capability snapshot in `SessionConfig.Managed`. For an
encrypted session, configure the authorized device and terminal encryption
material before opening the stream. Use `OpenClientSession`, drain its
events, close the reader, and call `DetachWebTTYParticipant` with a fresh
bounded context after the reader stops.

## Managed disconnect and termination contracts

`ClientSession.Close()` releases the reader. An Engine-managed execution that
explicitly selected a bounded detached lifetime continues after this disconnect;
ordinary sessions keep their connection-bound lifetime. Rejoin a live managed
execution with `Attach`, without sending a new `Open` or repeating the command.
The session API retains its confirmed result under the existing retention policy.
After a local close without native completion, `Wait()` returns
`ErrSessionDisconnected`. `Close()` itself remains idempotent
and returns nil; a previously confirmed native result is preserved.

For a managed reader that has just written input or `SendEOF()`, use
`Disconnect(ctx)` to finish the transport exchange before releasing it. Continue
draining `Events()` during this wait. It is bounded by the caller context and
`CloseDeadline` (five seconds by default); failure forces a local close and does
not confirm input delivery. An orderly reader disconnect never confirms process
completion. This matters especially for WebTransport, where an immediate session
close can discard queued input. `Close()` remains available for immediate release.

`ClientSession.CanTerminate()` reports runtime support. Your participant
credentials determine whether you can request termination.
`RequestTermination(ctx)` sends a separate stop request and leaves the reader
open for final output. Keep draining `Events()` and use `Wait()` to obtain the
native exit code. A successful request write is not confirmation that the
process has exited. An older server returns `ErrTerminationUnsupported`; the
client does not substitute a disconnect. Cancelling a partially written request
closes the transport because that frame cannot be retried safely.

For managed sessions, pass the result of `GetWebTTYCapabilities()` in
`ManagedSessionConfig.Capabilities` and acquire control through the existing
participant/control APIs. The SDK checks `ExplicitTermination` as well as native
support. An Attach without Engine capabilities cannot request termination. Native
capability discovery alone cannot qualify an older Engine relay. Spectators
and revoked controllers cannot send termination. The session's original
execution deadline is not extended by detaching or attaching another reader.
