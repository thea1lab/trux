package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCallbackValues(t *testing.T) {
	var out bytes.Buffer
	if err := runFile(&out, "../../examples/callbacks.tx"); err != nil || out.String() != "3\n1\n" {
		t.Fatalf("%q %v", out.String(), err)
	}
	const source = `package main

import "actions.tx"

func echo(n int) int
  ensures result == n
{
  print(n)
  return n
}

func main() int
  ensures result == 0
{
  let op = actions.show
  defer echo(1)
  defer op(7)
  op = echo
  op(5)
  return 0
}
`
	const actions = `package actions

pub func show(n int) int
  requires n >= 0
  ensures result == n
{
  print("imported ", n)
  return n
}
`
	path := writeTempSource(t, source)
	if err := os.WriteFile(filepath.Join(filepath.Dir(path), "actions.tx"), []byte(actions), 0600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := runFile(&out, path); err != nil || out.String() != "5\nimported 7\n1\n" {
		t.Fatalf("%q %v", out.String(), err)
	}
}

func TestCallbackChecks(t *testing.T) {
	source, err := os.ReadFile("../../examples/callbacks.tx")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ old, new, want string }{
		{"rule func(int) bool", "rule func(int) int", "cannot assign"},
		{"accept(scores[i])", "accept()", "expects 1"},
		{"accept(scores[i])", "accept(true)", "expects int"},
		{"accept func(int) bool", "accept func(string) bool", "must be numeric"},
		{"= passing", "= main", "cannot use main"},
		{"  ensures result == (score >= 60)", "  requires score >= 0\n  ensures result == (score >= 60)", "cannot prove requires"},
	} {
		path := writeTempSource(t, strings.Replace(string(source), tc.old, tc.new, 1))
		if _, err := compileFile(path, compileOptions{}); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: want %q, got %v", tc.new, tc.want, err)
		}
	}
}
