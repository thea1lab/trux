"""Exercise the three CPU HTTP entry points under the host sanitizers."""
import http.client
import os
from pathlib import Path
import shutil
import signal
import socket
import subprocess
import sys
import time


def check(work, source, route, expected):
    # Isolate the database and bind two workers exclusively to loopback.
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        port = sock.getsockname()[1]
    path = work / source
    if source.name == "main.tx":
        shutil.copytree(source.parent, path.parent)
    else:
        path.parent.mkdir(parents=True, exist_ok=True)
    text = source.read_text()
    if text.count("http.listen(8080)") != 1 or text.count("serving(8080)") != 1:
        raise RuntimeError(f"unexpected listener in {source}")
    text = text.replace("serving(8080)", f"serving({port})")
    text = text.replace("http.listen(8080)", f'http.serve("127.0.0.1", {port}, 2)')
    path.write_text(text.replace("/tmp/bench.db", "bench.db"))
    subprocess.run(["./bin/trux", "emit-c", "--out-dir", work, path],
                   check=True, stdout=subprocess.DEVNULL)
    libs = [work / "sqlite3.o", work / "yyjson.o"] if source.name == "server.tx" else []
    exe = work / "server"
    subprocess.run([os.environ.get("CC", "cc"), "-std=c11", "-O1", "-g", "-no-pie",
                    "-fno-omit-frame-pointer", "-fsanitize=address,undefined",
                    work / source.with_suffix(".c").name, *libs, "-lm", "-pthread", "-luring",
                    "-o", exe], check=True)
    with subprocess.Popen([exe], cwd=work) as server:
        conn = http.client.HTTPConnection("127.0.0.1", port, timeout=5)
        try:
            for _ in range(100):
                if server.poll() is not None:
                    raise RuntimeError(f"{source} exited during startup")
                try:
                    conn.connect()
                    break
                except ConnectionRefusedError:
                    time.sleep(.05)
            else:
                raise RuntimeError(f"{source} failed to start")
            for _ in range(4):
                conn.request("GET", route)
                response = conn.getresponse()
                if response.status != 200 or response.read() != expected:
                    raise RuntimeError(f"unexpected response from {source} {route}")
        finally:
            conn.close()
            server.terminate()
            try:
                server.wait(timeout=5)
            except subprocess.TimeoutExpired:
                server.kill()
                raise
        if server.returncode != -signal.SIGTERM:
            raise RuntimeError(f"{source} exited with {server.returncode}")
    print(f"checked {source}", flush=True)


if __name__ == "__main__":
    root = Path(sys.argv[1]).resolve()
    check(root, Path("examples/projects/http_server/main.tx"), "/health", b"ok\n")
    check(root, Path("examples/projects/http_multi_file/main.tx"), "/health", b'{"status":"ok"}\n')
    check(root, Path("benchmarks/http/server.tx"), "/plaintext", b"Hello, World!\n")
