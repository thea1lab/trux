package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/claudioscheer/trux/internal/certificate"
	"github.com/claudioscheer/trux/internal/modules"
	"github.com/claudioscheer/trux/internal/verify"
	"github.com/spf13/cobra"
)

func TestVerifiedBuildGuardsOutput(t *testing.T) {
	dir := t.TempDir()
	output := writeTempFile(t, dir, "app", "previous")
	cc := writeTempFile(t, dir, "cc", "#!/bin/sh\necho invoked > \"$MARKER\"\nexit 1\n")
	if err := os.Chmod(cc, 0755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(dir, "marker")
	t.Setenv("MARKER", marker)
	t.Setenv("CC", cc)
	for _, tt := range []struct {
		name, src string
		native    bool
	}{
		{"format", "func main() int ensures result == 0 {return 0}", false},
		{"disproven", "func main() int ensures result == 1 {return 0}", false},
		{"unchecked helper", "func unused() int { return 1 }\nfunc main() int ensures result == 0 { return 0 }", false},
		{"unknown", "func main() int ensures result == 0 {for { } return 0}", false},
		{"conditional entry", "func main() int requires true ensures result == 0 {return 0}", false},
		{"compiler failure", "func main() int ensures result == 0 {return 0}", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := writeTempSource(t, "package main\n\n"+tt.src+"\n")
			if tt.name != "format" {
				if err := formatPath(path); err != nil {
					t.Fatal(err)
				}
			}
			before := readFile(t, path)
			if err := buildFileWithOptions(path, output, buildOptions{}); err == nil {
				t.Fatal("unexpected success")
			}
			if readFile(t, path) != before || readFile(t, output) != "previous" {
				t.Fatal("overwrote source or output")
			}
			if _, err := os.Stat(marker); (err == nil) != tt.native {
				t.Fatalf("unexpected compiler invocation status: %v", err)
			}
		})
	}
}

