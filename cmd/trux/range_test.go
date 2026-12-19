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

func runRangeProgram(t *testing.T, src string) error {
	t.Helper()
	path := filepath.Join(t.TempDir(), "main.tx")
	if err := os.WriteFile(path, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	return runBackendFixture(&out, path)
}

func TestRangeAndCompound(t *testing.T) {
	src := `package main

type Point struct {
 x int
}

type Box struct {
 point Point
}

func grow(mut boxes list[Box]) int {
 for let i in 20 {
  append(boxes, Box{point: Point{x: i}})
 }
 return 4
}

func index(mut xs list[int]) int {
 xs[1] += 1
 return 0
}

func change(mut xs list[int]) int {
 xs[0] = 90
 append(xs, 30)
 return xs[1]
}

func main() int {
 let boxes = list[Box]{Box{point: Point{x: 3}}}
 boxes[0].point.x += grow(boxes)
 assert(boxes[0].point.x == 7, "list grows before store")
 let words = list[string]{"a"}
 for let i = 0; i < 3; i += 1 { words[0] += "b" }
 assert(words[0] == "abbb", "concatenation survives loop")
 let xs = list[int]{10, 0}
 xs[index(xs)] += change(xs)
 assert(xs[0] == 11 && xs[1] == 1, "read target once before RHS")
 let sum = 0
 for let i, x in xs {
  if i == 0 { xs[1] = 4 }
  append(xs, x)
  sum += x
 }
 assert(sum == 45 && len(xs) == 6, "initial length and live values")
 let m = map[string]int{"a": 1, "b": 2, "c": 3}
 let seen = ""
 for let k, v in m {
  seen += k
  sum += v
  delete(m, "b")
  m["c"] += 1
  m["d"] = 10
 }
 assert(seen == "ac" && sum == 50, "initial keys and live entries")
 for let key in m { m[key] += 1 }
 assert(m["d"] == 11, "map keys")
 let s = ""
 for let j, ch in "abc" {
  if j == 1 { continue }
  s += ch
 }
 assert(s == "ac", "string bytes")
 let n = 5
 for let i int in n {
  n = 0
  if i == 3 { break }
  sum += i
 }
 for let _ in -1 { sum = 0 }
 assert(sum == 53, "bound evaluated once")
 let a = [2]int{3, 4}
 for let x in a { sum += x }
 for let _, x in a[:] { sum += x }
 assert(sum == 67, "arrays and slices")
 let u uint32 = 3
 u <<= 2
 u >>= 1
 u |= 1
 u ^= 2
 u &= 7
 assert(u == 5, "bits")
 let p = Point{x: 3}
 p.x *= 4
 let ptr = &p.x
 *ptr /= 2
 p.x -= 1
 p.x %= 3
 assert(p.x == 2, "fields and pointers")
 return 0
}
`
	formatted, err := formatter.Format("main.tx", src)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(formatted, "xs[index(xs)] += change(xs)") || !strings.Contains(formatted, "for let i, x in xs {") {
		t.Fatal(formatted)
	}
	if err := runRangeProgram(t, formatted); err != nil {
		t.Fatal(err)
	}
}

func TestRangeAndCompoundGPU(t *testing.T) {
	if _, err := exec.LookPath("nvcc"); err != nil {
		t.Skip("nvcc missing")
	}
	if err := runRangeProgram(t, `package main
import "gpu"
kernel func bump(i int, xs gpu.Buffer[int]) {
 let sum = 0
 for let j in 4 {
  if j == 2 { continue }
  let v = j
  sum += v
 }
 xs[i] += sum
}
func main() int {
 let xs = make([]int, 2)
 xs[1] = 9
 let buf = gpu.from(xs)
 gpu.launch1d(bump, 2, buf)
 gpu.sync()
 gpu.to(buf, xs)
 gpu.free(buf)
 assert(xs[0] == 4 && xs[1] == 13, "GPU loop")
 return 0
}
`); err != nil {
		t.Fatal(err)
	}
}

func TestRangeAndCompoundErrors(t *testing.T) {
	for _, tc := range []struct{ name, body, want string }{
		{"arity", "for let i, x in 5 {}", "cannot range with 2 variables"},
		{"type", "for let x in false {}", "cannot range over type bool"},
		{"binding", "for let x string in 5 {}", "range variable"},
		{"duplicate", "for let x, x in \"abc\" {}", "duplicate local variable"},
		{"scope", "for let x in 1 {}\nprint(x)", "undefined variable"},
		{"discard", "_ += 2", "cannot use compound assignment"},
		{"mixed", "let n = 2\nn += 1.5", "matching numeric operands"},
		{"overflow", "let n uint8 = 255\nn += 1", "overflow in +"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := runRangeProgram(t, "package main\nfunc main() int {\n"+tc.body+"\nreturn 0\n}\n")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}
