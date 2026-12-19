package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReceiverMethods(t *testing.T) {
	var out bytes.Buffer
	if err := runFile(&out, "../../examples/methods.tx"); err != nil || out.String() != "375 cents\n" {
		t.Fatalf("%q %v", out.String(), err)
	}
	const src = `package main

import "values.tx"

type Local struct {
  id int
}

func (v Local) get() int
  ensures result == v.id
{
  return v.id
}

func main() int
  ensures result == 0
{
  let local Local = Local{id: 9}
  let other values.Box = values.Box{value: 12}
  print(local.get(), " ", other.get(), " ", (other).get())
  return 0
}
`
	const lib = `package values

pub type Box struct {
  value int
}

pub func (v Box) get() int
  ensures result == v.value
{
  return v.value
}
`
	path := writeTempSource(t, src)
	file := filepath.Join(filepath.Dir(path), "values.tx")
	if err := os.WriteFile(file, []byte(lib), 0600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := runFile(&out, path); err != nil || out.String() != "9 12 12\n" {
		t.Fatalf("%q %v", out.String(), err)
	}
	if err := os.WriteFile(file, []byte(strings.Replace(lib, "pub func", "func", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := compileFile(path, compileOptions{}); err == nil || !strings.Contains(err.Error(), "no visible method") {
		t.Fatalf("private method %v", err)
	}
}

func TestReceiverChecks(t *testing.T) {
	source, err := os.ReadFile("../../examples/methods.tx")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ old, new, want string }{
		{"(p Price)", "(p int)", "local struct"},
		{"(p Price)", "(p Unknown)", "requires a struct"},
		{"price.cost(3)", "price.cost(true)", "want int"},
		{"price.cost(3)", "price.cost(1001)", "cannot prove requires"},
	} {
		p := writeTempSource(t, strings.Replace(string(source), tc.old, tc.new, 1))
		if _, err := compileFile(p, compileOptions{}); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: want %s, got %v", tc.new, tc.want, err)
		}
	}
}
