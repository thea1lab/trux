package verify

import (
	"slices"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
)

var inverse = map[string]string{"<": ">=", "<=": ">", ">": "<=", ">=": "<", "==": "!=", "!=": "=="}
var reverse = map[string]string{"<": ">", "<=": ">=", ">": "<", ">=": "<=", "==": "==", "!=": "!="}

func (c *checker) assume(s scope, e ir.Expr, want bool) bool {
	v := c.eval(s, e)
	if v.lo != v.hi {
		c.split = true
	}
	return v.contains(truth(want).lo) && c.refine(s, e, want)
}

func (c *checker) refine(s scope, e ir.Expr, want bool) bool {
	c.charge(1)
	switch x := e.(type) {
	case *ir.CallExpr:
		if x.Callee == "$allBetween" && want {
			return c.constrainElements(s, x)
		}
	case *ir.IdentExpr:
		return narrow(s, x, "==", truth(want))
	case *ir.UnaryExpr:
		if x.Operator == "!" {
			return c.refine(s, x.Operand, !want)
		}
	case *ir.BinaryExpr:
		op := x.Operator
		if op == "&&" && want || op == "||" && !want {
			return c.refine(s, x.Left, want) && c.refine(s, x.Right, want)
		}
		if op == "||" && want {
			left := c.eval(s, x.Left)
			if left.hi == 0 {
				return c.refine(s, x.Right, true)
			}
			// The right side can index a row guarded by the left side.
			if left.lo == 0 {
				c.charge(len(s))
				right := slices.Clone(s)
				if !c.refine(right, x.Left, false) || c.eval(right, x.Right).hi == 0 {
					return c.refine(s, x.Left, true)
				}
			}
		}
		if x.Left.Type() == ast.StringType {
			return true
		}
		if inverse[op] == "" {
			return true
		}
		if !want {
			op = inverse[op]
		}
		a, b := c.eval(s, x.Left), c.eval(s, x.Right)
		if compare(op, a, b).hi == 0 {
			return false
		}
		return c.narrowRowLength(s, x.Left, op, b) &&
			c.narrowRowLength(s, x.Right, reverse[op], a) &&
			narrow(s, x.Left, op, b) && narrow(s, x.Right, reverse[op], a) &&
			c.narrowStringCell(s, x.Left, op, b) && c.narrowStringCell(s, x.Right, reverse[op], a)
	}
	return true
}

// Strict endpoint adjustments happen only after checking feasibility,
// so neither MinInt64-1 nor MaxInt64+1 can occur.
func narrow(s scope, e ir.Expr, op string, b value) bool {
	if size, ok := e.(*ir.LenExpr); ok && (size.Value.Type() == ast.StringType || dynamicSlot(s, size.Value) >= 0) {
		e = size.Value
	}
	if field, ok := e.(*ir.FieldExpr); ok {
		id, ok := field.Object.(*ir.IdentExpr)
		if !ok {
			return true
		}
		i := s.find(id.Name)
		if i < 0 || s[i].v.fields == nil {
			return true
		}
		return refineField(&s[i].v, field.Field, op, b)
	}
	id, ok := e.(*ir.IdentExpr)
	if !ok {
		return true
	}
	i := s.find(id.Name)
	if i < 0 {
		return false
	}
	return narrowValue(s, &s[i].v, id.Type(), op, b)
}

func narrowValue(s scope, a *value, typ ast.Type, op string, b value) bool {
	if compare(op, *a, b).hi == 0 {
		return false
	}
	switch op {
	case "==":
		a.lo = max(a.lo, b.lo)
		a.hi = min(a.hi, b.hi)
	case "!=":
		if b.lo == b.hi {
			if a.lo == b.lo {
				a.lo++
			} else if a.hi == b.lo {
				a.hi--
			} else if b.lo == 0 {
				a.excludesZero = true
			}
		}
	case "<":
		a.hi = min(a.hi, b.hi-1)
		if b.lengthOf != nil && typ == ast.IntType {
			a.rangeOf = b.lengthOf
		}
	case "<=":
		a.hi = min(a.hi, b.hi)
	case ">":
		a.lo = max(a.lo, b.lo+1)
	case ">=":
		a.lo = max(a.lo, b.lo)
		if b.lengthOf != nil && typ == ast.IntType {
			a.atOrPast = b.lengthOf
		}
	}
	if a.excludesZero {
		if a.lo == 0 {
			a.lo = 1
		}
		if a.hi == 0 {
			a.hi = -1
		}
	}
	if event := a.netError; event != nil && event.slot < len(s) {
		count := &s[event.slot].v
		if count.netValue == event {
			if a.hi == 0 {
				count.lo = max(count.lo, event.minimum)
			} else if a.lo == 1 && event.emptyOnError {
				count.hi = 0
			}
			if count.lo > count.hi {
				return false
			}
		}
	}
	return a.lo <= a.hi
}
