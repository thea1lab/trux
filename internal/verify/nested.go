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
			if _, fresh := elem.(*ir.MakeExpr); !fresh || !jagged(x.Type()) {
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
			if fixedMatrix(elem.Type()) {
				inner := c.nestedValue(s, elem)
				rows = append(rows, (*inner.rows)...)
				continue
			}
			row := c.collection(s, elem)
			row.borrowed = true
			rows = append(rows, row)
		}
	case *ir.MakeExpr:
		t, ok := x.Type().(*ast.SliceType)
		if !ok {
			c.stop("expected nested slice")
		}
		if _, list := t.Elem.(*ast.ListType); list {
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
	if jagged(e.Type()) {
		return value{rows: &rows, shape: newShape()}
	}
	return value{rows: &rows}
}

func (c *checker) nestedWrite(s scope, t *ir.IndexAssignStmt) {
	x := t.Target
	if r, ok := x.Collection.(*ir.IndexExpr); ok && (fixedMatrix(r.Collection.Type()) || jagged(r.Collection.Type())) {
		if collectionType(x.Type()) {
			c.stop("unsupported array row replacement")
		}
		c.matrixWrite(s, t)
		return
	}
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
		if _, fresh := t.Value.(*ir.ListLiteral); fresh && slot >= len(c.fn.Params) {
			next = c.collection(s, t.Value)
			next.borrowed = true
		} else if intList(t.Value.Type()) {
			next = *c.publishList(s, t.Value).mem
			next.sharedRow = true
		} else {
			next = c.takeRow(s, t.Value)
		}
	}
	updated := slices.Clone(rows)
	updated[idx] = next
	s[slot].v.rows = &updated
	if jagged(row.Collection.Type()) {
		s[slot].v.shape = newShape()
		s[slot].v.stores = nil
	}
}

func (c *checker) matrixDomain(t *ast.ArrayType) value {
	count := 1
	row := t
	for fixedMatrix(row) {
		if row.Length > c.limit/count {
			c.stop("matrix exceeds work limit")
		}
		count *= row.Length
		row = row.Elem.(*ast.ArrayType)
	}
	if row == t || !scalarElement(row.Elem) {
		c.stop("expected fixed scalar array rows")
	}
	// Check by division before multiplying dimensions or allocating cells.
	c.charge(count)
	if row.Length > (c.limit-c.Work)/count {
		c.stop("matrix exceeds work limit")
	}
	c.charge(count * row.Length)
	rows := make([]view, count)
	for i := range rows {
		cells := make(map[int]value, row.Length)
		for j := range row.Length {
			c.fieldID++
			cells[j] = c.domain(row.Elem, len(c.fn.Params)+c.fieldID)
		}
		rows[i] = view{&storage{cells: cells, borrowed: true}, 0, row.Length}
	}
	return value{rows: &rows}
}

// Narrow one row on a copy so that assumptions stay local to this path.
func (c *checker) constrainRow(s scope, x *ir.IndexExpr, lo, hi value) bool {
	if !fixedMatrix(x.Collection.Type()) {
		return true
	}
	a := c.matrixAccess(s, x)
	if len(a.rows) != 1 {
		return true
	}
	k := a.rows[0]
	rows := slices.Clone(*a.matrix.rows)
	cells := maps.Clone(rows[k].cells)
	c.charge(len(rows) + len(cells))
	for i, v := range cells {
		v.lo = max(v.lo, lo.lo)
		v.hi = min(v.hi, hi.hi)
		if v.lo > v.hi {
			return false
		}
		cells[i] = v
	}
	rows[k].storage = &storage{cells: cells, borrowed: true}
	switch root := a.root.(type) {
	case *ir.IdentExpr:
		s[s.find(root.Name)].v = value{rows: &rows}
	case *ir.FieldExpr:
		id, ok := root.Object.(*ir.IdentExpr)
		if !ok {
			return true
		}
		slot := s.find(id.Name)
		if slot < 0 || s[slot].v.fields == nil {
			return true
		}
		fields := maps.Clone(*s[slot].v.fields)
		fields[root.Field] = value{rows: &rows}
		s[slot].v.fields = &fields
	}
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
