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

## Generated code

The compiler resolves names and verifies contracts over one combined
program. The C backend emits a program source and a runtime header.
