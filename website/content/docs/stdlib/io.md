---
title: "io"
description: "Reading stdin, whole text files, and the environment, and writing files."
icon: "input"
weight: 100
# The old combined "io and csv" page lived here.
aliases: ["/docs/stdlib/io-csv/"]
---

```trux
import "io"
```

**What it is.** Line-by-line reads from standard input, typed reads (`int`, `float`, `bool`), whole-file reads and
writes, and a snapshot of the environment.

**Why.** Programs need input and output. These calls cover stdin and whole files, with no file handles to open or
close.

**When you don't need it.** For output to the terminal, `print` is a builtin and needs no import. For comma-separated
data, use [`csv`](/docs/stdlib/csv/).

| Function | Returns | Description |
| --- | --- | --- |
| `io.readLine()` | `string` | Reads one line from stdin, without the trailing `\n` (a trailing `\r` is also dropped). Returns `""` at end of input. |
| `io.tryReadInt()` | `(int, error)` | Returns a signed 64-bit decimal integer or an error for EOF, an empty line, malformed input, embedded NUL or overflow. |
| `io.readInt()` | `int` | Reads one line and parses it as a base-10 64-bit integer. Leading and trailing whitespace is ignored; a leading `+` or `-` is allowed. |
| `io.readFloat()` | `float` | Reads one line and parses it as a floating-point number, such as `2.5`, `-0.1`, or `1e3`. Surrounding whitespace is ignored. |
| `io.readBool()` | `bool` | Reads one line, which must be exactly `true` or `false` after surrounding whitespace is removed. |
| `io.readFile(path string)` | `(string, error)` | Returns the entire contents of a file, byte for byte, along with an error if reading failed. |
| `io.writeFile(path string, contents string)` | `error` | Creates or overwrites a file with exactly `contents`; no newline is added. Returns an error if writing failed. |
| `io.createDir(path string)` | `error` | Creates a new directory. Returns an error if the directory already exists or cannot be created. |
| `io.remove(path string)` | `error` | Deletes a single file or empty directory. Returns an error if target is missing or if directory is non-empty. |
| `io.readDir(path string)` | `(list[string], error)` | Returns directory entry base names sorted lexicographically (omitting `.` and `..`), or an empty list and an error on failure. |
| `io.exists(path string)` | `bool` | Returns `true` if a file or directory exists at `path`. |
| `io.isFile(path string)` | `bool` | Returns `true` if `path` exists and is a regular file. |
| `io.isDir(path string)` | `bool` | Returns `true` if `path` exists and is a directory. |
| `io.env()` | `map[string]string` | Returns a new copy of the environment snapshot. The snapshot is loaded once before `main`. |

## Reading stdin

Use `io.tryReadInt()` in a verified program and handle the error before relying on the number. The verifier rejects the aborting `io.readInt()` call. Each read consumes a line when one is available. `io.readInt`, `io.readFloat`, and `io.readBool` read a line the same way
`io.readLine` does and then parse it, so put each value on its own line:

{{< include "examples/projects/interactive_counter/main.tx" "trux" >}}

```shell-session
$ printf 'Ada\n7\n' | trux run examples/projects/interactive_counter/main.tx
```

{{< include "website/outputs/interactive_counter.txt" "text" >}}

At end of input `io.readLine` returns `""`, the same as for an empty line, so there's no way to tell the two apart.
The typed reads fail at end of input, because `""` isn't a valid number or boolean.

## Environment

`io.env()` returns a `map[string]string`. In a program that calls it, the runtime builds one snapshot before the first
line of `main` and keeps it for the process. Each call returns a new copy of that snapshot. Writing into the returned
map leaves the next call unchanged, and it does not change the operating-system environment. A program that never calls
`io.env` does not open `.env`.

The snapshot starts as the process environment. A file named `.env` in the directory where the process started then
overwrites those keys. A missing file is skipped. An empty file leaves the process environment as it is.

