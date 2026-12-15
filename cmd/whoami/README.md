# Inspect an HTTP request with rstream whoami

`whoami` is a small HTTP server for checking what reaches a service behind
a tunnel. It runs without a project, token or Go installation.

Run the [Docker image](https://hub.docker.com/r/rstream/whoami) on Linux
AMD64 or ARM64, including Docker Desktop.

```sh
docker run --rm -p 127.0.0.1:8080:8080 rstream/whoami:1.0.0
```

In another terminal, send a request.

```sh
curl -fsS 'http://127.0.0.1:8080/hello?from=rstream'
```

Expect JSON with `"method":"GET"`, `"path":"/hello?from=rstream"` and
`"host":"127.0.0.1:8080"`. The response also reports the HTTP version,
peer address, client IP and UTC time. Stop the container with Ctrl+C.

To compare the host and protocol through a tunnel, follow the
[YAML example](../../examples/run-yaml) or use
[Docker discovery](../../examples/run-docker) to start both containers together.

## What the caller can see

Use test traffic. The response includes the query string. The reported client
IP uses forwarding headers when present and does not establish identity.
Request headers are omitted by default. `WHOAMI_INCLUDE_HEADERS=true`
includes headers with selected sensitive values redacted. Keep that option
off for public demos. Use `WHOAMI_LISTEN` to change the default `:8080`
listener and adjust the container port mapping to match.
