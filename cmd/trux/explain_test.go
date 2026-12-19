package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildExplainMemoryAndGPUFlags(t *testing.T) {
	dir := t.TempDir()
	memFile := filepath.Join(dir, "mem.tx")
	memSrc := `package main

type State struct {
	total int
	saved []int
}

func makeSlice(n int) []int {
	let out []int = make([]int, n)
	out[0] = 7
	return out
}

func main() int {
	let s State = State{total: 0, saved: make([]int, 0)}
	for let i int = 0; i < 4; i = i + 1 {
		let tmp []int = make([]int, 64)
		tmp[0] = i
		s.total = s.total + tmp[0]
	}
	let kept []int = makeSlice(4)
	return s.total + kept[0]
}
`
	if err := os.WriteFile(memFile, []byte(memSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	var memOut bytes.Buffer
	if err := buildFileWithOptions(memFile, "", buildOptions{fixture: backendTestCase{},
		ExplainMemory: true,
		ExplainOut:    &memOut,
	}); err != nil {
		t.Fatalf("build --explain-memory failed: %v", err)
	}
	report := memOut.String()
	for _, want := range []string{
		"func makeSlice",
		"let out -> arena=result",
		"return[0] -> arena=result [direct]",
		"loop [rewind]",
	} {
		if !strings.Contains(report, want) {
			t.Fatalf("--explain-memory output missing %q:\n%s", want, report)
		}
	}

	gpuFile := filepath.Join(dir, "gpu.tx")
	gpuSrc := `package main

import "gpu"

kernel func addOffset(i int, dst gpu.Buffer[int], base int) {
	dst[i + base] = i
}

kernel func indirectWrite(i int, idx gpu.Buffer[int], dst gpu.Buffer[int]) {
	dst[idx[i]] = i
}

func main() int {
	let dst gpu.Buffer[int] = gpu.alloc(8)
	let idx gpu.Buffer[int] = gpu.alloc(8)
	gpu.launch1d(addOffset, 8, dst, 0)
	gpu.launch1d(indirectWrite, 8, idx, dst)
	gpu.sync()
	return 0
}
`
	if err := os.WriteFile(gpuFile, []byte(gpuSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	var gpuOut bytes.Buffer
	if err := buildFileWithOptions(gpuFile, "", buildOptions{fixture: backendTestCase{},
		ExplainGPU: true,
		ExplainOut: &gpuOut,
	}); err != nil {
		t.Fatalf("build --explain-gpu failed: %v", err)
	}
	gpuReport := gpuOut.String()
	for _, want := range []string{
		"kernel addOffset",
		"fast path",
		"buffer dst: stride=1 offset=base",
		"kernel indirectWrite",
		"tracked:",
		"launch addOffset in main",
		"launch indirectWrite in main",
	} {
		if !strings.Contains(gpuReport, want) {
			t.Fatalf("--explain-gpu output missing %q:\n%s", want, gpuReport)
		}
	}
}

func TestRunMemoryStatsReportsAllocationsPeakPoolAndCopies(t *testing.T) {
	dir := t.TempDir()
	srcFile := filepath.Join(dir, "stats.tx")
	src := `package main

type State struct {
	total int
}

func main() int {
	let s State = State{total: 0}
	for let i int = 0; i < 16; i = i + 1 {
		let tmp []int = make([]int, 16384)
		tmp[0] = i
		s.total = s.total + tmp[0]
	}
	print(s.total)
	return 0
}
`
	if err := os.WriteFile(srcFile, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if err := runFileWithOptions(&stdout, srcFile, runOptions{fixture: backendTestCase{},
		MemoryStats: true,
		ErrOut:      &stderr,
	}); err != nil {
		t.Fatalf("run --memory-stats failed: %v", err)
	}
	if stdout.String() != "120\n" {
		t.Fatalf("stdout = %q, want %q", stdout.String(), "120\n")
	}
	stats := stderr.String()
	for _, want := range []string{
		"trux memory stats:",
		"allocated_bytes: total=",
		"durable=0 ",
		"peak_bytes: total=131072",
		"chunk_mallocs=1 chunk_reuses=15 chunk_frees=1",
		"copies: durable=0 (0 bytes) frame=0 (0 bytes) result=0 (0 bytes)",
	} {
		if !strings.Contains(stats, want) {
			t.Fatalf("--memory-stats stderr missing %q:\n%s", want, stats)
		}
	}
}
