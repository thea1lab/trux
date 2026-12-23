package verify

import (
	"maps"
	"math"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
	"github.com/claudioscheer/trux/internal/types"
)

func (c *checker) inspectBytesArg(s scope, arg ir.Expr) (known []value, minLen int64, maxLen int64, exact bool) {
	if slot := dynamicSlot(s, arg); slot >= 0 {
		v := s[slot].v
		return nil, v.lo, v.hi, false
	}
	if bc, ok := arg.(*ir.BytesCallExpr); ok && bc.Kind == types.BytesCallFromString {
		v := c.bytesExpr(s, bc)
		if v.mem != nil {
			cells := make([]value, v.mem.end-v.mem.start)
			for i := v.mem.start; i < v.mem.end; i++ {
				cells[i-v.mem.start] = v.mem.cells[i]
			}
			return cells, int64(len(cells)), int64(len(cells)), true
		}
		return nil, v.lo, v.hi, false
	}
	m := c.collection(s, arg)
	n := m.end - m.start
	cells := make([]value, n)
	for i := m.start; i < m.end; i++ {
		cells[i-m.start] = m.cells[i]
	}
	return cells, int64(n), int64(n), true
}

func (c *checker) bytesMutate(s scope, b *ir.BytesCallExpr) bool {
	var addCells []value
	var exact bool
	var minAdd int64
	switch b.Kind {
	case types.BytesCallAppendUint32LE, types.BytesCallAppendUint32BE,
		types.BytesCallAppendInt32LE, types.BytesCallAppendInt32BE,
		types.BytesCallAppendFloat32LE, types.BytesCallAppendFloat32BE:
		c.eval(s, b.Args[1])
		elem := c.domain(ast.Uint8Type, 0)
		addCells = []value{elem, elem, elem, elem}
		exact = true
		minAdd = 4
	case types.BytesCallAppendInt64LE, types.BytesCallAppendInt64BE,
		types.BytesCallAppendFloat64LE, types.BytesCallAppendFloat64BE:
		c.eval(s, b.Args[1])
		elem := c.domain(ast.Uint8Type, 0)
		addCells = []value{elem, elem, elem, elem, elem, elem, elem, elem}
		exact = true
		minAdd = 8
	case types.BytesCallAppendString:
		sv := c.eval(s, b.Args[1])
		if sv.knownText && len(sv.text) <= 1024 {
			addCells = make([]value, len(sv.text))
			for i := 0; i < len(sv.text); i++ {
				addCells[i] = point(int64(sv.text[i]))
			}
			exact = true
			minAdd = int64(len(sv.text))
		} else {
			minAdd = max(sv.lo, 0)
		}
	case types.BytesCallAppendBytes:
		cells, lo, _, ok := c.inspectBytesArg(s, b.Args[1])
		if ok && len(cells) <= 1024 {
			addCells = cells
			exact = true
			minAdd = int64(len(cells))
		} else {
			minAdd = max(lo, 0)
		}
	default:
		return false
	}

	target := b.Args[0]
	if x, ok := target.(*ir.UnaryExpr); ok && x.Operator == "*" {
		i := c.dereference(s, x.Operand)
		if i != s.find(s[i].name) || !s[i].v.listHandle {
			c.stop("unavailable list pointer")
		}
		target = &ir.IdentExpr{Name: s[i].name, Typ: target.Type()}
	}
	id, ok := target.(*ir.IdentExpr)
	if !ok {
		c.stop("expected local byte buffer")
	}
	slot := s.find(id.Name)
	if slot < 0 || slot < len(c.fn.Params) && !c.fn.Params[slot].Mutable {
		c.stop("cannot modify borrowed byte buffer")
	}
	if s[slot].v.dynamic != nil {
		c.changeDynamic(s, slot)
		if exact {
			n := int64(len(addCells))
			if s[slot].v.lo <= math.MaxInt64-n {
				s[slot].v.lo += n
			}
			if s[slot].v.hi <= math.MaxInt64-n {
				s[slot].v.hi += n
			} else {
				s[slot].v.hi = math.MaxInt64
			}
		} else {
			if s[slot].v.lo <= math.MaxInt64-minAdd {
				s[slot].v.lo += minAdd
			}
			s[slot].v.hi = math.MaxInt64
		}
		return true
	}

	m := c.collection(s, target)
	if m.borrowed || m.start != 0 {
		c.stop("cannot grow this byte buffer")
	}
	c.charge(len(s) + len(m.cells))
	if exact && m.end+len(addCells) < 1<<20 {
		oldLo, oldHi := listCap(m)
		newEnd := m.end + len(addCells)
		capLo, capHi := growListCap(oldLo, oldHi, int64(newEnd))
		next := &storage{cells: maps.Clone(m.cells), capLo: capLo, capHi: capHi}
		for i, cell := range addCells {
			next.cells[m.end+i] = cell
		}
		for i, binding := range s {
			if v := binding.v.mem; v != nil && v.storage == m.storage {
				if !binding.v.listHandle {
					c.stop("byte buffer growth with a live view")
				}
				s[i].v.mem = &view{next, 0, newEnd}
			}
		}
		return true
	}

	aliases := 0
	for _, binding := range s {
		if v := binding.v.mem; v != nil && v.storage == m.storage {
			if !binding.v.listHandle {
				c.stop("byte buffer growth with a live view")
			}
			aliases++
		}
	}
	if aliases > 1 {
		c.stop("symbolic byte buffer growth with aliases")
	}
	s[slot].v = value{
		dynamic: &dynamicList{element: ast.Uint8Type},
		lo:      int64(m.end) + minAdd,
		hi:      math.MaxInt64,
	}
	return true
}

