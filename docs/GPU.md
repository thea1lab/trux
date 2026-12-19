# GPU Programming

Trux has an initial CUDA-backed GPU path. It is intentionally small: device memory is explicit, kernels are written in Trux source, and the compiler uses `nvcc` for programs that declare kernels or call [library reductions](SPECS.md#gpu-reductions).

## What the compiler verifies

Every kernel must have a supported [operation contract](SPECS.md#function-contracts). The compiler checks the implementation and validates the dimensions, initialization and arithmetic at each launch. The snippets below illustrate backend syntax. The [build inventory](VERIFICATION_STATUS.md) lists complete programs with their proof limits.

## Requirements

GPU programs require:

- an NVIDIA CUDA-capable GPU and driver
- `nvcc` on `PATH`, or `NVCC=/path/to/nvcc`

Non-GPU programs still compile with `cc` or `$CC`.

## Device Buffers

GPU memory is represented with `gpu.Buffer[T]`, where `T` is `int`, `int32`, `uint8`, `uint32`, `float` or `float32`.

```trux
import "gpu"

let n int = 1024
let host []int = make([]int, n)
let device gpu.Buffer[int] = gpu.from(host)

gpu.to(device, host)
gpu.free(device)
```

`gpu.from` allocates a device buffer and copies the host slice in. `gpu.to` copies it back. `gpu.alloc`, `gpu.copyToDevice`, and `gpu.copyToHost` remain for a buffer that should start empty, or for a copy that is separate from allocation. Use [buffer views](SPECS.md#buffer-views) to copy a subrange, or to pass two disjoint ranges of one allocation to a kernel. Ranges that overlap share tracking entries at the same allocation offsets. Device buffers are not host slices. Host code cannot index a `gpu.Buffer`.

Trux releases local buffers from `gpu.alloc` and `gpu.from` when the function returns, including early returns.
A loop releases its local buffers at the end of each iteration, including `break` and `continue`.
Returning a buffer directly or in a tuple transfers a new allocation to the caller. Passing a buffer to a
function leaves its ownership with the caller.

Assigning a buffer shares the allocation. The runtime conservatively keeps buffers assigned in loops until
the function returns. A buffer stored in a struct, collection or through a pointer can live until the outermost
host call returns. In a long-running loop, reuse these buffers or call `gpu.free` after their last use.

`gpu.free` invalidates the allocation immediately and cancels automatic cleanup for that handle. Subsequent launches,
copies or frees through any alias fail. Mounted tensors are read-only. The runtime owns them and worker workspaces.

### Reusing device memory

Outside HTTP workers, each host thread keeps two small pools for the duration
of the outermost call. One stores released data buffers and the other stores
race tracking buffers. Each pool holds at most 16 blocks and 16 MiB. A block
must match both the requested byte count and the CUDA stream that last used
it. Stream order protects earlier work that may still be running.

Every allocation gets a fresh ID, even if CUDA storage comes from the pool.
A stale handle fails its ID check before use. Tracking words are cleared
on every launch. Data from `gpu.alloc` still needs initialization before
reading. The runtime releases both pools on return and can drop cached
blocks before retrying a failed allocation.

### Bounds checks, compiler proofs, and runtime race detection

Trux uses three separate layers to check GPU buffer accesses:

1. **Bounds checks (always on).** Every kernel read and write checks the index against the buffer length, including in
   optimized builds. Optimized kernels trap on a bad index; `trux run --debug file.tx` synchronizes each launch and
   prints the failing source line, index, and length.
2. **Compiler independence proofs and launch guards (fast path).** For `gpu.launch1d` and `gpu.launch2d`, the compiler
   checks whether every access to each writable buffer uses the same injective affine index in the injected thread
   coordinates (such as `dst[i]`, `dst[i + base]`, `dst[i * stride]`, `dst[batch * size + i]`, `dst[row * width + col]`,
   or `dst[col * height + row]`). When the proof succeeds, the launch checks the required runtime conditions before
   choosing the untracked fast path: non-zero 1D strides, overflow-safe 2D stride separation (`rt_gpu_2d_independent`),
   and disjoint byte ranges between each writable buffer and every other buffer argument (read-only inputs may still
   alias one another).
3. **Runtime race detection (fallback).** Whenever a kernel uses raw `gpu.launch`, accesses a writable buffer through
   different or non-affine indices (such as loops over a row or data-dependent subscripts), or fails a runtime stride or
   alias guard at launch time, the host allocates one 64-bit tracking word per element of the backing allocation (`rt_gpu_watch`) and the
   kernel records accesses atomically to trap conflicting writes or read/write races.

[Atomic updates](SPECS.md#atomic-updates) always use access tracking.
A dedicated marker on each affected element permits concurrent atomic
updates and rejects any ordinary access to the same element in that launch.

Multi-step kernels should keep the device buffers and launch again, instead of copying on every step.

## Kernels

Kernels are declared with `kernel func` and do not return values. For `gpu.launch1d`, the first parameter is the element index. For `gpu.launch2d`, the first parameter is the row and the second is the column. Threads outside the launch extents skip the body unless the kernel uses [block barriers](SPECS.md#shared-memory-and-block-barriers). With barriers, all lanes participate and the kernel guards its global accesses.

```trux
kernel func fill(i int, out gpu.Buffer[int]) {
  out[i] = 42
}

kernel func paint(row int, col int, out gpu.Buffer[int], width int) {
  out[row * width + col] = row + col
}
```

Kernel code is restricted. It supports scalar locals, arithmetic, comparisons, `if`, `for`, GPU buffer indexing, and GPU coordinate helpers. It does not support strings, lists, host slices, allocation, `print`, IO, time calls, or calls to host functions. The kernel builtins `exp(x)` and `sqrt(x)` preserve the input precision (`float` or `float32`).

A [device function](SPECS.md#device-functions) runs in the calling GPU thread. It takes scalar arguments and returns one scalar, so the kernel keeps all buffer reads and writes visible to the access checker. The compiler emits CUDA `__device__` functions and rejects recursive calls. The verifier currently recognizes a helper that multiplies the current lane by a literal in a `scales` kernel.

## Launching

```trux
let device gpu.Buffer[int] = gpu.from(host)
gpu.launch1d(fill, n, device)
gpu.launch2d(paint, width, height, device, width)
gpu.to(device, host)
gpu.free(device)
```

A 1D launch uses 256-thread blocks. A 2D launch uses 16 by 16 blocks. `gpu.launch` is still available when the grid and block need to be chosen by hand:

```trux
kernel func fillAt(out gpu.Buffer[int], n int) {
  let i int = gpu.globalX()
  if i < n {
    out[i] = 42
  }
}

gpu.launch(fillAt, gridX, 1, 1, 256, 1, 1, out, n)
gpu.sync()
```

That form does not inject coordinates. The kernel reads them itself.

Coordinate helpers inside kernels:

```trux
gpu.globalX()
gpu.globalY()
gpu.globalZ()
gpu.threadX()
gpu.threadY()
gpu.threadZ()
gpu.blockX()
gpu.blockY()
gpu.blockZ()
gpu.blockDimX()
gpu.blockDimY()
gpu.blockDimZ()
```

`gpu.to` and `gpu.copyToHost` wait until the copied data is back on the host. `gpu.sync()` is available when source code needs an explicit synchronization point, such as timing a kernel.

Integer arithmetic inside a kernel uses the same overflow and division checks as host code. On device, a failing check traps the kernel. That trap does not print a Trux runtime error message.

## Timing a kernel

The [streams example](https://github.com/thea1lab/trux/blob/main/examples/gpu_streams.tx) uploads keys, overwrites the source on the host, then checks the histogram. The GPU sees the values at upload time. The two timing events surround the launch on the compute stream. First launches can include CUDA setup, so warm up before comparing timings. See [streams and events](SPECS.md#streams-and-events) for ordering and lifetime rules.

## Models

`gpu.tryMount(path, layout)` reads a TXM1 file, described in [TXM.md](TXM.md). Use `if !gpu.tryMount("model.txm", "w float 2 64") { return 1 }` as the first statement of `main` for a model with a 2×64 weight matrix. Only a validated model is uploaded. Later requests use `gpu.floats`, `gpu.ints`, `gpu.dim`, `gpu.scalar`, `gpu.hostFloats`, and `gpu.hostInts`. Those lookups do not call CUDA and do not take a lock. A second `gpu.tryMount` fails.

`gpu.workspaceFloat(name, n)` and `gpu.workspaceInt(name, n)` allocate a device buffer and a pinned host mirror for each worker. Call them before `http.listen`. `gpu.borrowFloat` and `gpu.borrowInt` return the buffer for the worker that is running the handler. `gpu.free` fails if the pointer is a mounted tensor or a workspace.

`gpu.copyToDevice` into a workspace on an HTTP worker copies into the pinned mirror and then queues the device copy on that worker's stream. A second upload to the same workspace waits before reusing its pinned mirror. `gpu.to` outside that path still waits.

`gpu.finish(request, continuation)` is for an HTTP handler. The continuation is `func(request int) int`. The runtime queues copies of borrowed float workspaces back to their pinned mirrors. It skips a copy when a full upload supplied the mirror and the kernels only read that input. Any possible write through an alias keeps the copy. The worker returns to its `io_uring` loop. Other sockets on that worker still accept and receive. The continuation runs after the kernel finishes. `gpu.ready(name)` is the pinned `[]float` to read there. Only read a workspace that this request borrowed. After calling `gpu.finish`, return from the handler. The worker keeps the workspaces for the continuation until it sends the HTTP response and returns. One GPU request is in flight on each worker. Request batching is not done.

If the kernel fails, the ring does not wait forever. A timeout queries the stream and the request gets a 500.

`examples/projects/digits_server` mounts a digits SVM and serves one image per request on this path. `benchmarks/digits` times that request path. `make bench-digits` needs Linux, liburing, and CUDA. It is not part of `make bench`.

## Example

`examples/gpu_matrix_multiply.tx` compares CPU matrix multiplication with `gpu.launch2d` and times ten more launches on the same buffers. `examples/performance_stencil.tx` repeats a Jacobi step on two device buffers. Both print CPU and GPU checksums, a mismatch count, and elapsed time from the `time` package.
