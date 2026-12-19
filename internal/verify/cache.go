package verify

import (
	"github.com/claudioscheer/trux/internal/ir"
	"github.com/claudioscheer/trux/internal/types"
)

type cacheProof struct {
	start, rows, base string
	width             int64
	stored            map[*batchBuffer]bool
	written           map[*batchBuffer]bool
}

func (b *batch) stamp(stmt ir.Stmt, index int) {
	x, ok := stmt.(*ir.GPUStreamStmt)
	if !ok || x.Kind != types.GPUCallRecord {
		b.stop("expected generation timing event")
	}
	b.streamStep(x, index)
}

func (b *batch) timing(stmt ir.Stmt) {
	// Timing output may only inspect event durations and the step count.
	var inspect func(ir.Expr)
	inspect = func(expr ir.Expr) {
		switch x := expr.(type) {
		case *ir.GPUElapsedExpr, *ir.StringLiteral, *ir.IntLiteral:
		case *ir.IdentExpr:
			if x.Name != b.env[3].name && x.Name != b.env[5].name {
				b.stop("unexpected timing input")
			}
		case *ir.UnaryExpr:
			inspect(x.Operand)
		case *ir.BinaryExpr:
			inspect(x.Left)
			inspect(x.Right)
		default:
			b.stop("invalid timer expression")
		}
	}
	var walk func([]ir.Stmt)
	walk = func(body []ir.Stmt) {
		for _, stmt := range body {
			switch x := stmt.(type) {
			case *ir.IfStmt:
				inspect(x.Condition)
				walk(x.Then)
				walk(x.Else)
			case *ir.PrintStmt:
				for _, e := range x.Args {
					inspect(e)
				}
			default:
				b.stop("expected generation timings")
			}
		}
	}
	body := []ir.Stmt{stmt}
	walk(body)
	b.block(b.env, body)
}

// Check start=0 for prefill and after every window shift. Otherwise
// start is the old length, so the suffix contains exactly the new token.
func (b *batch) cachedLoop(loop *ir.ForStmt, choose *ir.GPULaunchStmt, advance *ir.IfStmt, step string, setup []ir.Stmt, vocab int64) {
	body := loop.Body
	length := b.env[0].name
	if len(setup) == 0 {
		b.stop("missing cache setup")
	}
	start := localName(setup[len(setup)-1], integer("0"))
	rows := localName(body[0], binary(variable(length), "-", variable(start)))
	if start == "" || rows == "" || b.env.find(rows) >= 0 || !named(choose.Args[7], rows) ||
		!assignment(body[len(body)-2], start, integer("0")) || !assignment(advance.Then[0], start, variable(length)) {
		b.stop("invalid cache window update")
	}
	b.env[b.env.find(start)].v = value{hi: b.rows - 1}
	b.env = append(b.env, binding{rows, value{lo: 1, hi: b.rows}})
	c := &cacheProof{start: start, rows: rows, stored: map[*batchBuffer]bool{}}
	b.cache = c
	mark, ok := body[len(body)-3].(*ir.IfStmt)
	if !ok || !binary(variable(step), "==", integer("0"))(mark.Condition) || len(mark.Else) != 0 || len(mark.Then) != 1 {
		b.stop("record prefill after the first step")
	}
	b.stamp(mark.Then[0], 1)

	// Layer blocks use disjoint ranges of a single key or value workspace.
	// Unroll fixed layers and check each read follows its suffix write.
	for _, stmt := range body[1 : len(body)-5] {
		if f, ok := stmt.(*ir.ForStmt); ok {
			layer, bound, valid := counted(f)
			if !valid || b.env.find(layer) >= 0 || b.env.find(bound) < 0 || len(f.Body) < 2 || c.width == 0 {
				b.stop("invalid cache layer loop")
			}
			n := b.env[b.env.find(bound)].v
			if n.lo != n.hi || n.lo < 1 || n.hi > 64 {
				b.stop("invalid cache layer count")
			}
			base := localName(f.Body[0], binary(binary(variable(layer), "*", b.constantPattern(b.rows)), "*", b.constantPattern(c.width)))
			if base == "" || base == layer || b.env.find(base) >= 0 || len(c.stored) != 0 {
				b.stop("invalid cache layer stride")
			}
			c.base = base
			for i := int64(0); i < n.lo; i++ {
				c.written = map[*batchBuffer]bool{}
				b.env = append(b.env, binding{layer, point(i)}, binding{base, point(i * b.rows * c.width)})
				for _, part := range f.Body[1:] {
					if _, ok := part.(*ir.GPULaunchStmt); !ok {
						b.stop("expected cache layer launch")
					}
				}
				b.sequence(f.Body[1:])
				b.env = b.env[:len(b.env)-2]
				if len(c.written) != 2 {
					b.stop("expected separate key and value caches")
				}
			}
			c.base = ""
		} else {
			if _, ok := stmt.(*ir.GPULaunchStmt); !ok {
				b.stop("expected generation launch")
			}
			b.sequence([]ir.Stmt{stmt})
		}
	}
	if len(c.stored) != 2 || c.stored[b.buffer(choose.Args[0], true)] {
		b.stop("missing cache projections")
	}
	b.capture(body[len(body)-5], choose.Args[0], step, vocab)
}

