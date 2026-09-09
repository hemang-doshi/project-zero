#!/usr/bin/env python3
"""Guarded launch smoke test for the native ZeroApp process."""

import argparse
import pathlib
import subprocess
import tempfile
import time


def resident_kib(pid: int) -> int:
    output = subprocess.check_output(["/bin/ps", "-o", "rss=", "-p", str(pid)], text=True).strip()
    if not output:
        raise RuntimeError("ZeroApp exited during memory smoke test")
    return int(output)


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--app", default=".runtime/v03-build/Zero.app")
    parser.add_argument("--seconds", type=int, default=30)
    parser.add_argument("--max-mib", type=int, default=256)
    args = parser.parse_args()
    app = pathlib.Path(args.app).resolve()
    executable = app / "Contents/MacOS/ZeroApp"
    if not executable.is_file() or args.seconds < 5 or args.max_mib < 64:
        parser.error("a built ZeroApp, at least five seconds, and a 64 MiB minimum ceiling are required")

    with tempfile.TemporaryDirectory(prefix="project-zero-memory-") as isolated:
        missing_socket = pathlib.Path(isolated) / "offline.sock"
        process = subprocess.Popen([str(executable), "--socket", str(missing_socket)])
        peak_kib = 0
        try:
            for _ in range(args.seconds):
                time.sleep(1)
                rss = resident_kib(process.pid)
                peak_kib = max(peak_kib, rss)
                if rss > args.max_mib * 1024:
                    raise RuntimeError(f"ZeroApp exceeded {args.max_mib} MiB: {rss / 1024:.1f} MiB")
        finally:
            process.terminate()
            try:
                process.wait(timeout=5)
            except subprocess.TimeoutExpired:
                process.kill()
                process.wait(timeout=5)
    print(f"ZeroApp memory smoke passed: peak={peak_kib / 1024:.1f} MiB ceiling={args.max_mib} MiB")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
