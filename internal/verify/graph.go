package verify

import (
	"maps"
	"slices"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
)

// A node represents a live allocation, distinct from a pointer into a local
// scope. Branches may change scalar fields while preserving topology.
type node struct{ content value }

func (c *checker) nodeValue(s scope, e ir.Expr) *node {
	switch x := e.(type) {
	case *ir.IdentExpr:
		if i := s.find(x.Name); i >= 0 {
			return s[i].v.ref
		}
	case *ir.FieldExpr:
		return c.fieldValue(s, x).ref
	}
	return nil
}

func (c *checker) fieldValue(s scope, x *ir.FieldExpr) value {
	var fields *record
	if _, ptr := x.Object.Type().(*ast.PointerType); ptr {
		if obj := c.nodeValue(s, x.Object); obj != nil {
			fields = obj.content.fields
		} else {
			fields = s[c.fieldSlot(s, x.Object)].v.fields
		}
	} else {
		fields = c.eval(s, x.Object).fields
	}
	if fields == nil {
		c.stop("unknown record or nil pointer")
	}
	v, ok := (*fields)[x.Field]
	if !ok {
		c.stop("missing field " + x.Field)
	}
	return v
}

// When a returned record contains several pointers to the same local, the
// promoted value must be shared. No local slot number can escape its frame.
func (c *checker) returned(s scope, e ir.Expr) value {
	literal, ok := e.(*ir.StructLiteral)
	if !ok {
		return c.eval(s, e)
	}
	promoted := map[int]*node{}
	fields := record{}
	for _, f := range literal.Fields {
		if p, ok := f.Value.Type().(*ast.PointerType); ok && p.Elem == ast.IntType {
			i := c.dereference(s, f.Value)
			if promoted[i] == nil {
				promoted[i] = &node{s[i].v}
			}
			fields[f.Name] = value{ref: promoted[i]}
		} else {
			if collectionType(f.Value.Type()) && !nested(f.Value.Type()) {
				c.stop("expected local record for returned collection")
			}
			fields[f.Name] = c.eval(s, f.Value)
		}
	}
	return value{fields: &fields}
}

// Install the destination node before following edges. A back edge then
// resolves to the copy and repeated visits retain the same identity.
func (c *checker) copyGraph(root value) value {
	copies := map[*node]*node{}
	// Iterate instead of following the native call stack. Allocate all
	// destinations before queuing edges so cycles and shared tails agree.
	type edge struct{ src, dst *node }
	var pending []edge
	var copyValue func(value) value
	copyValue = func(v value) value {
		c.charge(1)
		if v.heap || v.pointer != 0 || v.box != nil || v.rows != nil || v.dict != nil || v.native != nil || v.builder != nil {
			c.stop("unsupported graph field")
		}
		if m := v.mem; m != nil {
			// Collection fields are fresh, read-only scalar views. A clone
			// gets its own backing allocation, including for sparse slices.
			if m.borrowed || m.start != 0 {
				c.stop("unsupported graph view")
			}
			c.charge(len(m.cells))
			v.mem = &view{storage: &storage{cells: maps.Clone(m.cells)}, end: m.end}
		}
		if old := v.ref; old != nil {
			if copies[old] == nil {
				copies[old] = &node{}
				pending = append(pending, edge{old, copies[old]})
			}
			v.ref = copies[old]
		}
		if v.fields != nil {
			fields := record{}
			for k, f := range *v.fields {
				fields[k] = copyValue(f)
			}
			v.fields = &fields
		}
		return v
	}
	out := copyValue(root)
	for len(pending) > 0 {
		last := len(pending) - 1
		e := pending[last]
		pending = pending[:last]
		e.dst.content = copyValue(e.src.content)
	}
	return out
}