func (b *batch) constantPattern(n int64) pattern {
	return func(e ir.Expr) bool {
		x, p := b.monomial(e)
		return p == 0 && x == n
	}
}

func (b *batch) capture(stmt ir.Stmt, logits ir.Expr, step string, vocab int64) {
	cond, ok := stmt.(*ir.IfStmt)
	if !ok || !named(cond.Condition, b.env[5].name) || len(cond.Then) != 2 || len(cond.Else) != 0 {
		b.stop("expected optional validation trace")
	}
	_, sync := cond.Then[0].(*ir.GPUSyncStmt)
	copy, ok := cond.Then[1].(*ir.GPUCopyStmt)
	if !sync || !ok || copy.Kind != types.GPUCallCopyToHost {
		b.stop("synchronize before capturing logits")
	}
	from, ok := copy.First.(*ir.GPUViewExpr)
	dst, slice := copy.Second.(*ir.SliceExpr)
	width := b.constantPattern(vocab)
	rows := variable(b.cache.rows)
	times := func(i pattern) pattern { return binary(i, "*", width) }
	if !ok || !slice || b.buffer(from.Buffer, true) != b.buffer(logits, true) ||
		!times(binary(rows, "-", integer("1")))(from.Start) || !times(rows)(from.End) ||
		!named(dst.Collection, b.env[4].name) || !times(variable(step))(dst.Start) ||
		!times(binary(variable(step), "+", integer("1")))(dst.End) {
		b.stop("expected last logit row in trace")
	}
	trace := b.buffer(dst.Collection, false)
	if trace.capacity < b.env[3].v.hi*vocab {
		b.stop("short cached trace")
	}
	v := b.buffer(logits, true).elem
	trace.writes = &v
}

// Strip a view only after proving its exact offset and coverage. The
// ordinary layer rules can then bound the computation at maximum length.
func (b *batch) cacheArgs(op string, original []ir.Expr) []ir.Expr {
	c := b.cache
	args := append([]ir.Expr(nil), original...)
	start, end := variable(c.start), variable(b.env[0].name)
	view := func(i int) *ir.GPUViewExpr {
		x, ok := args[i].(*ir.GPUViewExpr)
		if !ok {
			b.stop("expected cache view")
		}
		args[i] = x.Buffer
		return x
	}
	for _, arg := range args {
		if id, ok := arg.(*ir.IdentExpr); ok && c.stored[b.buffers[id.Name]] {
			b.stop("cache access requires a layer view")
		}
	}
	if op == "embedding" {
		w, p := b.monomial(args[4])
		if p != 0 || w < 1 || w > 1<<16 || c.width != 0 {
			b.stop("expected one embedding width")
		}
		c.width = w
		tokens, positions := view(0), view(2)
		if !start(tokens.Start) || !end(tokens.End) || !binary(start, "*", b.constantPattern(w))(positions.Start) || !binary(end, "*", b.constantPattern(w))(positions.End) {
			b.stop("invalid suffix embedding")
		}
		return args
	}
	read := false
	switch op {
	case "projection":
		if _, ok := args[3].(*ir.GPUViewExpr); !ok {
			return args
		}
		if !b.constantPattern(c.width)(args[5]) {
			b.stop("wrong cache projection width")
		}
	case "cachedScores", "cachedSoftmax", "cachedWeighted":
		idx := 3
		if op == "cachedSoftmax" {
			idx = 1
		}
		if !end(args[idx]) || !named(args[len(args)-1], c.rows) {
			b.stop("invalid cached attention length")
		}
		if op == "cachedSoftmax" {
			return args
		}
		if !b.constantPattern(c.width)(args[5]) {
			b.stop("wrong cached attention width")
		}
		read = true
	case "normalizeRows", "residual":
		return args
	default:
		b.stop("unexpected cached layer")
	}
	if c.base == "" {
		b.stop("cache access outside layer")
	}
	i := 3
	if read {
		i = 1
	}
	x := view(i)
	buf := b.buffer(x.Buffer, true)
	base := variable(c.base)
	width := b.constantPattern(c.width)
	offset := func(j pattern) pattern { return binary(base, "+", binary(j, "*", width)) }
	if !offset(end)(x.End) || b.env[b.env.find(c.base)].v.lo+b.rows*c.width > buf.capacity {
		b.stop("invalid cache extent")
	}
	if read {
		if !base(x.Start) || !c.written[buf] {
			b.stop("read of incomplete cache")
		}
	} else {
		if !offset(start)(x.Start) || c.written[buf] || !c.stored[buf] && buf.writes != nil {
			b.stop("invalid cache suffix write")
		}
		c.written[buf], c.stored[buf] = true, true
	}
	return args
}