func TestVerifyImportedSnapshot(t *testing.T) {
	dir := t.TempDir()
	path := writeTempFile(t, dir, "main.tx", `package main

import "scores.tx"

func main() int
  ensures result == 0
{
  return scores.keep(0)
}
`)
	dep := writeTempFile(t, dir, "scores.tx", "package scores\n\npub func keep(x int) int ensures result == x { return x }\n")
	loaded, err := modules.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := formatPath(dep); err != nil {
		t.Fatal(err)
	}
	if err := checkFormatting(loaded); err == nil || !strings.Contains(err.Error(), "scores.tx:3") || !strings.Contains(err.Error(), "trux fmt") {
		t.Fatal(err)
	}
	loaded, err = modules.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	p, err := frontend(path, loaded, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := prove(p, true, &out); err != nil {
		t.Fatal(err, out.String())
	}
	var report verify.Report
	if err := json.Unmarshal(out.Bytes(), &report); err != nil || !report.Passed() || report.Checked != 2 {
		t.Fatal(err, report)
	}
}

func TestBackendChecksAndErasesContracts(t *testing.T) {
	for _, clause := range []string{"requires result == 0", "ensures 1", "ensures min(true, 2) == 0", "ensures main() == 0", "ensures missing"} {
		if _, err := compileFile(writeTempSource(t, "package main\nfunc main() int "+clause+" {return 0}"), compileOptions{fixture: backendTestCase{}}); err == nil {
			t.Fatalf("accepted %s", clause)
		}
	}
	compile := func(clause string) string {
		r, err := compileFile(writeTempSource(t, "package main\nfunc main() int "+clause+" {return 0}"), compileOptions{fixture: backendTestCase{}})
		if err != nil {
			t.Fatal(err)
		}
		return r.CSource
	}
	if compile("") != compile("ensures result == min(1, 2)") {
		t.Fatal("contract changed emitted C")
	}
}

func TestVerifiedNativeClamp(t *testing.T) {
	requireCC(t)
	src := readFile(t, "../../examples/projects/verified_scores/main.tx")
	src = src[:strings.Index(src, "func main()")] + `func main() int
  ensures result == 0
{
  assert(capScore(-9223372036854775808) == 0, "min")
  assert(capScore(-1) == 0, "negative")
  assert(capScore(0) == 0, "zero")
  assert(capScore(1) == 1, "one")
  assert(capScore(98) == 98, "98")
  assert(capScore(99) == 99, "99")
  assert(capScore(100) == 100, "100")
  assert(capScore(101) == 100, "101")
  assert(capScore(9223372036854775807) == 100, "max")
  return 100 - curve(98)
}
`
	path := writeTempSource(t, src)
	if err := formatPath(path); err != nil {
		t.Fatal(err)
	}
	// Exercise the debug C11 path on the same verified IR as the optimized build.
	debug, err := compileFile(path, compileOptions{})
	if err != nil {
		t.Fatal(err)
	}
	debug.Debug = true
	var out bytes.Buffer
	if err := runCompiledResult(&out, nil, debug); err != nil {
		t.Fatal(err, out.String())
	}
	output := filepath.Join(t.TempDir(), "app")
	if err := buildFileWithOptions(path, output, buildOptions{}); err != nil {
		t.Fatal(err)
	}
	if data, err := exec.Command(output).CombinedOutput(); err != nil {
		t.Fatal(err, string(data))
	}
}

func TestMandatoryVerification(t *testing.T) {
	path := writeTempSource(t, "package main\n\nfunc main() int { return 0 }\n")
	out := filepath.Join(t.TempDir(), "binary")
	old := buildOutput
	buildOutput = out
	t.Cleanup(func() { buildOutput = old })
	t.Setenv("CC", "compiler-must-not-run")
	verifyCmd, _, err := rootCmd.Find([]string{"verify"})
	if err != nil {
		t.Fatal(err)
	}
	for _, cmd := range []*cobra.Command{runCmd, buildCmd, emitCCmd, verifyCmd} {
		if err := cmd.RunE(cmd, []string{path}); err == nil || !strings.Contains(err.Error(), "verification failed") {
			t.Fatalf("%s: %v", cmd.Name(), err)
		}
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("unverified output")
	}
}

func TestNativeCertificate(t *testing.T) {
	requireCC(t)
	path := "../../examples/projects/verified_scores/main.tx"
	loaded, err := modules.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	p, err := frontend(path, loaded, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	proof, err := certificate.Generate(p, snapshot(loaded))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := compareNative(&out, p, proof); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "passed at both") || sampledRows(proof) == 0 || !strings.Contains(out.String(), "wide intervals were sampled") {
		t.Fatal(out.String())
	}
}

func TestMissingProofStopsDefaultOptions(t *testing.T) {
	path := writeTempSource(t, "package main\n\nfunc main() int {\n  return 0\n}\n")
	t.Setenv("CC", "must-not-run")
	if err := runFile(&bytes.Buffer{}, path); err == nil || !strings.Contains(err.Error(), "missing ensures") {
		t.Fatal(err)
	}
	if err := buildFile(path, filepath.Join(t.TempDir(), "app")); err == nil || !strings.Contains(err.Error(), "missing ensures") {
		t.Fatal(err)
	}
	test := writeTempTestFile(t, "package main\n\nfunc helper() int {\n  return 1\n}\n\nfunc testValue() {\n  assert(helper() == 1, \"one\")\n}\n")
	var out bytes.Buffer
	if err := runTests(&out, test, testOptions{}); err == nil || !strings.Contains(out.String(), "missing ensures") {
		t.Fatal(err, out.String())
	}
}

func TestNativeCertificateCoversSmallRows(t *testing.T) {
	requireCC(t)
	path := writeTempSource(t, `package main

func walk(x int, y int) int
  requires y >= 0 && y <= 3
  requires x >= 0 && x <= 2
  ensures result == 0
{
  if y > 0 { return walk(x, y - 1) }
  if x > 0 { return walk(x - 1, 3) }
  return 0
}
func loop(n int) int
  requires n >= 0 && n <= 3
  ensures result == 0
{
  let outer = n
  let inner = 3
  for outer > 0
    invariant outer >= 0
    invariant inner >= 0
    decreases outer
    decreases inner
  {
    if inner > 0 { inner -= 1 } else { outer -= 1 inner = 3 }
  }
  return outer
}
func choose(x int, delta int, positive bool) int
  requires delta >= -1 && delta <= 1
  requires x >= 0 && x <= 2
  ensures result >= -1 && result <= 3
{
  let a = make([]int, 2)
  let view = a[1:2]
  view[0] = x + delta
  if positive {
    view[0] = x - delta
  }
  print("check", len(view))
  return a[1]
}
func shift(x int, delta int) int
  requires delta >= -2 && delta <= 2
  requires x >= 0 && x <= 4
  ensures result == x + delta
{
  return x + delta
}
func identity(n int) int
  requires n >= 0 && n <= 10
  ensures result == n
{
  return n
}
func main() int
  ensures result == 0
{
  return 0
}
`)
	loaded, err := modules.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	p, err := frontend(path, loaded, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	proof, err := certificate.Generate(p, snapshot(loaded))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := compareNative(&out, p, proof); err != nil {
		t.Fatal(err)
	}
	// 12 recursive calls, 4 loops, 18 triples, 25 pairs, 11 identity inputs and main.
	if !strings.HasPrefix(out.String(), "71 native cases passed") || !strings.Contains(out.String(), "Every admitted input") {
		t.Fatal(out.String())
	}
}
