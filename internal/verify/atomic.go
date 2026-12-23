package verify

import (
	"maps"

	"github.com/claudioscheer/trux/internal/ir"
	"github.com/claudioscheer/trux/internal/types"
)

func atomicOp(f *ir.Func) string {
	if f != nil && f.Kernel && len(f.Contracts) == 1 && f.Contracts[0].Kind == "ensures" {
		if call, ok := f.Contracts[0].Condition.(*ir.CallExpr); ok {
			switch call.Callee {
			case "$histogram", "$scatterSum", "$scatterMin", "$scatterMax":
				return call.Callee
			}
		}
	}
	return ""
}

// A single atomic update per lane. Neither the keys nor values may alias
// the accumulator, and the accumulator has no non-atomic accesses.
func (c *checker) atomicKernel(f *ir.Func) {
	spec := f.Contracts[0].Condition.(*ir.CallExpr)
	if f.Injected != 1 || len(f.Params) != len(spec.Args)+1 || len(f.Body) != 1 {
		c.stop("expected one atomic update per lane")
	}
	for i, arg := range spec.Args {
		if !named(arg, f.Params[i+1].Name) {
			c.stop("atomic contract argument order mismatch")
		}
	}
	op, ok := f.Body[0].(*ir.GPUAtomicStmt)
	lane := variable(f.Params[0].Name)
	if !ok || !named(op.Buffer, f.Params[len(f.Params)-1].Name) || !at(f.Params[1].Name, lane)(op.Index) {
		c.stop("expected indexed atomic update")
	}
	kind := types.GPUCallAtomicAdd
	if spec.Callee == "$scatterMin" {
		kind = types.GPUCallAtomicMin
	}
	if spec.Callee == "$scatterMax" {
		kind = types.GPUCallAtomicMax
	}
	if op.Kind != kind {
		c.stop("atomic operation differs from contract")
	}
	if spec.Callee == "$histogram" {
		if !integer("1")(op.Value) {
			c.stop("histogram must increment by one")
		}
	} else if !at(f.Params[2].Name, lane)(op.Value) {
		c.stop("expected one value per key")
	}
}

// Evaluate a scatter on immutable snapshots. Bound every intermediate
// sum by adding all negative terms first and all positive terms first.
// Only after both extremes are safe can we use a fixed order for the result.
func (c *checker) atomicLaunch(s scope, t *ir.GPULaunchStmt, f *ir.Func) {
	if t.Axes != 1 || len(t.Args) != len(f.Params)-1 || c.check(f.Name).Status != "proven" {
		c.stop("unproven atomic kernel")
	}
	n := c.dimension(s, t.Dims[0])
	c.charge(int(n))
	dst := c.gridSlot(s, t.Args[len(t.Args)-1], true)
	var inputs []*view
	for _, arg := range t.Args[:len(t.Args)-1] {
		slot := c.gridSlot(s, arg, true)
		g := s[slot].v.grid
		if deviceOverlap(s, slot, dst) || g.upload == nil || g.length() != n {
			c.stop("atomic inputs must be separate initialized buffers matching the launch")
		}
		inputs = append(inputs, g.upload)
	}
	g := s[dst].v.grid
	if g.upload == nil {
		c.stop("initialize atomic output before launch")
	}
	m := *g.upload
	c.charge(len(m.cells))
	m.storage = &storage{cells: maps.Clone(m.cells)}
	bounds := map[int]value{}
	kind := atomicOp(f)
	for i := 0; i < int(n); i++ {
		key := inputs[0].cells[inputs[0].start+i]
		if key.lo != key.hi || key.lo < 0 || key.lo >= g.length() {
			c.stop("unproved atomic index")
		}
		j := m.start + int(key.lo)
		old, inc := m.cells[j], point(1)
		if len(inputs) == 2 {
			inc = inputs[1].cells[inputs[1].start+i]
		}
		switch kind {
		case "$scatterMax":
			m.cells[j] = value{lo: max(old.lo, inc.lo), hi: max(old.hi, inc.hi)}
		case "$scatterMin":
			m.cells[j] = value{lo: min(old.lo, inc.lo), hi: min(old.hi, inc.hi)}
		default:
			span, ok := bounds[j]
			if !ok {
				span = old
			}
			possible, problem := arithmetic("+", span, value{lo: min(0, inc.lo), hi: max(0, inc.hi)})
			if problem != "" {
				c.stop("possible atomic addition overflow in another lane order")
			}
			bounds[j] = possible
			m.cells[j] = c.math(s, "+", old, inc)
		}
	}
	c.publishDeviceCells(s, dst, m.storage)
	for i := range s {
		if s[i].v.device {
			s[i].v.pending = true
		}
	}
}

// Download into an ordinary host slice. Preserve every local alias of the
// backing array and keep the device snapshot isolated from later writes.
func (c *checker) downloadCells(s scope, src value, target ir.Expr) {
	dst := c.collection(s, target)
	from := src.grid.upload
	if src.pending {
		c.stop("synchronize initialized device storage before download")
	}
	if dst.borrowed || dst.end-dst.start > from.end-from.start {
		c.stop("download to a writable slice that fits")
	}
	n := dst.end - dst.start
	c.charge(len(dst.cells) + min(n, len(from.cells)) + len(s))
	next := *dst.storage
	next.stores = nil
	next.cells = maps.Clone(dst.cells)
	if n <= len(from.cells) {
		for i := 0; i < n; i++ {
			next.cells[dst.start+i] = from.cells[from.start+i]
		}
	} else {
		// Implicit zeros must overwrite earlier host writes. Preserve
		// cells outside the destination, including those visible to aliases.
		for i := range next.cells {
			if i >= dst.start && i < dst.end {
				delete(next.cells, i)
			}
		}
		for i, cell := range from.cells {
			if i >= from.start && i < from.start+n {
				next.cells[dst.start+i-from.start] = cell
			}
		}
	}
	for i, b := range s {
		if alias := b.v.mem; alias != nil && alias.storage == dst.storage {
			s[i].v.mem = &view{&next, alias.start, alias.end}
		}
	}
}
