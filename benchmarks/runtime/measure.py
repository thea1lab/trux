"""Record medians for compiled programs on one CPU and optionally compare a baseline."""
import argparse
import json
import os
from pathlib import Path
import statistics
import subprocess
import tempfile
import time

ROOT = Path(__file__).resolve().parents[2]


def measure(work, name, runs):
    exe = work / name
    subprocess.run([ROOT / "bin/trux", "build", "-o", exe, ROOT / f"benchmarks/runtime/{name}.tx"],
                   check=True)
    rss = work / "rss"
    elapsed, peaks = [], []
    for _ in range(runs + 1):
        start = time.perf_counter_ns()
        subprocess.run(["/usr/bin/time", "-f", "%M", "-o", rss, exe],
                       input=f"{work}/fixture.csv\n", stdout=subprocess.DEVNULL, text=True, check=True)
        elapsed.append((time.perf_counter_ns() - start) / 1e6)
        peaks.append(int(rss.read_text()))
    return {"ms": round(statistics.median(elapsed[1:]), 3),
            "peak_kib": statistics.median(peaks[1:])}


def measure_gpu(work, runs):
    source = ROOT / "examples/gpu_matrix_multiply.tx"
    trux = ROOT / "bin/trux"
    subprocess.run([trux, "build", "-o", work / "matrix", source], check=True)
    subprocess.run([trux, "emit-c", "--out-dir", work, source], check=True, stdout=subprocess.DEVNULL)
    subprocess.run([os.getenv("NVCC") or "nvcc", "-O2", "-I", work,
                    ROOT / "benchmarks/runtime/workspace.cu", "-o", work / "worker"], check=True)
    subprocess.run([os.getenv("NVCC") or "nvcc", "-O2", "-I", work,
                    ROOT / "benchmarks/runtime/reuse.cu", "-o", work / "reuse"], check=True)
    samples = {"matrix_ms": [], "warm_launch_ns": [], "finish_both_ns": [], "finish_result_ns": [],
               "buffer_ns": [], "tracking_ns": []}
    for _ in range(runs + 1):
        lines = subprocess.check_output([work / "matrix"], text=True).splitlines()
        cold = next(line for line in lines if line.startswith("gpu seconds "))
        warm = next(line for line in lines if line.startswith("warm nanos per launch "))
        both, result = subprocess.check_output([work / "worker"], text=True).split()
        buffer, tracking = subprocess.check_output([work / "reuse"], text=True).split()
        samples["buffer_ns"].append(int(buffer))
        samples["tracking_ns"].append(int(tracking))
        samples["matrix_ms"].append(round(float(cold.split()[2]) * 1000))
        samples["warm_launch_ns"].append(int(warm.split()[-1]))
        samples["finish_both_ns"].append(int(both))
        samples["finish_result_ns"].append(int(result))
    return {k: statistics.median(values[1:]) for k, values in samples.items()}


PEAK_MEMORY_BOUNDS_KIB = {
    "loop_field": 16384,
    "string_builder": 16384,
    "mut_replace": 16384,
}


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--gpu", action="store_true", help="include CUDA matrix and worker benchmarks")
    parser.add_argument("--runs", type=int, default=7)
    parser.add_argument("--cpu", type=int, default=min(os.sched_getaffinity(0)))
    parser.add_argument("--baseline", type=Path)
    parser.add_argument("--max-regression", type=float, default=0.25)
    parser.add_argument("--check-bounds", action="store_true", help="fail if memory benchmarks exceed peak RSS bounds")
    args = parser.parse_args()
    if args.runs < 1 or args.max_regression < 0:
        parser.error("use a positive run count and nonnegative regression limit")
    os.sched_setaffinity(0, {args.cpu})
    report = {"cpu": args.cpu, "runs": args.runs, "results": {}}
    with tempfile.TemporaryDirectory() as tmp:
        work = Path(tmp)
        (work / "fixture.csv").write_bytes(b"one,two,three,four\n" * 500000)
        for name in ("map_churn", "read_csv", "loop_field", "string_builder", "mut_replace"):
            report["results"][name] = measure(work, name, args.runs)
        if args.gpu:
            report["results"]["gpu"] = measure_gpu(work, args.runs)
    print(json.dumps(report, indent=2))
    if args.check_bounds:
        for name, limit_kib in PEAK_MEMORY_BOUNDS_KIB.items():
            peak = report["results"][name]["peak_kib"]
            if peak > limit_kib:
                raise SystemExit(f"{name} peak_kib {peak} exceeded bound {limit_kib}")
    if args.baseline:
        previous = json.loads(args.baseline.read_text())
        if previous["cpu"] != args.cpu:
            parser.error("baseline uses another CPU number")
        for name, result in report["results"].items():
            if name not in previous["results"]:
                parser.error(f"baseline is missing {name}")
            for metric, value in result.items():
                if metric not in previous["results"][name]:
                    parser.error(f"baseline is missing {name} {metric}")
                old = previous["results"][name][metric]
                if value > old * (1 + args.max_regression):
                    raise SystemExit(f"{name} {metric} regressed from {old} to {value}")


if __name__ == "__main__":
    main()