func (c *checker) writeNode(s scope, obj *node, t *ir.FieldAssignStmt) {
	if c.split || t.Operator != "" || obj.content.fields == nil || collectionType(t.Value.Type()) {
		c.stop("unsupported graph mutation")
	}
	fields := maps.Clone(*obj.content.fields)
	rhs := c.eval(s, t.Value)
	if rhs.heap || rhs.fields != nil {
		c.stop("unsupported graph reference")
	}
	fields[t.Target.Field] = rhs
	obj.content.fields = &fields
}

// Lend a list field to a mut helper using an isolated handle and write
// its final version back into the enclosing record.
func (c *checker) mutateField(s scope, x *ir.CallExpr, field *ir.FieldExpr) value {
	if _, ok := field.Type().(*ast.ListType); !ok {
		c.stop("expected a list field")
	}
	slot := c.fieldSlot(s, field.Object)
	if slot < len(c.fn.Params) {
		c.stop("borrowed record field")
	}
	c.exclusive(s, slot)
	fields := maps.Clone(*s[slot].v.fields)
	v := fields[field.Field]
	if v.mem == nil || v.mem.borrowed {
		c.stop("expected owned field")
	}
	v.listHandle = true
	arg := &ir.IdentExpr{Name: "$list", Typ: field.Type()}
	call := *x
	call.Args = slices.Clone(x.Args)
	call.Args[0] = arg
	inner := append(s[:len(s):len(s)], binding{arg.Name, v})
	result := c.statementValue(inner, &call)
	fields[field.Field] = inner[len(s)].v
	s[slot].v.fields = &fields
	return result
}

// For straight-line scalar field updates, run each alternative against
// the same heap. A node can be reached through multiple aliases. Snapshot
// the node itself on first write and join only the fields that changed.
func (c *checker) graphAlternatives(yes, no scope, t *ir.IfStmt) bool {
	if len(t.Then)+len(t.Else) == 0 {
		return false
	}
	for _, arm := range [][]ir.Stmt{t.Then, t.Else} {
		for _, stmt := range arm {
			w, ok := stmt.(*ir.FieldAssignStmt)
			if !ok || w.Operator != "" {
				return false
			}
			if _, ok := w.Target.Object.(*ir.IdentExpr); !ok || c.nodeValue(yes, w.Target.Object) == nil {
				return false
			}
			switch w.Value.Type() {
			case ast.IntType, ast.BoolType, ast.FloatType, ast.StringType:
			default:
				return false
			}
		}
	}
	type key struct {
		obj   *node
		field string
	}
	changes := map[key]bool{}
	eval := func(s scope, arm []ir.Stmt) map[key]value {
		old := map[*node]*record{}
		out := map[key]value{}
		for _, stmt := range arm {
			w := stmt.(*ir.FieldAssignStmt)
			c.Pos = w.Pos
			obj := c.nodeValue(s, w.Target.Object)
			if obj.content.fields == nil {
				c.stop("expected graph record")
			}
			if old[obj] == nil {
				old[obj] = obj.content.fields
				fields := maps.Clone(*obj.content.fields)
				obj.content.fields = &fields
				c.charge(len(fields))
			}
			k := key{obj, w.Target.Field}
			if _, ok := (*old[obj])[k.field]; !ok {
				c.stop("missing graph field")
			}
			changes[k] = true
			out[k] = c.eval(s, w.Value)
			(*obj.content.fields)[k.field] = out[k]
		}
		for obj, before := range old {
			obj.content.fields = before
		}
		return out
	}
	a, b := eval(yes, t.Then), eval(no, t.Else)
	updated := map[*node]record{}
	for k := range changes {
		fields := updated[k.obj]
		if fields == nil {
			fields = maps.Clone(*k.obj.content.fields)
			updated[k.obj] = fields
		}
		x, ok := a[k]
		if !ok {
			x = fields[k.field]
		}
		y, ok := b[k]
		if !ok {
			y = fields[k.field]
		}
		fields[k.field] = join(x, y)
	}
	for obj, fields := range updated {
		obj.content.fields = &fields
	}
	return true
}
