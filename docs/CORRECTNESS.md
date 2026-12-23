# Correctness guarantees in Trux

**Trux requires proof before generating C.** For every input that satisfies the preconditions, a proven returning function terminates normally, avoids modeled traps and satisfies its declared postconditions under the typed IR rules.

## Try the verifier

From the repository root, run the following commands with Go and a C11 compiler. The proof runs in Go before C generation. Lean is optional and used only in the [separate experiment](#the-experiment).

```sh
go build -o bin/trux ./cmd/trux
./bin/trux verify --all examples/projects/verified_scores/main.tx
./bin/trux build --verified -o scores examples/projects/verified_scores/main.tx
./scores
```

The [verified scores program](../examples/projects/verified_scores/main.tx) proves three contracts. The first covers every signed 64-bit score. The second proves that adding five points to a score between 0 and 100 cannot overflow and that the result stays capped at 100. The third proves that `main` returns zero.

Every loaded function needs a proven postcondition, including unused helpers, imports, kernels and `main`. Service entry points use `serving` to specify ongoing operation. The entry point cannot have preconditions. The compiler checks formatting on the same source snapshot it lowers to typed IR. Missing, disproven and inconclusive proofs stop `verify`, `build`, `run`, `emit-c` and `test` before C generation. Test functions and the generated harness get an implicit zero exit status contract. All their assertions must hold. The compatibility flags `--all` and `--verified` default to true and cannot disable verification.

Use `trux verify --json main.tx` for a per-function report without generating C. A successful build replaces the executable only after compilation succeeds.

## Verify a collection index

You can prove indexed reads and writes on a list or slice of scalar values without declaring a maximum length. The caller must prove both bounds because Trux uses signed indices. The postcondition checks that the function returns the element at that index.

```trux
func at(values list[int], i int) int
  requires i >= 0 && i < len(values)
  ensures result == values[i]
{
  return values[i]
}
```

If the caller accepts any integer, it can return early when `i < 0` or `i >= len(values)`. On the remaining path Trux can prove the call to `at`. A check against another list's length does not establish this bound. After removing an element, check the index against the new length.

For a mutable parameter, the postcondition refers to the collection on entry. In `replace`, the postcondition checks the value we return. The assertion checks the new value in the list.

```trux
func replace(mut values list[int], i int, next int) int
  requires i >= 0 && i < len(values)
  ensures result == values[i]
{
  let previous = values[i]
  values[i] = next
  assert(values[i] == next, "stored value")
  return previous
}
```

Use one leading `mut` parameter. An indexed write preserves the length. For `pop`, prove the list is nonempty. For `remove`, prove the index is valid. When a function appends, Trux also checks growth with the caller's storage. The verifier models list storage up to 2³⁰ elements, so an external list of unknown size may need a guard before it can grow.

A fixed-size array can also take an index that the caller chooses at runtime. Trux checks the write for every valid index. If we read `xs[i]` again, we get the value we just stored. A later write to `xs[j]` can change that result unless we can prove the indices are different.

```trux
func set(mut xs [5]int, i int, value int) int
  requires i >= 0 && i < len(xs)
  ensures result == value
{
  xs[i] = value
  return xs[i]
}
```

For a nested array, prove each index in order. In a `[2][3]int` grid, the valid rows are 0 and 1. The valid columns are 0, 1 and 2. The first clause makes it safe to evaluate `len(grid[row])` in the second clause.

```trux
func setCell(mut grid [2][3]int, row int, col int, value int) int
  requires row >= 0 && row < len(grid)
  requires col >= 0 && col < len(grid[row])
  ensures result == value
{
  grid[row][col] = value
  return grid[row][col]
}
```

Trux tracks the coordinates together. A later write to `grid[row][0]` leaves `grid[row][1]` unchanged, even when the row is unknown. If a live view can refer to a row being changed, the verifier can reject the write. These rules cover fixed arrays with scalar elements.

In a jagged collection, each row has its own length. Check the column against `len(rows[row])`. With row lengths 1, 2 and 0, column 1 is valid only in the second row. The empty row has no valid column.

```trux
func setJagged(mut rows list[list[int]], row int, col int, value int) int
  requires row >= 0 && row < len(rows)
  requires col >= 0 && col < len(rows[row])
  ensures result == value
{
  rows[row][col] = value
  return rows[row][col]
}
```

The same checks work for `[][]int`, `list[[]int]` and `[]list[int]`. Neither dimension needs a fixed upper bound. Writing a cell preserves the row length. After replacing a row, check its length again. Use independent rows because a write through a shared list or live row view can prevent a proof.

Run `./bin/trux verify examples/verified_index.tx` to check the [complete example](../examples/verified_index.tx). Change the upper bound to `i <= len(values)` and the proof fails because `values[len(values)]` is past the end.

## What the proof depends on

The verifier tracks signed 64-bit integers, booleans, byte lengths, string literals and finite binary64 values. It checks arithmetic, bounds, branches, assertions and function calls. Float operations round separately. Possible division by zero, overflow or a nonfinite result stops the proof.

**Loops and recursion.** Trux can check every iteration of a short loop. For longer loops, an inductive proof can track several scalar locals. Write an `invariant` for each fact that must survive an iteration. With a single counter, use a positive literal step toward the bound. Trux checks entry, preservation, progress and exit. It also recognizes some counted loops, including string builder appends and integer reductions. The integer benchmark checks every transition and charges the proof budget in batches of up to 8,192 operations.

Use multiple `decreases` clauses for counters that reset. Trux compares the values in declaration order. At each loop head that enters the body, all measures must be nonnegative. On each path, the first counter that changes must decrease by a positive integer literal. Later counters can reset. Use distinct local integers and write an invariant for each lower bound. The body can branch, update other scalar locals and check assertions. Each path must prove progress, including any update in the loop header.

```trux
let outer = 2
let inner = 3
for outer > 0
  invariant outer >= 0
  invariant inner >= 0
  decreases outer
  decreases inner
{
  if inner > 0 {
    inner -= 1
  } else {
    outer -= 1
    inner = 3
  }
}
```

Trux keeps exact counter values when the loop can fit the work budget. For longer loops, it can infer bounds for a nonnegative local counter that moves one step at a time toward a literal limit. The body can print values or assert facts about them. Trux submits the inferred bounds to the same checks as explicit invariants.

On small integer domains, recursive calls can use earlier proven cases. Direct and mutually recursive functions with matching integer parameters and an `int` or `bool` result can use the same ordering. For example, `walk(x, y - 1)` and `walk(x - 1, 10)` both make progress. Pass earlier parameters unchanged, subtract a positive literal from the first changed one and prove every new argument nonnegative. Each call must also meet its preconditions. Mutual induction requires direct calls. If a callback could participate in the cycle, Trux checks the possible targets and rejects unresolved recursion.

**Collections and memory.** Use `requires len(values) <= 10` and `requires allBetween(values, 0, 200)` to bound a sequence and its integer elements. Both endpoints are inclusive. Float collections take float endpoints. Trux can enumerate admitted lengths with symbolic elements. It tracks selected array and slice views, returned subslices, list growth, map entries, nested rows, clones and fresh heap records. The ordinary mutation rule allows one leading mutable collection or a live, exclusive reference to an integer record with a list field. Use a separate statement or bind the call result to a local. Postconditions refer to entry values. The caller also receives the updated storage, including changes visible through its views.

For several mutable arguments the proof requires disjoint local outputs and fixed collection lengths. Two returned integer lists use `result0` and `result1` in postconditions. Cloning a pointer graph preserves cycles and repeated references. The verifier also tracks fresh scalar collections in these records. A top-level conditional can reconnect local nodes. For branches made of field or indexed field stores, Trux can check the rest of the function separately on each graph. The proof follows nested pointers and tracks integer element writes through aliases, including previously created slices. Both paths must return.

**Input and output.** Operations such as `io.tryReadInt`, file reads and CSV parsing can fail. Check the error and validate lengths before indexing. Directory listings have unknown lengths. Check the length before indexing or removing an entry. An inductive loop cannot assume that the length stays fixed after a removal. Creating or removing a directory can fail, and later path queries can observe independent changes. TCP writes and UDP sends can report any byte count up to the payload length. If the TCP write error is `nil`, the runtime sent the full payload to the local socket. Failed TCP reads and UDP receives return empty data. A failed UDP send reports zero bytes. A failed TCP write can still send part of the payload. A successful write does not guarantee receipt by the peer. Trux tracks lifetimes for selected JSON and SQLite operations, including the obligation to finalize statements before closing the connection. A status contract such as `ensures result == 0 || result == 1` allows either outcome. It leaves the content of the output, the database and the reason for failure unspecified.

**Servers.** Use `ensures serving(8080)` on a server entry point. Trux checks the static route table, the listening port and a zero return on normal shutdown. A route must answer once or transfer its live request to a checked GPU continuation. Middleware returns zero to continue or one after answering. A failed startup model check may return status 1 before listening. The contract permits indefinite service. It makes no promise about availability, authentication policy or network delivery.

**CUDA.** Trux recognizes specific kernel bodies. Each launch must establish the shape, storage and arithmetic obligations for the operation. A kernel declaration alone cannot establish those facts for a particular caller.

| Contract | Property checked |
| --- | --- |
| `scales(data, factor)` | Each active lane multiplies its own element in a float buffer by a literal factor. |
| `gather(data, keys, out)` | Each lane writes `out[i] = data[keys[i]]`. The verifier checks integer keys against the input float view. The output must be disjoint from both inputs. Keys can repeat. |
| `pointwise(data, (data[i] + 1.0) * 2.0)` | The kernel stores the declared expression in its own lane. The checker matches the operation order and checks each intermediate value at launch. Supported expressions use float literals, reads of `data[i]`, negation and the four arithmetic operators. |
| `relu(data)` | A 1D kernel uses `if data[i] < 0.0 { data[i] = 0.0 }`. The launch must cover the entire initialized float buffer. |
| `matmul(a, b, out, n)` | Each output cell is the row by column dot product of two square integer matrices. |
| `jacobi(src, dst, width, height)` | Borders stay unchanged. Each interior cell is the truncated mean of the center and four neighbors. |
| `rotateRGB(src, dst, width, height, stride, turns)` | A clockwise rotation by zero through three quarter turns copies all three channels per pixel. |
| `conv3Relu(input, weights, output, width, height, inCh, outCh)` | A 3×3 convolution skips taps outside the image and clamps negative sums to zero. |

The host convolution requires `fitsConv3` with the same arguments. Input and weight magnitudes are at most 10⁶⁰. The input, weights and output must have lengths `width * height * inCh`, `9 * inCh * outCh` and `width * height * outCh` respectively. The output must be separate. The initializer uses `fitsRamp(values, step, limit)` for `0 < step <= limit <= 1` and `ramp(values, step, limit)` for a sequence starting at `step` and restarting when the next sum exceeds `limit`. These rules require the recognized loop forms. Trux compares entire grid computations by their operations, dimensions and input versions, and checks synchronization and release.

**Model inference.** Start `main` with `if !gpu.tryMount(path, layout) { return 1 }` using a literal path and layout. The verifier checks each declared layout separately. At runtime the loader checks names, types, shapes, finite ranges and declared integer counts before publishing tensors. A file must satisfy at least one complete layout. A successful build alone says nothing about the file that will be supplied.

| Operation | Proof obligation |
| --- | --- |
| `rbf` | A lane computes the exponential of the negative scaled squared distance. The scale is nonnegative. |
| `denseLayer` | Each output uses a bias and a complete row dot product, with optional ReLU. The host version requires `fitsDense`. |
| `embedding`, `normalizeRows` | Token and position lookups stay in bounds. Normalization uses a sum of squares and a strictly positive epsilon. |
| `projection`, `residual` | Weight offsets and row strides fit. A residual update needs an initialized destination. |
| `causalScores`, `causalSoftmax`, `weightedRows` | Each head reads only the initialized triangle. Each softmax prefix includes its maximum, so its denominator is at least one. |

The host attention operations take the lane count first and require `fitsTensor` over their parameters. A checked sequence of layers must establish the dimensions, disjoint outputs, finite intermediate values and initialized prefixes for every permitted row count. These rules assume binary64 operations with separate rounding, a correctly rounded square root and an exponential that maps nonpositive inputs to [0, 1] with `exp(0) == 1`.

Counted loops can carry scalar invariants and numeric buffers. The verifier checks the invariant on entry, checks a complete iteration from an arbitrary permitted state and requires a decreasing measure. It expands element bounds until another iteration cannot expand them further. The checker can reject a safe program when the bound is too imprecise.

**Limits.** General pointer graphs, arbitrary aliases, unrestricted recursion and arbitrary CUDA programs remain unsupported. An unsupported operation or an exhausted proof budget fails verification. Proofs assume sufficient resources, working streams and clocks, and the modeled behavior of the libraries, HTTP dispatcher and CUDA execution environment.

## Check a proof independently

```sh
work=$(mktemp -d)
src=examples/projects/verified_scores/main.tx
./bin/trux verify --certificate "$work/proof.json" "$src"
./bin/trux check-proof "$src" "$work/proof.json"
./bin/trux check-proof --native "$src" "$work/proof.json"
```

Certificates support `int` and `bool` parameters and a single `int` or `bool` result. For each integer after the first parameter, put a literal inclusive range of at most 256 values in a leading `requires` clause, in parameter order. For example, `requires delta >= -2 && delta <= 2` admits five values. Boolean arguments need no range clause. For each combination of later arguments, the checker verifies a complete partition of the first input. Each function has a limit of 8,192 rows, including excluded intervals.

A separate checker validates the source snapshot, complete input partitions, calculations and contracts against freshly loaded typed IR. It replays assignments, calls and loop iterations, including ordered decreases. It tracks local `[]int` and `[]bool` allocations, indexing, views and clones. For `print`, it checks argument evaluation only. It rejects missing cases, altered conclusions and proofs that exhaust the work limit. It shares the frontend with the main verifier. Certificates are additional evidence and are unavailable for most programs.

The native check runs generated C at `-O0` and `-O2`. It checks every input in an admitted interval of up to 4,096 values. For larger intervals it checks both endpoints and the midpoint and reports how many intervals it sampled. Use `trux check-proof --exhaustive` to reject certificates that would require sampling. A mismatch fails the command. Passing these comparisons leaves general compiler and runtime equivalence open.

For the `verified_scores` example above, `--native` checks 8,447 cases at each optimization level and reports 51 sampled intervals. Expect `--exhaustive` to reject this certificate because some intervals require sampling.

## A counterexample beyond the test inputs

Start with a familiar [scorebook function](../examples/projects/scorebook/scores.tx#L136). We need a rule that describes the exact result. A range check alone would accept an implementation that always returns zero.

```go
func capScore(score int) int
  ensures result == min(100, max(0, score))
{
  if score > 100 {
    return 100
  }
  if score < 0 {
    return 0
  }
  return score
}
```

Changing the first guard to `score > 99` preserves the result for every input. With `score > 98`, the five tests omit the failing input. Both testing and building stop before execution because the verifier reports `score = 99, result = 100, expected = 99`. Try both changes in a temporary copy.

```sh
work=$(mktemp -d)
cp -R examples/projects/scorebook "$work/scorebook"
for limit in 99 98; do
  sed "s/score > 100/score > $limit/" examples/projects/scorebook/scores.tx > "$work/scorebook/scores.tx"
  ./bin/trux test "$work/scorebook"
  ./bin/trux verify "$work/scorebook/main.tx"
done
```

All 11 functions in the scorebook program have proofs. The list functions accept at most ten scores from 0 through 200. Averaging, finding the best score and computing a summary require nonempty input. Curve adjustments range from −200 to 200. The clamp itself covers every signed 64-bit integer.

| Outcome | Evidence | Strict check |
| --- | --- | --- |
| Proven | Every reachable obligation holds | Pass |
| Disproven | A concrete input reproduces a violation under the IR rules | Fail with the input and location |
| Unknown | Facts are insufficient, a feature is unsupported or work exceeds the budget | Fail with the reason and location |

A verifier error also fails the command. Never skip a required check to meet a latency target.

## Implementation status and design plan

[Proof coverage](VERIFICATION_STATUS.md) lists the verified entry points and their input limits. Run `make verify-core` for the proof examples and independent checks, `make verify-programs` for the full build inventory and `make bench-verify` for cold proof timings.

The sections below preserve the original design targets and the historical Lean experiment. The mandatory policy above supersedes earlier migration options and benchmark baselines.

## Format each contract clause on its own line

The parser accepts inline clauses so the formatter can fix them. For example, a developer might type this header.

```go
func keep(x int) int requires x >= 0 requires x <= 100 ensures result == x ensures result <= 100 {
  return x
}
```

Both `trux fmt` and the editor produce exactly this layout.

```go
func keep(x int) int
  requires x >= 0
  requires x <= 100
  ensures result == x
  ensures result <= 100
{
  return x
}
```

- End the signature before the first clause. Start **every** `requires` and `ensures` on a fresh line, indented two spaces. Apply this even to one short clause. Keep the clause order and attached comments. Never join two clauses or combine them into one expression.
- Put the opening brace on its own line aligned with `func` or `pub func`. Start the body on the next line. Leave the existing brace style unchanged for functions without contracts.
- Use the parsed clause boundaries in [the formatter](../internal/formatter/formatter.go). The formatter splits the header at parsed offsets before formatting individual lines. Share the implementation between [the CLI](../cmd/trux/fmt.go) and [the language server](../tooling/lsp/server.go#L175).

### Run formatting before every verification

1. When editing, use the existing `trux fmt file.tx` or `trux fmt -r directory` to write the canonical form. The editor should use the same formatter on a format request or when format-on-save is enabled.
2. Use `trux fmt --check` for a read-only check. Both `trux verify` and `trux build --verified` must run that same check in process on the entry file and all loaded Trux dependencies before proof search, including on a proof cache hit. On a mismatch, report the file, first differing line and repair command. Exit unsuccessfully without editing the source, running proofs or emitting C.
3. After building the CLI, `make verify` first checks formatting in the scorebook and verified scores projects. Cover the valid project and test sources selected for verification. Keep intentionally malformed parser fixtures in their own negative tests. CI must fail on formatting drift without rewriting the checkout.

Use the same source snapshot throughout. Reuse parse results and compare formatted bytes in memory. On an unchanged file, reuse a successful formatting check only when the exact source bytes and formatter version match. A whitespace-only edit must trigger the formatting check even if the typed IR stays identical.

## Support host C11 first

Use the existing [C emitter](../internal/codegen/c/c.go), [runtime](../internal/runtime/c/rt.go) and [C11 compiler invocation](../cmd/trux/compile.go#L228). The first supported path is Trux source compiled to host C. Arbitrary C input, foreign calls and CUDA kernels remain outside the initial guarantee. Reject a verified build requiring an unsupported backend before invoking a native compiler.

| Step | Required behavior |
| --- | --- |
| Check | Match the host runtime's signed 64-bit arithmetic, traps, evaluation order and short-circuit behavior. Return `unknown` where the verifier lacks a rule. |
| Emit | Pass the same verified IR directly to C generation. Erase proof-only clauses. Preserve existing runtime guards, explicit `assert` statements and source locations. |
| Compile | Use the existing C11 debug and optimized paths. Publish a new executable only after all checks and native compilation succeed. |
| Validate | Run generated C against the reference evaluator on the same inputs. Compare values and trap categories. Test compiler failures and confirm that a failed proof never invokes `cc`. |

Keep C compilation out of `trux verify`. Run native comparisons in the test suite. Each supported operation needs a passing C test before we extend verification to another backend. These tests give evidence about the generated program. A proof that the C backend preserves behavior remains separate work.

## Speed targets and measurement

I measured the current frontend at commit `f4734f6` on Linux with a Ryzen 9 5900X, Go 1.26.3 and `GOMAXPROCS=1`. Each sample loaded the entry file, checked types and rebuilt the IR in the same process. After 20 warmups I recorded 200 samples with warm filesystem caches. These numbers exclude startup, verification, debug output and code generation.

| Frontend workload | Measured median | Measured p95 |
| --- | ---: | ---: |
| Scorebook entry and imports | 0.36 ms | 0.53 ms |
| 1,000 copies of the two-guard clamp plus a trivial main | 19.38 ms | 23.79 ms |

These are initial budgets for the same class of machine. Measure p95 as the 190th fastest of 200 timed runs. A cold verifier starts with no saved proof results.

| Workload | Proposed p95 | What we time |
| --- | ---: | --- |
| Scorebook with only `capScore` selected | 0.25 ms | Cold verification after IR construction, including target discovery |
| 1,000 distinct clamp functions with contracts | 5 ms | Cold verification of all functions after IR construction |
| Same 1,000 functions from disk | 50 ms | Fresh prebuilt `trux verify` process through exit, including formatting, loading, typing and proof checks, no cached results |
| One changed leaf among 1,000 functions | 1 ms | In-process invalidation and recheck with updated IR and change list available |
| Ordinary build with no contracts | At most 5% slower | Frontend against the same unannotated 1,000 functions on the base revision |

Report formatting time separately within the 50 ms budget. Measure canonical input, an inline clause at the end of the file and a warm edit. Track edit-to-diagnostic latency separately, including formatting, parsing and type checking. A 1 ms proof recheck does not imply a 1 ms editor response.

### Keep verification fast by construction

1. Reuse typed IR. Run one in-process Go pass. Avoid serializing IR, launching solvers or invoking Lean during normal verification.
2. Assign consecutive integer IDs to bindings and store intervals in slices. Refine only changed facts on a branch and restore them on exit. Check returns before merging paths. At a join, keep only facts valid on every incoming path. Never enumerate all branch combinations.
3. Verify a callee once. Use its proven contract at each call site. Do not inline whole bodies to prove callers. Start single-threaded and profile before adding workers.
4. Count visited nodes, fact updates and contract splits per function. Start with a deterministic limit of 100,000 work units per function, charging one unit per such operation. Bound contract size and nesting too. Stop with `unknown` on exhaustion. Use a separate process timeout as a last resort.
5. Measure allocations, peak memory, time, obligations by outcome and cache hits together. A speedup that skips targets or turns previously proven cases into `unknown` fails the benchmark.

## Milestones and acceptance criteria

These milestones describe the original design. A checked item meets the full acceptance criteria, including any required measurements. See [Mandatory proof coverage](VERIFICATION_STATUS.md) for current results and [GitHub Issues](https://github.com/thea1lab/trux/issues) for ongoing work.

### 1. Establish the host C11 baseline and compiler boundary

- [x] Extract the shared path through `modules.Load`, `types.Check` and `ir.Build` from [compile.go](../cmd/trux/compile.go#L55). Preserve debug output, source locations and existing diagnostics. Give verification and code generation the same [typed program](../internal/ir/ir.go).
- [x] Compile and run the clamp through the host C11 backend at `-O0` and `-O2`. Record the results for the signed integer extremes, `-1`, `0`, `1`, `98`, `99`, `100` and `101`. Reuse these cases for each verifier and emitter change.
- [x] Check every loaded function in `internal/verify`. Report each result, source location, failure reason and work count. Reject empty programs and unsupported operations. Mandatory verification replaced the proposed selection of individual targets.
- [x] Add the scorebook and 1,000 generated clamps to [`make bench-verify`](../benchmarks/verify/main.go). Report median and 95th percentile proof times after IR construction.
- [ ] Extend the benchmark with deep branches, sequential joins, many callers and a failing last function. The original proposal also called for a comparison with unannotated programs, which mandatory verification rejects.

I ran the unannotated scorebook helper through a temporary public wrapper with GCC 13.3.0. After formatting the fixture, both `trux run --debug` and `trux run` produced `0, 0, 0, 1, 98, 99, 100, 100, 100` for the inputs above in ascending order. A second formatting pass left the entry file unchanged. The [native clamp test](../cmd/trux/verify_test.go) now checks all nine cases in both builds.

Exit when the runner reproduces the frontend measurements within recorded machine variance, existing tests pass and a missing or unsupported target cannot report success. Publish the exact CPU, Go version, revision, flags and raw timings.

### 2. Prove the first contract in Go

- [x] Implement signed 64-bit intervals, known booleans and an explicit unreachable state. Support parameters, constants, local bindings, comparisons, `if`, early returns and a final return. Reject unsupported mutation and loops. Calls are covered in milestone 4.
- [ ] Narrow both sides of each comparison without overflowing at integer limits. Track binding identity through shadowing. Preserve equality to an input when returning it. Ranges alone lose the information that the result equals the original score.
- [ ] Split the clamp specification into the cases below. Intersect each reachable return path with each case and prove the equality on every nonempty intersection. Try interval boundaries as witnesses and replay each candidate against a small independent IR evaluator before reporting a violation.

| Input region | Required return |
| --- | --- |
| `score < 0` | `0` |
| `0 <= score && score <= 100` | The original `score` |
| `score > 100` | `100` |

Exit when the Go checker matches all three [Lean experiment](#the-experiment) outcomes, produces the witness 99, rejects a constant-zero function and meets the cold verification budgets. Exhaustively compare the interval rules against concrete execution over a reduced integer domain. Include signed 64-bit boundary tests as well.

### 3. Add contracts, enforce formatting and expose the CLI

- [x] Add contextual `requires` and `ensures` clauses to the lexer/parser, AST, formatter, module resolution, type checker and IR. Preserve existing identifiers outside contract positions. Document grammar and examples in [SPECS.md](SPECS.md).
- [x] Implement the [one-clause-per-line rule](#format-each-contract-clause-on-its-own-line) and read-only formatting check before exposing verification. Add exact-output tests for one clause, several inline clauses, comments, public functions, identifiers named `requires` or `ensures`, and unannotated functions. Require identical CLI and editor output.
- [ ] Extend [the formatter fuzz test](../internal/formatter/fuzz_test.go) with contracts. Require the same tokens and parsed contract structure before and after formatting, ignoring source positions. Format twice and require byte-identical output. Verify that malformed input leaves the file untouched.
- [x] Start with pure boolean expressions over input values, integer literals, comparisons and contract-only `min` and `max`. Allow `result` only in postconditions. Multiple clauses are conjunctive. Missing preconditions mean true. Interpret inputs as their entry values. Reject contradictory preconditions and report unknown if we cannot establish that any input satisfies them.
- [x] Implement `trux verify` in [cmd/trux](../cmd/trux) with deterministic diagnostics, target counts and machine-readable output. Distinguish implicit safety checks from user-specified functional contracts. Update editor diagnostics and formatting tests.

Exit when an inline clause in either the entry file or an import fails the read-only check, the reported formatting command repairs it and the next verification reaches the proof step. Exercise zero targets, invalid clauses, exhausted budgets and unsupported statements through CLI tests. Check the full-command and ordinary-build budgets.

### 4. Check arithmetic and calls together

```go
func divide(a int, b int) int
  requires b > 0
{
  return a / b
}
```

- [x] Model checked addition, subtraction, multiplication, negation, division and remainder using the [runtime rules](../internal/runtime/c/rt.go#L164). Use checked endpoint calculations. Include zero divisors and the minimum integer divided by or reduced modulo `-1`. Respect short-circuit evaluation.
- [x] Follow calls and prove callees before using their contracts. Prove each precondition at the call site before using a postcondition. Require a verified body for each dependency. Require a termination proof for recursive cycles. Require an unconditional entry point for a verified build.
- [x] Add `--verified` to [build.go](../cmd/trux/build.go). Use a recording compiler wrapper in tests. Require zero invocations for formatting errors, failed proofs, unknown results and unsupported targets. Confirm an existing output remains untouched on failure.
- [ ] Run the [host C11 checks](#support-host-c11-first) at both optimization levels. Compare annotated and unannotated versions of the same function. Inspect emitted C for redundant contract evaluation and for missing runtime guards. Exercise the arithmetic edge cases under the existing sanitizer suite.

Exit when `divide(100, x)` fails for unrestricted `x` and passes after an early return for `x <= 0`. Add a scalar version of [`curve`](../examples/projects/scorebook/scores.tx#L76). It must catch overflow at `capScore(INT64_MAX + 1)` before the call. Compare the evaluator and compiled C on boundary values and randomized inputs, including failures.

### 5. Make repeated checks fast and predictable

- [ ] Add an in-memory cache for a long-lived editor process. Key results by stable module and declaration identity, normalized typed body, contract, referenced signatures and contracts, verifier and semantics versions, target settings and limits. Remap diagnostics to current source spans.
- [ ] Recheck a changed body. Reuse caller results only if the callee still proves the same contract and callers relied solely on that contract. Invalidate affected callers after a contract or signature change. Propagate failed dependencies to every required root. Fall back to a cold check when identity or dependencies are uncertain.
- [ ] Compare warm results with clean results after edits, deletions, import changes and reordered declarations. Benchmark cache hits, one leaf edit and a shared contract change with 1,000 callers. Keep CI cold initially.
- [ ] Warm the cache with a verified file, move a clause onto the signature line without changing tokens, and require a formatting failure. Restore the layout and verify that the original proof remains valid.

Exit when the one-leaf budget holds and every warm result agrees with a clean run. Run the performance suite on a stable machine with paired base and candidate runs. Repeat a missed target twice. Investigate a miss in two of three runs with CPU and allocation profiles before merging.

### 6. Protect the guarantee in CI

- [ ] Run a trusted compiler and verifier against the exact candidate sources and dependencies. Load the required targets, approved contracts, checker version and limits from a separately reviewed revision. Match by module path, declaration and signature. Reject missing targets and changed contracts until independently approved.
- [ ] Require the result for the exact merge revision. Keep the runner, toolchain, policy and workflow outside the candidate's control. Review compiler changes separately using a trusted baseline, differential tests and the verifier's own regression suite.
- [ ] Test attempts to weaken the postcondition, strengthen a precondition, remove a target, use stale results, skip verification or exhaust the work budget. Include the valid equivalent change to `score > 99` as a control.

Exit when the required check blocks every bypass fixture and still accepts the equivalent implementation. An AI can then propose code changes without also deciding what counts as correct. Humans still need to review whether the approved properties express the intended behavior.

## Beyond the first release

1. Add assignment with explicit fact invalidation, then bounded array indexing. Add loops only with proofs of the initial invariant, preservation and progress toward termination. Keep mutable aliases, arenas, floats, foreign calls and GPU effects unsupported until their behavior is modeled.
2. Use Lean offline to prove that interval narrowing, joins and arithmetic rules cover every concrete execution. Compare the Go implementation against that model. A theorem about the model alone leaves the Go implementation trusted. To close this gap, investigate independently checked proof certificates or a verified implementation of the checker.
3. Build on the host C11 comparisons from the first release. A claim about the executable would require a verified lowering or independent validation of the translation and explicit backend assumptions. Introduce CUDA later with its own execution model and validation suite.

## The experiment

We want to keep every valid score, raise negative scores to zero and cap high scores at 100. If we only require a result between 0 and 100, a function that always returns zero passes. We can express the full rule in one line of Lean.

```lean
theorem capScore_correct (x : Int) : capScore x = min 100 (max 0 x)
```

The [experiment](../tooling/lean-scorebook/main.go) loads the scorebook entry point with the same module loader, type checker and [typed IR builder](../internal/ir/ir.go) as [the compiler](../cmd/trux/compile.go#L95). It translates two guarded returns and a final return into a Lean definition. It then asks Lean to split the cases and prove each with integer arithmetic. The theorem stays the same across runs.

| First condition in Trux | Existing tests | Lean | What happens |
| --- | --- | --- | --- |
| `score > 100` | 5 passed | Accepted | Original implementation |
| `score > 99` | 5 passed | Accepted | At 100 the two branches give the same result |
| `score > 98` | 5 passed | Rejected | At 99 the function returns 100 |

I verified the last result by adding `assert(capScore(99) == 99, "expected 99")` to a temporary copy and running the compiled test. A failed proof by itself means we have no proof. Here we also have a concrete counterexample.

Lean checked all mathematical integers, which include every Trux signed 64-bit input. This works because the function only compares and returns representable values. Its control flow always reaches a return. The experiment rejects expressions outside this subset, including `score + 0`. It also rejects a missing function or a change to its expected module identity.

### Reproduce the result

Run from the repository root with Go, a C compiler and [Lean 4.19.0](https://github.com/leanprover/lean4/releases/tag/v4.19.0) on `PATH`. The experiment uses Lean's bundled library. Trux itself has no new build requirement.

```sh
go run ./cmd/trux test examples/projects/scorebook
go run ./tooling/lean-scorebook examples/projects/scorebook

work=$(mktemp -d)
cp -R examples/projects/scorebook "$work/scorebook"
sed 's/score > 100/score > 98/' examples/projects/scorebook/scores.tx > "$work/scorebook/scores.tx"
go run ./cmd/trux test "$work/scorebook"
go run ./tooling/lean-scorebook "$work/scorebook"
```

The original proof reports `propext` and `Quot.sound` as its axioms. The last command should exit with an error. The experiment trusts the Go translation and runs the local Lean executable. It proves a property of the translated function. It leaves the compiler, runtime, callers and executable unchecked.

## What we can learn from Lean and Rattle

[Lean's kernel](https://lean-lang.org/doc/reference/latest/Elaboration-and-Compilation/) checks proof terms against precise statements. That lets us use automation to find proofs without relying on the automation to decide whether a proof is valid.

If we later accept AI-written Lean proofs, follow [Lean's validation guide](https://lean-lang.org/doc/reference/latest/ValidatingProofs/). Keep the expected statements, definitions and allowed axioms under independent review. Run `lake comparator --paranoid` with a supported, pinned toolchain in a clean sandbox. Reject placeholders and unapproved assumptions. This would be an offline check. The scorebook experiment only prints its axioms.

[Rattle](https://github.com/anthropics/rattle#overview) adds contracts to functions, defines execution at the level of its intermediate representation (MIR) and proves that its backends preserve the meaning of those programs. It uses AnTT for proofs. Its [expression compiler](https://github.com/anthropics/rattle/blob/main/rattle/examples/exprc/README.md) shows how an interpreter can serve as the specification for the output of a compiler.

Rattle's [threat model](https://github.com/anthropics/rattle/blob/main/rattle/docs/THREAT_MODEL.md) explains why the starting point matters. If the frontend lowers the source incorrectly, a valid proof can describe the wrong program. The backend guarantee also depends on a model of x86 and Linux. Trux emits C and CUDA and relies on external compilers, so we would need separate evidence for each path.
