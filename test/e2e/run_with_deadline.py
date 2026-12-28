"""Run a runtime-test command with inherited IO and bounded process-group cleanup."""

import argparse
import math
import os
from pathlib import Path
import select
import signal
import subprocess
import sys
import time


def signal_group(process, number):
    try:
        os.killpg(process.pid, number)
    except ProcessLookupError:
        pass
    except PermissionError:
        # Darwin may deny signaling an orphaned group after its last member
        # exits. Verify the group has no live members; never hide a real denial.
        if sys.platform != "darwin" or group_has_live_members(process.pid):
            raise


def group_has_live_members(group_id):
    snapshot = subprocess.run(
        ["ps", "-axo", "pgid=,stat="],
        capture_output=True,
        text=True,
        check=True,
        timeout=1,
    )
    for line in snapshot.stdout.splitlines():
        fields = line.split()
        if len(fields) != 2:
            raise ValueError("cannot verify process-group cleanup")
        if fields[0] == str(group_id) and not fields[1].startswith("Z"):
            return True
    return False


def stop_group(process):
    signal_group(process, signal.SIGTERM)
    try:
        process.wait(timeout=2)
    except subprocess.TimeoutExpired:
        pass
    # A child may have exited while a grandchild still holds inherited IO open.
    signal_group(process, signal.SIGKILL)
    process.wait()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--open-stdin", type=Path, help="send a fixture and keep stdin open")
    parser.add_argument("--exit-after-input", type=float, help="seconds allowed after the last write")
    parser.add_argument("seconds", type=float)
    parser.add_argument("command", nargs=argparse.REMAINDER)
    args = parser.parse_args()
    if not math.isfinite(args.seconds) or args.seconds <= 0:
        parser.error("seconds must be finite and positive")
    if (args.open_stdin is None) != (args.exit_after_input is None):
        parser.error("--open-stdin and --exit-after-input must be used together")
    if args.exit_after_input is not None and (
        not math.isfinite(args.exit_after_input) or args.exit_after_input <= 0
    ):
        parser.error("exit timeout must be finite and positive")
    if not args.command:
        parser.error("a command is required")
    pending = None
    if args.open_stdin is not None:
        pending = memoryview(args.open_stdin.read_bytes())
        if not pending:
            parser.error("stdin fixture must not be empty")
    interrupted = 0

    def interrupt(number, _frame):
        nonlocal interrupted
        interrupted = number

    for number in (signal.SIGINT, signal.SIGTERM):
        signal.signal(number, interrupt)
    process = subprocess.Popen(
        args.command,
        start_new_session=True,
        stdin=subprocess.PIPE if pending is not None else None,
    )
    deadline = time.monotonic() + args.seconds
    exit_deadline = None
    try:
        if process.stdin is not None:
            os.set_blocking(process.stdin.fileno(), False)
        while True:
            if interrupted:
                return 128 + interrupted
            now = time.monotonic()
            remaining = deadline - now
            if remaining <= 0:
                print(
                    f"Runtime command exceeded its {args.seconds:g} second deadline",
                    file=sys.stderr,
                )
                return 124
            if pending:
                # Bound the transfer even if the client stops reading. Leave the
                # write end open until the process exits or we terminate it.
                fd = process.stdin.fileno()
                if not select.select([], [fd], [], min(remaining, 0.2))[1]:
                    continue
                try:
                    pending = pending[os.write(fd, pending):]
                except BlockingIOError:
                    continue
                except BrokenPipeError:
                    print("Client closed stdin before the full transfer", file=sys.stderr)
                    return 1
                if not pending:
                    exit_deadline = time.monotonic() + args.exit_after_input
                continue
            if exit_deadline is not None:
                remaining = min(remaining, exit_deadline - now)
                if remaining <= 0:
                    print(
                        f"Client did not exit within {args.exit_after_input:g} seconds "
                        "of the final write with stdin still open",
                        file=sys.stderr,
                    )
                    return 124
            try:
                code = process.wait(timeout=min(remaining, 0.2))
                return code if code >= 0 else 128 - code
            except subprocess.TimeoutExpired:
                continue
    finally:
        stop_group(process)
        if process.stdin is not None:
            process.stdin.close()


if __name__ == "__main__":
    sys.exit(main())
