---
title: "Variables and constants"
description: "Declaring variables with let, type inference, compile-time constants with const, assigning to variables, and scope."
icon: "data_object"
weight: 300
---

## Declaring with `let`

**What it is.** `let name type = value` or `let name = value` creates a variable with a starting value. The type can be
written explicitly or inferred from the right-hand side.

**Why.** Requiring an initial value ensures there is never an uninitialized variable, while local type inference removes
repetitive type annotations without introducing implicit numeric conversions.

**How to use it.**

```trux
let total = 0
let label = "score"
let step float32 = 0.25
let values = list[int]{1, 2, 3}
let counts = map[string]int{"a": 1}
let hits, found = counts["a"]
let text, err = io.readFile("input.txt")
let value, _ = getPair()
```

When a type is written, the value's type must match it (untyped numeric literals adapt to `int32`, `uint8`, `uint32`,
or `float32`). Ambiguous initializers such as `nil` and `gpu.alloc(n)` always require an explicit type. Functions
returning multiple values, or a comma-ok map lookup (`m[key]`), can be unpacked with comma-separated `let` declarations
or discarded with the blank identifier `_`.

## Constants with `const`

**What it is.** `const name [type] = expr` declares a compile-time constant at package level or inside a function,
block, or GPU kernel. Prefix a package-level constant with `pub` (`pub const name = expr`) to export it to importing
files as `pkg.name`.

**Why.** Constants name fixed values and compile-time expressions without allocating storage at runtime, and they work
identically on the host and inside GPU kernels.

**How to use it.**

```trux
pub const maxItems = 100
const scale float32 = 0.5
const greeting = "hello " + "trux"
```

Constants support `int`/`int64`, `int32`, `uint8`, `uint32`, `float`/`float64`, `float32`, `bool`, and `string`
(numeric and `bool` in GPU kernels). Overflow, division by zero, out-of-range shifts, and out-of-range conversions in
constant expressions are caught at compile time. Constants cannot be reassigned or addressed with `&`.

**Common mistakes.** Declaring the same name twice in one block:

{{< include "examples/errors/variables_duplicate.tx" "trux" >}}

{{< include "website/outputs/errors/variables_duplicate.txt" "text" >}}

**Related:** [Types and values](/docs/guide/types/).

## Assignment

**What it is.** `name = value` replaces the value of an existing variable. `xs[i] = value` updates an array, slice,
list, or map entry; `s.field = value` updates a struct field; and `*ptr = value` writes through a pointer.

**Why.** Loops, accumulators, and in-place data structures need to update state directly.

**How to use it.**

```trux
let x int = 10
x = x + 1

let xs [3]int = [3]int{1, 2, 3}
xs[0] = 42

let counts map[string]int = make(map[string]int)
counts["hits"] = 1

let ptr *int = &x
*ptr = 99

let a int = 0
let ok bool = false
a, ok = counts["hits"]
```

The new value must have the target's type.

Use `i += 1` to increment a counter. Trux also supports `-=`, `*=`, `/=`, `%=`, `&=`, `|=`, `^=`, `<<=` and `>>=`.
Each operation follows the same type and overflow rules as its binary operator. For strings, `+=` concatenates.

In `xs[next()] += amount()`, Trux calls `next()` once and reads the element before calling `amount()`.
It writes the sum back at the saved index. The same rule applies to fields, map entries and pointer targets.

Trux has no `++` or `--`. Strings cannot be changed by index. See
[Strings as collections](/docs/guide/collections/#strings-as-collections).

**When you don't need it.** A function's collection or map *parameters* cannot be mutated unless the parameter is `mut`.
See [`mut` parameters](/docs/guide/functions/#mut-parameters).

## Scope

**What it is.** A variable is visible from its `let` to the end of the enclosing block. Each `if`, `else`, and `for`
body is a new block, and a variable declared in a `for` header belongs to that loop.

**Why.** Short-lived names stay local, so they cannot be used by mistake later in the function.

**How to use it.** An inner block may reuse an outer name; the inner variable hides the outer one until the block ends:

```trux
package main

func main() int {
  let x int = 1
  if true {
    let x int = 2   // a new variable in the inner block
    print(x)
  }
  print(x)
  return 0
}
```

```text
2
1
```

**Common mistakes.** Using a variable after its block has ended:

{{< include "examples/errors/variables_undefined.tx" "trux" >}}

{{< include "website/outputs/errors/variables_undefined.txt" "text" >}}

Declare it before the block and assign it inside.

**Related:** [Control flow](/docs/guide/control-flow/), [Functions](/docs/guide/functions/).
