# Example Projects

Start with [verified_scores](verified_scores/main.tx) to see a proof for every function. Trux proves that `capScore` handles every signed 64-bit input, `curve` adds five points up to a limit of 100 for valid scores, and `main` returns zero. See the [correctness guarantee](../../docs/CORRECTNESS.md).

Run the verified examples from the repository root after building `trux`. All projects pass the [mandatory proof checks](../../docs/VERIFICATION_STATUS.md). The model examples validate tensor layouts with [gpu.tryMount](../../docs/TXM.md). They need CUDA to run.

```bash
trux verify --all examples/projects/verified_scores/main.tx
trux build --verified -o scores examples/projects/verified_scores/main.tx
./scores
trux verify examples/projects/scorebook/main.tx
printf 'Ada\n41\n' | trux run examples/projects/io_basics/main.tx
printf 'Ada\n7\n' | trux run examples/projects/interactive_counter/main.tx
printf 'review IO examples\n' | trux run examples/projects/file_notes/main.tx
printf 'Cara\nops\n' | trux run examples/projects/csv_roster/main.tx
trux run examples/projects/csv_quoting/main.tx
trux run examples/projects/scorebook/main.tx
trux test examples/projects/scorebook/scores.test.tx
trux run examples/projects/rotate_image/main.tx
trux run examples/projects/http_server/main.tx
```

`rotate_image` reads a PPM image, rotates it on CPU and GPU, writes both
outputs, and compares the results.

All 11 scorebook functions have contracts. The five unit tests cover specific inputs. See [verified_loops](verified_loops/main.tx) for a loop invariant, a termination measure and an update through a slice.

`http_server` serves `GET /`, `GET /health`, and `POST /echo` on
`127.0.0.1:8080`.
