---
title: "gpu"
description: "Device buffers, copies, and kernel launches."
icon: "developer_board"
weight: 500
---

```trux
import "gpu"
```

**What it is.** CUDA device buffers, host/device copies, kernel launches, and thread coordinates.

**Why.** It is the whole interface between host code and the `kernel func`s you write.

**When you don't need it.** For CPU-only programs. Programs can use the built-in reductions without declaring a kernel. See the
[guide](/docs/guide/gpu/#device-buffers).

This page is the reference. For explanations, examples, and common mistakes, read
[GPU programming](/docs/guide/gpu/).

## Types

| Type | Description |
| --- | --- |
| `gpu.Buffer[int]` | a handle to a buffer of 64-bit integers |
| `gpu.Buffer[int32]`, `gpu.Buffer[uint8]`, `gpu.Buffer[uint32]` | integer buffers of the specified width |
| `gpu.Buffer[float32]` | a handle to a buffer of 32-bit floats |
| `gpu.Buffer[float]` | a handle to a buffer of 64-bit floats |

## Host functions

| Call | Returns | Description |
| --- | --- | --- |
| `gpu.from(host []T)` | `gpu.Buffer[T]` | Allocates a device buffer of `len(host)` elements and copies `host` into it. |
| `gpu.view(data gpu.Buffer[T], start int, end int)` | `gpu.Buffer[T]` | Borrows elements from `start` up to but excluding `end`. Copy length comes from the host slice. Free only the original allocation. |
| `gpu.sum(data gpu.Buffer[T])` | `T` | Sum on the device. Empty buffers return zero. |
| `gpu.max(data gpu.Buffer[T])` | `T` | Maximum in a nonempty buffer. A NaN takes precedence. |
| `gpu.argmax(data gpu.Buffer[T])` | `int` | First index of the maximum or first NaN in a nonempty buffer. |
| `gpu.alloc(n int)` | `gpu.Buffer[T]` | Allocates `n` elements. Must be the value of a `let` with an explicit `gpu.Buffer[T]` type. |
| `gpu.to(device, host []T)` | | Copies the device buffer into the host slice and waits for the copy (statement only). |
| `gpu.copyToDevice(host []T, device)` | | Copies host to device into an existing buffer (statement only). Note the argument order. |
| `gpu.copyToHost(device, host []T)` | | Same as `gpu.to` (statement only). |
| `gpu.launch1d(kernel, n int, args...)` | | Runs `kernel` for indexes `0`..`n-1`; the kernel's first `int` parameter receives the index. Blocks of 256 threads (statement only). |
| `gpu.launch2d(kernel, width int, height int, args...)` | | Runs `kernel` over a `height` x `width` grid; the first two `int` parameters receive row and column. 16 x 16 blocks (statement only). |
| `gpu.launch(kernel, gridX, gridY, gridZ, blockX, blockY, blockZ, args...)` | | Launches with an explicit CUDA grid and block. Guard extra threads yourself. Buffer indexes are still checked (statement only). |
| `gpu.uploadCount()` | `int` | Counts nonempty explicit uploads on this thread, including `gpu.from`. |
| `gpu.downloadCount()` | `int` | Counts nonempty explicit downloads on this thread, including `gpu.to`. |
| `gpu.useStream(name)` | | Selects a named stream. An empty string selects the default stream. |
| `gpu.record(name)` | | Records an event on the selected stream. |
| `gpu.wait(name)` | | Queues a wait for the most recent recording of the event. |
| `gpu.elapsedMicros(start, end)` | `int` | Waits for ordered events on one stream and reports whole microseconds. |
| `gpu.sync()` | | Waits for the HTTP worker stream or, outside a worker, for the device. See [`gpu.sync`](/docs/guide/gpu/#gpu-sync). |
| `gpu.free(device)` | | Releases an allocation early and invalidates all aliases. Trux automatically releases local buffers on return or at the end of a loop iteration. Fails for a mounted tensor, workspace or freed buffer (statement only). |
| `gpu.tryMount(path string, layout string)` | `bool` | Validates the TXM1 file against a [literal layout](/docs/design-notes/txm/#checked-model-layouts) before upload. Use the startup guard in `main`. |
| `gpu.mount(path string)` | | The unchecked loader has no proof rule. Use `gpu.tryMount` in programs. |
| `gpu.workspaceFloat(name string, n int)` | | Allocates one reused float workspace per worker (statement only). Call it before `http.listen`. |
| `gpu.workspaceInt(name string, n int)` | | Same for `int` (statement only). |
| `gpu.floats(name string)` | `gpu.Buffer[float]` | Read-only device memory of a mounted float tensor. |
| `gpu.ints(name string)` | `gpu.Buffer[int]` | Read-only device memory of a mounted int tensor. |
| `gpu.dim(name string, axis int)` | `int` | One dimension of a mounted tensor. |
| `gpu.scalar(name string)` | `float` | The value of a one-element float tensor. |
| `gpu.hostFloats(name string)` | `[]float` | Host copy of a mounted float tensor. |
| `gpu.hostInts(name string)` | `[]int` | Host copy of a mounted int tensor. |
| `gpu.borrowFloat(name string)` | `gpu.Buffer[float]` | This worker's float workspace. |
| `gpu.borrowInt(name string)` | `gpu.Buffer[int]` | This worker's int workspace. |
| `gpu.ready(name string)` | `[]float` | Read the pinned host mirror in the `gpu.finish` continuation. The completed request must have borrowed this float workspace. |
| `gpu.finish(request int, continuation)` | | Copies back float results, skips fully uploaded read-only inputs and runs `continuation` when the GPU work finishes (statement only). |

`T` can be any of the numeric types above, and host and device element types must match. The first argument of a launch must be the name of
a `kernel func`, and the remaining arguments must match the kernel's (remaining) parameters exactly.

## Atomic updates

| Kernel statement | Effect |
| --- | --- |
| `gpu.atomicAdd(data, index, value)` | Add to the selected bin with checked overflow. |
| `gpu.atomicMin(data, index, value)` | Keep the smaller of the current and supplied values. |
| `gpu.atomicMax(data, index, value)` | Keep the larger value. |

These operations accept `int`, `int32` and `uint32` buffers. Use only atomic
operations on a given bin within a launch. The [proof rules](/docs/design-notes/specs/#atomic-updates)
currently cover `int` histograms and indexed sums, minima and maxima.

{{< include "examples/gpu_histogram.tx:5:15" "trux" >}}

## Block operations

| Kernel syntax | Effect |
| --- | --- |
| `let tile [N]T = gpu.shared()` | Reserve a fixed array of numeric elements per block. Initialize each slot before reading it. |
| `gpu.barrier()` | Wait for all threads in the block and make prior writes visible to them. |

All lanes run the body of a kernel with barriers. Guard accesses at partial
blocks as in the [tiled example](/docs/guide/gpu/#sharing-a-tile-across-threads).

## Coordinate helpers

All coordinate helpers return `int`. Trux rejects [calls outside a kernel](/docs/guide/gpu/#coordinate-helpers).

| Call | CUDA equivalent |
| --- | --- |
| `gpu.globalX()`, `gpu.globalY()`, `gpu.globalZ()` | `blockIdx.* * blockDim.* + threadIdx.*` |
| `gpu.threadX()`, `gpu.threadY()`, `gpu.threadZ()` | `threadIdx.x`, `.y`, `.z` |
| `gpu.blockX()`, `gpu.blockY()`, `gpu.blockZ()` | `blockIdx.x`, `.y`, `.z` |
| `gpu.blockDimX()`, `gpu.blockDimY()`, `gpu.blockDimZ()` | `blockDim.x`, `.y`, `.z` |

`gpu.sync`, `gpu.free`, `gpu.launch*`, and the copy and allocation calls cannot be used inside kernels.

## Errors

CUDA API failures stop the program with `trux runtime error: CUDA <operation> failed: <CUDA error text>`, where
`<operation>` is `alloc`, `copyToDevice`, `copyToHost`, `launch`, `sync`, or `free`. Copying a host slice longer than
the device buffer fails with `gpu copyToHost host slice is larger than device buffer` (or `copyToDevice`). Faults inside
a running kernel are reported by the next `gpu.sync` or copy back; see [Kernel errors](/docs/guide/gpu/#kernel-errors).
These messages come from the generated runtime code; they were not produced on a GPU while writing these docs.
