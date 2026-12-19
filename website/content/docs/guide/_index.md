---
title: "Language guide"
description: "Every language feature, one page per topic, each with examples and the real errors it produces."
icon: "menu_book"
weight: 200
cards: false
---

This guide covers every feature of the language. If you know Go or C, most of Trux will look familiar. The differences
that matter most:

- [Function contracts](/docs/guide/contracts/) let you state what must hold before a call and what the function must return. A verified build proves them for every loaded function.
- Declare a variable with `let count int = 0` or let Trux infer the type with `let count = 0`.
- **No implicit conversions.** `1 + 2.0` is a compile error.
- **Newlines end statements.** Semicolons appear only in the three-part `for` header.
- Use `mut` for a collection that the function changes. See [ownership limits](/docs/guide/memory/#borrowing-limits).
- On the CPU, integer overflow, integer division by zero, a bad index, a nil pointer dereference, or a failed `assert`
  ends the run with a `trux runtime error`.

## Try the language

[Write and test a greeting](/docs/getting-started/first-program/) to see a complete program.
Then [read a CSV file](/docs/examples/projects-io/#csv_roster), [build a web server](/docs/examples/http-server/)
or [write a GPU kernel](/docs/guide/gpu/). If you're working with an assistant, the
[agent guide](/docs/agents/) groups syntax rules, dependencies and verification commands by task.

## Pages

| Page | Features |
| --- | --- |
| [Program structure](/docs/guide/program-structure/) | `package`, `import`, `type ... struct`, `main`, comments, names |
| [Types and values](/docs/guide/types/) | `int`, `float`, `string`, `bool`, `error`, structs, pointers `*T`, `new(T)`, literals, no implicit conversions |
| [Variables](/docs/guide/variables/) | `let`, assignment, field/pointer/map assignment, comma-ok lookup, scope |
| [Operators and expressions](/docs/guide/operators/) | arithmetic, checked integer math, `&x`, `*p`, comparison, logic, `in` |
| [Functions](/docs/guide/functions/) | parameters, returns, recursion, `mut` parameters, pointer parameters |
| [Contracts and proofs](/docs/guide/contracts/) | `requires`, `ensures`, `result`, counterexamples and verified builds |
| [Control flow](/docs/guide/control-flow/) | `if`, the three `for` forms, `break`, `continue`, `assert` |
| [Arrays, slices, lists, and maps](/docs/guide/collections/) | `[N]T`, `[]T`, `list[T]`, `map[K]V`, `make`, `append`, `delete`, `keys`, `values`, bounds checks |
| [Memory and ownership](/docs/guide/memory/) | arenas, borrowing, `new(T)`, `clone` |
| [Modules and packages](/docs/guide/modules/) | multi-file programs, `pub func`, `pub type ... struct`, imports |
| [Testing](/docs/guide/testing/) | `.test.tx` files and `trux test` |
| [Errors and failures](/docs/guide/errors/) | compile errors, runtime errors, exit codes |
| [GPU programming](/docs/guide/gpu/) | `kernel func`, device buffers, launches, `gpu.sync` |

Use the [standard library](/docs/stdlib/) to look up package functions and the
[language specification](/docs/design-notes/specs/) for the complete syntax reference.
