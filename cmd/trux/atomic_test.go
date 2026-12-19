package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestGPUAtomicProof(t *testing.T) {
	const example = "../../examples/gpu_histogram.tx"
	raw, err := os.ReadFile(example)
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	code, err := compileFile(example, compileOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(code.CSource, "rt_gpu_watch(") {
		t.Fatal("expected atomic access tracking")
	}
	for _, tc := range []struct{ old, new, reason string }{
		{"keys[512] = 2", "keys[512] = 3", "atomic index"},
		{"513, ids, counts", "513, ids, ids", "separate initialized buffers"},
		{"gpu.atomicAdd", "gpu.atomicMax", "differs from contract"},
		{"keys[i], 1", "keys[i], 2", "increment by one"},
		{"gpu.sync()\n  ", "", "synchronize"},
		{"weights[0] = 10", "weights[0] = 9223372036854775807", "overflow"},
		{"weights[0] = 10", "weights[0] = 9223372036854775807\n  weights[1] = -9\n  keys[1] = 2", "overflow"},
		{"gpu.from(bins)", "gpu.alloc(3)", "initialize atomic output"},
	} {
		path := writeTempSource(t, strings.Replace(src, tc.old, tc.new, 1))
		if _, err := compileFile(path, compileOptions{}); err == nil || !strings.Contains(err.Error(), tc.reason) {
			t.Errorf("change %q to %q: want %q got %v", tc.old, tc.new, tc.reason, err)
		}
	}
	for _, tc := range []struct{ op, contract, expected string }{
		{"atomicMax", "scatterMax", "bins[0] == 3 && bins[1] == 0 && bins[2] == 10"},
		{"atomicMin", "scatterMin", "bins[0] == 0 && bins[1] == 0 && bins[2] == 0"},
		{"atomicAdd", "scatterSum", "bins[0] == 3 && bins[1] == 0 && bins[2] == 1"},
	} {
		s := strings.NewReplacer("scatterSum", tc.contract, "atomicAdd(bins, keys[i], weights", tc.op+"(bins, keys[i], weights", "bins[0] == 3 && bins[1] == 0 && bins[2] == 19", tc.expected).Replace(src)
		if tc.op == "atomicAdd" {
			s = strings.Replace(s, "weights[512] = 9", "weights[512] = -9", 1)
		}
		if _, err := compileFile(writeTempSource(t, s), compileOptions{}); err != nil {
			t.Errorf("%s: %v", tc.op, err)
		}
	}
	t.Run("CUDA", func(t *testing.T) {
		requireNVCCAndCUDA(t)
		var out bytes.Buffer
		if err := runFile(&out, example); err != nil || out.String() != "counts 511 0 2\nsums 3 0 19\n" {
			t.Fatalf("out=%q err=%v", out.String(), err)
		}
	})
}

func TestGPUAtomicWidths(t *testing.T) {
	requireNVCCAndCUDA(t)
	src := `package main
import "gpu"
kernel func update(i int, signed gpu.Buffer[int32], unsigned gpu.Buffer[uint32], wide gpu.Buffer[int]) {
  gpu.atomicMin(signed, 0, -int32(i))
  gpu.atomicAdd(signed, 1, 1)
  gpu.atomicMax(unsigned, 0, uint32(i))
  gpu.atomicAdd(unsigned, 1, 1)
  gpu.atomicMin(wide, 0, -i)
  gpu.atomicMax(wide, 1, i)
}
func main() int {
  let a []int32 = make([]int32, 2)
  let b []uint32 = make([]uint32, 2)
  let c []int = make([]int, 2)
  let da gpu.Buffer[int32] = gpu.from(a)
  let db gpu.Buffer[uint32] = gpu.from(b)
  let dc gpu.Buffer[int] = gpu.from(c)
  gpu.launch1d(update, 1025, da, db, dc)
  gpu.sync()
  gpu.to(da, a)
  gpu.to(db, b)
  gpu.to(dc, c)
  assert(a[0] == -1024 && a[1] == 1025, "signed")
  assert(b[0] == 1024 && b[1] == 1025, "unsigned")
  assert(c[0] == -1024 && c[1] == 1024, "wide")
  return 0
}`
	var out bytes.Buffer
	if err := runBackendFixture(&out, writeTempSource(t, src)); err != nil {
		t.Fatal(err)
	}
}
