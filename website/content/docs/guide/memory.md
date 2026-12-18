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
temporaries don't escape an iteration reuses the same memory on every pass, so building strings in a loop doesn't keep
growing memory.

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

## Returned values {#returned-values}

**What it is.** A function's return value always stays valid after the function returns.

**Why.** Values built in a function would otherwise disappear with its arena.

**How to use it.** Return whatever you like; the compiler picks the cheap option:

- A view of a **parameter** (`return xs[1:3]`) is returned as a borrowed view of the caller's data. It is free, and it
  sees later changes to that data.
- Something built **locally** (a local array, a list or map literal, a struct containing dynamic fields, a joined string)
  is copied into the caller's memory during `return`.
- A pointer allocated with **`new(T)`** or **`&StructLiteral{...}`** is allocated in the durable arena and can be safely
  returned from a function (`return snap`), whereas returning `&localVar` is rejected at compile time.

**Related:** [Returning structs and collections](/docs/guide/functions/#returning-collections).

## `clone` {#clone}

**What it is.** `clone(x)` makes an independent deep copy of a string, array, slice, list, map, or struct.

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
where returned values are copied. Lists and maps are heap-backed handles freed when their owning arena is reset or
released.

When you store a frame-backed value through a caller's pointer or `mut` collection, Trux copies it to durable
storage. For example, if you build a local list and assign it to the caller's struct, the caller keeps the copy
after the function returns. To keep editing that copy, use the field on the caller's struct.

See [Compiling to C and CUDA](/docs/internals/compilation/#memory-in-generated-code).
