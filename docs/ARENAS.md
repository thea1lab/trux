# Arenas as the Memory Model

Trux uses arena-based allocation for dynamic memory.

Generated programs have a durable arena and compiler-managed function-frame arenas:

- **durable arena**: values that must survive across function calls or for the lifetime of the program/context
- **function-frame arena**: scratch and frame-owned memory used inside one function call

Functions are one-way unless a parameter explicitly opts into caller-visible mutation:

- ordinary parameters are inputs
- `mut` collection parameters may mutate caller-owned arrays, slices, and lists
- the return value is the output
- functions cannot mutate caller-owned containers through non-`mut` parameters

Function returns are either:

- **borrowed**: a parameter value or parameter-backed slice/view
- **owned**: a value that remains valid after the callee returns, because it was copied into `trux_result_arena`, already lives in the durable arena, or was frame-owned and copied into `trux_result_arena` during return

Local temporary dynamic values allocate in the current function-frame arena when possible.

Local collections use function-frame memory:

- array literals allocate in the current function-frame arena
- list literals allocate in the current function-frame arena
- `make([]T, n)` allocates backing storage in the current function-frame arena
- if local frame-backed data is returned, it is copied into `trux_result_arena`

Slices are views:

- returning a slice of parameter-owned data is okay
- returning a slice of local frame-backed data requires copying into `trux_result_arena`

Mutable parameters are an ownership escape hatch:

- `func push(mut xs list[int], value int) int` can append to the caller's list
- `func setFirst(mut xs []int, value int) int` can write through a caller-backed slice
- assigning a new collection to the parameter name itself is still local rebinding, not caller replacement
- a dynamic value stored into a `mut` list or `mut` map is allocated in that destination collection's owning arena so it lives as long as the collection without pinning memory in the process-wide durable arena
- a dynamic value stored through a caller's raw pointer or `mut` slice is copied into durable storage so values from intermediate frames cannot dangle; existing aliases to older values remain valid in both cases

## Pointers to locals

A pointer to a local or one of its fields stays valid after the declaring block ends.
When code takes such an address in a nested scope, Trux stores the local in the function frame arena.
All pointers to that local share the same storage, so a write through one is visible through the others.

Each execution of a declaration in a loop body creates a separate local. If a pointer can survive
the iteration, Trux keeps the storage instead of rewinding the frame at the end of that iteration.
A variable declared in the loop initializer exists once for the whole loop. Loops whose iterations
only write scalar locals, scalar fields, scalar pointers, or non-escaping local structs still rewind
their frame arena at the end of each pass.

On `return &x`, Trux copies the local value into `trux_result_arena` before it releases the function frame.
The caller receives a pointer to that copy.

## Cloning

`clone(x)` creates an owned dynamic value in the selected ownership target for the expression context:

- `return clone(xs[:])`, fresh `make(...)` / `new(...)` / string concatenations, and eligible single-return scalar-interior locals allocate directly in `trux_result_arena` without a second copy
- `let ys []int = clone(xs[:])` allocates in the current function-frame arena unless `ys` is constructed directly into `trux_result_arena` for return
- returning a frame-owned dynamic value copies it into `trux_result_arena`

For collections containing strings, `clone` deep-copies each string element. Within a single `clone` traversal, shared pointers, lists, maps, and `strings.Builder` handles preserve aliasing in the copy, and cyclic pointer graphs clone without infinite recursion.

Frame chunks returned on function exit or loop rewind are pooled per context up to bounded byte, chunk-size, and chunk-count limits (`RT_ARENA_POOL_MAX_BYTES`, `RT_ARENA_POOL_MAX_CHUNK_BYTES`, `RT_ARENA_POOL_MAX_CHUNKS`), so temporary large spikes are freed back to the OS instead of staying retained for the life of the process.

There is no per-object `free`. Arena memory is reclaimed by rewinding, resetting, or destroying the arena.
