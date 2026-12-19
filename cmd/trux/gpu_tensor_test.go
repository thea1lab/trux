package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestTensorOperations(t *testing.T) {
	raw, err := os.ReadFile("../../examples/gpu_tensor.tx")
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	for _, tc := range []struct{ old, new, reason string }{
		{"device, 3, 3", "device, 3, 4", "tensor shape"},
		{"device, 3, 3", "device, 3, 2", "tensor shape"},
		{"device, 3, 3", "device, 3, 0", "grid dimension"},
		{"table, 1, 3", "table, 1, 4", "slice out of range"},
		{"table, 1, 3", "table, 1, 1", "slice out of range"},
		{"rows, 1)", "rows, 2)", "axis out of range"},
		{"rows, columns", "rows, rows", "compatible shapes"},
		{"gram, gram", "gram, columns", "equal shapes"},
		{"transpose(rows)", "transpose(device)", "requires a matrix"},
		{"gpu.free(device)", "gpu.free(rows)", "cannot release a view"},
		{"  gpu.sync()\n", "", "synchronize"},
		{"== 154.0", "== 155.0", "assert"},
	} {
		path := writeTempSource(t, strings.Replace(src, tc.old, tc.new, 1))
		if _, err := compileFile(path, compileOptions{}); err == nil || !strings.Contains(err.Error(), tc.reason) {
			t.Errorf("change %q to %q: want %q got %v", tc.old, tc.new, tc.reason, err)
		}
	}
	for _, typ := range []string{"float", "float32"} {
		path := writeTempSource(t, strings.ReplaceAll(src, "float", typ))
		if _, err := compileFile(path, compileOptions{}); err != nil {
			t.Fatal(err)
		}
		t.Run(typ, func(t *testing.T) {
			requireNVCCAndCUDA(t)
			var out bytes.Buffer
			if err := runFile(&out, path); err != nil || out.String() != "output shape 2 by 2\n" {
				t.Fatalf("out=%q err=%v", out.String(), err)
			}
		})
	}
}

func TestTensorAliases(t *testing.T) {
	src := `package main

import "gpu"
import "tensor"

func main() int
  ensures result == 0
{
  let values []int = make([]int, 24)
  let data gpu.Buffer[int] = gpu.from(values)
  let batches gpu.Buffer[int] = tensor.reshape(data, 2, 2, 2, 3)
  let batch gpu.Buffer[int] = tensor.slice(batches, 1, 2)
  let rows gpu.Buffer[int] = tensor.reshape(batch, 4, 3)
  let last gpu.Buffer[int] = tensor.slice(rows, 3, 4)
  values[1] = 17
  gpu.copyToDevice(values[0:3], last)
  let flat gpu.Buffer[int] = gpu.view(batch, 9, 12)
  assert(tensor.rank(flat) == 1 && tensor.dim(flat, 0) == 3, "flatten")
  assert(tensor.rank(batch) == 4 && tensor.dim(batch, 0) == 1, "batch")
  assert(tensor.dim(rows, 1) == 3 && gpu.sum(flat) == 17, "updated")
  gpu.to(data, values)
  assert(values[22] == 17 && values[1] == 0, "offset")
  gpu.free(data)
  return 0
}
`
	path := writeTempSource(t, src)
	if _, err := compileFile(path, compileOptions{}); err != nil {
		t.Fatal(err)
	}
	requireNVCCAndCUDA(t)
	var out bytes.Buffer
	if err := runFile(&out, path); err != nil {
		t.Fatal(err)
	}
}
