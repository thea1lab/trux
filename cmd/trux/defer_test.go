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

func TestDeferProvenLIFOEarlyReturnAndArgCapture(t *testing.T) {
	src := `package main

func record(mut log list[int], early bool) int
	requires len(log) == 0
	ensures result == 0
{
	let step = 1
	defer append(log, step)
	step = 2
	if early {
		return len(log)
	}
	defer append(log, step)
	step = 3
	return len(log)
}

func main() int ensures result == 0 {
	let full = list[int]{}
	let preLen = record(full, false)
	assert(preLen == 0, "return expression evaluated before deferred calls run")
	assert(len(full) == 2 && full[0] == 2 && full[1] == 1, "LIFO order with defer-time argument capture")

	let early = list[int]{}
	let preEarly = record(early, true)
	assert(preEarly == 0, "early return evaluated before deferred calls run")
	assert(len(early) == 1 && early[0] == 1, "unreached defer after early return does not run")

	return 0
}
`
	formatted, err := formatter.Format("defer_proven.tx", src)
	if err != nil {
		t.Fatalf("format failed: %v", err)
	}
	path := filepath.Join(t.TempDir(), "defer_proven.tx")
	if err := os.WriteFile(path, []byte(formatted), 0644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runFile(&out, path); err != nil {
		t.Fatalf("proven defer program failed: %v\n%s", err, out.String())
	}
}

func TestDeferLoopsErrorsAndResourceCleanup(t *testing.T) {
	tmpDir := t.TempDir()
	tmpFile := filepath.Join(tmpDir, "temp_defer.txt")

	src := `package main

import "errors"
import "io"

func withErrorCleanup(path string, fail bool, mut trace list[int]) (string, error) {
	let wErr = io.writeFile(path, "hello")
	if wErr != nil {
		return "", wErr
	}
	defer io.remove(path)
	defer append(trace, 1)
	if fail {
		defer append(trace, 2)
		return "", errors.new("boom")
	}
	defer append(trace, 3)
	let content, rErr = io.readFile(path)
	if rErr != nil {
		return "", rErr
	}
	return content, nil
}

func deferInLoop(mut out list[int]) int {
	for let i in 4 {
		let s = "iter"
		let _ = len(s)
		defer append(out, i)
	}
	return len(out)
}

func main() int {
	let p = ` + `"` + filepath.ToSlash(tmpFile) + `"` + `

	// Error return runs all registered defers in LIFO order and cleans up the temp file.
	let errTrace = list[int]{}
	let _, err1 = withErrorCleanup(p, true, errTrace)
	assert(err1 != nil, "expected error")
	assert(!io.exists(p), "deferred io.remove ran on error return")
	assert(len(errTrace) == 2 && errTrace[0] == 2 && errTrace[1] == 1, "LIFO order on error return")

	// Normal return copies out return value before deferred io.remove runs.
	let okTrace = list[int]{}
	let data, err2 = withErrorCleanup(p, false, okTrace)
	assert(err2 == nil && data == "hello", "return string copied before defer cleanup")
	assert(!io.exists(p), "deferred io.remove ran on normal return")
	assert(len(okTrace) == 2 && okTrace[0] == 3 && okTrace[1] == 1, "LIFO order on normal return")

	// Defers executed inside a loop capture each iteration's argument and run LIFO on function exit.
	let loopLog = list[int]{}
	let beforeReturn = deferInLoop(loopLog)
	assert(beforeReturn == 0, "loop defers run at function exit, not per iteration")
	assert(len(loopLog) == 4 && loopLog[0] == 3 && loopLog[1] == 2 && loopLog[2] == 1 && loopLog[3] == 0, "loop defers LIFO order")

	return 0
}
`
	formatted, err := formatter.Format("defer_cleanup.tx", src)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(tmpDir, "defer_cleanup.tx")
	if err := os.WriteFile(path, []byte(formatted), 0644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runBackendFixture(&out, path); err != nil {
		t.Fatalf("defer cleanup/loop/error program failed: %v\n%s", err, out.String())
	}
}

func TestDeferGPUFree(t *testing.T) {
	if _, err := exec.LookPath("nvcc"); err != nil {
		t.Skip("nvcc missing")
	}
	src := `package main

import "gpu"

kernel func addOne(i int, xs gpu.Buffer[int]) {
	xs[i] += 1
}

func runGPU(early bool) int {
	let xs = make([]int, 2)
	xs[0] = 5
	xs[1] = 8
	let buf = gpu.from(xs)
	defer gpu.free(buf)
	if early {
		return 1
	}
	gpu.launch1d(addOne, 2, buf)
	gpu.sync()
	gpu.to(buf, xs)
	assert(xs[0] == 6 && xs[1] == 9, "gpu defer free ran after copy-back")
	return 0
}

func main() int {
	assert(runGPU(true) == 1, "early return freed gpu buffer")
	assert(runGPU(false) == 0, "normal return freed gpu buffer")
	return 0
}
`
	formatted, err := formatter.Format("defer_gpu.tx", src)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "defer_gpu.tx")
	if err := os.WriteFile(path, []byte(formatted), 0644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runBackendFixture(&out, path); err != nil {
		t.Fatalf("defer gpu.free failed: %v\n%s", err, out.String())
	}
}

func TestDeferErrors(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "defer non-call rejected",
			src:  "package main\nfunc main() int ensures result == 0 {\n  let x = 1\n  defer x + 1\n  return 0\n}\n",
			want: "defer requires a function call",
		},
		{
			name: "defer in kernel rejected",
			src:  "package main\nimport \"gpu\"\nkernel func k(i int, xs gpu.Buffer[int]) {\n  defer gpu.sync()\n  xs[i] = i\n}\nfunc main() int ensures result == 0 {\n  return 0\n}\n",
			want: "defer is not supported in GPU kernels",
		},
		{
			name: "defer mutating borrowed param rejected",
			src:  "package main\nfunc bad(xs list[int]) int ensures result == 0 {\n  defer append(xs, 1)\n  return 0\n}\nfunc main() int ensures result == 0 {\n  return 0\n}\n",
			want: "cannot mutate parameter-owned collection",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "bad_defer.tx")
			src := tc.src
			if formatted, err := formatter.Format("bad_defer.tx", src); err == nil {
				src = formatted
			}
			if err := os.WriteFile(path, []byte(src), 0644); err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			err := runFile(&out, path)
			if err == nil {
				t.Fatalf("expected error containing %q, got success", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, err)
			}
		})
	}
}
