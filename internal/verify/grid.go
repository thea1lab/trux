package verify

import (
	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
	"github.com/claudioscheer/trux/internal/types"
)

// A grid denotes a whole immutable vector. Interning the operator, dimensions
// and input versions proves equality pointwise across host/device transfers.
// Unrelated vectors never compare equal just because their intervals agree.
type grid struct {
	shape    [4]int64
	upload   *view
	op       string
	prefix   int64
	w, h     int64
	channels int64
	turns    int64
	a, b     *grid
	elem     value
}

func (g *grid) length() int64 { return g.w * g.h }

// Small expression patterns for exact IR matching. No algebraic rewriting
// of arithmetic is allowed since intermediate overflow matters.
type pattern func(ir.Expr) bool

func variable(name string) pattern { return func(e ir.Expr) bool { return named(e, name) } }
func integer(n string) pattern {
	return func(e ir.Expr) bool { x, ok := e.(*ir.IntLiteral); return ok && x.Value == n }
}
func binary(l pattern, op string, r pattern) pattern {
	return func(e ir.Expr) bool {
		x, ok := e.(*ir.BinaryExpr)
		return ok && x.Operator == op && l(x.Left) && r(x.Right)
	}
}
func at(name string, i pattern) pattern {
	return func(e ir.Expr) bool { x, ok := e.(*ir.IndexExpr); return ok && named(x.Collection, name) && i(x.Index) }
}
func offset(row pattern, width string, col pattern) pattern {
	return binary(binary(row, "*", variable(width)), "+", col)
}
func fresh(names ...string) bool {
	seen := map[string]bool{}
	for _, name := range names {
		if name == "" || name == "_" || seen[name] {
			return false
		}
		seen[name] = true
	}
	return true
}

func counted(t *ir.ForStmt) (string, string, bool) {
	start, ok := t.Init.(*ir.LetStmt)
	if !ok || len(start.Bindings) > 1 || !integer("0")(start.Value) || len(t.Contracts) != 0 {
		return "", "", false
	}
	cond, ok := t.Condition.(*ir.BinaryExpr)
	if !ok || cond.Operator != "<" || !named(cond.Left, start.Name) {
		return "", "", false
	}
	bound, ok := cond.Right.(*ir.IdentExpr)
	step, post := t.Post.(*ir.AssignStmt)
	if !ok || !fresh(start.Name, bound.Name) || !post || step.Name != start.Name || len(step.Targets) > 1 || !unitStep(step, "+") {
		return "", "", false
	}
	return start.Name, bound.Name, true
}

type plane struct{ row, col, width, height string }

func (p plane) index() pattern { return offset(variable(p.row), p.width, variable(p.col)) }
func (p plane) product(body []ir.Stmt, a, b, out string) bool {
	if len(body) != 3 || p.width != p.height {
		return false
	}
	sum, ok := body[0].(*ir.LetStmt)
	loop, isLoop := body[1].(*ir.ForStmt)
	store, writes := body[2].(*ir.IndexAssignStmt)
	if !ok || len(sum.Bindings) > 1 || !integer("0")(sum.Value) || !isLoop || len(loop.Body) != 1 || !writes {
		return false
	}
	k, n, ok := counted(loop)
	if !ok || n != p.width || !fresh(sum.Name, k, p.row, p.col, a, b, out, n) {
		return false
	}
	left := at(a, offset(variable(p.row), n, variable(k)))
	right := at(b, offset(variable(k), n, variable(p.col)))
	update, ok := loop.Body[0].(*ir.AssignStmt)
	return ok && len(update.Targets) <= 1 && update.Name == sum.Name && update.Operator == "" && binary(variable(sum.Name), "+", binary(left, "*", right))(update.Value) && store.Operator == "" && at(out, p.index())(store.Target) && named(store.Value, sum.Name)
}

