package types

import (
	"strings"
	"testing"
)

func TestNestedOwnership(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		valid      bool
	}{
		{"independent", "append(b.p.mine, 1)", true},
		{"alias", "let other Box = b\n  append(other.p.borrowed, 1)", false},
		{"branch", "if flag { b.p.mine = xs }\n  append(b.p.mine, 1)", false},
		{"loop", "for flag { append(b.p.mine, 1)\n b.p.mine = xs }", false},
		{"sibling", "if flag { b.p.borrowed = xs }\n  append(b.p.mine, 1)", true},
		{"identity fields", "let other Box = identity(b)\n append(other.p.mine, 1)", true},
		{"direct call field", "append(identity(b).p.mine, 1)", true},
		{"field result", "append(mine(b), 1)", true},
		{"field borrowed result", "append(borrowed(b), 1)", false},
		{"independent tuple", "let other Box, ok bool = pair(b)\n append(other.p.mine, 1)", true},
		{"restored aggregate", "b.p.borrowed = clone(xs)\n let ptr *Box = &b\n append(ptr.p.mine, 1)", true},
		{"partial restore", "if flag { b.p.borrowed = clone(xs) }\n let ptr *Box = &b", false},
		{"reassigned alias", "let other Box = identity(b)\n other.p.mine = xs\n append(other.p.mine, 1)", false},
		{"return", "let other Box = identity(b)\n  append(other.p.borrowed, 1)", false},
		{"tuple", "let other Box, ok bool = pair(b)\n  append(other.p.borrowed, 1)", false},
		{"pointer to aggregate", "let p *Box = &b\n  append(p.p.borrowed, 1)", false},
		{"pointer to field", "let p *list[int] = &b.p.borrowed\n  append(*p, 1)", false},
		{"pointer before assignment", "let p *list[int] = &b.p.mine\n  b.p.mine = xs\n  append(*p, 1)", false},
		{"addressed sibling", "let p *list[int] = &b.p.mine\n b.p.borrowed = xs\n append(*p, 1)", true},
		{"alias across branch", "if flag { let p *list[int] = &b.p.mine }\n b.p.mine = xs", false},
		{"replace parent", "let p *list[int] = &b.p.mine\n b.p = Pair{mine: xs}", false},
		{"indirect store", "let p *list[int] = &b.p.mine\n  *p = xs", false},
		{"through two pointers", "let x Box = clone(b)\n  let p *Box = &x\n  let q *Box = p\n  p.p.mine = xs\n  append(q.p.mine, 1)", false},
		{"nested escape", "let x Box = clone(b)\n  x.p.mine = xs\n  let p *Pair = &x.p", false},
		{"cloned field", "b.p.borrowed = clone(xs)\n  append(b.p.borrowed, 1)", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := `package main
type Pair struct { borrowed list[int], mine list[int] }
type Box struct { p Pair }
func identity(b Box) Box { return b }
func pair(b Box) (Box, bool) { return b, true }
func change(xs list[int], flag bool) int {
  let b Box = Box{p: Pair{borrowed: xs, mine: list[int]{}}}
  ` + tc.body + `
  return 0
}
func mine(b Box) list[int] { return b.p.mine }
func borrowed(b Box) list[int] { return identity(b).p.borrowed }
func main() int { return 0 }`
			_, err := Check(mustParse(t, src))
			if tc.valid && err != nil || !tc.valid && (err == nil || !strings.Contains(err.Error(), "cannot")) {
				t.Fatalf("valid=%t, got %v", tc.valid, err)
			}
		})
	}
}

func TestCallResultOwnership(t *testing.T) {
	for _, tc := range []struct {
		body  string
		valid bool
	}{
		{"push(build())", true},
		{"push(choose(build(), build(), flag))", true},
		{"push(choose(build(), xs, flag))", false},
		{"push(identity(xs))", false},
		{"push(identity(build()))", true},
		{"let a list[int], b list[int] = pair(xs)\n push(b)", true},
		{"let a list[int], b list[int] = pair(xs)\n push(a)", false},
		{"let a list[int], b list[int] = forward(xs)\n push(b)", true},
		{"let a list[int], b list[int] = forward(xs)\n push(a)", false},
		{"let a list[int] = build()\n let b list[int] = build()\n a, b = pair(xs)\n push(a)", false},
		{"let a list[int] = build()\n for flag { push(a)\n a = identity(xs) }", false},
	} {
		t.Run(tc.body, func(t *testing.T) {
			src := `package main
func check(xs list[int], flag bool) int {
` + tc.body + `
  return 0
}
func push(mut xs list[int]) int { append(xs, 1) return len(xs) }
func build() list[int] { return list[int]{2} }
func identity(xs list[int]) list[int] { let ys list[int] = xs return ys }
func choose(a list[int], b list[int], flag bool) list[int] {
  if flag { return a }
  return b
}
func pair(xs list[int]) (list[int], list[int]) { return xs, clone(xs) }
func forward(xs list[int]) (list[int], list[int]) { return pair(xs) }
func main() int { return 0 }`
			_, err := Check(mustParse(t, src))
			if tc.valid && err != nil || !tc.valid && (err == nil || !strings.Contains(err.Error(), "cannot pass")) {
				t.Fatalf("valid=%t, got %v", tc.valid, err)
			}
		})
	}
}
