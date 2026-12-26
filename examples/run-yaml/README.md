# Forward a service from YAML

Use this example to define a tunnel in a file and apply it with the CLI.

| Prerequisite | Purpose |
| --- | --- |
| Docker and the rstream CLI | Docker runs [whoami](../../cmd/whoami). [Install the CLI](../../docs/000-installation.md) to apply the tunnel. |
| An authorized rstream context | Select a project that permits a published HTTP tunnel. See the [CLI workflow](../../docs/002-cli-workflow.md). |

From the repository root, start the upstream service:

```sh
docker run --rm -p 127.0.0.1:8080:8080 rstream/whoami:1.0.0
```

With an existing HTTP server on `127.0.0.1:8080`, skip the container.
In a second terminal, apply the bundled [tunnels.yaml](tunnels.yaml) and watch for updates.

```sh
rstream -v run --apply examples/run-yaml/tunnels.yaml --watch
```

Request the printed forwarding URL to see the JSON description of your
request. Keep secrets out of the URL. When your project requires HTTP token authentication, set
`tunnel.http.auth.token: true` before applying the file and
[verify it with a scoped caller token](https://rstream.io/docs/tunnels/http-tunnels/authentication#token-authentication).
Stop both processes with Ctrl+C. The
[configuration guide](../../docs/007-declarative-tunnels.md#yaml-schema)
covers the remaining YAML fields.

## Restrict a published preview

With a compatible Engine, add the following under the HTTP service's `tunnel.http` mapping. Replace the sample domain before running the example.

```yaml
auth:
  guest:
    emailDomains: [example.org]
```

The visitor requests a code in the browser. The preview stays unavailable if guest access cannot be negotiated.
