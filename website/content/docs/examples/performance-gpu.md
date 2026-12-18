---
title: "Performance and GPU"
description: "Matrix multiply, stencil, CNN, and image rotation, with CPU and GPU timings."
icon: "speed"
weight: 90
---

Build Trux first, then run these commands from the repository root.
The integer workload runs on a CPU alone. The comparison programs also need an NVIDIA GPU and `nvcc`.

```bash
./bin/trux run examples/performance_integer.tx
./bin/trux run examples/gpu_matrix_multiply.tx
./bin/trux run examples/performance_stencil.tx
./bin/trux run examples/performance_cnn.tx
```

## Read the results

Check for `workload checksum 496477` in the integer test and `mismatches 0` in each comparison.
The matrix and stencil programs compare every integer exactly. The CNN allows an absolute difference of `0.000001` per output.

In one run on a Ryzen 9 5900X and GeForce GTX 1660, the CPU finished the small matrix first.
The GPU finished the stencil and CNN first. All three programs reported zero mismatches.

| Workload | CPU time | GPU time |
| --- | ---: | ---: |
| 500 × 500 matrix | 0.149 s | 0.161 s |
| 200 stencil steps | 1.552 s | 0.188 s |
| Four CNN layers | 8.227 s | 0.363 s |

These programs time the calculation inside the executable. The GPU timer includes allocation, input copies, launches,
synchronization, and the copy back. The stencil keeps both grids on the GPU for all 200 steps, so it only transfers
the input and final result.

The matrix also prints `warm nanos per launch`. This averages ten launches on the same buffers with one final
synchronization. It excludes setup and transfers. The program copies the result back afterward and checks every cell again.

For your own comparison, build once with `./bin/trux build -o bin/matrix examples/gpu_matrix_multiply.tx`.
Run `./bin/matrix` several times and compare the median times. Record the hardware, input size, and what the timer covers.
A timer stopped right after a launch can miss most of the work. Use [gpu.sync](/docs/guide/gpu/#gpu-sync) before
stopping the clock if you are timing a kernel without copying results back.

## Measure worker transfers

`make -s bench-runtime BENCH_FLAGS=--gpu` also measures how long the worker takes to finish a request after the
kernel completes. It includes the downloads, completion signal and stream wait. It excludes HTTP traffic.
The same kernel reads a 1 MiB input and writes a 1 MiB result. The test alternates between treating the input as
writable and read-only, checks both host mirrors and averages 100 samples per case after warm-up.

On the GTX 1660, the median across seven runs was 777 µs for two downloads and 424 µs for just the result.
The runtime still downloads the input if any kernel could have changed it through another variable.

## More examples

| Example | Needs a GPU | What it does |
| --- | --- | --- |
| `examples/performance_integer.tx` | no | A CPU-bound integer workload. Compare `trux run` (built with `-O2`) and `trux run --debug` (`-O0`). |
| `examples/gpu_matrix_multiply.tx` | yes | 500 x 500 integer matrix multiply on the CPU and with `gpu.launch2d`, with a full result comparison. |
| `examples/performance_stencil.tx` | yes | 200 Jacobi stencil steps on a 1024 x 1024 grid, swapping two device buffers. |
| `examples/performance_cnn.tx` | yes | A four-layer float convolutional network using `gpu.launch1d`. |
| `examples/projects/rotate_image/main.tx` | yes | Rotates a PPM image on CPU and GPU and writes both results. |
| `examples/projects/mnist_mlp/bench.tx` | yes | The trained MNIST MLP on CPU and GPU at 1 to 10,000 rows, with both outputs checked. |

`make bench` runs the first four in sequence. The MNIST comparison is `make mnist-bench` and needs the generated
`model.txm`; see [MNIST MLP](/docs/examples/mnist-mlp/).

{{< details summary="`examples/gpu_matrix_multiply.tx`" >}}

{{< include "examples/gpu_matrix_multiply.tx" "trux" >}}

{{< /details >}}
