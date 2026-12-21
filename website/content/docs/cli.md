---
title: "CLI reference"
description: "Every trux command, flag, and environment variable."
icon: "terminal"
weight: 500
---

```text
trux [command]

Available Commands:
  build       Compile a trux program to an executable
  check-proof Check a source-bound scalar proof with a separate interpreter
  completion  Generate the autocompletion script for the specified shell
  emit-c      Emit generated C or CUDA source for a trux program
  fmt         Format trux source files
  help        Help about any command
  run         Compile and run a trux program
  test        Run trux unit tests and benchmarks
  verify      Prove function contracts without generating C

Flags:
  -h, --help      help for trux
  -v, --version   version for trux
```

Every command accepts `-h` / `--help`. Compiler errors go to stderr and set the exit status to `1`.

## `trux run`

```text
trux run [--debug] [--explain-memory] [--explain-gpu] [--memory-stats] <file.tx> [-- args...]
```

Compiles the program, builds it with the C (or CUDA) compiler in a temporary directory, runs it, and deletes the temporary
files. Standard input is forwarded to the program and its output is printed.

| Flag | Description |
| --- | --- |
| `--debug` | Write every compiler phase to `tmp/trux-debug/<name>/` and build with `-O0`. CUDA builds wait after each launch and report the file, line, index and buffer length on an out-of-bounds access. |
| `--explain-memory` | Print arena selection, copy reasons, and loop rewind decisions from IR analysis to stderr. |
| `--explain-gpu` | Print GPU kernel independence proofs, runtime guard conditions, and launch summaries to stderr. |
| `--memory-stats` | Compile with runtime memory accounting and print allocated bytes, peak live bytes, chunk pool retention/reuses, and copy counts by arena to stderr on exit. |

To pass program arguments, put them after `--`. For example,
`trux run main.tx -- input.csv --verbose` makes both arguments available
through `os.args()`. The first element holds the executable path.
`trux run` forwards the program's exit code and diagnostic output.

### Debug output

`trux run --debug examples/hello.tx` prints `debug files: tmp/trux-debug/hello` before the program's output and creates
that directory (relative to the current directory) with:

| File | Contents |
| --- | --- |
| `00-source.tx` | the entry file's source |
| `01-tokens.txt` | the token stream: `line:column`, token type, lexeme |
| `02-ast.json` | the merged abstract syntax tree |
| `03-types.txt` | the function signatures and local variable types from the type checker |
| `04-ir.json` | the typed intermediate representation |
| `05-c.c` | the generated C (or CUDA) source |

The directory is cleared each time. This is the quickest way to see what each compiler stage does.

## `trux build`

```text
trux build [--verified] [-o <output>] [--explain-memory] [--explain-gpu] [--memory-stats] <file.tx>
```

Compiles the program to a native executable at `<output>`. The `-o` / `--output` flag is required unless `--explain-memory`
or `--explain-gpu` is passed to inspect compiler diagnostics without writing a binary.

| Flag | Description |
| --- | --- |
| `-o`, `--output` | Output executable path. |
| `--verified` | Run the same checks as `verify --all` before generating host C. Replace the output only after compilation succeeds. |
| `--explain-memory` | Print arena selection, copy reasons, and loop rewind decisions to stdout. |
| `--explain-gpu` | Print GPU kernel independence proofs, runtime guard conditions, and launch summaries to stdout. |
| `--memory-stats` | Compile runtime memory statistics reporting into the output executable. |

Every loaded function must have a proven `ensures` clause. This includes unused helpers, imports and `main`. The entry point cannot have preconditions. The compiler checks formatting on the same source snapshot it lowers to typed IR. Missing, disproven and inconclusive proofs stop `verify`, `build`, `run`, `emit-c` and `test` before C generation. Test functions and the generated harness get an implicit zero exit status contract. All their assertions must hold. The compatibility flags `--all` and `--verified` default to true and cannot disable verification.

## `trux verify`

```text
trux verify [--all] [--json] [--certificate <new-file>] <file.tx>
```

For returning functions a proof establishes termination, absence of modeled traps and satisfaction of each postcondition for every allowed input. A service contract checks registration and response paths while permitting indefinite service. See [Contracts and proofs](/docs/guide/contracts/) for supported operations and assumptions.

