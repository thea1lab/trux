package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestGPUBufferSafety(t *testing.T) {
	requireNVCCAndCUDA(t)
	path := writeTempSource(t, `package main
import "gpu"
import "io"

kernel func stride(i int, dst gpu.Buffer[int], step int) {
  dst[i * step] = i
}

kernel func readAt(row int, col int, dst gpu.Buffer[int], src gpu.Buffer[int]) {
  dst[row * 2 + col] = src[row * 2 + col]
}

kernel func overwrite(i int, dst gpu.Buffer[float]) {
  dst[i] = 0.0
}

kernel func neighbor(i int, src gpu.Buffer[int], dst gpu.Buffer[int]) {
  dst[i] = src[(i + 1) % 3]
}

kernel func acrossBlocks(i int, dst gpu.Buffer[int]) {
  if i == 0 || i == 256 {
    dst[0] = i
  }
}

kernel func raw(dst gpu.Buffer[int]) {
  dst[0] = 1
}

kernel func shared(i int, src gpu.Buffer[int], dst gpu.Buffer[int]) {
  dst[i] = src[0]
  dst[i] = dst[i] + 1
}

kernel func rows(row int, col int, dst gpu.Buffer[int], width int) {
  dst[row * width + col] = row
}

kernel func broadcast(i int, data gpu.Buffer[int]) {
  data[i + 1] = data[0] + 7
}

kernel func mixed(i int, a gpu.Buffer[int], b gpu.Buffer[int]) {
  gpu.atomicAdd(a, 0, 1)
  b[0] = 0
}

kernel func remap(i int, data gpu.Buffer[int]) {
  i = 0
  data[i] = 1
}

func main() int {
  let mode int = io.readInt()
  let a gpu.Buffer[int] = gpu.alloc(3)
  let alias gpu.Buffer[int] = a
  let empty gpu.Buffer[int] = gpu.alloc(0)
  let host []int = make([]int, 3)
  let out gpu.Buffer[int] = gpu.alloc(4)
  if mode == 1 {
    gpu.launch1d(stride, 3, a, 2)
  } else if mode == 2 {
    gpu.launch2d(readAt, 2, 2, out, a)
  } else if mode == 3 {
    gpu.launch1d(stride, 1, empty, 1)
  } else if mode == 4 {
    gpu.launch1d(stride, 2, a, -1)
  } else if mode == 5 {
    gpu.free(a)
    gpu.free(alias)
  } else if mode == 6 {
    gpu.free(a)
    let replacement gpu.Buffer[int] = gpu.alloc(3)
    gpu.launch1d(stride, 3, alias, 1)
  } else if mode == 7 {
    gpu.free(alias)
    gpu.to(a, host)
  } else if mode == 8 {
    gpu.workspaceFloat("x", 1)
    gpu.free(gpu.borrowFloat("x"))
  } else if mode == 9 {
    gpu.mount("../../examples/projects/mnist_mlp/sample.txm")
    gpu.free(gpu.floats("w1"))
  } else if mode == 10 {
    gpu.free(a)
    gpu.copyToDevice(host, alias)
  } else if mode == 11 {
    gpu.mount("../../examples/projects/mnist_mlp/sample.txm")
    gpu.launch1d(overwrite, 1, gpu.floats("w1"))
  } else if mode == 12 {
    gpu.mount("../../examples/projects/mnist_mlp/sample.txm")
    gpu.copyToDevice(make([]float, 1), gpu.floats("w1"))
  } else if mode == 13 {
    gpu.launch1d(stride, 3, a, 0)
  } else if mode == 14 {
    gpu.launch1d(neighbor, 3, a, alias)
  } else if mode == 15 {
    gpu.launch1d(acrossBlocks, 257, a)
  } else if mode == 16 {
    gpu.launch(raw, 1, 1, 2, 1, 1, 1, a)
  } else if mode == 17 {
    gpu.launch2d(rows, 2, 2, out, 1)
  } else if mode == 18 {
    gpu.launch1d(shared, 3, a, alias)
  } else if mode == 19 {
    gpu.launch1d(remap, 3, a)
  } else if mode == 20 {
    gpu.copyToDevice(host, a)
    gpu.launch1d(mixed, 1, a, alias)
  } else if mode == 21 {
    let storage gpu.Buffer[int] = gpu.alloc(5)
    gpu.launch2d(readAt, 2, 2, gpu.view(storage, 1, 5), gpu.view(storage, 0, 4))
  } else if mode == 22 {
    gpu.free(gpu.view(a, 0, 3))
  } else if mode == 23 {
    let stale gpu.Buffer[int] = gpu.view(a, 1, 3)
    gpu.free(a)
    let replacement gpu.Buffer[int] = gpu.alloc(3)
    gpu.to(stale, host[0:2])
  } else if mode == 24 {
    gpu.to(gpu.view(gpu.view(a, 1, 3), 0, 3), host)
  } else if mode == 25 {
    gpu.copyToDevice(host, gpu.view(a, 1, 3))
  } else if mode == 26 {
    gpu.to(gpu.view(a, -1, 2), host)
  } else {
    let storage gpu.Buffer[int] = gpu.alloc(8)
    let left gpu.Buffer[int] = gpu.view(storage, 0, 4)
    let right gpu.Buffer[int] = gpu.view(storage, 4, 8)
    gpu.launch1d(stride, 4, left, 1)
    gpu.launch2d(readAt, 2, 2, right, left)
    gpu.to(right, host)
    assert(host[2] == 2, "disjoint subranges")
    gpu.to(gpu.view(storage, 8, 8), host[0:0])
    gpu.free(storage)
    gpu.launch1d(stride, 3, alias, 1)
    gpu.launch1d(broadcast, 2, alias)
    gpu.to(a, host)
    assert(host[1] == 7 && host[2] == 7, "shared reads of an unwritten element")
    gpu.launch1d(stride, 3, alias, 1)
    gpu.launch1d(shared, 3, a, out)
    gpu.launch2d(rows, 2, 2, out, 2)
    gpu.launch2d(readAt, 2, 2, out, out)
    gpu.to(a, host)
    assert(host[2] == 2, "partial block result")
  }
  gpu.sync()
  gpu.free(a)
  gpu.free(empty)
  gpu.free(out)
  return 0
}`)
	for _, debug := range []bool{true, false} {
		result, err := compileFile(path, compileOptions{fixture: backendTestCase{}})
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		src, err := writeGeneratedFiles(dir, "check", result)
		if err != nil {
			t.Fatal(err)
		}
		exe := filepath.Join(dir, "check")
		if err := compileGenerated(src, exe, generatedCompileOptions{UsesCUDA: true, Debug: debug}); err != nil {
			t.Fatal(err)
		}
		for i, want := range []string{
			"",
			"GPU index 4 out of bounds for length 3",
			"GPU index 3 out of bounds for length 3",
			"GPU index 0 out of bounds for length 0",
			"GPU index -1 out of bounds for length 3",
			"already freed", "already freed", "already freed",
			"mounted tensor or workspace", "mounted tensor or workspace",
			"already freed",
			"cannot write a mounted GPU tensor", "cannot write a mounted GPU tensor",
			"GPU data race at index 0", "GPU data race at index", "GPU data race at index 0",
			"GPU data race at index 0", "GPU data race at index 1", "GPU data race at index 0",
			"GPU data race at index 0", "GPU data race at index 0",
			"GPU data race at index", "cannot release a view", "already freed",
			"GPU view out of bounds", "larger than device buffer", "GPU view out of bounds",
		} {
			t.Run(fmt.Sprintf("debug=%t/mode=%d", debug, i), func(t *testing.T) {
				err := runExecutable(io.Discard, strings.NewReader(fmt.Sprint(i, "\n")), exe)
				if i == 0 {
					if err != nil {
						t.Fatal(err)
					}
					return
				}
				if i >= 13 && i <= 21 && !debug {
					want = "trux runtime error: CUDA"
				}
				if i >= 1 && i <= 4 {
					if !debug {
						want = "trux runtime error: CUDA"
					} else {
						line := 6
						if i == 2 {
							line = 10
						}
						want += fmt.Sprintf(" at %s:%d", filepath.Base(path), line)
					}
				}
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Fatalf("want %q, got %v", want, err)
				}
			})
		}
	}
}

