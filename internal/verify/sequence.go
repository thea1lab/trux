package verify

import (
	"maps"
	"slices"
	"strconv"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
)

func collectionType(t ast.Type) bool {
	_, sequence := ast.ElementType(t)
	_, dict := t.(*ast.MapType)
	return sequence || dict
}

func scalarElement(elem ast.Type) bool {
	return ast.IsNumericType(elem) || elem == ast.BoolType || elem == ast.StringType
}

// Enumerate lengths, keeping each element symbolic. Only an unconditional
// upper bound from a top-level requires clause may restrict the search.
func (c *checker) sequenceInputs() bool {
	index := -1
	for i, p := range c.fn.Params {
		if _, ok := ast.ElementType(p.Type); ok {
			if index != -1 {
				c.stop("multiple sequence inputs")
			}
			index = i
		}
	}
	if index < 0 {
		return false
	}
	param := c.fn.Params[index]
	elem, _ := ast.ElementType(param.Type)
	if jagged(param.Type) {
		c.symbolicSequence(index, elem)
		return true
	}
	if !fixedMatrix(param.Type) && !scalarElement(elem) {
		c.stop("unsupported input elements")
	}
	low, high := 0, -1
	if array, ok := param.Type.(*ast.ArrayType); ok {
		low, high = array.Length, array.Length
	} else {
		for _, cl := range c.fn.Contracts {
			b, ok := cl.Condition.(*ir.BinaryExpr)
			if cl.Kind != "requires" || !ok || b.Operator != "<=" && b.Operator != "==" {
				continue
			}
			length, ok := b.Left.(*ir.LenExpr)
			if !ok {
				continue
			}
			id, ok := length.Value.(*ir.IdentExpr)
			lit, constant := b.Right.(*ir.IntLiteral)
			if ok && id.Name == param.Name && constant {
				n, err := strconv.Atoi(lit.Value)
				if err == nil && n >= 0 && (high < 0 || n < high) {
					high = n
				}
			}
		}
		// Enumerating 0..high costs at least high*(high+1)/2 cells.
		// Use division so even a maximum int bound cannot overflow.
		if high < 0 || high > 0 && high/2 > c.limit/high {
			c.symbolicSequence(index, elem)
			return true
		}
	}
	if high < 0 || high > c.limit {
		c.stop("expected bounded collection length (requires len(input) <= N)")
	}
	witnessed := false
	for n := low; n <= high; n++ {
		c.charge(n + 1)
		env := scope{}
		for i, p := range c.fn.Params {
			if p.Mutable && i != 0 {
				c.stop("mutable parameter")
			}
			if i != index {
				env = append(env, binding{p.Name, c.domain(p.Type, i+1)})
				continue
			}
			if fixedMatrix(p.Type) {
				env = append(env, binding{p.Name, c.matrixDomain(p.Type.(*ast.ArrayType))})
				continue
			}
			cells := make(map[int]value, n)
			for j := 0; j < n; j++ {
				c.fieldID++
				cells[j] = c.domain(elem, len(c.fn.Params)+c.fieldID)
			}
			_, handle := p.Type.(*ast.ListType)
			var capLo, capHi int64
			if handle {
				capLo = int64(n)
				capHi = 1 << 30
			}
			env = append(env, binding{p.Name, value{mem: &view{&storage{cells: cells, borrowed: !p.Mutable, capLo: capLo, capHi: capHi}, 0, n}, listHandle: handle}})
		}
		live := true
		for _, cl := range c.fn.Contracts {
			c.Pos = cl.Pos
			if cl.Kind == "requires" && !c.assume(env, cl.Condition, true) {
				live = false
				break
			}
		}
		if !live {
			continue
		}
		if !witnessed {
			witnessed = true
			for _, cl := range c.fn.Contracts {
				if cl.Kind == "requires" && c.eval(env, cl.Condition).lo != 1 {
					witnessed = false
					break
				}
			}
		}
		if c.execute(env) {
			c.stop("missing return")
		}
	}
	if !witnessed {
		c.stop("no satisfiable collection domain established")
	}
	return true
}

