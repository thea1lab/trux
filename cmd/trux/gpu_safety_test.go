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
  } else {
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
		result, err := compileFile(path, compileOptions{})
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
			"GPU data race at index 0",
		} {
			t.Run(fmt.Sprintf("debug=%t/mode=%d", debug, i), func(t *testing.T) {
				err := runExecutable(io.Discard, strings.NewReader(fmt.Sprint(i, "\n")), exe)
				if i == 0 {
					if err != nil {
						t.Fatal(err)
					}
					return
				}
				if i >= 13 && !debug {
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
  let box Device = wrapped()
  gpu.to(box.data, host)
  return 0
}`)
	result, err := compileFile(path, compileOptions{})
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
