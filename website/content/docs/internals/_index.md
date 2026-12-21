---
title: "How it works"
description: "How the compiler works, for contributors and the curious."
icon: "settings"
weight: 600
cards: false
---

This section is for people who want to understand, debug, or change the compiler. You don't need any of it to *use*
Trux.

- **[Compiling to C and CUDA](/docs/internals/compilation/)**: what happens to a `.tx` file, stage by stage, and what the generated C
  and CUDA look like.
- [How Trux proves correctness](/docs/internals/correctness/) follows a function through the verifier and explains how proofs complement unit tests.
- **[Codebase tour](/docs/internals/architecture/)**: how the Go repository is organized and where each stage lives.
- **[Contributing](/docs/internals/contributing/)**: building, testing, and the conventions to follow when you change the compiler or
  these docs.

The [design notes](/docs/design-notes/) collect the longer write-ups behind individual decisions (arenas, modules, the GPU
model, naming, and more).

## The big picture

```mermaid
flowchart TD
    subgraph Front end
        L["modules.Load<br/>(internal/modules)"] -->|"for each file"| P["lexer + parser<br/>(internal/lexer, internal/parser)"]
        P --> M["validate imports and visibility,<br/>rename private functions,<br/>merge into one ast.Program"]
    end
    subgraph Middle
        M --> T["types.Check<br/>(internal/types)"]
        T --> I["ir.Build<br/>(internal/ir)"]
    end
    subgraph Back end
        I --> V["verify.Check<br/>(internal/verify)"]
        V -- proven --> G["codegen C<br/>(internal/codegen/c)"]
        V -- otherwise --> STOP["Stop"]
        R["runtime headers<br/>(internal/runtime/c)"] --> W
        G --> W["write .c or .cu<br/>plus headers"]
        W --> CC["cc / $CC<br/>or nvcc / $NVCC"]
    end
    CC --> X["native executable"]
```

The `trux` command (`cmd/trux`) drives these stages. All of the compiler is ordinary Go code with one external
dependency, the Cobra CLI library.
