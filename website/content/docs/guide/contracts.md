---
title: "Contracts and proofs"
description: "Prove a function correct for every allowed input, reproduce a counterexample and build a program with all contracts verified."
icon: "verified"
weight: 550
---

Trux requires a mathematical proof that each loaded function meets its contract for **every allowed input**. An unproven helper stops the build, even if nobody calls it.

[Follow a proof through the compiler](/docs/internals/correctness/) to see how Trux checks every input and why a correct function can still get `unknown`.

## The correctness guarantee

For every input that satisfies all `requires` clauses, a proven returning function terminates normally, avoids modeled traps and satisfies every `ensures` clause. Trux checks this property on the compiler's typed intermediate representation (IR), where an `int` is a signed 64-bit integer.

The proof covers the properties you write. For example, `ensures result >= 0 && result <= 100` would allow a function that always returns zero. The scorebook needs a stronger rule. Every score from 0 through 100 must keep its original value.

## Run a proof

From the repository root, build the compiler with Go and check the example. The verifier runs inside Trux. It needs neither Lean nor a C compiler.

```bash
go build -o bin/trux ./cmd/trux
./bin/trux verify --all examples/projects/verified_scores/main.tx
```

{{< include "website/outputs/verified_scores.txt" "text" >}}

Here is the complete program.

{{< include "examples/projects/verified_scores/main.tx" "trux" >}}

### How one proof covers 2⁶⁴ inputs

The `ensures` clause on `capScore` defines the answer with `min` and `max`. With no `requires` clause, every signed 64-bit value is a valid score. Trux tracks the range of possible inputs at each return.

| Inputs reaching the return | Code returns | Contract requires |
| --- | --- | --- |
| `score > 100` | `100` | `100` |
| `score < 0` | `0` | `0` |
| `0 <= score && score <= 100` | `score` | The original `score` |

These three cases cover every input. In the last case, Trux tracks that the result equals the original parameter. Knowing only that the result falls in the right range would lose that fact.

### How the proof crosses a call

The two `requires` clauses on `curve` restrict its input to 0 through 100. Adding five gives a value from 5 through 105, so the addition cannot overflow. Trux then uses the proven contract of `capScore` to establish the result of `curve`.

In `main`, the argument `98` satisfies both preconditions. The result of `curve(98)` must be 100, so `main` returns zero. A strict build requires `main` to have no preconditions.

## Break the contract

Copy the example so you can change it without editing the original.

```bash
work=$(mktemp -d)
cp examples/projects/verified_scores/main.tx "$work/main.tx"
./bin/trux verify --all "$work/main.tx"
```

In the copy, change `score > 100` to `score > 99` and verify again. The proof still passes because the only input that changes branches is 100. Both branches return 100 for that input.

Now change the guard to `score > 98` and run `./bin/trux verify --all "$work/main.tx"`. The verifier reports the first incorrect return. Here is the diagnostic with the temporary directory omitted.

{{< include "website/outputs/score_counterexample.txt" "text" >}}

The verifier replays candidate inputs on the IR before reporting a counterexample. Here, the function returns 100 for a valid score of 99. Even a test that checked only the final exit code of `main` would miss this bug.

## Required checks

Every loaded function needs a proven postcondition, including unused helpers, imports, kernels and `main`. Service entry points use `serving` to specify ongoing operation. The entry point cannot have preconditions. The compiler checks formatting on the same source snapshot it lowers to typed IR. Missing, disproven and inconclusive proofs stop `verify`, `build`, `run`, `emit-c` and `test` before C generation. Test functions and the generated harness get an implicit zero exit status contract. All their assertions must hold. The compatibility flags `--all` and `--verified` default to true and cannot disable verification.

Run `trux fmt file.tx` to fix a reported formatting difference. Use `trux fmt --check file.tx` for a read-only check. A failed build leaves the previous executable in place.

## Verify a collection index

You can prove indexed reads and writes on a list or slice of scalar values without declaring a maximum length. The caller must prove both bounds because Trux uses signed indices. The postcondition checks that the function returns the element at that index.

