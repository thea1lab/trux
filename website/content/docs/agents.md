---
title: "Trux for coding agents"
linkTitle: "For agents"
description: "Write a Trux program, choose a package, and verify the result with the compiler."
icon: "smart_toy"
weight: 150
---

Trux is an experimental, explicitly typed language. Write `.tx` files. The Trux compiler checks them,
proves every function, generates C and invokes a native compiler. Go builds the compiler itself.

For a coding assistant, copy this page as Markdown or give it the
[agent guide](https://trux.thea1lab.com/docs/agents/index.md).
Use the [Markdown index](https://trux.thea1lab.com/llms.txt) to fetch pages by task.
The [complete manual](https://trux.thea1lab.com/llms-full.txt) includes every page and example in one file.

## Verify the toolchain

In an existing Trux project, run `trux --version` and `trux --help` to identify the installed compiler.
If you need to build it, follow [installation](/docs/getting-started/install/).
From the [compiler repository](https://github.com/thea1lab/trux) root, use Go and a C11 compiler.

```bash
go build -o bin/trux ./cmd/trux
./bin/trux --version
./bin/trux run examples/hello.tx
```

The last command must print `3` and exit successfully. The examples below use `./bin/trux` from this checkout.
Use `trux` instead when it is on your PATH. Check [CLI flags](/docs/cli/) before assuming a command exists.

## Write a program

A runnable file uses `package main` and `func main() int`. Give every function an `ensures` clause. Use `ensures result == 0` for an entry point that always succeeds.
Here is a complete CPU program you can save as `main.tx`.

{{< include "examples/hello.tx" "trux" >}}

- Declare variables with `let x int = 1`. Write `x = x + 1` to increment. Use one statement per line.
- Keep integer and float expressions separate. The compiler rejects implicit numeric conversions.
- Use `for` for loops. Use ordinary functions for operations on structs. See the [language guide](/docs/guide/) and [current limitations](/docs/faq/).
- Import built-in packages by name, such as `import "io"`. Import [source files](/docs/guide/modules/) by path relative to the importing file, such as `import "greeting.tx"`. Use the declared package name to call its `pub` functions.
- Collection parameters are borrowed by default. Use `mut` to change the caller's collection or `clone` for a private copy. See [ownership](/docs/guide/memory/).
- [Prove index bounds](/docs/guide/contracts/#verify-a-collection-index) with `i >= 0 && i < len(xs)`. For `rows[r][c]`, check `r` first, then check `c` against `len(rows[r])`.
- Check returned errors against `nil` before using the result. See [error handling](/docs/guide/errors/).

## Choose an implementation

| Task | Read first | What to check |
| --- | --- | --- |
| Read stdin or files, process CSV | [IO projects](/docs/examples/projects-io/) | Supply the expected stdin and run from the directory containing the input paths. |
| Parse JSON or store rows | [JSON](/docs/stdlib/json/) and [SQLite](/docs/stdlib/sqlite/) | Use the documented signatures and cleanup calls. |
| Serve HTTP | [Server example](/docs/examples/http-server/) | Linux, liburing headers and access to `io_uring` are required. |
| Combine HTTP, SQLite and JWT | [$12 Server Challenge](/docs/benchmarks/server-challenge/) | Follow the five handlers and verify the API against the 42 checks. |
| Sign or verify JWTs | [JWT](/docs/stdlib/jwt/) | Check for libjwt 3, Jansson and OpenSSL. |
| Run a GPU kernel | [GPU guide](/docs/guide/gpu/) and [GPU API](/docs/stdlib/gpu/) | Build with `nvcc`, run on an NVIDIA GPU and compare with a CPU result. |
| Debug a compiler issue | [Compilation](/docs/internals/compilation/) and [diagnostics](/docs/examples/failures/) | Reproduce the first error in a small file before changing the program. |

## Prove a contract

For a verified program, preserve the intended specification when changing an implementation. A weaker postcondition or a stronger precondition changes what the proof guarantees. Review those changes explicitly.

```bash
trux fmt --check main.tx
trux verify --all --json main.tx
trux build --verified -o app main.tx
```

Check the exit status. A `disproven` result includes a replayed violation. An `unknown` result is inconclusive. Both block compilation. [Read the guarantee and run the example](/docs/guide/contracts/).

## Check the change

For a new `main.tx`, run these commands in the directory containing that file with `trux` on PATH.

```bash
trux fmt main.tx
trux run main.tx
trux build -o app main.tx
./app
```

For the sample above, both runs print `3`. Format only files you intend to change.
For a server, start the executable and check a route instead of waiting for the process to exit.

For a package, add a `.test.tx` file. Import the source explicitly, even when the test shares its directory
and package. Test functions start with `test`, take no parameters and have no return type.
The [first program](/docs/getting-started/first-program/) uses these two files.

**greeting.tx**

{{< include "examples/greeting/greeting.tx" "trux" >}}

**greeting.test.tx**

{{< include "examples/greeting/greeting.test.tx" "trux" >}}

Run the checked-in test from the compiler repository root.

```bash
./bin/trux test examples/greeting/greeting.test.tx
```

Expect `1 passed, 0 failed`. For your project, substitute the relevant [test file or directory](/docs/guide/testing/).
The compiler repository includes intentional failures in `examples/errors/`, so scope test discovery to the project.
Use `go test ./...` for changes to the compiler itself.

If a native dependency is unavailable, use `trux emit-c main.tx` to check translation and inspect the generated
source. Report which commands ran, the observed output, and any build or runtime checks that remain unverified.

## About A1 Lab

[A1 Lab](https://thea1lab.com/) created Trux. We also build custom software for teams.
If you're planning a new product or want to integrate AI into an existing workflow,
[contact us](https://thea1lab.com/#contact) to talk through what you need.
