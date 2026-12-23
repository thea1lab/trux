package verify

import (
	"maps"
	"slices"
	"strconv"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
)

func effectful(f *ir.Func) bool {
	if f == nil || len(f.Params) == 0 {
		return false
	}
	_, ptr := f.Params[0].Type.(*ast.PointerType)
	return ptr || f.Params[0].Mutable
}

// Only standalone calls and initializers can mutate the caller. Expressions
// may be re-evaluated by path refinement and must be free of local writes.
func (c *checker) statementValue(s scope, e ir.Expr) value {
	if r, ok := e.(*ir.ListRemoveExpr); ok {
		return c.removeList(s, r)
	}
	if p, ok := e.(*ir.PopExpr); ok {
		return c.popList(s, p)
	}
	if b, ok := e.(*ir.StringsCallExpr); ok && c.builderChange(s, b) {
		return value{}
	}
	if f, ok := e.(*ir.FmtCallExpr); ok {
		return c.fmtCall(s, f)
	}
	if b, ok := e.(*ir.BytesCallExpr); ok && c.bytesMutate(s, b) {
		return value{}
	}
	if sc, ok := e.(*ir.SortCallExpr); ok && c.sortMutate(s, sc) {
		return value{}
	}
	if rc, ok := e.(*ir.RandCallExpr); ok && c.randMutate(s, rc) {
		return value{}
	}
	if tc, ok := e.(*ir.TestingCallExpr); ok {
		c.testingAssert(s, tc)
		return value{}
	}
	if nc, ok := e.(*ir.NetCallExpr); ok && c.netMutate(s, nc) {
		return value{}
	}
	if msg, ok := e.(*ir.JSONCallExpr); ok {
		c.editJSON(s, msg)
		return value{}
	}
	x, ok := e.(*ir.CallExpr)
	if ok && batchFunction(c.functions[x.Callee]) {
		return c.batchCall(s, x, c.functions[x.Callee])
	}
	if ok && tensorOp(c.functions[x.Callee]) != "" {
		return c.tensorCall(s, x)
	}
	if !ok || !effectful(c.functions[x.Callee]) {
		return c.eval(s, e)
	}
	f := c.functions[x.Callee]
	if c.check(f.Name).Status != "proven" {
		c.stop("unproven mutable callee " + f.Name)
	}
	if fixedOutputs(f) {
		return c.outputsCall(s, x, f)
	}
	args := make(scope, len(f.Params))
	target := x.Args[0]
	if _, ptr := f.Params[0].Type.(*ast.PointerType); ptr {
		addr, ok := target.(*ir.UnaryExpr)
		if !ok || addr.Operator != "&" {
			c.stop("expected address of a live record")
		}
		target = addr.Operand
	}
	if field, ok := target.(*ir.FieldExpr); ok {
		return c.mutateField(s, x, field)
	}
	root := target
	if view, ok := target.(*ir.SliceExpr); ok {
		root = view.Collection
	}
	id, ok := root.(*ir.IdentExpr)
	if !ok {
		c.stop("expected local mutable storage")
	}
	slot := s.find(id.Name)
	if slot < 0 || slot < len(c.fn.Params) && !c.fn.Params[slot].Mutable {
		c.stop("cannot modify borrowed input")
	}
	old := s[slot].v
	if (fixedMatrix(target.Type()) || jagged(target.Type())) && old.rows != nil {
		c.exclusiveMatrix(s, slot, nil)
	}
	for i, p := range f.Params {
		a := x.Args[i]
		if i == 0 {
			a = target
		}
		if i == 0 && old.dynamic != nil && a == root {
			args[i] = binding{p.Name, old}
		} else {
			args[i] = binding{p.Name, c.eval(s, a)}
		}
		_, args[i].v.listHandle = p.Type.(*ast.ListType)
	}
	if old.mem != nil && old.mem.borrowed {
		c.stop("cannot modify borrowed storage")
	}
	if old.fields != nil {
		c.exclusive(s, slot)
	}
	for _, cl := range f.Contracts {
		if cl.Kind == "requires" && c.eval(args, cl.Condition).lo != 1 {
			c.stop("cannot prove requires for " + f.Name)
		}
	}
	result := c.specialize(f, args)
	next := args[0].v
	if old.mem == nil {
		s[slot].v = next
		return result
	}
	if next.mem == nil {
		c.stop("lost mutable storage")
	}
	c.charge(len(s))
	for i, b := range s {
		if m := b.v.mem; m != nil && m.storage == old.mem.storage {
			end := m.end
			if next.listHandle && (next.mem.end != old.mem.end || next.mem.capLo != old.mem.capLo || next.mem.capHi != old.mem.capHi) {
				if !b.v.listHandle {
					c.stop("list growth or removal with a live view")
				}
				end = next.mem.end
			}
			s[i].v.mem = &view{next.mem.storage, m.start, end}
		}
	}
	return result
}

