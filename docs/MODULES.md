# Modules

A Trux program starts at one entry file. Each import names a standard
package, a source file, or a package directory. The compiler follows
imports recursively and checks the complete program before generating C.

## Package manifests

Put a `trux.mod` file at the root of a project to give its packages a stable
import path. The gradebook example uses this layout.

```text
gradebook/
  trux.mod
  main.tx
  main.test.tx
  policy/
    grade.tx
    passes.tx
  lib/limits/
    trux.mod
    limit.tx
```

The top-level manifest declares the local dependency.

```text
module gradebook
require limits ./lib/limits
```

The dependency declares `module limits` in its own manifest. Run the
program and its tests from the repository root.

```sh
trux run examples/projects/gradebook/main.tx
trux test examples/projects/gradebook
```

The program prints `pass`. The test checks both sides of the cutoff.

### Manifest syntax

- Start with one `module NAME` line. Add one `require NAME PATH` line per
  direct dependency. Blank lines and comments starting with `#` are allowed.
- Names start with an ASCII letter or underscore, followed by letters,
  digits or underscores. Standard package names are reserved.
- Give a relative directory path without whitespace. Paths resolve from
  the manifest directory. A dependency may live in a sibling checkout.
- The dependency's own manifest must declare the required name.
  A manifest cannot require itself or declare a dependency twice.
- Resolution uses local sources only. Pin the source revisions in the
  project checkout for reproducible builds. No registry or network
  access is involved.

## Loader and import rules

| Import | Resolution |
| --- | --- |
| `import "io"` | The standard `io` package. Other examples include `csv`, `image`, `time`, `http` and `gpu`. |
| `import "tools/sum.tx"` | A file relative to the importing file. |
| `import "./tools"` | A directory relative to the importing file, with or without a manifest. |
| `import "gradebook/policy"` | The `policy` directory under the nearest manifest declaring `module gradebook`. |
| `import "limits"` | The root package of the dependency declared by `require limits`. |

Each file uses the nearest enclosing manifest. An import through a
module name must stay within that module. A nested manifest starts a
new module. Each dependency resolves its own imports. A program cannot
use a transitive dependency by name without declaring it directly.

Directory imports require at least one production `.tx` file. All must
declare the same package. Trux processes paths in lexical order and
excludes `.test.tx` files. Subdirectories are separate packages and load
only when imported. Explicit file imports also load sibling files with
the same package declaration. An entry file loads no siblings implicitly.

The loader resolves symbolic links, deduplicates files, detects import
cycles and preserves the original path and source position for diagnostics.
The language server uses the same resolver with open document contents.

## Visibility and name hygiene

The declared package name supplies the qualifier in a call. In the example,
`main.tx` calls `policy.grade(82)`. The public function `grade` can call
the private helper `passes` from its sibling file. Only `passes.tx`
imports the dependency that supplies `limits.passing`.

- Place imports after the package declaration and before declarations.
- Export a function, method, type or constant with `pub`. Other files
  in the same directory and package can also use private declarations.
- Each file must import the packages it uses directly. Two imports may
  share a package qualifier when their exported names are unambiguous.
- Names must be unique in a package. Internal names preserve distinct
  declarations across packages. The prefix `__trux_` is reserved.
- The only `main` function must be in the entry file.

## Separate compilation

Trux verifies the complete program on every build. For a host program
with several packages, it then groups functions by package, compiles
each group to an object and links the executable. Siblings share one
object. The entry package owns the process arguments and environment
snapshot. All packages use the same type declarations and prototypes.

To inspect the sources, start with an empty output directory.

```sh
trux emit-c --separate --out-dir out/grades examples/projects/gradebook/main.tx
cc -std=c11 -O2 -ffp-contract=off out/grades/main_pkg_*.c -lm -o out/grades/gradebook
out/grades/gradebook
```

The default `emit-c` command keeps the combined source for existing tools.
CUDA, native adapters, memory statistics and programs using HTTP, networking,
SQLite, JSON or JWT use the combined backend. Their runtime implementations
can depend on state or definitions local to a single translation unit.

### Incremental rebuilds

The compiler preprocesses each unit with the configured C compiler.
The cache key covers the resulting source, headers, compiler version,
target macros and optimization flags. An unchanged unit can reuse its
object. A changed function body usually rebuilds just its package.
Changing the shared declarations can invalidate every package.

Objects live under `trux/packages-v1` in the user cache directory.
Writes are atomic. A missing or damaged object is rebuilt. If the cache
is unavailable the compiler builds all objects locally. The link step
always runs. Deleting the package cache is safe between builds.