// Border cells are copied. Only interior coordinates take the four
// neighbor offsets, so every load remains within [0,width*height).
func (p plane) stencil(body []ir.Stmt, in, out string) bool {
	if len(body) != 2 {
		return false
	}
	idx, ok := body[0].(*ir.LetStmt)
	branch, cond := body[1].(*ir.IfStmt)
	if !ok || len(idx.Bindings) > 1 || !p.index()(idx.Value) || !cond || len(branch.Then) != 1 || len(branch.Else) != 6 {
		return false
	}
	i, r, col := variable(idx.Name), variable(p.row), variable(p.col)
	one, zero := integer("1"), integer("0")
	edge := binary(binary(r, "==", zero), "||", binary(col, "==", zero))
	edge = binary(edge, "||", binary(r, "==", binary(variable(p.height), "-", one)))
	edge = binary(edge, "||", binary(col, "==", binary(variable(p.width), "-", one)))
	if !edge(branch.Condition) {
		return false
	}
	write := func(stmt ir.Stmt, expr pattern) bool {
		x, ok := stmt.(*ir.IndexAssignStmt)
		return ok && x.Operator == "" && at(out, i)(x.Target) && expr(x.Value)
	}
	sum, ok := branch.Else[0].(*ir.LetStmt)
	if !ok || len(sum.Bindings) > 1 || !fresh(idx.Name, sum.Name, p.row, p.col, p.width, p.height, in, out) || !write(branch.Then[0], at(in, i)) || !at(in, i)(sum.Value) {
		return false
	}
	for j, neighbor := range []pattern{offset(binary(r, "-", one), p.width, col), offset(binary(r, "+", one), p.width, col), binary(i, "-", one), binary(i, "+", one)} {
		add, ok := branch.Else[j+1].(*ir.AssignStmt)
		if !ok || add.Name != sum.Name || add.Operator != "" || len(add.Targets) > 1 || !binary(variable(sum.Name), "+", at(in, neighbor))(add.Value) {
			return false
		}
	}
	return write(branch.Else[5], binary(variable(sum.Name), "/", integer("5")))
}

func (c *checker) gridKernel(f *ir.Func) string {
	if f.Injected != 2 || len(f.Params) != 6 || len(f.Contracts) != 1 || f.Contracts[0].Kind != "ensures" {
		c.stop("expected a two-dimensional kernel contract")
	}
	spec, ok := f.Contracts[0].Condition.(*ir.CallExpr)
	if !ok || len(spec.Args) != 4 {
		c.stop("missing grid operation")
	}
	var names [4]string
	for i, arg := range spec.Args {
		names[i] = f.Params[i+2].Name
		if !named(arg, names[i]) {
			c.stop("kernel argument order differs from contract")
		}
	}
	p := plane{f.Params[0].Name, f.Params[1].Name, names[3], names[3]}
	switch spec.Callee {
	case "$matmul":
		if p.product(f.Body, names[0], names[1], names[2]) || (f.Cooperative && p.tiledProduct(f.Body, names[0], names[1], names[2])) {
			return spec.Callee
		}
	case "$jacobi":
		p.width = names[2]
		if p.stencil(f.Body, names[0], names[1]) {
			return spec.Callee
		}
	}
	c.stop("kernel does not implement the declared grid operation")
	return ""
}

func (c *checker) dimension(s scope, e ir.Expr) int64 {
	v := c.eval(s, e)
	if v.lo != v.hi || v.lo < 1 || v.hi > 1<<30 {
		c.stop("unproved grid dimension")
	}
	return v.lo
}

func (c *checker) gridSlot(s scope, e ir.Expr, device bool) int {
	id, ok := e.(*ir.IdentExpr)
	if !ok {
		c.stop("expected a grid binding")
	}
	slot := s.find(id.Name)
	if slot < 0 || s[slot].v.grid == nil || s[slot].v.grid.op == "table" || s[slot].v.device != device {
		c.stop("unavailable grid storage")
	}
	if i := s[slot].v.imageError; i != 0 && s[i-1].v.hi != 0 {
		c.stop("check the image read error")
	}
	return slot
}
func (c *checker) gridName(s scope, name string, device bool) int {
	return c.gridSlot(s, &ir.IdentExpr{Name: name}, device)
}

