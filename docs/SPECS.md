# `trux` Language Specification

## Goal

Trux is a Go-inspired language with [function contracts](#function-contracts). A verified build requires mathematical proofs on typed IR for every loaded function before the compiler generates C.

`trux` is not Go-compatible. It borrows simple syntax ideas from Go while keeping the compiler small enough to understand end to end.

The compiler is written in Go. The C backend invokes `cc` or `$CC`. The CUDA backend invokes `nvcc` or `$NVCC` after verifying the kernel and launch contracts. Sections below describe the wider syntax, including features currently blocked by verification.

Source-level identifiers use lower camelCase. See [Naming](NAMING.md) for the builtin naming pattern and the distinction between source names and internal implementation names.

## Compiler Pipeline

`trux` uses this pipeline:

```text
source code
  -> lexer
  -> parser
  -> AST
  -> type checker
  -> typed IR
  -> mandatory proof step (verify stops here, build continues to C)
  -> C or CUDA code
  -> cc/$CC or nvcc/$NVCC
  -> executable
```

The typed IR is a separate checked representation consumed by the C backend. It stores resolved function calls, resolved builtin calls, variable types, expression types, function signatures, and ownership metadata for dynamic values.

## Program Shape

Every source file starts with a package declaration:

```trux
package main
```

The compiler accepts an entry file plus transitive source file, directory and manifest imports. A runnable program must define:

```trux
func main() int
```

The generated C program contains a real `main` function that creates the runtime context, calls the Trux `main`, and returns its integer exit code.

A `trux.mod` file names a module and its local dependencies. Use `import "gradebook/policy"` to load a package by module path or `import "./policy"` to load a relative directory. Directory imports require one package name across all production files and exclude tests. See [module resolution](MODULES.md).

Importing a source file also loads same-directory sibling `.tx` files that declare the same package. The entry file does not auto-load siblings. Functions without `pub` are package-private inside that same-directory package group and are called unqualified. `pub func` is required for external package-qualified calls.

## Types

Supported scalar types:

```text
int (also spelled int64)
int32
uint8
uint32
float (also spelled float64)
float32
string
bool
error
```

An `int` (or `int64`) is a signed 64-bit integer (`int64_t`), `int32` is a signed 32-bit integer (`int32_t`), `uint8` is an unsigned 8-bit integer (`uint8_t`), and `uint32` is an unsigned 32-bit integer (`uint32_t`). A `float` (or `float64`) is a 64-bit IEEE 754 float (`double`) and `float32` is a 32-bit IEEE 754 float (`float`). `int64` and `float64` are explicit spellings of `int` and `float` and are interchangeable with them. Integer literals are decimal, including those with leading zeros. Untyped integer literals adapt in typed contexts to `int32` (`[-2147483648, 2147483647]`), `uint8` (`[0, 255]`), or `uint32` (`[0, 4294967295]`), and untyped float literals adapt to `float32` when a typed context expects `float32`. Integer literals never implicitly become floats, and typed variables never implicitly convert across distinct numeric types.

Supported multiple return types:

```text
(T1, T2, ...)
```

Functions can return multiple values using parenthesized return types, e.g. `(int, error)` or `(string, int, bool)`. The `error` type represents an explicit error value; `nil` represents the absence of an error.

Supported composite, pointer, and collection types:

```text
type Name struct { ... }
*T
[N]T
[]T
list[T]
map[K]V
```

Structs group named fields (`type Name struct { field T }`, or `pub type Name struct` when exported across packages). Recursive structs by value are rejected; recursive references must go through `*T` or a dynamic collection. Pointers `*T` support `&x`, `*p`, `new(T)`, `nil`, and single-level auto-dereferencing on field access (`p.field`). Maps `map[K]V` require a key of type `int` (`int64`), `int32`, `uint8`, `uint32`, `string`, `bool`, or `*T` and support `make(map[K]V)`, `make(map[K]V, cap)`, map literals `map[K]V{k: v}`, single-value lookup `m[k]`, comma-ok lookup `let v V, ok bool = m[k]`, `delete(m, k)`, `len(m)`, `keys(m)`, `values(m)`, `mut` parameters, and `clone(m)`.

Collection element types may be scalars, structs, pointers, or further collections. Nested lists, slices, and arrays are supported. `examples/jagged_lists.tx` and `examples/nested_slices.tx` cover that shape. `gpu.Buffer` elements may be `int` (`int64`), `int32`, `uint8`, `uint32`, `float` (`float64`), or `float32`.

Supported GPU device buffer types:

```text
gpu.Buffer[int]
gpu.Buffer[int32]
gpu.Buffer[uint8]
gpu.Buffer[uint32]
gpu.Buffer[float]
gpu.Buffer[float32]
```

GPU buffers require `import "gpu"` for operations. They are device memory handles, not host collections.

Current C mappings:

```text
int / int64     -> int64_t
int32           -> int32_t
uint8           -> uint8_t
uint32          -> uint32_t
float / float64 -> double
float32         -> float
bool            -> bool
string          -> rt_string
error           -> rt_error (rt_error_data*)
(T1, T2, ...)   -> trux_tuple_T1_T2
```

A `trux` string is not a raw C `char*`. It is represented as:

```c
typedef struct {
    const uint8_t* data;
    size_t len;
} rt_string;
```

## Function contracts

Every loaded function needs a proven postcondition, including unused helpers, imports, kernels and `main`. Service entry points use `serving` to specify ongoing operation. The entry point cannot have preconditions. The compiler checks formatting on the same source snapshot it lowers to typed IR. Missing, disproven and inconclusive proofs stop `verify`, `build`, `run`, `emit-c` and `test` before C generation. Test functions and the generated harness get an implicit zero exit status contract. All their assertions must hold. The compatibility flags `--all` and `--verified` default to true and cannot disable verification.

```trux
func divide(a int, b int) int
  requires b > 0
  ensures result == a / b
{
  return a / b
}
```

Write one or more boolean clauses after the return type. The formatter puts each clause on a separate line. The words `requires` and `ensures` remain ordinary identifiers elsewhere.

- The caller must establish every `requires` clause. Without one, the function must work for all inputs. Strict verification requires an unconditional `main`.
- A returning function must terminate normally and satisfy every `ensures` clause for all inputs that meet its preconditions. Parameters refer to their values on entry. The name `result` denotes the return value and is reserved for postconditions in contracted functions.
- Contract expressions can use scalar literals, comparisons, boolean operations, checked arithmetic, scalar struct fields, indexing, `min`, `max`, `len` and `allBetween`. User functions cannot appear in contracts.
- Place loop clauses after the loop header, before the opening brace. Each `invariant` is boolean and each `decreases` expression is an integer. See [the countdown example](https://github.com/thea1lab/trux/blob/main/examples/projects/verified_loops/main.tx).

Run `trux verify examples/projects/scorebook/main.tx` for a full report. A replayed violation gives `disproven`. A proof the checker cannot finish gives `unknown`. Both fail.

The verifier tracks signed 64-bit integers, booleans, byte lengths, string literals and finite binary64 values. It checks arithmetic, bounds, branches, assertions and function calls. Float operations round separately. Possible division by zero, overflow or a nonfinite result stops the proof.

**Loops and recursion.** Trux can check every iteration of a short loop. For longer loops, an inductive proof can track several scalar locals. Write an `invariant` for each fact that must survive an iteration. With a single counter, use a positive literal step toward the bound. Trux checks entry, preservation, progress and exit. It also recognizes some counted loops, including string builder appends and integer reductions. The integer benchmark checks every transition and charges the proof budget in batches of up to 8,192 operations.

Use multiple `decreases` clauses for counters that reset. Trux compares the values in declaration order. At each loop head that enters the body, all measures must be nonnegative. On each path, the first counter that changes must decrease by a positive integer literal. Later counters can reset. Use distinct local integers and write an invariant for each lower bound. The body can branch, update other scalar locals and check assertions. Each path must prove progress, including any update in the loop header.

```trux
let outer = 2
let inner = 3
for outer > 0
  invariant outer >= 0
  invariant inner >= 0
  decreases outer
  decreases inner
{
  if inner > 0 {
    inner -= 1
  } else {
    outer -= 1
    inner = 3
  }
}
```

Trux keeps exact counter values when the loop can fit the work budget. For longer loops, it can infer bounds for a nonnegative local counter that moves one step at a time toward a literal limit. The body can print values or assert facts about them. Trux submits the inferred bounds to the same checks as explicit invariants.

On small integer domains, recursive calls can use earlier proven cases. Direct and mutually recursive functions with matching integer parameters and an `int` or `bool` result can use the same ordering. For example, `walk(x, y - 1)` and `walk(x - 1, 10)` both make progress. Pass earlier parameters unchanged, subtract a positive literal from the first changed one and prove every new argument nonnegative. Each call must also meet its preconditions. Mutual induction requires direct calls. If a callback could participate in the cycle, Trux checks the possible targets and rejects unresolved recursion.

**Collections and memory.** Use `requires len(values) <= 10` and `requires allBetween(values, 0, 200)` to bound a sequence and its integer elements. Both endpoints are inclusive. Float collections take float endpoints. Trux can enumerate admitted lengths with symbolic elements. It tracks selected array and slice views, returned subslices, list growth, map entries, nested rows, clones and fresh heap records. The ordinary mutation rule allows one leading mutable collection or a live, exclusive reference to an integer record with a list field. Use a separate statement or bind the call result to a local. Postconditions refer to entry values. The caller also receives the updated storage, including changes visible through its views.

For indexed reads and writes, prove `i >= 0 && i < len(values)`. Lists and slices of scalar values need no declared maximum length for these operations. For nested arrays and jagged collections, prove the row bound before checking `col >= 0 && col < len(rows[row])`. Each proof applies to the selected row. A cell write preserves its length. Replacing a row can change the length and invalidate an earlier bound. See [the verified index example](https://github.com/thea1lab/trux/blob/main/examples/verified_index.tx).

For several mutable arguments the proof requires disjoint local outputs and fixed collection lengths. Two returned integer lists use `result0` and `result1` in postconditions. Cloning a pointer graph preserves cycles and repeated references. The verifier also tracks fresh scalar collections in these records. A top-level conditional can reconnect local nodes. For branches made of field or indexed field stores, Trux can check the rest of the function separately on each graph. The proof follows nested pointers and tracks integer element writes through aliases, including previously created slices. Both paths must return.

**Input and output.** Operations such as `io.tryReadInt`, file reads and CSV parsing can fail. Check the error and validate lengths before indexing. Directory listings have unknown lengths. Check the length before indexing or removing an entry. An inductive loop cannot assume that the length stays fixed after a removal. Creating or removing a directory can fail, and later path queries can observe independent changes. TCP writes and UDP sends can report any byte count up to the payload length. If the TCP write error is `nil`, the runtime sent the full payload to the local socket. Failed TCP reads and UDP receives return empty data. A failed UDP send reports zero bytes. A failed TCP write can still send part of the payload. A successful write does not guarantee receipt by the peer. Trux tracks lifetimes for selected JSON and SQLite operations, including the obligation to finalize statements before closing the connection. A status contract such as `ensures result == 0 || result == 1` allows either outcome. It leaves the content of the output, the database and the reason for failure unspecified.

**Servers.** Use `ensures serving(8080)` on a server entry point. Trux checks the static route table, the listening port and a zero return on normal shutdown. A route must answer once or transfer its live request to a checked GPU continuation. Middleware returns zero to continue or one after answering. A failed startup model check may return status 1 before listening. The contract permits indefinite service. It makes no promise about availability, authentication policy or network delivery.

**CUDA.** Trux recognizes specific kernel bodies. Each launch must establish the shape, storage and arithmetic obligations for the operation. A kernel declaration alone cannot establish those facts for a particular caller.

| Contract | Property checked |
| --- | --- |
| `dst[i] == i` or `dst[i + base] == i` | Each lane writes its index once to an integer buffer. The [launch](https://github.com/thea1lab/trux/blob/main/compare.tx) must cover the whole buffer and prove that any offset is zero. |
| `scales(data, factor)` | Each active lane multiplies its own element in a float buffer by a literal factor. |
| `gather(data, keys, out)` | Each lane writes `out[i] = data[keys[i]]`. The verifier checks integer keys against the input float view. The output must be disjoint from both inputs. Keys can repeat. |
| `pointwise(data, (data[i] + 1.0) * 2.0)` | The kernel stores the declared expression in its own lane. The checker matches the operation order and checks each intermediate value at launch. Supported expressions use float literals, reads of `data[i]`, negation and the four arithmetic operators. |
| `relu(data)` | A 1D kernel uses `if data[i] < 0.0 { data[i] = 0.0 }`. The launch must cover the entire initialized float buffer. |
| `matmul(a, b, out, n)` | Each output cell is the row by column dot product of two square integer matrices. |
| `jacobi(src, dst, width, height)` | Borders stay unchanged. Each interior cell is the truncated mean of the center and four neighbors. |
| `rotateRGB(src, dst, width, height, stride, turns)` | A clockwise rotation by zero through three quarter turns copies all three channels per pixel. |
| `conv3Relu(input, weights, output, width, height, inCh, outCh)` | A 3×3 convolution skips taps outside the image and clamps negative sums to zero. |

The host convolution requires `fitsConv3` with the same arguments. Input and weight magnitudes are at most 10⁶⁰. The input, weights and output must have lengths `width * height * inCh`, `9 * inCh * outCh` and `width * height * outCh` respectively. The output must be separate. The initializer uses `fitsRamp(values, step, limit)` for `0 < step <= limit <= 1` and `ramp(values, step, limit)` for a sequence starting at `step` and restarting when the next sum exceeds `limit`. These rules require the recognized loop forms. Trux compares entire grid computations by their operations, dimensions and input versions, and checks synchronization and release.

**Model inference.** Start `main` with `if !gpu.tryMount(path, layout) { return 1 }` using a literal path and layout. The verifier checks each declared layout separately. At runtime the loader checks names, types, shapes, finite ranges and declared integer counts before publishing tensors. A file must satisfy at least one complete layout. A successful build alone says nothing about the file that will be supplied.

| Operation | Proof obligation |
| --- | --- |
| `rbf` | A lane computes the exponential of the negative scaled squared distance. The scale is nonnegative. |
| `denseLayer` | Each output uses a bias and a complete row dot product, with optional ReLU. The host version requires `fitsDense`. |
| `embedding`, `normalizeRows` | Token and position lookups stay in bounds. Normalization uses a sum of squares and a strictly positive epsilon. |
| `projection`, `residual` | Weight offsets and row strides fit. A residual update needs an initialized destination. |
| `causalScores`, `causalSoftmax`, `weightedRows` | Each head reads only the initialized triangle. Each softmax prefix includes its maximum, so its denominator is at least one. |

The host attention operations take the lane count first and require `fitsTensor` over their parameters. A checked sequence of layers must establish the dimensions, disjoint outputs, finite intermediate values and initialized prefixes for every permitted row count. These rules assume binary64 operations with separate rounding, a correctly rounded square root and an exponential that maps nonpositive inputs to [0, 1] with `exp(0) == 1`.

Counted loops can carry scalar invariants and numeric buffers. The verifier checks the invariant on entry, checks a complete iteration from an arbitrary permitted state and requires a decreasing measure. It expands element bounds until another iteration cannot expand them further. The checker can reject a safe program when the bound is too imprecise.

**Limits.** General pointer graphs, arbitrary aliases, unrestricted recursion and arbitrary CUDA programs remain unsupported. An unsupported operation or an exhausted proof budget fails verification. Proofs assume sufficient resources, working streams and clocks, and the modeled behavior of the libraries, HTTP dispatcher and CUDA execution environment.

A proof covers only the stated properties and modeled safety checks. A contract such as `ensures result >= 0` would still allow a score function that always returns zero. The `capScore` contract in `examples/projects/scorebook/scores.tx` specifies the exact answer. The checker trusts the frontend and its own proof rules. It does not verify C generation, the runtime or the native compiler.

## Functions and Variables

Functions must declare parameter types and return type:

```trux
func add(a int, b int) int {
  return a + b
}
```

Collection parameters are read-only unless the parameter is marked `mut`:

```trux
func push(mut xs list[int], value int) int {
  append(xs, value)
  return len(xs)
}
```

`mut` is valid only on array, slice, list, and map parameters in ordinary functions. Calls do not repeat `mut`; the type checker enforces that the argument has mutable ownership.

Collection fields of a struct passed by value are borrowed. Pass a pointer to the struct for in-place updates.
The checker tracks nested collection fields of local structs separately across assignments, branches and loops.
A writable pointer must not gain access to borrowed storage through a later assignment.
To append a borrowed collection to a list or store it by index, use `clone` to make an independent copy.
The checker also requires a copy for these stores when it cannot establish mutable ownership.

Variables use `let` with either an explicit type or local type inference:

```trux
let x int = 10
let y = 20
let v, ok = counts["a"]
```

When a `let` declaration omits its type, the compiler infers it from the initializer while keeping all numeric conversions explicit. Initializers whose type cannot be inferred (`nil` and `gpu.alloc(n)`) require an explicit type.

Compile-time constants use `const` at package level (with optional `pub` for cross-package export, accessed as `pkg.name`) or inside functions, blocks, and GPU kernels:

```trux
pub const maxItems = 100
const scale float32 = 0.5
const doubled = maxItems * 2
```

Constants support `int`/`int64`, `int32`, `uint8`, `uint32`, `float`/`float64`, `float32`, `bool`, and `string` (numeric and `bool` inside GPU kernels). Constant expressions are evaluated and range-checked at compile time, cannot be reassigned, and cannot have their address taken.

Assignment updates an existing variable and must preserve its type:

```trux
x = x + 1
```

Block-local variables are scoped to the block where they are declared.

### Struct methods

A declaration such as `func (p Price) cost(units int) int` defines an
ordinary host function with a receiver. The receiver must be a struct
declared in the same package or a pointer to one. A value receiver takes
the same copy as an ordinary argument. A pointer receiver requires a
pointer at the call site. No implicit address or dereference occurs.
Methods use their own names on each receiver type. A value receiver and
a pointer receiver on the same struct cannot share a method name.

In `price.cost(3)`, the receiver is evaluated once before the remaining
arguments. Resolution uses its static type. Methods use function contracts,
including conditions on receiver fields. Only `pub func` methods are
available to direct imports. Method declarations cannot add type parameters.

### Function values

A parameter or local of type `func(int) bool` holds a named host function
that takes one integer and returns a boolean. Write `func(int, int) int` for
two inputs. Argument and result types must match exactly. Each must be
numeric or boolean. A callback has one result and takes no mutable arguments.

Use the function name without parentheses to pass it, including a public
name such as `scores.passing`. Call a local or parameter with ordinary call
syntax. Reassignment changes subsequent calls. A deferred call captures
both the selected function and its arguments when the defer executes.

The verifier checks the preconditions of every possible target. For a
callback parameter it considers all functions of that signature used as
values in the program. Function values have no captured environment.
Entry points, kernels, device functions and methods cannot serve as callbacks.

### Generic functions

An ordinary host function may declare one or more distinct type parameters
after its name, as in `func first[T](xs []T) T`. Supply the types explicitly
at each call, including calls across packages. The compiler specializes
each used combination once before checking types, ownership and contracts.
Parameters can appear inside collection types, local declarations and
calls to other generic functions. An operation must be defined for the
concrete types used. For example, an ordered comparison works on `int` and
`float`, while a call with an unordered struct fails to type-check.

Templates do not generate executable code until instantiated. An unused
template has no verified instances. Recursive calls must preserve the
type arguments. The entry function, kernels and device functions cannot
declare type parameters.

## Expressions

Supported expressions include:

```text
integer literals
float literals
string literals
boolean literals
variables
function calls
qualified imported function calls
parenthesized expressions
binary arithmetic
comparisons
string containment
collection literals
indexing
slicing
make([]T, n)
clone(x)
len(x)
nil
errors.new(message)
errors.message(err)
io.readLine()
io.tryReadInt()
io.readInt()
io.readFloat()
io.readBool()
io.env()
io.readFile(path)
io.writeFile(path, contents)
csv.read(path, columns)
csv.write(path, cells, columns)
image.width(path)
image.height(path)
image.readPpm(path)
image.readPpmSized(path, width, height)
image.writePpm(path, pixels, width, height)
time.nowUnixMillis()
time.monotonicNanos()
gpu.alloc(n)
gpu.from(host)
gpu.to(device, host)
gpu.launch1d(kernel, n, args)
gpu.launch2d(kernel, width, height, args)
gpu.globalX()
gpu.globalY()
gpu.globalZ()
gpu.threadX()
gpu.threadY()
gpu.threadZ()
gpu.blockX()
gpu.blockY()
gpu.blockZ()
gpu.blockDimX()
gpu.blockDimY()
gpu.blockDimZ()
```

Imported public functions must be called through the package declared by the imported file. Multiple direct imports may declare the same package name, and the shared package qualifier resolves across all uniquely named public functions in those package groups:

```trux
import "math/add.tx"
import "math/mul.tx"

let total int = math.add(1, 2)
let product int = math.mul(3, 4)
```

Arithmetic and bitwise operators:

```text
+ - * / % & | ^ << >> ~
```

Arithmetic requires matching numeric operands (`int`/`int64`, `int32`, `uint8`, `uint32`, `float`/`float64`, or `float32`). Remainder (`%`) and bitwise operators (`&`, `|`, `^`, `<<`, `>>`, unary `~`) require matching integer operands. Unary `-` is rejected at compile time on unsigned types (`uint8`, `uint32`). The compiler does not implicitly convert between numeric types.

Integer `+`, `-`, `*`, and `/` trap on signed overflow for `int` and `int32`, and on unsigned overflow or underflow for `uint8` and `uint32`. Integer `/` also traps on division by zero, and `%` traps on a zero divisor. Bitwise shifts (`<<`, `>>`) require shift counts in `[0, bitWidth - 1]` and trap out-of-range counts; right shift is logical on unsigned integers and arithmetic (sign-extending) on signed integers. Precedence follows Go: `*`, `/`, `%`, `<<`, `>>`, and `&` bind tighter than `+`, `-`, `|`, and `^`, which bind tighter than comparisons (`==`, `!=`, `<`, `<=`, `>`, `>=`). Both arithmetic and shift failures are Trux runtime errors on the host and device traps inside GPU kernels. Float arithmetic follows IEEE 754 for both `float` and `float32`. Float division by zero produces an infinity rather than a Trux runtime error.

### Explicit Numeric Conversions

Convert explicitly between numeric types using type-call syntax on both the host and inside GPU kernels:

```trux
int(expr)
int64(expr)
int32(expr)
uint8(expr)
uint32(expr)
float(expr)
float64(expr)
float32(expr)
```

Conversions accept exactly one numeric operand (`int`/`int64`, `int32`, `uint8`, `uint32`, `float`/`float64`, or `float32`). Converting `string`, `bool`, or any non-numeric type is a compile-time error.

- Integer to float (`float(i)`, `float64(i)`, `float32(i)`) and float narrowing (`float32(f)`) use IEEE 754 round-to-nearest-even. For example, `float(9007199254740993)` (`2^53 + 1`) rounds to `9007199254740992.0`, and `float(9007199254740995)` (`2^53 + 3`) rounds to `9007199254740996.0`.
- Lossless integer and float widenings (`int(i32)`, `int(u8)`, `int(u32)`, `int32(u8)`, `uint32(u8)`, `float(f32)`) are exact.
- Narrowing or sign-changing integer conversions check exact target bounds (`[-2147483648, 2147483647]` for `int32`, `[0, 255]` for `uint8`, `[0, 4294967295]` for `uint32`). Out-of-range values fail at runtime on the host (`trux runtime error: ... conversion out of range`) and trap on the GPU (`asm("trap;")`).
- Float to integer (`int(f)`, `int32(f)`, `uint8(f)`, `uint32(f)`) truncates the fractional part toward zero after checking finiteness and range:
  - `int(float)` and `int(float32)` accept finite values in `[-9223372036854775808.0, 9223372036854775808.0)` (`[-2^63, 2^63)`). The largest representable `float` accepted is `9223372036854774784.0` (`2^63 - 1024`), and `-9223372036854775808.0` (`-2^63`) maps to `INT64_MIN`.
  - `int32(float)` accepts finite values in `(-2147483649.0, 2147483648.0)` so values whose truncated integer is in `[-2147483648, 2147483647]` succeed.
  - `int32(float32)` accepts finite values in `[-2147483648.0f, 2147483648.0f)`.
  - `uint8(float)` and `uint8(float32)` accept finite values in `[0.0, 256.0)`.
  - `uint32(float)` and `uint32(float32)` accept finite values in `[0.0, 4294967296.0)`.
  - `NaN`, `+Inf`, `-Inf`, and out-of-range values fail with a `trux runtime error` on the host and trap on the GPU with identical boundary checks.

Comparison operators:

```text
== != < <= > >=
```

Comparisons return `bool`. Numeric ordering comparisons require matching numeric operands. Equality supports matching `int`, `float`, `string`, and `bool` operands.

String containment uses `in`:

```trux
let found bool = "ux" in "trux"
```

The left operand is the needle. The right operand is the haystack. Both operands must be `string`, and the result is `bool`.

String concatenation uses `+`:

```trux
let name string = "trux" + " compiler"
```

Concatenated strings are dynamic strings allocated in compiler-managed memory. String literals point at static storage.

## Statements

Supported statements:

```text
let
assignment
indexed assignment
return
defer call(...)
if / else if / else
switch / case / default
for
print(...)
assert(condition, message)
append(list, value)
reserve(list, minCap)
remove(list, index)
pop(list)
time.sleepMillis(ms)
let part gpu.Buffer[int] = gpu.view(device, start, end)
gpu.copyToDevice(host, device)
gpu.copyToHost(device, host)
gpu.launch(kernel, gridX, gridY, gridZ, blockX, blockY, blockZ, args...)
gpu.launch1d(kernel, n, args...)
gpu.launch2d(kernel, width, height, args...)
gpu.from(host)
gpu.to(device, host)
gpu.sync()
gpu.free(device)
```

`if` and `for` conditions require `bool` values. `for` supports condition-only, infinite, three-part and range loops.

```trux
if x > 5 {
  print("big")
} else if x == 5 {
  print("exact")
} else {
  print("small")
}

for x < 10 {
  x = x + 1
}

for {
  print("forever")
}

for let i int = 0; i < 10; i = i + 1 {
  print(i)
}
```

### Range loops and compound assignments

`for let value in source` evaluates `source` once. Each iteration declares fresh loop variables. A binding can include its exact type or use `_` to discard the value.

| Source | One binding | Two bindings |
| --- | --- | --- |
| `int` | Integers from zero up to the exclusive bound | Invalid |
| Array, slice or list | Element | Index and element |
| String | One-byte string | Byte offset and one-byte string |
| Map | Key | Key and value |

Nonpositive integer bounds produce no iterations. GPU kernels support integer ranges. Sequences capture the initial length and read each element when visited, so appends do not extend the loop and removals stop the loop as soon as the index reaches the current length. Maps capture the initial keys in insertion order. Each iteration looks up its key again, skips absent keys and reads the current value. A key deleted and reinserted before its turn keeps its original place in this traversal.

The operators `+=`, `-=`, `*=`, `/=`, `%=`, `&=`, `|=`, `^=`, `<<=` and `>>=` accept one writable target and use the corresponding binary operator's types and runtime checks. String `+=` concatenates. Trux evaluates the target once, reads the old value, evaluates the right operand and writes the result back to the saved target. For an indexed target it saves the collection and index, so list growth during the right operand preserves the destination. A missing map entry supplies the value type's zero value.

### Enums and `switch` statements

Declare an enum type with `type Name enum { ... }` (or `pub type Name enum { ... }` to export it from a package). An enum must declare at least one unique variant. Reference variants as `Name.Variant` (or `pkg.Name.Variant` across packages).

```trux
type Color enum {
  Red
  Green
  Blue
}
```

Enums are nominal, comparable scalar values backed by dense zero-based ordinals in declaration order. Zero initialization produces the first variant. Enums support `==`, `!=`, `print` (prints the variant name), constants, collections, map keys, struct fields, contracts, and GPU kernel parameters and locals. There is no implicit conversion between enums and integers.

`switch value { case v1, v2: ... default: ... }` evaluates `value` once, compares case expressions top-to-bottom and left-to-right, and runs the first matching branch with no implicit fallthrough. Supported scrutinee types are enums, integers (`int`, `int32`, `uint8`, `uint32`), `bool`, and `string` (on host; GPU kernels support enums, integers, and `bool`). `break` and `continue` inside a `switch` target the enclosing `for` loop.

Missing-case rules:

- **Enum switches must be exhaustive.** Every variant of the enum must appear in a `case` clause unless a `default:` clause is present. Missing variants are a compile-time error listing the uncovered variants.
- **Non-enum switches (`int`, `int32`, `uint8`, `uint32`, `bool`, `string`)** do not require `default:`. If no case matches and there is no `default:`, control continues after the `switch`.
- Duplicate constant case values and duplicate `default:` clauses are compile-time errors.
- Exhaustive switches (any `switch` with `default:`, an enum `switch` covering all variants, or a `bool` `switch` covering both `true` and `false`) satisfy return-path analysis when every branch returns.

### Deferred cleanup (`defer`)

`defer call(args...)` schedules a function, builtin, or standard library call to run when the enclosing host function returns. `defer` requires a call expression and is not permitted inside GPU kernels. Any return value (including `error` or tuples) from a deferred call is discarded.

Execution and ordering rules:

- **Argument evaluation:** Arguments to `defer` are evaluated immediately when the `defer` statement executes and stored in the function frame. Later mutations to local variables do not alter captured argument values.
- **LIFO ordering:** Registered deferred calls run in strict last-in, first-out (LIFO) order when the enclosing function returns. Only `defer` statements actually reached on the taken control-flow path run. If a `defer` executes inside a loop, each executed iteration registers an entry and all entries run in LIFO order when the function returns.
- **Early returns and error values:** When any `return` statement executes (including early returns and functions returning a non-nil `error`), Trux first evaluates the return expression(s) and copies returned dynamic values into the caller's result arena, then runs all registered deferred calls in LIFO order while the function's frame arena is still live, and finally releases the function frame and returns the saved result.
- **Fatal runtime traps:** Runtime errors (`assert` failure, out-of-bounds access, integer overflow) terminate the process immediately via `rt_runtime_fail` without running deferred calls.

`print` supports one or more scalar arguments:

```trux
print("count: ", 3, " ", true)
```

The typed IR decides which runtime function each argument needs:

```text
print(int)     -> rt_print_int
print(int32)   -> rt_print_int32
print(uint8)   -> rt_print_uint8
print(uint32)  -> rt_print_uint32
print(float)   -> rt_print_float
print(float32) -> rt_print_float32
print(string)  -> rt_print_string
print(bool)    -> rt_print_bool
print(error)   -> rt_print_error
```

`assert` is statement-only. It requires a `bool` condition and a `string` message. If the condition is false at runtime, the generated app writes a runtime assertion error to stderr and exits with status `1`:

```trux
assert(len(items) > 0, "items must not be empty")
```

## Error Handling and Multiple Returns

Trux uses Go-style explicit error handling and multiple return values.

### The `error` Type and `nil`

`error` is a first-class scalar type representing fallible operation results. The `nil` keyword represents the absence of an error.

`error` values can be compared to `nil` using `==` and `!=`:

```trux
if err != nil {
  print("operation failed: ", errors.message(err))
}
```

Printing an error value with `print(err)` prints the error's message string, or `<nil>` if the error is nil.

### The `errors` Package

The standard library includes `errors`:

```trux
import "errors"

errors.new(msg string) error
errors.message(err error) string
```

- `errors.new(msg)` allocates a new error value with the given message.
- `errors.message(err)` returns the error message string (or `""` if `nil`).

### Propagating an error

Use `let n = try read()` when the call returns a value and an error.
Use `try validate(n)` when the call returns only an error. Each form
evaluates the call once. Success continues with the next statement.

A non-nil error returns immediately from the enclosing function. For an
`error` result the function returns that error. For `(T, error)` it returns
the zero value of `T` and the same error. The zero value is 0 for a number,
`false` for a boolean and `""` for a string. Other return shapes require
an explicit error check. All active defers run in reverse order.

Propagation is a statement or a single binding initializer. It cannot
appear inside an expression or a loop header. The parser expands it into
an ordinary binding, conditional and return before verification.
Contracts can compare errors with `nil` and refer to both parts of a pair
as `result0` and `result1`.

### Multiple Return Values

Functions can return multiple values using parenthesized return types in their signature:

```trux
func divmod(a int, b int) (int, int) {
  return a / b, a % b
}

func parse(s string) (int, error) {
  if len(s) == 0 {
    return 0, errors.new("empty string")
  }
  return 42, nil
}
```

A return statement with multiple values uses comma separation: `return val, nil`.
Forwarding a call returning matching multiple values is supported:

```trux
func forward(a int, b int) (int, int) {
  return divmod(a, b)
}
```

Multi-return forwarding into function argument lists (e.g. `foo(bar())`) is forbidden.

### Unpacking and the Blank Identifier

Multiple returns are unpacked into explicit typed `let` bindings:

```trux
let q int, r int = divmod(14, 3)
let value int, err error = parse(input)
```

The blank identifier `_` discards unwanted values:

```trux
let _, rem int = divmod(14, 3)
let val int, _ error = parse(input)
```

Multi-variable assignment updates existing variables:

```trux
q, r = divmod(20, 6)
_, r = divmod(25, 4)
```

### Statement Restrictions

Calling a function that returns multiple values or an `error` as a bare statement without assigning or discarding its results is a compile-time error. All errors must be handled, assigned, or explicitly discarded:

```trux
// Compile-time error:
// io.writeFile("out.txt", data)

// Allowed:
let err error = io.writeFile("out.txt", data)
_ = io.writeFile("out.txt", data)
```

## Unit Tests

Unit tests live in files ending with `.test.tx` and run through:

```bash
trux test
trux test path/to/file.test.tx
```

The first form recursively discovers `.test.tx` files from the current directory. The second runs one file. Test functions are no-argument functions whose names start with `test` and that omit the return type:

```trux
package math

import "math.tx"

func testDouble() {
  assert(double(4) == 8, "double should multiply by two")
}
```

Tests pass by returning normally. Failed `assert` calls, runtime errors, compile errors, or invalid test declarations fail the test run. `trux test --fail-fast` stops after the first failure. Normal program loading skips `.test.tx` files.

`append` and `reserve` are statement-only and mutate a list; `remove` and `pop` mutate a list and return the removed element (and may also be called as bare statements):

```trux
reserve(items, 16)
append(items, 2)
let mid int = remove(items, 0)
let tail int = pop(items)
```

## IO

Input and file operations require `import "io"`. CSV operations require `import "csv"`. P3 PPM image operations require `import "image"`:

```trux
import "io"
import "csv"
import "image"

let line string = io.readLine()
let count int = io.readInt()
let ratio float = io.readFloat()
let ok bool = io.readBool()

let contents string, readErr error = io.readFile("input.txt")
let writeErr error = io.writeFile("copy.txt", contents)
let mkdirErr error = io.createDir("output")
let rmErr error = io.remove("temp.txt")
let entries list[string], dirErr error = io.readDir("output")
let exists bool = io.exists("output")
let isF bool = io.isFile("copy.txt")
let isD bool = io.isDir("output")
let env map[string]string = io.env()

let cells list[string], csvErr error = csv.read("input.csv", 2)
let writeCsvErr error = csv.write("copy.csv", cells, 2)

let width int = image.width("input.ppm")
let height int = image.height("input.ppm")
let pixels []int, ppmErr error = image.readPpm("input.ppm")
let writePpmErr error = image.writePpm("copy.ppm", pixels, width, height)
```

`io.readLine` reads one line from stdin without the trailing newline. `io.readInt`, `io.readFloat`, and `io.readBool` read one line from stdin and parse it as the requested scalar type. These aborting reads lack a proof for arbitrary input. Use `io.tryReadInt()` to return `(int, error)` and handle malformed or missing input.

`io.readFile` returns `(string, error)` with the complete file contents or a descriptive error. `io.writeFile` writes the target path with the provided contents and returns `error` (`nil` on success). `io.createDir` creates a directory and returns `error` (`nil` on success). `io.remove` removes a file or empty directory and returns `error` (`nil` on success). `io.readDir` returns `(list[string], error)` with directory entry base names sorted lexicographically (omitting `.` and `..`), or an empty list and an error on failure. `io.exists`, `io.isFile`, and `io.isDir` inspect the path and return `bool`.

`io.env` returns `map[string]string`. The runtime loads the snapshot once before `main` in a program that calls `io.env`, then each call returns a new copy. The snapshot is the process environment with keys from `.env` in the starting directory written over it. A missing `.env` is skipped. A `.env` line that is not `KEY=VALUE`, a key outside `[A-Za-z_][A-Za-z0-9_]*`, or a `.env` that exists but cannot be read is `trux runtime error` and exit status 1, before user code runs. Blank lines and lines whose first non-whitespace character is `#` are ignored. The value is everything after the first `=`, unchanged. A trailing `\r` is discarded. A repeated key keeps its place and takes the later value. Keys introduced by the file are appended in file order. Matching is case-sensitive. `io.env` does not change the operating-system environment.

`csv.read` returns `(list[string], error)` as flat row-major cells. The `columns` argument must be positive and each CSV row must have exactly that many columns. `csv.write` writes a flat row-major `list[string]` using the same column count and returns `error` (`nil` on success).

CSV supports quoted fields and escaped quotes using doubled quotes.

`image.readPpm` returns `([]int, error)` with flat RGB channel values from a P3 PPM image with max value `255`. `image.readPpmSized(path, width, height)` also checks the expected dimensions against the same header before allocating the pixels. A mismatch returns an error. `image.writePpm` writes a flat RGB `[]int` as P3 PPM, requiring `len(pixels) == width * height * 3`, and returns `error` (`nil` on success).

## Strings

String processing operations require `import "strings"`:

- **Builder:** `strings.builder() *strings.Builder`, `strings.append(b, s)`, `strings.build(b) string`, `strings.len(b) int`, `strings.reset(b)` provide geometric-growth string construction.
- **Splitting and joining:** `strings.split(s, sep) list[string]` splits `s` on `sep` (an empty separator splits into single-byte strings; splitting `""` by `""` returns an empty list), and `strings.join(parts, sep) string` joins `parts` with `sep` in a single allocation.
- **Trimming:** `strings.trim(s)`, `strings.trimLeft(s)`, `strings.trimRight(s)` strip ASCII whitespace; `strings.trimChars(s, cutset)` strips bytes in `cutset` from both ends; `strings.trimPrefix(s, prefix)` and `strings.trimSuffix(s, suffix)` remove a matching prefix or suffix.
- **Replacement:** `strings.replace(s, old, new, count)` replaces up to `count` non-overlapping occurrences (`count < 0` replaces all; `count == 0` returns a copy); `strings.replaceAll(s, old, new)` replaces all occurrences.
- **Inspection and case:** `strings.hasPrefix(s, prefix)`, `strings.hasSuffix(s, suffix)`, `strings.index(s, sub)` (`-1` if missing), `strings.count(s, sub)`, `strings.toLower(s)`, `strings.toUpper(s)`, and `strings.repeat(s, count)` (`count >= 0`).

## Numeric conversions (`strconv`) and formatted output (`fmt`)

Numeric parsing and string formatting require `import "strconv"`:

- `strconv.parseInt(s string) (int, error)` parses a strict base-10 signed 64-bit integer with overflow checks.
- `strconv.parseIntBase(s string, base int) (int, error)` parses an integer in base 2..36.
- `strconv.parseFloat(s string) (float, error)` parses a strict IEEE 754 `float` without surrounding whitespace or trailing characters.
- `strconv.parseBool(s string) (bool, error)` accepts `"true"` or `"false"`.
- `strconv.formatInt(value int) string`, `strconv.formatIntBase(value int, base int) string` (base 2..36), `strconv.formatFloat(value float, precision int) string` (fixed precision when `precision >= 0`, compact `%g` when `precision < 0`), and `strconv.formatBool(value bool) string`.

Formatted string construction and stdout output require `import "fmt"`:

- `fmt.sprintf(format string, args...) string` formats values into a new string.
- `fmt.printf(format string, args...)` writes formatted text to stdout without an automatic trailing newline (statement-only).
- `fmt.println(args...)` writes space-separated default-formatted values followed by a newline (statement-only).
- Supported verbs are `%%`, `%v` (any printable type), `%d`, `%x`, `%X` (integers), `%f`, `%g` (floats), `%t` (bool), and `%s` (string, error, or enum variant name), with optional `-`, `+`, space, `0`, width, and `.precision` modifiers. Literal format strings are checked at compile time for verb count and argument type compatibility.

## Process, arguments, and environment (`os`)

Process arguments, exit status control, and environment inspection require `import "os"`:

- `os.args() list[string]` returns a fresh list of the process command-line arguments starting with the executable path (`args[0]`). Pass arguments under `trux run` after `--`, e.g. `trux run app.tx -- arg1 arg2`.
- `os.exit(code int)` (statement-only) flushes `stdout` and `stderr` and exits the process immediately with exit status `code` without running deferred calls. `trux run` propagates non-zero exit codes from `main()` and `os.exit`.
- `os.env() map[string]string`, `os.getenv(key string) string`, and `os.lookupEnv(key string) (string, bool)` read the same `.env`-overlaid process environment snapshot as `io.env()`, loaded once before `main`.

## Byte buffers, binary encoding, hex, and Base64 (`bytes`)

Byte buffer operations require `import "bytes"` and operate directly on `list[uint8]`:

- Buffer helpers: `bytes.fromString(s string) list[uint8]`, `bytes.toString(buf list[uint8]) string`, `bytes.appendString(buf list[uint8], s string)` (statement-only), `bytes.appendBytes(buf list[uint8], other list[uint8])` (statement-only, safe for self-append), and `bytes.equal(a list[uint8], b list[uint8]) bool`.
- Binary writers (statement-only, mutating `buf` and requiring a mutable `list[uint8]` with no live slice views): `bytes.appendUint32LE`, `bytes.appendUint32BE`, `bytes.appendInt32LE`, `bytes.appendInt32BE`, `bytes.appendInt64LE`, `bytes.appendInt64BE`, `bytes.appendFloat32LE`, `bytes.appendFloat32BE`, `bytes.appendFloat64LE`, and `bytes.appendFloat64BE`.
- Checked binary readers (returning `(T, error)` and returning an error on negative or out-of-range offsets): `bytes.readUint32LE`, `bytes.readUint32BE`, `bytes.readInt32LE`, `bytes.readInt32BE`, `bytes.readInt64LE`, `bytes.readInt64BE`, `bytes.readFloat32LE`, `bytes.readFloat32BE`, `bytes.readFloat64LE`, and `bytes.readFloat64BE`.
- Hexadecimal and Base64: `bytes.hexEncode(buf list[uint8]) string` (lowercase), `bytes.hexDecode(s string) (list[uint8], error)` (case-insensitive, rejects odd length or non-hex bytes), `bytes.base64Encode(buf list[uint8]) string` and `bytes.base64Decode(s string) (list[uint8], error)` (standard RFC 4648 with `=` padding and strict trailing-bit checks), and `bytes.base64URLEncode(buf list[uint8]) string` and `bytes.base64URLDecode(s string) (list[uint8], error)` (unpadded RFC 4648 URL-safe Base64).

## Sorting, searching, and reproducible randomness (`sort` and `rand`)

Sorting and binary search require `import "sort"` and accept `list[T]`, `[]T`, or `[N]T`:

- In-place stable ascending sort (statement-only, requires mutable storage): `sort.ints(xs)`, `sort.floats(xs)` (total order with `NaN < -Inf`), and `sort.strings(xs)` (byte-lexicographical).
- In-place reversal (statement-only, requires mutable storage): `sort.reverseInts(xs)`, `sort.reverseFloats(xs)`, and `sort.reverseStrings(xs)`.
- Order checks: `sort.isSortedInts(xs) bool`, `sort.isSortedFloats(xs) bool`, and `sort.isSortedStrings(xs) bool`.
- Binary search on sorted sequences: `sort.searchInts(xs, target) int`, `sort.searchFloats(xs, target) int`, and `sort.searchStrings(xs, target) int` return the smallest index in `[0, len(xs)]` whose element is `>= target`; `sort.binarySearchInts(xs, target) (int, bool)`, `sort.binarySearchFloats(xs, target) (int, bool)`, and `sort.binarySearchStrings(xs, target) (int, bool)` return `(index, found)`.

Reproducible pseudo-random generation requires `import "rand"`:

- `rand.new(seed int) *rand.Rng` creates an arena-owned deterministic PRNG (SplitMix64-seeded Xoshiro256**). Identical seeds produce identical sequences across runs.
- `rand.nextInt(rng *rand.Rng) int` returns a non-negative 63-bit integer in `[0, MaxInt64]`.
- `rand.intn(rng *rand.Rng, n int) int` returns an unbiased integer in `[0, n)` (requires `n > 0`).
- `rand.intRange(rng *rand.Rng, lo int, hi int) int` returns an unbiased integer in `[lo, hi)` (requires `lo < hi`).
- `rand.nextFloat(rng *rand.Rng) float` returns a uniform float in `[0.0, 1.0)`.
- `rand.shuffleInts(rng *rand.Rng, xs)`, `rand.shuffleFloats(rng *rand.Rng, xs)`, and `rand.shuffleStrings(rng *rand.Rng, xs)` (statement-only, requires mutable storage) shuffle a sequence in place using Fisher-Yates.

## Test runner, benchmarks, and assertions (`testing`)

Unit test files end in `.test.tx` and are executed with `trux test [path]`.

- Test functions are named `func testName()` (no parameters, no return type, no explicit `return`).
- Benchmark functions are named `func benchName()` (same signature rules) and run when `--bench` or `--bench-only` is passed (`--bench-time <ms>` sets the adaptive calibration window, default `100` ms; `--bench-iters <N>` fixes the iteration count). Each iteration rewinds its frame arena and reports iterations, `ns/op`, and `ops/s`.
- Rich runtime assertions require `import "testing"` (all statement-only, reporting `got`, `want`, and source `file:line:col` on failure while still proving argument memory/bounds safety): `testing.assertEq(got, want, msg)`, `testing.assertNe(got, unexpected, msg)`, `testing.assertApprox(got, want, tol, msg)` (requires `tol >= 0`), `testing.assertTrue(cond, msg)`, `testing.assertFalse(cond, msg)`, `testing.assertNil(err, msg)`, `testing.assertErr(err, msg)`, and `testing.assertContains(haystack, needle, msg)`.

## Networking and HTTP client (`net`)

TCP sockets, UDP sockets, and HTTP/1.1 client requests require `import "net"` (emits the optional `trux_net_runtime.h` header only when used):

- TCP server and client: `net.listenTcp(host string, port int) (*net.Listener, error)` (`port == 0` binds an ephemeral port), `net.listenerPort(ln *net.Listener) int`, `net.accept(ln *net.Listener) (*net.Conn, error)`, `net.closeListener(ln *net.Listener)`, `net.dialTcp(host string, port int) (*net.Conn, error)`, `net.setTimeoutMillis(conn *net.Conn, millis int) error`, `net.write(conn *net.Conn, data list[uint8]) (int, error)`, `net.writeString(conn *net.Conn, s string) (int, error)`, `net.read(conn *net.Conn, maxBytes int) (list[uint8], error)`, `net.readString(conn *net.Conn, maxBytes int) (string, error)`, and `net.close(conn *net.Conn)`.
- UDP sockets: `net.bindUdp(host string, port int) (*net.UdpConn, error)`, `net.udpPort(sock *net.UdpConn) int`, `net.udpSetTimeoutMillis(sock *net.UdpConn, millis int) error`, `net.udpSendTo(sock *net.UdpConn, host string, port int, data list[uint8]) (int, error)`, `net.udpRecv(sock *net.UdpConn, maxBytes int) (list[uint8], error)`, and `net.closeUdp(sock *net.UdpConn)`.
- HTTP/1.1 client: `net.httpGet(url string) (*net.Response, error)`, `net.httpPost(url string, contentType string, body string) (*net.Response, error)`, `net.httpRequest(method string, url string, headers map[string]string, body string) (*net.Response, error)` (supports `Content-Length`, `Transfer-Encoding: chunked`, and close-delimited responses), plus `net.responseStatus(res *net.Response) int`, `net.responseBody(res *net.Response) string`, `net.responseHeader(res *net.Response, name string) string`, and `net.responseHeaders(res *net.Response) map[string]string`.
- All close functions (`net.close`, `net.closeListener`, `net.closeUdp`) are idempotent and work with `defer`; the proof checker verifies port ranges (`[0, 65535]` for bind/listen, `[1, 65535]` for dial/send), non-negative read sizes, and non-negative timeouts.

## Time

Time operations require `import "time"`:

```trux
import "time"

let wall int = time.nowUnixMillis()
let start int = time.monotonicNanos()
time.sleepMillis(10)
let elapsed int = time.monotonicNanos() - start
```

`time.nowUnixMillis` returns wall-clock Unix time in milliseconds. `time.monotonicNanos` returns a monotonic timestamp for elapsed-time measurement. `time.sleepMillis` is statement-only and sleeps for a non-negative number of milliseconds.

## GPU

GPU operations require `import "gpu"`, a CUDA toolchain, and either a `kernel func` or a GPU library operation in the program. `gpu.from` copies a host slice to a new device buffer. `gpu.to` copies it back. `gpu.alloc`, `gpu.copyToDevice`, and `gpu.copyToHost` remain when those steps should be separate.

```trux
import "gpu"

let n int = 1024
let host []int = make([]int, n)
let device gpu.Buffer[int] = gpu.from(host)

gpu.launch1d(fill, n, device)
gpu.to(device, host)
gpu.free(device)
```

Kernels are declared with `kernel func` and do not return values. `gpu.launch1d` fills the first parameter with the element index. `gpu.launch2d` fills the first parameter with the row and the second with the column. Threads outside the extents skip the body unless it contains a block barrier.

```trux
kernel func fill(i int, out gpu.Buffer[int]) {
  out[i] = 42
}
```

Every kernel buffer access requires an index in `[0, length)`. For proven disjoint row loops, an optimized launch can validate the entire span once. If a launch guard fails, Trux checks individual accesses and tracks races at runtime. An invalid access traps in optimized builds.
Debug builds synchronize each launch and report the failing source location, index and length.
A buffer assignment shares the allocation. Freeing it invalidates all aliases. The runtime rejects freeing
a borrowed workspace or mounted tensor and writing to a mounted tensor.

Kernels support scalar locals, arithmetic, comparisons, `if`, `for`, GPU buffer indexing, and GPU coordinate helpers. They do not support strings, lists, host slices, allocation, `print`, IO, time calls, or calls to host functions.

`gpu.launch` still takes an explicit grid and block, and does not inject coordinates. `gpu.sync` waits for the current HTTP worker stream or, outside a worker, for the device.

### Native C adapters

`ffi.callInt("native.h", "symbol", args...)` and `ffi.callFloat` call a trusted
adapter defined in a self-contained header beside the source. Both names
are literals. The adapter returns an `int` status and writes through its
first argument, an `int64_t*` or `double*`. A nonzero status or nonfinite
double yields a zero result and a non-nil error. Success yields a value
and nil. The checker assumes the adapter returns normally and allows
either outcome. It does not verify the foreign code.

Scalars use the corresponding fixed-width C type, `bool`, `float` or
`double`. A numeric or boolean slice passes a const element pointer
and a `size_t` count. A string passes a const byte pointer and byte count,
with no trailing zero guaranteed. Empty inputs may use a null pointer.
The adapter may neither modify, free nor retain borrowed storage. It must
release all resources it acquires on every return path. Raw pointers and
native resources cannot cross this interface. See the [C adapter example](https://github.com/thea1lab/trux/blob/main/examples/projects/native_stats/native.h).

### Transfer counters

`gpu.uploadCount()` and `gpu.downloadCount()` return per-thread counts
of nonempty explicit host-to-device and device-to-host copies as `int`.
These include `gpu.from` and `gpu.to`. Model mounting and internal reduction
traffic are excluded. Subtract two readings to measure one inference pass.
A count describes submitted copies, so use `gpu.sync()` for completion.

### Tensor operations

`import "tensor"` adds shape operations on `gpu.Buffer[T]`. A flat buffer has
rank one. `tensor.reshape(data, d0, ...)` borrows a contiguous row-major
view with one to four positive dimensions whose product must equal the
buffer length. `tensor.rank(data)` counts the axes. `tensor.dim(data, axis)`
returns the extent of a zero-based axis. `tensor.slice(data, start, end)`
borrows a nonempty half-open interval on the first axis and keeps the
remaining dimensions. `gpu.view` always returns a flat view.

`tensor.transpose(a)` swaps the axes of a matrix. `tensor.add(a, b)`
requires identical shapes and floating-point elements. `tensor.matmul(a, b)`
multiplies an M × K matrix by a K × N matrix, producing an M × N result.
The product and addition at each step round separately to the element
precision in increasing order of the inner index. Both inputs must use
the same type, either `float` or `float32`. These three operations each
allocate a new result. Free it after synchronization. Views share the
source allocation and expire when its owner is freed.

The checker follows initialized snapshots and charges work per output
element and per multiply. See the [matrix example](https://github.com/thea1lab/trux/blob/main/examples/gpu_tensor.tx).

### Streams and events

`gpu.useStream("input")` creates or selects a nonblocking CUDA stream.
`gpu.useStream("")` selects the default stream. Names are string literals
of up to 64 ASCII letters, digits, dots, underscores or hyphens. Only the
default stream can have an empty name. HTTP workers keep their own stream
and reject these operations.

`gpu.record("loaded")` marks the current point on the selected stream.
`gpu.wait("loaded")` queues a dependency on the latest recording. A later
recording of the same name leaves previously queued waits intact.
`gpu.elapsedMicros("start", "end")` waits for the second event and returns
whole microseconds as an `int`. Both events must have been recorded in
order on the same stream. The checker follows stream selection, recording
and waits at the top level of `main`.

The runtime orders access to each allocation across streams, including
access through different views. Independent allocations can overlap.
Uploads on named streams copy the source into pinned storage before
returning, or wait for the copy when it exceeds 16 MiB. Downloads always
wait for the host slice. The outermost host call releases streams, events
and staging storage when it returns.

### Buffer views

`gpu.view(buffer, start, end)` borrows elements in the half-open interval
`[start, end)`. Bounds are relative to the supplied buffer, including when
it is itself a view. Both arguments must be `int` and satisfy
`0 <= start <= end <= length`. An empty view at the end is valid.

`gpu.copyToDevice`, `gpu.to` and `gpu.copyToHost` transfer as many elements
as the host slice contains, starting at element zero of the device view.
The slice must fit. Overlapping views see the same writes and share race
tracking. Only an owning handle can free the allocation. Doing so invalidates
all views. Mounted weights stay read-only through a view.

The proof checker follows named views of initialized uploads, including
partial copies, reductions and atomic launches with disjoint inputs and
outputs. Whole-grid kernel proofs require buffers without live views.
See the [histogram in a single allocation](https://github.com/thea1lab/trux/blob/main/examples/gpu_views.tx).

### Atomic updates

Inside a kernel, `gpu.atomicAdd(buffer, index, value)`, `gpu.atomicMin`
and `gpu.atomicMax` update a single element and return no value. The buffer
must hold `int`, `int32` or `uint32` elements. The index has type `int` and
the value matches the element type. Addition checks overflow on each update.
The order among threads is unspecified.

Each launch tracks atomic accesses per element. Multiple atomic updates to
one element are allowed. An ordinary read or write to that element in the
same launch fails, even through an alias or in the same thread. Other
elements remain available for ordinary access. Synchronize before downloading.

The verifier recognizes one update per lane on `int` buffers under
`histogram(keys, bins)`, `scatterSum(keys, values, bins)`,
`scatterMin(keys, values, bins)` and `scatterMax(keys, values, bins)`.
Launches must cover the inputs exactly. Output bins must be initialized,
separate from the inputs, and large enough for every key. For sums, the
checker bounds intermediate results across all thread orders. See the
[histogram and weighted sum example](https://github.com/thea1lab/trux/blob/main/examples/gpu_histogram.tx).

### Shared memory and block barriers

`let tile [256]int = gpu.shared()` declares a fixed numeric array at kernel
scope. Each block gets its own uninitialized storage. Shared arrays have
checked indices, cannot be reassigned or passed to functions, and together
may use up to 48 KiB per block, including alignment padding.

`gpu.barrier()` waits for all threads in the block and makes their earlier
writes visible to the block. Use it at kernel scope or directly inside a
top-level integer range whose bound depends only on constants and immutable
integer launch arguments. Kernels with barriers cannot use `break` or
`continue`. Every physical thread executes the body, including threads
outside the logical extents. Guard global loads and stores explicitly.

The [tiled matrix example](https://github.com/thea1lab/trux/blob/main/examples/gpu_tiled.tx)
shows the layout the verifier recognizes for integer `matmul`. It checks
one writer per shared slot, zero padding, the barrier before tile reads,
the barrier before reuse and the final guarded store. Other shared-memory
protocols require their own proofs.

### GPU reductions

Host code can call `gpu.sum(data)`, `gpu.max(data)` and `gpu.argmax(data)`
on a fully initialized `gpu.Buffer[T]` of any numeric type. The first two
return `T`. The third returns the lowest zero-based `int` index of the maximum.
If the buffer contains NaNs, the maximum is NaN and the first NaN wins.
Only sum accepts an empty buffer, for which it returns zero.

Each call reduces on the current GPU stream and waits for the scalar result.
The input stays on the GPU. Groups of 256 lanes combine pairs at distances
128, 64, 32, 16, 8, 4, 2 and 1. Each subsequent pass reduces the resulting
groups in the same order. Missing lanes contribute no value. Integer sums
check each addition for overflow. Floating-point sums round at each addition
in the element type, so results can differ from a sequential CPU loop.

See the [reduction example](https://github.com/thea1lab/trux/blob/main/examples/gpu_reductions.tx).

### Device functions

A kernel or another device function can call a package-local `device func`.
Each call runs in the calling thread. Parameters pass by value and every
path must return one value. Parameters and results can be numeric, boolean
or enum values. The word `device` has special meaning only before `func`.

```trux
device func halve(x float) float
  ensures result == x *0.5
{
  return x * 0.5
}

kernel func halfValues(i int, data gpu.Buffer[float])
  ensures scales(data, 0.5)
{
  data[i] = halve(data[i])
}
```

Device functions follow kernel restrictions. They cannot recurse, accept
buffers, allocate memory, use `defer`, launch kernels or call host code.
Host code cannot call or launch a device function. Keeping buffer indexing
in the kernel lets the compiler track access to each lane.

The verifier checks every helper's contract, including unused helpers.
For `scales`, it recognizes a call with the current lane's value when
the helper takes one parameter, has a single unconditional postcondition
and directly returns its parameter multiplied by a float literal.
The factor must match the kernel contract. A standalone launch must cover
the full initialized buffer, and the host must synchronize before download
or release. Other helper calls in kernel bodies can still fail verification
when the verifier cannot match the operation. See the [complete example](https://github.com/thea1lab/trux/blob/main/examples/gpu_device.tx).

## Collections

Arrays use `[N]T`, where `N` is a positive integer literal:

```trux
let xs [3]int = [3]int{1, 2, 3}
```

Array literals must provide exactly `N` elements.

Slices use `[]T` and are borrowed views over arrays, slices, or lists:

```trux
let tail []int = xs[1:]
let all []int = xs[:]
```

Lists use `list[T]` and are growable shared handles:

```trux
let items list[int] = list[int]{1}
reserve(items, 8)
append(items, 2)
let c int = cap(items)
let removed int = remove(items, 0)
let last int = pop(items)
```

- `cap(list)` returns the list's allocated element capacity as `int`. It works on borrowed and mutable lists and may appear in contracts.
- `reserve(list, minCap)` is statement-only and ensures `cap(list) >= minCap` without changing `len(list)` or existing elements. `minCap` must be a non-negative `int`; calling `reserve` with `minCap <= cap(list)` is a no-op.
- `remove(list, index)` removes and returns the element at `index` (`0 <= index < len(list)`), shifts later elements left by one, decrements `len(list)`, and preserves `cap(list)`.
- `pop(list)` removes and returns the last element of a non-empty list, decrements `len(list)`, and preserves `cap(list)`.

List alias semantics:

- Assigning or passing a list copies the shared handle (`data`, `len`, `cap`, `arena`). Growth (`append`, `reserve`) and removal (`remove`, `pop`) through any handle or `mut` parameter are immediately observed through every other handle alias, including reallocation of the backing buffer, updated length and capacity, and shifted elements. Use `clone(list)` for an independent copy.
- Slice views (`xs[a:b]`) point directly into the backing buffer captured when the slice was created. Mutating a list with `append`, `reserve`, `remove`, or `pop` while a slice view referencing the same backing storage is live is rejected by the proof checker.
- Range loops (`for let x in items`) snapshot the initial length, stop early if the list shrinks below the next index, and read live elements from the list handle on each iteration.

`make([]T, n)` creates zero-filled arena-backed storage and returns a slice view:

```trux
let scratch []int = make([]int, 10)
```

`len(x)` returns an `int` for strings, arrays, slices, and lists.

Indexing works for strings, arrays, slices, and lists:

```trux
let first int = xs[0]
let ch string = "abc"[1]
```

String indexing returns a one-byte `string` view. Strings are immutable, so string index assignment is rejected.

Slicing works for strings, arrays, slices, and lists:

```trux
let sub []int = xs[1:3]
let prefix string = "trux"[:2]
```

Indexed assignment works for arrays, slices, and lists:

```trux
xs[0] = 42
view[1] = 7
items[0] = 9
```

Runtime bounds checks trap invalid indexes and slices with a `trux runtime error`.

## Ownership and Memory Model

Dynamic allocation uses arenas for strings, arrays, and slice backing storage. Lists are heap-backed shared handles tracked by the runtime owner and freed at program exit, arena reset, or arena rewind.

Generated code uses a durable arena plus compiler-managed function-frame arenas. Local dynamic values may use frame memory.

Function returns are either borrowed or owned:

- Borrowed returns are parameter values or parameter-backed slices/views.
- Owned returns remain valid after the callee returns because they were copied into `trux_result_arena`, already live in the durable arena, or were frame-owned and copied into `trux_result_arena` during return.

Returning a parameter or a parameter-backed slice is borrowed by default:

```trux
func mid(xs []int) []int {
  return xs[1:2]
}
```

Use `clone(x)` when an owned copy is required:

```trux
func midOwned(xs []int) []int {
  return clone(xs[1:2])
}
```

`clone(x)` supports `string`, arrays, slices, and lists. In direct return context, it allocates into the result arena. In local context, it allocates into the current function-frame arena, and returning that frame-owned value copies it into the result arena:

```trux
func frameOwnedLocal() []int {
  let xs [3]int = [3]int{1, 2, 3}
  let ys []int = clone(xs[:])
  return ys
}
```

For collections containing strings, `clone` deep-copies each string element.

Inside a function, ordinary collection parameters are borrowed. The function may read them and return values derived from them, but it may not mutate the parameter-owned collection or an alias/view of it:

```trux
func bad(xs list[int]) int {
  append(xs, 1) // rejected
  return len(xs)
}
```

Use `mut` when a function is allowed to mutate the caller-owned collection:

```trux
func good(mut xs list[int]) int {
  append(xs, 1)
  return len(xs)
}
```

Values stored through a caller's pointer or a `mut` collection copy dynamic data into the durable arena when needed, so caller-visible elements and pointees remain valid even when a value came from an intermediate call frame.

A pointer to a local variable or one of its fields remains valid after the declaring block exits because addressed block locals live in the function-frame arena. Each pass through a loop body creates a fresh local for declarations in the body, while a loop-initializer variable lives for the whole loop. Returning `&x` copies the value into `trux_result_arena` before the callee frame is released.

See [ARENAS.md](ARENAS.md) for the full memory model rationale. See [examples/ownership_clone.tx](https://github.com/thea1lab/trux/blob/main/examples/ownership_clone.tx) and [examples/mut_parameters.tx](https://github.com/thea1lab/trux/blob/main/examples/mut_parameters.tx) for executable walkthroughs.

## Compiler Checks

The compiler rejects:

```text
syntax errors
undefined variables
undefined functions
duplicate function names in the same file
duplicate function names in the same-directory package group
duplicate local variables
wrong number of function arguments
missing main function
main functions with parameters
invalid return type
invalid expression type
assigning a value to the wrong variable type
returning the wrong type
calling functions with wrong argument types
using arithmetic with incompatible operands
using comparisons with incompatible operands
using in with non-string operands
if or for conditions that are not bool
assignment to undefined variables
array literals with the wrong element count
collection literal elements with the wrong type
index expressions whose index is not int
slice bounds that are not int
indexing or slicing non-collection values
string index assignment
append or reserve outside statement position
append, cap, reserve, remove, or pop with a non-list first argument
append values with the wrong element type
reserve capacity or remove index that is not int
assert outside statement position
assert with wrong arity or non-bool/non-string arguments
mutation of non-`mut` parameter-owned collections or aliases/views of them
`mut` parameters with non-collection types
borrowed or unknown-owned arguments passed to `mut` parameters
make with a non-slice type or non-int length
clone with the wrong arity or unsupported type
qualified calls to private package functions
standard `io`, `csv`, `time`, and `gpu` package calls with the wrong arity or argument types
time.sleepMillis, and statement-only gpu calls outside statement position
calling a function returning multiple values or an error as a bare statement without assignment or discard
unsupported host-only constructs inside kernels
```

## Build Commands

Minimum command:

```bash
trux run main.tx
```

Optional commands:

```bash
trux fmt --check main.tx
trux verify main.tx
trux verify --all main.tx
trux build --verified -o main main.tx
trux build -o main main.tx
trux emit-c main.tx
```

`emit-c` writes `<stem>.c` or `<stem>.cu` plus the runtime headers needed by that program to `out/<stem>/` by default. Pass `--out-dir DIR` to choose the output directory.

## Package builds

`pub func` and package-qualified calls are implemented. The compiler
verifies the entire loaded program before native compilation. Multi-package
host programs can reuse unchanged objects. `trux emit-c --separate` writes
a shared header and one C file per package containing functions. See
[separate compilation](MODULES.md#separate-compilation) for supported
configurations and cache invalidation.
