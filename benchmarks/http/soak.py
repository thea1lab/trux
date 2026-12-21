"""Exercise the real HTTP example under a cgroup v2 limit, on a local IPv4 interface."""
import argparse
from contextlib import contextmanager
import ipaddress
import json
import math
from pathlib import Path
import socket
import subprocess
import sys
import tempfile
import time
import uuid

ROOT = Path(__file__).resolve().parents[2]
HOST = "127.0.0.1"
CLIENT_IMAGE = "python:3.13-alpine"


@contextmanager
def client_network(args):
    if not args.docker_client:
        yield None
        return
    # Prepare the image outside the server's time and memory budget.
    if subprocess.run(["docker", "image", "inspect", CLIENT_IMAGE],
                      stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL).returncode:
        subprocess.run(["docker", "pull", CLIENT_IMAGE], check=True, stdout=sys.stderr)
    name = "trux-soak-" + uuid.uuid4().hex
    network = subprocess.check_output(["docker", "network", "create", "--internal",
                                       "--driver", "bridge", name], text=True).strip()
    try:
        gateway = subprocess.check_output(["docker", "network", "inspect", "--format",
                                           "{{(index .IPAM.Config 0).Gateway}}", network],
                                          text=True).strip()
        args.host = str(ipaddress.IPv4Address(gateway))
        yield network
    finally:
        subprocess.run(["docker", "network", "rm", network], check=True,
                       stdout=subprocess.DEVNULL)


def load(port, args, network):
    # Use the same isolated worker on either host. Pass configuration on
    # stdin so no address, port or test data becomes remote shell syntax.
    cmd = [sys.executable, "-I", "-"]
    if network:
        container = "trux-soak-client-" + uuid.uuid4().hex
        cmd = ["docker", "run", "--rm", "-i", "--name", container, "--network", network,
               "--read-only", "--user", "65534:65534", "--cap-drop", "ALL",
               "--security-opt", "no-new-privileges", CLIENT_IMAGE, "python3", "-I", "-"]
    elif args.client_ssh:
        cmd = ["ssh", "-T", "-o", "BatchMode=yes", "-o", "ConnectTimeout=5",
               "--", args.client_ssh, "python3", "-I", "-"]
    config = vars(args).copy()
    del config["client_ssh"]
    worker = Path(__file__).with_name("soak_client.py").read_text()
    script = worker + f"\nprint(json.dumps(load({port}, SimpleNamespace(**{config!r}))))\n"
    try:
        result = subprocess.run(cmd, input=script, capture_output=True, text=True,
                                timeout=args.seconds + 15)
    except (subprocess.TimeoutExpired, KeyboardInterrupt):
        if network:
            subprocess.run(["docker", "rm", "--force", container], capture_output=True)
        raise
    if result.returncode:
        raise RuntimeError("client failed: " + result.stderr.strip())
    return json.loads(result.stdout)