// For a sequence without a small bound, quantify over the length and identify elements
// on demand. No allocation or iteration depends on the caller's length.
func (c *checker) symbolicSequence(index int, elem ast.Type) {
	env := make(scope, len(c.fn.Params))
	for i, p := range c.fn.Params {
		c.charge(1)
		if p.Mutable && (i != 0 || i != index) {
			c.stop("expected one leading mutable collection")
		}
		if i == index {
			v := c.unknownList(elem)
			if jagged(p.Type) {
				v.shape = newShape()
			} else if _, list := p.Type.(*ast.ListType); list && p.Mutable {
				// Cover the verifier's full list domain. Actual callers specialize
				// the body with their own storage and must still prove growth fits.
				v.hi = 1 << 30
				v.symbolicList = true
			}
			env[i] = binding{p.Name, v}
		} else {
			env[i] = binding{p.Name, c.domain(p.Type, i+1)}
		}
	}
	for _, cl := range c.fn.Contracts {
		c.Pos = cl.Pos
		if cl.Kind == "requires" && !c.assume(env, cl.Condition, true) {
			c.stop("no satisfiable collection domain established")
		}
	}
	// Check an independent witness without relying on the assumed relation.
	witness := slices.Clone(env)
	for i, b := range witness {
		if c.fn.Params[i].Type == ast.IntType {
			witness[i].v = point(b.v.lo)
			if b.v.rangeOf == env[index].v.dynamic {
				witness[index].v.lo = max(witness[index].v.lo, b.v.lo+1)
			}
		}
	}
	if witness[index].v.lo > witness[index].v.hi {
		c.stop("no satisfiable collection domain established")
	}
	witness[index].v.hi = witness[index].v.lo
	if env[index].v.shape != nil {
		// Rebuild row constraints with the witness indices. Distinct index
		// parameters can now select the same row.
		witness[index].v.shape = newShape()
		for _, cl := range c.fn.Contracts {
			if cl.Kind == "requires" && !c.assume(witness, cl.Condition, true) {
				c.stop("no satisfiable jagged domain established")
			}
		}
	}
	for _, cl := range c.fn.Contracts {
		if cl.Kind == "requires" && c.eval(witness, cl.Condition).lo != 1 {
			c.stop("no satisfiable collection domain established")
		}
	}
	if c.execute(env) {
		c.stop("missing return")
	}
}

func (c *checker) allBetween(s scope, x *ir.CallExpr) value {
	if g := c.readGrid(s, x.Args[0], false); g != nil {
		lo, hi := c.eval(s, x.Args[1]), c.eval(s, x.Args[2])
		if g.elem.lo >= lo.hi && g.elem.hi <= hi.lo {
			return truth(true)
		}
		return value{hi: 1}
	}
	m := c.collection(s, x.Args[0])
	lo, hi := c.eval(s, x.Args[1]), c.eval(s, x.Args[2])
	c.charge(m.end - m.start)
	result := truth(true)
	for i := m.start; i < m.end; i++ {
		a, b := compare("<=", lo, m.cells[i]), compare("<=", m.cells[i], hi)
		if a.hi == 0 || b.hi == 0 {
			return truth(false)
		}
		if a.lo == 0 || b.lo == 0 {
			result = value{hi: 1}
		}
	}
	return result
}

func (c *checker) constrainElements(s scope, x *ir.CallExpr) bool {
	if row, ok := x.Args[0].(*ir.IndexExpr); ok {
		return c.constrainRow(s, row, c.eval(s, x.Args[1]), c.eval(s, x.Args[2]))
	}
	id, ok := x.Args[0].(*ir.IdentExpr)
	if !ok {
		return true
	}
	if g := c.readGrid(s, id, false); g != nil {
		if g.op != "table" {
			return true
		}
		next := *g
		next.elem.lo = max(next.elem.lo, c.eval(s, x.Args[1]).lo)
		next.elem.hi = min(next.elem.hi, c.eval(s, x.Args[2]).hi)
		s[s.find(id.Name)].v.grid = &next
		return next.elem.lo <= next.elem.hi
	}
	m := c.collection(s, id)
	lo, hi := c.eval(s, x.Args[1]), c.eval(s, x.Args[2])
	c.charge(len(m.cells) + len(s) + m.end - m.start)
	next := &storage{cells: maps.Clone(m.cells), borrowed: m.borrowed}
	for i := m.start; i < m.end; i++ {
		v := m.cells[i]
		v.lo = max(v.lo, lo.lo)
		v.hi = min(v.hi, hi.hi)
		if v.lo > v.hi {
			return false
		}
		next.cells[i] = v
	}
	for i, b := range s {
		if old := b.v.mem; old != nil && old.storage == m.storage {
			s[i].v.mem = &view{next, old.start, old.end}
		}
	}
	return true
}

