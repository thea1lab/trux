"""Exercise the real HTTP example under a cgroup v2 limit, on loopback only."""
import argparse
from collections import Counter
import concurrent.futures
import http.client
import json
import math
from pathlib import Path
import socket
import subprocess
import tempfile
import threading
import time
import uuid

ROOT = Path(__file__).resolve().parents[2]
HOST = "127.0.0.1"


def load(port, args):
    uploads = args.clients // 4
    gpu_clients = uploads if args.gpu else 0
    roles = (["uploads"] * uploads + ["gpu"] * gpu_clients +
             ["health"] * (args.clients - uploads - gpu_clients))
    deadline = 0.0
    start_load = threading.Event()
    stop = threading.Event()

    def worker(i, role):
        # Keep a histogram instead of retaining every latency in a long run.
        times = Counter()
        count = 0
        conn = http.client.HTTPConnection(HOST, port, timeout=5)
        payload = bytes([i % 256]) * (args.upload_kib * 1024) if role == "uploads" else None
        start_load.wait()
        try:
            while not stop.is_set() and time.monotonic() < deadline:
                start = time.monotonic_ns()
                if role == "uploads":
                    if args.slow_ms:
                        conn.putrequest("POST", "/echo")
                        conn.putheader("Content-Length", str(len(payload)))
                        conn.endheaders()
                        middle = len(payload) // 2
                        conn.send(payload[:middle])
                        time.sleep(args.slow_ms / 1000)
                        conn.send(payload[middle:])
                    else:
                        conn.request("POST", "/echo", payload)
                    expected = payload
                elif role == "gpu":
                    value = 21 if (i + count) % 2 else 7
                    conn.request("POST", "/double", str(value))
                    expected = str(value * 2).encode()
                else:
                    conn.request("GET", "/health")
                    expected = b"ok\n"
                response = conn.getresponse()
                body = response.read()
                if response.status != 200 or body != expected:
                    raise RuntimeError(f"worker {i}: HTTP {response.status}, body {body[:80]!r}")
                elapsed_ns = time.monotonic_ns() - start
                times[(elapsed_ns + 99_999) // 100_000] += 1
                count += 1
                if args.reconnect_every and count % args.reconnect_every == 0:
                    conn.close()
            if not count and not stop.is_set():
                raise RuntimeError(f"{role} worker {i} completed no requests")
        except Exception:
            stop.set()
            raise
        finally:
            conn.close()
        return times

    with concurrent.futures.ThreadPoolExecutor(args.clients) as pool:
        try:
            jobs = [pool.submit(worker, i, role) for i, role in enumerate(roles)]
            deadline = time.monotonic() + args.seconds
        finally:
            start_load.set()
        results = [job.result() for job in jobs]
    stats = {}
    for name in dict.fromkeys(roles):
        histogram = Counter()
        counts = []
        for role, times in zip(roles, results):
            if role == name:
                histogram.update(times)
                counts.append(sum(times.values()))
        total = sum(counts)
        remaining = math.ceil(.99 * total)
        for bucket in sorted(histogram):
            remaining -= histogram[bucket]
            if remaining <= 0:
                break
        stats[name] = dict(clients=len(counts), count=total, min_per_client=min(counts),
                           p99_ms=bucket / 10)
    return stats


def run(directory, args, fallback):
    seconds, gpu = args.seconds, args.gpu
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
        else:
            raise RuntimeError("HTTP server did not start")
        stats = load(port, args)
        stats.update(seconds=args.seconds, clients=args.clients, upload_kib=args.upload_kib,
                     slow_ms=args.slow_ms, reconnect_every=args.reconnect_every)
        stats["memory_peak_bytes"] = int((folder / "memory.peak").read_text())
        stats["mode"] = mode
        print(json.dumps(stats), flush=True)
    finally:
        subprocess.run(["systemctl", "--user", "stop", unit], check=False)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--seconds", type=int, default=60)
    parser.add_argument("--gpu", action="store_true", help="run concurrent CUDA and CPU requests")
    parser.add_argument("--clients", type=int, default=32, help="concurrent clients (default 32)")
    parser.add_argument("--upload-kib", type=int, default=200, help="body size per echo request")
    parser.add_argument("--slow-ms", type=int, default=0, help="pause halfway through each upload")
    parser.add_argument("--reconnect-every", type=int, default=0,
                        help="reconnect after N requests per client (0 keeps connections open)")
    args = parser.parse_args()
    if args.clients < 4 or not 1 <= args.upload_kib <= 10240:
        parser.error("use at least 4 clients and an upload size of 1-10240 KiB")
    if args.reconnect_every < 0 or not 0 <= args.slow_ms <= 5000:
        parser.error("reconnect interval must be nonnegative and upload pause must be 0-5000 ms")
    if args.seconds < 1:
        parser.error("seconds must be positive")
    with tempfile.TemporaryDirectory() as temp:
        for fallback in (False, True):
            run(Path(temp), args, fallback)
