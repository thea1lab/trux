package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenericFunctions(t *testing.T) {
	const src = `package main

import "values.tx"

func main() int
  ensures result == 0
{
  print(values.take[int, string](7, "x"))
  print(values.take[string, int]("yes", 3))
  print(values.take[int, string](11, "y"))
  return 0
}
`
	const lib = `package values

pub func take[A, B](first A, other B) A
  ensures result == first
{
  let x A = first
  return x
}
`
	path := writeTempSource(t, src)
	if err := os.WriteFile(filepath.Join(filepath.Dir(path), "values.tx"), []byte(lib), 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runFile(&out, path); err != nil || out.String() != "7\nyes\n11\n" {
		t.Fatalf("output %q: %v", out.String(), err)
	}
	for _, tc := range []struct{ old, new, want string }{
		{"take[int, string]", "take[int]", "expects 2 type arguments"},
		{"take[int, string]", "take", "expects 2 type arguments"},
		{"take[int, string]", "take[bool, string]", "bool"},
	} {
		if err := os.WriteFile(path, []byte(strings.Replace(src, tc.old, tc.new, 1)), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := compileFile(path, compileOptions{}); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v", tc.new, err)
		}
	}
}

func TestGenericCollection(t *testing.T) {
	var out bytes.Buffer
	if err := runFile(&out, "../../examples/generic.tx"); err != nil || out.String() != "7 generic\n12 2.5\n" {
		t.Fatalf("output %q: %v", out.String(), err)
	}
}

func TestGenericChecksConcreteBody(t *testing.T) {
	raw, err := os.ReadFile("../../examples/generic.tx")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ old, new, reason string }{
		{"larger[int](3, 12)", "larger[bool](true, false)", "matching numeric operands"},
		{"identity[T](x T)", "identity[T, T](x T)", "duplicate type parameter"},
		{"return x\n", "return identity[[]T](x)\n", "recursion changes"},
	} {
		path := writeTempSource(t, strings.Replace(string(raw), tc.old, tc.new, 1))
		if _, err := compileFile(path, compileOptions{}); err == nil || !strings.Contains(err.Error(), tc.reason) {
			t.Errorf("change %s: want %s, got %v", tc.new, tc.reason, err)
		}
	}
}
