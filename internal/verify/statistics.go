package verify

import (
	"slices"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
)

func observation(e ir.Expr) bool {
	switch x := e.(type) {
	case *ir.IdentExpr, *ir.IntLiteral, *ir.FloatLiteral, *ir.StringLiteral:
		return true
	case *ir.IndexExpr:
		return plainID(x.Collection) && scalarFormula(x.Index)
	case *ir.BinaryExpr:
		return observation(x.Left) && observation(x.Right)
	}
	return false
}

// At the start of row r, every counter is between 0 and r times the
// maximum number of unit increments per row. A top-level increment
// always executes. Other float statistics may be any finite value.
// Check one arbitrary row under these bounds. Reject any other effect.
func (c *checker) statistics(s scope, t *ir.ForStmt) bool {
	row, limit, ok := counted(t)
	if !ok || s.find(row) >= 0 || s.find(limit) < 0 {
		return false
	}
	n := s[s.find(limit)].v
	if n.lo < 1 || n.hi < 128 || n.hi > 1<<30 {
		return false
	}
	type counter struct {
		updates, unconditional int64
		floating, arbitrary    bool
	}
	counters := map[int]counter{}
	bounds := map[string]bool{row: true, limit: true}
	var scan func([]ir.Stmt, int64, bool, string) bool
	scan = func(body []ir.Stmt, times int64, always bool, col string) bool {
		for _, stmt := range body {
			c.charge(1)
			switch x := stmt.(type) {
			case *ir.PrintStmt:
				for _, a := range x.Args {
					if !observation(a) {
						return false
					}
				}
			case *ir.LetStmt:
				if len(x.Bindings) > 1 || s.find(x.Name) >= 0 || x.Name == row || x.Name == col || !observation(x.Value) || x.Type != ast.IntType && x.Type != ast.FloatType {
					return false
				}
			case *ir.IfStmt:
				if !observation(x.Condition) || !scan(x.Then, times, false, col) || !scan(x.Else, times, false, col) {
					return false
				}
			case *ir.ForStmt:
				if col != "" || len(x.Contracts) != 0 {
					return false
				}
				init, ok := x.Init.(*ir.LetStmt)
				step, post := x.Post.(*ir.AssignStmt)
				cond, test := x.Condition.(*ir.BinaryExpr)
				if !ok || len(init.Bindings) > 1 || s.find(init.Name) >= 0 || init.Name == row || !integer("0")(init.Value) && !integer("1")(init.Value) || !post || len(step.Targets) > 1 || step.Name != init.Name || !unitStep(step, "+") || !test || cond.Operator != "<" || !named(cond.Left, init.Name) {
					return false
				}
				id, ok := cond.Right.(*ir.IdentExpr)
				if !ok || s.find(id.Name) < 0 {
					return false
				}
				width := s[s.find(id.Name)].v
				if width.lo < 1 || width.hi > 128 || width.lo != width.hi {
					return false
				}
				bounds[id.Name] = true
				if !scan(x.Body, width.hi, false, init.Name) {
					return false
				}
			case *ir.AssignStmt:
				if len(x.Targets) > 1 || x.Operator != "" || x.Name == row || x.Name == col || !observation(x.Value) {
					return false
				}
				i := s.find(x.Name)
				if i < 0 {
					continue
				}
				if i < len(c.fn.Params) || s[i].v != point(0) {
					return false
				}
				info := counters[i]
				switch x.Value.Type() {
				case ast.IntType:
					if !unitStep(x, "+") {
						return false
					}
				case ast.FloatType:
					info.floating = true
					one := func(e ir.Expr) bool { lit, ok := e.(*ir.FloatLiteral); return ok && lit.Value == "1.0" }
					if !binary(variable(x.Name), "+", one)(x.Value) {
						info.arbitrary = true
					}
				default:
					return false
				}
				info.updates += times
				if always {
					info.unconditional++
				}
				counters[i] = info
			default:
				return false
			}
		}
		return true
	}
	if !scan(t.Body, 1, true, "") || len(counters) == 0 {
		return false
	}
	head := append(slices.Clone(s), binding{row, value{hi: n.hi - 1}})
	for i, info := range counters {
		if bounds[s[i].name] || info.updates > (1<<52)/n.hi {
			return false
		}
		hi := info.updates * (n.hi - 1)
		if info.floating {
			hi = rank(float64(hi))
		}
		head[i].v = value{hi: hi}
		if info.arbitrary {
			head[i].v = c.domain(ast.FloatType, 0)
		}
	}
	c.split = true
	if !c.block(head, t.Body) {
		c.stop("unexpected statistics loop exit")
	}
	for i, info := range counters {
		lo, hi := n.lo*info.unconditional, n.hi*info.updates
		if info.floating {
			lo, hi = rank(float64(lo)), rank(float64(hi))
		}
		s[i].v = value{lo: lo, hi: hi}
		if info.arbitrary {
			s[i].v = c.domain(ast.FloatType, 0)
		}
	}
	return true
}
