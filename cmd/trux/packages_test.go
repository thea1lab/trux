package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestPackageRebuild(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX compiler wrapper")
	}
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", dir)
	t.Setenv("HOME", dir)
	count := filepath.Join(dir, "compiles")
	t.Setenv("TRUX_COUNT", count)
	wrapper := writeTempFile(t, dir, "cc.sh", `#!/bin/sh
for arg; do
    if [ "$arg" = "-c" ]; then echo compile >> "$TRUX_COUNT"; fi
done
exec cc "$@"
`)
	if err := os.Chmod(wrapper, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CC", wrapper)
	for _, name := range []string{"policy", "limits"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	writeTempFile(t, dir, "trux.mod", "module app\n")
	entry := writeTempFile(t, dir, "main.tx", `package main

import "app/policy"

func main() int
  ensures result == 0
{
  print(policy.value())
  return 0
}
`)
	writeTempFile(t, dir, "policy/value.tx", `package policy

import "app/limits"

pub func value() int
  ensures result >= 0
{
  return limits.minimum()
}
`)
	const body = `package limits

pub func minimum() int
  ensures result >= 0
{
  return 60
}
`
	file := writeTempFile(t, dir, "limits/minimum.tx", body)
	write := func(src string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want string, n int) {
		t.Helper()
		output := filepath.Join(dir, "app")
		if err := buildFile(entry, output); err != nil {
			t.Fatal(err)
		}
		data, err := exec.Command(output).CombinedOutput()
		if err != nil || string(data) != want {
			t.Fatalf("%q %v", data, err)
		}
		calls, err := os.ReadFile(count)
		if err != nil || bytes.Count(calls, []byte("compile")) != n {
			t.Fatalf("expected %d compiles, got %q (%v)", n, calls, err)
		}
	}
	check("60\n", 3)
	check("60\n", 3)
	changed := strings.Replace(body, "return 60", "return 70", 1)
	write(changed)
	check("70\n", 4)
	write(strings.Replace(changed, "result >= 0", "result < 0", 1))
	if err := buildFile(entry, filepath.Join(dir, "app")); err == nil || !strings.Contains(err.Error(), "cannot prove ensures") {
		t.Fatalf("bad proof: %v", err)
	}
	write(changed + "\npub func extra() int\n  ensures result == 0\n{\n  return 0\n}\n")
	check("70\n", 7)
}

func TestPackageProcessState(t *testing.T) {
	t.Setenv("TRUX_SHARED_SETTING", "shared")
	dir := t.TempDir()
	entry := writeTempFile(t, dir, "main.tx", `package main

import "./settings"

func main() int
  ensures result == 0
{
  settings.show()
  return 0
}
`)
	writeTempFile(t, dir, "settings/show.tx", `package settings

import "os"

pub func show() int
  ensures result == 0
{
  let args = os.args()
  print(len(args), " ", os.getenv("TRUX_SHARED_SETTING"))
  return 0
}
`)
	var out bytes.Buffer
	if err := runFileWithOptions(&out, entry, runOptions{Args: []string{"arg"}}); err != nil || out.String() != "2 shared\n" {
		t.Fatalf("%q %v", out.String(), err)
	}
}

func TestPackageCacheRejectsCorruption(t *testing.T) {
	dir := t.TempDir()
	obj := writeTempFile(t, dir, "app.o", "object contents")
	cache := filepath.Join(dir, "cache")
	storePackage(cache, obj)
	copyPath := filepath.Join(dir, "copy.o")
	if !reusePackage(cache, copyPath) {
		t.Fatal("valid object was not reused")
	}
	data, err := os.ReadFile(cache)
	if err != nil {
		t.Fatal(err)
	}
	data[len(data)-1] ^= 1
	if err := os.WriteFile(cache, data, 0600); err != nil {
		t.Fatal(err)
	}
	if reusePackage(cache, copyPath) {
		t.Fatal("accepted damaged object")
	}
}