func (c *checker) grow(s scope, t *ir.AppendStmt) {
	if x, ok := t.List.(*ir.UnaryExpr); ok && x.Operator == "*" {
		i := c.dereference(s, x.Operand)
		if i != s.find(s[i].name) || !s[i].v.listHandle {
			c.stop("unavailable list pointer")
		}
		step := *t
		step.List = &ir.IdentExpr{Name: s[i].name, Typ: t.List.Type()}
		c.grow(s, &step)
		return
	}
	if i := dynamicSlot(s, t.List); i >= 0 {
		item := c.eval(s, t.Value)
		old := s[i].v
		// In the generic proof the upper endpoint may include a full
		// list. Every actual call replays the append with its own storage.
		if old.lo >= 1<<30 || !old.symbolicList && old.hi >= 1<<30 {
			c.stop("unproved list growth")
		}
		c.resizeDynamic(s, i, "+")
		list := &s[i].v
		list.dynamic.appendedTo = &old
		last := c.math(s, "-", c.dynamicLength(*list), point(1))
		list.stores = &indexedStore{index: last, item: item}
		return
	}
	if x, ok := t.List.(*ir.FieldExpr); ok {
		c.growField(s, x, t.Value)
		return
	}
	if x, ok := t.List.(*ir.IndexExpr); ok {
		c.growRow(s, x, t.Value)
		return
	}
	m := c.collection(s, t.List)
	if m.borrowed || m.start != 0 || m.end >= 1<<30 {
		c.stop("cannot grow this list")
	}
	c.charge(len(s) + len(m.cells))
	if _, ok := t.List.(*ir.IdentExpr); !ok {
		c.stop("expected local list")
	}
	oldLo, oldHi := listCap(m)
	capLo, capHi := growListCap(oldLo, oldHi, int64(m.end+1))
	next := &storage{cells: maps.Clone(m.cells), capLo: capLo, capHi: capHi}
	next.cells[m.end] = c.eval(s, t.Value)
	for i, b := range s {
		if v := b.v.mem; v != nil && v.storage == m.storage {
			if !b.v.listHandle {
				c.stop("append with a live view")
			}
			s[i].v.mem = &view{next, 0, m.end + 1}
		}
	}
}

func (c *checker) reserve(s scope, t *ir.ReserveStmt) {
	if x, ok := t.List.(*ir.UnaryExpr); ok && x.Operator == "*" {
		i := c.dereference(s, x.Operand)
		if i != s.find(s[i].name) || !s[i].v.listHandle {
			c.stop("unavailable list pointer")
		}
		step := *t
		step.List = &ir.IdentExpr{Name: s[i].name, Typ: t.List.Type()}
		c.reserve(s, &step)
		return
	}
	minCap := c.eval(s, t.Capacity)
	if minCap.lo < 0 || minCap.hi > 1<<30 {
		c.stop("unproved list capacity")
	}
	if i := dynamicSlot(s, t.List); i >= 0 {
		return
	}
	m := c.collection(s, t.List)
	if m.borrowed || m.start != 0 {
		c.stop("cannot reserve this list")
	}
	c.charge(len(s) + len(m.cells))
	if _, ok := t.List.(*ir.IdentExpr); !ok {
		c.stop("expected local list")
	}
	oldLo, oldHi := listCap(m)
	nextLo := oldLo
	if minCap.lo > nextLo {
		nextLo = minCap.lo
	}
	nextHi := oldHi
	if minCap.hi > nextHi {
		nextHi = minCap.hi
	}
	next := &storage{cells: maps.Clone(m.cells), capLo: nextLo, capHi: nextHi}
	for i, b := range s {
		if v := b.v.mem; v != nil && v.storage == m.storage {
			if !b.v.listHandle {
				c.stop("reserve with a live view")
			}
			s[i].v.mem = &view{next, 0, m.end}
		}
	}
}

