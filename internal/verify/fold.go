package verify

import (
	"math"
	"strconv"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
)

// Recognize a counted loop with a fresh counter, a stable bound and one
// assignment state = step(state, i). Every transition is evaluated, with
// the already-proven step's preconditions checked at each invocation.
// No C execution or sampling is used to infer the final accumulator.
func (c *checker) fold(s scope, t *ir.ForStmt) bool {
	init, ok := t.Init.(*ir.LetStmt)
	if !ok || len(t.Body) != 1 || len(t.Contracts) != 0 || !s[len(s)-1].v.same(point(0)) {
		return false
	}
	cond, ok := t.Condition.(*ir.BinaryExpr)
	if !ok || cond.Operator != "<" {
		return false
	}
	index, ok := cond.Left.(*ir.IdentExpr)
	if !ok || index.Name != init.Name {
		return false
	}
	bound, ok := cond.Right.(*ir.IdentExpr)
	if !ok || bound.Name == index.Name {
		return false
	}
	post, ok := t.Post.(*ir.AssignStmt)
	if !ok || post.Name != index.Name || len(post.Targets) > 1 || !unitStep(post, "+") {
		return false
	}
	update, ok := t.Body[0].(*ir.AssignStmt)
	if !ok || update.Operator != "" || len(update.Targets) > 1 || update.Name == bound.Name || update.Name == index.Name {
		return false
	}
	state := s.find(update.Name)
	if state < len(c.fn.Params) || s[state].v.lo != s[state].v.hi {
		return false
	}
	call, ok := update.Value.(*ir.CallExpr)
	if !ok || len(call.Args) != 2 {
		return false
	}
	a, ok := call.Args[0].(*ir.IdentExpr)
	if !ok || a.Name != update.Name {
		return false
	}
	b, ok := call.Args[1].(*ir.IdentExpr)
	if !ok || b.Name != index.Name {
		return false
	}
	n := c.eval(s, bound)
	if n.lo != n.hi || n.lo < 128 {
		return false
	}
	f := c.functions[call.Callee]
	if f == nil || len(f.Params) != 2 || f.Params[0].Type != ast.IntType || f.Params[1].Type != ast.IntType || f.ReturnType != ast.IntType || c.roles[f.Name] != 0 || c.check(f.Name).Status != "proven" {
		c.stop("unproven fold function")
	}
	step := &scalarStep{checker: c, names: []string{f.Params[0].Name, f.Params[1].Name}}
	var guards []scalarExpr
	for _, cl := range f.Contracts {
		if cl.Kind == "requires" {
			guards = append(guards, step.expr(cl.Condition))
		}
	}
	run := step.block(f.Body)
	// Charge batches of at most 8192 primitive operations, including
	// branches that may not be taken. Check before multiplying.
	if n.hi > int64(c.limit-c.Work)*8192/int64(step.cost+1) {
		c.stop("fold work limit exceeded")
	}
	c.charge(1 + int(n.hi)*(step.cost+1)/8192)
	slots := make([]int64, step.slots+2)
	slots[0] = s[state].v.lo
	for i := int64(0); i < n.lo; i++ {
		slots[1] = i
		for _, guard := range guards {
			if guard(slots) != 1 {
				c.stop("fold step precondition failed")
			}
		}
		result, returned := run(slots)
		if !returned {
			c.stop("missing fold return")
		}
		slots[0] = result
	}
	s[state].v = point(slots[0])
	return true
}

type scalarExpr func([]int64) int64
type scalarBlock func([]int64) (int64, bool)
type scalarStep struct {
	*checker
	names       []string
	cost, slots int
}

func (p *scalarStep) block(body []ir.Stmt) scalarBlock {
	before := len(p.names)
	defer func() { p.names = p.names[:before] }()
	var code []scalarBlock
	for _, stmt := range body {
		p.cost++
		switch x := stmt.(type) {
		case *ir.LetStmt:
			if len(x.Bindings) > 1 {
				p.stop("tuple in fold")
			}
			rhs := p.expr(x.Value)
			slot := len(p.names)
			p.names = append(p.names, x.Name)
			p.slots = max(p.slots, slot-1)
			code = append(code, func(s []int64) (int64, bool) { s[slot] = rhs(s); return 0, false })
		case *ir.IfStmt:
			cond, yes, no := p.expr(x.Condition), p.block(x.Then), p.block(x.Else)
			code = append(code, func(s []int64) (int64, bool) {
				if cond(s) == 1 {
					return yes(s)
				}
				return no(s)
			})
		case *ir.ReturnStmt:
			rhs := p.expr(x.Value)
			code = append(code, func(s []int64) (int64, bool) { return rhs(s), true })
		default:
			p.stop("unsupported fold statement")
		}
	}
	return func(s []int64) (int64, bool) {
		for _, op := range code {
			if n, ok := op(s); ok {
				return n, true
			}
		}
		return 0, false
	}
}

func (p *scalarStep) expr(e ir.Expr) scalarExpr {
	p.cost++
	switch x := e.(type) {
	case *ir.IdentExpr:
		for i := len(p.names) - 1; i >= 0; i-- {
			if p.names[i] == x.Name {
				return func(s []int64) int64 { return s[i] }
			}
		}
	case *ir.IntLiteral:
		n, err := strconv.ParseInt(x.Value, 10, 64)
		if err == nil {
			return func([]int64) int64 { return n }
		}
	case *ir.BinaryExpr:
		a, b := p.expr(x.Left), p.expr(x.Right)
		return func(s []int64) int64 {
			l, r := a(s), b(s)
			switch x.Operator {
			case "+":
				if r > 0 && l > math.MaxInt64-r || r < 0 && l < math.MinInt64-r {
					p.stop("fold overflow")
				}
				return l + r
			case "-":
				if r > 0 && l < math.MinInt64+r || r < 0 && l > math.MaxInt64+r {
					p.stop("fold overflow")
				}
				return l - r
			case "<":
				return bit(l < r)
			case ">":
				return bit(l > r)
			case "<=":
				return bit(l <= r)
			case ">=":
				return bit(l >= r)
			case "==":
				return bit(l == r)
			case "!=":
				return bit(l != r)
			}
			p.stop("unsupported fold operator")
			return 0
		}
	}
	p.stop("unsupported fold expression")
	return nil
}
