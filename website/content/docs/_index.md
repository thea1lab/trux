---
title: "Overview"
linkTitle: "Overview"
description: "Trux is a Go-inspired language with mandatory mathematical proofs for function contracts. All builds check every loaded function before generating C."
icon: "home"
cards: false
---

Trux can **prove a function correct for every input that meets its contract**. For example, the scorebook specifies the exact result for all 2⁶⁴ possible integer scores.

```trux
ensures result == min(100, max(0, score))
```

[Run the proof and break it with a one-line change](/docs/guide/contracts/). Every build checks all loaded functions on typed Trux IR before generating C. The native toolchain remains trusted.

Try file processing, an HTTP service or a CUDA matrix multiply. The [build inventory](/docs/design-notes/verification-status/) lists the programs that pass verification and the ones that still need work.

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
| Understand how a proof differs from a unit test | [How Trux proves correctness](/docs/internals/correctness/) |
| Prove a function correct | [Contracts and proofs](/docs/guide/contracts/) |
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

Run `./bin/trux emit-c examples/hello.tx` to inspect the generated C after verification.

```mermaid
flowchart LR
    A[".tx source"] --> B["Lexer"] --> C["Parser / AST"] --> D["Type checker"] --> E["Typed IR"]
    E --> V["Prove all contracts"]
    V -- proven --> C11["Generate C"] --> H["cc / $CC"] --> J["Native executable"]
    V -- otherwise --> S["Stop"]
```

Follow [the compiler walkthrough](/docs/internals/) or look up a [CLI command](/docs/cli/).
