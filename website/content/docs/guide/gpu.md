---
title: "GPU programming"
description: "Kernels, device buffers, launches, coordinate helpers, and gpu.sync."
icon: "developer_board"
weight: 1100
---

Trux can run code on NVIDIA GPUs through CUDA. You write the GPU code, a **kernel**, in Trux; the compiler emits it as a
CUDA `__global__` function and builds the program with `nvcc`.

## Requirements {#requirements}

GPU programs need an NVIDIA CUDA-capable GPU and driver, and the CUDA toolkit's `nvcc` on your `PATH` (or
`NVCC=/path/to/nvcc`). When a program declares a `kernel func` or calls a GPU library operation, the whole program is compiled with `nvcc` instead
of `cc`. Without `nvcc` the build stops with:

```text
nvcc failed: exec: "nvcc": executable file not found in $PATH
```

To check your setup, run `./bin/trux run examples/gpu_matrix_multiply.tx` from the repository root.
The program compares 250,000 output cells. Check for `mismatches 0` before comparing [timings](/docs/examples/performance-gpu/).

## Kernel proofs

Every kernel needs an operation contract and every launch must establish its assumptions. [Supported operations](/docs/guide/contracts/#what-the-proof-covers) include matrix multiplication, Jacobi steps, image rotation, convolution, pointwise scaling, RBF scores, dense layers and causal attention. The lower-level runtime checks described below provide additional diagnostics. Snippets that illustrate other kernels describe syntax only.

A successful proof can still leave runtime checks in the kernel. For a gather, the verifier can prove that
every uploaded key is valid while the GPU still checks each indirect read. For [sparse tensors](/docs/stdlib/tensor/#sparse-inputs),
the verifier can skip implicit zeros in zero-preserving operations. A large gather can still use up the proof budget
because the checker visits each output lane.

## The shape of a GPU program

Every GPU program follows the same four steps:

```trux
package main

import "gpu"

kernel func fill(i int, out gpu.Buffer[int]) {
  out[i] = i * 2
}

func main() int {
  let n int = 8
  let host []int = make([]int, n)

  let device gpu.Buffer[int] = gpu.alloc(n)     // 1. allocate space for the output
  gpu.launch1d(fill, n, device)                 // 2. run fill for i = 0 .. n-1
  gpu.to(device, host)                          // 3. copy device -> host (waits for the GPU)
  gpu.free(device)                              // 4. free the device memory

  print(host[0], " ", host[7])
  return 0
}
```

This prints `0 14`. The kernel writes every element, so we can skip the initial upload.
Use `gpu.from(host)` when the kernel needs input from the CPU.

## Copying part of a buffer

Use `gpu.view(data, start, end)` to select a range without moving data.
The first index is included and the last is excluded. Each view starts
counting at zero. In this example the four keys and the two counters
share an allocation. Only three keys need an update, so the upload uses
a three-element host slice. The download copies just the two counters.

{{< include "examples/gpu_views.tx" "trux" >}}

Free the original buffer once. Every view expires with it.

## Gathering selected values

Use `gather(data, keys, out)` to look up a float for each integer key. Keys start at zero in the source view. The example reads positions 2, 0 and 2 and prints `gather 25 12 25`. Repeated keys are safe because each lane writes a distinct output. The launch must cover the keys and the output exactly. The output cannot overlap either input.

{{< include "examples/gpu_gather.tx" "trux" >}}

## Reducing a buffer

You can get a sum, a maximum or its index without copying the entire buffer
back to the CPU. This example prints `81 42 1`. The maximum appears at
indices 1 and 256, so `gpu.argmax` returns 1. Changing the host slice after
`gpu.from` leaves the device copy unchanged.

{{< include "examples/gpu_reductions.tx" "trux" >}}

Each reduction waits for its result. The sum of an empty buffer is zero.
Both maximum operations require at least one element. See the
[reduction rules](/docs/design-notes/specs/#gpu-reductions) for rounding
order, integer overflow and NaNs.

## Kernels {#kernels}

**What it is.** A `kernel func` is a function that runs on the GPU, once per thread, in parallel.

**Why.** Data-parallel work, such as one output cell per thread in a matrix multiply, runs on thousands of GPU threads at
once.

**How to use it.**

{{< include "examples/gpu_matrix_multiply.tx:15:25" "trux" >}}

- No return type and no `return` with a value; a kernel's results are what it writes into buffers.
- Parameters may be `int`, `float`, `bool`, or `gpu.Buffer[...]`, and cannot be `mut`.
- Inside a kernel you can use `int`, `float`, and `bool` locals, arithmetic, comparisons, `&&`, `||`, `!`, `if`, `for`,
  `break`, `continue`, buffer indexing and element assignment, and the [coordinate helpers](#coordinate-helpers).
- Kernels **cannot** use strings, ordinary arrays, slices, lists, `make`, `print`, `assert`, `io`, `time`, or call host functions. The builtins `exp` and `sqrt` accept `float` and `float32`.

### Reusing a calculation in a kernel

Use `device func` for a calculation that runs in the calling GPU thread.
In this example, `halfValues` reads and writes the buffer and `halve` works
on one value. The last element is in a partial block. The program prints `2`.

{{< include "examples/gpu_device.tx" "trux" >}}

A device function takes numeric, boolean or enum values and returns one
value. It can call other device functions. Recursion and calls from host
code are compile errors. Each helper needs a proven contract. The kernel
verifier currently recognizes a direct multiplication by a constant in a
single-argument helper for `scales`. More complex calculations may fail
the kernel proof even when the helper's own contract passes.

### Sharing a tile across threads

`gpu.launch2d` runs blocks of 16 by 16 threads. The example below multiplies
two 35 by 35 matrices. The last block in each direction has only three
valid output rows or columns. Even a thread with no output can load an
input its neighbors need.

{{< include "examples/gpu_tiled.tx:5:36" "trux" >}}

Each thread fills its own slot in both shared arrays. The first barrier
lets every thread read the complete tile. The second keeps faster threads
from overwriting it while others are still reading. Put the bounds checks
around global memory accesses so all threads reach both barriers.

Run `trux run examples/gpu_tiled.tx` to compare all 1,225 cells with the CPU.

### Common kernel mistakes

**Common mistakes.** Declaring a return type; the parser expects the body:

{{< include "examples/errors/gpu_kernel_return.tx" "trux" >}}

{{< include "website/outputs/errors/gpu_kernel_return.txt" "text" >}}

Returning a value:

{{< include "website/outputs/errors/gpu_kernel_return_value.txt" "text" >}}

Calling a host function such as `print` fails inside a kernel.

{{< include "examples/errors/gpu_kernel_call.tx" "trux" >}}

{{< include "website/outputs/errors/gpu_kernel_call.txt" "text" >}}

{{< include "website/outputs/errors/gpu_kernel_print.txt" "text" >}}

Write the computation inline. A local of an unsupported type:

{{< include "website/outputs/errors/gpu_kernel_string.txt" "text" >}}

**Indexing out of range.** Trux checks device indices at each access or validates the entire span of a proven row loop at launch. Debug builds check each access. A launch can have the right number of
threads and still compute a bad index. For example, `dst[i * 2]` at `i = 2` needs at least five elements.

Run `./bin/trux run --debug oob.tx` to find the failing line. For a three-element buffer, the error looks like this.

```text
trux runtime error: GPU index 4 out of bounds for length 3 at oob.tx:4
```

Debug mode waits after each launch. Optimized builds trap on the device and can report the error later at
`gpu.sync()` or a copy back. See [Kernel errors](#kernel-errors).

Give each thread its own output element, or use atomics for shared updates.
Trux checks for conflicting accesses even when two buffer arguments start
at different offsets in the same allocation.

### When Trux can skip per-access checks

For a row loop such as `dst[i * width + j]`, Trux checks that each thread stays in its own row.
It also recognizes reflected columns such as `width - 1 - j` and the two transformer softmax loops.
The host checks row capacity and overlap between writable ranges and the other buffers before taking the optimized path.
If the compiler cannot establish disjoint rows or a launch guard fails, the runtime keeps bounds checks and race tracking.
[GPU design](/docs/design-notes/gpu/#bounds-checks-compiler-proofs-and-runtime-race-detection) describes the guards.

**Related:** [Launches](#launches), [Checked integer arithmetic](/docs/guide/operators/#checked-integer-arithmetic).

## Device buffers {#device-buffers}

**What it is.** `gpu.Buffer[int]` and `gpu.Buffer[float]` are handles to GPU memory, created from a host slice or empty.

**Why.** Kernels can only read and write device memory, so data has to be copied there and back.

**How to use it.**

```trux
let a gpu.Buffer[float] = gpu.from(hostValues)   // len(hostValues) elements, copied from the host
let out gpu.Buffer[float] = gpu.alloc(total)     // total elements, contents unspecified
// Launch a kernel here to write out before copying it.
gpu.to(out, hostResult)                          // copy back into a []float
gpu.free(a)
gpu.free(out)
```

- Host slices must match the buffer's numeric element type. Pass an array as `xs[:]`.
- `gpu.alloc` must be the value of a `let` with an explicit `gpu.Buffer[...]` type.
- Host code cannot index a buffer or take its `len`.
- Use `gpu.free` to release memory early. Assigning a buffer to another variable shares the allocation.
  After `gpu.free`, copies, launches and a second free through either variable fail with `GPU buffer already freed`.
- Mounted tensors are read-only. The runtime owns them and borrowed workspaces.
- For multi-step algorithms, keep data on the device and swap buffer variables between launches, as
  `examples/performance_stencil.tx` does:

```trux
for let step int = 0; step < steps; step = step + 1 {
  gpu.launch2d(jacobiKernel, width, height, dCurrent, dNext, width, height)
  let swap gpu.Buffer[int] = dCurrent
  dCurrent = dNext
  dNext = swap
}
```

**Common mistakes.** Using `gpu.alloc` anywhere but a typed `let`:

{{< include "examples/errors/gpu_alloc_untyped.tx" "trux" >}}

{{< include "website/outputs/errors/gpu_alloc_untyped.txt" "text" >}}

Reading a buffer on the host; copy it back with `gpu.to` first:

{{< include "examples/errors/gpu_buffer_host_index.tx" "trux" >}}

{{< include "website/outputs/errors/gpu_buffer_host_index.txt" "text" >}}

Mixing element types:

{{< include "website/outputs/errors/gpu_element_type.txt" "text" >}}

**Using buffers without GPU work.** Trux checks the whole program, including imported files, for a `kernel func` or a GPU library operation.

{{< include "examples/errors/gpu_buffers_without_kernel.tx" "trux" >}}

{{< include "website/outputs/errors/gpu_buffers_without_kernel.txt" "text" >}}

Add a kernel, use a library operation such as a reduction, or keep the data on the host.

**Copying into a slice that is larger than the buffer (not executed).** `gpu.to`, `gpu.copyToHost`, and
`gpu.copyToDevice` check the sizes before copying:

{{< include "website/outputs/generated/rt_gpu_copy_to_host.h" "cpp" >}}

A slice longer than the buffer stops the program with
`trux runtime error: gpu copyToHost host slice is larger than device buffer`. A shorter slice copies only its own
length.

**Buffer lifetime.** Trux releases local buffers on return, including early returns. Loop-local buffers are
released after each iteration, including `break` and `continue`. Returning a new buffer directly or in a tuple
passes ownership to the caller.

An aggregate such as a struct can keep its buffers alive. Trux checks for handles in nested fields, collections
and pointers. If the loop keeps the aggregate local, Trux can release its buffers after each iteration.
For a conditional, both arms must keep the handles local. If a handle might escape, the nearest enclosing call
that cannot pass it on retains the buffer. Reuse buffers in long loops or call `gpu.free` after their last use.
Freeing the allocation invalidates every view, even if a later allocation reuses the same device address.

**When you don't need it.** Host-only programs never need buffers. Inside a multi-step GPU algorithm, don't copy back
after every step; copy once at the end.

**Related:** [`gpu` reference](/docs/stdlib/gpu/), [Memory and ownership](/docs/guide/memory/).

## Launches {#launches}

**What it is.** A launch runs a kernel on a grid of GPU threads. Trux has three forms:

| Call | Threads | Coordinates |
| --- | --- | --- |
| `gpu.launch1d(kernel, n, args...)` | `n`, in blocks of 256 | first parameter receives `0` .. `n-1`; threads past `n` do nothing |
| `gpu.launch2d(kernel, width, height, args...)` | `width` x `height`, in 16 x 16 blocks | first two parameters receive **row** (`0` .. `height-1`) and **col** (`0` .. `width-1`); threads outside skip kernels without barriers |
| `gpu.launch(kernel, gridX, gridY, gridZ, blockX, blockY, blockZ, args...)` | exactly the grid and block you give | choose which threads do work using the [coordinate helpers](#coordinate-helpers) |

Use positive launch dimensions. Skip the launch for empty input. Trux rejects dimensions that overflow
CUDA's 32-bit grid or block fields. CUDA also checks the hardware limits for your device.

**Why.** `launch1d` and `launch2d` cover the common cases without grid arithmetic. `launch` is there when you need to
choose the block size yourself.

**How to use it.** Pass the kernel's name, the extents, and then the kernel's remaining arguments:

{{< include "examples/gpu_matrix_multiply.tx:97:107" "trux" >}}

The generated host code computes the grid from `n` and checks the launch:

{{< include "website/outputs/generated/matmul_launch.cu" "cpp" >}}

With `gpu.launch`, guard extra threads yourself. Trux still checks every buffer index.

```trux
kernel func fillAt(out gpu.Buffer[int], n int) {
  let i int = gpu.globalX()
  if i < n {
    out[i] = 42
  }
}

// ...
gpu.launch(fillAt, gridX, 1, 1, 256, 1, 1, out, n)
```

**Common mistakes.** A `launch1d` kernel whose first parameter is not the `int` index:

{{< include "examples/errors/gpu_launch1d_coordinate.tx" "trux" >}}

{{< include "website/outputs/errors/gpu_launch1d_coordinate.txt" "text" >}}

Passing the wrong number of kernel arguments:

{{< include "website/outputs/errors/gpu_launch_arguments.txt" "text" >}}

Launching one kernel with two different shapes:

{{< include "examples/errors/gpu_launch_two_shapes.tx" "trux" >}}

{{< include "website/outputs/errors/gpu_launch_two_shapes.txt" "text" >}}

Write a second kernel for the other shape.

**When you don't need it.** Prefer `launch1d` or `launch2d`; use `launch` only when the block size matters to you.

**Related:** [Kernels](#kernels), [`gpu.sync`](#gpu-sync).

## Coordinate helpers {#coordinate-helpers}

**What it is.** `gpu.globalX()`, `gpu.threadX()`, `gpu.blockX()`, `gpu.blockDimX()`, and their `Y` and `Z` forms return
the current thread's position as `int`. They map to CUDA's `blockIdx`, `blockDim`, and `threadIdx`.

**Why.** Kernels started with `gpu.launch` get no injected coordinates, so they read their position with these helpers.

**How to use it.** Call them inside a kernel, as `fillAt` does above. The full list is in the
[`gpu` reference](/docs/stdlib/gpu/#coordinate-helpers).

Trux rejects coordinate helpers in host code, even when the same file also declares a kernel.

{{< include "examples/errors/gpu_coordinate_on_host.tx" "trux" >}}

{{< include "website/outputs/errors/gpu_coordinate_on_host.txt" "text" >}}

**When you don't need it.** In `launch1d` and `launch2d` kernels, use the injected `i` or `row` and `col` parameters
instead.

## Timing a kernel with events

An event marks a point in a stream. Record one before the launch and
another after it. `gpu.elapsedMicros` waits for the second event and
reports whole microseconds between the two. A short kernel can take
less than one microsecond, so zero is a valid result.

{{< include "examples/gpu_streams.tx" "trux" >}}

The host can change `host[0]` as soon as `gpu.from` returns. The upload
keeps its own copy. `gpu.wait` queues a dependency without blocking the
host. Trux also orders operations on the same allocation automatically,
even through different views. Use separate allocations for work that
can run concurrently. See the [stream rules](/docs/design-notes/specs/#streams-and-events).

## `gpu.sync` {#gpu-sync}

`gpu.sync()` pauses the host until the current HTTP worker's CUDA stream finishes. Outside a worker, it waits for the device.
Threads within a kernel cannot use it as a barrier.

{{< include "website/outputs/generated/rt_gpu_sync.h" "cpp" >}}

**Why.** A launch only queues the kernel and returns at once; the host keeps running while the GPU works. `gpu.sync` is
how the host waits for that work without copying anything.

**How to use it.** The typical use is timing. In `examples/gpu_matrix_multiply.tx`, the sync sits between the launch and
the copy back so the timing includes the kernel:

{{< include "website/outputs/generated/matmul_sync.cu" "cpp" >}}

**Common mistakes.** Calling it inside a kernel:

{{< include "examples/errors/gpu_sync_in_kernel.tx" "trux" >}}

{{< include "website/outputs/errors/gpu_sync_in_kernel.txt" "text" >}}

**Expecting it to synchronize threads (not executed).** Trux has no in-kernel barrier (`__syncthreads`), no shared
memory, and no atomics. Threads of one launch run in no particular order, so a kernel that reads an element another thread
writes in the same launch is a data race. For example, updating a grid in place:

```trux
kernel func smoothInPlace(i int, grid gpu.Buffer[int], n int) {
  if i > 0 && i < n - 1 {
    grid[i] = (grid[i - 1] + grid[i] + grid[i + 1]) / 3   // neighbours may already be updated
  }
}
```

This compiles, but each thread may see its neighbours before or after they were updated, so results can change from run
to run. Several threads adding into one element, such as `out[0] = out[0] + values[i]`, lose updates the same way. Write
into a second buffer and swap them between launches, as `performance_stencil.tx` does. `gpu.sync` does not help here,
because the race is inside a single launch.

**Timing without it (not executed).** Without the sync, a timer read right after `gpu.launch2d` measures only how long
it took to queue the kernel, not to run it.

You can skip `gpu.sync()` before `gpu.to` or `gpu.copyToHost`. Both wait for the copy to finish.
Launches on the same stream also run in order, so the next kernel can read the previous result directly.

**Related:** [Kernel errors](#kernel-errors), [`time`](/docs/stdlib/time/).

## Kernel errors {#kernel-errors}

**What it is.** How failures on the GPU reach your program.

**Why it matters.** Device code cannot print, so errors look different from host runtime errors.

**How it works.**

- Integer overflow and division by zero are still checked in kernels; a failed check executes a `trap` instruction
  instead of printing a message.
- A failed CUDA call stops the program with `trux runtime error: CUDA <operation> failed: <CUDA error text>`. The launch
  is checked right away (`cudaGetLastError`), which catches bad launch configurations.
- In an optimized build, a device trap can surface at the **next** call that waits
  for the GPU: `gpu.sync` (`CUDA sync failed: …`) or a copy back (`CUDA copyToHost failed: …`). Put a `gpu.sync` right
  after a launch to find out which kernel failed.

## Models {#models}

**What it is.** A way to load a numeric model once, keep it on the device, and answer HTTP requests without blocking the worker on the GPU.

**Why it matters.** Copying weights on every request costs more than the arithmetic for a small model. The weights should move to the GPU at startup. Each request only copies its own input.

**How it works.** `gpu.tryMount` reads a TXM1 file. Use the first statement of `main` to reject a missing or incompatible file, as in `if !gpu.tryMount("model.txm", "w float 2 64") { return 1 }`. The [TXM guide](/docs/design-notes/txm/#checked-model-layouts) describes dimensions, value ranges and alternatives. The file is a list of named tensors, `int` or `float`, rank 1 to 4. The reader does not know what the names mean. The program does. `gpu.floats` and `gpu.ints` return the device memory. `gpu.dim` and `gpu.scalar` read the shape and a one-element float. `gpu.hostFloats` and `gpu.hostInts` are the host copy that stayed behind after the upload.

`gpu.workspaceFloat` and `gpu.workspaceInt` allocate a buffer for each worker, once, before `http.listen`. `gpu.borrowFloat` and `gpu.borrowInt` return that worker's buffer. A later request reuses it. `gpu.free` on a mounted tensor or a workspace fails.

`gpu.finish` copies borrowed float results back to their host mirrors. It skips the copy for a fully uploaded input
when every kernel uses it read-only. A write through any alias keeps the copy, so in-place results reach `gpu.ready`.
Read the completed request's workspace in its continuation. A different request cannot claim that result.

A request handler copies the input into the borrowed workspace, launches, then calls `gpu.finish(request, continuation)`. The continuation is `func(request int) int`. The worker goes back to the `io_uring` loop while the kernel runs, so other sockets on that worker still accept and receive. One request is in flight per worker. The continuation runs when the kernel finishes, reads `gpu.ready`, and sends the response. `examples/projects/digits_server` is the handwritten-digits SVM on that path. `benchmarks/digits` times it (`make bench-digits` on Linux with liburing and CUDA). The measured run is on the [HTTP + GPU](/docs/benchmarks/http-gpu/) page.

The same mount path without HTTP is `examples/projects/mnist_mlp`. It classifies the whole MNIST test set in three launches and compares every last-layer value and predicted class with the numbers the exporter computed. `python/txm.py` writes that file and enforces the layout rules before `gpu.tryMount` ever sees it. The project's `bench.tx` runs the same layers on the host and on the GPU for comparison.

`gpu.to` outside an HTTP worker is still a blocking copy. Existing GPU examples keep using it.

## Restrictions

- Kernels must be written in Trux; there is no way to load precompiled CUDA code.

## Examples

| Example | What it does |
| --- | --- |
| `examples/gpu_matrix_multiply.tx` | square matrix multiply on CPU and with `gpu.launch2d`, then compares results |
| `examples/performance_stencil.tx` | repeated Jacobi stencil steps on two device buffers |
| `examples/performance_cnn.tx` | a four-layer float convolution network with `gpu.launch1d` |
| `examples/projects/mnist_mlp` | a trained scikit-learn MLP over the MNIST test set, with a last-layer and prediction check and a CPU/GPU benchmark |
| `examples/projects/rotate_image` | rotates a PPM image on CPU and GPU |

Each prints CPU and GPU checksums, a mismatch count, and timings. See the [`gpu` reference](/docs/stdlib/gpu/) for every
call and [GPU design](/docs/design-notes/gpu/) for the design notes.