func TestGPUAutomaticRelease(t *testing.T) {
	requireNVCCAndCUDA(t)
	path := writeTempSource(t, `package main
import "gpu"

kernel func fill(i int, data gpu.Buffer[int]) {
  data[i] = 42
}

type Device struct {
  data gpu.Buffer[int]
}

func pair() (gpu.Buffer[int], int) {
  for let i int = 0; i < 1; i = i + 1 {
    return create(false), 42
  }
  return create(true), 42
}

func wrapped() Device {
  return Device{data: create(true)}
}

func consume() int {
  let local Device = wrapped()
  let host []int = make([]int, 1)
  gpu.to(local.data, host)
  return host[0]
}

func create(early bool) gpu.Buffer[int] {
  let host []float = make([]float, 8)
  let scratch gpu.Buffer[float] = gpu.from(host)
  let data gpu.Buffer[int] = gpu.alloc(1)
  gpu.launch1d(fill, 1, data)
  if early {
    return data
  }
  let alias gpu.Buffer[float] = scratch
  gpu.free(alias)
  return data
}

func main() int {
  let host []int = make([]int, 1)
  for let i int = 0; i < 4; i = i + 1 {
    let data gpu.Buffer[int] = create(i == 0)
    gpu.to(data, host)
    assert(host[0] == 42, "returned buffer")
    if i == 0 {
      continue
    }
    if i == 2 {
      break
    }
    gpu.free(data)
  }
  let outer gpu.Buffer[int] = gpu.alloc(0)
  for let j int = 0; j < 1; j = j + 1 {
    let result gpu.Buffer[int], expected int = pair()
    outer = result
    assert(expected == 42, "tuple")
  }
  gpu.to(outer, host)
  gpu.free(outer)
  for let n int = 0; n < 4; n += 1 {
    assert(consume() == 42, "nested aggregate")
  }
  for let k int = 0; k < 4; k += 1 {
    let local Device = wrapped()
    gpu.to(local.data, host)
    assert(host[0] == 42, "loop aggregate")
  }
  let box Device = wrapped()
  gpu.to(box.data, host)
  return 0
}`)
	result, err := compileFile(path, compileOptions{fixture: backendTestCase{}})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	_, err = writeGeneratedFiles(dir, "check", result)
	if err != nil {
		t.Fatal(err)
	}
	// Count real CUDA calls. Only scratch and data may overlap in each iteration.
	probe := `#include <cuda_runtime.h>
#include <stdlib.h>
static int live, peak;
static cudaError_t allocate(void** ptr, size_t size) {
    cudaError_t err = cudaMalloc(ptr, size);
    if (err == cudaSuccess && ++live > peak) peak = live;
    return err;
}
static cudaError_t release(void* ptr) {
    cudaError_t err = cudaFree(ptr);
    if (err == cudaSuccess && ptr) --live;
    return err;
}
#define cudaMalloc allocate
#define cudaFree release
#define main program_main
#include "check.cu"
#undef main
int main() {
    int status = program_main();
    fprintf(stderr, "live=%d peak=%d\n", live, peak);
    return status || live != 0 || peak != 2;
}
`
	src := filepath.Join(dir, "probe.cu")
	if err := os.WriteFile(src, []byte(probe), 0600); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, "check")
	if err := compileGenerated(src, exe, generatedCompileOptions{UsesCUDA: true}); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(exe).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

