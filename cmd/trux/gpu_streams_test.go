package main

import (
	"bytes"
	"os"
	"strconv"
	"strings"
	"testing"
)

func TestGPUStreams(t *testing.T) {
	const example = "../../examples/gpu_streams.tx"
	raw, err := os.ReadFile(example)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := compileFile(example, compileOptions{}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ old, new, reason string }{
		{`gpu.wait("end")`, `gpu.wait("missing")`, "previously recorded"},
		{`gpu.useStream("input")`, `gpu.useStream(host)`, "literal name"},
		{`gpu.record("start")`, `gpu.record("")`, "literal name"},
		{`"start", "end"`, `"end", "start"`, "recorded in order"},
		{`"start", "end"`, `"uploaded", "end"`, "same stream"},
		{`"start", "end"`, `"start", "absent"`, "recorded in order"},
	} {
		path := writeTempSource(t, strings.Replace(string(raw), tc.old, tc.new, 1))
		if _, err := compileFile(path, compileOptions{}); err == nil || !strings.Contains(err.Error(), tc.reason) {
			t.Errorf("change %q to %q: want %q got %v", tc.old, tc.new, tc.reason, err)
		}
	}
	t.Run("CUDA", func(t *testing.T) {
		requireNVCCAndCUDA(t)
		var out bytes.Buffer
		if err := runFile(&out, example); err != nil {
			t.Fatal(err)
		}
		n, err := strconv.ParseInt(strings.TrimPrefix(strings.TrimSpace(out.String()), "kernel time in microseconds "), 10, 64)
		if err != nil || n < 0 {
			t.Fatalf("invalid timing %q", out.String())
		}
	})
}
