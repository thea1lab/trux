---
title: "Compiling to C and CUDA"
description: "The pipeline from .tx source to a native executable, with the generated C and CUDA."
icon: "conversion_path"
weight: 100
---

This page follows a program through the compiler. To watch it happen on your own code, run
`trux run --debug file.tx` and look in `tmp/trux-debug/<name>/` (see the [CLI reference](/docs/cli/#debug-output)).

```mermaid
flowchart TD
    S[".tx files"] --> LD["1. Load modules<br/>internal/modules"]
    LD --> LX["2. Lex<br/>internal/lexer"]
    LX --> PA["3. Parse to AST<br/>internal/parser"]
    PA --> MG["4. Merge into one program<br/>internal/modules"]
    MG --> TC["5. Type check: types and ownership<br/>internal/types"]
    TC --> IR["6. Build typed IR<br/>internal/ir"]
    IR --> V["Prove every function<br/>internal/verify"]
    V -- verify --> STOP["Report and exit"]
    V -- failed --> FAIL["Stop before C"]
    V -- proven build --> CG["7. Generate C<br/>internal/codegen/c"]
    CG --> TOOL["8. cc / $CC<br/>cmd/trux"]
    TOOL --> EXE["native executable"]
```

## 1. Loading modules {#loading-modules}
`modules.Load` (in `internal/modules/loader.go`) starts at the entry file and reads every file it imports, transitively:

- Relative `.tx` imports are resolved from the importing file's directory and canonicalized, so each file is loaded once.
- Importing a file also loads its same-directory siblings that declare the same package.
- Standard packages such as `io` and `gpu` are built in.
- Directory imports load one package at a time. A `trux.mod` file maps module names to local source trees.
- Cycles are detected and reported with the full import chain.

Each file is lexed and parsed separately (steps 2 and 3), then merged (step 4).

## 2. Lexing {#lexing}
`internal/lexer` turns source text into tokens (`internal/token`): keywords, identifiers, integer and float literals,
string literals (with escapes already decoded), operators, and punctuation. Whitespace and `//` comments are skipped.
Every token records its file, line, and column, which is what makes error messages point at the right place.

## 3. Parsing {#parsing}
`internal/parser` is a hand-written recursive-descent parser. Statements are parsed by looking at the first token
(`let`, `return`, `if`, `for`, `break`, `continue`, or else an expression/assignment), and binary expressions use
precedence climbing with five levels (`||`, `&&`, comparisons and `in`, `+ -`, `* / %`). The result is an AST
(`internal/ast`): a `Program` with a package name, imports, and function declarations.

## 4. Merging into one program {#merging-into-one-program}
Back in the loader, the parsed files are validated and merged:

- calls are checked against visibility rules (`pub` vs package-private, direct imports only),
- qualified calls such as `math.add` are resolved to the function they name,
- private functions are given compiler-unique internal names (prefixed `__trux_`) so two packages can each have their
  own `value()` helper,
- everything is merged into a single flat `ast.Program`.

This "name hygiene" trick lets the rest of the compiler work on one program, as if it had been written in one file. The
trade-offs are discussed in [Modules design](/docs/design-notes/modules/).

## 5. Type checking {#type-checking}
`types.Check` (in `internal/types/types.go`) walks every function and:

- assigns a type to every expression and checks every rule from the [language guide](/docs/guide/): exact type
  matches, `bool` conditions, argument counts and types, `main() int`, return on all paths, `break` only in loops, and so
  on;
- resolves every call to a user function, a builtin (`print`, `len`, `append`, ...), or a standard package member;
- tracks the **ownership origin** of every collection and string value: `borrowed` (comes from a non-`mut` parameter),
  `scratch` / `frame-owned` (allocated in this function), `owned`, or `unknown` (returned by a call). This is what
  rejects mutating a borrowed collection and decides when a returned value must be copied. Origins are merged
  correctly across `if` branches and loop exits, including `break` and `continue`;
- checks kernel parameters, device function calls and GPU operations, then records whether the launch
  uses one injected coordinate, two injected coordinates or an explicit grid and block.

The result is an `Info` table that maps AST nodes to types, origins, and resolved calls.

## 6. Typed IR {#typed-ir}
`ir.Build` (in `internal/ir/ir.go`) combines the AST with the `Info` table into a typed intermediate representation. In
the IR:

- every expression carries its type and ownership origin,
- builtins and library calls become dedicated nodes (`PrintStmt` with one type per argument, `AppendStmt`,
  `GPULaunchStmt`, `HTTPServeStmt`, ...),
- kernels are kept separately from host functions, together with how many coordinates the launch injects,
- the set of collection types used by the program is collected, so the backend knows which C types to define.

The code generator only ever reads the IR, never the AST.

## Proving contracts on typed IR {#verification}

`trux verify` and `trux build --verified` first compare the formatted source with the loaded bytes for the entry file and all dependencies. Both use the compiler's type checker and IR builder. The verifier tracks integer ranges and value identities, narrows them at branches and checks each reachable return against the declared postconditions. It checks arithmetic operations for overflow and zero divisors.

At a call, the verifier checks the callee and establishes its preconditions before using its postconditions. A separate evaluator tries concrete inputs to reproduce a failed obligation. If no witness establishes a violation, the checker reports `unknown`. The default work limit is 100,000 units per function. Exhaustion also gives `unknown`.

`trux verify` stops after the report. A verified build passes the same checked IR to the C generator only after every function passes. Contracts generate no runtime code. Explicit assertions and existing runtime guards remain. The [correctness guarantee](/docs/guide/contracts/) assumes the frontend and verifier are correct and leaves native translation outside the proof.

[How Trux proves correctness](/docs/internals/correctness/) walks through branch analysis, counterexample replay and loop termination.

## 7. Generating C {#generating-c}
`internal/codegen/c` emits a combined source for `emit-c`. It also groups
host functions by source package for [separate compilation](/docs/design-notes/modules/#separate-compilation).
A shared header defines the types and declares the functions.

### Types

| Trux | C |
| --- | --- |
| `int` | `int64_t` |
| `float` | `double` |
| `bool` | `bool` |
| `string` | `rt_string` (`{ const uint8_t* data; size_t len; }`) |
| `error` | `rt_error` (`rt_error_data*`) |
| `type Point struct` | `struct trux_s_5_Point` |
| `*Point` | `struct trux_s_5_Point*` |
| `[N]int` | `rt_array_int` (`{ int64_t* data; size_t len; }`) |
| `[]float` | `rt_slice_float` |
| `list[string]` | `rt_list_string*` (`{ rt_string* data; size_t len; size_t cap; }`) |
| `map[string]int` | `rt_map*` (type-erased open-addressing FNV-1a hash table with typed wrapper helpers) |
| `list[list[int]]` | `rt_list_list_int*`, a nested family defined in the generated file |
| `gpu.Buffer[int]` | `rt_gpu_buffer_int` on the host, `int64_t*` inside a kernel |

The runtime header defines the array, slice, and list types (and their helper functions) for `int`, `float`, `bool`, and
`string` with one macro, `RT_DEFINE_COLLECTIONS`. For nested collections, the generated file invokes the same macro for
each extra element type it needs, for example `RT_DEFINE_COLLECTIONS(list_int, rt_list_int*)`.

### A worked example

This is `examples/hello.tx`:

{{< include "examples/hello.tx" "trux" >}}

and this is what `trux emit-c examples/hello.tx` produces:

{{< include "website/outputs/generated/hello.c" "c" >}}

Things to notice:

- **Name mangling.** Functions become `trux_f_<length>_<name>` and variables `trux_v_<length>_<name>` (kernels use
  `trux_k_`). User names can never collide with C keywords or runtime helpers.
- **Two hidden parameters.** Every function takes `rt_context* trux_ctx` (the program's runtime state, including the
  durable arena) and `rt_arena* trux_result_arena` (where the caller wants returned values to live).
- **One exit path.** `return` stores into `trux_return_value` and jumps to `trux_return:`, where a function's frame arena
  (if it has one) is released. `rt_runtime_fail("missing return")` guards the impossible fall-through.
- **Checked arithmetic.** `a + b` on `int` becomes `rt_add_i64(a, b)`, which reports overflow. Float arithmetic is plain C.
- **`#line` directives.** They map the C code back to your `.tx` file, so C compiler errors and runtime errors such as
  `integer overflow in +  at main.tx:5` point at Trux source lines. The checked helpers pick up the location through
  `__FILE__` and `__LINE__`.
- **`print`** becomes one runtime call per argument (`rt_print_int`, `rt_print_float`, `rt_print_string`, `rt_print_bool`)
  followed by `rt_print_newline()`.
- **The real `main`** creates the durable arena and the context, calls the Trux `main`, frees everything, and returns
  its value as the exit code.

### Memory in generated code

- Functions that allocate local dynamic values (string concatenation, array or list literals, `make`, `clone`, IO
  results) get a **frame arena**: `rt_arena trux_frame; rt_arena_init_frame(&trux_frame, trux_ctx);` on entry and
  `rt_arena_deinit(&trux_frame);` on exit. Functions that don't allocate skip it.
- Returning a value that lives in the frame copies it into `trux_result_arena`, for example
  `trux_return_value = rt_slice_int_clone(trux_result_arena, ...)`. Returning a view of a parameter does not copy. For `make([]int, 100)[lo:hi]` with local bounds, the compiler checks the range against 100 and allocates just `hi - lo` zeroed elements.
- Loops whose allocations cannot escape an iteration take an arena mark at the top of each iteration and rewind to it
  at the end (`rt_arena_mark_current` / `rt_arena_rewind`), so temporary strings built in a loop are reclaimed every
  iteration.
- Arena chunks are recycled through a pool in `rt_context`, so short-lived frame arenas are cheap.

### Other lowering details

- `&&` and `||` short-circuit, and expressions with side effects are evaluated left to right through temporaries.
- Indexing goes through bounds-checked helpers such as `rt_slice_int_get` and `rt_slice_int_set`.
- `assert` reports the Trux file, line, and column on failure.
- Standard library calls become calls to runtime helpers (`io.readLine()` → `rt_read_line`, `time.monotonicNanos()` →
  a monotonic clock helper, and so on).

## 8. Calling the C compiler {#calling-the-c-compiler}
`cmd/trux/compile.go` writes the generated file and the runtime headers into a temporary directory (or `out/<name>/` for
`emit-c`) and runs:

| Program | Command |
| --- | --- |
| host program with one translation unit | `$CC -std=c11 -O2 -march=native -mtune=native -ffp-contract=off main.c -o main -lm` (`-O0` with `--debug`; default `CC=cc`) |
| multi-package host build | preprocess each unit, reuse or compile its object and link all objects with `-lm` |
| uses `http` | the same, plus `-D_GNU_SOURCE -pthread -luring`; `trux_http_runtime.h` is included |
| declares a `kernel func` | `$NVCC main.cu -o main -O2 -arch=native --fmad=false -Xcompiler -ffp-contract=off --extra-device-vectorization -Xcompiler -O2,-march=native` (default `NVCC=nvcc`) |
| kernel and `http` | the CUDA command, plus `-D_GNU_SOURCE -Xcompiler -pthread -luring`. `nvcc` does not accept `-pthread` itself |
| kernel and `json` or `jwt` | the CUDA command also links the cached `yyjson` object built with `$CC`. `jwt` adds the same `-ljwt`, jansson, and OpenSSL flags as a CPU build |

Trux writes `trux_runtime.h` and the headers required by imported packages next to the generated source.

## CUDA output

When a program declares at least one `kernel func`, the generated file is `.cu` and starts with
`#define TRUX_RUNTIME_CUDA 1`, which makes the runtime header include `cuda_runtime.h` and define the GPU helpers.

Each kernel becomes a `__global__` function. Here is the kernel from `examples/gpu_matrix_multiply.tx`:

{{< include "examples/gpu_matrix_multiply.tx:15:25" "trux" >}}

{{< include "website/outputs/generated/matmul_kernel.cu" "cpp" >}}

- Because the kernel is launched with `gpu.launch2d`, its first two parameters (`row`, `col`) are not real parameters.
  They are computed from `blockIdx`, `blockDim`, and `threadIdx`, and the launch extents are passed as hidden
  `trux_dim_x` / `trux_dim_y` parameters. The body is wrapped in a bounds check, so threads outside the grid do nothing.
- `rt_gpu_arg` validates each allocation and records which arguments the kernel may write.
  A kernel receives a pointer and length in `rt_gpu_view`. Ordinary accesses use `rt_gpu_at`.
  For proven disjoint rows, including reflected columns such as `width - 1 - j`, `rt_gpu_rows_fit` checks the span at launch. If every guard passes,
  `rt_gpu_row_at` can skip the repeated index checks. A failed guard keeps bounds checks and race tracking.
  With `--debug`, Trux checks every access and records the first invalid index.
- Integer arithmetic still uses `rt_add_i64` and friends. Inside device code (`__CUDA_ARCH__`) those macros switch to
  `__device__` versions that execute a `trap` instruction on overflow instead of printing a message.

On the host side, the launch becomes a CUDA triple-chevron call with the grid computed from the extents, followed by an
error check:

{{< include "website/outputs/generated/matmul_launch.cu" "cpp" >}}

`gpu.from` allocates a device buffer and copies the host data into it. `gpu.to` copies data back.
The runtime tracks each allocation by ID. `gpu.free` invalidates every alias immediately and can return
the storage to a [reuse pool](/docs/design-notes/gpu/#reusing-device-memory). Returning a new buffer
transfers ownership to the caller. A loop can release buffers in local records after each iteration
when the compiler proves that no handle escapes. Otherwise an enclosing scope retains them.

## Formatting and the language server

`internal/formatter` reuses the lexer and parser to pretty-print source (`trux fmt`), and `tooling/lsp` reuses the parser,
module loader, type checker and verifier to publish diagnostics in editors. See the [codebase tour](/docs/internals/architecture/).
