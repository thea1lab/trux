---
title: "Functions"
description: "Declaring and calling functions, returns, recursion, pointer parameters, and mut parameters."
icon: "functions"
weight: 500
---

## Declaring and calling functions

**What it is.** `func name(param type, ...) returnType ensures condition { ... }` declares a function. A call is `name(args)`.

**Why.** Functions and `type ... struct` definitions are the top-level declarations in Trux; all executable code lives in
functions.

**How to use it.**

```trux
func add(a int, b int) int
  requires a >= 0
  requires a <= 1000000
  requires b >= 0
  requires b <= 1000000
  ensures result == a + b
{
  return a + b
}
```

- Every parameter has its own type. There is no shorthand like `a, b int`.
- The return type is **required**. A function returns a single type or multiple types in parentheses (e.g. `(int, error)`).
  Functions that exist for their side effects conventionally return `0` or `error`.
- Arguments must match the parameter types exactly.
- Functions can be declared in any order, and they can call themselves:

{{< include "examples/fibonacci.tx" "trux" >}}

{{< include "website/outputs/fibonacci.txt" "text" >}}

A call returning a single non-error value can stand alone as a statement when you don't need its result (`printIterative(count)` above). Calls returning multiple values or an `error` must be unpacked or explicitly ignored with `_`.

**Common mistakes.** Leaving out the return type:

{{< include "examples/errors/functions_no_return_type.tx" "trux" >}}

{{< include "website/outputs/errors/functions_no_return_type.txt" "text" >}}

Passing an argument of the wrong type:

{{< include "website/outputs/errors/functions_argument_type.txt" "text" >}}

**When you don't need it.** Kernels (`kernel func`) and test functions are the two kinds of function that have no
return type. See [GPU programming](/docs/guide/gpu/#kernels) and [Testing](/docs/guide/testing/).

**Related:** [Returning on every path](#returning-on-every-path), [Modules: `pub func`](/docs/guide/modules/#pub-func).

## Struct methods

A receiver goes between `func` and the method name. Here `price.cost(3)`
passes `price` as `p`. The contract limits the price and quantity so their
product fits in an integer.

{{< include "examples/methods.tx" "trux" >}}

Declare methods in the same package as their struct. Use `pub func` to
make a method available to importers. A pointer receiver needs a pointer
at the call site. See the [method rules](/docs/design-notes/specs/#struct-methods).

## Function values

Count scores with a rule supplied by the caller. The function name
`passing` selects the rule. The expression `accept(scores[i])` applies it.

{{< include "examples/callbacks.tx" "trux" >}}

Three scores pass. After `rule = honors`, only 95 qualifies. Both rules
have type `func(int) bool`. Callbacks take numeric or boolean arguments
and return one numeric or boolean value. See the
[verification rules](/docs/design-notes/specs/#function-values).

## Generic functions

Put type parameters in brackets after the function name. `first[int]`
takes a slice of integers. `identity[string]` returns its string unchanged.
The two calls to `larger` share a definition and use different numeric
types.

{{< include "examples/generic.tx" "trux" >}}

Trux checks the body and its contracts for each set of types you use.
For example, `larger[bool]` fails because `>` requires ordered values.
Supply the type arguments even when the value arguments make them clear.
A public generic function uses the same syntax across a package boundary,
as in `values.first[int](data)`.

## Specifying a result

Place a contract after the return type. The caller must establish every `requires` clause. For every input that meets those conditions, the function must satisfy every `ensures` clause.

{{< include "examples/projects/verified_scores/main.tx:15:21" "trux" >}}

Here, `score` refers to the input and `result` to the return value. [Prove the complete program](/docs/guide/contracts/) with `trux verify`. Bounded recursion and selected collection operations also have proof rules.

## Returning on every path

**What it is.** Every path through a function body must end in `return value`.

**Why.** A function that falls off its end would return garbage in C. The compiler rules that out instead of guessing.

**How to use it.** End the function with a `return`, or make the last statement an `if` / `else` whose branches all
return:

{{< include "examples/return_paths.tx" "trux" >}}

{{< include "website/outputs/return_paths.txt" "text" >}}

**Common mistakes.** An `if` / `else if` chain without a final `else`, or a loop, as the last statement:

{{< include "examples/errors/functions_missing_return.tx" "trux" >}}

{{< include "website/outputs/errors/functions_missing_return.txt" "text" >}}

The compiler does not work out whether a loop always returns. Add a final `return` after it.

**Related:** [Control flow](/docs/guide/control-flow/).

## Returning structs and collections {#returning-collections}

**What it is.** Functions can take and return structs, pointers (`*T`), arrays, slices, lists, maps, and strings.

**Why.** Building a structured result or collection in a function and handing it back keeps callers simple.

**How to use it.**

{{< include "examples/matrix_multiply_2x2.tx" "trux" >}}

{{< include "website/outputs/matrix_multiply_2x2.txt" "text" >}}

The returned value always stays valid after the function returns. Whether it is a view or a copy is decided by the
ownership rules in [Memory and ownership](/docs/guide/memory/#returned-values).

You can return `&local`. Trux copies the value into the caller's result arena and returns a pointer to that copy.

**Common mistakes.** Binding a returned collection to a local variable does not establish ownership.
If ownership is [unknown](/docs/guide/memory/#clone), clone the result before changing it.

## `mut` and pointer parameters {#mut-parameters}

**What it is.** `mut` on an array, slice, list, or map parameter lets the function change the caller's collection.
Passing a pointer `*T` lets a function mutate a caller's struct or scalar in place.

**Why.** By default a function can only **read** the collections and structs it is given. `mut` and `*T` make every call
that can mutate caller state explicit in the function's signature.

**How to use it.** Mark the collection parameter `mut` (not the call), or take a pointer `*T` and pass `&value`:

```trux
func push(mut xs list[int], value int) int {
  append(xs, value)
  return len(xs)
}

func main() int {
  let items list[int] = list[int]{1}
  print(push(items, 2), " ", len(items))   // 2 2
  return 0
}
```

- For `mut`, the argument must be something the caller may change: its own local collection, or its own `mut` parameter.
- Assigning a whole new collection to a `mut` parameter only rebinds the local name; the caller's variable is unchanged.
- For structs or scalars, pass `*T` (for example `func enqueue(q *Queue, value int) int`) and call `enqueue(&queue, 10)`.

The full walkthrough:

{{< include "examples/mut_parameters.tx" "trux" >}}

{{< include "website/outputs/mut_parameters.txt" "text" >}}

**Common mistakes.** Changing an ordinary collection parameter:

{{< include "examples/errors/functions_mutate_parameter.tx" "trux" >}}

{{< include "website/outputs/errors/functions_mutate_parameter.txt" "text" >}}

Passing a collection the caller only borrowed to a `mut` parameter:

{{< include "examples/errors/functions_mut_borrowed.tx" "trux" >}}

{{< include "website/outputs/errors/functions_mut_borrowed.txt" "text" >}}

Using `mut` on a scalar:

{{< include "website/outputs/errors/functions_mut_scalar.txt" "text" >}}

Scalars are passed by value; return the new value or take `*int` instead.

**When you don't need it.** If the function only reads the collection, leave `mut` off. If it needs its own modified
copy, [`clone`](/docs/guide/memory/#clone) the parameter into a local instead. Kernel parameters cannot be `mut`.

**Related:** [Memory and ownership](/docs/guide/memory/), [Modules: `mut` across packages](/docs/guide/modules/).
