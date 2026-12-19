package main

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestTiledMatmul(t *testing.T) {
	src, err := os.ReadFile("../../examples/gpu_tiled.tx")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{1, 16, 17, 35} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			path := writeTempSource(t, strings.Replace(string(src), "n int = 35", fmt.Sprintf("n int = %d", n), 1))
			code, err := compileFile(path, compileOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if strings.Count(code.CSource, "__syncthreads();") != 2 || strings.Count(code.CSource, "__shared__ int64_t") != 2 || strings.Contains(code.CSource, " < trux_dim_y") {
				t.Fatal("expected two unmasked barriers and two shared arrays")
			}
			requireNVCCAndCUDA(t)
			var out bytes.Buffer
			if err := runFile(&out, path); err != nil || out.String() != fmt.Sprintf("checked %d cells\n", n*n) {
				t.Fatalf("stdout %q, error %v", out.String(), err)
			}
		})
	}
}

func TestTiledMatmulRejectsUnsafeProtocols(t *testing.T) {
	src, err := os.ReadFile("../../examples/gpu_tiled.tx")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ old, new, reason string }{
		{"gpu.barrier()", "if row < n { gpu.barrier() }", "uniform control flow"},
		{"(n + 15) / 16", "row", "uniform control flow"},
		{"gpu.barrier()", "continue", "cannot bypass"},
		{"[256]int", "[7000]int", "48 KiB"},
		{"[256]int", "[]int", "fixed-size numeric array"},
		{"    gpu.barrier()\n", "", "does not implement"},
		{"    gpu.barrier()\n  }", "  }", "does not implement"},
		{"    right[lane] = 0\n", "", "does not implement"},
		{"left[y * 16 + k]", "left[k * 16 + y]", "does not implement"},
		{"row < n && ac < n", "row < n && ac <= n", "does not implement"},
		{"if row < n && col < n", "if row < n", "does not implement"},
	} {
		path := writeTempSource(t, strings.Replace(string(src), tc.old, tc.new, 1))
		if _, err := compileFile(path, compileOptions{}); err == nil || !strings.Contains(err.Error(), tc.reason) {
			t.Errorf("change %q to %q: want %q, got %v", tc.old, tc.new, tc.reason, err)
		}
	}
}
