"""Local network fault, two distinct origins and an authenticated route probe."""

import asyncio
import base64
import contextlib
import http.client
import http.server
import socket
import os
from pathlib import Path
import ssl
import sys
import time
import hmac
import urllib.error
import urllib.request


async def network_gate(discovery=False):
    enabled = Path("/tmp/enabled")
    sessions = set()

    async def pump(reader, writer):
        while data := await reader.read(65536):
            writer.write(data)
            await writer.drain()

    async def handle(reader, writer):
        upstream = None
        tasks = []
        try:
            if not discovery and not enabled.exists():
                # Consume the ClientHello without answering. The client's own
                # TLS handshake deadline must fire before the test restores egress.
                with open("/tmp/blocked", "a") as attempts:
                    attempts.write("blocked\n")
                start = time.monotonic()
                while await reader.read(65536):
                    pass
                if time.monotonic() - start >= 25:
                    with open("/tmp/timeouts", "a") as expired:
                        expired.write(writer.get_extra_info("peername")[0] + "\n")
                return
            if discovery:
                source, upstream = await asyncio.open_unix_connection("/var/run/docker.sock")
            else:
                source, upstream = await asyncio.open_connection("engine", 443)
            sessions.add(writer)
            tasks = [asyncio.create_task(pump(reader, upstream)),
                     asyncio.create_task(pump(source, writer))]
            await asyncio.wait(tasks, return_when=asyncio.FIRST_COMPLETED)
        except (ConnectionError, OSError):
            pass
        finally:
            for task in tasks:
                task.cancel()
            await asyncio.gather(*tasks, return_exceptions=True)
            sessions.discard(writer)
            for stream in (upstream, writer):
                if stream is not None:
                    stream.close()
                    with contextlib.suppress(OSError):
                        await stream.wait_closed()

    if discovery:
        path = Path("/discovery/docker.sock")
        path.unlink(missing_ok=True)
        async with await asyncio.start_unix_server(handle, str(path)) as server:
            await server.serve_forever()
        return
    async with await asyncio.start_server(handle, "0.0.0.0", 443):
        while True:
            if not enabled.exists():
                for writer in tuple(sessions):
                    writer.close()
            await asyncio.sleep(0.05)


def check_routes(offline=False, commands=False, names=("one", "two")):
    trust = ssl.create_default_context(cafile="/fixture/cert.pem")
    for name in names:
        url = f"https://{name}.t.engine.test/"
        expected = name.encode()
        authorization = "Bearer " + os.environ["UPSTREAM_TOKEN"]
        if commands and name == "two":
            url += "fs/sample.txt"
            credentials = ("rstream:" + os.environ["FILES_PASSWORD"]).encode()
            authorization = "Basic " + base64.b64encode(credentials).decode()
            expected = b"recovered document"
        if offline:
            # Confirm that the Engine is up, with the expected certificate.
            with socket.create_connection(("engine", 443), timeout=2) as raw:
                with trust.wrap_socket(raw, server_hostname="engine.test"):
                    pass
            req = urllib.request.Request(url, headers={
                "Authorization": "Bearer " + os.environ["UPSTREAM_TOKEN"]})
            try:
                with urllib.request.urlopen(req, context=trust, timeout=2):
                    raise ValueError(f"{name} still reachable after stop")
            except urllib.error.HTTPError as err:
                if err.code not in (404, 503):
                    raise
            except urllib.error.URLError as err:
                # CE may close a TLS connection for an unregistered SNI.
                if not isinstance(err.reason, (ssl.SSLEOFError, ConnectionResetError)):
                    raise
            except (ConnectionResetError, http.client.RemoteDisconnected):
                pass
            continue
        try:
            with urllib.request.urlopen(url, context=trust, timeout=2):
                raise ValueError(f"{name} accepted an anonymous request")
        except urllib.error.HTTPError as err:
            if err.code not in (401, 403):
                raise
        req = urllib.request.Request(url, headers={"Authorization": authorization})
        with urllib.request.urlopen(req, context=trust, timeout=2) as response:
            if response.status != 200 or response.read(256) != expected:
                raise ValueError(f"unexpected response for {name}")


def edit_tunnels(change):
    # Both containers mount this Linux volume. Replacing the file here emits
    # the same directory event as a configuration editor in the agent's mount.
    path = Path("/config/tunnels.yaml")
    text = path.read_text()
    if change == "direct":
        text = text.replace("  - name: one\n", "  - name: one\n    context: direct\n")
        text += 'contexts:\n  direct:\n    engine: engine:443\n    token: "${RSTREAM_AUTHENTICATION_TOKEN}"\n    transport:\n      mode: tls\n      tls: {serverName: engine.test, caFile: /fixture/cert.pem}\n'
    elif change == "replace":
        text = text.replace("two:8080", "two:8081")
    elif change == "remove":
        text = text[:text.index("  - name: two")] + text[text.index("contexts:"):]
    temp = path.with_suffix(".new")
    temp.write_text(text)
    temp.replace(path)


class Handler(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        if sys.argv[1] == "upstream":
            expected = "Bearer " + os.environ["UPSTREAM_TOKEN"]
            if not hmac.compare_digest(self.headers.get("Authorization", ""), expected):
                self.send_error(401)
                return
            body = sys.argv[2].encode()
        else:
            try:
                check_routes()
            except (OSError, ValueError) as exc:
                self.send_error(503, str(exc))
                return
            body = b"ready"
        self.send_response(200)
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *_args):
        pass


if __name__ == "__main__":
    if sys.argv[1] in ("gate", "discovery"):
        asyncio.run(network_gate(discovery=sys.argv[1] == "discovery"))
    elif sys.argv[1] in ("direct", "replace", "remove"):
        edit_tunnels(sys.argv[1])
    elif sys.argv[1] == "inventory":
        check_routes(names=("one", "three"))
        check_routes(offline=True, names=("two",))
    elif sys.argv[1] in ("stable", "removed"):
        check_routes(names=("one",))
        if sys.argv[1] == "removed":
            check_routes(offline=True, names=("two",))
    elif sys.argv[1] in ("check", "offline", "commands"):
        check_routes(offline=sys.argv[1] == "offline", commands=sys.argv[1] == "commands")
    else:
        port = 8080 if sys.argv[1] == "upstream" else 8090
        http.server.ThreadingHTTPServer(("0.0.0.0", port), Handler).serve_forever()
