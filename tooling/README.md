# Trux Tooling

This folder contains editor and language tooling for Trux.

## Language Server

`tooling/lsp` is a small Go LSP server. It supports:

- parse diagnostics for every `.tx` file
- type diagnostics for single-file `main` programs
- proof diagnostics for functions in the open document, including replayed counterexamples. Run `trux verify --all main.tx` to check every loaded function
- document formatting through the same formatter used by `trux fmt`
- keyword, type, builtin, local, function, struct, and standard-package completions
- hover text for core language forms, functions, and standard-package calls
- go to definition and find references for local bindings, including multi-return bindings and multi-assignment targets

It reads standard packages and their members from `internal/stdlib`, so imports such as `io`, `csv`, `errors`, `time`, `http`,
`image`, `gpu`, `sqlite`, `json`, and `jwt` complete and hover without a separate tooling list.

Build it from the repository root:

```bash
make lsp
```

Then copy `bin/trux-lsp` to a directory in your `PATH`. The VS Code extension expects `trux-lsp` to be available in `PATH` by default.

## VS Code Extension

`tooling/vscode-trux` contributes `.tx` language registration, syntax highlighting, and a client that starts `trux-lsp`.

To use a custom language server location, set:

```json
{
  "trux.languageServer.path": "/path/to/trux-lsp"
}
```

## Contract verification

The editor uses the same Go verifier as the CLI. It formats each `requires`, `ensures`, `invariant` and `decreases` clause on a separate line. Every build requires a proof for every loaded function before generating C. The [correctness guarantee](../docs/CORRECTNESS.md) applies to typed IR.

## Lean proof experiment

Lean is optional. The CLI and editor run without it.

[`tooling/lean-scorebook`](lean-scorebook/main.go) translates the scorebook's `capScore` function from typed Trux IR and asks Lean to prove that it clamps every integer to the range 0 through 100. See [Correctness in Trux](../docs/CORRECTNESS.md) for the experiment, its limits and how to run it.
