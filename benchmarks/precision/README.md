# GPU precision on the CNN and tiny transformer

We kept both examples at `float64`. On a shared GTX 1660, half-precision
arithmetic changed 3 of 108 generated tokens and gave the CNN a maximum
relative error of 1.08%. Half-precision storage with `float32` arithmetic
preserved the tokens, but both workloads missed the `float32` accuracy targets.

Run `make bench-precision` with CUDA installed. Set `RUNS=9` for nine samples
per variant. The [test harness](../../cmd/trux/precision_test.go) takes its
kernels and launch sequences from the [CNN](../../examples/performance_cnn.tx)
and [transformer](../../examples/projects/tiny_transformer/main.tx).
The tensor contracts require `float64`, so the harness uses backend fixtures
with runtime checks and numerical comparisons. Ordinary Go tests generate
all eight CUDA sources. The benchmark also compiles and runs them.

## Half-precision evaluation

The harness specializes the generated CUDA for the two experiments.
`mixed16` stores floating-point buffers in binary16 and widens values
to `float32` for arithmetic. `float16` also uses CUDA half arithmetic,
including half accumulators, `hexp` and `hsqrt`. Both use the same
scalar kernels and 64-bit token indices. These modes are limited to
the benchmark. Trux has no `float16` source type.

We ran CUDA 12.0 with driver 595.112.07 on December 19, 2026. We discarded
one warmup and took the median of five samples for each row, in table order.

| CNN | Median ms | Images/s | Max absolute error | Max relative error |
| --- | ---: | ---: | ---: | ---: |
| `float64` | 179.091 | 5.58 | 0 | 0 |
| `float32` | 173.286 | 5.77 | 0.001416 | 8.87e-7 |
| `mixed16` | 174.324 | 5.74 | 0.8498 | 6.78e-4 |
| `float16` | 173.729 | 5.76 | 16.30 | 1.08e-2 |

| Transformer | Median ms | Tokens/s | Max absolute logit error | Outside `1e-9` | Token mismatches |
| --- | ---: | ---: | ---: | ---: | ---: |
| `float64` | 376.314 | 286.99 | 8.79e-14 | 0 | 0 |
| `float32` | 336.717 | 320.74 | 3.54e-5 | 7,536 | 0 |
| `mixed16` | 341.954 | 315.83 | 0.0654 | 7,540 | 0 |
| `float16` | 331.973 | 325.33 | 8.07 | 7,540 | 3 |

The CNN results cover 2,359,296 outputs. The transformer compares 7,540
logits against the exporter. Each generated token enters the next step,
so a changed token can also change the inputs to later comparisons.
The 1.4% throughput difference between `float16` and `float32` comes from
one run. We would revisit half precision for a workload where memory
limits justify smaller buffers and the application can tolerate the error.

The experiments print whether they meet the existing `float32` targets.
A successful benchmark means the experiments finished, even when they
report `false`. Nonfinite differences fail every mode. The original
`float32` and `float64` checks still fail the benchmark on excessive drift.

## Earlier float32 and float64 comparison

We used CUDA 12.0 and driver 595.112.07 on December 19, 2026. Each run
discards one warm-up and takes the median of five samples per variant,
with `float64` first. We ran the benchmark twice on a GPU shared with other
processes. The ranges below show the fastest and slowest samples in run 2.

| Workload | Width | Run 1 | Run 2 | Run 2 median (range), ms |
| --- | --- | ---: | ---: | ---: |
| CNN | float64 | 4.51 images/s | 4.61 images/s | 216.8 (214.6 to 224.9) |
| CNN | float32 | 4.57 images/s | 4.29 images/s | 232.8 (210.6 to 240.8) |
| Transformer | float64 | 216.81 tokens/s | 205.96 tokens/s | 524.4 (520.7 to 533.2) |
| Transformer | float32 | 240.34 tokens/s | 229.51 tokens/s | 470.6 (465.6 to 483.1) |

We allocate buffers and upload weights before timing. A CNN sample includes
four convolutions on one resident 384 by 384 image, synchronization and output
download. A transformer sample generates 108 tokens from the eight-token
fixture prompt. Each step uploads the current context, runs a full forward
pass, downloads logits, records the trace and selects the next token on the CPU.
Token IDs and indices stay 64-bit. Each floating-point buffer uses half as
many payload bytes at 32 bits. The model mount retains its original weights,
so that ratio does not describe total GPU memory use.

### Accuracy in the earlier runs

We compare the final sample outside the timed region. Both runs produced the
same errors. For the CNN we build the ramps once per program in `float64`
and narrow on upload so rounding cannot change when a ramp wraps.

| Reference | Width | Maximum absolute error | Other checks |
| --- | --- | ---: | --- |
| 2,359,296 CPU CNN outputs | float64 | 0 | Exact match |
| 2,359,296 CPU CNN outputs | float32 | 0.001416 | Maximum relative error 8.87e-7 |
| 7,540 exporter logits | float64 | 8.79e-14 | 0 outside 1e-9, 0 token mismatches |
| 7,540 exporter logits | float32 | 3.54e-5 | 7,536 outside 1e-9, 0 token mismatches |

The benchmark requires exact CNN agreement at 64 bits and relative error
at most `1e-5` at 32 bits. It requires exact tokens at both widths and
limits absolute logit error to `1e-9` and `1e-4`, respectively. The 32-bit
limits are regression checks for these fixtures. They say nothing about
accuracy on other prompts or trained models.
