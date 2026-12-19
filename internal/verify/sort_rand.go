package verify

import (
	"maps"
	"math"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
	"github.com/claudioscheer/trux/internal/types"
)

func (c *checker) inspectSeqLen(s scope, arg ir.Expr) (int64, int64) {
	if slot := dynamicSlot(s, arg); slot >= 0 {
		v := s[slot].v
		return max(v.lo, 0), v.hi
	}
	m := c.collection(s, arg)
	n := int64(m.end - m.start)
	return n, n
}

func (c *checker) permuteCollection(s scope, target ir.Expr) {
	if slot := dynamicSlot(s, target); slot >= 0 {
		if slot < len(c.fn.Params) && !c.fn.Params[slot].Mutable {
			c.stop("cannot mutate borrowed collection")
		}
		return
	}
	m := c.collection(s, target)
	if m.borrowed {
		c.stop("cannot mutate borrowed collection")
	}
	if m.end <= m.start {
		return
	}
	c.charge(len(s) + len(m.cells) + (m.end - m.start))
	elemType, _ := ast.ElementType(target.Type())
	var merged value
	if elemType == ast.StringType {
		minLen := int64(math.MaxInt64)
		maxLen := int64(0)
		for i := m.start; i < m.end; i++ {
			cell := m.cells[i]
			if cell.lo < minLen {
				minLen = cell.lo
			}
			if cell.hi > maxLen {
				maxLen = cell.hi
			}
		}
		merged = value{lo: minLen, hi: maxLen}
	} else {
		lo := m.cells[m.start].lo
		hi := m.cells[m.start].hi
		for i := m.start + 1; i < m.end; i++ {
			cell := m.cells[i]
			if cell.lo < lo {
				lo = cell.lo
			}
			if cell.hi > hi {
				hi = cell.hi
			}
		}
		merged = value{lo: lo, hi: hi}
	}
	next := &storage{
		cells:    maps.Clone(m.cells),
		borrowed: m.borrowed,
		capLo:    m.storage.capLo,
		capHi:    m.storage.capHi,
	}
	for i := m.start; i < m.end; i++ {
		next.cells[i] = merged
	}
	for i, b := range s {
		if v := b.v.mem; v != nil && v.storage == m.storage {
			s[i].v.mem = &view{next, v.start, v.end}
		}
	}
}

func (c *checker) sortMutate(s scope, x *ir.SortCallExpr) bool {
	switch x.Kind {
	case types.SortCallInts, types.SortCallFloats, types.SortCallStrings,
		types.SortCallReverseInts, types.SortCallReverseFloats, types.SortCallReverseStrings:
		c.permuteCollection(s, x.Args[0])
		return true
	default:
		return false
	}
}

func (c *checker) sortExpr(s scope, x *ir.SortCallExpr) value {
	switch x.Kind {
	case types.SortCallIsSortedInts, types.SortCallIsSortedFloats, types.SortCallIsSortedStrings:
		c.inspectSeqLen(s, x.Args[0])
		return value{lo: 0, hi: 1}
	case types.SortCallSearchInts, types.SortCallSearchFloats, types.SortCallSearchStrings:
		_, hi := c.inspectSeqLen(s, x.Args[0])
		c.eval(s, x.Args[1])
		return value{lo: 0, hi: hi}
	default:
		c.stop("unsupported sort call")
		return value{}
	}
}

func (c *checker) sortBinarySearch(s scope, x *ir.SortCallExpr) (value, value, bool) {
	switch x.Kind {
	case types.SortCallBinarySearchInts, types.SortCallBinarySearchFloats, types.SortCallBinarySearchStrings:
		_, hi := c.inspectSeqLen(s, x.Args[0])
		c.eval(s, x.Args[1])
		return value{lo: 0, hi: hi}, value{lo: 0, hi: 1}, true
	default:
		return value{}, value{}, false
	}
}

func (c *checker) checkRngHandle(s scope, arg ir.Expr) {
	if rc, ok := arg.(*ir.RandCallExpr); ok && rc.Kind == types.RandCallNew {
		c.eval(s, rc.Args[0])
		return
	}
	id, ok := arg.(*ir.IdentExpr)
	if !ok {
		c.stop("expected a live rand.Rng handle")
	}
	slot := s.find(id.Name)
	if slot < 0 || !s[slot].v.rng {
		c.stop("expected a live rand.Rng handle")
	}
}

func (c *checker) randMutate(s scope, x *ir.RandCallExpr) bool {
	switch x.Kind {
	case types.RandCallShuffleInts, types.RandCallShuffleFloats, types.RandCallShuffleStrings:
		c.checkRngHandle(s, x.Args[0])
		c.permuteCollection(s, x.Args[1])
		return true
	default:
		return false
	}
}

func (c *checker) randExpr(s scope, x *ir.RandCallExpr) value {
	switch x.Kind {
	case types.RandCallNew:
		c.eval(s, x.Args[0])
		return value{rng: true}
	case types.RandCallNextInt:
		c.checkRngHandle(s, x.Args[0])
		return value{lo: 0, hi: math.MaxInt64}
	case types.RandCallIntn:
		c.checkRngHandle(s, x.Args[0])
		n := c.eval(s, x.Args[1])
		if n.lo < 1 {
			c.stop("rand.intn requires positive bound")
		}
		return value{lo: 0, hi: n.hi - 1}
	case types.RandCallIntRange:
		c.checkRngHandle(s, x.Args[0])
		lo := c.eval(s, x.Args[1])
		hi := c.eval(s, x.Args[2])
		if lo.hi >= hi.lo {
			c.stop("rand.intRange requires lo < hi")
		}
		return value{lo: lo.lo, hi: hi.hi - 1}
	case types.RandCallNextFloat:
		c.checkRngHandle(s, x.Args[0])
		return value{lo: rank(0.0), hi: rank(1.0)}
	default:
		c.stop("unsupported rand call")
		return value{}
	}
}
