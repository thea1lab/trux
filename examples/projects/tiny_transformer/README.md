# Tiny transformer

A two-layer character-level transformer trained in PyTorch, exported to a TXM1
file, and run in Trux. Training stays in Python; `main.tx` only loads the
weights, runs the forward pass, and compares its output with the reference.

The model is deliberately small enough to keep entirely resident: 65
characters, a 128-token context, 128-wide embeddings, four heads, and a
512-wide MLP. It has 429,889 parameters, or about 3.5 MB as float64. The
committed `model.txm` also carries the prompt tokens and every expected logit,
so `make transformer` does not need Python or PyTorch.

Running either the CPU or GPU path needs an NVIDIA GPU and `nvcc`, because
`gpu.tryMount` uploads the checked tensors. The CPU section launches no
kernels. Python is only needed to retrain or re-export.

## Proof and input limits

Trux checks seven layer algorithms on the host and GPU. It verifies the forward pass for each context length from 1 to 128, including the triangular region used by causal attention. Each model file must pass the shape and range checks in `gpu.tryMount`. A failed check returns status 1 before any layer runs.

Use 1 to 128 vocabulary characters in the decoded prompt, up to 256 bytes before newline decoding. `TOKENS` accepts up to four digits and a value from 1 through 1,024. For the fixture prompt and up to 108 tokens, both traces are compared with the exported reference. Other runs compare the GPU trace with the CPU trace. Those numerical checks run after timing. The proof does not predict the text the model will generate.

## Run

```console
$ make transformer                                           # default prompt ("JULIET:\n", 108 tokens)
$ make transformer PROMPT="what is your name?\n" TOKENS=60   # custom prompt and token count
$ make transformer-train                                     # optional: train and export again
```

`make transformer` builds the compiler and runs `main.tx`. You can pass
`PROMPT` and `TOKENS` on the command line (or edit `prompt` and `genLen` in
`main.tx`); when they differ from the committed `"JULIET:\n"` fixture, the GPU
path is checked value-by-value (`1e-9`) and token-by-token against the CPU
path. To train from scratch, `train.py` needs `numpy` and `torch`; it downloads
Tiny Shakespeare (about 1.1 MB) into `data/` on the first run, trains 8,000
steps, and writes `checkpoint.pt` and `model.txm`. `data/` and `checkpoint.pt`
are gitignored; `model.txm` is committed so the inference example runs without
a Python environment.

To export from an existing checkpoint without training:

```console
$ cd examples/projects/tiny_transformer
$ python3 train.py --export-only
```

## Output

This is one real run on a GTX 1660 with CUDA 12.0. The generated text is
greedy, so it is exactly the token sequence the Python reference produced.

```text
model: layers 2 heads 4 width 128 mlp 512 vocab 65 context 128
prompt:
JULIET:

reference text:
JULIET:
I will stand the state of the dead of the death.

CAPULET:
And there is the state of the death of the death.
cpu text:
JULIET:
I will stand the state of the dead of the death.

CAPULET:
And there is the state of the death of the death.
gpu text:
JULIET:
I will stand the state of the dead of the death.

CAPULET:
And there is the state of the death of the death.
cpu values checked 7540
cpu values outside 1e-9 0
cpu max logit difference 7.41628980449605e-14
cpu token mismatches 0
gpu values checked 7540
gpu values outside 1e-9 0
gpu max logit difference 8.79296635503124e-14
gpu token mismatches 0
text mismatches 0
cpu generation nanos 2775113445
gpu generation nanos 398657073
cpu nanoseconds per token 25695494
gpu nanoseconds per token 3691269
cpu prefill nanos 47133130
gpu prefill nanos 10128874
cpu/gpu generation 6.96x
cpu/gpu prefill 4.65x
```

The check is not just the argmax. The prompt is 8 characters, so its forward
pass produces `8 * 65 = 520` final-layer values. Each of the 108 generated
tokens has a distribution of 65 values, for `108 * 65 = 7,020` more. That is
7,540 values per path, and every one is compared with PyTorch's float64
reference at an absolute tolerance of `1e-9`. The generated token IDs and the
whole prompt-to-text path are compared exactly.

For this run, the largest differences from the exporter were 7.42e-14 on the CPU and 8.80e-14 on the GPU. All 7,540 values per backend passed the 1e-9 tolerance. Token IDs and generated text matched exactly.

## Device generation

`generateGpu` uploads the prompt once. At each step a single GPU lane
finds the first maximum in the last row of logits, records that token and
appends it to the context. When the window is full, the same lane shifts
the remaining tokens left before appending. The host receives just the
generated token IDs in a single download. The program checks the transfer
counts and compares every ID with the full-logit GPU path.

To exercise the shift, run `PROMPT=JULIET TOKENS=125 trux run main.tx`
from this directory. Check for `inference transfers 1 up 1 down` and
`inference token mismatches 0`.

## Cached inference

The first pass computes the whole prompt and stores a key and value for
each layer and position. Each subsequent pass projects one new row and
attends to the stored prefix. Once the 128-token window shifts, every
retained token has a different absolute position. The next pass rebuilds
both caches to account for the new position embeddings.

A validation pass downloads the last row of logits at each step. The
example compares those values with the full GPU pass, including after a
shift. The timed inference pass keeps the context on the GPU. It uploads
the prompt once and downloads the generated IDs once.

