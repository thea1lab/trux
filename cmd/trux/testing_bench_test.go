package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/claudioscheer/trux/internal/formatter"
)

func TestTestingAssertionsAndBenchmarks(t *testing.T) {
	source := `package mathcheck

import "bytes"
import "errors"
import "sort"
import "testing"

type Color enum {
  Red
  Green
}

func testRichAssertions() {
  testing.assertEq(2 + 2, 4, "int eq")
  testing.assertNe(2 + 2, 5, "int ne")
  testing.assertEq("hello", "hello", "string eq")
  testing.assertNe("hello", "world", "string ne")
  testing.assertEq(Color.Red, Color.Red, "enum eq")
  testing.assertNe(Color.Red, Color.Green, "enum ne")
  testing.assertApprox(3.14159, 3.1416, 0.001, "pi approx")
  testing.assertTrue(10 > 3, "true check")
  testing.assertFalse(10 < 3, "false check")
  let okErr error = nil
  testing.assertNil(okErr, "nil error")
  let boom = errors.new("boom")
  testing.assertErr(boom, "non-nil error")
  testing.assertContains("hello world", "world", "contains")
}

func benchSortSmall() {
  let xs = list[int]{9, 3, 7, 1, 5, 2, 8, 4, 6, 0}
  sort.ints(xs)
  testing.assertEq(xs[0], 0, "sorted first")
}

func benchHexRoundtrip() {
  let b = bytes.fromString("trux benchmark payload")
  let h = bytes.hexEncode(b)
  testing.assertEq(len(h), 44, "hex len")
}
`
	dir := t.TempDir()
	path := filepath.Join(dir, "mathcheck.test.tx")
	formatted, err := formatter.Format(path, source)
	if err != nil {
		t.Fatalf("format failed: %v", err)
	}
	if err := os.WriteFile(path, []byte(formatted), 0o644); err != nil {
		t.Fatalf("write failed: %v", err)
	}

	// Default `trux test` runs tests only and succeeds even when bench* functions exist.
	var defaultOut bytes.Buffer
	if err := runTests(&defaultOut, path, testOptions{}); err != nil {
		t.Fatalf("default runTests failed: %v\noutput:\n%s", err, defaultOut.String())
	}
	if !strings.Contains(defaultOut.String(), "PASS ") || strings.Contains(defaultOut.String(), "BENCH ") {
		t.Fatalf("unexpected default test output:\n%s", defaultOut.String())
	}

	// `trux test --bench --bench-time 20` runs both tests and adaptive benchmarks.
	var benchOut bytes.Buffer
	if err := runTests(&benchOut, path, testOptions{Bench: true, BenchTimeMs: 20}); err != nil {
		t.Fatalf("bench runTests failed: %v\noutput:\n%s", err, benchOut.String())
	}
	outStr := benchOut.String()
	for _, want := range []string{"PASS ", "testRichAssertions", "BENCH ", "benchSortSmall", "benchHexRoundtrip", "iters", "ns/op", "ops/s"} {
		if !strings.Contains(outStr, want) {
			t.Fatalf("expected %q in bench output:\n%s", want, outStr)
		}
	}

	// `trux test --bench-only --bench-iters 50` runs fixed iterations without running tests.
	var benchOnlyOut bytes.Buffer
	if err := runTests(&benchOnlyOut, path, testOptions{Bench: true, BenchOnly: true, BenchIters: 50}); err != nil {
		t.Fatalf("bench-only runTests failed: %v\noutput:\n%s", err, benchOnlyOut.String())
	}
	boStr := benchOnlyOut.String()
	if strings.Contains(boStr, "PASS ") || !strings.Contains(boStr, "50 iters") || !strings.Contains(boStr, "2 benchmark(s) completed") {
		t.Fatalf("unexpected bench-only output:\n%s", boStr)
	}
}

func TestTestingAssertionFailureDiagnostics(t *testing.T) {
	cases := []struct {
		name      string
		body      string
		wantParts []string
	}{
		{
			name: "assertEq reports got and want",
			body: `  testing.assertEq(2 + 2, 5, "addition mismatch")`,
			wantParts: []string{"addition mismatch", "got:  4", "want: 5", "at "},
		},
		{
			name: "assertApprox reports diff and tol",
			body: `  testing.assertApprox(1.0, 2.0, 0.1, "too far")`,
			wantParts: []string{"too far", "got:  1", "want: 2", "diff=1"},
		},
		{
			name: "assertNil reports error message",
			body: `  testing.assertNil(errors.new("disk full"), "unexpected err")`,
			wantParts: []string{"unexpected err", "got error: disk full", "want: nil"},
		},
		{
			name: "assertContains reports text and needle",
			body: `  testing.assertContains("abcdef", "xyz", "missing token")`,
			wantParts: []string{"missing token", "text: abcdef", "missing substring: xyz"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			source := "package failcheck\n\nimport \"errors\"\nimport \"testing\"\n\nfunc testFail() {\n" + tc.body + "\n}\n"
			dir := t.TempDir()
			path := filepath.Join(dir, "failcheck.test.tx")
			formatted, err := formatter.Format(path, source)
			if err != nil {
				t.Fatalf("format failed: %v", err)
			}
			if err := os.WriteFile(path, []byte(formatted), 0o644); err != nil {
				t.Fatalf("write failed: %v", err)
			}
			var out bytes.Buffer
			err = runTests(&out, path, testOptions{})
			if err == nil {
				t.Fatalf("expected test failure, got nil\noutput:\n%s", out.String())
			}
			got := out.String()
			for _, want := range tc.wantParts {
				if !strings.Contains(got, want) {
					t.Fatalf("expected %q in failure output:\n%s", want, got)
				}
			}
		})
	}
}
