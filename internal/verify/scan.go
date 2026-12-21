package verify

import (
	"slices"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
	"github.com/claudioscheer/trux/internal/types"
)

// Keep the ordinary induction rule for read-only loops and temporary
// map insertions. Scans also track loop-carried scalars and builder lengths.
func scanUpdates(body []ir.Stmt) bool {
	for _, stmt := range body {
		switch x := stmt.(type) {
		case *ir.ExprStmt:
			if call, ok := x.Expr.(*ir.StringsCallExpr); ok && call.Kind == types.StringsCallAppend {
				return true
			}
		case *ir.AssignStmt, *ir.ForStmt, *ir.HTTPJSONStmt:
			return true
		case *ir.IndexAssignStmt:
			if _, ok := x.Target.Collection.Type().(*ast.MapType); !ok {
				return true
			}
		case *ir.IfStmt:
			if scanUpdates(x.Then) || scanUpdates(x.Else) {
				return true
			}
		}
	}
	return false
}

// For a counted scan the counter is fresh, the bound is constant over
// the loop and the only update to the counter is a final unit step.
// Havoc scalar assignments before assuming invariants. For numeric
// buffers compute a post-fixed point of the element interval.
func (c *checker) scan(s scope, t *ir.ForStmt) bool {
	seenMeasure := false
	for _, cl := range t.Contracts {
		if cl.Kind == "decreases" {
			if seenMeasure {
				return false
			}
			seenMeasure = true
		}
	}
	init, ok := t.Init.(*ir.LetStmt)
	step, post := t.Post.(*ir.AssignStmt)
	cond, test := t.Condition.(*ir.BinaryExpr)
	if len(t.Contracts) < 2 || !ok || len(init.Bindings) > 1 || s.find(init.Name) >= 0 || !integer("0")(init.Value) && !integer("1")(init.Value) || !post || len(step.Targets) > 1 || step.Name != init.Name || !unitStep(step, "+") || !test || cond.Operator != "<" || !named(cond.Left, init.Name) {
		return false
	}
	if !scanUpdates(t.Body) {
		if _, ok := cond.Right.(*ir.LenExpr); !ok {
			return false
		}
	}
	var bound, text string
	switch e := cond.Right.(type) {
	case *ir.IntLiteral:
	case *ir.IdentExpr:
		bound = e.Name
	case *ir.LenExpr:
		id, ok := e.Value.(*ir.IdentExpr)
		if !ok || id.Type() != ast.StringType {
			return false
		}
		bound, text = id.Name, id.Name
	default:
		return false
	}
	if bound == init.Name {
		return false
	}
	changes := map[int]ast.Type{}
	bytesPerStep := map[int]int64{}
	var inspect func([]ir.Stmt, bool)
	inspect = func(body []ir.Stmt, top bool) {
		for _, stmt := range body {
			c.charge(1)
			switch x := stmt.(type) {
			case *ir.LetStmt:
				if call, ok := x.Value.(*ir.CallExpr); ok && (effectful(c.functions[call.Callee]) || tensorOp(c.functions[call.Callee]) != "") {
					c.stop("unexpected mutable call in scan")
				}
				if len(x.Bindings) > 1 || x.Name == init.Name || s.find(x.Name) >= 0 || x.Type != ast.IntType && x.Type != ast.FloatType && x.Type != ast.StringType && x.Type != ast.BoolType {
					c.stop("expected fresh scalar in counted scan")
				}
			case *ir.AssignStmt:
				if len(x.Targets) > 1 || x.Name == init.Name || x.Name == bound {
					c.stop("modified scan counter or bound")
				}
				if i := s.find(x.Name); i >= 0 {
					if i < len(c.fn.Params) || s[i].v.box != nil || s[i].v.native != nil {
						c.stop("expected local scan statistic")
					}
					switch x.Value.Type() {
					case ast.IntType, ast.FloatType, ast.BoolType, ast.StringType:
						changes[i] = x.Value.Type()
					default:
						c.stop("non-scalar scan update")
					}
				}
			case *ir.IndexAssignStmt:
				i := c.gridSlot(s, x.Target.Collection, false)
				if s[i].v.imageError != 0 {
					c.stop("unexpected image update")
				}
			case *ir.ForStmt:
				local, ok := x.Init.(*ir.LetStmt)
				update, post := x.Post.(*ir.AssignStmt)
				if !ok || !integer("0")(local.Value) && !integer("1")(local.Value) || len(local.Bindings) > 1 || local.Name == init.Name || s.find(local.Name) >= 0 || !post || len(update.Targets) > 1 || update.Name != local.Name {
					c.stop("expected independent inner scan")
				}
				inspect(x.Body, false)
			case *ir.IfStmt:
				inspect(x.Then, false)
				inspect(x.Else, false)
			case *ir.ExprStmt:
				if call, ok := x.Expr.(*ir.StringsCallExpr); ok && top && call.Kind == types.StringsCallAppend {
					cell, ok := call.Args[1].(*ir.IndexExpr)
					if !ok || cell.Collection.Type() != ast.StringType {
						c.stop("expected a single byte from string indexing in scan")
					}
					bytesPerStep[c.builderIndex(s, call.Args[0])]++
					continue
				}
				call, ok := x.Expr.(*ir.CallExpr)
				if !ok || !batchFunction(c.functions[call.Callee]) {
					c.stop("unsupported scan effect")
				}
			case *ir.PrintStmt, *ir.AssertStmt, *ir.ReturnStmt, *ir.HTTPJSONStmt:
			default:
				c.stop("unsupported scan body")
			}
		}
	}
	inspect(t.Body, true)
	c.split = true
	head := append(slices.Clone(s), c.local(s, init))
	// A previous iteration may have changed a local buffer even if its
	// element interval stayed the same. Forget whole-vector equality
	// before checking the arbitrary iteration.
	for i, b := range head {
		if g := b.v.grid; g != nil && !b.v.device && g.op != "table" {
			fresh := *g
			head[i].v.grid = &fresh
		}
	}
	end := c.eval(s, cond.Right)
	var measure ir.Expr
	check := func(env scope) {
		for _, cl := range t.Contracts {
			c.Pos = cl.Pos
			if cl.Kind == "decreases" {
				measure = cl.Condition
				continue
			}
			if cl.Kind != "invariant" || c.eval(env, cl.Condition).lo != 1 {
				c.stop("unproved scan invariant")
			}
		}
	}
	check(head)
	// A scan starts at zero or one and advances by one. Each top-level
	// string index appends one byte. Bound every intermediate and final
	// length, forgetting any known prefix. The body still proves the indices.
	for i, width := range bytesPerStep {
		old := *head[i].v.builder
		growth := c.math(s, "*", point(max(0, end.hi)), point(width))
		size := c.math(s, "+", value{lo: old.lo, hi: old.hi}, value{hi: growth.hi})
		if size.hi > 1<<60 {
			c.stop("builder capacity limit")
		}
		head[i].v.builder = &size
	}
	diff, ok := measure.(*ir.BinaryExpr)
	if !ok || diff.Operator != "-" || !named(diff.Right, init.Name) {
		c.stop("expected decreasing scan distance")
	}
	if _, literal := diff.Left.(*ir.IntLiteral); !literal {
		c.stop("expected constant scan limit")
	}
	for i, typ := range changes {
		head[i].v = c.domain(typ, 0)
	}
	head[len(s)].v.hi = max(head[len(s)].v.lo, end.hi)
	for _, cl := range t.Contracts {
		if cl.Kind == "invariant" && !c.assume(head, cl.Condition, true) {
			c.stop("invalid scan invariant")
		}
	}
	for {
		c.charge(len(head))
		next := slices.Clone(head)
		if !c.assume(next, t.Condition, true) {
			break
		}
		if c.eval(next, measure).lo < 0 {
			c.stop("negative scan measure")
		}
		if text != "" {
			if c.indices == nil {
				c.indices = map[string]string{}
			}
			c.indices[init.Name] = text
		}
		live := c.block(next, t.Body)
		delete(c.indices, init.Name)
		if !live {
			break
		}
		c.assign(next, step)
		check(next)
		stable := true
		for i := range s {
			a, b := head[i].v, next[i].v
			if a.grid != b.grid {
				joined := c.gridJoin(a, b)
				if joined.grid.elem != a.grid.elem {
					stable = false
				}
				head[i].v = joined
			} else if a.native != b.native || a.mem != b.mem || a.ref != b.ref || a.dict != b.dict ||
				(a.builder != b.builder && bytesPerStep[i] == 0) || a.fields != b.fields ||
				a.device != b.device || a.pending != b.pending || head[i].name == "$responded" && a != b {
				c.stop("unsupported state change in scan")
			}
		}
		if stable {
			break
		}
	}
	copy(s, head)
	return true
}

func (c *checker) gridJoin(a, b value) value {
	x, y := a.grid, b.grid
	if x == nil || y == nil || a.device || b.device || x.op == "table" || y.op == "table" || x.length() != y.length() || a.imageError != 0 || b.imageError != 0 {
		c.stop("conditional grid change")
	}
	return value{grid: &grid{op: "union", w: x.length(), h: 1, elem: join(x.elem, y.elem)}}
}

func (c *checker) gridWrite(s scope, x *ir.IndexAssignStmt) bool {
	g := c.readGrid(s, x.Target.Collection, false)
	if g == nil {
		return false
	}
	slot := c.gridSlot(s, x.Target.Collection, false)
	idx := c.eval(s, x.Target.Index)
	if x.Operator != "" || idx.lo < 0 || idx.hi >= g.length() || s[slot].v.imageError != 0 {
		c.stop("unproved grid write")
	}
	elem := join(g.elem, c.eval(s, x.Value))
	s[slot].v.grid = &grid{op: "update", w: g.length(), h: 1, elem: elem}
	return true
}
