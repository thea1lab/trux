# Trux engineering roadmap

The numbered roadmap is complete. Multi-GPU execution remains conditional on a workload that needs it. The interface review found no common ownership model for the candidate libraries. See [GPU programming](#gpu-programming-and-inference) and [larger applications](#larger-applications) for both decisions.

The initial memory and GPU fixes produced measurable changes. The optimized block example now prints `42`, updating a scalar struct field in the 128-iteration slice benchmark uses 2.2 MiB instead of 128.9 MiB, building a 16,000-byte string with `strings.Builder` uses 1.2 MiB instead of 123.1 MiB, and `dst[i + base] = i` on the GPU dropped from 309 to 68 microseconds per launch.

Trux retains its C and CUDA backends and [arena memory model](ARENAS.md). The [build inventory](VERIFICATION_STATUS.md) lists the examples and benchmarks covered by mandatory proofs.

## How to use this tracker

The review covers commit `3cdfc96` on December 18, 2026. We reproduced MEM-01 through MEM-04 and measured GPU-01. The numbered items record the subsequent changes. The original review below preserves its initial priorities and measurements.

| Original priority | Work | Evidence |
| --- | --- | --- |
| P0 | [Pointer lifetimes](#p0-pointer-lifetimes) | Regression test and generated C |
| P1 | [Memory use](#p1-memory-use) | Peak memory as the workload grows |
| P1 | [GPU access tracking](#p1-gpu-access-tracking) | Kernel timings and race tests |
| Next | [Compiler and language work](#compiler-and-language-work) | Tests, examples, and updated specifications |
| Next | [GPU programming and inference](#gpu-programming-and-inference) | CPU comparisons and transfer counts |
| Later | [Larger applications](#larger-applications) | Designs and end-to-end examples |

Each numbered item links to its implementation, tests or measurements. See [verification and known limits](OPEN_ISSUES.md) for dependencies and test commands.

## Findings and causes

The [original engineering review](#original-engineering-review) records the investigation, benchmark results and recommendations. Use the numbered tasks here to track progress. The checklist in the review preserves the original priorities.

| Task | What we observed | Why it happens |
| --- | --- | --- |
| [MEM-01 and MEM-02](#p0-pointer-lifetimes) | A pointer read returned `0` after a block ended. Returning the address from a function produced `42`. | The return path copies the local into the result arena. The block assignment leaves a pointer to a C local whose lifetime ends at the closing brace. |
| [MEM-03](#loop-temporaries) | Updating a struct field raised peak memory from 2.2 to 128.9 MiB. | The compiler treats every field store as a possible escape. It skips reclaiming the temporary slice even though only an integer survives. |
| [MEM-04](#string-construction) | Building a 16,000-byte string used 123.1 MiB of process memory. | Each append copies the previous string. The arena keeps every prefix until the function returns. |
| [GPU-01 and GPU-02](#p1-gpu-access-tracking) | The offset kernel took 309 microseconds per launch versus 55 for direct indexing. | The compiler recognizes `dst[i]` as independent. For `dst[i + base]` it adds runtime tracking even when `base` is zero. The timing also includes the extra arithmetic. |
| [MODEL-01 and MODEL-02](#transformer-generation) | Each generation step repeats work and transfers data between the CPU and GPU. | The CPU selects tokens from downloaded logits, and the forward pass recomputes earlier positions. We measured total generation time, so the separate costs still need profiling. |

## P0 Pointer lifetimes

- [x] MEM-01. Prevent a pointer from outliving the local variable it refers to.

Save this as `block.tx` and run `./bin/trux run block.tx` after `make build`.

```go
package main

func main() int {
  let p *int = nil
  if true {
    let x int = 42
    p = &x
  }
  print(*p)
  return 0
}
```

The [IR builder](../internal/ir/ir.go#L1278) tracks which declaration each address refers to, and the [type checker](../internal/types/types.go#L915) preserves target origins across nested value-struct fields. The [C emitter](../internal/codegen/c/c.go#L1000) allocates addressed block locals in the function frame when the declaration runs, keeps by-value local struct writes in the frame, and [copies dynamic parameter values](../internal/codegen/c/c.go#L1939) when storing through caller pointers or `mut` collections.

The example printed `42` with GCC `-O3` and with AddressSanitizer and UndefinedBehaviorSanitizer. The [arena runtime](../internal/runtime/c/rt.go#L38) now poisons released and rewound frame regions under AddressSanitizer, and the [sanitizer script](../benchmarks/runtime/sanitize.sh#L7) enables `detect_stack_use_after_return=1`. The [block pointer tests](../internal/codegen/c/c_test.go#L1894) and [durable store tests](../internal/codegen/c/c_test.go#L2019) check generated storage, aliases, fields, multi-value returns, shadowed names and nested loops.

- [x] MEM-02. Reconcile the [arena notes](ARENAS.md#pointers-to-locals) and the [memory guide](../website/content/docs/guide/memory.md#pointers-to-locals).

A block exit preserves the local and its aliases. On `return &x`, the caller receives a pointer to a copy in the result arena. The [ownership benchmark](../benchmarks/runtime/ownership.tx#L85) exercises both paths along with indirect parameter stores, and the [code generation tests](../internal/codegen/c/c_test.go#L1894) check the return and durable copies.

## P1 Memory use

### Loop temporaries

- [x] MEM-03. Reclaim temporary allocations when a loop only updates a scalar field.

Save this as `loop.tx`. Each iteration allocates a temporary 1 MiB slice.

```go
package main

type State struct { total int }

func main() int {
  let s State = State{total: 0}
  for let i int = 0; i < 128; i = i + 1 {
    let x []int = make([]int, 131072)
    x[i] = i
    s.total = s.total + x[i]
  }
  print(s.total)
  return 0
}
```

For the comparison, replace the declaration of `s` with `let total int = 0` and replace every `s.total` with `total`. Save it as `scalar.tx`. Measure each executable separately from compilation.

```sh
./bin/trux build -o /tmp/trux-loop loop.tx
./bin/trux build -o /tmp/trux-scalar scalar.tx
/usr/bin/time -f '%M KiB' /tmp/trux-loop
/usr/bin/time -f '%M KiB' /tmp/trux-scalar
```

| Accumulator | Output | Original peak memory | Peak memory after fix |
| --- | ---: | ---: | ---: |
| Local integer (128 iterations) | 8128 | 2.2 MiB | 2.1 MiB |
| Integer field (128 iterations) | 8128 | 128.9 MiB | 2.2 MiB |
| Integer field (512 iterations) | 130816 | not measured | 2.2 MiB |

The [loop analysis](../internal/codegen/c/c.go#L374) previously treated every field or pointer store as a possible escape and disabled frame rewinding. It now inspects side effects in the target and value, whether the stored value references frame memory, and whether a dynamic write stays inside a non-addressed struct declared in the same iteration. [Rewinding](../internal/runtime/c/rt.go#L487) also returns extra iteration chunks to the context pool so the active chunk chain matches the saved mark.

The [chunk reuse test](../internal/codegen/c/c_test.go#L2094) verifies that 128 iterations of 1 MiB slice allocations reuse a single chunk across scalar field, pointer and struct-literal updates. The [escape counterexamples](../internal/codegen/c/c_test.go#L2134) and [ownership sanitizer benchmark](../benchmarks/runtime/ownership.tx#L129) verify that slices stored into outer struct fields, pointers, copied local structs or side-effecting target expressions prevent rewinding and remain readable.

### String construction

- [x] MEM-04. Add a string builder with geometric capacity growth and use it in [transformer token decoding](../examples/projects/tiny_transformer/main.tx#L710).

Save this as `string.tx` to measure repeated concatenation.

```go
package main
import "io"

func main() int {
  let n int = io.readInt()
  let result string = ""
  for let i int = 0; i < n; i = i + 1 {
    result = result + "x"
  }
  print(len(result))
  return 0
}
```

```sh
./bin/trux build -o /tmp/trux-string string.tx
for n in 4000 8000 16000; do
  echo "$n" | /usr/bin/time -f '%M KiB' /tmp/trux-string
done
```

| Final length in bytes | Original `+` peak memory | `strings.Builder` peak memory |
| ---: | ---: | ---: |
| 4,000 | 8.8 MiB | 1.5 MiB |
| 8,000 | 31.5 MiB | 1.5 MiB |
| 16,000 | 123.1 MiB | 1.2 MiB |
| 64,000 | not measured | 1.7 MiB |
| 256,000 | not measured | 1.8 MiB |
| 1,048,576 | not measured | 3.3 MiB |

[Concatenation](../internal/runtime/c/rt.go#L983) copies the entire prefix on every append and retains earlier prefixes in the arena. We added the `strings` standard library package with an arena-tracked, geometrically growing [`trux_string_builder`](../internal/runtime/c/rt.go#L1031) (`strings.builder`, `strings.append`, `strings.build`, `strings.len`, `strings.reset`), switched [`decodeTokens`](../examples/projects/tiny_transformer/main.tx#L710) to use it, and documented the cost of repeated `+` in the [memory guide](../website/content/docs/guide/memory.md#L22). The [builder codegen test](../internal/codegen/c/c_test.go#L2337) checks exact output equality with `+`, direct return allocation into `trux_result_arena`, loop rewinding when appending temporary strings, and `reset`/`clone` lifetimes, and `make transformer` matched all 7,540 reference values with zero text mismatches.

### Additional memory work

These are follow-up investigations. Measure the impact before choosing limits or changing ownership rules.

- [x] MEM-05. Measure [frame chunk reuse](../internal/runtime/c/rt.go#L406) after one large request followed by many small ones. Bound how many bytes a context can retain in its pool.

Before bounding the pool, one 32 MiB temporary frame allocation followed by 1,000 small 512-byte calls retained 32 MiB (`33,554,432` bytes) in `rt_context.chunk_pool` for the rest of the process. We added [`RT_ARENA_POOL_MAX_BYTES`](../internal/runtime/c/rt.go#L96) (4 MiB total, 2 MiB max single chunk, 64 chunks max) in [`rt_context_pool_put`](../internal/runtime/c/rt.go#L406) and best-fit chunk selection in `rt_arena_take_chunk`. With those bounds, the same spike-then-small workload retains 4 KiB (`4,096` bytes) while 1 MiB rewinding loops still reuse one chunk with one `malloc`, verified by [`TestContextChunkPoolBoundsRetentionAndUsesBestFit`](../internal/runtime/c/rt_test.go#L795).

- [x] MEM-06. Count copies on function returns. Allocate directly in the result arena when safe, and preserve borrowed views and explicit `clone` semantics.

Across six representative return patterns (`"hello " + name`, local string concat return, `make([]int, n)` local build, `list[int]` local build, `Box{...}` literal return, and `clone(xs[:])` edit-and-return), emitted C previously performed 7 `_clone` calls (6 redundant return copy-outs plus 1 explicit `clone`). We expanded [`allocatesDirectlyInTargetArena`](../internal/codegen/c/c.go#L2062) and added [`findDirectResultLocals`](../internal/codegen/c/c.go#L2264) for unshadowed, non-reassigned scalar-interior locals guaranteed to be returned. The same six functions now emit 1 `_clone` call (only the explicit `clone(xs[:])`, directly into `trux_result_arena`), while frame-local fields inside literals, duplicate tuple returns, borrowed views, and explicit `clone` keep their semantics, verified by [`TestDirectReturnConstructionEliminatesRedundantClones`](../internal/codegen/c/c_test.go#L2393).

- [x] MEM-07. Define how cloning handles shared pointers and cycles. Test two fields pointing to one object and a self-referential structure.

Cloning now preserves pointer, list, map, and `strings.Builder` sharing within a single clone traversal and terminates on cyclic graphs. We added a thread-local [`rt_clone_table`](../internal/runtime/c/rt.go#L577) (32 inline entries on the stack, growing on the heap for larger graphs, keyed by source pointer and per-type tag) and wired it into struct, pointer, collection, map, and builder clone helpers ([`c.go`](../internal/codegen/c/c.go#L5005)). Verified by [`TestClonePreservesSharedPointersAndCycles`](../internal/codegen/c/c_test.go#L2477) across shared struct/list/map pointers, self-referential nodes, two-node cycles, cyclic lists of pointers, and a 64-node ring.

- [x] MEM-08. Measure repeated replacement of dynamic values through pointers and `mut` parameters. Use the destination's lifetime where possible and test aliases that still reference an older value.

Repeatedly replacing 128 KiB slices through `mut list[[]int]` and `mut map[string][]int` across 64 rounds of a helper function previously peaked at 129.3 MiB (`132,388` KiB) because every write allocated in `trux_ctx->arena`. List and map headers now store their owning `rt_arena*` and expose [`rt_list_*_arena`](../internal/runtime/c/rt.go#L1525) and [`rt_map_*_arena`](../internal/runtime/c/rt.go#L1726), so writes through `mut` lists and maps allocate in the destination collection's arena and release when that owner returns. Peak RSS on the same workload dropped to 3.4 MiB (`3,496` KiB). Raw pointer parameters and `mut` slices have no header storing an owner arena and keep `trux_ctx->arena`; aliases held to older replaced values stay valid in all cases, verified by [`TestMutableCollectionDestinationArenaAndAliasPreservation`](../internal/codegen/c/c_test.go#L2590).

- [x] MEM-09. Add peak memory and allocation regression tests to [the runtime benchmarks](../benchmarks/runtime/). Cover the loops and strings above, and extend [sanitizer coverage](../benchmarks/runtime/sanitize.sh) to nested lifetimes.

We added [`loop_field.tx`](../benchmarks/runtime/loop_field.tx) (`2,212` KiB peak RSS), [`string_builder.tx`](../benchmarks/runtime/string_builder.tx) (`1,828` KiB peak RSS), [`mut_replace.tx`](../benchmarks/runtime/mut_replace.tx) (`3,496` KiB peak RSS), and [`nested_lifetimes.tx`](../benchmarks/runtime/nested_lifetimes.tx). [`measure.py`](../benchmarks/runtime/measure.py) now benchmarks all five runtime programs and supports `--check-bounds` for peak-RSS regression checks, and [`sanitize.sh`](../benchmarks/runtime/sanitize.sh) checks all 17 example and benchmark programs under AddressSanitizer (`detect_leaks=1:detect_stack_use_after_return=1`) and UndefinedBehaviorSanitizer.

## P1 GPU access tracking

- [x] GPU-01. Extend the [independent index analysis](../internal/ir/kernel.go#L501) to recognize safe offsets, strides, rows and batch offsets.

We compared two kernels with the same output on the GTX 1660 using the [comparison program](#gpu-comparison-program). Before the change, the compiler proved that `dst[i] = i` writes distinct elements while `dst[i + base] = i` fell back to [runtime tracking](../internal/runtime/c/rt.go#L2090) even when `base` was zero.

| Store | Original median time per launch | Median time after fix |
| --- | ---: | ---: |
| `dst[i] = i` | 55 microseconds | 72 microseconds |
| `dst[i + base] = i` with `base = 0` | 309 microseconds | 68 microseconds |

The [affine index analyzer](../internal/ir/kernel.go#L501) now normalizes thread-invariant polynomials across `let` bindings, recognizing 1D offsets (`i + base`), strides (`i * stride`), batch offsets (`batch * size + i`), and 2D row/column/padded/batch layouts (`row * width + col`, `col * height + row`, `batch * size + row * width + col`). [Launch emission](../internal/codegen/c/c.go#L1685) emits overflow-safe host guards (`stride != 0`, [`rt_gpu_2d_independent`](../internal/runtime/c/rt.go#L2064), and writable-buffer alias checks) and keeps runtime tracking whenever proof fails or a guard is false. Verified by [IR independence tests](../internal/ir/ir_test.go#L758), [launch guard tests](../internal/codegen/c/gpu_test.go#L95), and both debug and optimized CUDA runs of [`TestGPUBufferSafety` and `TestGPUAffineAccessSafety`](../cmd/trux/gpu_safety_test.go#L303).

- [x] GPU-02. Explain why each launch needs tracking and which runtime conditions enable the faster path. Update [GPU documentation](GPU.md) and [known limits](OPEN_ISSUES.md) to distinguish bounds checks, compiler proofs and runtime race detection.

[`Func.ExplainSafety`](../internal/ir/kernel.go#L259) records the exact reason a kernel stays tracked or the runtime stride and alias conditions that enable its fast path, verified by [the IR explanation tests](../internal/ir/ir_test.go#L758). [GPU.md](GPU.md#bounds-checks-compiler-proofs-and-runtime-race-detection) and [OPEN_ISSUES.md](OPEN_ISSUES.md#what-trux-checks) now separate bounds checks, compiler independence proofs with launch guards, and runtime race detection.

## Compiler and language work

### Phase 1. Make allocation decisions visible

- [x] COMP-01. Move ownership, escape and lifetime decisions out of [C generation](../internal/codegen/c/c.go) into a pass over typed IR. Test the allocation destination and rewind decision without inspecting generated C.

[`AnalyzeMemory`](../internal/ir/memory.go#L67) runs during `ir.Build` and attaches a `FuncMemoryPlan` (`NeedsFrame`, `DirectResultLocals`, per-loop rewind decisions with escape reasons, per-return copy/arena decisions, and per-store destination/durable arena decisions) to each host function. [C codegen](../internal/codegen/c/c.go) reads these decisions directly instead of recomputing escape analysis. Verified directly on IR without inspecting generated C in [memory_test.go](../internal/ir/memory_test.go).

- [x] COMP-02. Separate C expression and collection emission from CUDA kernel and launch emission. Split arena, string, collection and GPU runtime code as those areas change.

We split `internal/codegen/c` into [c.go](../internal/codegen/c/c.go), [expr.go](../internal/codegen/c/expr.go), [types.go](../internal/codegen/c/types.go), and [gpu.go](../internal/codegen/c/gpu.go), and split `internal/runtime/c` into [rt.go](../internal/runtime/c/rt.go), [rt_arena.go](../internal/runtime/c/rt_arena.go), [rt_strings.go](../internal/runtime/c/rt_strings.go), [rt_collections.go](../internal/runtime/c/rt_collections.go), [rt_io.go](../internal/runtime/c/rt_io.go), and [rt_gpu.go](../internal/runtime/c/rt_gpu.go) while keeping `runtimec.Source` as a single generated `trux_runtime.h` header.

- [x] COMP-03. Add allocation diagnostics, for example `trux build --explain-memory`. Show the source line, selected arena, reason for a copy and reason a loop cannot rewind.

Added `--explain-memory` to [`trux build`](../cmd/trux/build.go) (stdout; `-o` optional when inspecting diagnostics) and [`trux run`](../cmd/trux/run.go) (stderr), backed by [`ir.FormatMemoryReport`](../internal/ir/memory.go). Verified in [`TestBuildExplainMemoryAndGPUFlags`](../cmd/trux/explain_test.go).

- [x] COMP-04. Expose GPU-02 through a command such as `trux build --explain-gpu`.

Added `--explain-gpu` to [`trux build`](../cmd/trux/build.go) and [`trux run`](../cmd/trux/run.go), backed by [`ir.FormatGPUReport`](../internal/ir/memory.go) and `Func.ExplainSafety()`, reporting each kernel's proof/guards and every host launch site. Verified in [`TestBuildExplainMemoryAndGPUFlags`](../cmd/trux/explain_test.go).

- [x] COMP-05. Add runtime statistics, for example `trux run --memory-stats`. Report allocated bytes, peak usage, retained pool bytes and copies by arena.

Added `--memory-stats` to [`trux run`](../cmd/trux/run.go) and [`trux build`](../cmd/trux/build.go), compiling with `-DTRUX_MEMORY_STATS=1` (zero overhead when disabled). Runtime accounting in [rt.go](../internal/runtime/c/rt.go) and [rt_arena.go](../internal/runtime/c/rt_arena.go) reports allocated bytes, peak live bytes, chunk pool retention and reuse counts, and copy calls/bytes by arena (`durable`, `frame`, `result`) to stderr on exit. Verified in [`TestRunMemoryStatsReportsAllocationsPeakPoolAndCopies`](../cmd/trux/explain_test.go).

### Phase 2. Numeric types and everyday programs

- [x] LANG-01. Add explicit numeric conversions. Specify rounding, truncation, range errors and CPU/GPU behavior for boundary values.

We added explicit type-call conversions (`int(x)`, `int32(x)`, `float(x)`, `float32(x)`) across the parser, formatter, type checker, typed IR, C/CUDA codegen, runtime, and LSP, and specified their exact rounding, truncation, and boundary rules in [SPECS.md](SPECS.md#explicit-numeric-conversions). Integer-to-float and float narrowing use IEEE 754 round-to-nearest-even; float-to-integer truncates toward zero with checked finite bounds on both host and GPU; and narrowing `int32(i)` checks `[-2147483648, 2147483647]` on both host and GPU. Verified on host and GTX 1660 in [convert_test.go](../cmd/trux/convert_test.go).

- [x] LANG-02. Add `float32` and `int32` on the host and GPU. Preserve existing `float` and `int` semantics. Test arithmetic, literals, buffer transfers and precision.

We added `int32` (`int32_t`) and `float32` (`float`) as first-class scalar, collection, map key (`int32`), and `gpu.Buffer` element types while keeping `int` (`int64_t`) and `float` (`double`) unchanged. Untyped numeric literals adapt in typed contexts with range checks for `int32`, checked 32-bit integer arithmetic traps on signed overflow and division by zero on both host and GPU, and GPU `exp`/`sqrt` dispatch to `expf`/`sqrtf` for `float32`. Verified across host arithmetic, collections, precision boundaries, and CUDA buffer transfers/kernels in [`TestInt32AndFloat32HostAndGPU`](../cmd/trux/convert_test.go).
- [x] LANG-03. Add `uint8` for bytes, `uint32` for binary operations and explicit `int64` and `float64` spellings. Evaluate `float16` after measuring `float32` workloads.

We added `uint8` (`uint8_t`) and `uint32` (`uint32_t`) as first-class scalar, collection, map key, and `gpu.Buffer` types, added explicit `int64` and `float64` spellings interchangeable with `int` and `float`, and added bitwise operators (`&`, `|`, `^`, `<<`, `>>`, unary `~`) with Go-style precedence and checked shift counts on both host and GPU. Unsigned arithmetic traps on overflow, underflow, and division by zero; unary `-` is rejected on unsigned types at compile time; and all numeric conversions check narrowing and float-to-unsigned bounds cleanly. Verified on host and GTX 1660 in [`TestUint8Uint32BitwiseAndExplicitSpellingsHostAndGPU`](../cmd/trux/convert_test.go). See [GPU-03](../benchmarks/precision/README.md) for the `float32` measurements. We have not evaluated `float16` yet.
- [x] LANG-04. Add constants and local type inference while keeping conversions explicit.

We added local type inference for single and multi-value `let` declarations (including `for` initializers and GPU kernels) while rejecting ambiguous `nil`/`gpu.alloc` inference and keeping numeric conversions strictly explicit. We also added package-level `const`/`pub const` (with out-of-order resolution, cycle detection, and cross-package visibility) and block-scoped local `const` in [const.go](../internal/types/const.go), with compile-time overflow/div-by-zero/shift/range checking and literal folding in [ir.go](../internal/ir/ir.go) so constants work identically on host and GPU (and feed directly into GPU affine independence proofs). Verified across host, modules, formatter, and CUDA in [const_infer_test.go](../cmd/trux/const_infer_test.go).
- [x] LANG-05. Add compound assignments and range loops. Test evaluation order and collection mutation during iteration.

Compound assignments read the target once before evaluating the right operand. Range loops capture the initial bound or keys and read values as they go. [Host and CUDA tests](../cmd/trux/range_test.go) cover evaluation order, list growth, map mutation, checked arithmetic and integer ranges in kernels. See the [range example](../examples/range.tx).

- [x] LANG-06. Add list removal, capacity inspection and reservation. Define how existing aliases observe growth and removal.

We added `cap(list)`, `reserve(list, minCap)`, `remove(list, index)`, and `pop(list)` across the type checker, contracts, typed IR, arena memory analysis, C codegen, runtime, proof checker (`internal/verify`), and LSP. List handles share `{data, len, cap, arena}`, so growth and removal are immediately visible through all handle aliases and `mut` parameters; slice views (`xs[:]`) reject concurrent growth or removal while live in the proof pass; and range loops stop cleanly if a list shrinks during iteration. Specified in [SPECS.md](SPECS.md#collections) and [collections.md](../website/content/docs/guide/collections.md#lists), and verified end-to-end (proven execution, dynamic elements, alias propagation, range shrink, compile/proof errors, and runtime traps) in [list_ops_test.go](../cmd/trux/list_ops_test.go) and [verify_test.go](../internal/verify/verify_test.go).
- [x] LANG-07. Add enums and switch statements. Specify how the compiler handles missing cases.

We added nominal enum declarations (`type Name enum { ... }` / `pub type Name enum { ... }`) and `switch` / `case` / `default` statements across the lexer, parser, formatter, module loader, type checker, contracts, typed IR, arena memory analysis, C/CUDA codegen, proof checker (`internal/verify`), and LSP. Enum switches enforce compile-time exhaustiveness unless `default:` is present and list every missing variant; duplicate constant cases and duplicate `default:` clauses are rejected; non-enum switches (`int`, `int32`, `uint8`, `uint32`, `bool`, `string`) skip when no case matches and no `default:` is present; and exhaustive switches participate in return-path analysis and path-sensitive proof checking. Specified in [SPECS.md](SPECS.md#enums-and-switch-statements) and verified across host proofs, multi-module imports, scrutinee evaluation order, loop control, CUDA kernels on GTX 1660, and error cases in [enum_switch_test.go](../cmd/trux/enum_switch_test.go) and [verify_test.go](../internal/verify/verify_test.go).
- [x] LANG-08. Add deferred cleanup and define ordering on early returns and errors.

We added `defer call(args...)` across the lexer, parser, module loader, type checker, typed IR, arena memory analysis, C codegen, proof checker (`internal/verify`), and LSP. Arguments are evaluated at `defer` time and stored in the function frame; on any `return` (including early returns and non-nil `error` returns), return values are evaluated and copied to the result arena first, then all reached deferred calls run in strict LIFO order while the frame arena is live before frame deinitialization; loops containing `defer` disable frame rewinding; and fatal runtime traps exit immediately without running defers. Specified in [SPECS.md](SPECS.md#deferred-cleanup-defer) and verified across proven LIFO execution, early returns, error-return file cleanup, loop defers, GPU `defer gpu.free` on GTX 1660, and error diagnostics in [defer_test.go](../cmd/trux/defer_test.go) and [verify_test.go](../internal/verify/verify_test.go).

### Standard library

- [x] LIB-01. Add string splitting, joining, trimming, replacement and the builder from MEM-04.

We expanded the `strings` package alongside the `MEM-04` builder (`builder`, `append`, `build`, `len`, `reset`) with `split`, `join`, `trim`, `trimLeft`, `trimRight`, `trimChars`, `trimPrefix`, `trimSuffix`, `replace`, `replaceAll`, `hasPrefix`, `hasSuffix`, `index`, `count`, `toLower`, `toUpper`, and `repeat` across `internal/stdlib`, `internal/types`, `internal/ir/memory.go`, `internal/runtime/c/rt_strings.go`, `internal/codegen/c`, and `internal/verify/builder.go`. All returned strings and split lists allocate directly into the target arena without quadratic copies, and the proof checker evaluates known-text calls exactly and preserves length bounds on symbolic inputs while rejecting negative `repeat` counts. Documented in [SPECS.md](SPECS.md#strings) and verified end-to-end in [strings_lib_test.go](../cmd/trux/strings_lib_test.go).
- [x] LIB-02. Add numeric parsing, conversion to strings and formatted output. Replace handwritten parsing and timing code in the examples.

We added the `strconv` (`parseInt`, `parseIntBase`, `parseFloat`, `parseBool`, `formatInt`, `formatIntBase`, `formatFloat`, `formatBool`) and `fmt` (`sprintf`, `printf`, `println` with compile-time literal format-string checking and a safe typed C formatter) standard packages across `internal/stdlib`, `internal/types`, `internal/ir`, `internal/runtime/c/rt_fmt.go`, `internal/codegen/c`, and `internal/verify/strconv.go`. We replaced the handwritten `findDigit`/`parseTokens` parser and `printRatio` padding in [tiny_transformer/main.tx](../examples/projects/tiny_transformer/main.tx) and the manual millisecond zero-padding in [gpu_matrix_multiply.tx](../examples/gpu_matrix_multiply.tx), [performance_stencil.tx](../examples/performance_stencil.tx), [performance_cnn.tx](../examples/performance_cnn.tx), and [rotate_image/main.tx](../examples/projects/rotate_image/main.tx), verifying all 5 examples with `trux verify` and running `tiny_transformer` on the GTX 1660. Documented in [SPECS.md](SPECS.md#numeric-conversions-strconv-and-formatted-output-fmt) and verified end-to-end in [strconv_fmt_test.go](../cmd/trux/strconv_fmt_test.go).
- [x] LIB-03. Add command-line arguments, process exit codes and a consistent interface for environment access.

We added the `os` standard library package with `os.args() list[string]`, `os.exit(code int)`, `os.env() map[string]string`, `os.getenv(key string) string`, and `os.lookupEnv(key string) (string, bool)` across `internal/stdlib`, `internal/types`, `internal/ir`, `internal/runtime/c/rt_io.go`, `internal/codegen/c`, and `internal/verify`. Programs that call `os.args()` emit `int main(int argc, char** argv)` (keeping `int main(void)` for all other programs); `os.env`, `os.getenv`, `os.lookupEnv`, and `io.env` share the same `.env`-overlaid environment snapshot; and `trux run <file.tx> [-- args...]` forwards CLI arguments and propagates non-zero exit codes from `main()` and `os.exit`. Documented in [SPECS.md](SPECS.md#process-arguments-and-environment-os) and verified end-to-end in [os_lib_test.go](../cmd/trux/os_lib_test.go).
- [x] LIB-04. Add byte buffers, binary encoding, hexadecimal and Base64 conversion.

We added the `bytes` standard library package operating on `list[uint8]` across `internal/stdlib`, `internal/types/bytes.go`, `internal/ir`, `internal/runtime/c/rt_bytes.go`, `internal/codegen/c`, and `internal/verify/bytes.go`. It provides string/byte buffer conversion and equality (`fromString`, `toString`, `appendString`, `appendBytes`, `equal`), little- and big-endian binary writers and checked `(T, error)` readers for `uint32`, `int32`, `int64`, `float32`, and `float64`, lowercase/case-insensitive hex (`hexEncode`, `hexDecode`), standard RFC 4648 padded Base64 (`base64Encode`, `base64Decode`), and unpadded URL-safe Base64 (`base64URLEncode`, `base64URLDecode`), with mutability and live-view proof enforcement. Documented in [SPECS.md](SPECS.md#byte-buffers-binary-encoding-hex-and-base64-bytes) and verified end-to-end in [bytes_lib_test.go](../cmd/trux/bytes_lib_test.go).
- [x] LIB-05. Add sorting, searching and reproducible random generation.

We added the `sort` and `rand` standard library packages across `internal/stdlib`, `internal/modules`, `internal/types/sort_rand.go`, `internal/ir`, `internal/runtime/c/rt_sort_rand.go`, `internal/codegen/c`, and `internal/verify/sort_rand.go`. `sort` provides deterministic stable mergesort (`ints`, `floats` with total NaN ordering, `strings`), in-place `reverse*`, `isSorted*`, lower-bound `search*`, and exact `(index, found)` `binarySearch*` over `list[T]`, `[]T`, and `[N]T`, preserving element interval bounds across permutations in the proof checker. `rand` provides an arena-owned deterministic SplitMix64-seeded Xoshiro256** generator (`rand.new`, `nextInt`, unbiased `intn`, unbiased `intRange`, `nextFloat`, and Fisher-Yates `shuffle*`), with proof-checked positive/non-empty range bounds. Documented in [SPECS.md](SPECS.md#sorting-searching-and-reproducible-randomness-sort-and-rand) and verified end-to-end in [sort_rand_lib_test.go](../cmd/trux/sort_rand_lib_test.go).
- [x] LIB-06. Extend the test runner with benchmarks and richer assertions.

We added the `testing` standard library package (`assertEq`, `assertNe`, `assertApprox`, `assertTrue`, `assertFalse`, `assertNil`, `assertErr`, `assertContains`) reporting structured `got`/`want`/`diff`/`at file:line:col` failure diagnostics while verifying argument safety, and extended `trux test` in [cmd/trux/test.go](../cmd/trux/test.go) and [internal/codegen/c/c.go](../internal/codegen/c/c.go) with `func bench*()` benchmarks (`--bench`, `--bench-only`, `--bench-time`, `--bench-iters`) that verify benchmark bodies, rewind a frame arena per iteration, and report iterations, `ns/op`, and `ops/s`. Documented in [SPECS.md](SPECS.md#test-runner-benchmarks-and-assertions-testing) and verified end-to-end in [testing_bench_test.go](../cmd/trux/testing_bench_test.go).
- [x] LIB-07. Add TCP, UDP and HTTP client support.

We added the `net` standard library package with an optional `trux_net_runtime.h` POSIX socket header ([net.go](../internal/runtime/c/net.go)) across `internal/stdlib`, `internal/modules`, `internal/types/net.go`, `internal/ir`, `internal/codegen/c`, `cmd/trux/compile.go`, and `internal/verify/net.go`. It provides TCP listeners and clients (`listenTcp`, `listenerPort`, `accept`, `dialTcp`, `setTimeoutMillis`, `write`, `writeString`, `read`, `readString`, `close`, `closeListener`), UDP sockets (`bindUdp`, `udpPort`, `udpSetTimeoutMillis`, `udpSendTo`, `udpRecv`, `closeUdp`), and an HTTP/1.1 client (`httpGet`, `httpPost`, `httpRequest`, `responseStatus`, `responseBody`, `responseHeader`, `responseHeaders`) supporting `Content-Length` and chunked transfer encoding, `defer`-based cleanup, and proof-checked port/timeout/read bounds. Documented in [SPECS.md](SPECS.md#networking-and-http-client-net) and verified against local loopback sockets and `httptest.NewServer` in [net_lib_test.go](../cmd/trux/net_lib_test.go).

## GPU programming and inference

### Phase 3. Make more workloads practical

Keep explicit device buffers, transfers, synchronization and automatic local cleanup. Preserve bounds checks, invalidated alias checks, read-only mounted weights and the HTTP worker's pinned workspaces and streams.

- [x] GPU-03. Benchmark the CNN and transformer with LANG-02. Measure accuracy and throughput separately.

We added [`make bench-precision`](../cmd/trux/precision_test.go) and recorded [two GTX 1660 runs](../benchmarks/precision/README.md). The `float32` transformer generated about 11% more tokens per second and matched all 108 tokens, but 7,536 of 7,540 logits exceeded the original `1e-9` tolerance. CNN throughput varied between runs, with maximum relative error of `8.87e-7`. Both examples retain `float64`. The benchmark uses backend fixtures because the tensor contracts still require `float64`.

- [x] GPU-04. Add device functions for reusable kernel logic and reject host-only operations in those functions.

We added [`device func`](SPECS.md#device-functions) for scalar calculations inside kernels and other device functions. The [verified example](../examples/gpu_device.tx) scales 257 elements on the GTX 1660. The [tests](../cmd/trux/device_test.go) cover host restrictions, nested CUDA calls, helper contracts, launch coverage and synchronization. Kernel proofs currently recognize helpers for pointwise scaling.

- [x] GPU-05. Add reductions for sum, maximum and argmax. Test partial blocks and define how argmax resolves ties.

We added [`gpu.sum`, `gpu.max` and `gpu.argmax`](SPECS.md#gpu-reductions) and a [verified example](../examples/gpu_reductions.tx). The lowest index wins a tie. [CUDA tests](../cmd/trux/reduce_test.go) cover all six numeric types, 65,537 inputs across three reduction passes, partial blocks, negative values, NaNs and empty sums.

- [x] GPU-06. Add shared memory and block synchronization. Verify partial blocks reach barriers correctly with a tiled matrix multiplication example.

We added [block-local arrays and barriers](SPECS.md#shared-memory-and-block-barriers). The [tiled matrix kernel](../examples/gpu_tiled.tx) matched the CPU at widths 1, 16, 17 and 35. [Regression tests](../cmd/trux/tiled_test.go) reject divergent barriers, missing padding and incorrect tile indices. NVIDIA Compute Sanitizer reported no synchronization, race or memory errors at width 35.

- [x] GPU-07. Add atomic operations for histograms and aggregation. Define their interaction with access tracking.

We added [atomic addition, minimum and maximum](SPECS.md#atomic-updates) with launch-wide tracking of mixed atomic and ordinary accesses. The [histogram example](../examples/gpu_histogram.tx) counts keys and sums weights across 513 lanes. [Tests](../cmd/trux/atomic_test.go) check bin bounds, aliasing, overflow across possible update orders and CUDA results.

- [x] GPU-08. Add buffer views and partial transfers. Update [launch alias checks](../internal/codegen/c/c.go#L1716) to recognize overlapping ranges before relying on different addresses.

[Buffer views](SPECS.md#buffer-views) compose offsets and preserve ownership and permissions. The [example](../examples/gpu_views.tx) uses one allocation for keys and counts. [CUDA tests](../cmd/trux/gpu_safety_test.go) exercise disjoint and overlapping launches, bounds and expired views in debug and optimized builds.

- [x] GPU-09. Expose general-purpose streams and GPU events. Test transfer ordering, cleanup and kernel timing outside HTTP handlers.

The [streams example](../examples/gpu_streams.tx) transfers keys and times a histogram outside HTTP. [Runtime tests](../internal/runtime/c/gpu_test.go) check cross-stream dependencies through views and repeat cleanup across host calls.

- [x] GPU-10. Measure reusable device allocations and tracking buffers. Bound retained memory and verify freed handles stay invalid when an address is reused.

[Two bounded pools](GPU.md#reusing-device-memory) reuse exact-size blocks on the same stream. [Tests](../internal/runtime/c/gpu_test.go) force address reuse, check stale views and verify that the tracking words are cleared. On the GTX 1660, the [64 KiB benchmark](../benchmarks/runtime/reuse.cu) measured 1,581 ns before and 46 ns after for allocation and release. Tracking setup and release went from 3,124 ns to 2,082 ns. These are medians of seven alternating runs pinned to CPU 0, with 100 warmups and 2,000 operations per sample. Run `python3 benchmarks/runtime/measure.py --gpu` for the current measurements.

- [x] GPU-11. Build a tensor package with shapes, views and matrix operations on top of the buffer API.

The [tensor package](SPECS.md#tensor-operations) adds contiguous shapes, leading-axis views, addition, transposition and matrix multiplication. [Tests](../cmd/trux/gpu_tensor_test.go) cover nested aliases, shape mismatches, and execution in both floating-point widths.

- [x] GPU-12. Revisit multiple GPUs when a workload needs them.

**Deferred after review.** The largest local model is 62 MiB and the transformer is 3.4 MiB. The examples fit on one 6 GiB GTX 1660. There is no workload here requiring a second GPU and only one device available for tests. Reopen this item when a model exceeds one device’s memory or a throughput target requires parallel devices. Trux still targets one GPU.

### Transformer generation

The [transformer example](../examples/projects/tiny_transformer/README.md) keeps a full CPU and GPU reference path alongside cached GPU inference.

- [x] MODEL-01. Keep full logits for reference validation. For inference, run argmax and token updates on the device, then download generated tokens. Count transfers and check token equality.

The [device generation loop](../examples/projects/tiny_transformer/main.tx) keeps token selection and context updates on the GPU. The reference run matched all 108 tokens and all 7,540 logits within `1e-9`. Inference recorded one prompt upload and one token download. [Tests](../cmd/trux/generation_test.go) check a single step, context rollover and malformed launches.

- [x] MODEL-02. Add a key/value cache for attention. Compare cached and uncached logits, including when the context window fills. Measure prefill and time per generated token separately.

The [key/value cache](../examples/projects/tiny_transformer/main.tx) reuses earlier rows until a shift changes their absolute positions. On the GTX 1660, all 7,020 cached generation logits matched the uncached run within `1e-9`. The same check passed for 260 values across a context rollover. One run measured 1,478 µs for prefill and 2,095 µs per subsequent token.

## Larger applications

### Phase 4. Libraries and tooling

- [x] APP-01. Design C interoperability with explicit rules for ownership, borrowed buffers, resource cleanup and error handling. Demonstrate a small native library binding.

The [C adapter interface](SPECS.md#native-c-adapters) passes scalars by value and borrows strings and numeric slices for one call. The [native example](../examples/projects/native_stats/main.tx) uses `strtod` and `memchr`. [Tests](../cmd/trux/ffi_test.go) cover adapter signatures, empty input and failure paths.

- [x] APP-02. Add generics for reusable collections and algorithms.

[Generic host functions](SPECS.md#generic-functions) specialize explicit type arguments before type checking and verification. [Examples](../examples/generic.tx) cover nested calls, slices and numeric comparisons. [Tests](../cmd/trux/generic_test.go) also use a public function with two type parameters.

- [x] APP-03. Add struct methods and evaluate interfaces against concrete library examples.

[Struct methods](SPECS.md#struct-methods) use static receiver resolution, including across package boundaries. The [price example](../examples/methods.tx) checks a contract on the receiver and quantity. [Tests](../cmd/trux/method_test.go) cover visibility and same-name methods on different types.

**Interface decision.** The [scorebook](../examples/projects/scorebook/scores.tx) needs one concrete summary type. Its grading policy can vary through a function argument. A string builder and a SQLite statement both accumulate state, but only the statement requires explicit resource cleanup. Treating them as interchangeable would hide a lifetime requirement. Defer runtime interfaces until two concrete implementations need the same operations and ownership rules at a common call site.

- [x] APP-04. Add function values for callbacks and reusable algorithms.

[Function values](SPECS.md#function-values) let one [score counter](../examples/callbacks.tx) apply two grading policies. [Tests](../cmd/trux/callback_test.go) cover imported functions, deferred calls, signature mismatches and callback preconditions.

- [x] APP-05. Simplify error propagation while preserving explicit error handling and deferred cleanup.

[Explicit propagation](SPECS.md#propagating-an-error) handles both fallible values and error-only calls. The [score example](../examples/try.tx) verifies its failure result. [Tests](../cmd/trux/try_test.go) check early returns, cleanup order and invalid contracts.

- [x] APP-06. Define package manifests, dependency resolution and recursive directory packages.

[Local manifests](MODULES.md) resolve direct dependencies and directory imports recursively. The [gradebook](../examples/projects/gradebook/main.tx) loads a split package and a second module. [Tests](../internal/modules/manifest_test.go) cover cycles, boundary errors and unsaved sources.

- [x] APP-07. Add separate compilation and test incremental rebuilds across packages.

[Separate host compilation](MODULES.md#separate-compilation) reuses verified package objects. A [three-package build](../cmd/trux/packages_test.go) compiled three objects initially, zero on a repeat, one after changing a body and three after changing the shared declarations. A failed proof stopped the build before reuse. The [sanitizer suite](../benchmarks/runtime/sanitize.sh) also compiles and links the gradebook as three C files.

We can defer garbage collection, reference counting, a user-facing borrow checker, an LLVM migration, custom CPU or GPU compilers, a general concurrency scheduler and additional GPU backends. Revisit these choices when a measured workload or a language requirement justifies the added complexity.

## Verification baseline

On December 19, 2026, the full Go suite, compiler build, all 36 [sanitizer checks](../benchmarks/runtime/sanitize.sh), benchmarks and tiny transformer passed. Run these commands from the repository root.

```sh
go test -count=1 ./...
make build
./benchmarks/runtime/sanitize.sh
make bench
(cd examples/projects/tiny_transformer && ../../../bin/trux run main.tx)
```

These timings come from one run on a shared NVIDIA GeForce GTX 1660. The [original review](#original-engineering-review) retains the December 18 measurements.

| Workload | CPU | GPU | CPU time / GPU time |
| --- | ---: | ---: | ---: |
| Matrix multiplication | 146 ms | 162 ms | 0.90x |
| Jacobi stencil | 1,993 ms | 200 ms | 9.97x |
| Four-layer CNN | 7,538 ms | 380 ms | 19.84x |
| Transformer generation | 2,592.75 ms | 466.49 ms | 5.56x |
| Transformer prefill | 46.85 ms | 8.49 ms | 5.52x |

The integer workload took 8.64 ms and returned checksum `496477`. Matrix, stencil and CNN reported zero mismatches. Their GPU times include setup and transfers. With buffers already on the GPU, ten matrix launches averaged 7.95 ms each.

The transformer matched the reference tokens and text. All 7,540 GPU values were within `1e-9` of the reference. All 7,020 cached values matched the uncached GPU results within the same tolerance. Inference used one upload and one download.

### GPU comparison program

Run [`compare.tx`](../compare.tx) from the repository root after `make build`.

```sh
./bin/trux run compare.tx
```

Even rounds use `dst[i] = i` and odd rounds use `dst[i + base] = i` with `base = 0`. Each round starts with an incorrect value in every cell. The timer covers 100 launches and one synchronization. The program then downloads and checks all 1,048,576 outputs.

All eight rounds passed on the GTX 1660. The program reports the median of four round averages for each kernel, in whole nanoseconds per launch.

| Store | Round averages (ns/launch) | Median (ns/launch) |
| --- | --- | ---: |
| Direct | 64,851, 79,126, 101,300, 56,027 | 71,988 |
| Offset | 57,084, 104,679, 66,862, 72,677 | 69,769 |

The difference between medians was smaller than the variation between rounds for either kernel. Running `./bin/trux run --explain-gpu compare.tx` confirmed that the compiler proved both kernels write distinct elements without runtime guards.

---

## Original engineering review

The following is the full review of commit `3cdfc96` from December 18, 2026. Its references to current behavior apply to that revision. Only the relative link paths have been adjusted for this file. Record updates in the [active tracker](#how-to-use-this-tracker).

---

I've reviewed the compiler, the generated C, the memory runtime, the CUDA backend, and the language specification. I also ran the test suite, sanitizers, GPU benchmarks, and some additional programs to test memory behavior.

**My opinion is that Trux has a good foundation, but I would prioritize memory correctness and predictable performance before expanding the language significantly.**

The GPU implementation is already more capable than I expected.

| Area | Assessment |
|---|---|
| Compiler architecture | Very good |
| Language fundamentals | Good |
| Memory model design | Good |
| Memory correctness | Needs work |
| Memory efficiency | Needs work |
| GPU programming experience | Very good |
| GPU performance potential | Significant room for improvement |
| Standard library | Still limited |
| Production readiness | Early |

## 1. Is the way we manage memory in C correct?

**The architectural decision is correct. The implementation still has correctness problems.**

I would keep the arena-based memory model. I wouldn't introduce a garbage collector or reference counting at this point.

Today, Trux effectively has three allocation destinations.

| Arena | Lifetime | Purpose |
|---|---|---|
| Durable | Program or context lifetime | Long-lived allocations |
| Frame | Function lifetime | Temporary allocations |
| Result | Controlled by the caller | Values escaping a function |

Combined with borrowing, `mut`, `clone`, and automatic loop rewinding, this is a good design for a language targeting native performance, HTTP servers, and numerical computing.

I particularly like that the compiler handles these decisions without requiring developers to explicitly manage allocations.

However, I found three concrete problems.

### 🔴 Problem 1 — Pointers can outlive local variables

I compiled this program with the current Trux compiler.

```go
package main

func main() int {
  let p *int = nil

  if true {
    let x int = 42
    p = &x
  }

  print(*p)
  return 0
}
```

| Expected | Actual |
|---|---|
| `42` or a compilation error | `0` |

The compiler accepts the program and generates a C pointer to a variable whose lifetime ends when the `if` block finishes.

Dereferencing it afterward produces undefined behavior.

The relevant implementation is in [c.go, line 2518](../internal/codegen/c/c.go#L2518).

This is particularly important because Trux already handles returning the address of a local variable by copying its value into the result arena. The same lifetime reasoning needs to cover nested scopes.

**What I would implement**

- Escape analysis for addressable local variables.
- Promotion of escaping variables into an appropriate arena.
- Compile-time rejection when the compiler cannot guarantee a valid lifetime.
- Regression tests covering nested blocks, loops, structs, and pointers.

This is my highest-priority finding.

### 🟠 Problem 2 — Small changes to a program can dramatically increase memory usage

Consider this program.

```go
type State struct {
  total int
}

func main() int {
  let s State = State{total: 0}

  for let i int = 0; i < 128; i = i + 1 {
    let x []int = make([]int, 131072)
    x[i] = i
    s.total = s.total + x[i]
  }

  print(s.total)
  return 0
}
```

Each iteration allocates approximately 1 MiB of temporary memory.

I tested two versions of the same program.

| Implementation | Peak resident memory |
|---|---:|
| `total = total + x[i]` | 2.2 MiB |
| `s.total = s.total + x[i]` | 128.9 MiB |

Both produced the correct result.

The difference is approximately **60 times more memory** for updating a struct field.

The reason is in [c.go, line 334](../internal/codegen/c/c.go#L334).

```go
case *ir.FieldAssignStmt, *ir.DerefAssignStmt:
    return true
```

The compiler conservatively assumes that any field assignment could cause temporary memory to escape. Consequently, it disables arena rewinding for that loop.

In this case, the assigned value is an integer. No allocation escapes.

The memory is eventually reclaimed when the function returns, but this behavior becomes problematic in long-running functions.

**What I would implement**

A more precise escape analysis that distinguishes scalar assignments from assignments containing references to dynamic memory.

### 🟠 Problem 3 — String concatenation has quadratic memory consumption

I tested the following pattern.

```go
let result string = ""

for let i int = 0; i < n; i = i + 1 {
  result = result + "x"
}
```

These are the actual measurements.

| Final string length | Peak resident memory |
|---:|---:|
| 4,000 | 8.8 MiB |
| 8,000 | 31.5 MiB |
| 16,000 | 123.1 MiB |

A 16 KB string consumed approximately **123 MB of process memory**.

Every concatenation allocates a new string, copies the previous contents, and retains the previous allocation until the arena is released.

See [rt.go, line 927](../internal/runtime/c/rt.go#L927).

This pattern already exists in [the tiny transformer example](../examples/projects/tiny_transformer/main.tx#L709).

I would introduce a standard string builder.

```go
import "strings"

let builder strings.Builder = strings.builder()

for let i int = 0; i < n; i = i + 1 {
  strings.append(&builder, "x")
}

let result string = strings.build(&builder)
```

This proposed API could use geometric capacity growth and produce the final immutable string once.

### Other memory improvements

I would also address these areas.

| Improvement | Reason |
|---|---|
| Bound the arena chunk pool | Prevent occasional large allocations from permanently increasing retained memory for a context |
| Improve result allocation | Avoid unnecessary deep copies when returning collections |
| Track allocation statistics | Make memory behavior observable |
| Define deep-copy semantics for cyclic structures | Recursive pointer graphs need explicit handling |
| Improve durable allocation lifetimes | Repeated mutations can retain obsolete allocations |
| Add memory regression tests | Detect unexpected growth automatically |
| Reconcile memory documentation | The guide and arena specification currently disagree about returning `&localVar` |

One architectural improvement would be to move lifetime decisions into a dedicated compiler analysis phase.

Today, a significant amount of memory reasoning happens inside the C code generator.

I would prefer this pipeline.

```text
Source
  ↓
Parser
  ↓
Type checker
  ↓
Typed IR
  ↓
Ownership and lifetime analysis
  ↓
Allocation planning
  ↓
Optimization
  ↓
C / CUDA generation
```

The backend would receive explicit information about where each allocation belongs and when it can be reclaimed.

That would make the memory model easier to verify and maintain.

---

## 2. Is the way we use the GPU good enough?

**Yes, for the current scope of Trux.** It is already useful for real numerical workloads and small machine learning models.

I ran the existing benchmarks on the available NVIDIA GeForce GTX 1660.

### Actual benchmark results

| Workload | CPU | GPU | Speedup |
|---|---:|---:|---:|
| Matrix multiplication | 146 ms | 145 ms | 1.01× |
| Jacobi stencil | 1,643 ms | 197 ms | 8.34× |
| Four-layer CNN | 8,005 ms | 393 ms | 20.37× |
| Transformer generation | 2,700 ms | 512 ms | 5.27× |
| Transformer prefill | 48.3 ms | 5.9 ms | 8.19× |

All correctness checks passed. The transformer matched the reference tokens and all 7,540 checked GPU values were within the expected tolerance.

These are individual local runs, so treat them as directional measurements.

The matrix multiplication result is interesting. With the data already allocated on the GPU, its average warm execution time was **6.3 ms per launch**, compared with 146 ms on the CPU. Initialization and transfers dominated the first measurement.

### What Trux gets right

I really like the current programming model.

```go
kernel func add(
  i int,
  a gpu.Buffer[float],
  b gpu.Buffer[float],
  out gpu.Buffer[float]
) {
  out[i] = a[i] + b[i]
}
```

```go
let da gpu.Buffer[float] = gpu.from(a)
let db gpu.Buffer[float] = gpu.from(b)
let dc gpu.Buffer[float] = gpu.alloc(n)

gpu.launch1d(add, n, da, db, dc)

gpu.to(dc, result)
```

The language makes several useful properties explicit.

- Where memory lives.
- When data moves between the CPU and GPU.
- Which code executes on the GPU.
- Which buffers can be reused.
- When synchronization occurs.

The implementation also already includes:

- Automatic GPU buffer cleanup.
- Detection of invalidated buffer aliases.
- Bounds checking.
- GPU race detection and compiler optimizations for independent accesses.
- Resident model weights.
- Pinned host memory for HTTP worker workspaces.
- CUDA streams for HTTP workers.
- Asynchronous HTTP request completion.

That is a substantial foundation.

### 🔴 GPU limitation 1 — Missing numeric types

This is probably the biggest limitation for numerical computing.

Currently, the runtime represents GPU buffers using these types.

```cpp
typedef rt_gpu_buffer<int64_t> rt_gpu_buffer_int;
typedef rt_gpu_buffer<double> rt_gpu_buffer_float;
```

See [rt.go, line 1703](../internal/runtime/c/rt.go#L1703).

Every floating-point value uses 64 bits. Every integer uses 64 bits.

I would prioritize adding these types.

| Type | Use |
|---|---|
| `int32` | GPU indices and compact integer data |
| `int64` | Large integers |
| `uint8` | Images, bytes, binary files |
| `uint32` | Bitwise operations and binary protocols |
| `float32` | General GPU computing and machine learning |
| `float64` | High-precision numerical computing |
| `float16` | Future machine learning workloads |

Preserve the existing `int` and `float` semantics for backward compatibility.

A future GPU kernel could look like this.

```go
kernel func add(
  i int,
  a gpu.Buffer[float32],
  b gpu.Buffer[float32],
  out gpu.Buffer[float32]
) {
  out[i] = a[i] + b[i]
}
```

For one million elements, a `float32` buffer would require 4 MB instead of 8 MB.

This would also make it possible to evaluate lower-precision GPU arithmetic on the existing CNN and transformer examples.

### 🟠 GPU limitation 2 — Race detection can be expensive

Trux has an interesting optimization that identifies independent GPU accesses and avoids runtime race tracking.

See [kernel.go](../internal/ir/kernel.go).

I benchmarked two kernels performing equivalent work.

```go
dst[i] = i
```

And:

```go
dst[i + base] = i
```

With `base` equal to zero.

The first kernel qualifies for the compiler's optimized path. The second requires runtime access tracking.

| Kernel | Approximate median time per launch |
|---|---:|
| Direct indexing | 55 µs |
| Offset indexing | 309 µs |

The benchmark used 1,048,576 elements and 100 launches per measurement, with output validation.

The second version was approximately **5.6× slower**. The measurement includes both the indexing difference and the runtime tracking overhead.

The runtime allocates an additional 64-bit tracking word per writable element when tracking is required, initializes it, and uses atomic operations to identify conflicting accesses.

I would keep the safety feature and improve the compiler's ability to prove independence.

Examples worth recognizing:

```go
out[i + offset]
out[i * stride]
out[row * width + col]
out[batch * size + i]
```

Each optimization needs the corresponding constraints on dimensions, strides, overflow, and aliases.

I would also add a compiler diagnostic explaining why a kernel requires runtime race tracking.

### 🟠 GPU limitation 3 — Missing GPU programming primitives

The current model works well when every GPU thread independently computes an output.

More sophisticated kernels need additional capabilities.

| Feature | Priority | Enables |
|---|---|---|
| `float32` | Critical | Efficient numerical workloads |
| Device functions | High | Reusable kernel logic |
| Shared memory | High | Tiled matrix multiplication and convolution |
| Block synchronization | High | Cooperative algorithms |
| Reductions | High | Sum, maximum, normalization, softmax |
| Atomic operations | High | Histograms and aggregation |
| Buffer views | High | Processing portions of resident buffers |
| General-purpose streams | Medium | Overlapping execution and transfers |
| GPU events | Medium | Accurate kernel timing |
| GPU memory pooling | Medium | Reducing repeated allocation overhead |
| Multiple GPU support | Low for now | Larger workloads |

I would start with device functions, reductions, and shared memory after introducing `float32`.

### GPU limitation 4 — Too much data movement in some examples

The transformer is a particularly good example of where to improve.

In [main.tx, lines 650–697](../examples/projects/tiny_transformer/main.tx#L650), generation repeatedly:

1. Executes the forward pass.
2. Synchronizes the GPU.
3. Downloads logits for the current sequence.
4. Computes `argmax` on the CPU.
5. Updates the token sequence.
6. Uploads tokens for the next forward pass.

For inference, I would aim for this instead.

```text
Upload model and prompt once
           ↓
      GPU forward
           ↓
       GPU argmax
           ↓
    GPU token update
           ↓
    Repeat generation
           ↓
 Download generated tokens
```

Adding a KV cache would also avoid recomputing the entire sequence for each generated token.

The existing full-logit downloads are useful for reference validation. I would retain that as a separate verification mode.

---

## 3. What is missing from the language?

I would divide the missing features into three groups.

### A. Features that would improve almost every Trux program

These would be my immediate language priorities.

| Feature | Example |
|---|---|
| Explicit numeric conversions | `float32(x)` |
| Constants | `const width int = 1024` |
| Type inference | `let count = 10` |
| Compound assignments | `total += value` |
| Range loops | `for value in values` |
| Enumerations | `type Status enum` |
| Switch statements | `switch status` |
| Deferred cleanup | `defer file.close()` |
| List removal | `remove(items, index)` |
| Collection capacity | `cap(items)` |
| Capacity reservation | `reserve(items, 1000)` |
| Command-line arguments | `os.args()` |
| String formatting | `fmt.format(...)` |
| String builder | `strings.Builder` |
| Byte arrays | `[]uint8` |

All syntax above is illustrative and proposed.

**Explicit conversions should come first.** Even the existing examples contain workarounds for their absence, including custom number parsing and timing formatting.

### B. Features that would improve larger applications

| Feature | Benefit |
|---|---|
| Methods on structs | More organized APIs |
| Generics | Reusable data structures and algorithms |
| Function values | Callbacks and reusable behavior |
| Interfaces | Library abstraction |
| Package manifest | Dependency management |
| Separate compilation | Faster builds |
| C interoperability | Access to existing native libraries |
| Error propagation syntax | Less repetitive error handling |
| Structured resource cleanup | Reliable file, database, and device lifetimes |

I would prioritize C interoperability particularly highly. Since Trux already compiles to C, a carefully designed foreign function interface could unlock a large ecosystem without requiring you to implement every library yourself.

It would need explicit ownership and lifetime rules at the boundary.

### C. Missing standard library capabilities

| Package | Capabilities |
|---|---|
| `strings` | Split, join, trim, replace, builder |
| `strconv` | Numeric parsing and formatting |
| `fmt` | Formatted strings |
| `os` | Arguments, environment, exit codes |
| `bytes` | Binary buffers and manipulation |
| `encoding` | Base64, hexadecimal, binary encoding |
| `sort` | Sorting and searching |
| `random` | Reproducible random generation |
| `testing` | Benchmarks and richer assertions |
| `net` | TCP, UDP, HTTP client |
| `tensor` | Shapes, views, matrix operations |
| `runtime` | Memory statistics and diagnostics |

For Trux specifically, I think a good tensor library would be more valuable in the near term than implementing every general-purpose language feature.

---

## 4. What I would improve in the compiler itself

The compiler has grown considerably. Some responsibilities should be separated before adding more language features.

For example, [internal/codegen/c/c.go](../internal/codegen/c/c.go) contains more than 4,500 lines and handles allocation decisions, loop analysis, expression ordering, cloning, CPU generation, CUDA generation, and GPU launch optimization.

I would gradually move toward this structure.

```text
internal/
  analysis/
    ownership.go
    escape.go
    lifetime.go
    alias.go
    kernel.go

  optimization/
    constantfold.go
    bounds.go
    allocation.go

  ir/
    ir.go
    lower.go

  codegen/
    c/
      functions.go
      expressions.go
      collections.go
      memory.go

    cuda/
      kernels.go
      launch.go
      safety.go

  runtime/
    c/
      arena.go
      strings.go
      collections.go
      maps.go

    cuda/
      buffers.go
      streams.go
      workspace.go
```

The important change is giving ownership, lifetime, and optimization decisions a dedicated representation that can be tested independently of the emitted C.

I would also introduce compiler diagnostics such as:

```bash
trux build --explain-memory main.tx
trux build --explain-gpu main.tx
trux run --memory-stats main.tx
```

For example, a proposed memory diagnostic could produce:

```text
main.tx:12
  Allocation: []int
  Destination: function frame
  Loop rewind: disabled
  Reason: possible escape through struct assignment

main.tx:28
  Allocation: string
  Destination: result arena
  Copy required: no
```

This would be especially valuable given Trux's educational goals.

---

## 5. My recommended roadmap

### Phase 1 — Make memory predictable

- [ ] Fix block-local pointer lifetime handling.
- [ ] Improve loop escape analysis.
- [ ] Implement a string builder.
- [ ] Bound arena chunk retention.
- [ ] Add memory allocation diagnostics.
- [ ] Expand sanitizer and peak-memory regression tests.
- [ ] Define pointer identity and deep-copy semantics.

### Phase 2 — Improve everyday programming

- [ ] Explicit numeric conversions.
- [ ] `int32`, `uint8`, `float32`, and related numeric types.
- [ ] Constants.
- [ ] Compound assignment.
- [ ] String manipulation and formatting.
- [ ] List removal and capacity management.
- [ ] Command-line arguments.
- [ ] Range loops.

### Phase 3 — Strengthen GPU computing

- [ ] Native `float32` buffers and kernels.
- [ ] GPU device functions.
- [ ] Buffer views.
- [ ] GPU reductions.
- [ ] Shared memory and block synchronization.
- [ ] Better race-analysis optimizations.
- [ ] GPU allocation pooling and profiling.
- [ ] Tensor library.

### Phase 4 — Support larger applications

- [ ] C interoperability.
- [ ] Generics.
- [ ] Methods.
- [ ] Enums.
- [ ] Function values.
- [ ] Package management.
- [ ] Separate compilation.

---

## 6. What I would avoid implementing right now

- Garbage collection.
- A custom CPU machine-code backend.
- LLVM migration.
- A custom GPU compiler replacing CUDA.
- A complex borrow checker exposed through lifetime annotations.
- A general-purpose concurrency scheduler.
- Multiple GPU backends before the CUDA model stabilizes.

The current architecture gives you a good amount of functionality with relatively little infrastructure. I would preserve that advantage.

---

## 7. Verification performed

| Check | Result |
|---|---|
| Full Go test suite | Passed |
| 13 generated C programs with ASan and UBSan | Passed |
| GPU matrix multiplication | Passed |
| GPU stencil | Passed |
| GPU CNN | Passed |
| Transformer reference validation | Passed |
| Additional block-local pointer test | **Failed** |
| Additional loop memory test | **Excessive retention** |
| Additional string memory test | **Quadratic growth** |
| GPU indexing performance comparison | **Significant overhead measured** |

I didn't modify the repository. The additional test programs and benchmarks were compiled in a temporary directory. This was a targeted engineering review, and it does not establish correctness for every language feature or workload.

## My overall recommendation

I think Trux has an opportunity to develop a distinctive identity as **a small, statically typed language for native applications, numerical computing, and GPU-backed services, with predictable memory management.**

The existing HTTP, CUDA, model-loading, and arena infrastructure already support that direction.

If I were choosing the next five investments, in order, they would be:

1. **Memory lifetime correctness.**
2. **Predictable allocation and reclamation.**
3. **Numeric types and explicit conversions.**
4. **GPU performance primitives.**
5. **A more complete standard library.**

I would keep the C backend, keep CUDA, and keep arenas. Those are sound architectural choices. The biggest opportunity now is making their behavior consistently correct, efficient, and understandable to the programmer.
