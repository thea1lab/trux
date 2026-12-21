---
title: "tensor"
description: "Reshape GPU buffers, select rows, and compute matrix products."
icon: "grid_on"
weight: 505
---

A tensor is a GPU buffer with a row-major shape. Import `gpu` for storage
and transfers and `tensor` for shapes and matrix operations.

## Comparing rows

The example skips the first row, then multiplies the remaining two rows
by their transpose. Each entry of the resulting two-by-two matrix is
the dot product of a pair of rows. Adding the matrix to itself doubles
each entry.

{{< include "examples/gpu_tensor.tx" "trux" >}}

## Shapes and ownership

| Call | Result |
| --- | --- |
| `tensor.reshape(data, d0, ...)` | A view with one to four positive dimensions whose product equals the buffer length. |
| `tensor.rank(data)` | The number of axes. Ordinary buffers have one axis. |
| `tensor.dim(data, axis)` | The length of a zero-based axis. |
| `tensor.slice(data, start, end)` | A nonempty view along the first axis, excluding `end`. |
| `tensor.transpose(a)` | A new matrix with rows and columns exchanged. |
| `tensor.matmul(a, b)` | A new matrix. The column count of `a` must equal the row count of `b`. |
| `tensor.add(a, b)` | A new buffer with the elementwise sum of two equally shaped inputs. |

Use `float` or `float32` for addition and matrix multiplication. Both
inputs must have the same element type. Shape operations and transpose
accept every [GPU buffer type](/docs/stdlib/gpu/#types).

In the example, `table` and `rows` share `device`. Freeing `device`
invalidates both views. The three computed results have their own
storage, so the example frees each one.

## Sparse inputs

The verifier can skip implicit zeros when it checks transpose, addition
and matrix multiplication. For a large sparse product, it visits the
stored entries that can contribute to each dot product and adds them in
the original order. This preserves floating-point rounding. The GPU
still uses the full buffer and executes the same kernel.