Lines are `KEY=VALUE`, split on the first `=`. Blank lines are skipped, and so is a line whose first non-whitespace
character is `#`. A trailing `\r` is discarded. The key is trimmed and must match `[A-Za-z_][A-Za-z0-9_]*`. The value
is the rest of the line, unchanged, so `KEY=` is an empty string and `KEY=a=b` has the value `a=b`. The same key later
in the file keeps its slot and takes the later value. A key that was not already present is added at the end, in file
order. Spelling is exact, so `PATH` and `Path` are different keys.

```trux
import "io"

let env map[string]string = io.env()
let port string = env["PORT"]
```

A missing key reads as `""`. `let port string, ok bool = env["PORT"]` reports whether that key was loaded.

A bad line, a bad key, or a `.env` that exists but cannot be read stops the program before user code, with exit status
`1`.

## Reading and writing files

`io.readFile` returns the whole file as one `string`, including its final newline if it has one. `io.writeFile`
replaces the file's contents in one call; there's no append mode, so to add to a file, read it, extend the string,
and write it back:

{{< include "examples/projects/file_notes/main.tx" "trux" >}}

```shell-session
$ printf 'review IO examples\n' | trux run examples/projects/file_notes/main.tx
```

{{< include "website/outputs/file_notes.txt" "text" >}}

The blank line in the output comes from `seed.txt`: the file ends with a newline, and the program adds another
before the line it read from stdin.

Relative paths are resolved against the **current working directory** of the running program, not against the
`.tx` file. The example projects use paths such as `examples/projects/file_notes/seed.txt`, so run them from the
repository root.

## Errors

**Common mistakes.** Typed reads stop the program when the line doesn't parse:

{{< include "examples/errors/io_read_int.tx" "trux" >}}

```shell-session
$ printf 'abc\n' | trux run examples/errors/io_read_int.tx
```

{{< include "website/outputs/errors/io_read_int.txt" "text" >}}

A missing file:

{{< include "examples/errors/io_missing_file.tx" "trux" >}}

{{< include "website/outputs/errors/io_missing_file.txt" "text" >}}

Using `io` without importing it is a compile error:

{{< include "website/outputs/errors/io_not_imported.txt" "text" >}}

The following example fails verification because the aborting read has no proof for arbitrary input.

| Message | Cause |
| --- | --- |
| `trux runtime error: invalid int input` | `io.readInt` got a line that isn't a whole base-10 number, or one that doesn't fit in an `int` |
| `trux runtime error: invalid float input` | `io.readFloat` got a line that isn't a number |
| `trux runtime error: invalid bool input` | `io.readBool` got anything other than `true` or `false` |
| `trux runtime error: file path contains NUL byte` | an operation required a C path containing no NUL bytes. `io.readFile` returns an error for this case |
| `trux runtime error: .env:N: invalid line` | a `.env` line is not blank, not a comment, and has no `=` |
| `trux runtime error: .env:N: invalid key` | a `.env` key is outside `[A-Za-z_][A-Za-z0-9_]*` |
| `trux runtime error: .env: cannot open` | `.env` exists but cannot be opened |
| `trux runtime error: .env: not a regular file` | `.env` exists and is not a regular file |
| `trux runtime error: .env: cannot read` | `.env` could not be read |

File operations (`io.readFile`, `io.writeFile`) return explicit `error` values instead of stopping the program directly:

| Error message | Cause |
| --- | --- |
| `failed to open file for reading` | `io.readFile` couldn't open the file |
| `failed to open file for writing` | `io.writeFile` couldn't open or create the file |
| `failed to seek file` / `read failed` | an error occurred during read operations |

Callers must unpack or explicitly handle errors returned by file operations.

## Reading CSV {#csv}

For comma-separated files, use the [`csv` package](/docs/stdlib/csv/). It reads and writes whole files the same way
`io.readFile` and `io.writeFile` do, and returns the parsed cells as a `list[string]`.

See [IO packages](/docs/design-notes/io/) for the design notes.
