---
title: "Standard library"
description: "The packages built into the compiler."
icon: "inventory_2"
weight: 300
cards: false
---

Import each built-in package by name before calling its functions.

```trux
import "io"
import "csv"
```

| Package | What it's for |
| --- | --- |
| [`io`](/docs/stdlib/io/) | reading stdin line by line, reading and writing whole text files, and reading the environment |
| [`csv`](/docs/stdlib/csv/) | reading and writing CSV files as flat `list[string]` tables |
| [`image`](/docs/stdlib/image/) | reading and writing plain-text P3 PPM images as flat RGB values |
| [`time`](/docs/stdlib/time/) | wall-clock timestamps, monotonic timers, and sleeping |
| [`math`](/docs/stdlib/math/) | `exp` and `sqrt` for float host code; kernels use the built-in `exp` and `sqrt` |
| [`sqlite`](/docs/stdlib/sqlite/) | embedded relational database with transactions and prepared statements |
| [`json`](/docs/stdlib/json/) | high-performance JSON parsing, inspection, and generation |
| [`jwt`](/docs/stdlib/jwt/) | HS256 signing and verification for API authentication |
| [`http`](/docs/stdlib/http/) | a plaintext HTTP/1.1 server on Linux using liburing |
| [`tensor`](/docs/stdlib/tensor/) | Shapes, views and matrix operations on GPU buffers |
| [`ffi`](/docs/stdlib/ffi/) | Native C adapters with borrowed inputs and checked results |
| [`gpu`](/docs/stdlib/gpu/) | CUDA device buffers, kernel launches, and thread coordinates |
| [`strings`](/docs/design-notes/specs/#strings) | splitting, joining, searching, replacing and [building strings](/docs/guide/memory/#building-strings) |
| [`strconv` and `fmt`](/docs/design-notes/specs/#numeric-conversions-strconv-and-formatted-output-fmt) | numeric conversions and formatted output |
| [`os`](/docs/design-notes/specs/#process-arguments-and-environment-os) | command-line arguments, exit codes and environment variables |
| [`bytes`](/docs/design-notes/specs/#byte-buffers-binary-encoding-hex-and-base64-bytes) | byte buffers, binary values, hex and Base64 |
| [`sort` and `rand`](/docs/design-notes/specs/#sorting-searching-and-reproducible-randomness-sort-and-rand) | sorting, searching and reproducible random numbers |
| [`testing`](/docs/design-notes/specs/#test-runner-benchmarks-and-assertions-testing) | assertions and benchmarks |
| [`net`](/docs/design-notes/specs/#networking-and-http-client-net) | TCP, UDP and HTTP client operations |
| [`errors`](/docs/guide/errors/) | creating errors with `errors.new` and retrieving messages with `errors.message` |

{{% alert context="info" %}}

**Built into the compiler**

These packages are not written in Trux. The type checker knows their signatures, and the code generator lowers each
call to a helper in the C runtime header (`trux_runtime.h`, plus `trux_http_runtime.h` for `http` and
`trux_jwt_runtime.h` for `jwt`). Calls that produce no value are statement-only.

{{% /alert %}}

Besides packages, a few **builtins** are always available without an import:

| Builtin | Description |
| --- | --- |
| `print(a, b, ...)` | print one or more `int`, `float`, `string`, or `bool` values on one line, then a newline (statement only) |
| `assert(cond, message)` | stop with exit status `1` and an error message if `cond` is `false` (statement only) |
| `len(x)` | length of a string, array, slice, list, or map |
| `append(list, value)` | add an element to a list (statement only) |
| `cap(list)`, `reserve(list, n)` | read the capacity or reserve space for at least `n` elements |
| `remove(list, index)`, `pop(list)` | remove and return the chosen element or the last element |
| `make([]T, n)` | create a zero-filled slice of length `n` |
| `clone(x)` | deep copy of a string, array, slice, or list |

## Errors and failure {#runtime-errors}

Stdin input parsing and invalid runtime state stop the program with a message on stderr such as
`trux runtime error: invalid int input` and exit status `1`. File operations in `io`, `csv`, and `image` return explicit
`error` values that callers must handle or unpack. Each package page shows its real error messages;
[Errors and failures](/docs/guide/errors/) explains the format.
