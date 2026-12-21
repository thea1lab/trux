"""Standalone standard-library worker for the Trux HTTP soak harness."""
from collections import Counter
import concurrent.futures
import http.client
import json
import math
import struct
import threading
import time
from types import SimpleNamespace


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
        conn = http.client.HTTPConnection(args.host, port, timeout=5)
        payload = bytearray([i % 256]) * (args.upload_kib * 1024) if role == "uploads" else None
        start_load.wait()
        try:
            while not stop.is_set() and time.monotonic() < deadline:
                start = time.monotonic_ns()
                if role == "uploads":
                    # A delayed reply from the same client must fail even
                    # when its length and connection match this request.
                    struct.pack_into("!QQ", payload, 0, i, count)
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
                if role == "uploads" and args.read_delay_ms:
                    time.sleep(args.read_delay_ms / 1000)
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
            started = time.monotonic()
            deadline = started + args.seconds
        finally:
            start_load.set()
        results = [job.result() for job in jobs]
    elapsed = time.monotonic() - started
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
                           p99_ms=bucket / 10, requests_per_second=round(total / elapsed, 2))
    return stats
