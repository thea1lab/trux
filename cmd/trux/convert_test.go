package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/claudioscheer/trux/internal/formatter"
	"github.com/claudioscheer/trux/internal/parser"
	semtypes "github.com/claudioscheer/trux/internal/types"
)

func TestNumericConversionsHostBehaviorAndBoundaries(t *testing.T) {
	dir := t.TempDir()

	// 1. Formatter keeps int(x) and float(x) compact without a space before '('.
	formatted, err := formatter.Format("main.tx", "package main\nfunc main() int {\nlet x float = float ( 3 )\nlet y int = int ( x )\nreturn y\n}\n")
	if err != nil {
		t.Fatalf("format failed: %v", err)
	}
	if !strings.Contains(formatted, "float(3)") || !strings.Contains(formatted, "int(x)") {
		t.Fatalf("unexpected formatting:\n%s", formatted)
	}

	// 2. Type errors on non-numeric conversions and parser arity errors.
	badTypeCases := []string{
		`package main
func main() int { return int("42") }`,
		`package main
func main() int { return int(true) }`,
		`package main
func main() int {
	let x float = float("1.5")
	return int(x)
}`,
		`package main
func main() int {
	let x float = 1
	return int(x)
}`,
	}
	for _, src := range badTypeCases {
		prog, err := parser.Parse(src)
		if err != nil {
			t.Fatalf("unexpected parse error for %s: %v", src, err)
		}
		if _, err := semtypes.Check(prog); err == nil {
			t.Fatalf("expected type error for:\n%s", src)
		}
	}
	for _, src := range []string{
		`package main
func main() int { return int() }`,
		`package main
func main() int { return int(1, 2) }`,
	} {
		if _, err := parser.Parse(src); err == nil {
			t.Fatalf("expected parse error for:\n%s", src)
		}
	}

	// 3. Valid host conversions: rounding, truncation toward zero, exact boundaries, identity.
	okFile := filepath.Join(dir, "ok.tx")
	okSrc := `package main

func main() int {
	assert(float(0) == 0.0, "int 0 to float")
	assert(float(-42) == -42.0, "negative int to float")
	assert(float(9007199254740993) == 9007199254740992.0, "2^53+1 rounds to even")
	assert(float(9007199254740995) == 9007199254740996.0, "2^53+3 rounds to even")

	assert(int(3.9) == 3, "positive truncation toward zero")
	assert(int(-3.9) == -3, "negative truncation toward zero")
	assert(int(0.9) == 0 && int(-0.9) == 0, "sub-unit truncation toward zero")
	assert(int(-0.0) == 0, "negative zero to int")

	// Exact IEEE 754 boundaries for signed 64-bit int.
	let minBound float = float(-9223372036854775808)
	assert(int(minBound) == -9223372036854775808, "INT64_MIN round-trips exactly")
	let maxRepresentable float = 9223372036854774784.0
	assert(int(maxRepresentable) == 9223372036854774784, "2^63-1024 converts cleanly")

	// Identity conversions.
	assert(int(7) == 7 && float(2.5) == 2.5, "identity conversions")
	print("ok")
	return 0
}
`
	if err := os.WriteFile(okFile, []byte(okSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runFile(&out, okFile); err != nil {
		t.Fatalf("host conversion test failed: %v", err)
	}
	if out.String() != "ok\n" {
		t.Fatalf("stdout = %q, want %q", out.String(), "ok\n")
	}

	// 4. Runtime range and NaN errors on CPU.
	failCases := []struct {
		name    string
		expr    string
		wantErr string
	}{
		{name: "nan", expr: "0.0 / 0.0", wantErr: "float-to-int conversion of NaN"},
		{name: "pos_inf", expr: "1.0 / 0.0", wantErr: "float-to-int conversion out of range"},
		{name: "neg_inf", expr: "-1.0 / 0.0", wantErr: "float-to-int conversion out of range"},
		{name: "pow2_63", expr: "float(9223372036854775807)", wantErr: "float-to-int conversion out of range"},
		{name: "below_min", expr: "float(-9223372036854775808) - 2048.0", wantErr: "float-to-int conversion out of range"},
	}
	for _, tc := range failCases {
		t.Run(tc.name, func(t *testing.T) {
			f := filepath.Join(dir, tc.name+".tx")
			src := "package main\nfunc main() int {\n\tlet x float = " + tc.expr + "\n\tprint(int(x))\n\treturn 0\n}\n"
			if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			var buf bytes.Buffer
			err := runFile(&buf, f)
			if err == nil {
				t.Fatalf("expected runtime error for %s, got stdout %q", tc.name, buf.String())
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %q, want substring %q", err.Error(), tc.wantErr)
			}
		})
	}
}

func TestNumericConversionsGPUHostParityAndTraps(t *testing.T) {
	if _, err := exec.LookPath("nvcc"); err != nil {
		t.Skip("nvcc not installed")
	}
	dir := t.TempDir()

	okFile := filepath.Join(dir, "gpu_convert_ok.tx")
	okSrc := `package main

import "gpu"

kernel func convertKernel(i int, inF gpu.Buffer[float], outI gpu.Buffer[int], outF gpu.Buffer[float]) {
	let truncated int = int(inF[i])
	outI[i] = truncated
	outF[i] = float(truncated) + float(i)
}

func main() int {
	let hostF []float = make([]float, 6)
	hostF[0] = 3.9
	hostF[1] = -3.9
	hostF[2] = -0.9
	hostF[3] = -0.0
	hostF[4] = float(-9223372036854775808)
	hostF[5] = 9223372036854774784.0

	let dF gpu.Buffer[float] = gpu.from(hostF)
	let dOutI gpu.Buffer[int] = gpu.alloc(6)
	let dOutF gpu.Buffer[float] = gpu.alloc(6)
	gpu.launch1d(convertKernel, 6, dF, dOutI, dOutF)
	gpu.sync()

	let outI []int = make([]int, 6)
	let outF []float = make([]float, 6)
	gpu.to(dOutI, outI)
	gpu.to(dOutF, outF)

	assert(outI[0] == 3 && outI[1] == -3 && outI[2] == 0 && outI[3] == 0, "GPU truncation matches CPU")
	assert(outI[4] == -9223372036854775808, "GPU INT64_MIN boundary")
	assert(outI[5] == 9223372036854774784, "GPU 2^63-1024 boundary")
	assert(outF[0] == 3.0 && outF[1] == -2.0 && outF[2] == 2.0, "GPU int-to-float matches CPU")
	print("gpu-ok")
	return 0
}
`
	if err := os.WriteFile(okFile, []byte(okSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runFile(&out, okFile); err != nil {
		t.Fatalf("GPU conversion test failed: %v", err)
	}
	if out.String() != "gpu-ok\n" {
		t.Fatalf("stdout = %q, want %q", out.String(), "gpu-ok\n")
	}

	// Out-of-range and NaN conversions trap in GPU kernels instead of silent UB.
	for _, tc := range []struct {
		name string
		val  string
	}{
		{name: "gpu_nan", val: "0.0 / 0.0"},
		{name: "gpu_overflow", val: "9223372036854775808.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := filepath.Join(dir, tc.name+".tx")
			src := `package main

import "gpu"

kernel func trapKernel(i int, inF gpu.Buffer[float], outI gpu.Buffer[int]) {
	outI[i] = int(inF[i])
}

func main() int {
	let hostF []float = make([]float, 1)
	hostF[0] = ` + tc.val + `
	let dF gpu.Buffer[float] = gpu.from(hostF)
	let dOut gpu.Buffer[int] = gpu.alloc(1)
	gpu.launch1d(trapKernel, 1, dF, dOut)
	gpu.sync()
	return 0
}
`
			if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			var buf bytes.Buffer
			if err := runFile(&buf, f); err == nil {
				t.Fatalf("expected GPU trap for %s", tc.name)
			}
		})
	}
}

func TestInt32AndFloat32HostAndGPU(t *testing.T) {
	dir := t.TempDir()

	// 1. Compile-time rejections: out-of-range int32 literal, implicit cross-width ops, int literal to float32.
	for _, src := range []string{
		`package main
func main() int {
	let x int32 = 2147483648
	return int(x)
}`,
		`package main
func main() int {
	let a int32 = 1
	let b int = 2
	let _ int = a + b
	return 0
}`,
		`package main
func main() int {
	let a float32 = 1.0
	let b float = 2.0
	let _ float = a + b
	return 0
}`,
		`package main
func main() int {
	let a float32 = 1
	return int(a)
}`,
	} {
		prog, err := parser.Parse(src)
		if err != nil {
			t.Fatalf("unexpected parse error for:\n%s\nerr: %v", src, err)
		}
		if _, err := semtypes.Check(prog); err == nil {
			t.Fatalf("expected type error for:\n%s", src)
		}
	}

	// 2. Host int32 and float32 arithmetic, literals, collections, maps, precision, and conversions.
	hostFile := filepath.Join(dir, "host_32.tx")
	hostSrc := `package main

func add32(a int32, b int32) int32 {
	return a + b
}

func scale32(x float32, k float32) float32 {
	return x * k + 0.5
}

func main() int {
	let min32 int32 = -2147483648
	let max32 int32 = 2147483647
	assert(int(min32) == -2147483648 && int(max32) == 2147483647, "int32 min/max literals")
	assert(add32(10, 20) == 30 && add32(10, -3) == 7, "int32 arithmetic and literal coercion")
	let sev int32 = 17
	let rem int32 = sev % 5
	assert(rem == 2, "int32 remainder")

	// float32 has 24-bit significand: 2^24 + 1 rounds back to 2^24 in float32, not in float (float64).
	let big32 float32 = 16777216.0
	let big64 float = 16777216.0
	assert(big32 + 1.0 == big32, "float32 24-bit precision")
	assert(big64 + 1.0 == 16777217.0, "float64 53-bit precision preserved")
	assert(scale32(2.0, 3.0) == 6.5, "float32 arithmetic")

	// Collections and maps with int32 / float32.
	let arr [3]float32 = [3]float32{1.0, 2.5, -3.5}
	let sl []int32 = make([]int32, 2)
	sl[0] = 100
	sl[1] = -200
	let xs list[float32] = list[float32]{0.25}
	append(xs, 0.75)
	let m map[int32]float32 = map[int32]float32{1: 4.5, 2: -1.5}
	assert(arr[1] == 2.5 && sl[0] + sl[1] == -100, "int32/float32 array and slice")
	assert(xs[0] + xs[1] == 1.0 && m[1] + m[2] == 3.0, "int32/float32 list and map")

	// Narrowing and widening conversions at exact boundaries.
	assert(int32(2147483647) == max32 && int32(-2147483648) == min32, "int -> int32 boundaries")
	assert(int32(2147483647.9) == max32 && int32(-2147483648.9) == min32, "float -> int32 truncation boundaries")
	let f32Min float32 = -2147483648.0
	let f32MaxSafe float32 = 2147483520.0
	assert(int32(f32Min) == min32 && int32(f32MaxSafe) == 2147483520, "float32 -> int32 boundaries")
	let f32Min64 float32 = -9223372036854775808.0
	assert(int(f32Min64) == -9223372036854775808, "float32 -> int INT64_MIN boundary")
	assert(float(f32Min) == -2147483648.0, "float32 -> float exact widening")

	print(add32(2, 3), " ", scale32(1.0, 2.0))
	return 0
}
`
	if err := os.WriteFile(hostFile, []byte(hostSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runFile(&out, hostFile); err != nil {
		t.Fatalf("host int32/float32 test failed: %v", err)
	}
	if out.String() != "5 2.5\n" {
		t.Fatalf("stdout = %q, want %q", out.String(), "5 2.5\n")
	}

	// 3. Host runtime checks for int32 overflow and narrowing conversion range errors.
	for _, tc := range []struct {
		name    string
		body    string
		wantErr string
	}{
		{name: "i32_add_overflow", body: "let a int32 = 2147483647\nprint(a + 1)", wantErr: "integer overflow in +"},
		{name: "i32_neg_min_overflow", body: "let a int32 = -2147483648\nprint(-a)", wantErr: "integer overflow in -"},
		{name: "int_to_i32_oob", body: "let x int = 2147483648\nprint(int32(x))", wantErr: "int-to-int32 conversion out of range"},
		{name: "f64_to_i32_oob", body: "let x float = 2147483648.0\nprint(int32(x))", wantErr: "float-to-int32 conversion out of range"},
		{name: "f32_to_i32_oob", body: "let x float32 = 2147483648.0\nprint(int32(x))", wantErr: "float32-to-int32 conversion out of range"},
		{name: "f32_to_i64_oob", body: "let x float32 = 9223372036854775808.0\nprint(int(x))", wantErr: "float32-to-int conversion out of range"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := filepath.Join(dir, tc.name+".tx")
			src := "package main\nfunc main() int {\n" + tc.body + "\nreturn 0\n}\n"
			if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			var buf bytes.Buffer
			err := runFile(&buf, f)
			if err == nil {
				t.Fatalf("expected runtime error for %s", tc.name)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %q, want substring %q", err.Error(), tc.wantErr)
			}
		})
	}

	// 4. GPU int32 and float32 buffer transfers, kernels, math, precision, and overflow trap.
	if _, err := exec.LookPath("nvcc"); err != nil {
		t.Skip("nvcc not installed")
	}
	gpuFile := filepath.Join(dir, "gpu_32.tx")
	gpuSrc := `package main

import "gpu"

kernel func f32Kernel(i int, inF gpu.Buffer[float32], outF gpu.Buffer[float32], bias float32) {
	let v float32 = inF[i]
	if v > 0.0 {
		outF[i] = sqrt(v) + bias
	} else {
		outF[i] = exp(float32(0.0)) - 1.0
	}
}

kernel func i32Kernel(i int, inI gpu.Buffer[int32], outI gpu.Buffer[int32], delta int32) {
	outI[i] = inI[i] + delta + int32(i)
}

func main() int {
	let hostF []float32 = make([]float32, 4)
	hostF[0] = 4.0
	hostF[1] = 9.0
	hostF[2] = -2.0
	hostF[3] = 16.0
	let dInF gpu.Buffer[float32] = gpu.from(hostF)
	let dOutF gpu.Buffer[float32] = gpu.alloc(4)
	gpu.launch1d(f32Kernel, 4, dInF, dOutF, 0.5)
	gpu.sync()
	let outF []float32 = make([]float32, 4)
	gpu.to(dOutF, outF)
	assert(outF[0] == 2.5 && outF[1] == 3.5 && outF[2] == 0.0 && outF[3] == 4.5, "GPU float32 kernel results")

	let hostI []int32 = make([]int32, 4)
	hostI[0] = 10
	hostI[1] = 20
	hostI[2] = 30
	hostI[3] = -5
	let dInI gpu.Buffer[int32] = gpu.from(hostI)
	let dOutI gpu.Buffer[int32] = gpu.alloc(4)
	gpu.launch1d(i32Kernel, 4, dInI, dOutI, 100)
	gpu.sync()
	let outI []int32 = make([]int32, 4)
	gpu.to(dOutI, outI)
	assert(outI[0] == 110 && outI[1] == 121 && outI[2] == 132 && outI[3] == 98, "GPU int32 kernel results")
	gpu.free(dInF)
	gpu.free(dOutF)
	gpu.free(dInI)
	gpu.free(dOutI)
	print("gpu32-ok")
	return 0
}
`
	if err := os.WriteFile(gpuFile, []byte(gpuSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	var gpuOut bytes.Buffer
	if err := runFile(&gpuOut, gpuFile); err != nil {
		t.Fatalf("GPU int32/float32 test failed: %v", err)
	}
	if gpuOut.String() != "gpu32-ok\n" {
		t.Fatalf("stdout = %q, want %q", gpuOut.String(), "gpu32-ok\n")
	}

	// GPU int32 overflow traps cleanly.
	trapFile := filepath.Join(dir, "gpu_i32_trap.tx")
	trapSrc := `package main

import "gpu"

kernel func overflowI32(i int, buf gpu.Buffer[int32]) {
	buf[i] = buf[i] + 1
}

func main() int {
	let h []int32 = make([]int32, 1)
	h[0] = 2147483647
	let d gpu.Buffer[int32] = gpu.from(h)
	gpu.launch1d(overflowI32, 1, d)
	gpu.sync()
	return 0
}
`
	if err := os.WriteFile(trapFile, []byte(trapSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	var trapBuf bytes.Buffer
	if err := runFile(&trapBuf, trapFile); err == nil {
		t.Fatalf("expected GPU trap on int32 overflow")
	}
}