func (c *checker) transform(s scope, op string, w, h int64, in, other, out int) {
	a := s[in].v.grid
	if out == in || out == other || a.prefix != 0 || a.op == "uninitialized" || w*h != a.length() || w*h != s[out].v.grid.length() {
		c.stop("aliased, uninitialized or incorrectly sized grid")
	}
	next := grid{op: op, w: w, h: h, a: a}
	switch op {
	case "$matmul":
		b := s[other].v.grid
		if w != h || b.prefix != 0 || b.op == "uninitialized" || b.length() != a.length() {
			c.stop("expected square matrices")
		}
		next.b = b
		// For every prefix of the inner loop there are at most w products.
		product := c.math(s, "*", a.elem, b.elem)
		next.elem = c.math(s, "*", product, value{hi: w})
	case "$jacobi":
		// A truncated mean of five integers stays in their interval.
		c.math(s, "*", a.elem, point(5))
		next.elem = a.elem
	default:
		c.stop("unknown grid operation")
	}
	c.setGrid(s, out, next)
}
func (c *checker) setGrid(s scope, out int, next grid) {
	if c.grids == nil {
		c.grids = map[grid]*grid{}
	}
	if c.grids[next] == nil {
		c.grids[next] = &next
	}
	s[out].v.grid = c.grids[next]
}

func (c *checker) launch(s scope, t *ir.GPULaunchStmt) {
	f := c.functions[t.KernelName]
	if atomicOp(f) != "" {
		c.atomicLaunch(s, t, f)
		return
	}
	for _, arg := range t.Args {
		if id, ok := arg.(*ir.IdentExpr); ok {
			if slot := s.find(id.Name); slot >= 0 && s[slot].v.device {
				c.requireWholeDevice(s, slot)
			}
		}
	}
	if indexFill(f) {
		if t.Axes != 1 || len(t.Args) != len(f.Params)-1 || c.check(f.Name).Status != "proven" {
			c.stop("unproven index fill")
		}
		slot := c.gridSlot(s, t.Args[0], true)
		n := c.dimension(s, t.Dims[0])
		if n != s[slot].v.grid.length() || len(t.Args) == 2 && !c.eval(s, t.Args[1]).same(point(0)) {
			c.stop("index fill requires full coverage and zero offset")
		}
		c.setGrid(s, slot, grid{op: "indices", w: n, h: 1, elem: value{hi: n - 1}})
		s[slot].v.pending = true
		return
	}
	if f != nil && f.Kernel && t.Axes == 1 && len(t.Args) == 1 && c.check(f.Name).Status == "proven" {
		factor := c.scaleKernel(f)
		slot := c.gridSlot(s, t.Args[0], true)
		g := s[slot].v.grid
		if g.op == "uninitialized" || g.prefix != 0 || g.length() != c.dimension(s, t.Dims[0]) {
			c.stop("scale launch must cover initialized storage exactly")
		}
		// Each launch creates a fresh version, even for equal input ranges.
		s[slot].v.grid = &grid{op: "scale", w: g.length(), h: 1, elem: c.floatOp("*", g.elem, factor)}
		s[slot].v.pending = true
		return
	}
	if f != nil && f.Kernel && t.Axes == 1 && len(t.Args) == 7 && (tensorOp(f) == "$denseLayer" || tensorOp(f) == "$conv3Relu") && c.check(f.Name).Status == "proven" {
		if tensorOp(f) == "$denseLayer" {
			c.dense(s, t.Args, true, c.dimension(s, t.Dims[0]))
		} else {
			c.convolve(s, t.Args, true, c.dimension(s, t.Dims[0]))
		}
		for i := range s {
			if s[i].v.device {
				s[i].v.pending = true
			}
		}
		return
	}
	if f != nil && f.Kernel && t.Axes == 1 && len(t.Args) == 6 && c.check(f.Name).Status == "proven" {
		c.rotationKernel(f)
		c.rotate(s, c.dimension(s, t.Dims[0]), t.Args, true)
		for i := range s {
			if s[i].v.device {
				s[i].v.pending = true
			}
		}
		return
	}
	if f == nil || !f.Kernel || t.Axes != 2 || len(t.Args) != 4 || c.check(f.Name).Status != "proven" {
		c.stop("unproven grid launch")
	}
	op := c.gridKernel(f)
	w, h := c.dimension(s, t.Dims[0]), c.dimension(s, t.Dims[1])
	if w > 65535 || h > 65535 {
		c.stop("unsupported launch dimensions")
	}
	a, b := c.gridSlot(s, t.Args[0], true), c.gridSlot(s, t.Args[1], true)
	if op == "$matmul" {
		if w != c.dimension(s, t.Args[3]) {
			c.stop("matrix stride mismatch")
		}
		c.transform(s, op, w, h, a, b, c.gridSlot(s, t.Args[2], true))
	} else {
		if w != c.dimension(s, t.Args[2]) || h != c.dimension(s, t.Args[3]) {
			c.stop("stencil shape mismatch")
		}
		c.transform(s, op, w, h, a, -1, b)
	}
	for i := range s {
		if s[i].v.device {
			s[i].v.pending = true
		}
	}
}

