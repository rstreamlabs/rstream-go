# Forward a Docker service from labels

Publish a disposable HTTP service with the rstream CLI. Compose builds
[`whoami`](../../cmd/whoami) from this checkout. The CLI discovers labeled
containers and updates their tunnels as Docker reports changes.

| Prerequisite | Purpose |
| --- | --- |
| Docker with Compose | Runs both services and provides the Docker socket used for discovery. |
| Engine endpoint and project token | Authorize the agent to publish HTTP tunnels. Use a token scoped to this example's project. |
| Registry access | The [build](../../cmd/whoami/Dockerfile) pulls the Go builder and [Compose](docker-compose.yml) pulls `rstream/rstream:latest` from Docker Hub. |

From `examples/run-docker` in a full checkout, copy [`.env.example`](.env.example)
to `.env` and set these values. Keep the file private.

| Variable | Value |
| --- | --- |
| `RSTREAM_ENGINE` | Engine hostname and port for the project, such as `engine.example.com:443`. |
| `RSTREAM_AUTHENTICATION_TOKEN` | Token with the required permissions on that project. |

The discovery container can access the Docker socket and read labels on
other running containers. Use an isolated Docker host for this example.
Anyone with the public URL can query the sample service by default.
To require HTTP access tokens, add the label
`rstream.tunnel.web.http.auth.token: "true"` before starting it.

```sh
docker compose up --build
```

Open the forwarding URL from the rstream service logs and check that `whoami`
returns JSON with `"method":"GET"` and `"path":"/"` for a request to `/`.
If you configured token authentication, use an authorized request and confirm
an anonymous request is denied. Stop Compose with Ctrl+C,
then run `docker compose down` to remove its containers and network.
See [declarative tunnels](../../docs/007-declarative-tunnels.md) for label options.
