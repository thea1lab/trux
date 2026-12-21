package verify

import (
	"maps"
	"slices"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
)

type record map[string]value

func (c *checker) recordDomain(t *ast.StructType, id int) value {
	sig, ok := c.input.Structs[t.TargetName()]
	if !ok {
		c.stop("unknown struct type")
	}
	fields := record{}
	c.charge(len(sig.Fields))
	for _, field := range sig.Fields {
		if t, ok := field.Type.(*ast.ArrayType); ok && nested(t) {
			fields[field.Name] = c.matrixDomain(t)
			continue
		}
		if _, list := field.Type.(*ast.ListType); list {
			continue
		} // opaque until initialized
		switch field.Type {
		case ast.IntType, ast.BoolType, ast.StringType:
		default:
			c.stop("struct requires scalar fields")
		}
		source := 0
		if id != 0 {
			c.fieldID++
			source = len(c.fn.Params) + c.fieldID
		}
		fields[field.Name] = c.domain(field.Type, source)
	}
	return value{fields: &fields}
}

// Treat a field as its own binding. Copy the record so that refining
// one path never restricts another path.
func refineField(v *value, name, op string, b value) bool {
	fields := maps.Clone(*v.fields)
	old, ok := fields[name]
	if !ok {
		return true
	}
	temp := scope{{name, old}}
	if !narrow(temp, &ir.IdentExpr{Name: name}, op, b) {
		return false
	}
	fields[name] = temp[0].v
	v.fields = &fields
	return true
}

func (c *checker) recordWitness(s scope) bool {
	candidate := slices.Clone(s)
	for i, b := range s {
		if b.v.fields == nil {
			continue
		}
		fields := record{}
		for name, v := range *b.v.fields {
			if v.lo == 0 && v.excludesZero {
				return false
			}
			if v.rows != nil {
				fields[name] = v
			} else {
				fields[name] = point(v.lo)
			}
		}
		candidate[i].v.fields = &fields
	}
	for _, cl := range c.fn.Contracts {
		if cl.Kind == "requires" && c.eval(candidate, cl.Condition).lo != 1 {
			return false
		}
	}
	return true
}

func (c *checker) writeField(s scope, t *ir.FieldAssignStmt) {
	if obj := c.nodeValue(s, t.Target.Object); obj != nil {
		c.writeNode(s, obj, t)
		return
	}
	id, ok := t.Target.Object.(*ir.IdentExpr)
	if !ok {
		c.stop("unsupported field target")
	}
	i := s.find(id.Name)
	if _, pointer := id.Type().(*ast.PointerType); pointer {
		i = c.fieldSlot(s, id)
	}
	if i >= 0 && s[i].v.fields != nil && intList(t.Value.Type()) && c.before != nil && i < len(c.fn.Params) {
		fields := maps.Clone(*s[i].v.fields)
		fields[t.Target.Field] = c.publishList(s, t.Value)
		s[i].v.fields = &fields
		return
	}
	var transferred *view
	if collectionType(t.Value.Type()) {
		_, fresh := t.Value.(*ir.MakeExpr)
		_, dict := t.Value.Type().(*ast.MapType)
		call, returned := t.Value.(*ir.CallExpr)
		if _, local := t.Value.(*ir.IdentExpr); local && intSlice(t.Value.Type()) && i >= len(c.fn.Params) {
			row := c.takeRow(s, t.Value)
			transferred = &row
		} else if returned && intSlice(t.Value.Type()) && i >= len(c.fn.Params) && s[i].v.fields != nil {
			for _, a := range call.Args {
				if a.Type() != ast.IntType {
					c.stop("possible borrowed slice result")
				}
			}
		} else if !fresh || !dict || i < 0 || !s[i].v.heap {
			c.stop("expected a fresh map field")
		}
	}
	if i < 0 || i < len(c.fn.Params) && c.before == nil || s[i].v.fields == nil {
		c.stop("expected a local struct")
	}
	fields := maps.Clone(*s[i].v.fields)
	c.charge(len(fields))
	v := value{mem: transferred}
	if transferred == nil {
		v = c.eval(s, t.Value)
	}
	if v.heap || v.ref != nil && (c.before != nil || s[i].v.heap) {
		c.stop("unsupported pointer field assignment")
	}
	if t.Operator != "" {
		if t.Value.Type() != ast.IntType {
			c.stop("expected integer update")
		}
		v = c.math(s, t.Operator, fields[t.Target.Field], v)
	}
	fields[t.Target.Field] = v
	s[i].v.fields = &fields
}

// The heap record has no pointer aliases. Its maps are immutable versions,
// so storing the current version in a clone preserves every original entry
// when a subsequent insert produces a new version.
func (c *checker) cloneRecord(s scope, x *ir.CloneExpr) value {
	deref, ok := x.Value.(*ir.UnaryExpr)
	if !ok || deref.Operator != "*" {
		c.stop("expected a dereferenced record")
	}
	i := c.fieldSlot(s, deref.Operand)
	if !s[i].v.heap {
		c.stop("expected heap record")
	}
	fields := maps.Clone(*s[i].v.fields)
	for _, v := range fields {
		if v.ref != nil || v.mem != nil || v.rows != nil || v.fields != nil || v.pointer != 0 {
			c.stop("unsupported clone field")
		}
	}
	return value{fields: &fields}
}
