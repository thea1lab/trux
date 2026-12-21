package verify

import (
	"strconv"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
)

// Reversing the call graph preserves its strongly connected components.
// Only groups with several members need a shared induction hypothesis.
func recursionGroups(callers map[string][]string, functions map[string]*ir.Func) map[string]int {
	if len(callers) == 0 {
		return nil
	}
	order, low, active := map[string]int{}, map[string]int{}, map[string]bool{}
	groups := map[string]int{}
	var stack []string
	var visit func(string)
	visit = func(f string) {
		order[f] = len(order) + 1
		low[f] = order[f]
		stack = append(stack, f)
		active[f] = true
		for _, g := range callers[f] {
			if order[g] == 0 {
				visit(g)
				low[f] = min(low[f], low[g])
			} else if active[g] {
				low[f] = min(low[f], order[g])
			}
		}
		if low[f] == order[f] {
			// Callback reachability includes every possible target of
			// the same type. Keep these components on the ordinary call
			// checker, which resolves actual targets and rejects cycles.
			start := len(stack) - 1
			direct := true
			for {
				g := stack[start]
				active[g] = false
				if fn := functions[g]; fn != nil && fn.HasCallbackCall {
					direct = false
				}
				if g == f {
					break
				}
				start--
			}
			if direct && len(stack)-start > 1 {
				for _, g := range stack[start:] {
					groups[g] = order[f]
				}
			}
			stack = stack[:start]
		}
	}
	for name := range callers {
		if order[name] == 0 {
			visit(name)
		}
	}
	return groups
}

func (c *checker) decreasingCall(s scope, x *ir.CallExpr, f *ir.Func, args scope) bool {
	if len(c.fn.Params) != 1 || len(args) != 1 || c.fn.Params[0].Type != ast.IntType ||
		f.Params[0].Type != ast.IntType || (f.ReturnType != ast.IntType && f.ReturnType != ast.BoolType) ||
		args[0].v.lo < 0 || c.inlined {
		return false
	}
	param := c.fn.Params[0].Name
	sub, ok := x.Args[0].(*ir.BinaryExpr)
	if !ok || sub.Operator != "-" || !named(sub.Left, param) || s.find(param) != 0 {
		return false
	}
	_, literal := sub.Right.(*ir.IntLiteral)
	return literal && c.eval(s, sub.Right).lo > 0
}

// For monotone unit steps towards a literal bound, the initial interval
// and the bound enclose every loop head. Pass that candidate through the
// ordinary entry, preservation, termination and exit proofs. Keep small
// concrete loops on the exact evaluator so their intermediate facts survive.
func (c *checker) inferCounter(s scope, loop *ir.ForStmt) *ir.ForStmt {
	test, ok := loop.Condition.(*ir.BinaryExpr)
	if !ok || (test.Operator != "<" && test.Operator != ">") {
		return loop
	}
	id, ok := test.Left.(*ir.IdentExpr)
	end, literal := test.Right.(*ir.IntLiteral)
	if !ok || !literal || id.Type() != ast.IntType {
		return loop
	}
	i := s.find(id.Name)
	if i < len(c.fn.Params) || s[i].v.box != nil || s[i].v.lo < 0 {
		return loop
	}
	bound, err := strconv.ParseInt(end.Value, 10, 64)
	if err != nil || bound < 0 {
		return loop
	}
	body, last := loop.Body, loop.Post
	if last == nil && len(body) > 0 {
		last = body[len(body)-1]
		body = body[:len(body)-1]
	}
	step, ok := last.(*ir.AssignStmt)
	if !ok || step.Name != id.Name {
		return loop
	}
	for _, stmt := range body {
		switch stmt.(type) {
		case *ir.AssertStmt, *ir.PrintStmt:
		default:
			return loop
		}
	}
	lo, hi := s[i].v.lo, s[i].v.hi
	var measure ir.Expr = id
	if test.Operator == "<" {
		if !unitStep(step, "+") || hi > bound {
			return loop
		}
		hi = bound
		measure = &ir.BinaryExpr{Left: end, Operator: "-", Right: id, Typ: ast.IntType}
	} else {
		if !unitStep(step, "-") || lo < bound {
			return loop
		}
		lo = bound
	}
	// Each exact iteration costs at least the scope copy and the
	// backedge charge. Do not widen a loop that could fit the budget.
	if hi-lo <= int64((c.limit-c.Work)/(1+len(s))) {
		return loop
	}
	invariant := func(op string, n int64) ir.Contract {
		lit := &ir.IntLiteral{Value: strconv.FormatInt(n, 10), Typ: ast.IntType}
		return ir.Contract{Pos: loop.Pos, Kind: "invariant", Condition: &ir.BinaryExpr{Left: id, Operator: op, Right: lit, Typ: ast.BoolType}}
	}
	copy := *loop
	copy.Contracts = []ir.Contract{invariant(">=", lo), invariant("<=", hi), {Pos: loop.Pos, Kind: "decreases", Condition: measure}}
	return &copy
}
