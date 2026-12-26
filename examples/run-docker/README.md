# Forward a Docker service from labels

Publish a disposable HTTP service with the rstream CLI. Compose starts
[whoami](../../cmd/whoami) from Docker Hub. The CLI discovers labeled
containers and updates their tunnels as Docker reports changes.

| Prerequisite | Purpose |
| --- | --- |
| Docker with Compose | Runs both services and provides the Docker socket used for discovery. |
| Engine endpoint and project token | Authorize the agent to publish HTTP tunnels. Use a token scoped to this example's project. |
| Registry access | [Compose](docker-compose.yml) pulls `rstream/whoami:1.0.0` and `rstream/rstream:latest`. |

In the directory containing `docker-compose.yml`, copy [`.env.example`](.env.example)
to `.env` and set these values. Keep the file private.

| Variable | Value |
| --- | --- |
| `RSTREAM_ENGINE` | Engine hostname and port for the project, such as `engine.example.com:443`. |
| `RSTREAM_AUTHENTICATION_TOKEN` | Token with the required permissions on that project. |

The discovery container can access the Docker socket and read labels on
other running containers. Use an isolated Docker host for this example.
Anyone with the public URL can query the sample service by default.
The response includes the request path and query string. Use test data.
To require HTTP access tokens, add the label
`rstream.tunnel.web.http.auth.token: "true"` before starting it.

```sh
docker compose up
```

Open the forwarding URL from the rstream service logs and check that `whoami`
returns JSON with `"method":"GET"` and `"path":"/"` for a request to `/`.
If you configured token authentication, use an authorized request and confirm
an anonymous request is denied. Stop Compose with Ctrl+C,
then run `docker compose down` to remove its containers and network.
See [declarative tunnels](../../docs/007-declarative-tunnels.md) for label options.

## Limit a preview to a GitHub organization

Add `rstream.tunnel.preview.http.auth.guest.github-org=atelier` alongside the `preview` forward label, using the same tunnel name and the intended organization. Restart the service and check the visitor page in a new browser. Keep passwords and private recipient lists out of labels.
