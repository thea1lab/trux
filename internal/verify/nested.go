package verify

import (
	"maps"
	"slices"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
)

func nested(t ast.Type) bool {
	elem, ok := ast.ElementType(t)
	if !ok {
		return false
	}
	_, ok = ast.ElementType(elem)
	return ok
}

func (c *checker) nestedValue(s scope, e ir.Expr) value {
	var rows []view
	switch x := e.(type) {
	case *ir.IdentExpr:
		if i := s.find(x.Name); i >= 0 && s[i].v.rows != nil {
			return s[i].v
		}
		c.stop("unknown nested storage")
	case *ir.FieldExpr:
		obj := c.eval(s, x.Object)
		if obj.fields == nil || (*obj.fields)[x.Field].rows == nil {
			c.stop("unknown nested field")
		}
		return (*obj.fields)[x.Field]
	case *ir.ListLiteral:
		for _, elem := range x.Elements {
			if _, fresh := elem.(*ir.MakeExpr); !fresh || !intSlice(elem.Type()) {
				c.stop("expected a freshly allocated slice row")
			}
			row := c.collection(s, elem)
			row.borrowed = true
			rows = append(rows, row)
		}
	case *ir.ArrayLiteral:
		c.charge(len(x.Elements))
		for _, elem := range x.Elements {
			if _, ok := elem.(*ir.ArrayLiteral); !ok {
				c.stop("expected fresh array rows")
			}
			row := c.collection(s, elem)
			row.borrowed = true
			rows = append(rows, row)
		}
	case *ir.MakeExpr:
		if row, ok := x.Type().(*ast.SliceType); ok && intList(row.Elem) {
			n := c.eval(s, x.Len)
			if n.lo != n.hi || n.lo < 0 || n.lo > int64(c.limit-c.Work) {
				c.stop("unknown list row count")
			}
			c.charge(int(n.lo))
			rows = make([]view, n.lo)
			for i := range rows {
				rows[i] = view{&storage{borrowed: true}, 0, 0}
			}
			break
		}
		t, ok := x.Type().(*ast.SliceType)
		if !ok {
			c.stop("expected nested slice")
		}
		if _, ok := t.Elem.(*ast.SliceType); !ok {
			c.stop("expected slice rows")
		}
		n := c.eval(s, x.Len)
		if n.lo < 0 || n.lo != n.hi || n.hi > int64(c.limit-c.Work) {
			c.stop("invalid nested length")
		}
		c.charge(int(n.lo))
		rows = make([]view, n.lo)
		for i := range rows {
			rows[i] = view{&storage{cells: map[int]value{}, borrowed: true}, 0, 0}
		}
	case *ir.CloneExpr:
		src := c.nestedValue(s, x.Value)
		c.charge(len(*src.rows))
		for _, m := range *src.rows {
			c.charge(len(m.cells))
			rows = append(rows, view{&storage{cells: maps.Clone(m.cells), borrowed: true}, m.start, m.end})
		}
	default:
		c.stop("unsupported nested source")
	}
	return value{rows: &rows}
}

func (c *checker) nestedWrite(s scope, t *ir.IndexAssignStmt) {
	x := t.Target
	row, cell := x, false
	if r, ok := x.Collection.(*ir.IndexExpr); ok {
		row = r
		cell = true
	}
	slot, idx := c.row(s, row)
	if slot < len(c.fn.Params) && (c.before == nil || cell) || t.Operator != "" {
		c.stop("unsupported row mutation")
	}
	rows := *s[slot].v.rows
	old := rows[idx]
	c.charge(len(s) + len(rows) + len(old.cells))
	if cell && intList(row.Type()) {
		c.stop("shared list row update")
	}
	if cell && old.cells == nil {
		c.stop("unknown nested row")
	}
	for _, b := range s {
		if b.v.mem != nil && b.v.mem.storage == old.storage || b.v.rows == s[slot].v.rows && b.name != s[slot].name {
			c.stop("write through aliased row")
		}
		if b.v.fields != nil {
			for _, field := range *b.v.fields {
				if field.rows == s[slot].v.rows {
					c.stop("row belongs to a live struct")
				}
			}
		}
	}
	var next view
	if cell {
		_, lo, hi := c.index(s, x)
		if lo != hi {
			c.stop("ambiguous row write")
		}
		next = view{&storage{cells: maps.Clone(old.cells), borrowed: true}, old.start, old.end}
		next.cells[lo] = c.eval(s, t.Value)
	} else {
		if intList(t.Value.Type()) {
			next = *c.publishList(s, t.Value).mem
		} else {
			next = c.takeRow(s, t.Value)
		}
	}
	updated := slices.Clone(rows)
	updated[idx] = next
	s[slot].v.rows = &updated
}

func (c *checker) matrixDomain(t *ast.ArrayType) value {
	row, ok := t.Elem.(*ast.ArrayType)
	if !ok || row.Elem != ast.IntType {
		c.stop("expected integer matrix field")
	}
	c.charge(t.Length)
	rows := make([]view, t.Length)
	for i := range rows {
		c.charge(row.Length)
		cells := map[int]value{}
		for j := range row.Length {
			c.fieldID++
			cells[j] = c.domain(ast.IntType, len(c.fn.Params)+c.fieldID)
		}
		rows[i] = view{&storage{cells: cells, borrowed: true}, 0, row.Length}
	}
	return value{rows: &rows}
}

// Narrow one row on a copy so that assumptions stay local to this path.
func (c *checker) constrainRow(s scope, x *ir.IndexExpr, lo, hi value) bool {
	field, ok := x.Collection.(*ir.FieldExpr)
	if !ok {
		return true
	}
	id, ok := field.Object.(*ir.IdentExpr)
	if !ok {
		return true
	}
	slot := s.find(id.Name)
	if slot < 0 || s[slot].v.fields == nil {
		return true
	}
	fields := maps.Clone(*s[slot].v.fields)
	old := fields[field.Field].rows
	if old == nil {
		return true
	}
	k := c.eval(s, x.Index)
	if k.lo != k.hi || k.lo < 0 || k.hi >= int64(len(*old)) {
		return true
	}
	rows := slices.Clone(*old)
	cells := maps.Clone(rows[k.lo].cells)
	c.charge(len(rows) + len(cells))
	for i, v := range cells {
		v.lo = max(v.lo, lo.lo)
		v.hi = min(v.hi, hi.hi)
		if v.lo > v.hi {
			return false
		}
		cells[i] = v
	}
	rows[k.lo].storage = &storage{cells: cells, borrowed: true}
	fields[field.Field] = value{rows: &rows}
	s[slot].v.fields = &fields
	return true
}

func intSlice(t ast.Type) bool {
	slice, ok := t.(*ast.SliceType)
	return ok && slice.Elem == ast.IntType
}

// Transfer an unaliased local slice into a container. Consume its binding
// so no later local write can invalidate the stored version.
func (c *checker) takeRow(s scope, e ir.Expr) view {
	m := c.collection(s, e)
	switch x := e.(type) {
	case *ir.MakeExpr:
	case *ir.IdentExpr:
		slot := s.find(x.Name)
		if slot < len(c.fn.Params) || m.borrowed || !intSlice(e.Type()) {
			c.stop("expected owned slice")
		}
		for i, b := range s {
			if i != slot && b.v.mem != nil && b.v.mem.storage == m.storage {
				c.stop("live alias of transferred slice")
			}
		}
		s[slot].v = value{}
	default:
		c.stop("expected a fresh slice")
	}
	m.borrowed = true
	return m
}
