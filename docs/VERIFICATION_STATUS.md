# Mandatory proof coverage

**All 71 example and benchmark entry points build with mandatory verification.** This count includes the programs with HTTP, SQLite and CUDA dependencies. It excludes intentional errors and counts each entry point once. Across these builds, `trux verify --json` reports 287 distinct source declarations proven, with zero unchecked. That includes imports and unused helpers.

## Repeat the checks

Run these commands from the repository root. The full build inventory needs Linux, Go, a C compiler, liburing and the native dependencies listed in the [README](https://github.com/thea1lab/trux#readme). CUDA builds need `nvcc`. Running the CUDA programs also requires a compatible NVIDIA GPU.

| Command | What it checks |
| --- | --- |
| `make verify-core` | Proof examples, seven Trux tests and a certificate for the score program. The native comparison checks 8,447 cases at both `-O0` and `-O2`, sampling 51 wide intervals. |
| `make verify-programs` | Every entry point listed below. The command reports all failures before exiting. |
| `./benchmarks/runtime/sanitize.sh` | 51 generated programs under AddressSanitizer and UndefinedBehaviorSanitizer. Three are HTTP servers. The harness binds them to loopback, checks responses and terminates them, so those runs omit exit-time leak checks. |
| `make verify` | All three checks above, Go vet, compiler and runtime tests, the Go race detector for internal packages and 30 seconds of formatter fuzzing. The formatter tests check that tokens survive and formatting twice gives the same text. |
| `make sanitize-gpu` | All nine `gpu_*.tx` examples under NVIDIA Compute Sanitizer for memory errors, leaks and uninitialized reads. The tiled matrix kernel also runs under the race and synchronization checkers. |
| `website/update-example-outputs.sh --check` | Recorded website examples, proof failures and generated CUDA excerpts against the current compiler. |

### Performance and integration checks

| Command | What to compare |
| --- | --- |
| `make bench-verify` | Cold proof times after IR construction for 11 scorebook functions and a separate program with 1,000 clamps. |
| `make bench` | Integer checksum and element-by-element CPU and GPU comparisons for matrix multiplication, the stencil and the CNN. |
| `make transformer` | CPU and GPU outputs against the committed reference model. |
| `make soak-http` | Two 60-second loopback runs with health checks and large uploads under a 256 MiB server limit. Requires a systemd user session, cgroup v2 and direct socket support. |
| `make soak-http SOAK_FLAGS="--docker-client --gpu"` | The same two socket modes with a Docker client on a temporary bridge. Eight upload clients, 16 health clients and eight CUDA clients check the responses. |

For a runtime comparison, run the first command before a change and the second afterward on the same machine. A regression over 25% fails the comparison. The harness records median elapsed time and peak resident memory for maps, CSV, loop allocations, string building and collection replacement.

```sh
make -s bench-runtime > before.json
make -s bench-runtime BENCH_FLAGS="--baseline before.json"
```

To include GPU matrix and worker timings, add `BENCH_FLAGS="--gpu"` to the first command and use `BENCH_FLAGS="--gpu --baseline before.json"` in the second.

The Docker client and server share one machine. The [HTTP benchmark guide](https://trux.thea1lab.com/docs/benchmarks/http/#mixed) covers separate hosts, slow uploads, delayed reads, reconnects and latency limits.

## Which programs build?

| Location | Passing entry points |
| --- | --- |
| `examples/` | `arithmetic`, `assertions`, `callbacks`, `collections`, `control_flow`, `else_if`, `fibonacci`, `generic`, `gpu_device`, `gpu_gather`, `gpu_histogram`, `gpu_matrix_multiply`, `gpu_reductions`, `gpu_streams`, `gpu_tensor`, `gpu_tiled`, `gpu_views`, `greet`, `hello`, `jagged_lists`, `json_parsing`, `loops`, `matrix_multiply_2x2`, `methods`, `mut_parameters`, `nested_slices`, `ownership_clone`, `performance_cnn`, `performance_integer`, `performance_stencil`, `primitives`, `range`, `return_paths`, `sqlite_database`, `strings`, `try`, `verified_index` |
| `examples/greeting/` | `main.tx` and the separate greeting test |
| `examples/modules/` | `basic`, `mut_parameters`, `private_names`, `same_package_math`, `transitive` |
| `examples/projects/` | `csv_quoting`, `csv_roster`, `digits_server`, `file_notes`, `gradebook`, `http_multi_file`, `http_server`, `interactive_counter`, `io_basics`, both `mnist_mlp` programs, `native_stats`, `rotate_image`, `scorebook`, `shakespeare_server`, `tiny_transformer`, `verified_loops`, `verified_scores` |
| `benchmarks/digits/` | `server` |
| `benchmarks/http/` | `mixed`, `server` |
| `benchmarks/runtime/` | `loop_field`, `map_churn`, `mut_replace`, `nested_lifetimes`, `ownership`, `read_csv`, `string_builder` |

The examples use explicit domains. Arithmetic helpers use bounded operands. Recursive Fibonacci accepts 0 through 92. The scorebook accepts up to ten scores in the range 0 through 200 and curve adjustments from −200 to 200. In `jagged_lists.tx`, the `summarize` function accepts rows with up to ten elements from 0 through 100. In `verified_index.tx`, `setJagged` checks both indices without requiring an upper bound on the number of rows or the length of a row. These limits affect callers. Verify them against your requirements before reusing a function.

The mutable list and slice examples verify without a declared maximum length. The map and queue examples still bound collection lengths. The 2×2 matrix example limits each input cell to ±1,000,000. The integer benchmark fixes the workload at 12 rounds of one million iterations. Image rotation checks the bundled 1280×720 dimensions. Update these contracts and checks when changing the workloads.

## What do the inference proofs cover?

All six model programs validate their TXM layouts before using a tensor. A missing file or a layout mismatch returns status 1. Both the compiler and the runtime check dimensions. The compiler also checks arithmetic, buffer access and the selected layer algorithms on typed IR. Predictions and generated text still need comparisons against reference outputs.

| Programs | Checked domain |
| --- | --- |
| Digits server and benchmark | 64 pixels, a nonnegative RBF scale, declared support counts and checked HTTP handoff |
| MNIST classifier and benchmark | The classifier accepts the two-row fixture or the 10,000-row export. The benchmark requires the latter. |
| Tiny transformer and Shakespeare server | Fixed 65-character vocabulary, 128-token context, two layers, four heads and up to 1,024 generated tokens |

The benchmarks time different parts of the work. The transformer records both traces while timing generation and compares them after timing. Earlier measurements that included the comparison in the timed loop are not directly comparable.

The standalone transformer accepts a decoded prompt of 1 to 128 bytes. The server accepts prompts up to 1 MiB and retains the last 128 tokens. Both check the vocabulary. Changing the model architecture or export dimensions can require a new layout and a new proof.

## How far does the guarantee reach?

[The contract rules](SPECS.md#function-contracts) describe the supported typed IR. Each passing program must discharge every declared obligation. A contract about exit status alone leaves printed text unspecified. The verifier assumes sufficient resources. It does not prove the implementation of the allocator, the absence of native memory leaks or equivalence of generated machine code.

The independent interpreter replays certificates for scalar functions with bounded local slices. Full assurance would also need precise source and target semantics, proofs of the verification rules and of lowering between each representation, a modeled runtime, and a verified native code path or a checker for each translation. The native comparisons and sanitizers help catch defects while that work remains open.
