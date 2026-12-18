"""Exercise the real HTTP example under a cgroup v2 limit, on loopback only."""
import argparse
import concurrent.futures
import http.client
import json
import math
from pathlib import Path
import socket
import subprocess
import tempfile
import time
import uuid

ROOT = Path(__file__).resolve().parents[2]
HOST = "127.0.0.1"


def load(port, duration, gpu):
    large = b"x" * (200 * 1024)
    deadline = time.monotonic() + duration

    def worker(i):
        times = []
        conn = http.client.HTTPConnection(HOST, port, timeout=3)
        try:
            while time.monotonic() < deadline:
                start = time.monotonic_ns()
                if i < 2:
                    conn.request("POST", "/echo", large)
                    expected = large
                elif gpu and i < 4:
                    value = 21 if (i + len(times)) % 2 else 7
                    conn.request("POST", "/double", str(value))
                    expected = str(value * 2).encode()
                else:
                    conn.request("GET", "/health")
                    expected = b"ok\n"
                response = conn.getresponse()
                body = response.read()
                if response.status != 200 or body != expected:
                    raise RuntimeError(f"worker {i}: HTTP {response.status}, body {body[:80]!r}")
                times.append((time.monotonic_ns() - start) / 1e6)
        finally:
            conn.close()
        return times

    with concurrent.futures.ThreadPoolExecutor(8) as pool:
        results = list(pool.map(worker, range(8)))
    stats = {}
    groups = {"uploads": results[:2], "health": results[4:] if gpu else results[2:]}
    if gpu:
        groups["gpu"] = results[2:4]
    for name, group in groups.items():
        times = sorted(ms for seq in group for ms in seq)
        if not times:
            raise RuntimeError(f"no {name} completed")
        stats[name] = dict(count=len(times), p99_ms=round(times[math.ceil(.99*len(times))-1], 3))
    return stats


def run(directory, seconds, fallback, gpu):
    with socket.socket() as sock:
        sock.bind((HOST, 0))
        port = sock.getsockname()[1]
    fixture = "benchmarks/http/mixed.tx" if gpu else "examples/projects/http_server/main.tx"
    source = (ROOT / fixture).read_text()
    if source.count("http.listen(8080)") != 1:
        raise RuntimeError("expected a single listen call")
    path = directory / "echo.tx"
    path.write_text(source.replace("http.listen(8080)", f'http.serve("{HOST}", {port}, 2)'))
    exe = directory / "server"
    subprocess.run([ROOT / "bin/trux", "build", "-o", exe, path], check=True)
    unit = "trux-soak-" + uuid.uuid4().hex
    mode = "TRUX_HTTP_NO_DIRECT" if fallback else "TRUX_HTTP_REQUIRE_DIRECT"
    subprocess.run(["systemd-run", "--user", "--quiet", "--collect", "--unit", unit,
                    "-p", "MemoryMax=256M", "-p", "MemorySwapMax=0", "-p", "Type=exec",
                    "-p", f"RuntimeMaxSec={seconds + 20}", "-E", f"{mode}=1",
                    "-E", "TRUX_HTTP_DIRECT_SLOTS=512", "-E", "TRUX_HTTP_MEM_FLOOR_MB=32",
                    exe], check=True)
    try:
        group = subprocess.check_output(["systemctl", "--user", "show", unit,
                                         "-p", "ControlGroup", "--value"], text=True).strip()
        if not group:
            raise RuntimeError("server exited during startup")
        folder = Path("/sys/fs/cgroup") / group.lstrip("/")
        if int((folder / "memory.max").read_text()) != 256 * 1024**2:
            raise RuntimeError("server memory limit was not applied")
        for _ in range(100):
            try:
                with socket.create_connection((HOST, port), timeout=.2):
                    break
            except OSError:
                time.sleep(.05)
        stats = load(port, seconds, gpu)
        stats["memory_peak_bytes"] = int((folder / "memory.peak").read_text())
        stats["mode"] = mode
        stats["seconds"] = seconds
        print(json.dumps(stats), flush=True)
    finally:
        subprocess.run(["systemctl", "--user", "stop", unit], check=False)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--seconds", type=int, default=60)
    parser.add_argument("--gpu", action="store_true", help="run concurrent CUDA and CPU requests")
    args = parser.parse_args()
    if args.seconds < 1:
        parser.error("seconds must be positive")
    with tempfile.TemporaryDirectory() as temp:
        for fallback in (False, True):
            run(Path(temp), args.seconds, fallback, args.gpu)
