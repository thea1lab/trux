package main

import (
	"fmt"
	"io"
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
