---
title: "Benchmarks"
description: "Published challenge results, HTTP throughput, CPU memory use and GPU timings."
icon: "speed"
weight: 450
cards: false
---

## The $12 Server Challenge

A feed API written in Trux passed all 42 checks and sustained **71,000 virtual users for five minutes**
on a server with 1 vCPU and 2 GB of RAM. The challenge organizer measured **6,552 requests per second**
with 0.93% failed requests. [Read the results, inspect the source and rerun the checks](/docs/benchmarks/server-challenge/).

## Local benchmarks

For local programs, start with [CPU and GPU timings](/docs/examples/performance-gpu/). The [runtime benchmarks](#runtime) measure memory use without a GPU.

### Contract proof time

Run `make bench-verify` from the repository root. The benchmark checks all 11 [scorebook contracts](/docs/guide/contracts/) and a separate program with 1,000 clamps plus its entry point. Each workload gets 20 warmups and 200 timed checks with `GOMAXPROCS=1`. Each check starts without saved proofs and must prove the expected number of functions. The median and p95 exclude parsing, type checking, IR construction and native compilation.

### Servers

1. **[HTTP](/docs/benchmarks/http/)**: `wrk` against containerized servers at 1, 2, and 4 vCPUs. Plaintext, JSON, and on-disk SQLite.
2. **[HTTP + GPU](/docs/benchmarks/http-gpu/)**: `POST /predict` with one 8×8 image, `load_digits` row 1728, a handwritten 7. The page links the dataset, the image file, and the trained TXM1 export.

## CPU memory and time {#runtime}

Deleting a map entry used to leave a slot that counted toward the next resize. The runtime now reuses the table
when enough entries have been deleted. For CSV files, most cells now refer to the input bytes directly.
Only fields containing doubled quotes need a separate copy for decoding.

The table compares commit `8c22549` with these changes on a Ryzen 9 5900X running Linux.
Each number is the median of five executions of a compiled program. The times include process startup and exclude compilation.
These short runs show the effect on two specific workloads. Disk caching and timer resolution can affect the results.

| Workload | Elapsed before | Elapsed after | Peak memory before | Peak memory after |
| --- | ---: | ---: | ---: | ---: |
| Two million map insert/delete pairs | 0.11 s | 0.02 s | 47,248 KiB | 1,052 KiB |
| 500,000 CSV rows, four fields each | 0.08 s | 0.02 s | 72,868 KiB | 41,572 KiB |

## Compare changes on one machine

On Linux, install GNU time and run these commands from the repository root. Save the baseline before changing the compiler.

```bash
make -s bench-runtime > before.json
make -s bench-runtime BENCH_FLAGS="--baseline before.json --max-regression 0.25"
```

The script pins the programs to one CPU, discards a warm-up run and reports the median of seven runs.
A time or peak memory increase above 25% fails the second command. Run both versions on the same idle machine.
Repeat a surprising result before attributing it to a change in the compiler.

To include the [CUDA measurements](/docs/examples/performance-gpu/), pass `--gpu` both times.
The [mixed HTTP test](/docs/benchmarks/http/#mixed) runs separately under a memory limit.
