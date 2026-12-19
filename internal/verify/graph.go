package verify

import (
	"maps"
	"slices"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
)

// A node represents a live allocation, distinct from a pointer into a local
// scope. Only deterministic paths can write these nodes. Unknown control
// flow would require path-specific heap versions.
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
	var copyValue func(value, int) value
	copyValue = func(v value, depth int) value {
		c.charge(1)
		if depth > 256 || v.heap || v.pointer != 0 || v.box != nil || v.mem != nil || v.rows != nil || v.dict != nil || v.native != nil || v.builder != nil {
			c.stop("unsupported graph field or depth")
		}
		if old := v.ref; old != nil {
			if copies[old] == nil {
				copies[old] = &node{}
				copies[old].content = copyValue(old.content, depth+1)
			}
			v.ref = copies[old]
		}
		if v.fields != nil {
			fields := record{}
			for k, f := range *v.fields {
				fields[k] = copyValue(f, depth+1)
			}
			v.fields = &fields
		}
		return v
	}
	return copyValue(root, 0)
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
