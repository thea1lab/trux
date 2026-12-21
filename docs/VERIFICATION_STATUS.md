# Mandatory proof coverage

**All 70 example and benchmark entry points build with mandatory verification.** This count includes the programs with HTTP, SQLite and CUDA dependencies. It excludes intentional errors and counts each entry point once. Across these builds, `trux verify --json` reports 280 distinct source declarations proven, with zero unchecked. That includes imports and unused helpers.

Run these commands from the repository root.

```sh
make verify-core
make verify-programs
./benchmarks/runtime/sanitize.sh
```

The first command checks the proof examples, seven Trux tests and a scalar proof certificate. It compares 8,447 native cases at both `-O0` and `-O2`, sampling 51 wide intervals. The second attempts every build and exits unsuccessfully if any entry point fails. The third runs 51 programs on Linux with AddressSanitizer and UndefinedBehaviorSanitizer. Three are HTTP servers. The harness binds them to loopback, checks responses and terminates them, so these runs omit exit-time leak checks. The full `make verify` runs all three checks, the Go test suite, vet, race tests and formatter fuzzing. Native builds need the corresponding libraries and CUDA tools. The website output check runs independently with `website/update-example-outputs.sh --check`.

Run `make sanitize-gpu` separately on a CUDA host with Compute Sanitizer installed. It checks nine GPU examples for device memory errors, leaks and uninitialized reads. The tiled matrix kernel also runs under the race and synchronization checkers.

## Which programs build?

| Location | Passing entry points |
| --- | --- |
| `examples/` | `arithmetic`, `assertions`, `callbacks`, `collections`, `control_flow`, `else_if`, `fibonacci`, `generic`, `gpu_device`, `gpu_gather`, `gpu_histogram`, `gpu_matrix_multiply`, `gpu_reductions`, `gpu_streams`, `gpu_tensor`, `gpu_tiled`, `gpu_views`, `greet`, `hello`, `jagged_lists`, `json_parsing`, `loops`, `matrix_multiply_2x2`, `methods`, `mut_parameters`, `nested_slices`, `ownership_clone`, `performance_cnn`, `performance_integer`, `performance_stencil`, `primitives`, `range`, `return_paths`, `sqlite_database`, `strings`, `try` |
| `examples/greeting/` | `main.tx` and the separate greeting test |
| `examples/modules/` | `basic`, `mut_parameters`, `private_names`, `same_package_math`, `transitive` |
| `examples/projects/` | `csv_quoting`, `csv_roster`, `digits_server`, `file_notes`, `gradebook`, `http_multi_file`, `http_server`, `interactive_counter`, `io_basics`, both `mnist_mlp` programs, `native_stats`, `rotate_image`, `scorebook`, `shakespeare_server`, `tiny_transformer`, `verified_loops`, `verified_scores` |
| `benchmarks/digits/` | `server` |
| `benchmarks/http/` | `mixed`, `server` |
| `benchmarks/runtime/` | `loop_field`, `map_churn`, `mut_replace`, `nested_lifetimes`, `ownership`, `read_csv`, `string_builder` |

The examples use explicit domains. Arithmetic helpers use bounded operands. Recursive Fibonacci accepts 0 through 92. The scorebook accepts up to ten scores in the range 0 through 200 and curve adjustments from −200 to 200. The jagged-list example accepts rows with up to ten elements from 0 through 100. These limits affect callers. Verify them against your requirements before reusing a function.

The mutable examples bound collection lengths, use a live queue reference, and saturate counters at the largest integer. The 2×2 matrix example limits each input cell to ±1,000,000. The integer benchmark fixes the workload at 12 rounds of one million iterations. Image rotation checks the bundled 1280×720 dimensions. Update these contracts and checks when changing the workloads.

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
