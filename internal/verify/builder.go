package verify

import (
	"github.com/claudioscheer/trux/internal/ir"
	"github.com/claudioscheer/trux/internal/types"
)

func (c *checker) builderIndex(s scope, e ir.Expr) int {
	id, ok := e.(*ir.IdentExpr)
	if !ok || s.find(id.Name) < 0 || s[s.find(id.Name)].v.builder == nil {
		c.stop("expected an unaliased local builder")
	}
	return s.find(id.Name)
}

func (c *checker) builderResult(s scope, x *ir.StringsCallExpr) value {
	if x.Kind != types.StringsCallBuild && x.Kind != types.StringsCallLen {
		c.stop("unsupported builder operation")
	}
	size := *s[c.builderIndex(s, x.Args[0])].v.builder
	if x.Kind == types.StringsCallLen {
		return size
	}
	if size.knownText {
		return literalText(size.text)
	}
	return value{lo: size.lo, hi: size.hi, byteCount: &size}
}

// A single literal append in a canonical counted loop adds exactly
// width*i bytes after i iterations. Since growth is monotone, proving
// the final length fits suffices for all intermediate lengths.
func (c *checker) appendLoop(s scope, t *ir.ForStmt) bool {
	init, ok := t.Init.(*ir.LetStmt)
	if !ok || len(t.Body) != 1 || len(t.Contracts) != 0 {
		return false
	}
	cond, ok := t.Condition.(*ir.BinaryExpr)
	if !ok || cond.Operator != "<" {
		return false
	}
	i, ok := cond.Left.(*ir.IdentExpr)
	if !ok || i.Name != init.Name || !s[len(s)-1].v.same(point(0)) {
		return false
	}
	bound, ok := cond.Right.(*ir.IdentExpr)
	if !ok || bound.Name == i.Name {
		return false
	}
	post, ok := t.Post.(*ir.AssignStmt)
	if !ok || post.Name != i.Name || len(post.Targets) > 1 || !unitStep(post, "+") {
		return false
	}
	stmt, ok := t.Body[0].(*ir.ExprStmt)
	if !ok {
		return false
	}
	call, ok := stmt.Expr.(*ir.StringsCallExpr)
	if !ok || call.Kind != types.StringsCallAppend {
		return false
	}
	text, ok := call.Args[1].(*ir.StringLiteral)
	if !ok {
		return false
	}
	slot := c.builderIndex(s, call.Args[0])
	count := c.eval(s, bound)
	if count.lo < 0 {
		c.stop("negative builder loop bound")
	}
	delta := c.math(s, "*", count, point(int64(len(text.Value))))
	old := *s[slot].v.builder
	if !old.same(point(0)) {
		delta = c.math(s, "+", old, delta)
	}
	if delta.hi > 1<<60 {
		c.stop("builder capacity limit")
	}
	s[slot].v.builder = &delta
	return true
}

func (c *checker) builderChange(s scope, x *ir.StringsCallExpr) bool {
	switch x.Kind {
	case types.StringsCallAppend, types.StringsCallReset:
		i := c.builderIndex(s, x.Args[0])
		size := point(0)
		if x.Kind == types.StringsCallAppend {
			str := c.eval(s, x.Args[1])
			old := *s[i].v.builder
			size = c.math(s, "+", point(old.lo), value{lo: str.lo, hi: str.hi})
			if old.lo != old.hi {
				size = c.math(s, "+", value{lo: old.lo, hi: old.hi}, value{lo: str.lo, hi: str.hi})
			}
			if str.knownText && (old.knownText || old.hi == 0) {
				c.charge(len(old.text) + len(str.text))
				size = literalText(old.text + str.text)
			}
			if size.hi > 1<<60 {
				c.stop("builder capacity limit")
			}
		}
		s[i].v.builder = &size
		return true
	}
	return false
}
