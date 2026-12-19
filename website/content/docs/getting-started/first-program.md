---
title: "Your first program"
description: "Write a greeting, run it, build an executable and test a function."
icon: "play_arrow"
weight: 200
---

Start in the repository root after [building Trux](/docs/getting-started/install/). You'll write a program that
prints three greetings, change its behavior, then move the greeting into a function you can test.

## Write and run one file

Create `greet.tx` in the repository root.

{{< include "examples/greet.tx" "trux" >}}

Run it from your terminal.

```bash
./bin/trux run greet.tx
```

You should see three lines.

{{< include "website/outputs/greeting.txt" "text" >}}

Execution starts at `func main() int`. The two `let` statements declare a name and a count.
The loop starts at `0` and stops before `i` reaches `times`. Each `print` writes one line.
The final `return 0` tells the operating system the program succeeded. The required `ensures result == 0` states the exit status that the compiler proves. Compare the text with the expected output separately.

**Try a change.** Set `who` to `"Ada"` and `times` to `1`. Run the same command again.
You should see just `0: hello, Ada`. Restore the original values for the next step.

## Build an executable

`run` generates C in a temporary directory, compiles it, runs the program and removes the temporary files.
Use `build` to keep the executable. The required `-o` flag names the output file.

```bash
./bin/trux fmt greet.tx
./bin/trux build -o bin/greet greet.tx
./bin/greet
```

The formatter edits `greet.tx` in place. The executable prints the same three lines as `run`.
To see the generated C, run `./bin/trux emit-c greet.tx` and open `out/greet/greet.c`.
[How compilation works](/docs/internals/compilation/) explains the generated functions and runtime checks.

## Move the greeting into a package

The finished version is in `examples/greeting/`. Run it as supplied, or copy these three files into
a directory of your own and adjust the paths in the commands.

**greeting.tx** defines a function. The word `pub` lets another package call it.

{{< include "examples/greeting/greeting.tx" "trux" >}}

**main.tx** imports the file and calls `greeting.greet(who)` inside the loop.

{{< include "examples/greeting/main.tx" "trux" >}}

```bash
./bin/trux run examples/greeting/main.tx
```

The output stays the same. Now we can test how the function handles a name without running the loop.

## Test the greeting

**greeting.test.tx** imports the same source file. Because it belongs to `package greeting`,
it can call `greet` directly. If the text differs, `assert` fails the test.

{{< include "examples/greeting/greeting.test.tx" "trux" >}}

```bash
./bin/trux test examples/greeting/greeting.test.tx
```

Look for `1 passed, 0 failed`. If you see `undefined function "greet"`, check the import and the
package name. See [testing](/docs/guide/testing/) for test discovery and failure reports.

## Read a compiler error

Try a file that assigns an integer to a float. This command is supposed to fail.

{{< include "examples/errors/types_int_to_float.tx" "trux" >}}

```bash
./bin/trux run examples/errors/types_int_to_float.tx
```

{{< include "website/outputs/errors/types_int_to_float.txt" "text" >}}

The first line gives the file, line and column. The caret points to the value that needs a different type.
Use a float literal such as `1.0` when assigning to a float.
[Errors and failures](/docs/guide/errors/) covers runtime checks such as an out-of-bounds index.

## Where next

- [Verify a complete program](/docs/guide/contracts/) and see how one changed comparison breaks the proof.
- [Read input and process files](/docs/examples/projects-io/) to replace the hard-coded name with user input.
- [Learn the syntax](/docs/guide/) or [explore complete projects](/docs/examples/).
- [Give a coding agent the Trux guide](/docs/agents/) to help it write and verify a change.
