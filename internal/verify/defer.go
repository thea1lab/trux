package verify

import (
	"slices"

	"github.com/claudioscheer/trux/internal/ir"
	"github.com/claudioscheer/trux/internal/token"
)

type deferredEntry struct {
	pos         token.Position
	action      ir.Stmt
	args        []ir.Expr
	vals        []value
	conditional bool
}

func (c *checker) pushDefer(s scope, t *ir.DeferStmt) {
	vals := make([]value, len(t.Args))
	for i, arg := range t.Args {
		vals[i] = c.eval(s, arg)
	}
	c.defers = append(c.defers, deferredEntry{
		pos:    t.Pos,
		action: t.Action,
		args:   t.Args,
		vals:   vals,
	})
}

func (c *checker) mergeDefers(base []deferredEntry, branches [][]deferredEntry) {
	if len(branches) == 0 {
		c.defers = base
		return
	}
	if len(branches) == 1 {
		c.defers = branches[0]
		return
	}
	merged := slices.Clone(base)
	for _, b := range branches {
		for _, entry := range b[len(base):] {
			entry.conditional = true
			merged = append(merged, entry)
		}
	}
	c.defers = merged
}

func (c *checker) runDefers(s scope) {
	if len(c.defers) == 0 {
		return
	}
	stack := slices.Clone(c.defers)
	savedDefers := c.defers
	c.defers = nil
	defer func() { c.defers = savedDefers }()

	for i := len(stack) - 1; i >= 0; i-- {
		d := stack[i]
		if d.conditional {
			taken := slices.Clone(s)
			c.execDeferredEntry(taken, d)
			c.merge(s, slices.Clone(s), taken)
		} else {
			c.execDeferredEntry(s, d)
		}
	}
}

func (c *checker) execDeferredEntry(s scope, d deferredEntry) {
	savedVals := c.deferVals
	c.deferVals = d.vals
	defer func() { c.deferVals = savedVals }()

	c.Pos = d.pos
	action := rebindDeferTarget(d.action, d.args, c.functions)
	c.block(s, []ir.Stmt{action})
}

func rebindDeferTarget(action ir.Stmt, origArgs []ir.Expr, funcs map[string]*ir.Func) ir.Stmt {
	orig := func(e ir.Expr) ir.Expr {
		if d, ok := e.(*ir.DeferArgExpr); ok && d.Index >= 0 && d.Index < len(origArgs) {
			return origArgs[d.Index]
		}
		return e
	}
	switch s := action.(type) {
	case *ir.AppendStmt:
		cp := *s
		cp.List = orig(s.List)
		return &cp
	case *ir.ReserveStmt:
		cp := *s
		cp.List = orig(s.List)
		return &cp
	case *ir.DeleteStmt:
		cp := *s
		cp.Map = orig(s.Map)
		return &cp
	case *ir.GPUFreeStmt:
		cp := *s
		cp.Buffer = orig(s.Buffer)
		return &cp
	case *ir.ExprStmt:
		switch e := s.Expr.(type) {
		case *ir.ListRemoveExpr:
			cpE := *e
			cpE.List = orig(e.List)
			cpS := *s
			cpS.Expr = &cpE
			return &cpS
		case *ir.PopExpr:
			cpE := *e
			cpE.List = orig(e.List)
			cpS := *s
			cpS.Expr = &cpE
			return &cpS
		case *ir.CallExpr:
			if f := funcs[e.Callee]; f != nil && effectful(f) && len(e.Args) > 0 {
				cpArgs := slices.Clone(e.Args)
				cpArgs[0] = orig(cpArgs[0])
				cpE := *e
				cpE.Args = cpArgs
				cpS := *s
				cpS.Expr = &cpE
				return &cpS
			}
		}
	}
	return action
}
