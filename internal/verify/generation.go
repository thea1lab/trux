package verify

import (
	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
	"github.com/claudioscheer/trux/internal/types"
)

func generationFunction(f *ir.Func) bool {
	if f == nil || f.Kernel || len(f.Params) != 4 && len(f.Params) != 6 || f.ReturnType != ast.IntType {
		return false
	}
	for i, p := range f.Params {
		if p.Mutable != (i == 2 || i == 4) {
			return false
		}
		if i == 4 {
			if t, ok := p.Type.(*ast.SliceType); !ok || t.Elem != ast.FloatType {
				return false
			}
		} else if i == 5 {
			if p.Type != ast.BoolType {
				return false
			}
		} else if i == 0 || i == 3 {
			if p.Type != ast.IntType {
				return false
			}
		} else if t, ok := p.Type.(*ast.SliceType); !ok || t.Elem != ast.IntType {
			return false
		}
	}
	for _, stmt := range f.Body {
		if _, ok := stmt.(*ir.GPUCopyStmt); ok {
			return true
		}
	}
	return false
}

// Prove one iteration with a symbolic length. The only persistent input
// is the token prefix, whose domain and initialized length are inductive.
func (b *batch) generation(body []ir.Stmt) {
	require := func(ok bool, reason string) {
		if !ok {
			b.stop(reason)
		}
	}
	cached := len(b.fn.Params) == 6
	var timing, end ir.Stmt
	if cached {
		require(len(body) >= 7, "incomplete cached generation")
		// Remove the timer statements after checking their placement.
		end = body[len(body)-4]
		b.stamp(body[len(body)-6], 0)
		timing = body[len(body)-1]
		prefix := append([]ir.Stmt(nil), body[:len(body)-6]...)
		body = append(prefix, body[len(body)-5], body[len(body)-3], body[len(body)-2])
	}
	require(len(body) >= 4, "incomplete generation")
	setup := body[:len(body)-4]
	for _, stmt := range setup {
		_, ok := stmt.(*ir.LetStmt)
		require(ok, "expected generation bindings")
	}
	b.sequence(setup)
	upload, ok := body[len(setup)].(*ir.GPUCopyStmt)
	require(ok && upload.Kind == types.GPUCallCopyToDevice, "expected one prompt upload")
	b.sequence([]ir.Stmt{upload})
	tokens := b.buffer(upload.Second, true)
	loop, ok := body[len(setup)+1].(*ir.ForStmt)
	require(ok && len(loop.Body) >= 3, "expected generation loop")
	step, limit, ok := counted(loop)
	steps := b.env[3].v
	require(ok && b.env.find(step) < 0 && limit == b.env[3].name && steps.lo >= 1 && steps.hi <= 1<<30, "unbounded generation loop")
	length := b.env[0].name
	index, op, argc := len(loop.Body)-2, "greedyToken", 7
	if cached {
		require(len(loop.Body) >= 7, "incomplete cached loop")
		index, op, argc = len(loop.Body)-4, "cachedToken", 8
	}
	choose, ok := loop.Body[index].(*ir.GPULaunchStmt)
	require(ok && choose.Axes == 1 && integer("1")(choose.Dims[0]) && len(choose.Args) == argc, "expected a single greedy selection lane")
	require(attentionOp(b.functions[choose.KernelName]) == op && b.check(choose.KernelName).Status == "proven", "unproved greedy token selection")
	args := choose.Args
	out := b.buffer(args[2], true)
	require(named(args[3], length) && named(args[5], step) && b.buffer(args[1], true) == tokens && out != tokens && out.capacity >= steps.hi, "invalid token output or step")
	fixed := func(e ir.Expr) int64 {
		n, degree := b.monomial(e)
		require(degree == 0 && n > 0, "expected a fixed generation dimension")
		return n
	}
	capacity := fixed(args[6])
	vocab := fixed(args[4])
	require(capacity == b.rows && tokens.capacity >= capacity && tokens.elem.lo >= 0 && tokens.elem.hi < vocab, "invalid token window")
	advance, ok := loop.Body[len(loop.Body)-1].(*ir.IfStmt)
	require(ok && binary(variable(length), "<", func(e ir.Expr) bool { return fixed(e) == capacity })(advance.Condition) && len(advance.Else) == 0, "expected bounded context advance")
	updates := 1
	if cached {
		updates = 2
	}
	require(len(advance.Then) == updates && assignment(advance.Then[updates-1], length, binary(variable(length), "+", integer("1"))), "expected bounded context advance")

	// The new token may be any vocabulary member. Each iteration reads
	// only the active prefix, including after a full-window shift.
	tokens.elem = value{hi: vocab - 1}
	b.env[0].v = value{lo: 1, hi: capacity}
	b.env = append(b.env, binding{step, value{hi: steps.hi - 1}})
	if cached {
		b.cachedLoop(loop, choose, advance, step, setup, vocab)
	} else {
		network := loop.Body[:index]
		b.generationLayers(network)
		b.sequence(network)
	}
	logits := b.buffer(args[0], true)
	require(logits.cols == vocab && logits.heads == 0 && logits.writes != nil, "greedy selection needs initialized logits")
	_, ok = body[len(setup)+2].(*ir.GPUSyncStmt)
	require(ok, "synchronize before downloading tokens")
	b.pending = false
	download, ok := body[len(setup)+3].(*ir.GPUCopyStmt)
	require(ok && download.Kind == types.GPUCallCopyToHost && b.buffer(download.First, true) == out, "expected one token download")
	dst, ok := download.Second.(*ir.SliceExpr)
	require(ok && integer("0")(dst.Start) && named(dst.End, limit) && named(dst.Collection, b.env[2].name), "download the generated prefix")
	result := b.buffer(dst.Collection, false)
	require(result.capacity >= steps.hi, "short generated token output")
	v := value{hi: vocab - 1}
	result.writes = &v
	if cached {
		b.stamp(end, 2)
		b.timing(timing)
	}
}

func (b *batch) generationLayers(body []ir.Stmt) {
	for _, stmt := range body {
		switch x := stmt.(type) {
		case *ir.ForStmt:
			b.generationLayers(x.Body)
		case *ir.GPULaunchStmt:
			if attentionOp(b.functions[x.KernelName]) == "greedyToken" {
				b.stop("duplicate token selection")
			}
		default:
			b.stop("expected device layers without host transfers")
		}
	}
}
