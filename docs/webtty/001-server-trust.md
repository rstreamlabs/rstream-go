# Trust and enroll WebTTY servers

Choose how the client identifies the server and how the server authorizes
clients. Use endpoint keys for direct trust between two hosts. Managed
workspace protection uses approved devices and registered servers.

| Task | Start here |
| --- | --- |
| Trust a specific endpoint | [Set up end-to-end encryption](#require-end-to-end-terminal-encryption) |
| Access a protected workspace server | [Approve a CLI device](#trust-a-cli-for-workspace-managed-webtty) |
| Register a server for your workspace | [Enroll the server](#enroll-a-registered-webtty-server) |

## Require end-to-end terminal encryption

For this private walkthrough, select the same hosted Pro or Enterprise
project on both hosts, or the same direct Community Edition Engine. Use
an identity allowed to create the tunnel on the server and credentials
that allow the client to discover and dial it.

Each host generates an endpoint identity. Exchange and verify only the
public values. The server then checks the client's signature before opening
a session.

Choose the same encryption profile on both hosts. In this walkthrough,
`--client-identity` makes the operator a recipient of the session key for
replay. The server and operator each receive a separate envelope. The
operator authenticates with a separate signing key.

A new standard identity uses X-Wing to protect the session key and a
composite signing key for authentication. Each endpoint verifies both
ML-DSA-65 and ECDSA P-384 before the server starts the command. Creating
an identity under an existing name preserves its keys.

To keep X-Wing with a classical signature, use `--crypto-profile hybrid
--signature ecdsa-p384-sha384`. The `classical` profile pairs X25519 with
ECDSA P-384. For older peers that require ECDSA P-256, specify
`--signature ecdsa-p256-sha256` with the matching profile on both hosts.

Check both algorithms with `rstream webtty identity show --name <name>`.
If you specify a profile or signature when opening an existing identity,
the requested combination must match its keys.

On the server host, create its identity and print only the public endpoint value:

```sh
rstream webtty identity create --name dev-shell
rstream webtty identity show --name dev-shell --endpoint-identity
```

On the operator host, create its own identity and print its public endpoint value:

```sh
rstream webtty identity create --name client-laptop
rstream webtty identity show --name client-laptop --endpoint-identity
rstream webtty known-server add dev-shell \
  --key '<server-public-endpoint-value>' \
  --client-identity client-laptop
```

Replace the quoted placeholder with the public value printed on the server.
Verify the value through your provisioning channel. To check the local
profile, run `rstream webtty identity list` on each host. For hybrid keys,
both entries should show `algorithm=webtty-xwing-hpke-v1`. Structured
output exposes the same value as `encryption_key_algorithm`. This check
identifies the local key and leaves remote identity verification to the pin.

Transfer only the operator's public endpoint value back to the server:

```sh
rstream webtty authorized-client add client-laptop --identity dev-shell \
  --key '<client-public-endpoint-value>'
rstream webtty server -v --rstream --no-publish --name dev-shell --identity dev-shell
```

Then run on the operator host:

```sh
rstream webtty exec --url rstrm://dev-shell --e2e -o text -- whoami
```

Expect the server process account from an authorized client. A client
with Engine access and the public server pin needs an authorized client
identity to run a command. Check that a second client without that trust
fails before opening a session. Keep private identity files on their owning
hosts and stop the test server with Ctrl+C.

To change the envelope suite, provision a new identity under a different
name and verify its public value before updating the pin. A client cannot
switch a hybrid session to a classical envelope. Keep any identity needed
to read an earlier recording in protected storage.

To provision FIPS-compatible endpoint keys with the standard CLI, add
`--crypto-profile=fips-compatible` when creating both identities. A FIPS
deployment uses a verified published WebTransport endpoint on a compatible
managed Engine.
See the [FIPS profile](../017-fips-140-3-profile.md#webtty-profile) for compatible algorithms and deployment requirements.

The server identity and the client's known-server entry enable protection for
the named rstream target. Use `--e2e` in a script to require that the client
resolves trusted endpoint material before it opens a session.

For a direct local WebSocket listener already configured with the same server
identity, select the pinned server when connecting.

```sh
rstream webtty exec --url ws://127.0.0.1:8080 --known-server dev-shell -- whoami
```

Authenticated E2E uses the full public endpoint value. Its encryption key
protects the session key and its signing key identifies the peer. Use the
public-only values printed by `webtty identity show --endpoint-identity`.

Remove a local server identity when the server key has been retired:

```bash
rstream webtty identity remove dev-shell
```

## Trust a CLI for workspace-managed WebTTY

Workspace-managed registered servers require a trusted workspace browser,
operator CLI, automation agent, or service device before protected WebTTY data
can be opened. A host that runs a workspace-managed WebTTY server must also be
a trusted workspace device before server enrollment. Enroll the local machine
once per workspace. From an authenticated CLI, list the projects.

```sh
rstream project list
```

Replace `my-project-endpoint` with the `ENDPOINT` of a project in the intended
workspace, then enroll this machine.

```sh
rstream project use my-project-endpoint
rstream workspace device enroll --label ops-cli
```

Approve the displayed verification code from a trusted browser, then check the device.

```sh
rstream workspace device status
```

Choose the profile that matches the active Workspace Protection keyset.
Standard builds enroll new devices with `--crypto-profile hybrid` by default.
These devices use separate X-Wing keys for workspace envelopes and WebTTY
sessions. Their signatures combine ML-DSA-65 and ECDSA P-384. For a workspace
with an existing P-256 keyset and X25519 WebTTY endpoints, use
`rstream workspace device enroll --crypto-profile classical`. New classical
devices sign with ECDSA P-384. Add `--signature ecdsa-p256-sha256` if an
existing WebTTY server requires that curve.

Enrollment reuses a matching device. To replace it, run
`rstream workspace device rotate`. The replacement keeps the current
profile and signing algorithm unless you specify a profile or signature.
Verify the new code on an approved browser and run
`rstream workspace device status` to complete rotation.
Keep the keys needed to replay earlier recordings. Replacing a device does
not re-encrypt recordings or change the workspace keyset.

FIPS builds use P-256 for WebTTY key agreement and ECDSA P-384 for
signatures on new devices. To replace a legacy device from a standard CLI, use
`rstream workspace device rotate --crypto-profile=fips-compatible`, approve the
replacement, and refresh its status before opening the terminal.

`workspace device enroll` and `workspace device status` infer the workspace
from the active project context. Pass `--workspace workspace_id` only for
scripts or machines that intentionally do not have an active project context.

The default device kind is `cli`. Use `--kind agent` for an automation runtime
that acts on behalf of a workspace user, and `--kind service` for a
non-interactive daemon or service-account recipient. A device owned by a
workspace token can receive a WebTTY session grant. It never receives the
workspace private key bundle. Use a user-owned trusted device to approve
server trust. Browsers are trusted from
the workspace protection page, not with this command.

After approval, the CLI resolves protection from the selected server and
workspace policy.

```bash
rstream webtty exec --url rstrm://prod-shell -- whoami
rstream ui
```

The [interactive inventory guide](../012-cli-ui.md) explains how to select
another context or open a session from the UI. If the workspace requires
end-to-end encryption and the device is untrusted, the client prints the
enrollment command before opening a session. Use
[server trust](#refresh-registered-server-trust) to refresh an existing server
pin after restoring the device's workspace trust.

## Enroll a registered WebTTY server

Complete the [workspace device trust setup](#trust-a-cli-for-workspace-managed-webtty) on the operator and server hosts before enrollment when workspace-managed protection is required.

To register a transport-only server, follow the
[product registration example](https://rstream.io/docs/webtty/registered-servers#create-the-server-record).
Use a managed project that grants server registration. The examples below
configure Workspace Protection on an eligible Enterprise workspace.

If the runtime host also creates the server, use its authenticated project
context to create and enroll it together.

```sh
rstream webtty server create prod-shell --encryption-policy workspace_managed --enroll
```

To create the record from another machine, use that project's authenticated
context there, then run the enrollment command it prints on the runtime host.

```sh
rstream webtty server create prod-shell --encryption-policy workspace_managed
```

Enrollment uses the local authenticated rstream context. It fails before
writing local state if the account cannot access the target project or if the
active context points to a different workspace. The generated enrollment file
defaults to:

```text
~/.rstream/webtty/enrollments/<server-id>.yaml
```

Keep that enrollment file and the referenced server identity together. If the
server identity is lost, create a new registered server and enroll it instead of
reusing the old server id. This keeps identity replacement explicit rather than
turning it into a silent key reset path.

Start the enrolled server on the runtime host. Replace `my-server-id` with
the returned server ID and `local-user` with the existing account that will
run commands.

```sh
rstream webtty server -v --server-id 'my-server-id' --login-user 'local-user'
```

`--server-id` implies `--rstream` and starts a managed `protocol=webtty` tunnel.
Registered servers publish by default. A registered WebTransport server
requires publication. For a registered server reachable only by private
rstream dials, use a supported private transport such as WebSocket with
`--no-publish`. Use `--server-enrollment`
only when the enrollment file is not at the default path.

Registered servers default to login mode. Choose an existing account with
`--login-user`. To run it as a service,
[save the runtime configuration](000-server-configuration.md#load-a-daemon-configuration).
Once the server is online, [inspect its sessions](002-session-operations.md#inspect-managed-sessions).

### Use explicit keys with a registered server

On the runtime host with its project selected, create and enroll a server
using explicit keys.

```sh
rstream webtty server create prod-shell --encryption-policy explicit_key --enroll
```

Substitute the returned ID to read the public endpoint identity from
the enrollment's identity file.

```sh
server_id='my-server-id'
rstream webtty identity show \
  --identity-file "$HOME/.rstream/webtty/identities/$server_id.identity.json" \
  --endpoint-identity
```

Use the [operator's public identity](#require-end-to-end-terminal-encryption)
to authorize that device on the runtime host. The operator pins the
registered server identity in its own known-server store.

```sh
rstream webtty authorized-client add operator-device \
  --server-id "$server_id" --key '<operator-public-endpoint-identity>'
rstream webtty server --server-id "$server_id" --login-user 'my-local-username'
```

Use an existing account on the server host for `--login-user`. On the
operator device, pin the public endpoint identity and verify a
command after the server is online.

```sh
rstream webtty known-server add prod-shell \
  --key '<server-public-endpoint-identity>' --client-identity operator-device
rstream webtty exec --url rstrm://prod-shell --e2e -- whoami
```

## Versioned endpoint keys

Use a keyring when an application needs multiple encryption keys or
retains recordings across rotations. Store it separately from the named
identity directory. The private file contains the current signer and
decryption keys for every retained generation. Protect its backups with
the same access controls.

To preserve the identifiers of an existing endpoint, import its private
identity into a **new** file. The original file stays unchanged. Set the
validity to your renewal interval and record the printed fingerprint.

```sh
rstream webtty identity keyring import \
  --source "$HOME/.rstream/webtty/identities/dev-shell.identity.json" \
  --file "$HOME/.rstream/webtty/keys/dev-shell.json" --valid-for 8760h
```

An application enrolling this endpoint can read the public history with
`identity keyring public --file <path>`. Verify its fingerprint with the
owner over a trusted channel. A valid signature alone cannot establish
who owns a previously unknown identity.

Rotate before the current generation expires. Use the fingerprint from
the trusted record for `--expect`. The following example equips a standard
build with an X-Wing key and a separate X25519 key.

```sh
rstream webtty identity keyring rotate \
  --file "$HOME/.rstream/webtty/keys/dev-shell.json" \
  --expect "$trusted_fingerprint" --valid-for 8760h \
  --encryption webtty-xwing-hpke-v1,webtty-x25519-hpke-v1
```

For a fresh enrollment, use `create` with the same options except
`--expect`. To end an enrollment, use `revoke --file <path> --expect
<current-fingerprint>`. Deliver the updated public history to each
verifier. The [Go keyring API](../../webtty/README.md#identity-history-and-recording-access)
checks continuity. A local file change cannot revoke a remote permission,
remove an old trust entry or erase a previously delivered decryption key.

Use `--signing mldsa65-ecdsa-p384-sha512,ecdsa-p384-sha384` on `keyring
create` or `keyring rotate` to include a separate compatibility key.
Only the primary signer can authorize a rotation or revocation. Omitting
`--signing` on rotation preserves the choice of algorithms and creates
fresh signing keys.

### Change one key

Use the current fingerprint for each change and record the next one.
The following example adds an independent ECDSA P-384 session key to a
WebTTY keyring with a composite primary. The remaining keys keep their original
expiry date.

```sh
rstream webtty identity keyring add-signer --file server.json \
  --expect "$trusted_fingerprint"
```

To support older clients as well, run `add-signer` again with
`--signature ecdsa-p256-sha256` and the new fingerprint. Confirm that
each verifier can read the updated history before distributing it.

Read key IDs from the latest generation in the public history. Use the
same `--file` and `--expect` flags with the following operations.

| Operation | Effect |
| --- | --- |
| `add-recipient --encryption webtty-x25519-hpke-v1` | Add a separate X25519 recipient when legacy clients require it. |
| `rotate-key --key-id <id>` | Replace one active key. Retain the old decryption key for authorized recordings. |
| `revoke-key --key-id <id>` | Remove the session signer or purge a recipient, including its historical secrets in this file. |

Before purging a recipient, check which recordings would lose their last
decryption key. Rotate the last recipient before purging its old ID.
Rotate the primary signer to replace it. If the primary is lost, expired
or compromised, establish trust again through a fresh enrollment.

### Install a public update

Export the new public history and deliver it to each verifier. On the
verifying host, start with the fingerprint stored at the last approval.
The following command verifies the signatures and continuity before it
replaces the public file.

```sh
rstream webtty identity keyring accept --file server.pub.json \
  --source next.pub.json --expect "$trusted_fingerprint"
```

Reload the file on every verifier. Protect the file and its recorded
fingerprint against rollback when restoring backups. Changing the primary
signature algorithm requires a new approval through the trusted enrollment
channel. Upgrade all readers before issuing selective revisions. Older
readers reject histories that carry keys forward or mark a key revoked.

## Negotiated sessions

A named identity pins one pair of algorithms. To select a suite per
session, provision both endpoints with keyrings and verify their public
histories. Keep the private file on its owner’s host. For example, with
a server listening on loopback and an operator on the same host, start
the server with a private file named `token` containing a shared HTTP bearer token.

```sh
rstream webtty server --listen 127.0.0.1:8080 --e2e --auth-token-file ./token \
  --keyring server.json --authorized-client-keyring operator.pub.json \
  --key-exchange required
```

Open a session with the operator’s private keyring and the verified
server history. Supply the transport credentials as usual.

```sh
rstream webtty exec --url ws://127.0.0.1:8080 --auth-token-file ./token \
  --keyring operator.json --known-server-keyring server.pub.json \
  --authentication required -- whoami
```

Each side can set `--key-exchange` and `--authentication` independently.
`preferred` prioritizes eligible hybrid options. `required` excludes
classical-only options on that axis. `disabled` excludes hybrid options
on that axis. Here the server requires hybrid key establishment and the
operator requires hybrid authentication. Only suite 4 satisfies both.

| `--crypto-suites` ID | Key establishment | Mutual authentication |
| --- | --- | --- |
| 1 | X25519 | ECDSA P-256 |
| 2 | P-256 | ECDSA P-256 |
| 3 | X-Wing | ECDSA P-256 |
| 4 | X-Wing | ML-DSA-65 and ECDSA P-384 |
| 5 | X25519 | ML-DSA-65 and ECDSA P-384 |
| 6 | P-256 | ML-DSA-65 and ECDSA P-384 |
| 7 | X-Wing | ECDSA P-384 |
| 8 | X25519 | ECDSA P-384 |
| 9 | P-256 | ECDSA P-384 |

Use `--crypto-suites 4,7` to require X-Wing and allow composite or ECDSA
P-384 signatures. Both peers verify the offers and
selection before command execution. A failed handshake ends the attempt.
Updating a public history requires reloading it on the verifying host.

### Approve multiple clients

`--authorized-client-keyring` accepts a single public keyring or a JSON
array of up to 64 approvals in the same file. Each array entry has a
`keyring` containing the verified public document and an `authentication`
rule. For example, combine two independently verified public files with
`jq` before starting the server.

```sh
jq -s '[{keyring: .[0], authentication: "required"},
        {keyring: .[1], authentication: "disabled"}]' \
  operator.pub.json compatibility.pub.json > clients.json
```

The first identity must use composite signatures. The second can use
only its classical ECDSA keys. Use `preferred` to allow either method
for the same identity. A server-wide requirement still applies to every
client. Use `--key-exchange required` to require X-Wing for both sessions.

Protect the approval file against modification. The server rejects duplicate
identities, shared signing keys and inactive approvals at startup. Expiry is
checked again at admission. After a key change, rebuild the list from
verified histories and reload the server.

### Time-limited session approvals

For an unregistered WebTTY server, a trusted hybrid workspace device can
approve a separate X-Wing client with a classical signature for a short
admission window. The server operator must opt in and independently pin the workspace
signing key ID. This client receives no workspace key bundle and cannot use
the approval to manage devices or perform recovery. Registered servers keep
their existing enrollment and authorization requirements.

On the approving device, verify both public history fingerprints through
a trusted channel. Use a dedicated client history with only suite 7
(ECDSA P-384) or only suite 3 (ECDSA P-256). The server needs X-Wing,
a composite primary and an independent signer on the client's curve.

```sh
rstream webtty identity keyring approve-session \
  --workspace-id "$workspace_id" --valid-for 5m \
  --server server.pub.json --server-fingerprint "$server_fingerprint" \
  --client client.pub.json --client-fingerprint "$client_fingerprint" \
  > session.json
```

The command checks the device's current workspace status before signing.
It prints the signing key ID on standard error. Compare it with the
independently trusted ID before starting the server. Keep the approved
file on the server, separate from permanent client authorizations.

```sh
rstream webtty server --listen 127.0.0.1:8080 --auth-token-file ./token \
  --keyring server.json --authorized-client-keyring session.json \
  --session-authority "$workspace_signing_key_id" --key-exchange required
```

The approving device must receive its current key envelope from the
workspace. A cached envelope alone cannot authorize a session.

The signed approval binds both revisions and the exact client suite.
It lasts five minutes by default and at most fifteen minutes. The server checks expiry at each
admission. To withdraw access earlier, stop the dedicated listener and
remove the approval. Offline approval does not track later workspace
revocations. Expiry alone does not close a running session. Use registered
workspace-managed servers when current workspace membership must be checked
at admission.

### Identity and suite selection

Pin the identity ID and the fingerprint of its initial public history
through a trusted channel. The ID stays fixed when keys change. The
fingerprint identifies one signed revision. Keep the latest accepted
revision for each identity and purpose. A valid signature alone cannot
establish that a newly received history is current.

The primary signing key authorizes changes to the history. A composite
primary can authorize up to two independent ECDSA session keys, one per
curve. Neither can change the history. Both peers verify the whole
history, including composite signatures, even when a session uses ECDSA
alone.

Each peer offers complete suites supported by its active keys, runtime
and policy. The client also checks the server pin and every recipient.
The following table gives the eligible suite IDs in preference order
when all nine suites are available. Within a pair in parentheses, the
server order decides. Each additional restriction removes candidates.
An empty intersection stops the connection.

| Key exchange | Authentication preferred | Authentication required | Authentication disabled |
| --- | --- | --- | --- |
| Preferred | 4, 7, 3, (5, 6), (8, 9), (1, 2) | 4, (5, 6) | 7, 3, (8, 9), (1, 2) |
| Required | 4, 7, 3 | 4 | 7, 3 |
| Disabled | (5, 6), (8, 9), (1, 2) | (5, 6) | (8, 9), (1, 2) |

A server with X-Wing, a composite primary and an independent P-384
signer offers 4 and 7. A client with a composite signing key and X-Wing
can select 4. A client with ECDSA P-384 and X-Wing can select 7 if
permitted. Both sessions use
the same server identity. Requiring hybrid authentication excludes the
second client. An invalid proof ends the handshake for either suite.

## Local trust files

WebTTY files live under the WebTTY subtree, separate from workspace-managed
keys:

```text
~/.rstream/webtty/identities/<name>.identity.json
~/.rstream/webtty/authorized_clients/<name>.json
~/.rstream/webtty/enrollments/<server-id>.yaml
~/.rstream/webtty/known_servers.json
```

Workspace trust has its own directory. The device record establishes
workspace trust, and its separate WebTTY identity opens workspace-managed
terminal grants.

```text
~/.rstream/workspaces/<workspace-id>/devices/<device-id>.json
~/.rstream/workspaces/<workspace-id>/webtty/identities/<device-id>.identity.json
```

Local WebTTY identity, enrollment, known-server, and workspace-device files
are written with `0600` file permissions on POSIX systems. Runtime reads reject
files that are accessible by group or others so local trust roots cannot be
silently weakened after creation.

## Key formats and source precedence

Public key components use canonical unpadded base64url. Use CLI-produced values rather than constructing keys or IDs manually:

| Public value | Format | Use |
| --- | --- | --- |
| Authorized client signing key | `signing_public_key` or `signing_key_id:signing_public_key` | Server verifies the client's authenticated proof. A full public endpoint value is also accepted. |
| Server encryption key | `encryption_key_id:encryption_public_key` | Encryption-only recipient information; insufficient to authenticate the server endpoint. |
| Full public endpoint | `encryption_key_id:encryption_public_key:signing_key_id:signing_public_key` | Authenticated E2E server trust or extraction of a client's public signing identity. |

Server identity file selection is `--identity-file`, then `--identity`, then `RSTREAM_WEBTTY_IDENTITY_FILE`, then the enrollment's identity file. An ad hoc server started with `--e2e` and no identity source uses the default local identity. Inline identity JSON is an alternative source, not a fallback to an invalid file. The document must contain both encryption and signing identities and match any enrollment pin.

Client endpoint identity selection uses the same explicit file/name/environment sources without an enrollment file. Authenticated E2E requires an explicit source or the target known-server entry's `client_identity`; it does not invent a trusted client identity. `--known-server <name>` selects a pinned local entry for a direct URL without a Control plane lookup. Registered workspace resolution instead uses approved workspace-device material.

For server authorization, inline flag/environment signing keys are combined with the selected file resolver. The file path is selected by flag, then environment, then the server-specific default under `webtty/authorized_clients`. Workspace-managed authorization uses pinned public workspace trust and device credentials instead of operator-supplied client signing keys.

## Refresh registered server trust

Registered servers use local WebTTY enrollment and identity files under
`~/.rstream/webtty`. When the control plane marks a registered server as
workspace-managed, the runtime host must be a trusted workspace device before
server enrollment. The server still uses its local WebTTY identity and pins the
public workspace keyset identity in its enrollment. If local trust material
changes after enrollment, refresh the pin:

```bash
rstream webtty server trust server_id
```

The refreshed pin lets the server verify client proofs with public workspace
trust material. Keep workspace private keys on their trusted devices.
