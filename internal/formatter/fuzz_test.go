package formatter

import (
	"testing"

	"github.com/claudioscheer/trux/internal/lexer"
	"github.com/claudioscheer/trux/internal/parser"
)

func FuzzRoundTrip(f *testing.F) {
	for _, src := range []string{
		"package main\nfunc f(x int) int requires x>=0 ensures result==max(x,0) {return x}",
		`package main
import "gpu"
kernel func scale(i int, buf gpu.Buffer[float]) { buf[i] = buf[i] * 2.0 }
func main() int {
  let a gpu.Buffer[float] = gpu.alloc(1)
  gpu.launch1d(scale, 1, a)
  gpu.free(a)
  return 0
}`,
		`package main
type Box struct { values list[int] }
func f(p *Box) int { append(p.values, 1) return p.values[0] }`,
		`package main
func f(xs []int) int {
  let sum int = 0
  for let i int = 0; i < len(xs); i = i + 1 { sum = sum + xs[i] }
  return sum
}`,
		"", "package main", "package main\nfunc main() int { return 0 }",
		"package main\nfunc f(xs []int) int {\n// test\nreturn xs[0] + 1\n}",
		"package main\nimport \"io\"\nfunc main() int {\nprint(\"//\")\nreturn 0\n}",
		"package main\nfunc main() int { print(\"\u200b\") return 0 }",
		"package main\nfunc main() int { print(\"\xff\") return 0 }",
	} {
		f.Add(src)
	}
	f.Fuzz(func(t *testing.T, src string) {
		if len(src) > 16384 {
			t.Skip()
		}
		if _, err := parser.ParseFile("f.tx", src); err != nil {
			return
		}
		first, err := Format("f.tx", src)
		if err != nil {
			t.Fatalf("valid source did not round trip: %v", err)
		}
		before, after := lexer.Lex(src), lexer.Lex(first)
		if len(before) != len(after) {
			t.Fatalf("token count changed from %d to %d", len(before), len(after))
		}
		for i, tok := range before {
			if tok.Type != after[i].Type || tok.Lexeme != after[i].Lexeme {
				t.Fatalf("token %d changed from %q to %q", i, tok.Lexeme, after[i].Lexeme)
			}
		}
		second, err := Format("f.tx", first)
		if err != nil || first != second {
			t.Fatalf("format not idempotent: %v\n%q\n%q", err, first, second)
		}
	})
}