func TestGPUAffineAccessSafety(t *testing.T) {
	requireNVCCAndCUDA(t)
	path := writeTempSource(t, `package main
import "gpu"
import "io"

kernel func offsetCopy(i int, dst gpu.Buffer[int], src gpu.Buffer[int], base int) {
  dst[i + base] = src[i] + 1
}

kernel func batchFill(i int, dst gpu.Buffer[int], batch int, size int) {
  let base int = batch * size
  dst[base + i] = i + 10
}

kernel func stridedFill(i int, dst gpu.Buffer[int], stride int, base int) {
  dst[i * stride + base] = i + 1
}

kernel func padded2d(row int, col int, dst gpu.Buffer[int], stride int) {
  dst[row * stride + col] = row * 10 + col + 1
}

kernel func colMajor2d(row int, col int, dst gpu.Buffer[int], height int) {
  dst[col * height + row] = row * 10 + col + 1
}

kernel func strided2d(row int, col int, dst gpu.Buffer[int], rs int, cs int) {
  dst[row * rs + col * cs] = row * 10 + col
}

kernel func addReadAlias(i int, a gpu.Buffer[int], b gpu.Buffer[int], out gpu.Buffer[int]) {
  out[i] = a[i] + b[i]
}

kernel func rows(i int, dst gpu.Buffer[int], width int) {
  for let j int = 0; j < width; j += 1 {
    dst[i * width + j] = i + j
  }
}

kernel func compoundStride(i int, dst gpu.Buffer[int], a int, b int) {
  dst[i * (a * b)] = i
}

func main() int {
  let mode int = io.readInt()
  let srcHost []int = make([]int, 8)
  for let i int = 0; i < 8; i = i + 1 {
    srcHost[i] = i + 1
  }
  let src gpu.Buffer[int] = gpu.from(srcHost)
  let dst gpu.Buffer[int] = gpu.alloc(16)
  let alias gpu.Buffer[int] = src
  let host []int = make([]int, 16)

  if mode == 1 {
    gpu.launch1d(offsetCopy, 4, alias, src, 1)
  } else if mode == 2 {
    gpu.launch1d(stridedFill, 4, dst, 0, 2)
  } else if mode == 3 {
    gpu.launch2d(padded2d, 2, 2, dst, 1)
  } else if mode == 4 {
    gpu.launch2d(colMajor2d, 2, 2, dst, 1)
  } else if mode == 5 {
    gpu.launch2d(strided2d, 4, 3, dst, 3, 2)
  } else if mode == 6 {
    gpu.launch1d(compoundStride, 2, dst, 4000000000, 4000000000)
  } else if mode == 7 {
    gpu.launch1d(rows, 1, dst, 17)
  } else {
    gpu.launch1d(rows, 4, dst, 4)
    gpu.to(dst, host)
    assert(host[0] == 0 && host[7] == 4 && host[15] == 6, "disjoint rows")
    gpu.launch1d(offsetCopy, 4, dst, src, 2)
    gpu.to(dst, host)
    assert(host[2] == 2 && host[5] == 5, "offset copy")

    gpu.launch1d(batchFill, 4, dst, 2, 4)
    gpu.to(dst, host)
    assert(host[8] == 10 && host[11] == 13, "batch fill")

    gpu.launch1d(stridedFill, 4, dst, 2, 1)
    gpu.to(dst, host)
    assert(host[1] == 1 && host[3] == 2 && host[7] == 4, "strided fill")

    gpu.launch2d(padded2d, 2, 2, dst, 4)
    gpu.to(dst, host)
    assert(host[0] == 1 && host[1] == 2 && host[4] == 11 && host[5] == 12, "padded 2d")

    gpu.launch2d(colMajor2d, 3, 2, dst, 2)
    gpu.to(dst, host)
    assert(host[0] == 1 && host[1] == 11 && host[2] == 2 && host[5] == 13, "col major 2d")

    gpu.launch1d(addReadAlias, 4, src, alias, dst)
    gpu.to(dst, host)
    assert(host[0] == 2 && host[3] == 8, "read-read alias fast path")
  }
  gpu.sync()
  return 0
}`)
	for _, debug := range []bool{true, false} {
		result, err := compileFile(path, compileOptions{fixture: backendTestCase{}})
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		src, err := writeGeneratedFiles(dir, "affine", result)
		if err != nil {
			t.Fatal(err)
		}
		exe := filepath.Join(dir, "affine")
		if err := compileGenerated(src, exe, generatedCompileOptions{UsesCUDA: true, Debug: debug}); err != nil {
			t.Fatal(err)
		}
		for mode, want := range []string{
			"",
			"GPU data race at index",
			"GPU data race at index 2",
			"GPU data race at index 1",
			"GPU data race at index 1",
			"GPU data race at index 6",
			"trux runtime error: CUDA",
			"GPU index 16 out of bounds for length 16",
		} {
			t.Run(fmt.Sprintf("debug=%t/mode=%d", debug, mode), func(t *testing.T) {
				err := runExecutable(io.Discard, strings.NewReader(fmt.Sprint(mode, "\n")), exe)
				if mode == 0 {
					if err != nil {
						t.Fatal(err)
					}
					return
				}
				if !debug {
					want = "trux runtime error: CUDA"
				}
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Fatalf("want %q, got %v", want, err)
				}
			})
		}
	}
}
