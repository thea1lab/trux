package verify

import (
	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
	"github.com/claudioscheer/trux/internal/types"
)

// A sequence consists of n rows. A causal matrix has one triangle of
// size n per head, with no permission to read its upper triangle.
type batchBuffer struct {
	capacity, cols, heads int64
	device                bool
	elem                  value
	writes                *value
}
type batch struct {
	cache *cacheProof
	*checker
	env      scope
	buffers  map[string]*batchBuffer
	borrowed map[string]bool
	rows     int64
	pending  bool
}

func batchFunction(f *ir.Func) bool {
	if generationFunction(f) {
		return true
	}
	if f == nil || f.Kernel || len(f.Params) < 3 || f.Params[0].Type != ast.IntType || f.ReturnType != ast.IntType {
		return false
	}
	for i, p := range f.Params {
		if p.Mutable != (i > 1) {
			return false
		}
		if i == 0 {
			continue
		}
		t, ok := p.Type.(*ast.SliceType)
		if !ok || i == 1 && t.Elem != ast.IntType || i > 1 && t.Elem != ast.FloatType {
			return false
		}
	}
	return true
}
func (c *checker) proveBatch() {
	f := c.fn
	if mountGuard(c.functions["main"]) == nil || c.roles[f.Name] != 0 || len(f.Body) < 2 {
		c.stop("expected guarded batch")
	}
	generation := generationFunction(f)
	b := batch{checker: c, buffers: map[string]*batchBuffer{}, borrowed: map[string]bool{}}
	for i, p := range f.Params {
		v := c.domain(ast.IntType, 1)
		if generation && i == 5 {
			v = value{hi: 1}
		} else if i > 0 && !(generation && i == 3) {
			t := p.Type.(*ast.SliceType)
			v = value{grid: &grid{op: "table", w: int64(c.tableLength(p.Name)), h: 1, elem: c.domain(t.Elem, 0)}}
		}
		b.env = append(b.env, binding{p.Name, v})
	}
	for _, cl := range f.Contracts {
		if cl.Kind == "requires" {
			if !c.assume(b.env, cl.Condition, true) {
				c.stop("inconsistent batch precondition")
			}
		} else if !binary(variable("result"), "==", integer("0"))(cl.Condition) {
			c.stop("expected zero batch status")
		}
	}
	for _, cl := range f.Contracts {
		if cl.Kind == "requires" && c.eval(b.env, cl.Condition).lo != 1 {
			c.stop("unproved batch domain")
		}
	}
	n := b.env[0].v
	if n.lo < 1 || n.hi > 1024 {
		c.stop("expected bounded row count")
	}
	b.rows = n.hi
	for i, p := range f.Params[1:] {
		if generation && (i == 2 || i == 4) {
			continue
		}
		g := b.env[i+1].v.grid
		buf := &batchBuffer{capacity: g.length()}
		if i == 0 {
			if !g.covers(b.rows) {
				c.stop("short token input")
			}
			buf.cols = 1
			buf.elem = g.elem
		}
		b.buffers[p.Name] = buf
	}
	if generation {
		b.generation(f.Body[:len(f.Body)-1])
	} else {
		b.sequence(f.Body[:len(f.Body)-1])
	}
	ret, ok := f.Body[len(f.Body)-1].(*ir.ReturnStmt)
	if !ok || !integer("0")(ret.Value) || b.pending {
		c.stop("unfinished batch")
	}
	if c.batches == nil {
		c.batches = map[string]map[int]value{}
	}
	changes := map[int]value{}
	for i, p := range f.Params {
		if i < 2 || generation && (i == 3 || i == 5) {
			continue
		}
		buf := b.buffers[p.Name]
		if buf.writes == nil {
			c.stop("missing batch output")
		}
		changes[i] = *buf.writes
	}
	c.batches[f.Name] = changes
}

