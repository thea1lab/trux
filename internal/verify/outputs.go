package verify

import (
	"maps"
	"strconv"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
)

// For several simultaneous outputs require disjoint slots and fixed
// collection lengths. Unsupported input state stays opaque until overwritten.
func fixedOutputs(f *ir.Func) bool {
	if _, ok := f.ReturnType.(*ast.TupleType); ok && !errorPair(f.ReturnType) {
		return true
	}
	for i, p := range f.Params {
		ptr, ok := p.Type.(*ast.PointerType)
		if i > 0 && (ok || p.Mutable) {
			return true
		}
		if ok {
			if _, nested := ptr.Elem.(*ast.PointerType); nested {
				return true
			}
		}
	}
	return false
}

func (c *checker) exactLength(name string) int {
	count := c.tableLength(name)
	if count >= c.limit {
		c.stop("collection exceeds verification budget")
	}
	c.charge(count + 1)
	return count
}
func (c *checker) tableLength(name string) int {
	for _, cl := range c.fn.Contracts {
		b, ok := cl.Condition.(*ir.BinaryExpr)
		if !ok || cl.Kind != "requires" || b.Operator != "==" {
			continue
		}
		l, ok := b.Left.(*ir.LenExpr)
		n, lit := b.Right.(*ir.IntLiteral)
		if !ok || !lit || !named(l.Value, name) {
			continue
		}
		count, err := strconv.Atoi(n.Value)
		if err == nil && count >= 0 && count <= 1<<30 {
			return count
		}
	}
	c.stop("expected fixed length for " + name)
	return 0
}

func intList(t ast.Type) bool { l, ok := t.(*ast.ListType); return ok && l.Elem == ast.IntType }

func (c *checker) fixedInputs() bool {
	f := c.fn
	if !fixedOutputs(f) {
		return false
	}
	_, tuple := f.ReturnType.(*ast.TupleType)
	if tuple && effectful(f) || !tuple && (!effectful(f) || f.ReturnType != ast.IntType) {
		c.stop("unsupported output signature")
	}
	args := scope{}
	for i, p := range f.Params {
		var v value
		if tuple && !intList(p.Type) {
			c.stop("tuple inputs must be integer lists")
		}
		switch t := p.Type.(type) {
		case *ast.PointerType:
			switch e := t.Elem.(type) {
			case *ast.StructType:
				v.fields = &record{}
			case *ast.PointerType:
				if e.Elem != ast.IntType {
					c.stop("expected integer pointer slot")
				}
				v.indirect = true
			case *ast.ListType:
				if !intList(e) {
					c.stop("expected integer list slot")
				}
				v.indirect = true
			default:
				if t.Elem != ast.IntType {
					c.stop("expected integer reference")
				}
				v.ref = &node{c.domain(ast.IntType, 0)}
			}
		case *ast.ListType:
			count := c.exactLength(p.Name)
			if t.Elem != ast.IntType && t.Elem != ast.StringType || p.Mutable == tuple {
				c.stop("unsupported list argument")
			}
			cells := map[int]value{}
			for j := range count {
				c.fieldID++
				cells[j] = c.domain(t.Elem, len(f.Params)+c.fieldID)
			}
			v = value{listHandle: true, mem: &view{&storage{cells: cells, borrowed: !p.Mutable}, 0, count}}
		case *ast.MapType:
			if !p.Mutable || t.Key != ast.StringType || t.Value != ast.StringType || c.exactLength(p.Name) != 0 {
				c.stop("expected empty string map")
			}
			v.dict = &dictionary{keys: map[string]value{}}
		case *ast.SliceType:
			if !p.Mutable || !intList(t.Elem) {
				c.stop("expected a mutable slice of integer lists")
			}
			rows := make([]view, c.exactLength(p.Name))
			for j := range rows {
				rows[j] = view{&storage{borrowed: true}, 0, 0}
			}
			v.rows = &rows
		default:
			if p.Mutable || p.Type != ast.StringType && p.Type != ast.IntType {
				c.stop("unsupported output argument")
			}
			v = c.domain(p.Type, i+1)
		}
		args = append(args, binding{p.Name, v})
	}
	for _, cl := range f.Contracts {
		if cl.Kind == "requires" && !c.assume(args, cl.Condition, true) {
			c.stop("inconsistent input shape")
		}
	}
	for _, cl := range f.Contracts {
		if cl.Kind == "requires" && c.eval(args, cl.Condition).lo != 1 {
			c.stop("unproven input shape")
		}
	}
	if c.execute(args) {
		c.stop("missing return")
	}
	return true
}

