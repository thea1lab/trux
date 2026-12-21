# trux Makefile
# All compiler logic lives in the packages you write by hand.
# These targets are just convenience wrappers.

GO := go
BINARY := trux
CMD := ./cmd/trux
RUN_BIN := ./bin/$(BINARY)

.PHONY: build run test bench bench-digits mnist mnist-bench transformer transformer-train shakespeare-docker fmt emit-c lsp clean

build:
	$(GO) build -o $(RUN_BIN) $(CMD)

# Usage: make run FILE=examples/hello.tx
run: build
	@if [ -z "$(FILE)" ]; then echo "Usage: make run FILE=path/to/file.tx"; exit 1; fi
	./bin/$(BINARY) run $(if $(DEBUG),--debug )$(RUN_FLAGS) $(FILE)

# Usage: make build-bin FILE=examples/hello.tx OUT=bin/hello
build-bin: build
	@if [ -z "$(FILE)" ]; then echo "Usage: make build-bin FILE=path/to/file.tx"; exit 1; fi
	@if [ -z "$(OUT)" ]; then echo "Usage: make build-bin FILE=path/to/file.tx OUT=path/to/output"; exit 1; fi
	./bin/$(BINARY) build -o $(OUT) $(FILE)

# Usage: make emit-c FILE=examples/hello.tx
emit-c: build
	@if [ -z "$(FILE)" ]; then echo "Usage: make emit-c FILE=path/to/file.tx"; exit 1; fi
	./bin/$(BINARY) emit-c $(FILE)

# Usage: make test           (verbose, prints every test)
#        make test VERBOSE=0 (quiet, summary only)
VERBOSE ?= 1

test:
	$(GO) test $(if $(filter 1,$(VERBOSE)),-v )$(GO_TEST_FLAGS) ./...

# Integer workload, GPU matrix multiply, Jacobi stencil, and a four-layer conv net.
bench: build
	@echo ===== examples/performance_integer.tx =====
	$(RUN_BIN) run examples/performance_integer.tx
	@echo ===== examples/gpu_matrix_multiply.tx =====
	$(RUN_BIN) run examples/gpu_matrix_multiply.tx
	@echo ===== examples/performance_stencil.tx =====
	$(RUN_BIN) run examples/performance_stencil.tx
	@echo ===== examples/performance_cnn.tx =====
	$(RUN_BIN) run examples/performance_cnn.tx

# Handwritten-digits HTTP+GPU. Linux, liburing, and CUDA. Not part of `bench`.
bench-digits:
	$(GO) run ./benchmarks/digits/

# MNIST MLP. Needs CUDA. Falls back to the committed two-row fixture when no
# trained model.txm is present; python3 export_mlp.py writes the real one.
mnist: build
	@cd examples/projects/mnist_mlp && if [ ! -f model.txm ]; then cp sample.txm model.txm; echo "using sample.txm; run export_mlp.py for the trained model"; fi
	@cd examples/projects/mnist_mlp && ../../../bin/$(BINARY) run main.tx

# CPU vs GPU timing for the MNIST MLP. Needs the generated model.txm; the
# committed sample fixture is too small to measure throughput.
mnist-bench: build
	@cd examples/projects/mnist_mlp && if [ ! -f model.txm ]; then echo "model.txm missing; run python3 export_mlp.py first"; exit 1; fi
	@cd examples/projects/mnist_mlp && ../../../bin/$(BINARY) run bench.tx

# Tiny character-level transformer. Needs CUDA; uses the committed model.txm
# and does not require Python or PyTorch. Optional overrides:
#   make transformer PROMPT="what is your name?\n" TOKENS=60
transformer: build
	@cd examples/projects/tiny_transformer && PROMPT=$(if $(PROMPT),"$(PROMPT)",) TOKENS=$(if $(TOKENS),"$(TOKENS)",) ../../../bin/$(BINARY) run main.tx

# Train and re-export the tiny transformer in Python/PyTorch.
transformer-train:
	@cd examples/projects/tiny_transformer && python3 train.py

# Build and run the Tiny Shakespeare HTTP + CUDA server inside a Docker
# container limited to 2 vCPUs and 4 GB RAM.
shakespeare-docker:
	./examples/projects/shakespeare_server/run-docker.sh

fmt: build
	./bin/$(BINARY) fmt -r

lsp:
	$(GO) build -o bin/trux-lsp ./tooling/lsp

clean:
	rm -rf bin/ tmp/ *.tx.c
	go clean -cache

.PHONY: verify verify-core verify-programs bench-runtime soak-http
verify-core: build
	$(RUN_BIN) fmt --check -r examples/projects/scorebook
	$(RUN_BIN) fmt --check -r examples/projects/verified_scores
	$(RUN_BIN) verify examples/projects/scorebook/main.tx
	$(RUN_BIN) verify examples/projects/verified_loops/main.tx
	@set -eu; work=$$(mktemp -d); trap 'rm -rf "$$work"' EXIT; \
	$(RUN_BIN) verify --certificate "$$work/scores.json" examples/projects/verified_scores/main.tx; \
	$(RUN_BIN) check-proof --native examples/projects/verified_scores/main.tx "$$work/scores.json"
	$(RUN_BIN) test examples/greeting
	$(RUN_BIN) test examples/projects
	go test ./internal/verify ./internal/certificate

verify-programs: build
	./tooling/verify-programs.sh

verify: verify-core
	go vet ./...
	go test -count=1 ./...
	go test -race ./internal/...
	go test ./internal/formatter -fuzz=FuzzRoundTrip -fuzztime=30s -parallel=2
	./tooling/verify-programs.sh
	./benchmarks/runtime/sanitize.sh

bench-runtime: build
	python3 benchmarks/runtime/measure.py $(BENCH_FLAGS)

soak-http: build
	python3 benchmarks/http/soak.py $(SOAK_FLAGS)

.PHONY: bench-verify
bench-verify:
	GOMAXPROCS=1 $(GO) run ./benchmarks/verify

.PHONY: bench-precision
bench-precision:
	TRUX_PRECISION_RUNS=$(or $(RUNS),5) $(GO) test -count=1 -v -run '^TestGPUPrecision$$' ./cmd/trux

.PHONY: sanitize-gpu
sanitize-gpu: build
	./benchmarks/runtime/sanitize-gpu.sh