func (c *checker) batchCall(s scope, x *ir.CallExpr, f *ir.Func) value {
	if c.fn.Name != "main" && c.roles[c.fn.Name] != route || c.check(f.Name).Status != "proven" || c.batches[f.Name] == nil {
		c.stop("unproven batch or invalid entry context")
	}
	args := scope{{f.Params[0].Name, c.eval(s, x.Args[0])}}
	slots := map[int]int{}
	for i, a := range x.Args[1:] {
		if (i == 2 || i == 4) && generationFunction(f) {
			args = append(args, binding{f.Params[i+1].Name, c.eval(s, a)})
			continue
		}
		slot := c.gridSlot(s, a, false)
		if slots[slot] != 0 || slot < len(c.fn.Params) || s[slot].v.imageError != 0 {
			c.stop("expected disjoint local batch buffers")
		}
		slots[slot] = i + 1
		args = append(args, binding{f.Params[i+1].Name, s[slot].v})
	}
	for _, cl := range f.Contracts {
		if cl.Kind == "requires" && c.eval(args, cl.Condition).lo != 1 {
			c.stop("unproved batch precondition for " + f.Name)
		}
	}
	for slot, i := range slots {
		if i > 1 {
			g := s[slot].v.grid
			s[slot].v.grid = &grid{op: "batch", w: g.length(), h: 1, elem: join(g.elem, c.batches[f.Name][i])}
		}
	}
	return point(0)
}

func (b *batch) sequence(stmts []ir.Stmt) {
	for _, stmt := range stmts {
		b.charge(1)
		switch x := stmt.(type) {
		case *ir.LetStmt:
			b.Pos = x.Pos
			if len(x.Bindings) > 1 || b.env.find(x.Name) >= 0 || x.Name == "_" {
				b.stop("expected fresh batch binding")
			}
			var v value
			switch e := x.Value.(type) {
			case *ir.IntLiteral:
				v = b.eval(b.env, e)
			case *ir.GPUNameExpr:
				switch e.Kind {
				case types.GPUCallScalar:
					t := b.tensor(e)
					if t.Kind != "scale" || t.Count != 1 {
						b.stop("expected checked scale")
					}
					v = tensorRange(t)
				case types.GPUCallBorrowFloat, types.GPUCallBorrowInt:
					name, ok := e.Name.(*ir.StringLiteral)
					if !ok || b.borrowed[name.Value] {
						b.stop("duplicate workspace alias")
					}
					b.borrowed[name.Value] = true
					n := b.workspaceSize(e.Name, e.Kind == types.GPUCallBorrowInt)
					b.buffers[x.Name] = &batchBuffer{capacity: int64(n), device: true}
				default:
					b.stop("invalid batch tensor")
				}
			default:
				b.stop("unsupported batch binding")
			}
			b.env = append(b.env, binding{x.Name, v})
		case *ir.ForStmt:
			id, name, ok := counted(x)
			if !ok || b.env.find(id) >= 0 || b.env.find(name) < 0 {
				b.stop("invalid layer loop")
			}
			n := b.env[b.env.find(name)].v
			if n.lo != n.hi || n.lo < 1 || n.hi > 64 {
				b.stop("unbounded layer count")
			}
			for i := int64(0); i < n.lo; i++ {
				size := len(b.env)
				b.env = append(b.env, binding{id, point(i)})
				b.sequence(x.Body)
				if len(b.env) != size+1 {
					b.stop("layer-local declarations unsupported")
				}
				b.env = b.env[:size]
			}
		case *ir.ExprStmt:
			b.Pos = x.Pos
			call, ok := x.Expr.(*ir.CallExpr)
			if !ok || len(call.Args) < 2 || b.pending {
				b.stop("expected synchronous tensor call")
			}
			b.layer(false, call.Callee, call.Args[0], call.Args[1:])
		case *ir.GPULaunchStmt:
			b.Pos = x.Pos
			if x.Axes != 1 {
				b.stop("expected one-dimensional launch")
			}
			b.layer(true, x.KernelName, x.Dims[0], x.Args)
			b.pending = true
		case *ir.GPUSyncStmt:
			b.pending = false
		case *ir.GPUCopyStmt:
			b.Pos = x.Pos
			if b.pending {
				b.stop("synchronize before transfer")
			}
			if x.Kind == types.GPUCallCopyToDevice {
				src := b.prefix(x.First, 1)
				dst := b.buffer(x.Second, true)
				if src.cols != 1 || src != b.buffers[b.env[1].name] {
					b.stop("expected token prefix")
				}
				b.put(dst, 1, 0, src.elem)
			} else if x.Kind == types.GPUCallCopyToHost {
				src := b.buffer(x.First, true)
				if src.cols < 1 || src.heads != 0 {
					b.stop("incomplete device output")
				}
				b.put(b.prefix(x.Second, src.cols), src.cols, 0, src.elem)
			} else {
				b.stop("unexpected transfer")
			}
		default:
			b.stop("unexpected batch effect")
		}
	}
}
func (b *batch) buffer(e ir.Expr, device bool) *batchBuffer {
	id, ok := e.(*ir.IdentExpr)
	if !ok || b.buffers[id.Name] == nil || b.buffers[id.Name].device != device {
		b.stop("expected named batch buffer")
	}
	return b.buffers[id.Name]
}
func (b *batch) prefix(e ir.Expr, width int64) *batchBuffer {
	x, ok := e.(*ir.SliceExpr)
	if !ok || !integer("0")(x.Start) {
		b.stop("expected batch prefix")
	}
	b.extent(x.End, width, 1)
	return b.buffer(x.Collection, false)
}