func (c *checker) outputsCall(s scope, x *ir.CallExpr, f *ir.Func) value {
	args := make(scope, len(f.Params))
	writes := map[int]int{}
	for i, p := range f.Params {
		a := x.Args[i]
		args[i].name = p.Name
		ptr, reference := p.Type.(*ast.PointerType)
		if !reference && !p.Mutable {
			args[i].v = c.eval(s, a)
			continue
		}
		if reference && ptr.Elem == ast.IntType {
			args[i].v = c.addressOfInt(s, a)
			continue
		}
		if reference {
			if addr, ok := a.(*ir.UnaryExpr); ok && addr.Operator == "&" {
				a = addr.Operand
			} else {
				id, ok := a.(*ir.IdentExpr)
				if !ok || s.find(id.Name) < 0 || !s[s.find(id.Name)].v.indirect {
					c.stop("expected output address")
				}
			}
		}
		id, ok := a.(*ir.IdentExpr)
		if !ok {
			c.stop("expected separate local outputs")
		}
		slot := s.find(id.Name)
		if slot < 0 || slot < len(c.fn.Params) && !s[slot].v.indirect {
			c.stop("expected local output")
		}
		if _, bound := writes[slot]; bound {
			c.stop("overlapping output slots")
		}
		writes[slot] = i
		old := s[slot].v
		if old.fields != nil {
			c.exclusive(s, slot)
		}
		if old.mem != nil {
			if old.mem.borrowed {
				c.stop("borrowed output storage")
			}
			for j, b := range s {
				if j != slot && b.v.mem != nil && b.v.mem.storage == old.mem.storage {
					c.stop("aliased output storage")
				}
			}
		}
		args[i].v = old
		if reference {
			if _, record := ptr.Elem.(*ast.StructType); !record {
				args[i].v = value{indirect: true}
			}
		}
	}
	for _, cl := range f.Contracts {
		if cl.Kind == "requires" && c.eval(args, cl.Condition).lo != 1 {
			c.stop("invalid output call precondition")
		}
	}
	result := c.specialize(f, args)
	for slot, i := range writes {
		v := args[i].v
		if v.indirect {
			if v.written == nil {
				c.stop("uninitialized output")
			}
			if !s[slot].v.indirect {
				v = *v.written
			}
		}
		s[slot].v = v
	}
	return result
}

// Share a fresh list with several destinations. Once published, the
// proof allows reads only, so a later write cannot leave stale facts.
func (c *checker) publishList(s scope, e ir.Expr) value {
	id, ok := e.(*ir.IdentExpr)
	if !ok || s.find(id.Name) < len(c.fn.Params) || !intList(e.Type()) {
		c.stop("expected a local integer list")
	}
	v := s[s.find(id.Name)].v
	if v.mem == nil {
		c.stop("unknown list")
	}
	if v.mem.borrowed && !v.published {
		c.stop("cannot publish borrowed storage")
	}
	for i, b := range s {
		if i != s.find(id.Name) && b.v.mem != nil && b.v.mem.storage == v.mem.storage {
			c.stop("aliased source list")
		}
	}
	v.mem = &view{&storage{cells: v.mem.cells, borrowed: true}, v.mem.start, v.mem.end}
	v.published = true
	s[s.find(id.Name)].v = v
	return v
}

func (c *checker) outputWrite(s scope, t *ir.DerefAssignStmt) bool {
	id, ok := t.Target.(*ir.IdentExpr)
	if !ok {
		return false
	}
	i := s.find(id.Name)
	if i < 0 || !s[i].v.indirect {
		return false
	}
	if t.Operator != "" {
		c.stop("cannot update opaque slot")
	}
	var v value
	if intList(t.Value.Type()) {
		v = c.publishList(s, t.Value)
	} else {
		v = c.eval(s, t.Value)
		if v.ref == nil {
			c.stop("expected a live integer reference")
		}
	}
	s[i].v.written = &v
	return true
}

// Box a scalar when its address outlives its declaring block. The direct
// local can still be assigned, but subsequent reads go through the box.
func (c *checker) addressOfInt(s scope, e ir.Expr) value {
	a, ok := e.(*ir.UnaryExpr)
	if !ok || a.Operator != "&" || a.Operand.Type() != ast.IntType || c.split {
		c.stop("expected address of a local integer on a deterministic path")
	}
	id, ok := a.Operand.(*ir.IdentExpr)
	if !ok {
		c.stop("expected a local integer")
	}
	slot := s.find(id.Name)
	if slot < len(c.fn.Params) {
		c.stop("cannot export parameter address")
	}
	for _, b := range s {
		if b.v.pointer == slot+1 {
			c.stop("existing local pointer")
		}
	}
	if s[slot].v.box == nil {
		s[slot].v.box = &node{s[slot].v}
	}
	return value{ref: s[slot].v.box}
}

func (c *checker) narrowStringCell(s scope, e ir.Expr, op string, v value) bool {
	size, ok := e.(*ir.LenExpr)
	if !ok || size.Value.Type() != ast.StringType {
		return true
	}
	elem, ok := size.Value.(*ir.IndexExpr)
	if !ok {
		return true
	}
	id, ok := elem.Collection.(*ir.IdentExpr)
	if !ok || s.find(id.Name) < 0 || s[s.find(id.Name)].v.mem == nil {
		return true
	}
	m, lo, hi := c.index(s, elem)
	if lo != hi {
		return true
	}
	slot := scope{{"cell", m.cells[lo]}}
	if !narrow(slot, &ir.IdentExpr{Name: "cell"}, op, v) {
		return false
	}
	cells := maps.Clone(m.cells)
	cells[lo] = slot[0].v
	next := &storage{cells: cells, borrowed: m.borrowed}
	for i, b := range s {
		if old := b.v.mem; old != nil && old.storage == m.storage {
			s[i].v.mem = &view{next, old.start, old.end}
		}
	}
	return true
}
