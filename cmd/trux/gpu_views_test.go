package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestGPUViews(t *testing.T) {
	const example = "../../examples/gpu_views.tx"
	raw, err := os.ReadFile(example)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := compileFile(example, compileOptions{}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ old, new, reason string }{
		{"middle, 4, 6", "middle, 3, 5", "separate initialized"},
		{"middle, 4, 6", "middle, 4, 7", "view bounds"},
		{"middle, 4, 6", "middle, 5, 4", "view bounds"},
		{"middle, 4, 6", "middle, 4, true", "bounds must be int"},
		{"host[1:4]", "host[1:6]", "enough space"},
		{"host[5:7]", "host[5:8]", "writable slice"},
		{"gpu.free(data)", "gpu.free(keys)", "cannot release a view"},
		{"gpu.free(data)", "gpu.free(data)\n  gpu.to(keys, host[0:4])", "unavailable grid"},
		{"gpu.sum(data) == 146", "gpu.sum(data) == 141", "assert"},
	} {
		path := writeTempSource(t, strings.Replace(string(raw), tc.old, tc.new, 1))
		if _, err := compileFile(path, compileOptions{}); err == nil || !strings.Contains(err.Error(), tc.reason) {
			t.Errorf("change %q to %q: want %q got %v", tc.old, tc.new, tc.reason, err)
		}
	}
	t.Run("CUDA", func(t *testing.T) {
		requireNVCCAndCUDA(t)
		var out bytes.Buffer
		if err := runFile(&out, example); err != nil || out.String() != "bins 3 1\n" {
			t.Fatalf("out=%q err=%v", out.String(), err)
		}
	})
}