// Multiplication of nonnegative integer constants and n yields a
// monomial. Compare its coefficient and degree, checking all partial products.
func (b *batch) monomial(e ir.Expr) (int64, int) {
	rows := b.env[0].name
	if b.cache != nil {
		rows = b.cache.rows
	}
	if named(e, rows) {
		return 1, 1
	}
	if x, ok := e.(*ir.BinaryExpr); ok && x.Operator == "*" {
		a, p := b.monomial(x.Left)
		c, q := b.monomial(x.Right)
		if a*c > 1<<30 || p+q > 2 {
			b.stop("oversized batch product")
		}
		return a * c, p + q
	}
	if !plainID(e) {
		if _, ok := e.(*ir.IntLiteral); !ok {
			b.stop("invalid dimension")
		}
	}
	n := b.eval(b.env, e)
	if n.lo != n.hi || n.lo < 0 || n.hi > 1<<30 {
		b.stop("invalid batch dimension")
	}
	return n.lo, 0
}
func (b *batch) extent(e ir.Expr, scale int64, power int) {
	a, p := b.monomial(e)
	if p != power || a != scale || a < 1 {
		b.stop("launch does not cover the specified tensor")
	}
}
func (b *batch) put(dst *batchBuffer, cols, heads int64, v value) {
	count := b.rows * cols
	if heads != 0 {
		count = b.rows * b.rows * heads
	}
	if count < 1 || count > dst.capacity || count > 1<<30 {
		b.stop("insufficient output capacity")
	}
	dst.cols, dst.heads, dst.elem = cols, heads, v
	if dst.writes != nil {
		v = join(v, *dst.writes)
	}
	dst.writes = &v
}

