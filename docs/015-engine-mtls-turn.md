# Engine HTTP mTLS and TURN credentials

Use an [enrolled certificate](#use-a-certificate-with-the-engine-api) to
authenticate native agent connections and Engine HTTPS requests from the same
Go client. For peer-to-peer applications,
[request TURN credentials](#request-turn-credentials-in-go) to connect to the
relay when peers cannot establish a direct path.

## Use a certificate with the Engine API

Start with a [certificate-authenticated context](002-cli-workflow.md#authenticate-an-agent-with-mtls).
Use the normal project Engine address. `client.Login(ctx)` verifies the
configured bearer or certificate without requiring access to client or tunnel
lists. It expects HTTP 204 from `GET /api/auth`. Older Engines without that
endpoint return HTTP 404. The SDK preserves the status in `*rstream.APIError`.

Discovery verifies the project's HTTPS endpoint before sending credentials.
If the deployment provisions the
certificate-authenticated API URL explicitly, set `ClientOptions.MTLSAPIURL`
to its HTTPS `/api` URL for the same project and keep certificate verification
enabled. To test the configured identity, use [the Go inventory example](../examples/README.md#choose-another-example)
or run `rstream tunnel list` with inventory permission.

Use `client.GetTunnel(ctx, id)` to read the tunnel properties visible to the
current identity. It uses the tunnel list permission and returns a 404
`*rstream.APIError` when the filtered inventory is empty.

The API uses HTTP/1.1 or HTTP/2 over TLS/TCP, or HTTP/3 through QUIC. In
automatic transport mode, an unavailable QUIC handshake can fall back to TCP
before sending the request. A credential refusal or an already-sent request
does not trigger fallback. The WebSocket adapter uses TLS/TCP.

If the first attempt to read an inventory over HTTP/3 times out, the SDK
retries once on a fresh connection within the original request deadline.
An open event stream can continue on the previous connection.

## Follow the current inventory

`ListClients` and `ListTunnels` return the visible rows for one request.
`WatchInventory` calls a handler with the complete selected list on each change.
The last known rows are marked `Stale` during a reconnect. A fresh snapshot
replaces them, including when policy hides the IDs. Pass `Clients`, `Tunnels`
or both in `WatchInventoryOptions`. With neither filter set, both are included.

When Engine shuts down gracefully, the SDK reconnects the SSE watch over
HTTP/3. If the connection goes silent, the SDK can take longer to detect the
interruption. A successful request from another client only confirms that
new requests work. Wait for a fresh snapshot on the original watch before
using its rows again.

During maintenance the server can send the TLS `internal_error` alert
while a route is unavailable. After the first snapshot, SSE and WebSocket
watches retry this alert over TCP with backoff. The last snapshot stays
stale until the server sends a new one. An initial handshake rejection,
a failed certificate check or an HTTP permission denial stops the watch.

Cancel the context, close the client or return an error from the handler to
stop the watch. Check the returned error.
For individual events, use `WatchSSE` or `WatchWS` and
`Event.InventoryChange()`. See the [online tunnel example](../examples/api-watch-tunnels).

## Request TURN credentials in Go

Use a managed project with TURN enabled. Community Edition and the
[FIPS profile](017-fips-140-3-profile.md#supported-scope) are outside this
relay workflow. Configure an identity for the project. API issuance needs
`turn.credentials.create`; local derivation needs `turn.relay.allocate`.
Use the selected project context to choose the issuer. Keep the client for
renewal and refresh the credentials before their effective TTL expires. See
[WebRTC ICE configuration](https://rstream.io/docs/integrations/stun-turn#webrtc-ice-configuration)
for how to use the returned URLs, username and password.

```go
client, err := config.NewClientFromEnv()
if err != nil {
    return err
}
defer client.Close()
credentials, err := config.CreateTURNCredentialsFromEnv(ctx, config.TURNCredentialsEnvOptions{
    Client: client,
    TTL:    10 * time.Minute,
})
```

## TURN selection and authorization

| Available identity or configuration | Where the client obtains credentials |
| --- | --- |
| Eligible personal access token or application identity with relay coordinates | Automatic mode derives credentials locally. A token needs allocation rights, a reference and a valid expiry. |
| Other token or application identity with a Control plane URL | The config helper asks the Control plane with a project ID or endpoint. Engine fallback requires a project endpoint and applies to connection or DNS failures, timeouts and HTTP 502, 503 or 504. Authorization, certificate and quota failures stop the request. |
| Enrolled client certificate | The client asks its discovered Engine HTTPS API. |
| Engine address without a managed project or an associated Control plane URL | The client asks the Engine directly, including when a default Control plane URL is set. |
| Explicit `local` mode | Derives credentials offline using a PAT or application key. Application derivation requires `TURNServerPublicKeyHex`. Missing inputs return an error before any network request. |
| Explicit `api`, `engine`, `pat` or `app` mode | The specified issuer or derivation method is used. Local application derivation uses the client ID, PKCS#8 DER-hex secret and a relay realm key. |

A token supplied directly or through `RSTREAM_AUTHENTICATION_TOKEN` does
not inherit a saved login’s Control plane URL. Set `APIURL` or
`RSTREAM_API_URL` to authorize that destination in automatic mode.

Automatic API issuance has a ten-second total budget by default, with up to
five seconds for the Control plane. If the public keyring is temporarily unavailable, automatic APP mode can obtain issued credentials. An explicit relay public key keeps local APP derivation offline.

Automatic mode can use an expiring PAT locally when the token indicates
`turn.relay.allocate`. For older tokens without that information, it asks
an issuer. The relay checks the current permissions in both cases.

Use a whole-second duration between one second and one hour for the request (default ten
minutes). Go returns the effective `TTL` in seconds with the relay URLs, username
and credential. Managed issuance needs
`turn.credentials.create` on either API. Local PAT/APP derivation needs
`turn.relay.allocate`. Project scope, membership, status, credential revocation
and expiry remain enforced. Usernames are opaque. Never log TURN passwords.

For Engine-only issuance, call `Client.CreateTURNCredentials` directly
with the default options. The config helper loads the Control plane URL,
project and relay settings. To derive credentials directly from an
application key, pass its client ID and secret to the package function
`rstream.CreateTURNCredentials`.

## CLI access with a certificate

Engine-backed `client list`, `tunnel list`, `events`, `ui`, WebTTY inventory and
session methods use the same certificate identity. Permissions still apply.
The UI retains local contexts without optional Control plane enrichment.
Doctor verifies the configured transport, discovers the mTLS API and
checks HTTP readiness and inventory. Denied reads appear as warnings and can
leave readiness unverified.
To verify native session admission, open a control channel with
`Client.Connect` and close it after the check.

Project/workspace administration, enrollment and managed WebTTY trust provisioning
still require Control plane token access. Known local/runtime WebTTY targets can
work with their separate admission/E2E material. Region selectors need authoritative
Control plane metadata; provision an explicit regional Engine context without a
selector for certificate-only devices. No hostname is inferred from a region.
