package main

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestGPUReductionProof(t *testing.T) {
	const example = "../../examples/gpu_reductions.tx"
	source, err := os.ReadFile(example)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := compileFile(example, compileOptions{}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ from, to, reason string }{
		{"first == 1", "first == 256", "verification failed"},
		{"gpu.from(scores)", "gpu.alloc(257)", "fully initialized"},
		{"gpu.max(data)", "gpu.max(scores)", "expects a gpu.Buffer"},
		{"gpu.argmax(data)", "gpu.argmax(data, 1)", "expects 1 argument"},
		{"scores[1] = 42", "scores[1] = 9223372036854775807", "overflow"},
	} {
		path := writeTempSource(t, strings.Replace(string(source), tc.from, tc.to, 1))
		if _, err := compileFile(path, compileOptions{}); err == nil || !strings.Contains(err.Error(), tc.reason) {
			t.Errorf("%q: want %q, got %v", tc.to, tc.reason, err)
		}
	}
	const empty = `package main

import "gpu"

func main() int
  ensures result == 0
{
  let xs []int = make([]int, 0)
  let buf gpu.Buffer[int] = gpu.from(xs)
  let total int = gpu.sum(buf)
  gpu.free(buf)
  return total
}
`
	if _, err := compileFile(writeTempSource(t, empty), compileOptions{}); err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"max", "argmax"} {
		if _, err := compileFile(writeTempSource(t, strings.Replace(empty, "gpu.sum", "gpu."+op, 1)), compileOptions{}); err == nil || !strings.Contains(err.Error(), "nonempty") {
			t.Errorf("%s: %v", op, err)
		}
	}
	t.Run("CUDA", func(t *testing.T) {
		requireNVCCAndCUDA(t)
		var out bytes.Buffer
		if err := runFile(&out, example); err != nil || out.String() != "81 42 1\n" {
			t.Fatalf("out=%q err=%v", out.String(), err)
		}
	})
}

func TestGPUReductionWidthsCUDA(t *testing.T) {
	requireNVCCAndCUDA(t)
	var src strings.Builder
	src.WriteString("package main\nimport \"gpu\"\nfunc main() int {\n")
	for _, typ := range []string{"int", "int32", "uint32", "uint8", "float", "float32"} {
		// Two equal maxima in different blocks. The last block has one
		// active lane, and 257 block results require two further passes.
		fmt.Fprintf(&src, `
 let a%[1]s []%[1]s = make([]%[1]s, 65537)
 a%[1]s[42] = %[1]s(7)
 a%[1]s[65536] = %[1]s(7)
 let b%[1]s gpu.Buffer[%[1]s] = gpu.from(a%[1]s)
 assert(gpu.sum(b%[1]s) == %[1]s(14), "sum %[1]s")
 assert(gpu.max(b%[1]s) == %[1]s(7), "max %[1]s")
 assert(gpu.argmax(b%[1]s) == 42, "argmax %[1]s")
 gpu.free(b%[1]s)
`, typ)
	}
	src.WriteString(`
 let xs []float = make([]float, 259)
 for let i int = 0; i < len(xs); i += 1 { xs[i] = -9.0 }
 xs[258] = -2.0
 let negatives gpu.Buffer[float] = gpu.from(xs)
 assert(gpu.max(negatives) == -2.0 && gpu.argmax(negatives) == 258, "negative tail")
 xs[257] = 0.0 / 0.0
 xs[256] = 0.0 / 0.0
 let nan gpu.Buffer[float] = gpu.from(xs)
 let maxVal float = gpu.max(nan)
 assert(maxVal != maxVal && gpu.argmax(nan) == 256, "first NaN")
 let zero []int = make([]int, 0)
 let empty gpu.Buffer[int] = gpu.from(zero)
 assert(gpu.sum(empty) == 0, "empty")
 return 0
}
`)
	var out bytes.Buffer
	if err := runBackendFixture(&out, writeTempSource(t, src.String())); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
}