func (c *checker) removeList(s scope, x *ir.ListRemoveExpr) value {
	if u, ok := x.List.(*ir.UnaryExpr); ok && u.Operator == "*" {
		i := c.dereference(s, u.Operand)
		if i != s.find(s[i].name) || !s[i].v.listHandle {
			c.stop("unavailable list pointer")
		}
		step := *x
		step.List = &ir.IdentExpr{Name: s[i].name, Typ: x.List.Type()}
		return c.removeList(s, &step)
	}
	idx := c.eval(s, x.Index)
	if i := dynamicSlot(s, x.List); i >= 0 {
		idx = c.dynamicIndex(s, s[i].v, idx)
		if !s[i].v.containsIndex(idx) {
			c.stop("cannot prove remove index within list bounds")
		}
		removed := c.dynamicElement(s[i].v, idx)
		c.resizeDynamic(s, i, "-")
		return removed
	}
	m := c.collection(s, x.List)
	if m.borrowed || m.start != 0 {
		c.stop("cannot remove from this list")
	}
	if idx.lo < 0 || idx.hi >= int64(m.end) {
		c.stop("cannot prove remove index within list bounds")
	}
	c.charge(len(s) + len(m.cells))
	if _, ok := x.List.(*ir.IdentExpr); !ok {
		c.stop("expected local list")
	}
	lo, hi := int(idx.lo), int(idx.hi)
	removed := m.cells[lo]
	for k := lo + 1; k <= hi; k++ {
		removed = join(removed, m.cells[k])
	}
	nextCells := make(map[int]value, len(m.cells))
	if lo == hi {
		for k := 0; k < m.end; k++ {
			if k < lo {
				if v, ok := m.cells[k]; ok {
					nextCells[k] = v
				}
			} else if k > lo {
				if v, ok := m.cells[k]; ok {
					nextCells[k-1] = v
				}
			}
		}
	} else {
		for k := 0; k < m.end-1; k++ {
			if k < lo {
				if v, ok := m.cells[k]; ok {
					nextCells[k] = v
				}
			} else {
				nextCells[k] = join(m.cells[k], m.cells[k+1])
			}
		}
	}
	capLo, capHi := listCap(m)
	next := &storage{cells: nextCells, capLo: capLo, capHi: capHi}
	for i, b := range s {
		if v := b.v.mem; v != nil && v.storage == m.storage {
			if !b.v.listHandle {
				c.stop("remove with a live view")
			}
			s[i].v.mem = &view{next, 0, m.end - 1}
		}
	}
	return removed
}

func (c *checker) popList(s scope, x *ir.PopExpr) value {
	if u, ok := x.List.(*ir.UnaryExpr); ok && u.Operator == "*" {
		i := c.dereference(s, u.Operand)
		if i != s.find(s[i].name) || !s[i].v.listHandle {
			c.stop("unavailable list pointer")
		}
		step := *x
		step.List = &ir.IdentExpr{Name: s[i].name, Typ: x.List.Type()}
		return c.popList(s, &step)
	}
	if i := dynamicSlot(s, x.List); i >= 0 {
		if s[i].v.lo < 1 {
			c.stop("cannot prove list is non-empty for pop")
		}
		last := c.math(s, "-", c.dynamicLength(s[i].v), point(1))
		old := s[i].v
		removed := c.dynamicElement(old, last)
		c.resizeDynamic(s, i, "-")
		// Popping an untouched append restores the exact prefix, including
		// its original length identity. A later write rules out this shortcut.
		if prior := old.dynamic.appendedTo; prior != nil && old.stores.previous == nil {
			s[i].v = *prior
			s[i].v.netValue = nil
		}
		return removed
	}
	m := c.collection(s, x.List)
	if m.borrowed || m.start != 0 {
		c.stop("cannot pop from this list")
	}
	if m.end <= 0 {
		c.stop("cannot prove list is non-empty for pop")
	}
	c.charge(len(s) + len(m.cells))
	if _, ok := x.List.(*ir.IdentExpr); !ok {
		c.stop("expected local list")
	}
	removed := m.cells[m.end-1]
	nextCells := maps.Clone(m.cells)
	delete(nextCells, m.end-1)
	capLo, capHi := listCap(m)
	next := &storage{cells: nextCells, capLo: capLo, capHi: capHi}
	for i, b := range s {
		if v := b.v.mem; v != nil && v.storage == m.storage {
			if !b.v.listHandle {
				c.stop("pop with a live view")
			}
			s[i].v.mem = &view{next, 0, m.end - 1}
		}
	}
	return removed
}