func (c *checker) transfer(s scope, t *ir.GPUCopyStmt) {
	if t.Kind != types.GPUCallCopyToHost {
		c.stop("unsupported GPU transfer")
	}
	src := s[c.gridSlot(s, t.First, true)].v
	if c.stream != "" {
		// A named stream waits for the last user of this allocation,
		// then waits for this download before exposing the host slice.
		src.pending = false
	}
	if src.grid.upload != nil && c.readGrid(s, t.Second, false) == nil {
		c.downloadCells(s, src, t.Second)
		return
	}
	if x, ok := t.Second.(*ir.SliceExpr); ok {
		dst := c.gridSlot(s, x.Collection, false)
		g := s[dst].v.grid
		n := c.dimension(s, x.End)
		if !integer("0")(x.Start) || n > g.length() || src.pending || !src.grid.covers(n) {
			c.stop("invalid prefix transfer")
		}
		s[dst].v.grid = &grid{op: "copy", w: g.length(), h: 1, elem: join(g.elem, src.grid.elem)}
		return
	}
	dst := c.gridSlot(s, t.Second, false)
	if src.pending || src.grid.prefix != 0 || src.grid.op == "uninitialized" || src.grid.length() != s[dst].v.grid.length() {
		c.stop("synchronize initialized, equally sized grids before transfer")
	}
	s[dst].v.grid = src.grid
}

func (c *checker) hasGridKernel() bool {
	for _, f := range c.input.Kernels {
		if atomicOp(f) == "" {
			return true
		}
	}
	return false
}

