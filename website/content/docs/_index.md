---
title: "Overview"
linkTitle: "Overview"
description: "Trux is a small, explicitly typed language that compiles to C, and to CUDA for GPU kernels."
icon: "home"
cards: false
---

Trux is a small, experimental programming language with explicit types. You can write command-line tools,
process data, run a Linux HTTP server or share a calculation between a CPU and an NVIDIA GPU.
The compiler translates your `.tx` files into C or CUDA and builds a native executable.

**New to Trux?** Start with the example below. **Working with a coding agent?**
[Open the agent guide](/docs/agents/) for setup, syntax and verification commands.

## Run your first program

You'll need Git, Go and a C11 compiler. [Check your setup](/docs/getting-started/install/) if any are missing.
The first example runs on the CPU.

```bash
git clone https://github.com/thea1lab/trux.git && cd trux
go build -o bin/trux ./cmd/trux
./bin/trux run examples/hello.tx
```

{{< include "examples/hello.tx" "trux" >}}

{{< include "website/outputs/hello.txt" "text" >}}

The program starts in `main`. The call to `add(1, 2)` returns `3`, which `let x int` stores as an integer.
`print(x)` writes it to the terminal. Next, [write, change and test a program](/docs/getting-started/first-program/).

## Choose a task

| I want to | Start here |
| --- | --- |
| Write a program from scratch | [Create a file, run it, and build an executable](/docs/getting-started/first-program/) |
| Learn the language | [Types, functions, loops, and collections](/docs/guide/) |
| Read a file or process CSV data | [Projects with IO](/docs/examples/projects-io/) |
| Work with structured data | [JSON](/docs/stdlib/json/) and [SQLite](/docs/stdlib/sqlite/) |
| Test a package | [Run the scorebook tests](/docs/examples/testing/) |
| Start a Linux web server | [HTTP server](/docs/examples/http-server/) |
| See an independently tested application | [The $12 Server Challenge, including the score, source and test logs](/docs/benchmarks/server-challenge/) |
| Decide whether a GPU helps | [Compare CPU and GPU results and timings](/docs/examples/performance-gpu/) |
| Understand an error | [Troubleshooting](/docs/faq/) and [runtime checks](/docs/guide/errors/) |

Trux is an experimental language. Review the [current limitations](/docs/faq/#whats-missing) before relying on it for a service.

## How it works

The compiler checks names and types before generating native code. A CPU program uses the C compiler.
A program with a `kernel func` uses the CUDA compiler. Run `./bin/trux emit-c examples/hello.tx`
to inspect the generated C, or [try a GPU kernel](/docs/guide/gpu/) to see the CUDA path.

```mermaid
flowchart LR
    A[".tx source"] --> B["Lexer"] --> C["Parser / AST"] --> D["Type checker"] --> E["Typed IR"] --> F["C / CUDA codegen"]
    F --> G{"Any kernel func?"}
    G -- no --> H["cc / $CC"]
    G -- yes --> I["nvcc / $NVCC"]
    H --> J["Native executable"]
    I --> J
```

Follow [the compiler walkthrough](/docs/internals/) or look up a [CLI command](/docs/cli/).
