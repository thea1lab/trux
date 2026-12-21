# Verification and known limits

All 69 example and benchmark entry points build with verification enabled. The table lists the proof rules we support and the cases that still need work. The [resolved issues](#resolved-issues) section records specific fixes.

## Contract verification

Every build requires proofs of all loaded functions. See the [guarantee](SPECS.md#function-contracts) and [build inventory](VERIFICATION_STATUS.md).

| Area | What now works | Still open |
| --- | --- | --- |
| Loops and recursion | Trux infers bounds for simple counter loops, checks invariants over several locals and verifies mutual recursion when every call decreases one nonnegative integer. | More general loop bodies, multiple measures and termination beyond these rules |
| Cyclic ownership | A clone preserves cycles, shared edges and owned scalar collections. A top-level conditional can update scalar fields through aliases. | Branches that change the graph topology, arbitrary nested writes and shared mutable collections |
| External effects | The verifier models directory errors, independent path queries, partial sends and the byte count of a successful TCP write. | The peer may never receive a write. External state and service availability need independent guarantees. |
| Tensor inference | A pointwise float expression can compose with views, ReLU, scaling, transpose, addition and matrix products. The checker propagates each write to aliases. | Other operators, data-dependent access patterns and workloads beyond the proof budget |
| Certificates | The checker supports a bounded second argument, assignments and loops. `check-proof --exhaustive` requires complete native input coverage at two optimization levels. | Larger signatures, general memory and I/O semantics, and a proof of backend and runtime equivalence |

## What Trux checks

- The compiler tracks nested collection fields separately across copies, branches and loops. It rejects stores
  that would give a writable pointer access to a borrowed collection. Taking the address of one field leaves
  its siblings independent. If ownership is unclear, use `clone`.
- The [GPU safety checks](GPU.md#bounds-checks-compiler-proofs-and-runtime-race-detection) recognize affine
  indices and disjoint row loops, including both transformer softmax kernels. The host checks row capacity and
  aliasing before it skips race tracking and repeated row bounds checks. Unknown patterns and failed guards
  keep runtime tracking and per-access bounds checks. Debug builds check each access.
- A freed buffer stays invalid through all aliases, even if a later allocation gets the same device address. Mounted
  tensors are read-only.
- HTTP workers keep in-place GPU results. They can skip downloading a fully uploaded input when no kernel
  argument can write it. After `gpu.finish`, read the result with `gpu.ready` in the continuation. The workspace
  must belong to the completed request.
- The formatter checks valid source by parsing its output. The fuzz test also compares token contents and checks
  that formatting a second time produces identical text.

## Repeat the checks

Run these targets from the repository root. Use Linux with Go, a C compiler, liburing and the native dependencies
listed in the README. The CUDA tests need a working NVIDIA GPU and `nvcc`.

| Command | Coverage |
| --- | --- |
| `make bench-verify` | Cold proof times for all 11 scorebook functions and a separate program with 1,000 clamps after IR construction |
| `make verify` | Core proofs, full example and benchmark build inventory, Go vet, compiler and runtime tests, Go race detector for internal packages, 30 seconds of fuzzing, project tests, AddressSanitizer and UndefinedBehaviorSanitizer on generated C programs |
| `make sanitize-gpu` | Compute Sanitizer memory, leak and initialization checks for all eight GPU examples, plus race and synchronization checks for the tiled kernel |
| `make soak-http SOAK_FLAGS="--docker-client --gpu"` | A Python client container connects over a temporary Docker bridge to the host's two HTTP workers. Both socket modes use the same server memory limit. |
| `make bench` | Integer checksum and exact element-by-element comparisons for the matrix, stencil and CNN |
| `make transformer` | CPU and GPU output against the committed reference model |
| `make -s bench-runtime > before.json` | Median elapsed time and peak resident memory for maps, CSV, loop allocations, string building and collection replacement |
| `make -s bench-runtime BENCH_FLAGS="--baseline before.json"` | Fail on a regression over 25% on the same machine. Include `--gpu` in both runs for matrix and worker timings |
| `make soak-http` | Two 60-second loopback tests with large uploads and health checks under a 256 MiB limit. Requires a systemd user session, cgroup v2 and direct socket support |
| `make soak-http SOAK_FLAGS=--gpu` | Eight upload clients, 16 health clients and eight CUDA clients. Each CUDA client alternates inputs and checks the result of an in-place update |

The HTTP harness defaults to 32 clients. To exercise 64 clients with slower uploads and frequent reconnects,
run `make soak-http SOAK_FLAGS="--clients 64 --slow-ms 20 --reconnect-every 5 --gpu"`.
Omit `--gpu` to run without CUDA. Change the upload size with `--upload-kib`. Use `--read-delay-ms` to delay
reading echo responses. The Docker option chooses its bridge address automatically. To run clients on
another machine, set `--host` to a reachable IPv4 address on the server and `--client-ssh` to an authorized
SSH destination with Python 3. See the [HTTP benchmark guide](https://trux.thea1lab.com/docs/benchmarks/http/).

## Remaining limits

- The compiler still needs runtime checks for data-dependent indices and row loops it cannot prove disjoint.
  Use `gpu.sync()` or copy back to observe any delayed errors. Time the full operation on the target GPU.
- The compiler can release local GPU aggregates after each iteration of a straight-line loop. When a handle
  might escape, the runtime keeps it until the nearest enclosing scope that cannot pass it on. Long-running
  loops that publish buffers should reuse them or release them after their last use.
- The compiler recognizes full views including `out[0:len(out)]`. A constant view such as
  `make([]int, 100)[10:13]` needs only three zeroed elements. Existing aliases, indirect stores and
  dynamic bounds can still require copies or runtime checks.
- Docker tests cross a network namespace on one machine. Production sizing still needs measurements
  on the intended network with representative requests and connection counts.
- Host sanitizers cover 48 generated programs. CUDA checks cover the eight `gpu_*.tx` examples.
  Neither run covers arbitrary programs or inputs.

## Resolved issues

### Verification regressions

- A loop that can fit the work budget keeps exact counter values. This preserves assertions that depend on the relationship between two expressions, such as `i * (128 - i) <= 4096` for `0 <= i < 128`.
- A local declaration in an inductive loop can shadow an unrelated outer variable. Assigning to the inner variable leaves the outer value unchanged.
- The verifier rejects a loop proof that would reuse the original length of a directory listing after a `pop`. A single entry cannot justify two removals.
- Repeated calls through the same callback no longer add duplicate edges to the call graph. The verifier checks known callback targets before reporting recursion.
- A symbolic index into a scalar collection on a heap record now uses that record's storage. The verifier still requires proof that the index is in bounds.

### GPU and memory regressions

- Scaling a sparse 100,000-element buffer no longer exhausts the default proof budget. Scaling and ReLU preserve implicit zeros. A download overwrites stale host values even where the device stores an implicit zero.
- The compiler checks each supported row loop body once, even when it contains several accesses. It uses the optimized path only when the launch guards pass.
- A loop that only copies a record containing a GPU handle no longer creates an extra cleanup scope on every iteration.
- Returning a full slice view can avoid a copy. A constant slice of a fresh numeric allocation can omit the unused elements.

### HTTP and sanitizer coverage

The HTTP test can run clients in a separate Docker network namespace with slow uploads, delayed reads and reconnects. Both socket modes passed with 32 clients under the 256 MiB server limit. The host and CUDA sanitizer targets now cover the programs listed in the [build inventory](VERIFICATION_STATUS.md).

### Frame arenas

The [memory planner](https://github.com/thea1lab/trux/blob/main/internal/ir/memory.go) skips the frame arena for functions that do not need it.
For example, `borrowedMiddle` in [ownership_clone.tx](https://github.com/thea1lab/trux/blob/main/examples/ownership_clone.tx) returns a borrowed
slice through the shared cleanup label without initializing or destroying a frame arena.

### GPU calls in host code

`checkCall` rejects coordinate helpers outside a `kernel func` (covered by `examples/errors/gpu_coordinate_on_host.tx`).