func (c *checker) gridLocal(s scope, t *ir.LetStmt) (value, bool) {
	if !c.input.UsesCUDA() || c.roles[c.fn.Name] != 0 && !c.attention {
		return value{}, false
	}
	switch x := t.Value.(type) {
	case *ir.MakeExpr:
		if !c.hasGridKernel() {
			// Keep individual host cells for proofs of library reductions.
			return value{}, false
		}
		tensor := false
		for _, f := range c.input.Kernels {
			if (f.Injected == 1 && len(f.Params) == 2) || attentionOp(f) != "" || tensorOp(f) == "$denseLayer" || tensorOp(f) == "$conv3Relu" {
				tensor = true
				break
			}
		}
		if typ, ok := x.Type().(*ast.SliceType); ok && (typ.Elem == ast.IntType || tensor && typ.Elem == ast.FloatType) {
			n := c.dimension(s, x.Len)
			return value{grid: &grid{op: "zero", w: n, h: 1}}, true
		}
	case *ir.TensorExpr:
		if x.Type() != ast.IntType {
			return c.tensorLocal(s, x), true
		}
	case *ir.GPUViewExpr:
		return c.deviceView(s, x), true
	case *ir.GPUAllocExpr:
		return value{device: true, grid: &grid{op: "uninitialized", w: c.dimension(s, x.Len), h: 1}}, true
	case *ir.GPUFromExpr:
		if c.readGrid(s, x.Host, false) == nil {
			// Host writes replace the storage version. Retain the version
			// seen by the copy, even if the source is later overwritten.
			m := c.collection(s, x.Host)
			c.charge(len(m.cells))
			var elem value
			for i, v := range m.cells {
				if i >= m.start && i < m.end {
					elem = join(elem, v)
				}
			}
			return value{device: true, grid: &grid{op: "upload", w: int64(m.end-m.start), h: 1, elem: elem, upload: &m}}, true
		}
		return value{device: true, grid: s[c.gridSlot(s, x.Host, false)].v.grid}, true
	}
	return value{}, false
}

// Recognize the entire three-statement exchange. No intermediate alias
// can survive it. Reject uses of the temporary after the exchange by
// retaining an inaccessible binding through the end of the block.
func (c *checker) exchange(s scope, tail []ir.Stmt) bool {
	if len(tail) != 3 {
		return false
	}
	tmp, ok := tail[0].(*ir.LetStmt)
	a, first := tail[1].(*ir.AssignStmt)
	b, second := tail[2].(*ir.AssignStmt)
	if !ok || !first || !second || !fresh(tmp.Name, a.Name, b.Name) || !named(tmp.Value, a.Name) || !named(a.Value, b.Name) || !named(b.Value, tmp.Name) || a.Operator != "" || b.Operator != "" || len(tmp.Bindings) > 1 || len(a.Targets) > 1 || len(b.Targets) > 1 {
		return false
	}
	i, j := s.find(a.Name), s.find(b.Name)
	if i < 0 || j < 0 || s[i].v.grid == nil || s[j].v.grid == nil || s[i].v.imageError != 0 || s[j].v.imageError != 0 || s[i].v.device != s[j].v.device {
		return false
	}
	if s[i].v.device {
		c.requireWholeDevice(s, i)
		c.requireWholeDevice(s, j)
	}
	s[i].v, s[j].v = s[j].v, s[i].v
	return true
}

