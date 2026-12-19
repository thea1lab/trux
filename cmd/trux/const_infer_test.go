package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/claudioscheer/trux/internal/formatter"
)

func TestConstantsAndLocalTypeInferenceHostModulesAndGPU(t *testing.T) {
	dir := t.TempDir()

	// 1. Formatter supports const, pub const, and inferred let declarations.
	fmtSrc := "package main\npub const maxCount = 64\nconst scale float32 = 0.5\nfunc main() int {\nconst local = maxCount + 1\nlet x = local\nlet m = map[string]int{\"a\": 1}\nlet v, ok = m[\"a\"]\nfor let i = 0; i < 3; i = i + 1 {\nprint(x, v, ok, i, scale)\n}\nreturn 0\n}\n"
	formatted, err := formatter.Format("test.tx", fmtSrc)
	if err != nil {
		t.Fatalf("format failed: %v", err)
	}
	for _, want := range []string{
		"pub const maxCount = 64",
		"const scale float32 = 0.5",
		"const local = maxCount + 1",
		"let x = local",
		"let v, ok = m[\"a\"]",
		"for let i = 0; i < 3; i = i + 1 {",
	} {
		if !strings.Contains(formatted, want) {
			t.Fatalf("formatted missing %q:\n%s", want, formatted)
		}
	}

	// 2. Host constants (out-of-order, expressions, shadowing) and local type inference.
	hostFile := filepath.Join(dir, "host_lang04.tx")
	hostSrc := `package main

type Pair struct {
	x int
	y float32
}

const doubled = base * 2
const base = 21
const greeting = "hi " + "trux"
const hasTrux = "trux" in greeting
const mask uint32 = uint32(1) << 8 | 255
const minI32 int32 = -2147483648
const byteMax uint8 = uint8(255.9)
const half32 float32 = 0.5
const quarter32 = half32 * 0.5
const piApprox = 3.141592653589793

func divMod(a int, b int) (int, int) {
	return a / b, a % b
}

func shadowCheck(base int) int {
	return base + 1
}

func main() int {
	// Top-level constants.
	assert(doubled == 42 && base == 21, "out-of-order top-level const")
	assert(greeting == "hi trux" && hasTrux, "string const concat and in")
	assert(mask == 511, "uint32 bitwise const")
	assert(minI32 == -2147483648, "int32 min const")
	assert(byteMax == 255, "uint8 float-to-uint8 const")
	assert(quarter32 == 0.25, "float32 inferred const")
	assert(piApprox > 3.14 && piApprox < 3.15, "float64 const")
	assert(shadowCheck(10) == 11, "param shadows top-level const")

	// Local constants and shadowing.
	const factor = 3
	const offset int32 = 10
	assert(factor * base == 63, "local const + top-level const")
	assert(offset + 5 == 15, "typed local const")
	if true {
		const factor = 100
		assert(factor == 100, "inner block const shadows outer const")
	}
	assert(factor == 3, "outer const restored after block")

	// Local type inference across scalars, conversions, collections, structs, pointers, and tuples.
	let n = 10
	let f = 2.5
	let f32 = float32(f)
	let u8 = uint8(42)
	let s = greeting + "!"
	let flag = n > 5
	let arr = [2]int{1, 2}
	let xs = list[int]{10, 20}
	append(xs, 30)
	let m = map[string]int{"k": 7}
	let val, ok = m["k"]
	let q, r = divMod(17, 5)
	let p = Pair{x: n, y: f32}
	let ptr = &p
	ptr.x = ptr.x + 1
	let heapPtr = new(Pair)
	heapPtr.y = quarter32

	let total = 0
	for let i = 0; i < len(xs); i = i + 1 {
		total = total + xs[i]
	}

	assert(p.x == 11 && p.y == 2.5 && heapPtr.y == 0.25, "inferred struct and pointer")
	assert(u8 == 42 && s == "hi trux!" && flag && arr[1] == 2, "inferred scalars and array")
	assert(val == 7 && ok && q == 3 && r == 2 && total == 60, "inferred multi-return and loop")

	print(doubled, " ", total, " ", q, " ", r)
	return 0
}
`
	if err := os.WriteFile(hostFile, []byte(hostSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	var hostOut bytes.Buffer
	if err := runBackendFixture(&hostOut, hostFile); err != nil {
		t.Fatalf("host LANG-04 run failed: %v", err)
	}
	if hostOut.String() != "42 60 3 2\n" {
		t.Fatalf("stdout = %q, want %q", hostOut.String(), "42 60 3 2\n")
	}

	// 3. Multi-file modules: pub const exported, sibling private const shared, private const rejected externally.
	modDir := filepath.Join(dir, "mods")
	if err := os.MkdirAll(filepath.Join(modDir, "cfg"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfgA := `package cfg

const secret = 7
pub const version = 2
pub const label = "v2"
`
	cfgB := `package cfg

pub func secretPlus(x int) int {
	return x + secret
}
`
	modMain := `package main

import "cfg/a.tx"

func main() int {
	const local = cfg.version + 10
	let total = cfg.secretPlus(local)
	assert(cfg.label == "v2", "imported pub string const")
	print(total)
	return 0
}
`
	if err := os.WriteFile(filepath.Join(modDir, "cfg", "a.tx"), []byte(cfgA), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(modDir, "cfg", "b.tx"), []byte(cfgB), 0o644); err != nil {
		t.Fatal(err)
	}
	modMainPath := filepath.Join(modDir, "main.tx")
	if err := os.WriteFile(modMainPath, []byte(modMain), 0o644); err != nil {
		t.Fatal(err)
	}
	var modOut bytes.Buffer
	if err := runBackendFixture(&modOut, modMainPath); err != nil {
		t.Fatalf("module const run failed: %v", err)
	}
	if modOut.String() != "19\n" {
		t.Fatalf("module stdout = %q, want %q", modOut.String(), "19\n")
	}

	// Private const rejected across packages.
	privMainPath := filepath.Join(modDir, "bad_priv.tx")
	if err := os.WriteFile(privMainPath, []byte("package main\nimport \"cfg/a.tx\"\nfunc main() int {\nprint(cfg.secret)\nreturn 0\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var privOut bytes.Buffer
	if err := runBackendFixture(&privOut, privMainPath); err == nil || !strings.Contains(err.Error(), "private constant") {
		t.Fatalf("private const err = %v, want private constant error", err)
	}

	// 4. Compile-time rejections for invalid constants and inference edge cases.
	for _, tc := range []struct {
		name    string
		src     string
		wantErr string
	}{
		{
			name:    "infer_nil",
			src:     "package main\nfunc main() int {\nlet x = nil\nreturn 0\n}\n",
			wantErr: "cannot infer type of nil",
		},
		{
			name:    "infer_gpu_alloc",
			src:     "package main\nimport \"gpu\"\nkernel func k(i int, b gpu.Buffer[int]) { b[i] = i }\nfunc main() int {\nlet b = gpu.alloc(4)\nreturn 0\n}\n",
			wantErr: "gpu.alloc requires an explicit gpu.Buffer type",
		},
		{
			name:    "infer_keeps_explicit_conversions",
			src:     "package main\nfunc main() int {\nlet a = 1\nlet b = 2.0\nlet c = a + b\nreturn 0\n}\n",
			wantErr: "requires matching numeric operands",
		},
		{
			name:    "assign_local_const",
			src:     "package main\nfunc main() int {\nconst x = 1\nx = 2\nreturn 0\n}\n",
			wantErr: "cannot assign to constant",
		},
		{
			name:    "assign_top_const",
			src:     "package main\nconst x = 1\nfunc main() int {\nx = 2\nreturn 0\n}\n",
			wantErr: "cannot assign to constant",
		},
		{
			name:    "address_of_const",
			src:     "package main\nfunc main() int {\nconst x = 1\nlet p = &x\nreturn 0\n}\n",
			wantErr: "cannot take address of constant",
		},
		{
			name:    "const_cycle",
			src:     "package main\nconst a = b + 1\nconst b = a + 1\nfunc main() int {\nreturn 0\n}\n",
			wantErr: "constant initialization cycle",
		},
		{
			name:    "const_non_const_var",
			src:     "package main\nfunc main() int {\nlet x = 1\nconst y = x + 1\nreturn 0\n}\n",
			wantErr: "not a compile-time constant",
		},
		{
			name:    "const_func_call",
			src:     "package main\nfunc f() int { return 1 }\nconst x = f()\nfunc main() int { return 0 }\n",
			wantErr: "compile-time constant expression",
		},
		{
			name:    "const_div_zero",
			src:     "package main\nconst x = 10 / 0\nfunc main() int { return 0 }\n",
			wantErr: "division by zero",
		},
		{
			name:    "const_overflow",
			src:     "package main\nconst x = 9223372036854775807 + 1\nfunc main() int { return 0 }\n",
			wantErr: "constant integer overflow",
		},
		{
			name:    "const_u8_underflow",
			src:     "package main\nconst x = uint8(0) - 1\nfunc main() int { return 0 }\n",
			wantErr: "constant integer underflow",
		},
		{
			name:    "const_shift_oob",
			src:     "package main\nconst x = uint32(1) << 32\nfunc main() int { return 0 }\n",
			wantErr: "constant shift count out of range",
		},
		{
			name:    "const_narrow_oob",
			src:     "package main\nconst x = int32(3000000000)\nfunc main() int { return 0 }\n",
			wantErr: "out of range",
		},
		{
			name:    "const_float_inf_to_int",
			src:     "package main\nconst x = int(1.0 / 0.0)\nfunc main() int { return 0 }\n",
			wantErr: "out of range",
		},
	} {
		t.Run("reject_"+tc.name, func(t *testing.T) {
			f := filepath.Join(dir, "reject_"+tc.name+".tx")
			if err := os.WriteFile(f, []byte(tc.src), 0o644); err != nil {
				t.Fatal(err)
			}
			var buf bytes.Buffer
			err := runBackendFixture(&buf, f)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err = %v, want substring %q", err, tc.wantErr)
			}
		})
	}

	// 5. GPU kernels with package constants, local constants, and inferred let (plus affine proof on const offset).
	if _, err := exec.LookPath("nvcc"); err != nil {
		t.Skip("nvcc not installed")
	}
	gpuFile := filepath.Join(dir, "gpu_lang04.tx")
	gpuSrc := `package main

import "gpu"

const offset = 2
const gain float32 = 2.5

kernel func shiftScale(i int, inBuf gpu.Buffer[float32], outBuf gpu.Buffer[float32]) {
	const bias float32 = 1.0
	let v = inBuf[i] * gain + bias
	outBuf[i + offset] = v
}

func main() int {
	let hIn = make([]float32, 4)
	hIn[0] = 1.0
	hIn[1] = 2.0
	hIn[2] = 3.0
	hIn[3] = 4.0
	let dIn = gpu.from(hIn)
	let dOut gpu.Buffer[float32] = gpu.alloc(6)
	gpu.launch1d(shiftScale, 4, dIn, dOut)
	gpu.sync()
	let hOut = make([]float32, 6)
	gpu.to(dOut, hOut)
	assert(hOut[2] == 3.5 && hOut[3] == 6.0 && hOut[4] == 8.5 && hOut[5] == 11.0, "GPU const + inferred let")
	gpu.free(dIn)
	gpu.free(dOut)
	print("gpu-lang04-ok")
	return 0
}
`
	if err := os.WriteFile(gpuFile, []byte(gpuSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	var gpuOut bytes.Buffer
	if err := runBackendFixture(&gpuOut, gpuFile); err != nil {
		t.Fatalf("GPU LANG-04 run failed: %v", err)
	}
	if gpuOut.String() != "gpu-lang04-ok\n" {
		t.Fatalf("stdout = %q, want %q", gpuOut.String(), "gpu-lang04-ok\n")
	}

	// Verify compile-time folded constant offset enables GPU affine independence proof.
	var explainOut bytes.Buffer
	if err := buildFileWithOptions(gpuFile, "", buildOptions{fixture: backendTestCase{},
		ExplainGPU: true,
		ExplainOut: &explainOut,
	}); err != nil {
		t.Fatalf("explain-gpu failed: %v", err)
	}
	if !strings.Contains(explainOut.String(), "buffer outBuf: stride=1 offset=2") || !strings.Contains(explainOut.String(), "fast path") {
		t.Fatalf("expected shiftScale fast path with stride=1 offset=2:\n%s", explainOut.String())
	}
}