CUDA events measure prefill through the first token selection, then the
remaining steps. A one-token request has no decode interval. On a GTX
1660 the default prompt produced these results in one run.

```text
cached prefill microseconds 1478
cached decode microseconds per token 2095
inference transfers 1 up 1 down
cached values checked 7020
cached values outside 1e-9 0
inference token mismatches 0
```

## CPU vs GPU

Both reference paths warm up before timing. Their generation timings include trace capture. Each step recomputes the full context, with 25 launches, synchronization and a copy of the GPU logits back to the host. The prefill measurement runs a single 116-token context. These numbers describe the run above and will vary with the hardware and load.

| Pass | CPU | GPU | CPU / GPU |
| --- | ---: | ---: | ---: |
| 108-token generation | 2.775 s | 0.399 s | 6.96x |
| Per generated token | 25.7 ms | 3.69 ms | 6.96x |
| 116-token prefill | 47.1 ms | 10.1 ms | 4.65x |

## Tensor layout

All layer weights have a leading layer dimension, so the CPU loop indexes
`layer * ...` and the kernels receive a `weightBase` offset into one flat
buffer. Linear weights are stored `[out, in]`, the same layout as PyTorch's
`nn.Linear.weight`, so each row of the weight and each row of the input are
walked in the same order. The `c_attn` weight is split into `wq`, `wk`, and
`wv` at export.

| Name | Shape | Dtype | Meaning |
| --- | --- | --- | --- |
| `config` | `[6]` | int | vocab, context, layers, heads, width, MLP |
| `inv_width` | `[1]` | float | `1 / width` for layer norm |
| `attn_scale` | `[1]` | float | `1 / sqrt(head_dim)` |
| `ln_eps` | `[1]` | float | layer norm epsilon, `1e-5` |
| `tok_emb` | `[65, 128]` | float | character embeddings |
| `pos_emb` | `[128, 128]` | float | position embeddings |
| `ln1_g`, `ln1_b` | `[2, 128]` | float | first layer norm per block |
| `wq`, `wk`, `wv`, `wo` | `[2, 128, 128]` | float | attention projections |
| `bq`, `bk`, `bv`, `bo` | `[2, 128]` | float | attention biases |
| `ln2_g`, `ln2_b` | `[2, 128]` | float | second layer norm per block |
| `w1` | `[2, 512, 128]` | float | MLP up projection |
| `b1` | `[2, 512]` | float | MLP up bias |
| `w2` | `[2, 128, 512]` | float | MLP down projection |
| `b2` | `[2, 128]` | float | MLP down bias |
| `lnf_g`, `lnf_b` | `[128]` | float | final layer norm |
| `wout` | `[65, 128]` | float | output projection |
| `bout` | `[65]` | float | output bias |
| `prompt_tokens` | `[8]` | int | `JULIET:\n` in vocab IDs |
| `expected_prompt_logits` | `[8, 65]` | float | PyTorch logits for all prompt positions |
| `expected_step_logits` | `[108, 65]` | float | PyTorch logits for each greedy step |
| `expected_tokens` | `[108]` | int | greedy token IDs to compare |

The prompt is 8 characters and the generation is 108 tokens, so the longest
forward pass is 116 tokens, inside the 128-token context. The vocabulary is the
65 distinct characters in Tiny Shakespeare:

```text
\n !$&',-.3:;?ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz
```

## How the chain is checked

1. `train.py` trains in PyTorch, loads the best validation checkpoint, converts
   the model to float64, and recomputes the prompt logits, every step's logits,
   and the greedy token IDs.
2. It refuses to export if any greedy step has a top-2 margin at or below
   `1e-7`. The smallest margin in the committed run is `0.00579486`.
3. It writes the weights and fixtures with `python/txm.py` and runs
   `txm.verify` on the file.
4. `main.tx` mounts the file once, runs the same forward pass on the host and
   with CUDA kernels, compares all 7,540 values per path, then compares the
   generated text with the reference.

The host math calls live in `hostmath.tx`. A `math` import is visible to the
whole file, including kernels, where bare `sqrt` and `exp` are the GPU
builtins. Keeping the host layer functions in a separate module avoids shadowing
those kernel names.

## Training

The defaults are in `train.py`: batch 64, context 128, 2 layers, 4 heads,
128-wide, AdamW with a peak learning rate of `3e-4`, 100 warmup steps, cosine
decay, and 8,000 steps. The best validation loss was `1.359375`. Training and
export are Python-only; nothing in `main.tx` updates a weight.

The model is a language model, not a chatbot. It was trained on about 1.1 MB of
Shakespeare and produces plausible character sequences, not facts. The point is
that a real transformer's entire inference path matches the Python reference
value by value on both CPU and GPU.

## Files

| File | |
| --- | --- |
| `train.py` | train in PyTorch, build the float64 reference, write TXM1 |
| `main.tx` | CPU and GPU forward passes, value checks, greedy generation, timings |
| `hostmath.tx` | seven checked host layer operations |
| `model.txm` | committed inference artifact, weights plus fixtures |
| `README.md` | these notes |

`model.txm` is 3,501,437 bytes: 30 tensors, including the weights, config, and
the reference logits and tokens. The training data and checkpoint are not part
of the repository.
