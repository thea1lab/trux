package verify

import (
	"maps"

	"github.com/claudioscheer/trux/internal/ir"
)

// Owners use their scope slot. Two uploads of the same host snapshot
// create independent allocations even though their initial cells coincide.
func deviceOwner(s scope, i int) int {
	if root := s[i].v.deviceRoot; root != 0 {
		return root - 1
	}
	return i
}

func deviceOverlap(s scope, i, j int) bool {
	if deviceOwner(s, i) != deviceOwner(s, j) {
		return false
	}
	a, b := s[i].v.grid.upload, s[j].v.grid.upload
	return a == nil || b == nil || a.start < b.end && b.start < a.end
}

func (c *checker) deviceView(s scope, x *ir.GPUViewExpr) value {
	slot := c.gridSlot(s, x.Buffer, true)
	parent := s[slot].v
	m := parent.grid.upload
	if m == nil {
		c.stop("view needs an initialized device snapshot")
	}
	a, b := c.eval(s, x.Start), c.eval(s, x.End)
	if a.lo != a.hi || b.lo != b.hi || a.lo < 0 || a.lo > b.lo || b.lo > int64(m.end-m.start) {
		c.stop("unproved GPU view bounds")
	}
	part := &view{m.storage, m.start + int(a.lo), m.start + int(b.lo)}
	return value{device: true, deviceRoot: deviceOwner(s, slot) + 1, pending: parent.pending,
		grid: &grid{op: "view", w: b.lo - a.lo, h: 1, elem: parent.grid.elem, upload: part}}
}

func (c *checker) publishDeviceCells(s scope, slot int, cells *storage) {
	owner := deviceOwner(s, slot)
	c.charge(len(s) + len(cells.cells))
	var elem value
	for _, v := range cells.cells {
		elem = join(elem, v)
	}
	for i, b := range s {
		if b.v.device && deviceOwner(s, i) == owner {
			m := *b.v.grid.upload
			m.storage = cells
			s[i].v.grid = &grid{op: "upload", shape: b.v.grid.shape, w: int64(m.end - m.start), h: 1, elem: elem, upload: &m}
		}
	}
}

func (c *checker) uploadCells(s scope, t *ir.GPUCopyStmt) {
	slot := c.gridSlot(s, t.Second, true)
	dst := s[slot].v
	src := c.collection(s, t.First)
	n := src.end - src.start
	if dst.pending || int64(n) > dst.grid.length() {
		c.stop("upload needs a synchronized destination with enough space")
	}
	m := dst.grid.upload
	if m == nil {
		if dst.grid.op != "uninitialized" || int64(n) != dst.grid.length() {
			c.stop("initialize the entire GPU allocation before a partial upload")
		}
		s[slot].v.grid = &grid{op: "upload", w: int64(n), h: 1, upload: &src}
		c.publishDeviceCells(s, slot, src.storage)
		return
	}
	c.charge(len(m.cells) + n)
	next := &storage{cells: maps.Clone(m.cells)}
	for i := 0; i < n; i++ {
		next.cells[m.start+i] = src.cells[src.start+i]
	}
	c.publishDeviceCells(s, slot, next)
}

// Whole-grid proofs replace an entire version at once. Only the snapshot
// evaluator can propagate a write to overlapping subranges.
func (c *checker) requireWholeDevice(s scope, slot int) {
	for _, b := range s {
		if b.v.deviceRoot == slot+1 || s[slot].v.deviceRoot != 0 {
			c.stop("whole-buffer proof requires storage without live views")
		}
	}
}
