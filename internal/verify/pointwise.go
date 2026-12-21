package verify

import (
	"maps"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
)

func kernelContract(f *ir.Func, name string) bool {
	if f == nil || !f.Kernel || len(f.Contracts) != 1 || f.Contracts[0].Kind != "ensures" {
		return false
	}
	spec, ok := f.Contracts[0].Condition.(*ir.CallExpr)
	return ok && spec.Callee == name
}
func pointwiseKernel(f *ir.Func) bool { return kernelContract(f, "$pointwise") }
func scaleContract(f *ir.Func) bool   { return kernelContract(f, "$scales") }

type transform func(value) value

// Match the postcondition against the kernel without reassociation or
// contraction. A leaf can read only the current lane's pre-launch value.
// Every arithmetic step is then checked on each actual launch domain.
func (c *checker) laneTransform(f *ir.Func) transform {
	if !f.Independent || f.Injected != 1 || len(f.Params) != 2 || len(f.Body) != 1 {
		c.stop("expected one independent pointwise store")
	}
	buf := f.Params[1]
	gpu, ok := buf.Type.(*ast.GPUBufferType)
	spec := f.Contracts[0].Condition.(*ir.CallExpr)
	if !ok || gpu.Elem != ast.FloatType || len(spec.Args) != 2 || !named(spec.Args[0], buf.Name) {
		c.stop("expected a float lane expression")
	}
	cell := at(buf.Name, variable(f.Params[0].Name))
	store, ok := f.Body[0].(*ir.IndexAssignStmt)
	if !ok || store.Operator != "" || !cell(store.Target) {
		c.stop("expected a store to the same lane")
	}
	var match func(ir.Expr, ir.Expr) transform
	match = func(body, post ir.Expr) transform {
		c.charge(1)
		switch x := body.(type) {
		case *ir.IndexExpr:
			if cell(x) && cell(post) {
				return func(v value) value { return v }
			}
		case *ir.FloatLiteral:
			if y, ok := post.(*ir.FloatLiteral); ok && y.Value == x.Value {
				k := c.floatLiteral(x.Value)
				return func(value) value { return k }
			}
		case *ir.UnaryExpr:
			if y, ok := post.(*ir.UnaryExpr); ok && x.Operator == "-" && y.Operator == "-" {
				child := match(x.Operand, y.Operand)
				return func(v value) value { c.charge(1); return c.floatOp("-", point(0), child(v)) }
			}
		case *ir.BinaryExpr:
			if y, ok := post.(*ir.BinaryExpr); ok && x.Operator == y.Operator {
				switch x.Operator {
				case "+", "-", "*", "/":
					l, r := match(x.Left, y.Left), match(x.Right, y.Right)
					return func(v value) value { c.charge(1); return c.floatOp(x.Operator, l(v), r(v)) }
				}
			}
		}
		c.stop("unsupported or mismatched pointwise expression")
		return nil
	}
	return match(store.Value, spec.Args[1])
}

func (c *checker) launchPointwise(s scope, t *ir.GPULaunchStmt, f *ir.Func) {
	slot := c.gridSlot(s, t.Args[0], true)
	g := s[slot].v.grid
	if g.op == "uninitialized" || g.prefix != 0 || g.length() != c.dimension(s, t.Dims[0]) {
		c.stop("pointwise launch must cover initialized storage exactly")
	}
	var apply transform
	switch {
	case pointwiseKernel(f):
		apply = c.laneTransform(f)
	case reluKernel(f):
		apply = func(v value) value { return value{lo: max(0, v.lo), hi: max(0, v.hi)} }
	default:
		factor := c.scaleKernel(f)
		apply = func(v value) value { return c.floatOp("*", v, factor) }
	}
	if m := g.upload; m != nil {
		// Only evaluate zero if a lane actually has the implicit default.
		// Fully populated views may contain a division by the input.
		c.charge(len(m.cells))
		next := &storage{cells: maps.Clone(m.cells)}
		count := 0
		for i, cell := range m.cells {
			if i >= m.start && i < m.end {
				count++
				next.cells[i] = apply(cell)
			}
		}
		if count < m.end-m.start {
			zero := apply(point(0))
			if !zero.same(point(0)) {
				c.charge(m.end - m.start)
				for i := m.start; i < m.end; i++ {
					if _, ok := m.cells[i]; !ok {
						next.cells[i] = zero
					}
				}
			}
		}
		c.publishDeviceCells(s, slot, next)
		for i := range s {
			if s[i].v.device && deviceOwner(s, i) == deviceOwner(s, slot) {
				s[i].v.pending = true
			}
		}
		return
	}
	c.requireWholeDevice(s, slot)
	s[slot].v.grid = &grid{op: "pointwise", w: g.length(), h: 1, shape: g.shape, elem: apply(g.elem)}
	s[slot].v.pending = true
}
