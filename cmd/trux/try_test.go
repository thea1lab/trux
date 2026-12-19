package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestTryPropagation(t *testing.T) {
	var out bytes.Buffer
	if err := runFile(&out, "../../examples/try.tx"); err != nil || out.String() != "finished 75\n75\nfinished -1\nnegative score\n" {
		t.Fatalf("%q %v", out.String(), err)
	}
	const source = `package main

import "strconv"

func parse(text string) (int, error)
  ensures result1 == nil || result0 == 0
{
  defer print("last")
  defer print("first")
  let x = try strconv.parseInt(text)
  print("parsed")
  return x, nil
}

func check() error
  ensures result != nil
{
  let _ = try parse("invalid")
  print("unreachable")
  return nil
}

func main() int
  ensures result == 0
{
  let err = check()
  assert(err != nil, "expected parse error")
  let x, ok = parse("42")
  assert(ok == nil && x == 42, "expected success")
  return 0
}
`
	out.Reset()
	if err := runFile(&out, writeTempSource(t, source)); err != nil || out.String() != "first\nlast\nparsed\nfirst\nlast\n" {
		t.Fatalf("%q %v", out.String(), err)
	}
}

func TestTryDiagnostics(t *testing.T) {
	src, err := os.ReadFile("../../examples/try.tx")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ old, new, want string }{
		{"(int, error)", "int", "try requires a function"},
		{"try validate(n)", "try n", "try requires a call"},
		{"let n int", "let n int, other", "try binds one"},
		{"try validate(n)", "try strconv.parseInt(text)", "cannot assign"},
		{"ensures result1 == nil || result0 == 0", "ensures result1 == nil", "cannot prove ensures"},
	} {
		path := writeTempSource(t, strings.Replace(string(src), tc.old, tc.new, 1))
		if _, err := compileFile(path, compileOptions{}); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: want %q, got %v", tc.new, tc.want, err)
		}
	}
}
