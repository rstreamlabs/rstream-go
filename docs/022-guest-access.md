# Share an HTTPS link with guests

A guest opens a published HTTP service in a browser without joining a workspace. Start with a local preview listening on port 3000. Use a project that allows public links, an authenticated publisher with permission to create tunnels and a compatible subscription. Each method requires explicit Engine support. A client that cannot confirm support stops before serving traffic.

## Share a preview

```sh
rstream forward 3000 --http --guest-email alex@example.org
```

Open the returned URL in a new browser session. The visitor enters an address and requests a six-digit code. Only an allowed mailbox receives it. Codes work once for up to ten minutes. The browser returns to the requested path. Check a different address in a fresh browser session. The response looks the same and no code is delivered.

Repeat `--guest-email` for several people. Add `--guest-email-domain example.org` to allow every mailbox in that exact domain. These two lists form a union. A parent domain does not include subdomains. A code proves control of a mailbox. For organization membership, choose one of the following commands instead.

```sh
rstream forward 3000 --http --guest-google-workspace atelier.example
rstream forward 3000 --http --guest-github-org atelier
rstream forward 3000 --http --guest-microsoft-tenant 11111111-2222-4333-8444-555555555555
```

Google requires a managed domain, GitHub requires active organization membership and Microsoft Entra requires a member account. GitHub requests read access to organization and team memberships. A provider restriction or an unavailable membership claim prevents access. Existing sessions last up to an hour. Closing the tunnel revokes its guest access.

For a recipient list that should stay out of process arguments, create a private YAML file with `emails: [alex@example.org]` and run `rstream forward 3000 --http --guest-policy-file /run/secrets/guests.yaml`. Use `--guest-policy-file -` to read a policy without file references from standard input. The file supplies the complete guest policy, including any deadline. Use the same mapping under `tunnel.http.auth.guest` in a run configuration.

## Share files

```sh
rstream files ./exports --guest-email alex@example.org --challenge-mode
rstream files ./report.pdf --guest-password
rstream files ./report.pdf --guest-password-file /run/secrets/preview
```

Guest shares are read-only. The optional challenge runs before the guest form. The password prompt hides input. Use a generated secret with at least 16 characters, six distinct characters after case folding and at most 256 UTF-8 bytes. Keep files containing secrets outside the shared path. Use `-` for standard input. A shared password cannot distinguish visitors. The existing `--password`, `--password-file` and `--username` provide local HTTP Basic authentication and cannot be combined with guests.

## Bound the invitation

Set `--guest-until` to a future RFC3339 timestamp with an offset. This caps guest sessions and leaves a separately enabled machine credential in effect. Adding `--token-auth` gives authorized API callers an independent path. A rejected token never falls back to the browser. Guest access cannot be combined with rstream Auth, mTLS, a private tunnel or a project requiring account or token authentication. Stop the foreground command with Ctrl+C to remove the link.

## Publish from Go

```go
tunnel, err := channel.CreateTunnel(ctx, rstream.TunnelProperties{
    Protocol: rstream.ProtocolPtr(rstream.ProtocolHTTP),
    Publish: rstream.BoolPtr(true),
    Guest: &rstream.GuestAccess{Emails: []string{"alex@example.org"}},
})
if err != nil {
    return err
}
defer tunnel.Close()
```

The program still owns the listener. Keep private input in memory for reconnects. Inventory returns only `GuestAuth`. A constrained issuer sets `EngineTokenGrant.CreateTunnels` and `Guests: &rstream.GuestGrant{EmailDomains: []string{"example.org"}}`. Include `TokenAuth: true` in the grant to require the mixed mode. The signed claims are readable by the token holder. `Password: true` authorizes the method without recording the password.

## Upgrade order

Use an Engine that accepts control protocol 1.4.8 before upgrading the agent. An older Engine rejects this client at connection time, including for non-guest tunnels. Guest creation also requires explicit advertisement of the selected method. Keep the existing agent until the Engine is compatible.
