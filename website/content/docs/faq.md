---
title: "FAQ and troubleshooting"
description: "Common questions, limitations, and error messages explained."
icon: "help"
weight: 700
---

## General

### Is Trux Go?

No. Trux borrows some syntax from Go (`package`, `func`, `type ... struct`, `for`, slices, maps) but it is a different,
much smaller language and is not Go-compatible. The compiler happens to be written in Go.

### Is Trux ready for production?

No. Trux is a learning project: a complete, readable compiler pipeline built by hand. The language version is `0.1.0`
and the language is still changing. See [open issues](/docs/design-notes/open-issues/) for current risks and planned checks.

### What does a verified build guarantee?

For inputs that meet the preconditions, each returning function terminates normally, avoids modeled traps and satisfies its stated postconditions under the typed IR rules. A service can keep listening indefinitely. Its proof checks the listener and request paths. The proof assumes a correct frontend and verifier. The C backend, runtime and executable remain outside the proof. [Run a complete example](/docs/guide/contracts/) to see which properties Trux proves.

### Does verification need Lean?

No. Trux runs its own verifier in Go. The separate [Lean experiment](https://github.com/thea1lab/trux/tree/main/tooling/lean-scorebook) translates one scorebook function and proves a theorem about that translation.

### Can I build with unchecked functions?

No. Every loaded function needs a proof. A missing contract, failed assertion or unsupported operation can prevent compilation. See the [current proof rules](/docs/guide/contracts/#what-the-proof-covers).

### Why compile to C?

C compilers exist everywhere and optimize well, and generated C is easy to read, which makes the compiler easy to debug
and to learn from. CUDA is "C plus kernels", so the same backend can target NVIDIA GPUs.

### What's missing?

Not implemented today, so don't expect these to work:

- generics, interfaces, enums, or tuples outside multiple returns
- methods on structs (use ordinary functions taking `T` or `*T` instead)
- closures or function values (except naming a handler for `http` routes or a kernel for `gpu.launch*`)
- Go-style short declarations (`x := 1`) and `++` / `--`
- pointer arithmetic (`p + 1`)
- mutable global variables
- removing elements from a list
- command-line arguments for programs (`main` takes no parameters)
- threads or async code outside the HTTP server's worker pool
- HTTPS on the `http` server. Terminate TLS at a reverse proxy and forward plaintext HTTP. See [`http`](/docs/stdlib/http/#https).
- recursive directory packages and separate compilation

## Common errors

### `cannot assign float to int` / `operator "+" requires matching numeric operands ...`

Trux never converts between `int` and `float`. Use literals of the right kind (`2.0`, not `2`, in float expressions) and
keep each expression in one numeric type.

### `if condition must be bool, got int`

Conditions must be `bool`. Write `if count > 0`, not `if count`.

### `function "f" must return on all paths`

The compiler doesn't analyze whether a loop always returns, and an `if` without `else` might be skipped. Add a final
`return` at the end of the function.

### `cannot mutate parameter-owned collection`

A function tried to `append` to, `delete` from, or assign an element of, a collection or map it received as an ordinary
parameter. Either mark the parameter `mut` (if the caller's collection should change), or `clone` it into a local first
(if the function should work on its own copy). See [Memory and ownership](/docs/guide/memory/).

### `cannot mutate collection with unknown ownership`

The compiler cannot prove that you own the collection. For example, [`choose`](/docs/guide/memory/#clone)
can return a borrowed list or a new one. Clone the result before changing it.

```trux
let ys list[int] = clone(choose(xs, reuse))
append(ys, 4)
```

The same applies when passing such a value to a `mut` parameter
(`cannot pass collection with unknown ownership to mut parameter ...`).

### `print can only be used as a statement` (or `append`, `delete`, `assert`, ...)

Some builtins and library calls don't produce a value and must be on their own line. See
[statement-only builtins](/docs/guide/operators/#statement-only-builtins).

### `undefined function "readLine"; use io.readLine after import "io"`

The standard library lives in packages. Add `import "io"` and call `io.readLine()`.

### `package "text" is not imported by main.tx`

You can only call packages that the current file imports directly, even if another imported file already imports them.
Add the import to this file.

### `unexpected "if" after block on the same line`

Write `else if`, or put the second `if` on a new line.

### `nvcc failed: exec: "nvcc": executable file not found in $PATH`

The program declares a `kernel func`, so it must be compiled with CUDA. Install the CUDA toolkit, or set `NVCC` to the
full path of `nvcc`. A program with kernels cannot be built with `cc`.

### `cc failed: ...`

Check that `cc` is on your path, or set `CC`. Check the [dependencies](/docs/getting-started/install/) for each imported package.
If the compiler rejects the generated source, include the output of `trux emit-c` in a minimal bug report.

### `GPU operations require a kernel func in the program`

Use a host slice if you only need CPU storage. For a GPU program, declare a [kernel](/docs/guide/gpu/#kernels) in your program or an imported file.

## Runtime errors

All runtime errors start with `trux runtime error:` and exit with status `1`.

| Message | Cause |
| --- | --- |
| `integer overflow in +` (or `-`, `*`, `/`) | the result doesn't fit in a 64-bit `int` |
| `integer division by zero`, `integer remainder by zero` | `x / 0` or `x % 0` on integers |
| `GPU buffer already freed` | another variable sharing this allocation already released it |
| `GPU index 4 out of bounds for length 3` | the kernel computed a bad index. Use [debug mode](/docs/guide/gpu/#kernel-errors) to locate it |
| `index 5 out of bounds for length 3` | indexing past the end (or a negative index) |
| `slice 2:9 out of bounds for length 4` | slice bounds outside the collection, or start after end |
| `nil pointer dereference` | dereferencing `*p` or accessing `p.field` when `p` is `nil` |
| `assertion failed: <message>` | an `assert` condition was `false` |
| `invalid int input`, `invalid float input`, `invalid bool input` | [`io.readInt`](/docs/stdlib/io/#errors) and friends couldn't parse the line |

File operations in [`io`](/docs/stdlib/io/), [`csv`](/docs/stdlib/csv/), and [`image`](/docs/stdlib/image/) return explicit `error` values instead of stopping the program directly.

The overflow, division, and assertion messages include the Trux file and line, for example `at main.tx:5`. Every
message is explained, with a failing example, in [Errors and failures](/docs/guide/errors/) and on each guide page.

## The documentation site

### How do I preview the site locally?

See [Working on the documentation site](/docs/internals/contributing/#working-on-the-documentation-site).
