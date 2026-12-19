package verify

import (
	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
)

// Shapes describe handles, while storage versions describe allocations.
// A plain GPU view flattens its argument, even if the source has a shape.
func tensorShape(g *grid) ([4]int64, int) {
	if g.shape[0] == 0 {
		return [4]int64{g.length()}, 1
	}
	for i, n := range g.shape {
		if n == 0 {
			return g.shape, i
		}
	}
	return g.shape, 4
}

func (c *checker) tensorExtent(s scope, x *ir.TensorExpr) value {
	g := s[c.gridSlot(s, x.Args[0], true)].v.grid
	shape, rank := tensorShape(g)
	if x.Op == "rank" {
		return point(int64(rank))
	}
	if x.Op != "dim" {
		c.stop("bind tensor results before use")
	}
	axis := c.eval(s, x.Args[1])
	if axis.lo != axis.hi || axis.lo < 0 || axis.lo >= int64(rank) {
		c.stop("tensor axis out of range")
	}
	return point(shape[axis.lo])
}

func (c *checker) tensorLocal(s scope, x *ir.TensorExpr) value {
	slot := c.gridSlot(s, x.Args[0], true)
	a := s[slot].v.grid
	if a.upload == nil {
		c.stop("tensor operations need initialized device snapshots")
	}
	shape, rank := tensorShape(a)
	if x.Op == "reshape" || x.Op == "slice" {
		g := *a
		m := *g.upload
		if x.Op == "reshape" {
			shape = [4]int64{}
			n := int64(1)
			for i, arg := range x.Args[1:] {
				d := c.dimension(s, arg)
				if d > g.length()/n {
					c.stop("tensor shape does not fit buffer")
				}
				n *= d
				shape[i] = d
			}
			if n != g.length() {
				c.stop("tensor shape does not match buffer length")
			}
		} else {
			lo, hi := c.eval(s, x.Args[1]), c.eval(s, x.Args[2])
			if lo.lo != lo.hi || hi.lo != hi.hi || lo.lo < 0 || lo.lo >= hi.lo || hi.lo > shape[0] {
				c.stop("tensor slice out of range")
			}
			stride := g.length() / shape[0]
			m.end = m.start + int(hi.lo*stride)
			m.start += int(lo.lo * stride)
			shape[0] = hi.lo - lo.lo
		}
		g.shape, g.upload, g.w, g.h = shape, &m, int64(m.end-m.start), 1
		return value{grid: &g, device: true, deviceRoot: deviceOwner(s, slot) + 1, pending: s[slot].v.pending}
	}
	other := slot
	if len(x.Args) > 1 {
		other = c.gridSlot(s, x.Args[1], true)
	}
	b := s[other].v.grid
	if b.upload == nil {
		c.stop("tensor operations need initialized device snapshots")
	}
	right, rightRank := tensorShape(b)
	output := shape
	n := a.length()
	switch x.Op {
	case "add":
		if shape != right {
			c.stop("tensor addition requires equal shapes")
		}
	case "transpose":
		if rank != 2 {
			c.stop("transpose requires a matrix")
		}
		output[0], output[1] = shape[1], shape[0]
	case "matmul":
		if rank != 2 || rightRank != 2 || shape[1] != right[0] {
			c.stop("matrix product requires compatible shapes")
		}
		output[1] = right[1]
		n = shape[0] * right[1]
		if n > 1<<30 {
			c.stop("matrix output exceeds proof limit")
		}
	default:
		c.stop("unsupported tensor operation")
	}
	c.charge(int(n) + len(s))
	f32 := x.Type().(*ast.GPUBufferType).Elem == ast.Float32Type
	round := func(v value) value {
		if f32 {
			return c.reduceFloat32(v)
		}
		return v
	}
	at := func(g *grid, i int64) value {
		return round(g.upload.cells[g.upload.start+int(i)])
	}
	m := &view{&storage{cells: make(map[int]value)}, 0, int(n)}
	var elem value
	for i := int64(0); i < n; i++ {
		var v value
		switch x.Op {
		case "add":
			v = round(c.floatOp("+", at(a, i), at(b, i)))
		case "transpose":
			v = at(a, (i%shape[0])*shape[1]+i/shape[0])
		case "matmul":
			c.charge(int(shape[1]))
			for k := int64(0); k < shape[1]; k++ {
				p := round(c.floatOp("*", at(a, i/output[1]*shape[1]+k), at(b, k*output[1]+i%output[1])))
				v = round(c.floatOp("+", v, p))
			}
		}
		m.cells[int(i)] = v
		elem = join(elem, v)
	}
	for i := range s {
		if s[i].v.device && (deviceOwner(s, i) == deviceOwner(s, slot) || deviceOwner(s, i) == deviceOwner(s, other)) {
			s[i].v.pending = true
		}
	}
	return value{grid: &grid{op: x.Op, shape: output, w: n, h: 1, upload: m, elem: elem}, device: true, pending: true}
}