func errorPair(t ast.Type) bool {
	pair, ok := t.(*ast.TupleType)
	if !ok || len(pair.Types) != 2 || pair.Types[1] != ast.ErrorType {
		return false
	}
	t = pair.Types[0]
	return ast.IsNumericType(t) || t == ast.BoolType || t == ast.StringType
}

func needsBody(f *ir.Func) bool {
	if _, tuple := f.ReturnType.(*ast.TupleType); tuple {
		return true
	}
	if _, ok := f.ReturnType.(*ast.PointerType); ok {
		return true
	}
	if _, ok := f.ReturnType.(*ast.StructType); ok {
		return true
	}
	for _, p := range f.Params {
		if collectionType(p.Type) || p.Type == ast.StringType {
			return true
		}
		if _, isEnum := p.Type.(*ast.EnumType); isEnum {
			return true
		}
	}
	return collectionType(f.ReturnType) || f.ReturnType == ast.StringType || f.ReturnType == ast.ErrorType
}

// After the general proof, re-evaluate pure callees with the caller's
// narrower input ranges to preserve individual cells and string literals.
// Share expression identities and charge all work to the calling proof.
func (c *checker) specialize(f *ir.Func, args scope) value {
	if c.depth >= 64 {
		c.stop("call specialization limit")
	}
	if c.identities == nil {
		c.identities = map[operation]int{}
	}
	inner := checker{program: c.program, fn: f, Result: c.Result, depth: c.depth + 1, inlined: true, identities: c.identities}
	inner.fieldID = c.fieldID + len(c.fn.Params)
	if inner.execute(args) || len(inner.returns) == 0 {
		c.stop("missing callee result")
	}
	c.fieldID = inner.fieldID + len(f.Params)
	result := inner.returns[0]
	for _, v := range inner.returns[1:] {
		if errorPair(f.ReturnType) && result.pair != nil && v.pair != nil {
			result.pair = &[2]value{join(result.pair[0], v.pair[0]), join(result.pair[1], v.pair[1])}
			continue
		}
		if result.pair != nil || result.ref != nil || result.heap || result.mem != nil || result.dict != nil {
			c.stop("multiple collection returns")
		}
		result = join(result, v)
	}
	return result
}

// Each nested list literal owns distinct inner list handles. Expose
// read-only rows and allow append through a single, unaliased row index.
func (c *checker) rows(s scope, t *ir.LetStmt) binding {
	literal, ok := t.Value.(*ir.ListLiteral)
	if !ok {
		c.stop("expected a nested list literal")
	}
	rows := make([]view, len(literal.Elements))
	c.charge(len(rows))
	for i, elem := range literal.Elements {
		if _, ok := elem.(*ir.ListLiteral); !ok {
			c.stop("expected a fresh row")
		}
		rows[i] = c.collection(s, elem)
		rows[i].borrowed = true
	}
	return binding{t.Name, value{rows: &rows, shape: newShape()}}
}

func (c *checker) row(s scope, x *ir.IndexExpr) (int, int) {
	id, ok := x.Collection.(*ir.IdentExpr)
	if !ok {
		c.stop("expected a local list of rows")
	}
	slot := s.find(id.Name)
	if slot < 0 || s[slot].v.rows == nil {
		c.stop("unknown nested collection")
	}
	i := c.eval(s, x.Index)
	if i.lo != i.hi || i.lo < 0 || i.hi >= int64(len(*s[slot].v.rows)) {
		c.stop("unproved row bounds")
	}
	return slot, int(i.lo)
}

func (c *checker) growRow(s scope, x *ir.IndexExpr, elem ir.Expr) {
	slot, index := c.row(s, x)
	if _, ok := x.Collection.Type().(*ast.ListType); !ok {
		c.stop("append to shared list row")
	}
	rows := *s[slot].v.rows
	m := rows[index]
	c.charge(len(s) + len(rows) + len(m.cells))
	c.exclusiveMatrix(s, slot, []int{index})
	if m.sharedRow || m.cells == nil {
		c.stop("append to shared list row")
	}
	next := &storage{cells: maps.Clone(m.cells), borrowed: true}
	next.cells[m.end] = c.eval(s, elem)
	updated := slices.Clone(rows)
	updated[index] = view{next, 0, m.end + 1}
	s[slot].v = value{rows: &updated, shape: newShape()}
}
