---
title: "ffi"
description: "Call a C adapter with scalar values and borrowed buffers."
icon: "link"
weight: 495
---

Use `import "ffi"` to call a trusted C adapter in a header beside the
calling Trux file. The compiler copies that header into the build and
includes it after the runtime. The header can use the C standard library.

{{< include "examples/projects/native_stats/main.tx" "trux" >}}

## Adapter signature

`ffi.callInt(header, symbol, args...)` returns `(int, error)`.
`ffi.callFloat(header, symbol, args...)` returns `(float, error)`.
Both names must be string literals. Use a local filename such as
`"native.h"` and a C function name such as `"find_byte"`.

The C function returns an `int` status. Its first parameter points to
the result, either `int64_t*` or `double*`. Write the result before
returning zero. A nonzero status produces a zero result and a Trux error.
Returning a nonfinite double also produces an error.

| Trux input | C parameters |
| --- | --- |
| `int`, `int32`, `uint32`, `uint8` | `int64_t`, `int32_t`, `uint32_t`, `uint8_t` |
| `float`, `float32`, `bool` | `double`, `float`, `bool` |
| `string` | `const uint8_t*`, then `size_t` byte length |
| `[]T` for a numeric or boolean type | `const T*` in the corresponding C type, then `size_t` element count |

## Borrowing and cleanup

Trux owns the input and output storage. Read borrowed inputs only during
the call. Never retain, modify or free them. An empty input may have a
null pointer. Strings can contain zero bytes and have no guaranteed
terminator. Copy the bytes if a C API needs a terminated string.

The adapter owns any resources it opens. Release them on success and
failure. The example uses `strtod` on a temporary copy and `memchr` on
a borrowed slice.

{{< include "examples/projects/native_stats/native.h" "c" >}}

Trux verifies the caller with an unknown result and a possible error.
It trusts the adapter to follow the borrowing rules and return normally.
Review the C code and run it under sanitizers before using it.
