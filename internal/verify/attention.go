package verify

import (
	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
	"github.com/claudioscheer/trux/internal/types"
	"strings"
)

func attentionOp(f *ir.Func) string {
	if f != nil {
		for _, cl := range f.Contracts {
			if x, ok := cl.Condition.(*ir.CallExpr); ok && strings.HasPrefix(x.Callee, "$") && types.AttentionOp(x.Callee[1:]) {
				return x.Callee[1:]
			}
		}
	}
	return ""
}

func outputPosition(op string) int {
	switch op {
	case "causalSoftmax", "cachedSoftmax":
		return 0
	case "weightedRows", "causalScores", "cachedWeighted", "cachedScores":
		return 2
	}
	return 3
}

// Read an ordered IR derivation. Each binder is fresh with respect to
// its enclosing scope, and no unmatched instruction may remain.
type derivation struct {
	*checker
	names []string
	body  []ir.Stmt
}

func (d *derivation) require(ok bool) {
	if !ok {
		d.stop("invalid " + attentionOp(d.fn) + " derivation")
	}
}
func (d *derivation) pop() ir.Stmt {
	d.charge(1)
	d.require(len(d.body) > 0)
	stmt := d.body[0]
	d.body = d.body[1:]
	return stmt
}
func (d *derivation) bind(name string) string {
	d.names = append(d.names, name)
	d.require(fresh(d.names...))
	return name
}
func (d *derivation) let(expr pattern) string       { return d.bind(localName(d.pop(), expr)) }
func (d *derivation) end()                          { d.require(len(d.body) == 0) }
func (d *derivation) assign(name string, p pattern) { d.require(assignment(d.pop(), name, p)) }
func (d *derivation) store(name string, index, p pattern) {
	x, ok := d.pop().(*ir.IndexAssignStmt)
	d.require(ok && x.Operator == "" && at(name, index)(x.Target) && p(x.Value))
}
func (d *derivation) branch(condition pattern, then func()) {
	x, ok := d.pop().(*ir.IfStmt)
	d.require(ok && condition(x.Condition) && len(x.Else) == 0)
	body, names := d.body, d.names
	d.body = x.Then
	then()
	d.end()
	d.body, d.names = body, names
}
func (d *derivation) each(start, op string, limit pattern, step func(pattern)) {
	f, ok := d.pop().(*ir.ForStmt)
	d.require(ok && len(f.Contracts) == 0)
	init, ok := f.Init.(*ir.LetStmt)
	post, updates := f.Post.(*ir.AssignStmt)
	d.require(ok && len(init.Bindings) <= 1 && integer(start)(init.Value) && updates && post.Name == init.Name && len(post.Targets) <= 1 && unitStep(post, "+"))
	body, names := d.body, d.names
	index := variable(d.bind(init.Name))
	d.require(binary(index, op, limit)(f.Condition))
	d.body = f.Body
	step(index)
	d.end()
	d.body, d.names = body, names
}
func specialMath(sqrt bool, p pattern) pattern {
	return func(e ir.Expr) bool {
		switch x := e.(type) {
		case *ir.GPUExpExpr:
			return !sqrt && p(x.Arg)
		case *ir.GPUSqrtExpr:
			return sqrt && p(x.Arg)
		case *ir.MathCallExpr:
			return (sqrt && x.Kind == types.MathCallSqrt || !sqrt && x.Kind == types.MathCallExp) && p(x.Arg)
		}
		return false
	}
}
func (c *checker) attentionProof(op string) {
	f := c.fn
	d := derivation{checker: c, body: f.Body}
	d.require(f.Name != "main" && c.roles[f.Name] == 0 && len(f.Params) > 1 && f.Params[0].Type == ast.IntType)
	for i, p := range f.Params {
		d.bind(p.Name)
		d.require(p.Mutable == (!f.Kernel && i == outputPosition(op)+1))
	}
	spec := func(i int, name string, skip int) {
		cl := f.Contracts[i]
		x, ok := cl.Condition.(*ir.CallExpr)
		d.require(ok && x.Callee == "$"+name && len(x.Args) == len(f.Params)-skip)
		for j, a := range x.Args {
			d.require(named(a, f.Params[j+skip].Name))
		}
	}
	if f.Kernel {
		d.require(f.Injected == 1 && len(f.Contracts) == 1 && f.Contracts[0].Kind == "ensures")
		spec(0, op, 1)
		d.lane(op, variable(d.names[0]))
	} else {
		d.require(f.ReturnType == ast.IntType && len(f.Contracts) == 3 && f.Contracts[0].Kind == "requires" && f.Contracts[1].Kind == "ensures" && f.Contracts[2].Kind == "ensures")
		spec(0, "fitsTensor", 0)
		spec(1, op, 0)
		d.require(binary(variable("result"), "==", integer("0"))(f.Contracts[2].Condition))
		d.each("0", "<", variable(d.names[0]), func(i pattern) { d.lane(op, i) })
		ret, ok := d.pop().(*ir.ReturnStmt)
		d.require(ok && integer("0")(ret.Value))
	}
	d.end()
}

