# Verification and known limits

## What Trux checks

- The compiler tracks nested collection fields separately across copies, branches and loops. It rejects stores
  that would give a writable pointer access to a borrowed collection. Taking the address of one field leaves
  its siblings independent. If ownership is unclear, use `clone`.
- Kernel reads and writes check the buffer length, including in optimized builds. Use `trux run --debug file.tx`
  for the first failing source line, index and length. A freed buffer stays invalid through all aliases, even if
  a later allocation gets the same device address. Mounted tensors are read-only.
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
| `make verify` | Go vet, compiler and runtime tests, Go race detector for internal packages, 30 seconds of fuzzing, project tests, AddressSanitizer and UndefinedBehaviorSanitizer on 13 generated C programs |
| `make bench` | CPU checksum, exact matrix and stencil results and CNN results within an absolute tolerance of 0.000001 |
| `make transformer` | CPU and GPU output against the committed reference model |
| `make -s bench-runtime > before.json` | Median time and peak resident memory for map and CSV workloads using GNU time |
| `make -s bench-runtime BENCH_FLAGS="--baseline before.json"` | Fail on a regression over 25% on the same machine. Include `--gpu` in both runs for matrix and worker timings |
| `make soak-http` | Two 60-second loopback tests with large uploads and health checks under a 256 MiB limit. Requires a systemd user session, cgroup v2 and direct socket support |
| `make soak-http SOAK_FLAGS=--gpu` | Eight upload clients, 16 health clients and eight CUDA clients. Each CUDA client alternates inputs and checks the result of an in-place update |

The HTTP harness defaults to 32 clients. To exercise 64 clients with slower uploads and frequent reconnects,
run `make soak-http SOAK_FLAGS="--clients 64 --slow-ms 20 --reconnect-every 5 --gpu"`.
Omit `--gpu` to run without CUDA. Change the upload size with `--upload-kib`.

## Remaining limits

- A bounds check cannot tell whether two threads race on a valid index. Write independent elements or swap
  input and output buffers between launches. Use `gpu.sync()` or copy back before relying on an optimized launch.
- Local GPU buffers now have automatic cleanup. Buffers stored in structs, collections or through pointers
  can live until the outermost host call returns. Reuse them or release them early in long-running loops.
- Ownership checks are conservative for returned collections and indirect stores. A safe program can still
  require a copy when the checker cannot prove who owns the data.
- Bounds checks have a cost. In three alternating runs per build on a GTX 1660, median GPU time changed from
  153 to 150 ms for the matrix, 181 to 184 ms for the stencil and 360 to 388 ms for the CNN. All results matched.
  These small samples include startup and transfers. Repeat on the target GPU before drawing conclusions.
- HTTP stress tests use loopback. Test with the expected connection count, network delays
  and request sizes before choosing production limits. The sanitizer runs cover a sample of generated C programs.

## Resolved issues

### Frame arenas

Status: resolved. `functionNeedsFrame` in `internal/codegen/c/c.go` now skips `trux_frame` for functions that do not allocate into it, so `borrowedMiddle` in `examples/ownership_clone.tx` no longer creates a frame arena. It still returns through the shared `trux_return` label instead of the direct `return` shown below.

Generated C used to create and destroy `trux_frame` for every Trux function. This was safe, but unnecessary for functions that only return borrowed data or scalar expressions and do not allocate into the frame arena.

Example target shape:

```c
rt_slice_int trux_f_14_borrowedMiddle(rt_context* trux_ctx, rt_arena* trux_result_arena, rt_slice_int trux_v_2_xs) {
    (void)trux_ctx;
    (void)trux_result_arena;
    return rt_slice_int_slice(trux_v_2_xs, true, 1, true, 3);
}
```

Tradeoff: this would make generated C smaller and avoid unnecessary arena init/deinit calls, but it requires changing return lowering because the current backend uses a shared `trux_return` cleanup label for all functions.

### GPU calls in host code

`checkCall` rejects coordinate helpers outside a `kernel func` (covered by `examples/errors/gpu_coordinate_on_host.tx`).
