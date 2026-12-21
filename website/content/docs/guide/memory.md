---
title: "Memory and ownership"
description: "Arenas instead of a garbage collector, borrowing, new(T), and clone."
icon: "memory"
weight: 800
---

## Arenas

**What it is.** Strings, collections, maps, and heap values (`new(T)`) live in **arenas**: blocks of memory that are
released all at once. The compiler decides which arena each value goes into. There is no garbage collector and no manual
`free` for host values.

**Why.** Arenas make allocation cheap and freeing automatic, with no collector pauses and no manual freeing in your code.
The price is a few ownership rules, below, that the compiler enforces.

**How to use it.** Nothing to write. A function's temporary values are released when it returns, and a loop whose
temporaries don't escape an iteration reuses the same memory on every pass, including when it updates scalar struct
fields or scalar pointers.

## Building strings in a loop {#building-strings}

Repeating `result = result + part` in a loop copies the entire prefix on every pass. Because `result` stays alive across
iterations, the function frame cannot rewind and retains every intermediate prefix until the function returns, so memory
grows quadratically with the number of appends.

Use `strings.Builder` when you build a string incrementally. It grows its backing buffer geometrically, copies appended
bytes immediately (so temporary strings created inside the loop can still rewind), and frees its buffer automatically
when the owning arena is released.

```trux
import "strings"

func joinCopies(part string, n int) string {
  let b *strings.Builder = strings.builder()
  for let i int = 0; i < n; i = i + 1 {
    strings.append(b, part)
  }
  return strings.build(b)
}
```

Use `strings.len(b)` to read the current byte length and `strings.reset(b)` to reuse the buffer's capacity for another
string. Each `strings.build(b)` returns an independent immutable string.