def run(directory, args, fallback, network):
    seconds, gpu = args.seconds, args.gpu
    with socket.socket() as sock:
        sock.bind((args.host, 0))
        port = sock.getsockname()[1]
    fixture = "benchmarks/http/mixed.tx" if gpu else "examples/projects/http_server/main.tx"
    source = (ROOT / fixture).read_text()
    if source.count("http.listen(8080)") != 1 or source.count("serving(8080)") != 1:
        raise RuntimeError("expected a single listen call")
    path = directory / "echo.tx"
    source = source.replace("serving(8080)", f"serving({port})")
    path.write_text(source.replace("http.listen(8080)", f'http.serve("{args.host}", {port}, 2)'))
    exe = directory / "server"
    subprocess.run([ROOT / "bin/trux", "build", "-o", exe, path], check=True)
    unit = "trux-soak-" + uuid.uuid4().hex
    mode = "TRUX_HTTP_NO_DIRECT" if fallback else "TRUX_HTTP_REQUIRE_DIRECT"
    subprocess.run(["systemd-run", "--user", "--quiet", "--collect", "--unit", unit,
                    "-p", "MemoryMax=256M", "-p", "MemorySwapMax=0", "-p", "Type=exec",
                    "-p", f"RuntimeMaxSec={seconds + 30}", "-E", f"{mode}=1",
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
                with socket.create_connection((args.host, port), timeout=.2):
                    break
            except OSError:
                time.sleep(.05)
        else:
            raise RuntimeError("HTTP server did not start")
        stats = load(port, args, network)
        slow = [role for role, result in stats.items()
                if args.max_p99_ms is not None and result["p99_ms"] > args.max_p99_ms]
        client = "docker" if network else args.client_ssh or "local"
        stats.update(host=args.host, client=client, seconds=args.seconds,
                     clients=args.clients, upload_kib=args.upload_kib,
                     slow_ms=args.slow_ms, read_delay_ms=args.read_delay_ms,
                     reconnect_every=args.reconnect_every)
        stats["memory_peak_bytes"] = int((folder / "memory.peak").read_text())
        stats["mode"] = mode
        print(json.dumps(stats), flush=True)
        if slow:
            raise RuntimeError(f"{mode} p99 exceeded {args.max_p99_ms} ms for {', '.join(slow)}")
    finally:
        subprocess.run(["systemctl", "--user", "stop", unit], check=False)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--host", type=ipaddress.IPv4Address, default=HOST,
                        help="local IPv4 address to bind and exercise (default: loopback)")
    client = parser.add_mutually_exclusive_group()
    client.add_argument("--docker-client", action="store_true",
                        help="run the clients on an isolated Docker bridge")
    client.add_argument("--client-ssh", metavar="HOST",
                        help="run the Python worker on a designated SSH host")
    parser.add_argument("--seconds", type=int, default=60)
    parser.add_argument("--gpu", action="store_true", help="run concurrent CUDA and CPU requests")
    parser.add_argument("--clients", type=int, default=32, help="concurrent clients (default 32)")
    parser.add_argument("--upload-kib", type=int, default=200, help="body size per echo request")
    parser.add_argument("--slow-ms", type=int, default=0, help="pause halfway through each upload")
    parser.add_argument("--read-delay-ms", type=int, default=0,
                        help="pause before reading each echo response body")
    parser.add_argument("--reconnect-every", type=int, default=0,
                        help="reconnect after N requests per client (0 keeps connections open)")
    parser.add_argument("--max-p99-ms", type=float,
                        help="fail if any client group exceeds this p99 latency in milliseconds")
    args = parser.parse_args()
    if args.max_p99_ms is not None and (not math.isfinite(args.max_p99_ms) or args.max_p99_ms <= 0):
        parser.error("p99 limit must be finite and positive")
    if args.host.is_unspecified or args.host.is_multicast or args.host.is_reserved:
        parser.error("use a specific local unicast address")
    if args.docker_client and str(args.host) != HOST:
        parser.error("--docker-client selects its own bridge address")
    if args.client_ssh and (args.host.is_loopback or args.client_ssh.startswith("-")):
        parser.error("--client-ssh needs an SSH destination and a non-loopback --host on the server")
    args.host = str(args.host)
    if args.clients < 4 or not 1 <= args.upload_kib <= 10240:
        parser.error("use at least 4 clients and an upload size of 1-10240 KiB")
    if args.reconnect_every < 0 or not 0 <= args.slow_ms <= 5000:
        parser.error("reconnect interval must be nonnegative and upload pause must be 0-5000 ms")
    if not 0 <= args.read_delay_ms <= 5000:
        parser.error("read delay must be 0-5000 ms")
    if args.seconds < 1:
        parser.error("seconds must be positive")
    with client_network(args) as network, tempfile.TemporaryDirectory() as temp:
        for fallback in (False, True):
            run(Path(temp), args, fallback, network)
