package verify

import (
	"maps"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
)

// A view belongs to one local backing allocation. A write creates a new
// version and retargets every alias in the current path. Branches never
// mutate storage that another branch might still read. No collection may
// be rebound or passed to a mutable callee. Returned collections must be fresh.
// Unwritten slots are zero. Sparse storage keeps large scratch buffers
// cheap to reason about while charging for each inspected element.
type storage struct {
	cells        map[int]value
	borrowed     bool
	fieldSource  *storage // backing version of a borrowed field view
	capLo, capHi int64
}

func listCap(m view) (int64, int64) {
	lo := int64(m.end - m.start)
	if m.storage == nil || m.capHi == 0 {
		return lo, lo
	}
	if m.capLo > lo {
		lo = m.capLo
	}
	hi := m.capHi
	if hi < lo {
		hi = lo
	}
	return lo, hi
}

func growListCap(oldLo, oldHi, need int64) (int64, int64) {
	const capLimit = 1 << 30
	step := func(c int64) int64 {
		if need <= c {
			return c
		}
		if c == 0 {
			return 4
		}
		next := c * 2
		if next < need {
			next = need
		}
		if next > capLimit {
			return capLimit
		}
		return next
	}
	if oldLo == oldHi {
		v := step(oldLo)
		return v, v
	}
	lo := oldLo
	if need > lo {
		lo = need
	}
	hi := step(oldHi)
	if hi < lo {
		hi = lo
	}
	return lo, hi
}

type view struct {
	*storage
	start, end int
}

func (c *checker) collection(s scope, e ir.Expr) view {
	c.charge(1)
	elem, ok := ast.ElementType(e.Type())
	if keys, ok := e.(*ir.KeysExpr); ok {
		return c.entries(s, keys.Map, true)
	}
	if values, ok := e.(*ir.ValuesExpr); ok {
		return c.entries(s, values.Map, false)
	}
	_, isEnum := elem.(*ast.EnumType)
	if !ok || (!ast.IsNumericType(elem) && elem != ast.BoolType && elem != ast.StringType && !isEnum) {
		c.stop("collection needs scalar elements")
	}
	var elements []ir.Expr
	switch x := e.(type) {
	case *ir.IdentExpr:
		i := s.find(x.Name)
		if i < 0 || s[i].v.mem == nil {
			c.stop("unknown collection backing")
		}
		return *s[i].v.mem
	case *ir.FieldExpr:
		var m *view
		if c.nodeValue(s, x.Object) != nil {
			m = c.fieldValue(s, x).mem
		} else {
			i := c.fieldSlot(s, x.Object)
			m = (*s[i].v.fields)[x.Field].mem
		}
		if m == nil {
			c.stop("missing list field")
		}
		return view{&storage{cells: m.cells, borrowed: true, fieldSource: m.storage}, m.start, m.end}
	case *ir.CallExpr:
		v := c.call(s, x)
		if v.mem == nil {
			c.stop("unknown collection result")
		}
		return *v.mem
	case *ir.StringsCallExpr:
		v := c.builderResult(s, x)
		if v.mem == nil {
			c.stop("unknown collection result")
		}
		return *v.mem
	case *ir.CloneExpr:
		src := c.collection(s, x.Value)
		c.charge(len(src.cells))
		cells := map[int]value{}
		for i, v := range src.cells {
			if i >= src.start && i < src.end {
				cells[i-src.start] = v
			}
		}
		return view{&storage{cells: cells}, 0, src.end - src.start}
	case *ir.IndexExpr:
		if _, ok := x.Collection.Type().(*ast.MapType); ok {
			v, found := c.lookup(s, x.Collection, x.Index)
			if found.lo != 1 || v.mem == nil {
				c.stop("missing slice entry")
			}
			return *v.mem
		}
		if _, ok := x.Collection.(*ir.FieldExpr); ok {
			rows := c.nestedValue(s, x.Collection).rows
			i := c.eval(s, x.Index)
			if i.lo != i.hi || i.lo < 0 || i.hi >= int64(len(*rows)) {
				c.stop("unproved matrix row index")
			}
			return (*rows)[i.lo]
		}
		slot, index := c.row(s, x)
		m := (*s[slot].v.rows)[index]
		if m.cells == nil {
			c.stop("unknown row before replacement")
		}
		return m
	case *ir.ArrayLiteral:
		elements = x.Elements
	case *ir.ListLiteral:
		elements = x.Elements
	case *ir.MakeExpr:
		if elem == ast.StringType {
			c.stop("unsupported string initialization")
		}
		n := c.eval(s, x.Len)
		if n.lo < 0 || n.lo != n.hi || n.hi > 1<<30 {
			c.stop("unproved allocation length or work limit exceeded")
		}
		return view{&storage{cells: map[int]value{}}, 0, int(n.hi)}
	case *ir.SliceExpr:
		base := c.collection(s, x.Collection)
		low, high := point(0), point(int64(base.end-base.start))
		if x.Start != nil {
			low = c.eval(s, x.Start)
		}
		if x.End != nil {
			high = c.eval(s, x.End)
		}
		if low.lo != low.hi || high.lo != high.hi || low.lo < 0 || high.hi > int64(base.end-base.start) || low.lo > high.hi {
			c.stop("unproved slice bounds")
		}
		return view{base.storage, base.start + int(low.lo), base.start + int(high.hi)}
	default:
		c.stop("unsupported collection source")
	}
	c.charge(len(elements))
	cells := make(map[int]value, len(elements))
	for i, a := range elements {
		cells[i] = c.eval(s, a)
	}
	return view{&storage{cells: cells}, 0, len(cells)}
}