func (b *batch) layer(device bool, name string, lanes ir.Expr, args []ir.Expr) {
	f := b.functions[name]
	op := attentionOp(f)
	if op == "" || f.Kernel != device || len(args)+1 != len(f.Params) || b.check(name).Status != "proven" {
		b.stop("unproven attention operator")
	}
	if b.cache != nil {
		args = b.cacheArgs(op, args)
	} else if op == "cachedScores" || op == "cachedWeighted" || op == "cachedSoftmax" || op == "cachedToken" {
		b.stop("cached attention requires an initialized prefix")
	}
	dst := b.buffer(args[outputPosition(op)], device)
	dim := func(i int) int64 {
		n, p := b.monomial(args[i])
		if p != 0 || n < 1 || n > 1<<16 {
			b.stop("invalid layer dimension")
		}
		return n
	}
	scalar := func(i int) value {
		if !plainID(args[i]) {
			b.stop("expected named scale")
		}
		v := b.eval(b.env, args[i])
		if v.lo < rank(1e-6) || v.hi > rank(1) {
			b.stop("expected positive bounded scale")
		}
		return v
	}
	matrix := func(i int, width int64) value {
		src := b.buffer(args[i], device)
		if src == dst || src.cols != width || src.heads != 0 {
			b.stop("uninitialized or aliased input matrix")
		}
		return src.elem
	}
	table := func(i int, base, size int64) value {
		kind := types.GPUCallHostFloats
		if device {
			kind = types.GPUCallFloats
		}
		t := b.tensor(gpuArg(b.checker, args[i], kind))
		if t.Kind != "weight" || base < 0 || base+size > t.Count {
			b.stop("unproved weight range")
		}
		return tensorRange(t)
	}
	constant := func(i int) int64 {
		a, p := b.monomial(args[i])
		if p != 0 {
			b.stop("expected fixed offset")
		}
		return a
	}
	mul := func(a, c value) value { return b.floatOp("*", a, c) }
	add := func(a, c value) value { return b.floatOp("+", a, c) }
	sum := func(a value, n int64) value { return floatSum(b.checker, a, n) }
	switch op {
	case "embedding":
		w := dim(4)
		b.extent(lanes, w, 1)
		tokens := matrix(0, 1)
		if tokens.lo < 0 || tokens.hi >= 1<<30 {
			b.stop("invalid token domain")
		}
		b.put(dst, w, 0, add(table(1, 0, (tokens.hi+1)*w), table(2, 0, b.rows*w)))
	case "normalizeRows":
		w, offset := dim(4), constant(5)
		b.extent(lanes, 1, 1)
		input := matrix(0, w)
		invWidth, eps := scalar(6), scalar(7)
		delta := b.floatOp("-", input, mul(sum(input, w), invWidth))
		squares := mul(delta, delta)
		squares.lo = 0
		// The sum of squares is nonnegative and eps >= 1e-6.
		// The reciprocal square root is positive and below 1024.
		add(mul(sum(squares, w), invWidth), eps)
		scale := value{hi: rank(1024)}
		b.put(dst, w, 0, add(mul(mul(delta, scale), table(1, offset, w)), table(2, offset, w)))
	case "projection", "residual":
		in, out := dim(4), dim(5)
		b.extent(lanes, out, 1)
		term := mul(matrix(0, in), table(1, constant(6), in*out))
		result := sum(join(term, table(2, constant(7), out)), in+1)
		if op == "projection" {
			switch constant(8) {
			case 0:
			case 1:
				result.lo = 0
			default:
				b.stop("invalid activation")
			}
		} else {
			if dst.cols != out || dst.heads != 0 {
				b.stop("uninitialized residual")
			}
			result = add(dst.elem, result)
		}
		b.put(dst, out, 0, result)
	case "causalScores", "weightedRows", "cachedScores", "cachedWeighted":
		if b.cache == nil {
			b.extent(args[3], 1, 1)
		}
		heads, w := dim(4), dim(5)
		if w%heads != 0 || heads*b.rows*b.rows > 1<<30 {
			b.stop("invalid attention heads")
		}
		if op == "causalScores" || op == "cachedScores" {
			if op == "cachedScores" {
				product, ok := lanes.(*ir.BinaryExpr)
				if !ok || product.Operator != "*" || !named(product.Right, b.env[0].name) {
					b.stop("expected one score per active query and key")
				}
				b.extent(product.Left, heads, 1)
			} else {
				b.extent(lanes, heads, 2)
			}
			dots := sum(mul(matrix(0, w), matrix(1, w)), w/heads)
			b.put(dst, 0, heads, mul(dots, scalar(6)))
		} else {
			b.extent(lanes, w, 1)
			src := b.buffer(args[0], device)
			if src == dst || src.heads != heads || src.elem.lo < 0 || src.elem.hi > rank(1) {
				b.stop("expected causal probabilities")
			}
			b.put(dst, w, 0, sum(mul(src.elem, matrix(1, w)), b.rows))
		}
	case "causalSoftmax", "cachedSoftmax":
		if b.cache == nil {
			b.extent(args[1], 1, 1)
		}
		b.extent(lanes, dst.heads, 1)
		// Each prefix contains its maximum. One exponential is exactly
		// exp(0)=1, the others lie in [0,1]. Thus sum >= 1 and inv <= 1.
		b.floatOp("-", dst.elem, dst.elem)
		b.put(dst, 0, dst.heads, value{hi: rank(1)})
	default:
		b.stop("unknown attention rule")
	}
}