func (c *checker) exclusive(s scope, slot int) {
	for _, v := range *s[slot].v.fields {
		if v.mem == nil {
			continue
		}
		c.charge(len(s))
		for i, b := range s {
			if i == slot {
				continue
			}
			if b.v.mem != nil && b.v.mem.storage == v.mem.storage {
				c.stop("live alias of record field")
			}
			if b.v.fields != nil {
				for _, other := range *b.v.fields {
					if other.mem != nil && other.mem.storage == v.mem.storage {
						c.stop("shared record field")
					}
				}
			}
		}
	}
}

// Mutations use the entry snapshot in postconditions. During specialization
// return the unique final state as well, even if the block grew its scope.
func (c *checker) execute(args scope) bool {
	if effectful(c.fn) {
		c.before = slices.Clone(args)
	}
	live := c.block(args, c.fn.Body)
	if c.before != nil && c.inlined {
		if len(c.returns) != 1 {
			c.stop("ambiguous mutable exit")
		}
		copy(args, c.after)
	}
	return live
}

// A record reference is always a live, exclusive address supplied by the
// caller. Quantify over every admitted length of its single list field.
func (c *checker) referenceInputs() bool {
	if !effectful(c.fn) {
		return false
	}
	base := c.fn.Params[0]
	if elem, ok := ast.ElementType(base.Type); ok {
		// Only whole-slice replacement needs a bounded table of opaque
		// rows. Cell writes use the same proof with or without a bound.
		if _, list := base.Type.(*ast.ListType); !list || !intSlice(elem) || !replacesRow(c.fn.Body, base.Name) {
			return false
		}
	}
	if c.fn.ReturnType != ast.IntType {
		c.stop("expected scalar result for mutation")
	}
	for _, p := range c.fn.Params[1:] {
		if p.Mutable || p.Type != ast.IntType && p.Type != ast.StringType && p.Type != ast.BoolType {
			c.stop("expected one mutable argument and scalar inputs")
		}
	}
	field := ""
	var sig *ast.StructType
	switch t := base.Type.(type) {
	case *ast.PointerType:
		var ok bool
		sig, ok = t.Elem.(*ast.StructType)
		if !ok {
			c.stop("expected a record reference")
		}
		for _, f := range c.input.Structs[sig.TargetName()].Fields {
			if list, ok := f.Type.(*ast.ListType); ok && list.Elem == ast.IntType && field == "" {
				field = f.Name
				continue
			}
			if f.Type != ast.IntType {
				c.stop("expected an integer record with one list")
			}
		}
		if field == "" {
			c.stop("missing list field")
		}
	case *ast.ListType:
		if !intSlice(t.Elem) {
			return false
		}
	case *ast.MapType:
		if t.Key != ast.StringType || t.Value != ast.IntType && t.Value != ast.StringType && !intSlice(t.Value) {
			c.stop("expected mutable string-to-int map")
		}
	default:
		return false
	}
	high := -1
	for _, cl := range c.fn.Contracts {
		b, ok := cl.Condition.(*ir.BinaryExpr)
		if cl.Kind != "requires" || !ok || b.Operator != "<=" && b.Operator != "==" {
			continue
		}
		size, ok := b.Left.(*ir.LenExpr)
		n, literal := b.Right.(*ir.IntLiteral)
		if !ok || !literal {
			continue
		}
		root := size.Value
		if field != "" {
			f, ok := root.(*ir.FieldExpr)
			if !ok || f.Field != field {
				continue
			}
			root = f.Object
		}
		if named(root, base.Name) {
			if count, err := strconv.Atoi(n.Value); err == nil && (high < 0 || count < high) {
				high = count
			}
		}
	}
	if high < 0 || high > c.limit {
		c.stop("expected a bounded length for mutable storage")
	}
	witnessed := false
	for n := 0; n <= high; n++ {
		c.charge(n + 1)
		var v value
		if _, list := base.Type.(*ast.ListType); list {
			// Unknown entry rows remain unreadable until replaced by known storage.
			rows := make([]view, n)
			for i := range rows {
				rows[i] = view{&storage{borrowed: true}, 0, 0}
			}
			v.rows = &rows
			v.shape = newShape()
		} else if sig == nil {
			elem := base.Type.(*ast.MapType).Value
			if intSlice(elem) {
				elem = ast.IntType
			}
			v.dict = &dictionary{size: point(int64(n)), element: c.domain(elem, 0)}
		} else {
			fields := record{}
			for _, f := range c.input.Structs[sig.TargetName()].Fields {
				if f.Name != field {
					c.fieldID++
					fields[f.Name] = c.domain(ast.IntType, len(c.fn.Params)+c.fieldID)
				}
			}
			cells := map[int]value{}
			for j := range n {
				c.fieldID++
				cells[j] = c.domain(ast.IntType, len(c.fn.Params)+c.fieldID)
			}
			fields[field] = value{mem: &view{&storage{cells: cells}, 0, n}, listHandle: true}
			v.fields = &fields
		}
		args := scope{{base.Name, v}}
		for i, p := range c.fn.Params[1:] {
			args = append(args, binding{p.Name, c.domain(p.Type, i+2)})
		}
		live := true
		for _, cl := range c.fn.Contracts {
			if cl.Kind == "requires" && !c.assume(args, cl.Condition, true) {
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
				if cl.Kind == "requires" && c.eval(args, cl.Condition).lo != 1 {
					witnessed = false
					break
				}
			}
		}
		if c.execute(args) {
			c.stop("missing return")
		}
	}
	if !witnessed {
		c.stop("no satisfiable mutable domain established")
	}
	return true
}

func (c *checker) fieldSlot(s scope, e ir.Expr) int {
	id, ok := e.(*ir.IdentExpr)
	if !ok {
		c.stop("expected record binding")
	}
	i := s.find(id.Name)
	if i >= 0 && s[i].v.pointer != 0 {
		i = c.dereference(s, id)
	}
	if i < 0 || s[i].v.fields == nil {
		c.stop("missing record storage")
	}
	return i
}

func (c *checker) growField(s scope, x *ir.FieldExpr, elem ir.Expr) {
	slot := c.fieldSlot(s, x.Object)
	if slot != 0 || c.before == nil {
		c.stop("expected exclusive record reference")
	}
	c.exclusive(s, slot)
	fields := maps.Clone(*s[slot].v.fields)
	m := fields[x.Field].mem
	if m == nil || m.end >= 1<<30 {
		c.stop("unproved list field append")
	}
	c.charge(len(m.cells))
	cells := maps.Clone(m.cells)
	cells[m.end] = c.eval(s, elem)
	fields[x.Field] = value{mem: &view{&storage{cells: cells}, 0, m.end + 1}, listHandle: true}
	s[slot].v.fields = &fields
}