func (c *checker) index(s scope, x *ir.IndexExpr) (view, int, int) {
	m := c.collection(s, x.Collection)
	i := c.eval(s, x.Index)
	if i.lo < 0 || i.hi >= int64(m.end-m.start) {
		c.Pos = x.Pos
		c.stop("cannot prove index within collection bounds")
	}
	return m, m.start + int(i.lo), m.start + int(i.hi)
}

func (c *checker) read(s scope, x *ir.IndexExpr) value {
	m, lo, hi := c.index(s, x)
	c.charge(hi - lo + 1)
	v := m.cells[lo]
	for i := lo + 1; i <= hi; i++ {
		v = join(v, m.cells[i])
	}
	if lo != hi {
		if f, ok := x.Collection.(*ir.FieldExpr); ok {
			idx := c.eval(s, x.Index)
			if idx.source != 0 {
				if c.nodeValue(s, f.Object) != nil {
					return c.identify(v, "index", value{mem: c.fieldValue(s, f).mem}, idx)
				}
				return c.identify(v, "index", value{mem: (*s[c.fieldSlot(s, f.Object)].v.fields)[f.Field].mem}, idx)
			}
		}
		if id, ok := x.Collection.(*ir.IdentExpr); ok {
			if index, ok := x.Index.(*ir.IdentExpr); ok {
				idx := s[s.find(index.Name)].v
				if idx.source != 0 {
					return c.identify(v, "index", value{mem: s[s.find(id.Name)].v.mem}, idx)
				}
			}
		}
	}
	return v
}

func (c *checker) write(s scope, t *ir.IndexAssignStmt) {
	if f, ok := t.Target.Collection.(*ir.FieldExpr); ok {
		if obj := c.nodeValue(s, f.Object); obj != nil {
			c.writeGraphCell(s, obj, f, t)
			return
		}
	}
	m, lo, hi := c.index(s, t.Target)
	if m.borrowed {
		c.stop("write to borrowed input")
	}
	if lo != hi {
		c.stop("ambiguous write index")
	}
	v := c.eval(s, t.Value)
	if t.Operator != "" {
		if t.Value.Type() != ast.IntType {
			c.stop("expected integer update")
		}
		v = c.math(s, t.Operator, m.cells[lo], v)
	}
	c.charge(len(m.cells) + len(s))
	updated := &storage{cells: maps.Clone(m.cells)}
	updated.cells[lo] = v
	for i, b := range s {
		if old := b.v.mem; old != nil && old.storage == m.storage {
			s[i].v.mem = &view{updated, old.start, old.end}
		}
	}
}

func join(a, b value) value {
	if a == b {
		return a
	}
	return value{lo: min(a.lo, b.lo), hi: max(a.hi, b.hi)}
}

func (c *checker) merge(s, yes, no scope) {
	for i := range s {
		a, b := yes[i].v, no[i].v
		if a.ref != b.ref || a.box != b.box || a.written != b.written {
			c.stop("conditional pointer lifetime")
		}
		if a.grid != b.grid && !a.device && !b.device {
			s[i].v = c.gridJoin(a, b)
			continue
		}
		if a.grid != b.grid || a.pending != b.pending || a.device != b.device {
			c.stop("conditional grid change")
		}
		if a.dynamic != nil || b.dynamic != nil {
			if a.dynamic != b.dynamic {
				c.stop("conditional collection identity")
			}
			s[i].v = value{dynamic: a.dynamic, lo: min(a.lo, b.lo), hi: max(a.hi, b.hi)}
			continue
		}
		// A failed open and a successful close both leave no usable handle.
		if h := a.native; h != nil && h.errorSlot >= 0 && yes[h.errorSlot].v.lo == 1 {
			a.native = nil
		}
		if h := b.native; h != nil && h.errorSlot >= 0 && no[h.errorSlot].v.lo == 1 {
			b.native = nil
		}
		if a.native != b.native {
			c.stop("conditional handle lifetime")
		}
		if a.builder != b.builder {
			c.stop("conditional builder mutation")
		}
		if a.rows != b.rows {
			c.stop("conditional row update")
		}
		if a.dict != nil && b.dict != nil && a.dict != b.dict {
			s[i].v = value{dict: &dictionary{size: join(a.dict.size, b.dict.size), element: join(a.dict.element, b.dict.element)}}
			continue
		}
		if a.mem != nil || b.mem != nil {
			if a.mem != b.mem {
				c.stop("cannot merge conditional memory writes")
			}
			continue
		}
		s[i].v = join(a, b)
	}
}

// A pointer can only be introduced by taking the address of a live
// local scalar. No pointer reassignment, escape or pointer argument is
// admitted. Slot indices are stable across lexical shadowing.
func (c *checker) dereference(s scope, e ir.Expr) int {
	id, ok := e.(*ir.IdentExpr)
	if !ok {
		c.stop("unknown pointer provenance")
	}
	i := s.find(id.Name)
	if i < 0 || s[i].v.pointer == 0 || s[i].v.pointer > i {
		c.stop("pointer outside live local scope")
	}
	return s[i].v.pointer - 1
}

// A direct subslice of a read-only slice parameter keeps the caller's
// backing storage. Specialization retains the original offsets and identity.
func (c *checker) returnsView(s scope, e ir.Expr, m *view) bool {
	x, ok := e.(*ir.SliceExpr)
	if !ok {
		return false
	}
	id, ok := x.Collection.(*ir.IdentExpr)
	if !ok {
		return false
	}
	i := s.find(id.Name)
	if i < 0 || i >= len(c.fn.Params) || s[i].v.mem == nil {
		return false
	}
	_, ok = c.fn.Params[i].Type.(*ast.SliceType)
	return ok && !c.fn.Params[i].Mutable && m.storage == s[i].v.mem.storage
}