func (c *checker) bytesRead(s scope, b *ir.BytesCallExpr) (value, value, bool) {
	switch b.Kind {
	case types.BytesCallReadUint32LE, types.BytesCallReadUint32BE:
		c.inspectBytesArg(s, b.Args[0])
		c.eval(s, b.Args[1])
		return c.domain(ast.Uint32Type, 0), value{hi: 1}, true
	case types.BytesCallReadInt32LE, types.BytesCallReadInt32BE:
		c.inspectBytesArg(s, b.Args[0])
		c.eval(s, b.Args[1])
		return c.domain(ast.Int32Type, 0), value{hi: 1}, true
	case types.BytesCallReadInt64LE, types.BytesCallReadInt64BE:
		c.inspectBytesArg(s, b.Args[0])
		c.eval(s, b.Args[1])
		return c.domain(ast.IntType, 0), value{hi: 1}, true
	case types.BytesCallReadFloat32LE, types.BytesCallReadFloat32BE:
		c.inspectBytesArg(s, b.Args[0])
		c.eval(s, b.Args[1])
		return c.domain(ast.Float32Type, 0), value{hi: 1}, true
	case types.BytesCallReadFloat64LE, types.BytesCallReadFloat64BE:
		c.inspectBytesArg(s, b.Args[0])
		c.eval(s, b.Args[1])
		return c.domain(ast.FloatType, 0), value{hi: 1}, true
	case types.BytesCallHexDecode, types.BytesCallBase64Decode, types.BytesCallBase64URLDecode:
		c.eval(s, b.Args[0])
		return c.unknownList(ast.Uint8Type), value{hi: 1}, true
	default:
		return value{}, value{}, false
	}
}

func (c *checker) bytesExpr(s scope, b *ir.BytesCallExpr) value {
	switch b.Kind {
	case types.BytesCallFromString:
		sv := c.eval(s, b.Args[0])
		if sv.knownText && len(sv.text) <= 1024 {
			cells := make(map[int]value, len(sv.text))
			for i := 0; i < len(sv.text); i++ {
				cells[i] = point(int64(sv.text[i]))
			}
			n := int64(len(sv.text))
			m := view{storage: &storage{cells: cells, capLo: n, capHi: n}, start: 0, end: len(sv.text)}
			return value{mem: &m, listHandle: true}
		}
		return value{dynamic: &dynamicList{element: ast.Uint8Type}, lo: max(sv.lo, 0), hi: sv.hi}
	case types.BytesCallToString, types.BytesCallHexEncode, types.BytesCallBase64Encode, types.BytesCallBase64URLEncode:
		c.inspectBytesArg(s, b.Args[0])
		return c.domain(ast.StringType, 0)
	case types.BytesCallEqual:
		c.inspectBytesArg(s, b.Args[0])
		c.inspectBytesArg(s, b.Args[1])
		return value{lo: 0, hi: 1}
	default:
		c.stop("unsupported bytes call")
		return value{}
	}
}

func (c *checker) convertValue(s scope, x *ir.ConvertExpr) value {
	v := c.eval(s, x.Value)
	src := x.Value.Type()
	dst := x.TargetType
	if ast.IsIntType(src) && ast.IsIntType(dst) {
		dom := c.domain(dst, 0)
		if v.lo < dom.lo || v.hi > dom.hi {
			c.stop("numeric conversion may overflow target type")
		}
		return value{lo: v.lo, hi: v.hi}
	}
	if ast.IsIntType(src) && ast.IsFloatType(dst) {
		lo := float64(v.lo)
		hi := float64(v.hi)
		if dst == ast.Float32Type {
			lo = float64(float32(lo))
			hi = float64(float32(hi))
		}
		return value{lo: rank(lo), hi: rank(hi)}
	}
	if ast.IsFloatType(src) && ast.IsFloatType(dst) {
		lo := unrank(v.lo)
		hi := unrank(v.hi)
		if dst == ast.Float32Type {
			if math.IsInf(float64(float32(lo)), 0) || math.IsInf(float64(float32(hi)), 0) {
				return c.domain(ast.Float32Type, 0)
			}
			lo = float64(float32(lo))
			hi = float64(float32(hi))
		}
		return value{lo: rank(lo), hi: rank(hi)}
	}
	if ast.IsFloatType(src) && ast.IsIntType(dst) {
		dom := c.domain(dst, 0)
		lo := unrank(v.lo)
		hi := unrank(v.hi)
		if math.IsNaN(lo) || math.IsNaN(hi) || math.IsInf(lo, 0) || math.IsInf(hi, 0) {
			c.stop("float conversion may be non-finite")
		}
		tlo := math.Trunc(lo)
		thi := math.Trunc(hi)
		if tlo < float64(dom.lo) || thi > float64(dom.hi) {
			c.stop("float conversion may overflow target integer")
		}
		return value{lo: int64(tlo), hi: int64(thi)}
	}
	c.stop("unsupported numeric conversion")
	return value{}
}
