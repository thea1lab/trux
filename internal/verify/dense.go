package verify

import (
	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
)

// The row and output column uniquely identify a lane. Each output reads
// one bias, a contiguous input row and a contiguous row of weights.
func denseBody(body []ir.Stmt, lane string, n []string) bool {
	var row, col, base, sum string
	var dst pattern
	names := append([]string{}, n...)
	if len(n) < 7 {
		return false
	}
	in, out, flag := n[len(n)-3], n[len(n)-2], n[len(n)-1]
	if lane != "" {
		if len(n) != 7 || len(body) != 8 {
			return false
		}
		row = localName(body[0], binary(variable(lane), "/", variable(out)))
		col = localName(body[1], binary(variable(lane), "-", binary(variable(row), "*", variable(out))))
		sum = localName(body[2], at(n[2], variable(col)))
		base = localName(body[3], binary(variable(row), "*", variable(in)))
		dst = variable(lane)
		names = append(names, lane)
		body = body[4:]
	} else {
		if len(n) != 8 || len(body) != 1 {
			return false
		}
		row, body = asLoop(body[0], variable(n[4]))
		if len(body) != 3 {
			return false
		}
		base = localName(body[0], binary(variable(row), "*", variable(in)))
		pos := localName(body[1], binary(variable(row), "*", variable(out)))
		col, body = asLoop(body[2], variable(out))
		if len(body) != 5 {
			return false
		}
		sum = localName(body[0], at(n[2], variable(col)))
		dst = binary(variable(pos), "+", variable(col))
		names = append(names, pos)
		body = body[1:]
	}
	weight := localName(body[0], binary(variable(col), "*", variable(in)))
	k, loop := asLoop(body[1], variable(in))
	if !fresh(append(names, row, col, sum, base, weight, k)...) || len(loop) != 1 {
		return false
	}
	term := binary(at(n[1], binary(variable(weight), "+", variable(k))), "*", at(n[0], binary(variable(base), "+", variable(k))))
	if !assignment(loop[0], sum, binary(variable(sum), "+", term)) {
		return false
	}
	guard, ok := body[2].(*ir.IfStmt)
	store, writes := body[3].(*ir.IndexAssignStmt)
	condition := binary(binary(variable(flag), "==", integer("1")), "&&", binary(variable(sum), "<", floatZero))
	return ok && len(guard.Then) == 1 && len(guard.Else) == 0 && condition(guard.Condition) && assignment(guard.Then[0], sum, floatZero) && writes && store.Operator == "" && at(n[3], dst)(store.Target) && named(store.Value, sum)
}

func (g *grid) covers(n int64) bool {
	return g != nil && g.op != "uninitialized" && n > 0 && n <= g.length() && (g.prefix == 0 || n <= g.prefix)
}

func (c *checker) readGrid(s scope, e ir.Expr, device bool) *grid {
	id, ok := e.(*ir.IdentExpr)
	if !ok {
		return nil
	}
	i := s.find(id.Name)
	if i < 0 || s[i].v.grid == nil {
		return nil
	}
	v := s[i].v
	if v.device != device || v.imageError != 0 && s[v.imageError-1].v.hi != 0 {
		c.stop("unavailable tensor")
	}
	return v.grid
}
func (c *checker) dense(s scope, a []ir.Expr, device bool, lanes int64) {
	out := c.gridSlot(s, a[3], device)
	input, w, b := c.readGrid(s, a[0], device), c.readGrid(s, a[1], device), c.readGrid(s, a[2], device)
	g := s[out].v.grid
	inDim, outDim := c.dimension(s, a[len(a)-3]), c.dimension(s, a[len(a)-2])
	relu := c.eval(s, a[len(a)-1])
	rows := lanes / outDim
	if device {
		if rows*outDim != lanes {
			c.stop("partial dense row")
		}
	} else {
		rows = c.dimension(s, a[4])
	}
	count := rows * outDim
	if g == input || g == w || g == b || !input.covers(rows*inDim) || !w.covers(outDim*inDim) || w.length() != outDim*inDim || !b.covers(outDim) || b.length() != outDim || g.length() < count || relu.lo < 0 || relu.hi > 1 {
		c.stop("invalid dense layer dimensions, buffers or activation")
	}
	elem := floatSum(c, join(b.elem, c.floatOp("*", input.elem, w.elem)), inDim+1)
	if relu.lo == 1 {
		elem.lo = 0
	}
	next := &grid{op: "dense", w: g.length(), h: 1, elem: elem}
	if count < g.length() {
		if device {
			next.prefix = count
		} else {
			next.elem = join(elem, g.elem)
		}
	}
	s[out].v.grid = next
}

// Read-only slice inputs can use a single universal bound per element.
// A direct length equality fixes the extent without materializing cells.
func tables(f *ir.Func) bool {
	count := 0
	for _, p := range f.Params {
		if p.Mutable {
			return false
		}
		if _, ok := p.Type.(*ast.SliceType); ok {
			count++
		}
	}
	return count > 1 && f.ReturnType == ast.IntType
}
func (c *checker) tableInputs() bool {
	if !tables(c.fn) {
		return false
	}
	var env scope
	for i, p := range c.fn.Params {
		var v value
		if t, ok := p.Type.(*ast.SliceType); ok {
			n := c.tableLength(p.Name)
			if n < 1 || t.Elem != ast.IntType && t.Elem != ast.FloatType {
				c.stop("expected a nonempty numeric table")
			}
			v.grid = &grid{op: "table", w: int64(n), h: 1, elem: c.domain(t.Elem, 0)}
		} else {
			v = c.domain(p.Type, i+1)
		}
		env = append(env, binding{p.Name, v})
	}
	for _, cl := range c.fn.Contracts {
		if cl.Kind == "requires" && !c.assume(env, cl.Condition, true) {
			c.stop("contradictory table constraints")
		}
	}
	for _, cl := range c.fn.Contracts {
		if cl.Kind == "requires" && c.eval(env, cl.Condition).lo != 1 {
			c.stop("unproved table constraints")
		}
	}
	if c.block(env, c.fn.Body) {
		c.stop("missing table result")
	}
	return true
}

// A bulk fill may depend on coordinates and scalars, never on cells the
// loop itself is replacing.
func scalarFormula(e ir.Expr) bool {
	switch x := e.(type) {
	case *ir.IntLiteral, *ir.FloatLiteral, *ir.IdentExpr:
		return true
	case *ir.BinaryExpr:
		return scalarFormula(x.Left) && scalarFormula(x.Right)
	case *ir.UnaryExpr:
		return x.Operator == "-" && scalarFormula(x.Operand)
	}
	return false
}
