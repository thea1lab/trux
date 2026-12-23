package verify

import (
	"maps"
	"slices"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
)

// Fixed arrays have rectangular shape. Keep the innermost arrays as rows,
// with the leading dimensions in row-major order. Jagged accesses instead select rows by their individual lengths.
func fixedMatrix(t ast.Type) bool {
	a, ok := t.(*ast.ArrayType)
	if !ok {
		return false
	}
	_, ok = a.Elem.(*ast.ArrayType)
	return ok
}

type matrixAccess struct {
	root   ir.Expr
	matrix value
	axes   []value
	rows   []int
	offset value
	rowID  *dynamicList
}

// Check each subscript before computing any offsets. In particular, asking
// for len(a[i]) still requires i to be in bounds.
func (c *checker) matrixAccess(s scope, x *ir.IndexExpr) matrixAccess {
	if row, ok := x.Collection.(*ir.IndexExpr); ok && jagged(row.Collection.Type()) {
		return c.jaggedAccess(s, x, row)
	}
	var path []*ir.IndexExpr
	var root ir.Expr = x
	for {
		step, ok := root.(*ir.IndexExpr)
		if !ok {
			break
		}
		path = append(path, step)
		root = step.Collection
	}
	slices.Reverse(path)
	a := matrixAccess{root: root, matrix: c.nestedValue(s, root), rows: []int{0}}
	for _, step := range path {
		c.charge(1)
		dim, ok := step.Collection.Type().(*ast.ArrayType)
		if !ok {
			c.stop("expected fixed array dimensions")
		}
		i := c.eval(s, step.Index)
		if i.lo < 0 || i.hi >= int64(dim.Length) {
			c.Pos = step.Pos
			c.stop("cannot prove nested array index within bounds")
		}
		a.axes = append(a.axes, i)
		a.offset = c.math(s, "+", c.math(s, "*", a.offset, point(int64(dim.Length))), i)
		if fixedMatrix(dim) {
			// Expand only candidate rows, preserving gaps between dimensions.
			n := len(a.rows) * int(i.hi-i.lo+1)
			c.charge(n)
			next := make([]int, 0, n)
			for _, prefix := range a.rows {
				for j := int(i.lo); j <= int(i.hi); j++ {
					next = append(next, prefix*dim.Length+j)
				}
			}
			a.rows = next
		}
	}
	return a
}

func (m view) columns(col value) (int, int) {
	return m.start + int(col.lo), m.start + int(min(col.hi, int64(m.end-m.start-1)))
}

func (c *checker) matrixRead(a matrixAccess) value {
	for store := a.matrix.stores; store != nil && store.axes != nil; store = store.previous {
		c.charge(len(a.axes))
		same, disjoint := true, false
		for k, i := range a.axes {
			same = same && i.same(store.axes[k])
			// For an arbitrary input two row indices may name the same
			// backing storage. Only distinct columns in the same row
			// are guaranteed independent in that case.
			if a.matrix.rows != nil || k == 1 && a.axes[0].same(store.axes[0]) {
				disjoint = disjoint || compare("!=", i, store.axes[k]).lo == 1
			}
		}
		if same {
			return store.item
		}
		if !disjoint {
			break
		}
	}
	col := a.axes[len(a.axes)-1]
	version := value{dynamic: a.rowID, rows: a.matrix.rows, stores: a.matrix.stores}
	if a.matrix.rows == nil {
		return c.identify(c.domain(a.rowID.element, 0), "jagged index", version, col)
	}
	cells := *a.matrix.rows
	first := cells[a.rows[0]]
	v := first.cells[first.start+int(col.lo)]
	for _, r := range a.rows {
		m := cells[r]
		lo, hi := m.columns(col)
		c.charge(hi - lo + 1)
		for j := lo; j <= hi; j++ {
			v = join(v, m.cells[j])
		}
	}
	if a.rowID != nil && v.source == 0 {
		return c.identify(v, "jagged index", version, col)
	}
	if a.offset.lo != a.offset.hi && v.source == 0 {
		return c.identify(v, "matrix index", value{rows: a.matrix.rows}, a.offset)
	}
	return v
}

// A row borrowed into a local or a record must not keep a stale version
// when the matrix is updated, including through a mutable call.
func (c *checker) exclusiveMatrix(s scope, slot int, targets []int) {
	rows := s[slot].v.rows
	c.charge(len(s) + len(*rows))
	storageSet := make(map[*storage]bool)
	if targets == nil {
		for _, row := range *rows {
			storageSet[row.storage] = true
		}
	} else {
		for _, r := range targets {
			storageSet[(*rows)[r].storage] = true
		}
	}
	for i, b := range s {
		if i != slot && b.v.rows == rows || b.v.mem != nil && storageSet[b.v.mem.storage] {
			c.stop("write through aliased row")
		}
		if b.v.fields != nil {
			c.charge(len(*b.v.fields))
			for _, field := range *b.v.fields {
				if field.rows == rows {
					c.stop("row belongs to a live struct")
				}
			}
		}
	}
}

func (c *checker) matrixWrite(s scope, t *ir.IndexAssignStmt) {
	a := c.matrixAccess(s, t.Target)
	id, ok := a.root.(*ir.IdentExpr)
	if !ok {
		c.stop("expected a local matrix or mutable parameter")
	}
	slot := s.find(id.Name)
	if slot < len(c.fn.Params) && !c.fn.Params[slot].Mutable {
		c.stop("write to borrowed input")
	}
	if a.matrix.rows != nil {
		c.exclusiveMatrix(s, slot, a.rows)
	}
	item := c.eval(s, t.Value)
	if t.Operator != "" {
		if t.Value.Type() != ast.IntType {
			c.stop("expected integer update")
		}
		item = c.math(s, t.Operator, c.matrixRead(a), item)
	}
	v := &s[slot].v
	if a.matrix.rows == nil {
		v.stores = &indexedStore{axes: a.axes, item: item, previous: v.stores}
		return
	}
	rows := slices.Clone(*a.matrix.rows)
	col := a.axes[len(a.axes)-1]
	symbolic := len(a.rows) > 1 || col.lo != col.hi
	for _, r := range a.rows {
		m := rows[r]
		if m.sharedRow {
			c.stop("shared list row update")
		}
		lo, hi := m.columns(col)
		c.charge(len(m.cells) + hi - lo + 1)
		cells := maps.Clone(m.cells)
		for j := lo; j <= hi; j++ {
			if symbolic {
				cells[j] = join(cells[j], item)
			} else {
				cells[j] = item
			}
		}
		rows[r].storage = &storage{cells: cells, borrowed: true}
	}
	v.rows = &rows
	if symbolic || v.stores != nil {
		v.stores = &indexedStore{axes: a.axes, item: item, previous: v.stores}
	}
}
