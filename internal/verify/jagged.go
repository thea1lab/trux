package verify

import (
	"maps"
	"math"
	"slices"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
)

func jagged(t ast.Type) bool {
	sequence := func(t ast.Type) bool {
		switch t.(type) {
		case *ast.ListType, *ast.SliceType:
			return true
		}
		return false
	}
	row, ok := ast.ElementType(t)
	if !ok || !sequence(t) || !sequence(row) {
		return false
	}
	elem, _ := ast.ElementType(row)
	return scalarElement(elem)
}

func replacesRow(stmts []ir.Stmt, name string) bool {
	for _, stmt := range stmts {
		switch t := stmt.(type) {
		case *ir.IndexAssignStmt:
			if named(t.Target.Collection, name) {
				return true
			}
		case *ir.IfStmt:
			if replacesRow(t.Then, name) || replacesRow(t.Else, name) {
				return true
			}
		case *ir.ForStmt:
			if replacesRow(t.Body, name) {
				return true
			}
		case *ir.ForRangeStmt:
			if replacesRow(t.Body, name) {
				return true
			}
		case *ir.SwitchStmt:
			for _, sc := range t.Cases {
				if replacesRow(sc.Body, name) {
					return true
				}
			}
		}
	}
	return false
}

// The identity of len(xs[r]) survives element writes, but not a change
// to the shape. Only the identity cache is shared across proof branches.
type rowShape struct {
	*rowCache
	bounds map[*dynamicList]value
}

type rowCache struct {
	ids map[rowKey]*dynamicList
}

type rowKey struct {
	lo, hi int64
	source int
}

func newShape() *rowShape {
	return &rowShape{
		rowCache: &rowCache{ids: make(map[rowKey]*dynamicList)},
		bounds:   make(map[*dynamicList]value),
	}
}

func (shape *rowShape) identity(r value, elem ast.Type) *dynamicList {
	if r.source == 0 && r.lo != r.hi {
		return &dynamicList{element: elem}
	}
	key := rowKey{r.lo, r.hi, r.source}
	if r.lo == r.hi {
		key.source = 0
	}
	if shape.ids[key] == nil {
		shape.ids[key] = &dynamicList{element: elem}
	}
	return shape.ids[key]
}

func (c *checker) jaggedRow(s scope, row *ir.IndexExpr) (value, value, value) {
	id, ok := row.Collection.(*ir.IdentExpr)
	if !ok || s.find(id.Name) < 0 {
		c.stop("expected a named jagged collection")
	}
	xs := s[s.find(id.Name)].v
	if xs.shape == nil {
		c.stop("unknown jagged storage")
	}
	r := c.eval(s, row.Index)
	elem, _ := ast.ElementType(row.Type())
	token := xs.shape.identity(r, elem)
	size := value{hi: math.MaxInt64, lengthOf: token}
	if xs.rows == nil {
		if !xs.containsIndex(r) {
			c.Pos = row.Pos
			c.stop("unproved row bounds")
		}
	} else {
		if r.lo < 0 || r.hi >= int64(len(*xs.rows)) {
			c.Pos = row.Pos
			c.stop("unproved row bounds")
		}
		c.charge(int(r.hi-r.lo) + 1)
		size.lo, size.hi = math.MaxInt64, 0
		for k := r.lo; k <= r.hi; k++ {
			m := (*xs.rows)[k]
			if m.cells == nil {
				c.stop("unknown nested row")
			}
			n := int64(m.end - m.start)
			size.lo = min(size.lo, n)
			size.hi = max(size.hi, n)
		}
	}
	if bound, ok := xs.shape.bounds[token]; ok {
		size.lo = max(size.lo, bound.lo)
		size.hi = min(size.hi, bound.hi)
		if size.lo > size.hi {
			c.stop("inconsistent row length")
		}
	}
	return xs, r, c.identify(size, "len", value{dynamic: token}, point(0))
}

func (c *checker) narrowRowLength(s scope, e ir.Expr, op string, b value) bool {
	size, ok := e.(*ir.LenExpr)
	if !ok {
		return true
	}
	row, ok := size.Value.(*ir.IndexExpr)
	if !ok || !jagged(row.Collection.Type()) {
		return true
	}
	xs, _, n := c.jaggedRow(s, row)
	bound := n
	if !narrowValue(s, &bound, ast.IntType, op, b) {
		return false
	}
	if bound.lo == n.lo && bound.hi == n.hi {
		return true
	}
	shape := *xs.shape
	c.charge(1 + len(shape.bounds))
	shape.bounds = maps.Clone(shape.bounds)
	shape.bounds[n.lengthOf] = bound
	s[s.find(row.Collection.(*ir.IdentExpr).Name)].v.shape = &shape
	return true
}

func (c *checker) jaggedAccess(s scope, x, row *ir.IndexExpr) matrixAccess {
	xs, r, n := c.jaggedRow(s, row)
	col := c.eval(s, x.Index)
	if col.lo < 0 || compare("<", col, n).lo != 1 {
		c.Pos = x.Pos
		c.stop("unproved jagged column bounds")
	}
	a := matrixAccess{root: row.Collection, matrix: xs, axes: []value{r, col}, rowID: n.lengthOf}
	if xs.rows != nil {
		// The guard can exclude empty or shorter rows. Each remaining row
		// contributes only its own valid columns.
		for k := r.lo; k <= r.hi; k++ {
			m := (*xs.rows)[k]
			length := int64(m.end - m.start)
			if n.lo <= length && length <= n.hi && col.lo < length {
				a.rows = append(a.rows, int(k))
			}
		}
		if len(a.rows) == 0 {
			c.stop("no feasible jagged cell")
		}
	}
	return a
}

// After a conditional cell write the row lengths still hold. Drop the
// branch-specific stores and give subsequent reads a new identity so they
// cannot compare equal to an entry snapshot merely because both lack stores.
func (c *checker) mergeJagged(dst *value, a, b value) {
	if dst.shape == nil || a.shape == nil || b.shape == nil ||
		a.shape.rowCache != dst.shape.rowCache || b.shape.rowCache != dst.shape.rowCache {
		c.stop("conditional change to jagged shape")
	}
	dst.lo, dst.hi = min(a.lo, b.lo), max(a.hi, b.hi)
	if a.rows == b.rows && a.stores == b.stores {
		dst.rows, dst.stores = a.rows, a.stores
		return
	}
	if dst.rows == nil {
		// An empty history node marks unknown contents after a join.
		dst.stores = &indexedStore{}
		return
	}
	dst.stores = nil
	c.charge(len(*dst.rows))
	rows := slices.Clone(*dst.rows)
	for i := range rows {
		x, y := (*a.rows)[i], (*b.rows)[i]
		if x == y {
			rows[i] = x
			continue
		}
		// Only stored cells need a join. Missing entries are zero.
		c.charge(len(x.cells) + len(y.cells))
		cells := make(map[int]value)
		for j, v := range x.cells {
			cells[j] = join(v, y.cells[j])
		}
		for j, v := range y.cells {
			if _, ok := x.cells[j]; !ok {
				cells[j] = join(point(0), v)
			}
		}
		rows[i].storage = &storage{cells: cells, borrowed: true}
	}
	dst.rows = &rows
}
