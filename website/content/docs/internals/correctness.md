---
title: "How Trux proves correctness"
description: "Follow a score through the verifier, see what a unit test can miss and learn why a correct function can still fail verification."
icon: "verified"
weight: 150
aliases: ["/docs/design-notes/open-issues/"]
---

Suppose a grading function changes a score of 99 to 100. Tests for −10, 0, 50, 100 and 150 could all give the expected answers. How can Trux catch the mistake before anyone thinks to test 99?

A unit test asks what happens on the inputs you choose. **Trux checks whether every input allowed by the contract satisfies its promises.** The difference matters even when the program you run never calls the function with 99.

## What exactly did we promise?

Here is the grading function from `examples/projects/verified_scores/main.tx`.

{{< include "examples/projects/verified_scores/main.tx:3:13" "trux" >}}

The `ensures` clause says that scores below zero become zero, scores above 100 become 100 and everything in between stays unchanged. With no `requires` clause, all 2⁶⁴ signed 64-bit integers are valid inputs.

{{< diagram "/docs/diagrams/correctness/coverage.svg" "Five tests miss 99. The proof covers scores below zero, from zero through 100 and above 100. The middle range requires 99 to stay 99." >}}

What if we wrote only `ensures result >= 0 && result <= 100`? A function that always returns 42 would satisfy that contract. A test expecting `capScore(50)` to equal 50 would catch the mistake. The exact contract above catches it for the whole range.

This is one reason to keep [unit tests](/docs/guide/testing/). They record concrete expectations that help us spot gaps in the specification. In Trux, `trux test` first verifies the loaded functions and the test harness, then runs the compiled test. A false contract can stop the build before any test executes.

## Where verification happens

The compiler loads the program and its imports, checks formatting and types, then builds a **typed intermediate representation** (IR). At this point the compiler knows which declaration each name refers to and which types each operation uses. The verifier works on that representation.

`verify.Check` in `internal/verify/verify.go` starts with every loaded function, including unused helpers, device functions and GPU kernels. It keeps a result for each function so callers can reuse a completed proof.

{{< diagram "/docs/diagrams/correctness/verdict.svg" "A function receives proven when all checks pass, disproven when replay confirms a failure, or unknown when the checker cannot decide. A build needs every function proven." >}}

