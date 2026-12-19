package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestDeviceFunctionProof(t *testing.T) {
	const example = "../../examples/gpu_device.tx"
	code, err := compileFile(example, compileOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(code.CSource, "static __device__ double trux_f_5_halve(") {
		t.Fatal("missing CUDA helper")
	}
	src, err := os.ReadFile(example)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ old, new, reason string }{
		{"scales(data, 0.5)", "scales(data, 0.25)", "kernel factor differs"},
		{"ensures result == x *0.5", "ensures result == x *0.25", "verification failed"},
		{"  ensures result == x", "  requires x >= 0.0\n  ensures result == x", "unconditional scale helper"},
		{"gpu.from(input)", "gpu.alloc(257)", "cover initialized storage"},
		{"halfValues, 257", "halfValues, 256", "cover initialized storage"},
		{"  gpu.sync()\n", "", "synchronize initialized"},
	} {
		changed := strings.Replace(string(src), tc.old, tc.new, 1)
		if _, err := compileFile(writeTempSource(t, changed), compileOptions{}); err == nil || !strings.Contains(err.Error(), tc.reason) {
			t.Errorf("change %q: expected %q, got %v", tc.old, tc.reason, err)
		}
	}
	t.Run("CUDA", func(t *testing.T) {
		requireNVCCAndCUDA(t)
		var out bytes.Buffer
		if err := runFile(&out, example); err != nil || out.String() != "2\n" {
			t.Fatalf("out=%q err=%v", out.String(), err)
		}
	})
}

func TestDeviceFunctionRestrictions(t *testing.T) {
	for _, tc := range []struct{ decl, body, reason string }{
		{"device func f() int { print(1) return 0 }", "", "cannot call"},
		{"func host() int { return 1 } device func f() int { return host() }", "", "cannot call"},
		{"device func f(x int) int { return x }", "let a = f(1)", "host cannot call"},
		{"device func f(x gpu.Buffer[int]) int { return x[0] }", "", "must be a scalar"},
		{"device func f() int { return g() } device func g() int { return f() }", "", "recursive device call"},
		{"device func f(x int) int { if x > 0 { return x } }", "", "return on all paths"},
		{"device func f() int { return true }", "", "device return"},
		{"device func f(x int) int { return x } device func g() int { return f(false) }", "", "argument 1"},
		{"device func f() int { gpu.sync() return 0 }", "", "cannot be used"},
		{"device func f() int { return 1 }", "gpu.launch1d(f, 1)", "kernel"},
	} {
		path := writeTempSource(t, "package main\nimport \"gpu\"\n"+tc.decl+"\nfunc main() int { "+tc.body+" return 0 }")
		if _, err := compileFile(path, compileOptions{fixture: backendTestCase{}}); err == nil || !strings.Contains(err.Error(), tc.reason) {
			t.Errorf("%s %s: expected %q, got %v", tc.decl, tc.body, tc.reason, err)
		}
	}
}

func TestNestedDeviceFunctionsCUDA(t *testing.T) {
	requireNVCCAndCUDA(t)
	path := writeTempSource(t, `package main
import "gpu"
kernel func transform(i int, data gpu.Buffer[float32]) {
  data[i] = positive(shift(data[i], 2.0))
}
device func positive(x float32) float32 {
  switch x < 0.0 {
    case true: return 0.0
    default: return root(x)
  }
}
device func root(x float32) float32 { return sqrt(x) }
device func shift(x float32, offset float32) float32 { return x + offset }
func main() int {
  let host []float32 = make([]float32, 2)
  host[0] = -3.0
  host[1] = 7.0
  let d gpu.Buffer[float32] = gpu.from(host)
  gpu.launch1d(transform, 2, d)
  gpu.sync()
  gpu.to(d, host)
  assert(host[0] == 0.0 && host[1] == 3.0, "bad nested device result")
  return 0
}`)
	var out bytes.Buffer
	if err := runBackendFixture(&out, path); err != nil {
		t.Fatal(err)
	}
}
