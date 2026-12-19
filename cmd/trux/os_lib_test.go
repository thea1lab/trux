package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/claudioscheer/trux/internal/formatter"
)

func TestOSArgsEnvAndLookupProven(t *testing.T) {
	dir := t.TempDir()
	// Write a .env file in working directory to verify os.env/os.getenv/os.lookupEnv/io.env consistency.
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("TRUX_OS_TEST_KEY=from_dotenv\nTRUX_OS_EMPTY=\n"), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TRUX_OS_PROC_KEY", "from_proc")
	t.Setenv("TRUX_OS_TEST_KEY", "overridden_by_dotenv")

	src := `package main

import "fmt"
import "io"
import "os"

func main() int ensures result == 0 {
	let args = os.args()
	if len(args) < 3 {
		os.exit(2)
	}
	let v1 = os.getenv("TRUX_OS_TEST_KEY")
	let v2, ok2 = os.lookupEnv("TRUX_OS_PROC_KEY")
	let emptyVal, okEmpty = os.lookupEnv("TRUX_OS_EMPTY")
	let missingVal, okMissing = os.lookupEnv("TRUX_OS_DEFINITELY_UNSET_9812")
	let envOS = os.env()
	let envIO = io.env()
	let evOS, okOS = envOS["TRUX_OS_TEST_KEY"]
	let evIO, okIO = envIO["TRUX_OS_TEST_KEY"]
	fmt.printf("argc=%d a1=%s a2=%s k1=%s k2=%s/%t empty=%s/%t miss=%s/%t same=%t\n",
		len(args), args[1], args[2], v1, v2, ok2, emptyVal, okEmpty, missingVal, okMissing,
		okOS && okIO && evOS == evIO)
	return 0
}
`
	formatted, err := formatter.Format("os_test.tx", src)
	if err != nil {
		t.Fatalf("format failed: %v", err)
	}
	srcPath := filepath.Join(dir, "os_test.tx")
	if err := os.WriteFile(srcPath, []byte(formatted), 0644); err != nil {
		t.Fatal(err)
	}

	// Run from dir so .env is picked up.
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(origWD) }()

	var out bytes.Buffer
	err = runFileWithOptions(&out, srcPath, runOptions{Args: []string{"hello", "--mode=fast"}})
	if err != nil {
		t.Fatalf("runFileWithOptions failed: %v\n%s", err, out.String())
	}
	want := "argc=3 a1=hello a2=--mode=fast k1=from_dotenv k2=from_proc/true empty=/true miss=/false same=true\n"
	if out.String() != want {
		t.Fatalf("stdout = %q, want %q", out.String(), want)
	}

	// Test os.exit(2) when too few args are passed.
	out.Reset()
	err = runFileWithOptions(&out, srcPath, runOptions{Args: []string{"only_one"}})
	var exitErr *processExitError
	if !errors.As(err, &exitErr) || exitErr.code != 2 {
		t.Fatalf("expected processExitError code 2, got %v", err)
	}
}

func TestOSExitCodeCLIPropagationAndBuild(t *testing.T) {
	dir := t.TempDir()
	src := `package main

import "os"

func main() int ensures result == 0 {
	let args = os.args()
	if len(args) > 1 && args[1] == "exit42" {
		os.exit(42)
	}
	return 0
}
`
	formatted, err := formatter.Format("exit_test.tx", src)
	if err != nil {
		t.Fatal(err)
	}
	srcPath := filepath.Join(dir, "exit_test.tx")
	if err := os.WriteFile(srcPath, []byte(formatted), 0644); err != nil {
		t.Fatal(err)
	}
	binPath := filepath.Join(dir, "exit_bin")
	if err := buildFile(srcPath, binPath); err != nil {
		t.Fatalf("buildFile failed: %v", err)
	}

	// Normal exit 0
	if err := exec.Command(binPath).Run(); err != nil {
		t.Fatalf("expected exit 0, got %v", err)
	}
	// os.exit(42)
	err = exec.Command(binPath, "exit42").Run()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 42 {
		t.Fatalf("expected exit code 42, got %v", err)
	}

	// Statement-only compile error check for os.exit.
	badSrc := "package main\nimport \"os\"\nfunc main() int ensures result == 0 {\n  let x = os.exit(1)\n  return x\n}\n"
	badFmt, err := formatter.Format("bad_exit.tx", badSrc)
	if err != nil {
		t.Fatal(err)
	}
	badPath := filepath.Join(dir, "bad_exit.tx")
	if err := os.WriteFile(badPath, []byte(badFmt), 0644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runFile(&out, badPath); err == nil || !strings.Contains(err.Error(), "can only be used as a statement") {
		t.Fatalf("expected statement-only error, got %v", err)
	}
}