Trux checks formatting on the entry file and its imports and proves every function on typed IR. Empty target sets, failed contracts and inconclusive proofs fail the command. The command needs no C compiler.

Use `--json` for the proof report. A `disproven` result includes a replayed counterexample. An `unknown` result means the verifier could not establish the property. Use `--certificate` to create a new scalar proof file. An existing file or an unsupported program fails certificate generation.

```bash
trux verify examples/projects/scorebook/main.tx
trux verify --all examples/projects/verified_scores/main.tx
trux build --verified -o scores examples/projects/verified_scores/main.tx
```

## `trux check-proof`

```text
trux check-proof [--native | --exhaustive] <file.tx> <certificate.json>
```

Independently check the source snapshot, input partitions and scalar results. The checker can replay bounded arguments, local slices and loop measures. With `--native`, also run the main verifier and compare native results at `-O0` and `-O2`, sampling intervals wider than 4,096 values. Use `--exhaustive` to require complete input coverage at both levels. See [the certificate example](/docs/guide/contracts/#check-a-proof-independently).

## `trux emit-c`

```text
trux emit-c [--separate] [--out-dir DIR] <file.tx>
```

Writes the generated source and the runtime headers it needs, then prints their paths. Nothing is compiled.

| Flag | Description |
| --- | --- |
| `--out-dir DIR` | Where to write the files. Defaults to `out/<name>/`, where `<name>` is the file name without `.tx`. |
| `--separate` | Emit `<name>_pkg_N.c` files and `trux_packages.h` for [supported host packages](/docs/design-notes/modules/#separate-compilation). |

Default output includes these files.

- `<name>.c` for normal programs, or `<name>.cu` if the program declares a `kernel func`
- `trux_runtime.h`, the runtime header (always)
- `trux_http_runtime.h`, if the program uses the `http` package

Packages such as JSON and SQLite need additional headers and compiled objects. Use `trux build` to handle these dependencies.
For a small program, you can also compile the emitted source directly.

```bash
trux emit-c examples/hello.tx
cc -std=c11 -O2 out/hello/hello.c -o hello -lm
```

Normal optimized builds target the local CPU. Rebuild on the target machine if its instruction set differs.
See [compiler flags](/docs/internals/compilation/#calling-the-c-compiler) for HTTP and CUDA programs.

## `trux fmt`

```text
trux fmt [--check] <file.tx>
trux fmt [--check] -r [dir]
```

Formats Trux source in place. Files that are already formatted are left untouched.

| Flag | Description |
| --- | --- |
| `--check` | Report the first formatting difference and exit unsuccessfully without editing files. |
| `-r`, `--recursive` | Format every `.tx` file under `dir` (default: the current directory), skipping `.git` and `node_modules`. |

Without `-r`, exactly one `.tx` file is required. A file that does not parse is reported and left unchanged.

## `trux test`

```text
trux test [--fail-fast] [file.test.tx | dir]
```

Finds and runs unit tests. With no argument it searches the current directory recursively for `.test.tx` files (skipping
`.git`, `node_modules`, `bin`, and `tmp`). With a file argument it runs only that file; with a directory argument it
searches that directory.

| Flag | Description |
| --- | --- |
| `--fail-fast` | Stop after the first failing test. |

From the Trux checkout, use `trux test examples/projects` to skip intentional failures in `examples/errors/`.

See [Testing](/docs/guide/testing/) for how to write tests.

## `trux completion`

Generated by the CLI library ([Cobra](https://github.com/spf13/cobra)): prints a shell completion script for `bash`,
`zsh`, `fish`, or `powershell`. For example:

```bash
source <(trux completion bash)
```

## Environment variables

| Variable | Effect |
| --- | --- |
| `CC` | C compiler for normal programs. Default: `cc`. |
| `TRUX_LIBJWT_PREFIX` | Installation prefix for libjwt and its dependencies. |
| `NVCC` | CUDA compiler for programs with kernels. Default: `nvcc`. |

## Exit statuses

| Situation | `trux` exit status |
| --- | --- |
| Success | `0` |
| Compile error, C compiler failure or failing tests | `1` |
| Program exits with code `N` under `trux run` | `N` |
