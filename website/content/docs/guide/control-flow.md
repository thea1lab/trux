---
title: "Control flow"
description: "if and else, for loops, break, continue, and assert."
icon: "alt_route"
weight: 600
---

## `if`, `else if`, `else` {#if-else-if-else}

**What it is.** Runs a block when a `bool` condition is `true`, with optional `else if` and `else` branches.

**Why.** It is the only branching statement; there is no `switch` or ternary operator.

**How to use it.** No parentheses around the condition, braces always required:

{{< include "examples/else_if.tx" "trux" >}}

{{< include "website/outputs/else_if.txt" "text" >}}

**Common mistakes.** Writing `} if` on one line, which usually means a forgotten `else`:

{{< include "examples/errors/control_if_same_line.tx" "trux" >}}

{{< include "website/outputs/errors/control_if_same_line.txt" "text" >}}

A non-`bool` condition is also rejected; see [No implicit conversions](/docs/guide/types/#no-implicit-conversions).

**Related:** [Comparison](/docs/guide/operators/#comparison), [Logic](/docs/guide/operators/#logic).

## `for` loops

The verifier can follow small finite loops one step at a time. For a longer loop, write an `invariant` that holds on entry and after every step, plus a `decreases` measure that is nonnegative when the body starts and falls on each backedge. The current rule supports a single integer counter that changes by one. [See the countdown proof](/docs/guide/contracts/#prove-a-loop).

**What it is.** `for` is the only loop keyword. Use a range, a condition, a three-part header or an infinite loop.

**Why.** One keyword covers every loop shape, as in Go.

**How to use it.**

{{< include "examples/loops.tx" "trux" >}}

{{< include "website/outputs/loops.txt" "text" >}}

- A variable declared in the three-part header belongs to the loop.
- Any of the three parts may be empty: `for ; i < 5; { ... }`.
- The post statement is an assignment such as `i = i + 1`; it cannot be a `let`.

### Range loops

Use `for let price in prices` when you only need the value. Add the index when you want to update the collection.

{{< include "examples/range.tx" "trux" >}}

{{< include "website/outputs/range.txt" "text" >}}

The loop evaluates the source once. For arrays, slices and lists, it visits the original index range and reads each value when it reaches that index. If you append to a list, the loop skips the new elements. If you update an element ahead of the current index, the loop sees the change.

- `for let i in n` counts from zero up to but excluding `n`. An `int` bound of zero or less skips the body.
- `for let i, ch in text` gives the byte offset and a one-byte string.
- `for let key, value in counts` visits the initial map keys in insertion order. It reads the current value and skips keys that are missing when their turn comes. With one variable you get the key.
- Use `_` to discard a binding. Each iteration gets fresh variables.

GPU kernels support the integer form.

**Related:** [Scope](/docs/guide/variables/#scope), [Arrays, slices, and lists](/docs/guide/collections/).

## `break` and `continue`

**What it is.** `break` leaves the innermost loop. `continue` skips to its next iteration; in a three-part loop the post
statement still runs.

**Why.** They stop or skip work without extra flag variables.

**How to use it.**

```trux
package main

func main() int {
  let total int = 0
  for let i int = 0; i < 20; i = i + 1 {
    if i % 2 == 0 {
      continue
    }
    if i > 9 {
      break
    }
    total = total + i
  }
  print(total)
  return 0
}
```

```text
25
```

**Common mistakes.** Using them outside a loop:

{{< include "examples/errors/control_break_outside.tx" "trux" >}}

{{< include "website/outputs/errors/control_break_outside.txt" "text" >}}

To leave a function early, use `return`.

**Related:** [Returning on every path](/docs/guide/functions/#returning-on-every-path).

## `assert`

**What it is.** `assert(condition, message)` stops the program with exit status `1` and prints `message` when
`condition` is `false`.

**Why.** It turns an assumption into a check that fails loudly at the line where it is broken. It is also how
[tests](/docs/guide/testing/) fail.

**How to use it.** `assert` is a statement:

{{< include "examples/assertions.tx" "trux" >}}

{{< include "website/outputs/assertions.txt" "text" >}}

**Common mistakes.** A false condition stops the program, with the file, line, and column:

{{< include "examples/errors/control_assert.tx" "trux" >}}

{{< include "website/outputs/errors/control_assert.txt" "text" >}}

**When you don't need it.** Don't assert what the runtime already checks: indexes, integer overflow, and division by
zero fail on their own. `assert` is not for expected conditions such as bad user input; there is no way to recover from
it. Check the input with `if` and handle it instead.

**Related:** [Testing](/docs/guide/testing/), [Errors and failures](/docs/guide/errors/).