// Recognize a complete traversal with fresh counters and an invariant
// upper bound. Each output position is visited exactly once.
func (c *checker) gridLoop(s scope, t *ir.ForStmt) bool {
	if len(c.input.Kernels) == 0 || len(t.Body) == 0 {
		return false
	}
	row, height, ok := counted(t)
	if !ok || s.find(row) >= 0 {
		return false
	}
	bound := func(name string) int64 {
		i := s.find(name)
		if i < 0 || s[i].v.lo != s[i].v.hi || s[i].v.lo < 1 || s[i].v.hi > 1<<30 {
			return -1
		}
		return s[i].v.lo
	}
	h := bound(height)
	if h < 1 {
		return false
	}
	if len(t.Body) != 1 {
		if args, ok := rotation(t.Body, row); ok {
			c.rotate(s, h, args, false)
			return true
		}
		return false
	}
	inner, nested := t.Body[0].(*ir.ForStmt)
	if !nested {
		return c.linearGrid(s, t.Body[0], row, height, h)
	}
	col, width, ok := counted(inner)
	w := bound(width)
	if !ok || s.find(col) >= 0 || col == row || w < 1 || w*h > 1<<30 {
		return false
	}
	p := plane{row, col, width, height}
	var names []string
	for i, b := range s {
		if b.v.grid != nil && !b.v.device && s.find(b.name) == i {
			names = append(names, b.name)
		}
	}
	c.charge(len(s))
	if len(names) == 0 {
		return false
	}
	for _, out := range names {
		for _, a := range names {
			c.charge(1)
			if p.stencil(inner.Body, a, out) {
				c.transform(s, "$jacobi", w, h, c.gridName(s, a, false), -1, c.gridName(s, out, false))
				return true
			}
			for _, b := range names {
				c.charge(1)
				if p.product(inner.Body, a, b, out) {
					c.transform(s, "$matmul", w, h, c.gridName(s, a, false), c.gridName(s, b, false), c.gridName(s, out, false))
					return true
				}
			}
		}
	}
	// Arbitrary affine initialization (and other checked scalar arithmetic)
	// must be safe on the whole row/column rectangle.
	coords := append(s[:len(s):len(s)], binding{row, value{hi: h - 1}}, binding{col, value{hi: w - 1}})
	for _, stmt := range inner.Body {
		store, ok := stmt.(*ir.IndexAssignStmt)
		if !ok || store.Operator != "" || !p.index()(store.Target.Index) {
			c.stop("expected one row-major write per grid position")
		}
		slot := c.gridSlot(s, store.Target.Collection, false)
		if s[slot].v.grid.length() != w*h || !scalarFormula(store.Value) {
			c.stop("grid initialization shape mismatch")
		}
		elem := c.eval(coords, store.Value)
		s[slot].v.grid = &grid{op: "fill", w: w, h: h, elem: elem}
	}
	return true
}

func (c *checker) linearGrid(s scope, stmt ir.Stmt, index, bound string, n int64) bool {
	read := func(e ir.Expr) *grid {
		x, ok := e.(*ir.IndexExpr)
		if !ok || !named(x.Index, index) {
			return nil
		}
		id, ok := x.Collection.(*ir.IdentExpr)
		if !ok {
			return nil
		}
		i := s.find(id.Name)
		if i < 0 || s[i].v.grid == nil || s[i].v.device || s[i].v.grid.length() != n {
			return nil
		}
		return s[c.gridSlot(s, id, false)].v.grid
	}
	equal := func(e ir.Expr, op string) bool {
		x, ok := e.(*ir.BinaryExpr)
		if !ok || x.Operator != op {
			return false
		}
		left := read(x.Left)
		return left != nil && (left == read(x.Right) || left.op == "indices" && named(x.Right, index))
	}
	switch x := stmt.(type) {
	case *ir.IndexAssignStmt:
		if x.Operator != "" || read(x.Target) == nil || read(x.Value) == nil {
			return false
		}
		s[c.gridSlot(s, x.Target.Collection, false)].v.grid = read(x.Value)
		return true
	case *ir.IfStmt:
		// The unequal path is unreachable for identical input versions.
		return len(x.Else) == 0 && equal(x.Condition, "!=")
	case *ir.AssertStmt:
		_, literal := x.Message.(*ir.StringLiteral)
		return (literal || x.Message == nil) && equal(x.Condition, "==")
	case *ir.AssignStmt:
		src := read(x.Value)
		if src == nil || x.Name == bound || x.Name == index || len(x.Targets) > 1 || x.Operator != "+" {
			return false
		}
		i := s.find(x.Name)
		if i < len(c.fn.Params) {
			return false
		}
		if x.Value.Type() == ast.FloatType {
			if !s[i].v.same(point(0)) {
				c.stop("expected zero initial sum")
			}
			s[i].v = floatSum(c, src.elem, n)
			return true
		}
		partial := c.math(s, "*", src.elem, value{hi: n})
		c.math(s, "+", s[i].v, partial)
		s[i].v = c.math(s, "+", s[i].v, c.math(s, "*", src.elem, point(n)))
		return true
	}
	return false
}
