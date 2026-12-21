package verify

import (
	"maps"

	"github.com/claudioscheer/trux/internal/ir"
)

func (c *checker) gatherKernel(f *ir.Func) {
	spec := f.Contracts[0].Condition.(*ir.CallExpr)
	if f.Injected != 1 || len(f.Params) != 4 || len(spec.Args) != 3 || len(f.Body) != 1 {
		c.stop("expected one gather per lane")
	}
	for i, arg := range spec.Args {
		if !named(arg, f.Params[i+1].Name) {
			c.stop("gather contract argument order mismatch")
		}
	}
	lane := variable(f.Params[0].Name)
	read := at(f.Params[1].Name, at(f.Params[2].Name, lane))
	store, ok := f.Body[0].(*ir.IndexAssignStmt)
	if !ok || store.Operator != "" || !at(f.Params[3].Name, lane)(store.Target) || !read(store.Value) {
		c.stop("expected a gather into the current lane")
	}
}

// Repeated keys are safe because all lanes read immutable inputs and each
// writes one distinct destination. Offsets are relative to the views.
func (c *checker) gatherLaunch(s scope, t *ir.GPULaunchStmt, f *ir.Func) {
	if t.Axes != 1 || len(t.Args) != 3 || c.check(f.Name).Status != "proven" {
		c.stop("unproven gather kernel")
	}
	n := c.dimension(s, t.Dims[0])
	src, idx, dst := c.gridSlot(s, t.Args[0], true), c.gridSlot(s, t.Args[1], true), c.gridSlot(s, t.Args[2], true)
	data, keys, out := s[src].v.grid, s[idx].v.grid, s[dst].v.grid
	if data.upload == nil || keys.upload == nil || keys.length() != n || out.length() != n || deviceOverlap(s, src, dst) || deviceOverlap(s, idx, dst) {
		c.stop("gather needs initialized inputs, matching lengths and a disjoint destination")
	}
	c.charge(int(n) + len(s))
	if out.upload == nil {
		if out.op != "uninitialized" {
			c.stop("expected a gather output snapshot or fresh allocation")
		}
		out = &grid{w: n, h: 1, upload: &view{&storage{cells: make(map[int]value)}, 0, int(n)}}
		s[dst].v.grid = out
	}
	c.charge(len(out.upload.cells))
	next := &storage{cells: maps.Clone(out.upload.cells)}
	for i := 0; i < int(n); i++ {
		k := keys.upload.cells[keys.upload.start+i]
		if k.lo < 0 || k.hi >= data.length() {
			c.stop("unproved gather index")
		}
		c.charge(int(k.hi - k.lo))
		v := data.upload.cells[data.upload.start+int(k.lo)]
		for j := k.lo + 1; j <= k.hi; j++ {
			v = join(v, data.upload.cells[data.upload.start+int(j)])
		}
		next.cells[out.upload.start+i] = v
	}
	c.publishDeviceCells(s, dst, next)
	for i, b := range s {
		root := deviceOwner(s, i)
		if b.v.device && (root == deviceOwner(s, src) || root == deviceOwner(s, idx) || root == deviceOwner(s, dst)) {
			s[i].v.pending = true
		}
	}
}
