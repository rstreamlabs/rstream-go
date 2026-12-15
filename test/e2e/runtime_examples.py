# See LICENSE file in the project root for license information.
"""Exercise private Go example pairs in a dedicated datagram-capable context."""

import os
from pathlib import Path
import signal
import socket
import subprocess
import tempfile
import threading
import time
import unittest

EXAMPLES = Path(__file__).resolve().parents[2] / "out" / "examples"


class PrivateExamples(unittest.TestCase):
    def pair(self, name, expected, options=(), client_args=()):
        with tempfile.TemporaryFile() as log:
            server = subprocess.Popen(
                [EXAMPLES / (name + "-server"), *options], stdout=log, stderr=log
            )
            try:
                deadline = time.monotonic() + 15
                while b"Server listening on" not in os.pread(log.fileno(), 4096, 0):
                    self.assertIsNone(server.poll(), "server exited during startup")
                    self.assertLess(time.monotonic(), deadline, "server did not start")
                    time.sleep(0.05)
                result = subprocess.run(
                    [EXAMPLES / (name + "-client"), *options, *client_args],
                    stdout=subprocess.PIPE,
                    stderr=subprocess.STDOUT,
                    timeout=25,
                )
                self.assertEqual(result.returncode, 0, "client failed")
                for marker in expected:
                    self.assertIn(marker, result.stdout)
                self.assertIsNone(server.poll(), "server exited before interrupt")
                server.send_signal(signal.SIGINT)
                self.assertEqual(server.wait(timeout=10), 0, "unclean shutdown")
                if name == "quic-echo":
                    self.assertNotIn(b"Application error 0x0", os.pread(log.fileno(), 16384, 0))
            finally:
                if server.poll() is None:
                    server.kill()
                    server.wait(timeout=5)

    def test_stream(self):
        self.pair("stream-echo", [b"Received", b"Hello from rstream-go!"])

    def test_quic(self):
        self.pair("quic-echo", [b"Received stream", b"Received datagram"])

    def test_http3(self):
        self.pair(
            "http-h3",
            [b"200 OK", socket.gethostname().encode()],
            client_args=["--insecure-demo-tls"],
        )

    def test_connect_ip(self):
        self.pair("masque", [b"CONNECT-IP packet echo ok"], ["--variant", "connect-ip"])

    def test_connect_udp(self):
        with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as sock:
            sock.bind(("127.0.0.1", 0))
            sock.settimeout(0.25)
            done = threading.Event()

            def echo():
                while not done.is_set():
                    try:
                        message, addr = sock.recvfrom(65535)
                    except socket.timeout:
                        continue
                    sock.sendto(message, addr)

            worker = threading.Thread(target=echo)
            worker.start()
            try:
                self.pair(
                    "masque",
                    [b"CONNECT-UDP echo ok"],
                    ["--variant", "connect-udp"],
                    ["--target", f"127.0.0.1:{sock.getsockname()[1]}"],
                )
            finally:
                done.set()
                worker.join(timeout=2)
                self.assertFalse(worker.is_alive())


if __name__ == "__main__":
    if not os.environ.get("RSTREAM_CONTEXT"):
        raise SystemExit("Set RSTREAM_CONTEXT to a dedicated test context.")
    unittest.main()