func (d *derivation) lane(op string, i pattern) {
	n := d.names[1:]
	v := variable
	a := func(j int) pattern { return v(n[j]) }
	add := func(x, y pattern) pattern { return binary(x, "+", y) }
	sub := func(x, y pattern) pattern { return binary(x, "-", y) }
	mul := func(x, y pattern) pattern { return binary(x, "*", y) }
	div := func(x, y pattern) pattern { return binary(x, "/", y) }
	split := func(idx, size pattern) (pattern, pattern) {
		row := v(d.let(div(idx, size)))
		return row, v(d.let(sub(idx, mul(row, size))))
	}
	one := func(e ir.Expr) bool { x, ok := e.(*ir.FloatLiteral); return ok && x.Value == "1.0" }
	switch op {
	case "greedyToken", "cachedToken":
		d.require(d.fn.Kernel)
		rows := a(3)
		if op == "cachedToken" {
			rows = a(7)
		}
		base := v(d.let(mul(sub(rows, integer("1")), a(4))))
		best := d.let(at(n[0], base))
		id := d.let(integer("0"))
		d.each("1", "<", a(4), func(col pattern) {
			score := v(d.let(at(n[0], add(base, col))))
			d.branch(binary(score, ">", v(best)), func() {
				d.assign(best, score)
				d.assign(id, col)
			})
		})
		d.store(n[2], a(5), v(id))
		dest := d.let(a(3))
		d.branch(binary(a(3), "==", a(6)), func() {
			d.assign(dest, sub(a(6), integer("1")))
			d.each("0", "<", v(dest), func(j pattern) {
				d.store(n[1], j, at(n[1], add(j, integer("1"))))
			})
		})
		d.store(n[1], v(dest), v(id))
	case "embedding":
		row, col := split(i, a(4))
		token := v(d.let(at(n[0], row)))
		d.store(n[3], i, add(at(n[1], add(mul(token, a(4)), col)), at(n[2], add(mul(row, a(4)), col))))
	case "projection", "residual":
		row, col := split(i, a(5))
		sum := d.let(at(n[2], add(a(7), col)))
		in := v(d.let(mul(row, a(4))))
		weight := v(d.let(add(a(6), mul(col, a(4)))))
		d.each("0", "<", a(4), func(k pattern) {
			d.assign(sum, add(v(sum), mul(at(n[1], add(weight, k)), at(n[0], add(in, k)))))
		})
		if op == "projection" {
			d.branch(binary(binary(a(8), "==", integer("1")), "&&", binary(v(sum), "<", floatZero)), func() { d.assign(sum, floatZero) })
			d.store(n[3], i, v(sum))
		} else {
			d.store(n[3], i, add(at(n[3], i), v(sum)))
		}
	case "normalizeRows":
		base := v(d.let(mul(i, a(4))))
		sum := d.let(floatZero)
		read := func(k pattern) pattern { return at(n[0], add(base, k)) }
		d.each("0", "<", a(4), func(k pattern) { d.assign(sum, add(v(sum), read(k))) })
		mean := v(d.let(mul(v(sum), a(6))))
		variance := d.let(floatZero)
		d.each("0", "<", a(4), func(k pattern) {
			delta := v(d.let(sub(read(k), mean)))
			d.assign(variance, add(v(variance), mul(delta, delta)))
		})
		inv := v(d.let(div(one, specialMath(true, add(mul(v(variance), a(6)), a(7))))))
		d.each("0", "<", a(4), func(k pattern) {
			idx := add(a(5), k)
			d.store(n[3], add(base, k), add(mul(mul(sub(read(k), mean), inv), at(n[1], idx)), at(n[2], idx)))
		})
	case "causalScores", "cachedScores":
		rows := a(3)
		if op == "cachedScores" {
			rows = a(7)
		}
		square := v(d.let(mul(rows, a(3))))
		h, rem := split(i, square)
		t, key := split(rem, a(3))
		limit := t
		if op == "cachedScores" {
			limit = add(t, sub(a(3), rows))
		}
		d.branch(binary(key, "<=", limit), func() {
			dim := v(d.let(div(a(5), a(4))))
			off := v(d.let(mul(h, dim)))
			q := v(d.let(add(mul(t, a(5)), off)))
			k := v(d.let(add(mul(key, a(5)), off)))
			sum := d.let(floatZero)
			d.each("0", "<", dim, func(j pattern) { d.assign(sum, add(v(sum), mul(at(n[0], add(q, j)), at(n[1], add(k, j))))) })
			d.store(n[2], i, mul(v(sum), a(6)))
		})
	case "causalSoftmax", "cachedSoftmax":
		rows := a(1)
		if op == "cachedSoftmax" {
			rows = a(2)
		}
		h, t := split(i, rows)
		base := v(d.let(mul(add(mul(h, rows), t), a(1))))
		if op == "cachedSoftmax" {
			t = add(t, sub(a(1), rows))
		}
		best := d.let(at(n[0], base))
		read := func(k pattern) pattern { return at(n[0], add(base, k)) }
		d.each("1", "<=", t, func(k pattern) {
			d.branch(binary(read(k), ">", v(best)), func() { d.assign(best, read(k)) })
		})
		sum := d.let(floatZero)
		d.each("0", "<=", t, func(k pattern) {
			exp := v(d.let(specialMath(false, sub(read(k), v(best)))))
			d.store(n[0], add(base, k), exp)
			d.assign(sum, add(v(sum), exp))
		})
		inv := v(d.let(div(one, v(sum))))
		d.each("0", "<=", t, func(k pattern) { d.store(n[0], add(base, k), mul(read(k), inv)) })
	case "weightedRows", "cachedWeighted":
		rows := a(3)
		if op == "cachedWeighted" {
			rows = a(6)
		}
		t, col := split(i, a(5))
		dim := v(d.let(div(a(5), a(4))))
		h := v(d.let(div(col, dim)))
		base := v(d.let(mul(add(mul(h, rows), t), a(3))))
		if op == "cachedWeighted" {
			t = add(t, sub(a(3), rows))
		}
		sum := d.let(floatZero)
		d.each("0", "<=", t, func(k pattern) {
			d.assign(sum, add(v(sum), mul(at(n[0], add(base, k)), at(n[1], add(mul(k, a(5)), col)))))
		})
		d.store(n[2], i, v(sum))
	default:
		d.require(false)
	}
}
