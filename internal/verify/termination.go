package verify

import (
	"slices"
	"strconv"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
)

// Reversing the call graph preserves its strongly connected components.
// Record self-recursion too so exact callers use the proved contracts.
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
			if direct && (len(stack)-start > 1 || slices.Contains(callers[f], f)) {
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
	// The same ordering applies to every edge in a recursive group.
	// After the first strict decrease later coordinates may reset.
	if len(c.fn.Params) != len(args) || c.inlined || (f.ReturnType != ast.IntType && f.ReturnType != ast.BoolType) {
		return false
	}
	less := false
	for i, p := range c.fn.Params {
		if p.Type != ast.IntType || f.Params[i].Type != ast.IntType || args[i].v.lo < 0 {
			return false
		}
		if less {
			continue
		}
		if s.find(p.Name) != i {
			return false
		}
		if named(x.Args[i], p.Name) {
			continue
		}
		sub, ok := x.Args[i].(*ir.BinaryExpr)
		if !ok || sub.Operator != "-" || !named(sub.Left, p.Name) {
			return false
		}
		if _, ok := sub.Right.(*ir.IntLiteral); !ok || c.eval(s, sub.Right).lo <= 0 {
			return false
		}
		less = true
	}
	return less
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

func isBranch(stmt ir.Stmt) bool {
	_, ok := stmt.(*ir.IfStmt)
	return ok
}

// Prove each path separately so an inner counter can reset when an
// earlier counter decreases. Only direct assignments to the named
// counters can change the rank. No loop-local declaration can hide one.
func (c *checker) rankedLoop(s scope, loop *ir.ForStmt, measures []*ir.IdentExpr) bool {
	if len(loop.Contracts) == len(measures) {
		c.stop("expected invariants and explicit counter updates in the loop body")
	}
	c.split = true
	body := loop.Body
	if loop.Post != nil {
		body = slices.Concat(body, []ir.Stmt{loop.Post})
	}
	changed := map[int]ast.Type{}
	c.checkInductiveBody(s, body, "", changed, map[*ir.BlockLocal]bool{})
	rank := map[string]int{}
	for i, id := range measures {
		if id == nil {
			c.stop("expected a local integer for each loop measure")
		}
		slot := s.find(id.Name)
		if slot < len(c.fn.Params) || s[slot].v.box != nil || rank[id.Name] != 0 {
			c.stop("expected distinct local loop counters")
		}
		rank[id.Name] = i + 1
		changed[slot] = ast.IntType
	}
	check := func(env scope) {
		for _, cl := range loop.Contracts {
			c.Pos = cl.Pos
			if cl.Kind == "invariant" && c.eval(env, cl.Condition).lo != 1 {
				c.stop("loop invariant not established or preserved")
			}
		}
	}
	check(s)
	for slot := range s {
		if typ, ok := changed[slot]; ok {
			c.fieldID++
			s[slot].v = c.domain(typ, len(c.fn.Params)+c.fieldID)
		}
	}
	for _, cl := range loop.Contracts {
		if cl.Kind == "invariant" && !c.assume(s, cl.Condition, true) {
			c.stop("inconsistent loop invariant")
		}
	}
	var path func(scope, []ir.Stmt, int)
	path = func(env scope, body []ir.Stmt, first int) {
		for i, st := range body {
			c.charge(1)
			switch x := st.(type) {
			case *ir.IfStmt:
				for _, yes := range []bool{true, false} {
					c.charge(len(env))
					branch := slices.Clone(env)
					arm := x.Else
					if yes {
						arm = x.Then
					}
					if c.assume(branch, x.Condition, yes) {
						tail := body[i+1:]
						c.charge(len(arm) + len(tail))
						path(branch, slices.Concat(arm, tail), first)
					}
				}
				return
			case *ir.AssignStmt:
				n := rank[x.Name]
				if len(x.Targets) > 1 || n == first {
					c.stop("expected distinct updates to ranked counters")
				}
				if n > 0 && n < first {
					if !progress(x, measures[n-1]) {
						c.stop("cannot prove strict decrease")
					}
					first = n
				}
				c.assign(env, x)
			case *ir.AssertStmt, *ir.PrintStmt:
				c.block(env, []ir.Stmt{st})
			default:
				c.stop("unsupported statement in ranked loop")
			}
		}
		if first > len(measures) {
			c.stop("missing decreasing update")
		}
		c.nativeBackedge(s, env)
		check(env)
	}
	taken := slices.Clone(s)
	if c.assume(taken, loop.Condition, true) {
		for _, id := range measures {
			if c.eval(taken, id).lo < 0 {
				c.stop("loop measure may be negative")
			}
		}
		path(taken, body, len(measures)+1)
	}
	return c.assume(s, loop.Condition, false)
}
