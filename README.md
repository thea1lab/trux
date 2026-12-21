<h1>
  <img src="assets/logo/trux-wordmark.svg" alt="Trux" height="64">
</h1>

**Trux requires a mathematical proof for every loaded function before generating C.** That includes `main`, imported functions and unused helpers. An inconclusive proof stops the build.

[Documentation](https://trux.thea1lab.com/) · [Correctness guarantee](docs/CORRECTNESS.md) · [Verified example](examples/projects/verified_scores/main.tx)

## One proof for every possible score

A score below zero becomes zero. A score above 100 becomes 100. Every other score must stay exactly the same. We can write that rule in one line.

```go
func capScore(score int) int
  ensures result == min(100, max(0, score))
{
  if score > 100 {
    return 100
  }
  if score < 0 {
    return 0
  }
  return score
}
```

Trux proves this rule for **all 2⁶⁴ signed 64-bit inputs**. Change the first guard to `score > 99` and the proof still passes. Change it to `score > 98` and Trux shows exactly where the answers differ.

```text
score = 99, result = 100, expected = 99
```

Try the [complete program](examples/projects/verified_scores/main.tx) from the repository root with Go and a C11 compiler.

```bash
go build -o bin/trux ./cmd/trux
./bin/trux verify --all examples/projects/verified_scores/main.tx
./bin/trux build --verified -o scores examples/projects/verified_scores/main.tx
./scores
```

For returning functions the verifier checks termination, modeled safety conditions and your postconditions for all allowed inputs on typed intermediate representation (IR). The guarantee depends on the frontend, verifier, C toolchain and runtime. A proof of `ensures result == 0` on `main` says nothing about the text it prints.

## Try a loop proof

```go
package main

func countdown(n int) int
  requires n >= 0
  ensures result == 0
{
  let left = n
  for left > 0
    invariant left >= 0
    decreases left
  {
    left -= 1
  }
  return left
}
```

The invariant holds when the loop starts and after every iteration. The nonnegative counter decreases by one whenever the loop continues. Together these facts prove termination and a final value of zero.

```sh
make verify-core
./bin/trux run examples/projects/verified_loops/main.tx
./bin/trux test examples/projects/scorebook
```

## Proof coverage

Trux is experimental. [Track which programs build](docs/VERIFICATION_STATUS.md) with `make verify-programs`. All 70 example and benchmark entry points now build with mandatory proofs, including HTTP services, CUDA kernels and model inference. This inventory excludes intentional errors. The following list describes the wider language and backend. Only features with proof rules are available in a build.

- explicit types including `int`, `int32`, `uint8`, `uint32`, `float`, `float32`, `string`, `bool`, `error`, structs `type Name struct`, pointers `*T`, arrays `[N]T`, slices `[]T`, lists `list[T]`, and maps `map[K]V`
- multiple return values `(T1, T2)` and Go-style explicit error handling with `nil` and package `errors`
- explicit numeric conversions and boolean conditions
- checked integer overflow, division by zero, bounds, and nil pointer dereferences, reported as `trux runtime error`
- arena-based memory with simple ownership rules (`mut` parameters, pointers, `new(T)`, `clone`) instead of a garbage collector
- [generic functions](examples/generic.tx), [struct methods](examples/methods.tx), [callbacks](examples/callbacks.tx), enums and exhaustive switches
- [error propagation](examples/try.tx) with `try` and deferred cleanup
- [package manifests](docs/MODULES.md), directory imports and incremental host compilation
- built-in unit tests: `.test.tx` files run by `trux test`
- standard packages for stdin, files, and directories (`io`), CSV (`csv`), PPM images (`image`), errors (`errors`), clocks (`time`), HTTP servers (`http`), and HS256 tokens (`jwt`)
- CUDA kernels with [device functions](examples/gpu_device.tx), [shared memory](examples/gpu_tiled.tx), [atomics](examples/gpu_histogram.tx), [streams](examples/gpu_streams.tx) and [tensor operations](examples/gpu_tensor.tx)

## Install and build

Requirements:

- [Go](https://go.dev/dl/) to build the compiler (`go.mod` declares Go 1.26.3)
- a C11 compiler, invoked as `cc` or `$CC`
- optional: Linux with liburing development files and access to io_uring for HTTP servers
- optional: the NVIDIA CUDA toolkit (`nvcc` or `$NVCC`) and an NVIDIA GPU for programs with kernels
- optional: [libjwt](https://github.com/benmcollins/libjwt) 3 with jansson and OpenSSL for programs that `import "jwt"`. Set `TRUX_LIBJWT_PREFIX` when those libraries are not on the compiler's default search path. An HS256 secret shorter than 32 bytes is zero-padded so it matches the HMAC-SHA256 key OpenSSL uses.
- optional: `make` for the convenience targets

```bash
git clone https://github.com/thea1lab/trux.git
cd trux
make build              # or: go build -o bin/trux ./cmd/trux
./bin/trux --version    # trux version 0.1.0
```

## Quick start

```bash
./bin/trux run examples/hello.tx                  # compile and run
./bin/trux build -o hello examples/hello.tx       # build an executable
./bin/trux emit-c --separate examples/projects/gradebook/main.tx
./bin/trux emit-c examples/hello.tx               # write the generated C to out/hello/
./bin/trux run --debug examples/hello.tx          # dump every compiler phase to tmp/trux-debug/hello/
./bin/trux test examples/projects                 # skip intentional failures in examples/errors/
./bin/trux verify --all examples/projects/verified_scores/main.tx
./bin/trux build --verified -o scores examples/projects/verified_scores/main.tx
./bin/trux fmt --check examples/hello.tx          # check formatting without editing
```

Every executable follows the same path.

```text
source -> formatting and type checks -> typed IR -> prove every function -> C -> cc/$CC -> executable
```

## Documentation

The website covers everything from installation to compiler internals:

| Section | |
| --- | --- |
| [Getting started](https://trux.thea1lab.com/docs/getting-started/) | install, first program, editor setup |
| [Contracts and proofs](https://trux.thea1lab.com/docs/guide/contracts/) | prove a result, reproduce a counterexample and read the guarantee |
| [Language guide](https://trux.thea1lab.com/docs/guide/) | every feature: what it is, how to use it, and the real errors it produces |
| [Standard library](https://trux.thea1lab.com/docs/stdlib/) | `io`, `csv`, `image`, `time`, `math`, `json`, `sqlite`, `http`, `gpu`, `jwt`, `errors` |
| [Examples](https://trux.thea1lab.com/docs/examples/) | every program in `examples/`, with its output |
| [CLI reference](https://trux.thea1lab.com/docs/cli/) | `run`, `build`, `emit-c`, `fmt`, `test`, `verify`, `check-proof` |
| [How it works](https://trux.thea1lab.com/docs/internals/) | the compilation pipeline, generated C and CUDA, codebase tour |
| [FAQ](https://trux.thea1lab.com/docs/faq/) | limitations and common errors |

The site is built with [Hugo](https://gohugo.io) and the [Lotus Docs](https://lotusdocs.dev) theme from the pages in
[`website/`](website/). The compact language specification is [`docs/SPECS.md`](docs/SPECS.md), and the site publishes selected
[design notes](docs/) on arenas, modules, GPU, IO and HTTP.

## Project layout

```text
cmd/trux/            the trux command line tool
internal/            compiler: lexer, parser, ast, modules, types, ir, verify, codegen/c, runtime/c, formatter, stdlib
examples/            runnable examples, module examples, small projects, and errors/ (programs that fail on purpose)
tooling/             trux-lsp language server and the VS Code extension
docs/                language specification and design notes
website/             documentation site (Hugo + Lotus Docs): config, pages, recorded example outputs
```

## Contributing

```bash
make test          # Go suite, including generated programs
make verify-core   # proofs, native certificate comparisons and Trux tests
make verify        # full suite, including native builds and sanitizers
make bench-verify  # measure cold proofs on the scorebook and 1,000 functions
make bench         # CPU and CUDA examples with result checks
make bench-runtime # elapsed time and peak memory on Linux
make sanitize-gpu  # NVIDIA Compute Sanitizer on nine CUDA examples
make soak-http     # Two 60-second runs with a 256 MiB server limit
make soak-http SOAK_FLAGS=--gpu  # Serve CPU and CUDA requests together
make soak-http SOAK_FLAGS="--docker-client --gpu"  # Clients on a temporary Docker bridge
```

See [Mandatory proof coverage](docs/VERIFICATION_STATUS.md#repeat-the-checks) for test dependencies and coverage.
[How Trux proves correctness](https://trux.thea1lab.com/docs/internals/correctness/#remaining-limits) explains which programs the verifier can prove.
We track [engineering work on GitHub](https://github.com/thea1lab/trux/issues).
The [performance guide](https://trux.thea1lab.com/docs/examples/performance-gpu/) explains how to compare two builds on the same machine.
Use `./bin/trux run --debug file.tx` to locate an out-of-bounds kernel access.

See the [contributing guide](https://trux.thea1lab.com/docs/internals/contributing/) for how a language change flows
through the compiler, the project conventions, and how to preview the documentation site locally
(Hugo extended and Go: `cd website && hugo server`, then open <http://localhost:1313/>).

## License

[MIT](LICENSE)
