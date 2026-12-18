---
title: "Overview"
linkTitle: "Overview"
description: "Trux is a small, explicitly typed language that compiles to C, and to CUDA for GPU kernels."
icon: "home"
---

Trux compiles a `.tx` program to a native executable. You need Go to build the compiler and a C compiler to run your first program.
You can try the [GPU examples](/docs/guide/gpu/) later if you have an NVIDIA GPU and CUDA.

## Run your first program

```bash
git clone https://github.com/thea1lab/trux.git && cd trux
go build -o bin/trux ./cmd/trux
./bin/trux run examples/hello.tx
```

{{< include "examples/hello.tx" "trux" >}}

{{< include "website/outputs/hello.txt" "text" >}}

The program prints `3` because `add(1, 2)` returns an integer and `print` writes it to the terminal.
If the command fails, check the [installation requirements](/docs/getting-started/install/).

## Choose a task

| I want to | Start here |
| --- | --- |
| Write a program from scratch | [Create a file, run it, and build an executable](/docs/getting-started/first-program/) |
| Learn the language | [Types, functions, loops, and collections](/docs/guide/) |
| Read a file or process CSV data | [Projects with IO](/docs/examples/projects-io/) |
| Work with structured data | [JSON](/docs/stdlib/json/) and [SQLite](/docs/stdlib/sqlite/) |
| Test a package | [Run the scorebook tests](/docs/examples/testing/) |
| Start a Linux web server | [HTTP server](/docs/examples/http-server/) |
| Decide whether a GPU helps | [Compare CPU and GPU results and timings](/docs/examples/performance-gpu/) |
| Understand an error | [Troubleshooting](/docs/faq/) and [runtime checks](/docs/guide/errors/) |

Trux is an experimental language. Review the [current limitations](/docs/faq/#whats-missing) before relying on it for a service.

## How it works

```mermaid
flowchart LR
    A[".tx source"] --> B["Lexer"] --> C["Parser / AST"] --> D["Type checker"] --> E["Typed IR"] --> F["C / CUDA codegen"]
    F --> G{"Any kernel func?"}
    G -- no --> H["cc / $CC"]
    G -- yes --> I["nvcc / $NVCC"]
    H --> J["Native executable"]
    I --> J
```

Each stage is small enough to read; [How it works](/docs/internals/) walks through them.