`trux verify` stops after the report. During a build, only a complete set of proofs lets the same IR proceed to [C or CUDA generation](/docs/internals/compilation/#generating-c). Contracts add no instructions to the executable. Explicit assertions and runtime guards can still run.

## How three paths cover every score

The verifier represents many possible executions with one set of facts. This technique is called **abstract interpretation**. For an integer, the facts include a lower bound, an upper bound and, when available, the identity of the value that produced it.

Follow the path that takes neither early return in `capScore`.

1. At entry, `score` can be any signed 64-bit integer.
2. The first test, `score > 100`, is false on this path. The upper bound becomes 100.
3. The second test, `score < 0`, is also false. The lower bound becomes zero.
4. Within these bounds, `max(0, score)` and then `min(100, score)` both equal the original `score`. The return statement gives back that same value.

The identity in step 4 matters. Two students can both have scores between zero and 100 without having the same score. The verifier needs to establish that this student gets **their own** score back.

The other two paths each return a constant. On the first, the contract simplifies to 100. On the second, it simplifies to zero. Together the three paths cover every input. The branch rules live in `internal/verify/refine.go` and the arithmetic rules in `internal/verify/interval.go`.

### What happens at a call

{{< include "examples/projects/verified_scores/main.tx:15:21" "trux" >}}

Inside `curve`, the verifier can assume both preconditions. At every call to `curve`, the caller must establish them. Those two facts give `score + 5` a range of 5 through 105, so the addition is safe. Removing the upper bound would let the largest integer overflow **before** `capScore` could limit the result.

For this particular function, Trux can check each of the 101 scores individually. The current verifier uses this approach for a loop-free function with one `int` parameter, an `int` result and a narrowed input interval of at most 128 values. It checks the preconditions for each candidate. This is exhaustive within that interval.

For `curve(98)`, the argument to `capScore` is 103. Its proven contract gives 100, so `main` can prove that `100 - curve(98)` returns zero.

## What a failed proof tells you

From the repository root, build the CLI and verify the original program. Then change the first guard in a temporary copy and run the verifier again.

```sh
go build -o bin/trux ./cmd/trux
./bin/trux verify examples/projects/verified_scores/main.tx
work=$(mktemp -d)
sed 's/score > 100/score > 98/' examples/projects/verified_scores/main.tx > "$work/main.tx"
./bin/trux verify "$work/main.tx"
```

Now 99 reaches the first return. The verifier tries concrete inputs from the narrowed range, including its endpoints. A separate evaluator in `internal/verify/replay.go` checks the preconditions and executes the IR for a candidate. It uses arbitrary-precision integer intermediates to detect results that would exceed the Trux integer range.

When replay confirms the violation, the report says `disproven`. Here is the relevant line with the temporary directory omitted.

{{< include "website/outputs/score_counterexample.txt" "text" >}}

The call in `main` still produces the expected result. Checking only the exit code would miss the regression.

### Why a correct function can get `unknown`

Save this program as `square.tx` and run `./bin/trux verify square.tx`.

```trux
package main

func square(x int) int
  requires x >= -100 && x <= 100
  ensures result >= 0
{
  return x * x
}

func main() int
  ensures result == 0
{
  return 0
}
```

The interval contains 201 integers, so the small-domain rule no longer applies. The general multiplication rule combines the endpoints of its two operands. One combination is `-100 * 100`, which gives −10,000. That pair is impossible here because both operands are the same variable.

{{< diagram "/docs/diagrams/correctness/square.svg" "Each axis represents one operand. Only points on the diagonal have equal operands. Splitting at zero excludes the two regions where the factors have opposite signs." >}}

The computed range includes negative values, but replay cannot produce a negative square. Trux reports `unknown`. To see which fact was missing, replace the return statement with these lines and verify again.

```trux
  if x < 0 {
    return x * x
  }
  return x * x
```

On the negative path, the product falls between 1 and 10,000. On the other path, it falls between 0 and 10,000. Both ranges satisfy the contract. The extra branch demonstrates a limitation of the current analysis. The mathematics of squaring never changed.

Unsupported operations and exhaustion of the default 100,000 units of verification work per function can also give `unknown` directly. Use `./bin/trux verify --json square.tx` to inspect each function's status, reason and work count. Both `unknown` and `disproven` stop a build.

## How Trux proves a loop will finish

A loop can have far more iterations than the verifier can afford to follow. In `examples/projects/verified_loops/main.tx`, the proof of `countdown` works even for the largest signed integer.

{{< include "examples/projects/verified_loops/main.tx:3:15" "trux" >}}

{{< diagram "/docs/diagrams/correctness/countdown.svg" "The countdown starts with a nonnegative value. Each positive value decreases by one and stays nonnegative. The only possible exit value is zero." >}}

The verifier checks that `left >= 0` holds on entry. It then forgets the exact value of the counter and considers **any iteration** where the invariant and the loop condition hold. Since `left > 0`, subtracting one is safe and preserves the invariant.

The `decreases` clause supplies a separate argument for termination. A nonnegative integer cannot strictly decrease forever. At exit, the failed condition gives `left <= 0`. Together with the invariant, that proves `left == 0`.

The [contract guide](/docs/guide/contracts/#what-the-proof-covers) shows how several counters can work together when an inner counter resets. The implementation is in `internal/verify/loop.go` and `internal/verify/termination.go`.

## Which programs can Trux prove? {#remaining-limits}

When a build reports `unknown`, look at the operation where the proof stopped. Sometimes a missing precondition explains the failure. In other cases the verifier has no rule for the operation.

| Operation | What the verifier needs |
| --- | --- |
| Loops and recursive calls | Each path must make progress. Several counters can decrease in order, but a cycle through a callback can prevent Trux from establishing which function runs next. See [loop and recursion rules](/docs/guide/contracts/#what-the-proof-covers). |
| Shared storage | Trux must know which reads a write can change. It can follow cycles and some branches that reconnect nodes. Shared writable fields and pointers that escape a function can exceed those rules. See [borrowing limits](/docs/guide/memory/#borrowing-limits). |
| GPU kernels | Each launch must establish the kernel's contract, including valid index ranges and any required separation between buffers. Large inputs can exhaust the work limit. See [kernel proofs](/docs/guide/gpu/#kernel-proofs). |
| External operations | The proof must cover the documented error outcomes. A failed TCP write may have sent a prefix. A successful write establishes the byte count accepted by the local socket. Only the peer can confirm receipt. |

The optional certificate checker covers a smaller set of programs. It can replay bounded scalar inputs, local integer and boolean slices, views and clones. It does not model arbitrary heap structures or external I/O. For `print`, it checks argument evaluation. A certificate alone cannot tell you what a user saw.

## Where the guarantee ends

For a returning function, a proof establishes termination, safety against modeled failures and the declared postconditions for every admitted input. A server with a `serving` contract can keep running. Its proof covers obligations such as handling a request or transferring it to a continuation. A network outage can still prevent delivery.

The proof assumes sufficient resources and relies on the frontend and verifier being correct. Translating the checked IR to native instructions introduces further assumptions.

## Repeat the checks

Sanitizers and native comparisons cover the executions you run. Repeat them on the hardware and inputs you plan to use.

| Question | How to check it |
| --- | --- |
| Did we specify the result users expect? | Write tests for normal cases, boundaries and past bugs. Review the contract against those expectations. |
| Can another implementation check this proof? | For supported programs, [generate a certificate and replay it](/docs/guide/contracts/#check-a-proof-independently) with a separate interpreter. It shares the frontend. |
| Does the compiled function agree with the proof? | `check-proof --native` compares results at two optimization levels and reports sampling. `--exhaustive` requires complete coverage of admitted inputs. |
| Does the runtime behave correctly on real workloads? | Run the [sanitizers and integration checks](/docs/design-notes/verification-status/#repeat-the-checks) on the target hardware. |

[Mandatory proof coverage](/docs/design-notes/verification-status/) lists verified programs and results. Follow implementation work in [GitHub Issues](https://github.com/thea1lab/trux/issues).

## Editable diagrams

Select a diagram above for the full-size image. To edit a drawing, download its source below and open it in [Excalidraw](https://excalidraw.com/).

[Input coverage](/docs/diagrams/correctness/coverage.excalidraw) · [Verification results](/docs/diagrams/correctness/verdict.excalidraw) · [Multiplication](/docs/diagrams/correctness/square.excalidraw) · [Loop proof](/docs/diagrams/correctness/countdown.excalidraw)
