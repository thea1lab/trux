package verify

import (
	"fmt"
	"slices"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
)

func (c *checker) execSwitch(s scope, t *ir.SwitchStmt) bool {
	scrutineeVal := c.eval(s, t.Value)
	rem := slices.Clone(s)
	var lhs ir.Expr
	lhsSlot := -1
	if id, ok := t.Value.(*ir.IdentExpr); ok {
		if slot := rem.find(id.Name); slot >= 0 {
			lhs = id
			lhsSlot = slot
		}
	}
	if lhs == nil {
		swName := fmt.Sprintf("$switch_%d", c.fieldID)
		c.fieldID++
		lhsSlot = len(rem)
		rem = append(rem, binding{swName, scrutineeVal})
		lhs = &ir.IdentExpr{Name: swName, Typ: t.Value.Type()}
	}

	_, isEnum := t.Value.Type().(*ast.EnumType)
	isBool := ast.TypeEqual(t.Value.Type(), ast.BoolType)
	covered := map[int64]bool{}

	remLive := true
	baseDefers := slices.Clone(c.defers)
	var exits []scope
	var exitDefers [][]deferredEntry
	var defaultCase *ir.SwitchCase

	for idx := range t.Cases {
		sc := &t.Cases[idx]
		if sc.IsDefault {
			defaultCase = sc
			continue
		}
		for _, valExpr := range sc.Values {
			if !remLive {
				break
			}
			eq := &ir.BinaryExpr{Left: lhs, Operator: "==", Right: valExpr, Typ: ast.BoolType}
			yes, no := slices.Clone(rem), slices.Clone(rem)
			takeYes, takeNo := c.assume(yes, eq, true), c.assume(no, eq, false)
			if takeYes {
				c.Pos = sc.Pos
				c.defers = slices.Clone(baseDefers)
				if c.block(yes, sc.Body) {
					exits = append(exits, slices.Clone(yes[:len(s)]))
					exitDefers = append(exitDefers, slices.Clone(c.defers))
				}
			}
			rem = no
			remLive = takeNo
			if remLive && (isEnum || isBool) && lhsSlot >= 0 {
				if el, ok := valExpr.(*ir.EnumLiteral); ok {
					covered[el.Ordinal] = true
				} else if bl, ok := valExpr.(*ir.BoolLiteral); ok {
					if bl.Value {
						covered[1] = true
					} else {
						covered[0] = true
					}
				} else if cv := c.eval(rem, valExpr); cv.lo == cv.hi {
					covered[cv.lo] = true
				}
				lo, hi := rem[lhsSlot].v.lo, rem[lhsSlot].v.hi
				for lo <= hi && covered[lo] {
					lo++
				}
				for lo <= hi && covered[hi] {
					hi--
				}
				if lo > hi {
					remLive = false
				} else {
					rem[lhsSlot].v.lo = lo
					rem[lhsSlot].v.hi = hi
				}
			}
		}
	}

	if defaultCase != nil {
		if remLive {
			c.Pos = defaultCase.Pos
			c.defers = slices.Clone(baseDefers)
			if c.block(rem, defaultCase.Body) {
				exits = append(exits, slices.Clone(rem[:len(s)]))
				exitDefers = append(exitDefers, slices.Clone(c.defers))
			}
		}
	} else if remLive {
		exits = append(exits, slices.Clone(rem[:len(s)]))
		exitDefers = append(exitDefers, slices.Clone(baseDefers))
	}

	if len(exits) == 0 {
		c.defers = baseDefers
		return false
	}
	copy(s, exits[0])
	for _, ex := range exits[1:] {
		c.merge(s, slices.Clone(s), ex)
	}
	c.mergeDefers(baseDefers, exitDefers)
	return true
}