**Device memory.** GPU buffers live outside host arenas. Trux releases local buffers on return or at the
end of a loop iteration. See [buffer lifetimes and early release](/docs/guide/gpu/#device-buffers).

**Related:** [Arenas design](/docs/design-notes/arenas/),
[Memory in generated code](/docs/internals/compilation/#memory-in-generated-code).

## Borrowed parameters

**What it is.** A function **borrows** the arrays, slices, lists, maps, and strings passed to it. It can read them,
slice them, and return views of them, but not change them unless the parameter is marked `mut`.

**Why.** The compiler has to know which arena owns each collection. Read-only parameters keep that simple, and `mut`
makes every exception visible in the function's signature.

**How to use it.** Read freely. To change the caller's collection or map, declare the parameter
[`mut`](/docs/guide/functions/#mut-parameters). To work on a changed copy, [`clone`](#clone) it.

**Common mistakes.** `append`, `delete`, or element assignment on an ordinary parameter fails with
`cannot mutate parameter-owned collection`; the full example is under
[`mut` parameters](/docs/guide/functions/#mut-parameters).

### Borrowing limits {#borrowing-limits}

A struct passed by value still shares its collection fields with the caller. Pass `*Queue` to modify a queue in place,
as in `examples/mut_parameters.tx`. To give a nested list its own copy of a borrowed row, write `append(rows, clone(row))`.
The same rule applies to indexed assignment, such as `rows[0] = clone(row)`.

Trux checks collection fields of a local struct separately, even inside another struct. This function can append to
`mine` while `borrowed` still points to the caller's list.

```trux
type Pair struct { borrowed list[int], mine list[int] }

func use(xs list[int]) int {
  let b Pair = Pair{borrowed: xs, mine: list[int]{}}
  append(b.mine, 1)
  return len(b.mine)
}
```

Copying `b` still shares the lists. Use `clone(b.borrowed)` for an independent list. If any branch or loop iteration
can leave a field borrowed, Trux rejects a later mutation. Once a writable pointer can reach a local, Trux also
rejects assignments that would let the pointer change a borrowed collection. A pointer to `b.mine` still lets you
assign a borrowed list to `b.borrowed` because the two fields have separate storage.

### Shared fields and cycles

A deep clone preserves cycles and repeated references within the copy. If two pointers in the original reach the same node,
their copies reach the same cloned node. A write to that node must also be visible through a slice taken from one of its
integer collections before the write.

Trux can check some branches that reconnect local nodes by following each possible graph through the rest of the function.
It can lose track of ownership when several fields share a writable collection or a pointer outlives the local graph.
If the data should be independent, use `clone`. If the sharing is intentional, keep the mutation in one place so the
verifier can follow it.

## Pointers to locals {#pointers-to-locals}

A pointer to a local variable or one of its fields stays valid after the block ends.
If two pointers refer to the same variable, a change through either pointer is visible through both.

```trux
let p *int = nil
if true {
  let x int = 41
  p = &x
  x = 42
}
print(*p)  // 42
```

Each pass through a loop body creates a fresh local for each `let` in the body.
If you save pointers from two iterations, they refer to separate variables.
A variable declared in the loop initializer is shared across iterations.

## Returned values {#returned-values}

**What it is.** A function's return value always stays valid after the function returns.

**Why.** Values built in a function would otherwise disappear with its arena.

**How to use it.** Return whatever you like; the compiler picks the cheap option:

- A view of a **parameter** (`return xs[1:3]`) is returned as a borrowed view of the caller's data. It is free, and it
  sees later changes to that data.
- Something built **locally** (a local array, a list or map literal, a struct containing dynamic fields, a joined string)
  is constructed directly in the caller's result arena when safe, or copied into it during `return`.
- You can return **`&x`** for a local variable. Trux copies the value of `x` into the caller's result arena before
  the function returns. The caller gets a pointer to that copy. You can also return `new(T)` or `&StructLiteral{...}`.

### When a slice needs a copy

Returning a full view such as `out[0:len(out)]` can avoid a copy when the caller already owns the result storage.
A fresh numeric slice can also use less memory. For `make([]int, 100)[10:13]`, only three zeroed elements are needed.
With local bounds `[lo:hi]`, Trux checks the original range against 100 before allocating `hi - lo` elements.
Existing aliases, indirect stores or bounds with side effects can require the original allocation or a copy.

**Related:** [Returning structs and collections](/docs/guide/functions/#returning-collections).

## `clone` {#clone}

**What it is.** `clone(x)` makes an independent deep copy of a string, array, slice, list, map, pointer, or struct.
Within a single `clone` call, shared pointers, lists, maps, and `strings.Builder` handles stay shared inside the copy,
and cyclic pointer graphs clone cleanly without infinite recursion.

**Why.** It gives you a value you own, which you can change without affecting, or being affected by, anyone else.

**How to use it.**

```trux
func borrowedMiddle(xs []int) []int {
  return xs[1:3]          // a view of the caller's data
}

func ownedMiddle(xs []int) []int {
  return clone(xs[1:3])   // a copy the caller owns
}

func cloneThenEdit(xs []int) []int {
  let owned []int = clone(xs[:])
  owned[0] = 42
  return owned
}
```

The full walkthrough, including `new(T)` and cloning a struct with an owned `map[string]int`:

{{< include "examples/ownership_clone.tx" "trux" >}}

{{< include "website/outputs/ownership_clone.txt" "text" >}}

**Common mistakes.** A function that always returns a new list gives the caller ownership of that list.
Here, `choose` can return either a borrowed list or a new one. The compiler cannot prove that `extend` owns
the result, so it rejects `append` even after we bind the result to `ys`.

{{< include "examples/errors/memory_unknown_ownership.tx" "trux" >}}

{{< include "website/outputs/errors/memory_unknown_ownership.txt" "text" >}}

To append to a private copy, use `let ys list[int] = clone(choose(xs, reuse))`.

**When you don't need it.** Only reading a value never needs `clone`. If a function should change the caller's
collection rather than a copy, use `mut`. Each `clone` copies the whole value, nested collections and struct fields
included, so avoid it in hot loops.

**Related:** [`mut` parameters](/docs/guide/functions/#mut-parameters), [Lists and maps](/docs/guide/collections/#lists).

## Under the hood

The generated C uses a **durable arena** (`trux_ctx->arena`) for the whole program, a **frame arena** (`trux_frame`)
per function that allocates, released on return, and a **result arena** (`trux_result_arena`) passed in by each caller,
where returned values are constructed or copied. Lists and maps are heap-backed handles freed when their owning arena is
reset or released, and each list or map records its owning arena. Reusable frame chunks are pooled per context up to a
bounded size cap so one-off large allocations are returned to the OS instead of staying retained.

The compiler skips the frame arena when a function needs no temporary storage. For example, `borrowedMiddle` in
`examples/ownership_clone.tx` returns a view into the caller's slice without creating a frame arena.

When you store a dynamic value into a `mut` list or `mut` map, Trux allocates or copies it into that destination
collection's owning arena so it is released when the collection's owner finishes. When you store a dynamic value through
a caller's raw pointer or `mut` slice, Trux copies it into durable storage so values from intermediate call frames
cannot dangle. Existing aliases to older values remain valid in both cases. For example, if you build a local list and
assign it to the caller's struct, the caller keeps the copy after the function returns. To keep editing that copy, use
the field on the caller's struct.

See [Compiling to C and CUDA](/docs/internals/compilation/#memory-in-generated-code).
