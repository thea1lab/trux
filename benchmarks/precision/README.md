# GPU precision on the CNN and tiny transformer

On a shared GTX 1660, the transformer generated about 11% more tokens per second
with `float32` in both runs. All 108 tokens matched the exporter, although 7,536
of 7,540 logits exceeded the example's `1e-9` tolerance. The CNN changed rank
between runs. We kept the examples at their original precision.

Run `make bench-precision` with CUDA installed. Set `RUNS=9` to collect nine
samples per variant. The [test harness](../../cmd/trux/precision_test.go)
uses the kernels and launch sequences from the [CNN](../../examples/performance_cnn.tx)
and [transformer](../../examples/projects/tiny_transformer/main.tx).
It type-checks and generates CUDA for all four variants during ordinary Go tests.
The tensor contracts currently require `float64`, so we use the native backend
test fixture for both widths. These programs have runtime checks and numerical
comparisons only. The usual CLI proof requirement stays in place.

## Throughput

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

## Accuracy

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