{{< include "examples/verified_index.tx:3:8" "trux" >}}

If the caller accepts any integer, it can return early when `i < 0` or `i >= len(values)`. On the remaining path Trux can prove the call to `at`. A check against another list's length does not establish this bound. After removing an element, check the index against the new length.

For a mutable parameter, the postcondition refers to the collection on entry. In `replace`, the postcondition checks the value we return. The assertion checks the new value in the list.

{{< include "examples/verified_index.tx:23:31" "trux" >}}

Use one leading `mut` parameter. An indexed write preserves the length. For `pop`, prove the list is nonempty. For `remove`, prove the index is valid. When a function appends, Trux also checks growth with the caller's storage. The verifier models list storage up to 2³⁰ elements, so an external list of unknown size may need a guard before it can grow.

A fixed-size array can also take an index that the caller chooses at runtime. Trux checks the write for every valid index. If we read `xs[i]` again, we get the value we just stored. A later write to `xs[j]` can change that result unless we can prove the indices are different.

{{< include "examples/verified_index.tx:33:39" "trux" >}}

For a nested array, prove each index in order. In a `[2][3]int` grid, the valid rows are 0 and 1. The valid columns are 0, 1 and 2. The first clause makes it safe to evaluate `len(grid[row])` in the second clause.

{{< include "examples/verified_index.tx:41:48" "trux" >}}

Trux tracks the coordinates together. A later write to `grid[row][0]` leaves `grid[row][1]` unchanged, even when the row is unknown. If a live view can refer to a row being changed, the verifier can reject the write. These rules cover fixed arrays with scalar elements.

In a jagged collection, each row has its own length. Check the column against `len(rows[row])`. With row lengths 1, 2 and 0, column 1 is valid only in the second row. The empty row has no valid column.

{{< include "examples/verified_index.tx:50:57" "trux" >}}

The same checks work for `[][]int`, `list[[]int]` and `[]list[int]`. Neither dimension needs a fixed upper bound. Writing a cell preserves the row length. After replacing a row, check its length again. Use independent rows because a write through a shared list or live row view can prevent a proof.

Run `./bin/trux verify examples/verified_index.tx` to check the complete example. Change the upper bound to `i <= len(values)` and the proof fails because `values[len(values)]` is past the end.

## Prove a loop

{{< include "examples/projects/verified_loops/main.tx" "trux" >}}

The loop starts with a nonnegative counter. Each step subtracts one from a positive number, preserving the invariant and strictly decreasing the measure. At exit the counter is both nonnegative and at most zero. The second function updates the array through a slice, so the sum includes the new value.

```sh
./bin/trux verify examples/projects/verified_loops/main.tx
./bin/trux verify examples/projects/scorebook/main.tx
./bin/trux test examples/projects/scorebook
```

All 11 functions in the scorebook program have proofs. The score lists contain up to ten integers from 0 through 200. Computing a summary, average or maximum requires at least one score. Curve adjustments range from −200 to 200.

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

## Read the report

Use `trux verify --all --json main.tx` for a machine-readable proof report. The checked count includes failed attempts. Check the exit status and each function's result.

| Result | Meaning |
| --- | --- |
| `proven` | Every required obligation holds under the verifier's rules. |
| `disproven` | A concrete input reproduced a violation. Inspect the input and the reported source location. |
| `unknown` | The verifier could not establish the property. Check the reason for missing facts, unsupported code or a work limit. |

Both `disproven` and `unknown` fail verification. A failed proof alone does not establish a bug.

## What the proof covers

[See which example and benchmark programs currently build](/docs/design-notes/verification-status/).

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

The proof assumes the frontend represents the source correctly and the Go verifier implements sound rules. The C backend, runtime and native compiler remain trusted.

See the [language specification](/docs/design-notes/specs/#function-contracts) for the syntax and the [compiler walkthrough](/docs/internals/compilation/#verification) for the proof step.
