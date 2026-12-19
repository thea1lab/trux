package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/claudioscheer/trux/internal/formatter"
)

func TestEnumsAndSwitchProven(t *testing.T) {
	src := `package main

type Color enum {
	Red
	Green
	Blue
}

const defaultColor = Color.Green

func code(c Color) int
	ensures result >= 1 && result <= 3
{
	switch c {
	case Color.Blue:
		return 3
	case Color.Red:
		return 1
	case Color.Green:
		return 2
	}
}

func primary(c Color) bool
	ensures result == (c == Color.Red || c == Color.Blue)
{
	switch c {
	case Color.Red, Color.Blue:
		return true
	case Color.Green:
		return false
	}
}

func classifyInt(x int) int
	requires x >= -1
	ensures !(x == -1 || x == 0) || result == 0
	ensures !(x == 1 || x == 2) || result == 1
	ensures !(x > 2) || result == 2
{
	switch x {
	case -1, 0:
		return 0
	case 1, 2:
		return 1
	default:
		return 2
	}
}

func label(name string) int
	ensures result >= 0 && result <= 2
{
	let out = 0
	switch name {
	case "red", "crimson":
		out = 1
	case "blue":
		out = 2
	}
	return out
}

func main() int ensures result == 0 {
	assert(defaultColor == Color.Green, "enum const")
	assert(code(Color.Red) == 1 && code(Color.Green) == 2 && code(Color.Blue) == 3, "exhaustive enum switch")
	assert(primary(Color.Red) && !primary(Color.Green) && primary(Color.Blue), "multi-value enum case")
	assert(classifyInt(-1) == 0 && classifyInt(2) == 1 && classifyInt(99) == 2, "int switch with default")
	assert(label("crimson") == 1 && label("blue") == 2 && label("other") == 0, "string switch without default")

	// Enum values in collections and maps.
	let palette = list[Color]{Color.Red, Color.Green, Color.Blue}
	assert(len(palette) == 3 && palette[2] == Color.Blue, "list of enums")

	let weights = map[Color]int{Color.Red: 10, Color.Green: 20}
	weights[Color.Blue] = 30
	assert(weights[Color.Red] == 10 && weights[Color.Blue] == 30, "enum map keys")

	// Printing enum prints its variant name.
	print(Color.Red, " ", Color.Blue)
	return 0
}
`
	formatted, err := formatter.Format("enum_switch.tx", src)
	if err != nil {
		t.Fatalf("format failed: %v", err)
	}
	if !strings.Contains(formatted, "  switch c {\n  case Color.Blue:\n    return 3\n") {
		t.Fatalf("unexpected switch formatting:\n%s", formatted)
	}
	path := filepath.Join(t.TempDir(), "enum_switch.tx")
	if err := os.WriteFile(path, []byte(formatted), 0644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runFile(&out, path); err != nil {
		t.Fatalf("proven enum/switch program failed: %v\n%s", err, out.String())
	}
	if got := out.String(); got != "Red Blue\n" {
		t.Fatalf("expected stdout %q, got %q", "Red Blue\n", got)
	}
}

func TestEnumsModulesScrutineeEvalOrderAndLoopControl(t *testing.T) {
	dir := t.TempDir()
	modSrc := `package status

pub type State enum {
	Idle
	Running
	Done
}

pub func isFinished(s State) bool
	ensures result == (s == State.Done)
{
	switch s {
	case State.Done:
		return true
	default:
		return false
	}
}
`
	mainSrc := `package main

import "status.tx"

type Box struct {
	state status.State
}

func bump(mut calls list[int]) int {
	append(calls, 1)
	return len(calls)
}

func main() int {
	let b = Box{state: status.State.Idle}
	assert(!status.isFinished(b.state), "zero value and imported enum")
	b.state = status.State.Done
	assert(status.isFinished(b.state), "imported enum switch")

	// Scrutinee evaluated once; case expressions evaluated top-to-bottom short-circuiting.
	let calls = list[int]{}
	let picked = 0
	switch bump(calls) {
	case bump(calls) - 1:
		picked = 1
	case bump(calls):
		picked = 2
	default:
		picked = 3
	}
	assert(picked == 1 && len(calls) == 2, "scrutinee once and short-circuit cases")

	// break and continue inside switch target enclosing for loop; default can appear anywhere.
	let total = 0
	for let i in 6 {
		switch i {
		default:
			total += i
		case 2:
			continue
		case 4:
			break
		}
	}
	// i=0 -> +0, i=1 -> +1, i=2 -> continue, i=3 -> +3, i=4 -> break
	assert(total == 4, "break and continue in switch inside loop")
	return 0
}
`
	modFmt, err := formatter.Format("status.tx", modSrc)
	if err != nil {
		t.Fatal(err)
	}
	mainFmt, err := formatter.Format("main.tx", mainSrc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "status.tx"), []byte(modFmt), 0644); err != nil {
		t.Fatal(err)
	}
	mainPath := filepath.Join(dir, "main.tx")
	if err := os.WriteFile(mainPath, []byte(mainFmt), 0644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runBackendFixture(&out, mainPath); err != nil {
		t.Fatalf("multi-module enum/switch test failed: %v\n%s", err, out.String())
	}
}

func TestEnumsAndSwitchGPU(t *testing.T) {
	if _, err := exec.LookPath("nvcc"); err != nil {
		t.Skip("nvcc missing")
	}
	src := `package main

import "gpu"

type Op enum {
	Add
	Sub
	Double
}

kernel func applyOp(i int, xs gpu.Buffer[int], op Op) {
	switch op {
	case Op.Add:
		xs[i] += 10
	case Op.Sub:
		xs[i] -= 1
	case Op.Double:
		xs[i] *= 2
	}
}

func main() int {
	let xs = make([]int, 3)
	xs[0] = 1
	xs[1] = 2
	xs[2] = 3
	let buf = gpu.from(xs)
	gpu.launch1d(applyOp, 3, buf, Op.Double)
	gpu.launch1d(applyOp, 3, buf, Op.Add)
	gpu.sync()
	gpu.to(buf, xs)
	gpu.free(buf)
	assert(xs[0] == 12 && xs[1] == 14 && xs[2] == 16, "GPU enum switch")
	return 0
}
`
	formatted, err := formatter.Format("gpu_enum.tx", src)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "gpu_enum.tx")
	if err := os.WriteFile(path, []byte(formatted), 0644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runBackendFixture(&out, path); err != nil {
		t.Fatalf("GPU enum switch failed: %v\n%s", err, out.String())
	}
}

func TestEnumsAndSwitchErrors(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "empty enum rejected",
			src:  "package main\ntype Empty enum {\n}\nfunc main() int ensures result == 0 {\n  return 0\n}\n",
			want: "at least one variant",
		},
		{
			name: "duplicate enum variant rejected",
			src:  "package main\ntype Dup enum {\n  A\n  A\n}\nfunc main() int ensures result == 0 {\n  return 0\n}\n",
			want: "duplicate variant",
		},
		{
			name: "unknown enum variant rejected",
			src:  "package main\ntype Color enum {\n  Red\n}\nfunc main() int ensures result == 0 {\n  let _ = Color.Blue\n  return 0\n}\n",
			want: "has no variant",
		},
		{
			name: "enum struct literal rejected",
			src:  "package main\ntype Color enum {\n  Red\n}\nfunc main() int ensures result == 0 {\n  let _ = Color{}\n  return 0\n}\n",
			want: "cannot construct enum",
		},
		{
			name: "non-exhaustive enum switch rejected",
			src:  "package main\ntype Color enum {\n  Red\n  Green\n  Blue\n}\nfunc f(c Color) int ensures result >= 0 {\n  switch c {\n  case Color.Red:\n    return 1\n  }\n  return 0\n}\nfunc main() int ensures result == 0 {\n  return 0\n}\n",
			want: "non-exhaustive switch on enum Color: missing Color.Green, Color.Blue",
		},
		{
			name: "duplicate enum case rejected",
			src:  "package main\ntype Color enum {\n  Red\n  Green\n}\nfunc f(c Color) int ensures result >= 0 {\n  switch c {\n  case Color.Red:\n    return 1\n  case Color.Red:\n    return 2\n  case Color.Green:\n    return 3\n  }\n}\nfunc main() int ensures result == 0 {\n  return 0\n}\n",
			want: "duplicate switch case Color.Red",
		},
		{
			name: "duplicate int case rejected",
			src:  "package main\nfunc main() int ensures result == 0 {\n  let x = 1\n  switch x {\n  case 1:\n    return 0\n  case 1:\n    return 0\n  }\n  return 0\n}\n",
			want: "duplicate switch case 1",
		},
		{
			name: "duplicate default rejected",
			src:  "package main\nfunc main() int ensures result == 0 {\n  let x = 1\n  switch x {\n  default:\n    return 0\n  default:\n    return 0\n  }\n}\n",
			want: "duplicate default",
		},
		{
			name: "switch on float rejected",
			src:  "package main\nfunc main() int ensures result == 0 {\n  let f = 1.5\n  switch f {\n  case 1.5:\n    return 0\n  }\n  return 0\n}\n",
			want: "switch value must be an enum, integer, bool, or string",
		},
		{
			name: "mismatched case type rejected",
			src:  "package main\ntype Color enum {\n  Red\n}\nfunc main() int ensures result == 0 {\n  let c = Color.Red\n  switch c {\n  case 0:\n    return 0\n  }\n  return 0\n}\n",
			want: "switch case has type int, want Color",
		},
		{
			name: "non-exhaustive int switch missing return rejected",
			src:  "package main\nfunc f(x int) int ensures result >= 0 {\n  switch x {\n  case 1:\n    return 1\n  }\n}\nfunc main() int ensures result == 0 {\n  return 0\n}\n",
			want: "must return on all paths",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			formatted, err := formatter.Format("bad.tx", tc.src)
			if err != nil {
				t.Fatalf("format failed: %v", err)
			}
			path := filepath.Join(t.TempDir(), "bad.tx")
			if err := os.WriteFile(path, []byte(formatted), 0644); err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			err = runFile(&out, path)
			if err == nil {
				t.Fatalf("expected error containing %q, got success", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, err)
			}
		})
	}
}
