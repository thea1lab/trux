package verify

import (
	"math"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
	"github.com/claudioscheer/trux/internal/types"
)

// Check the exact tree used in rt_gpu_reduce_pass. An interval-only grid
// still permits a range proof when per-element identities are unavailable.
func (c *checker) reduce(s scope, x *ir.GPUReduceExpr) value {
	g := c.readGrid(s, x.Buffer, true)
	if g == nil || g.op == "uninitialized" || g.prefix != 0 {
		c.stop("reduction needs a fully initialized buffer")
	}
	n := g.length()
	if n == 0 && x.Kind == types.GPUCallSum {
		return point(0)
	}
	if n < 1 || n > 1<<30 {
		c.stop("maximum needs a nonempty buffer of proven length")
	}
	elem := x.Buffer.Type().(*ast.GPUBufferType).Elem
	at := func(i int64) value {
		v := g.elem
		if g.upload != nil {
			v = g.upload.cells[g.upload.start+int(i)]
		}
		if elem == ast.Float32Type {
			v = c.reduceFloat32(v)
		}
		return value{lo: v.lo, hi: v.hi}
	}
	if x.Kind != types.GPUCallSum {
		if g.upload == nil {
			if x.Kind == types.GPUCallMax {
				return at(0)
			}
			return value{hi: n - 1}
		}
		c.charge(int(n))
		best, idx := at(0), point(0)
		for i := int64(1); i < n; i++ {
			item := at(i)
			if item.lo > best.hi {
				idx = point(i)
			} else if item.hi > best.lo {
				idx.hi = i
			}
			best = value{lo: max(best.lo, item.lo), hi: max(best.hi, item.hi)}
		}
		if x.Kind == types.GPUCallArgmax {
			return idx
		}
		return best
	}
	domain := c.domain(elem, 0)
	c.charge(int(n))
	for {
		blocks := (n + 255) / 256
		partial := make([]value, blocks)
		for block := int64(0); block < blocks; block++ {
			var lanes [256]value
			count := min(int64(256), n-256*block)
			for i := int64(0); i < count; i++ {
				lanes[i] = at(block*256 + i)
			}
			for step := int64(128); step > 0; step /= 2 {
				for i := int64(0); i < step && i+step < count; i++ {
					a, b := lanes[i], lanes[i+step]
					if ast.IsFloatType(elem) {
						lanes[i] = c.floatOp("+", a, b)
						if elem == ast.Float32Type {
							lanes[i] = c.reduceFloat32(lanes[i])
						}
					} else {
						lanes[i] = c.math(s, "+", a, b)
						if lanes[i].lo < domain.lo || lanes[i].hi > domain.hi {
							c.stop("GPU sum may overflow")
						}
					}
				}
			}
			partial[block] = lanes[0]
		}
		if blocks == 1 {
			return partial[0]
		}
		n = blocks
		at = func(i int64) value { return partial[i] }
	}
}

func (c *checker) reduceFloat32(v value) value {
	lo, hi := float64(float32(unrank(v.lo))), float64(float32(unrank(v.hi)))
	if math.IsInf(lo, 0) || math.IsInf(hi, 0) {
		c.stop("GPU reduction may produce a nonfinite float32")
	}
	return value{lo: rank(lo), hi: rank(hi)}
}
