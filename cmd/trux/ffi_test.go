package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNativeAdapter(t *testing.T) {
	const dir = "../../examples/projects/native_stats/"
	var out bytes.Buffer
	if err := runFile(&out, dir+"main.tx"); err != nil || out.String() != "index 1 value 12.5\n" {
		t.Fatalf("output %q, %v", out.String(), err)
	}
	raw, err := os.ReadFile(dir + "native.h")
	if err != nil {
		t.Fatal(err)
	}
	const src = `package main

import "ffi"

func main() int
  ensures result == 0
{
  let number float, err error = ffi.callFloat("native.h", "parse_decimal", "1.2x")
  if err != nil {
    print("bad input ", number)
  }
  let nonfinite float, other error = ffi.callFloat("native.h", "parse_decimal", "inf")
  if other != nil {
    print(other)
  }
  let empty []uint8 = make([]uint8, 0)
  let index int, missing error = ffi.callInt("native.h", "find_byte", empty, uint8(9))
  if missing == nil {
    print("empty ", index)
  }
  return 0
}
`
	path := writeTempSource(t, src)
	header := filepath.Join(filepath.Dir(path), "native.h")
	if _, err := compileFile(path, compileOptions{}); err == nil || !strings.Contains(err.Error(), "native adapter") {
		t.Fatalf("missing header: %v", err)
	}
	if err := os.WriteFile(header, raw, 0600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := runFile(&out, path); err != nil || out.String() != "bad input 0\nnonfinite native result\nempty -1\n" {
		t.Fatalf("output %q, %v", out.String(), err)
	}
	for _, tc := range []struct{ old, new, want string }{
		{"native.h", "../native.h", "literal local"},
		{"find_byte", "not(a_symbol", "C identifier"},
		{"empty, uint8(9)", "empty, err", "unsupported native argument"},
		{"ffi.callFloat(\"native.h\", \"parse_decimal\", \"1.2x\")", "ffi.callFloat(\"native.h\", \"parse_decimal\", \"1.2x\", 1)", "parse_decimal"},
	} {
		if err := os.WriteFile(path, []byte(strings.Replace(src, tc.old, tc.new, 1)), 0600); err != nil {
			t.Fatal(err)
		}
		if err := runFile(&out, path); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: expected %s, got %v", tc.new, tc.want, err)
		}
	}
}
