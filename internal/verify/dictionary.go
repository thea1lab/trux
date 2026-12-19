package verify

import (
	"maps"
	"strconv"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
	"github.com/claudioscheer/trux/internal/types"
)

func dictKey(keyType ast.Type, k value) (string, bool) {
	if keyType == ast.StringType {
		return k.text, k.knownText
	}
	if _, isEnum := keyType.(*ast.EnumType); isEnum && k.lo == k.hi {
		return "#" + strconv.FormatInt(k.lo, 10), true
	}
	return "", false
}

// Keep exact keys while known. After a symbolic insertion or branch
// join, bound the number of entries and every possible stored integer.
type dictionary struct {
	lastKey       *value
	lastValue     value
	keys          map[string]value
	singleKey     *value
	size, element value
}

func (c *checker) dictionary(s scope, e ir.Expr) value {
	typ := e.Type().(*ast.MapType)
	_, recordValue := typ.Value.(*ast.StructType)
	if recordValue {
		if _, ok := e.(*ir.MapLiteral); !ok {
			if _, ok := e.(*ir.IdentExpr); !ok {
				c.stop("expected literal record map")
			}
		}
	}
	if intSlice(typ.Value) {
		switch e.(type) {
		case *ir.MakeExpr, *ir.IdentExpr:
		default:
			c.stop("expected fresh slice map")
		}
	}
	_, enumKey := typ.Key.(*ast.EnumType)
	_, enumVal := typ.Value.(*ast.EnumType)
	if (typ.Key != ast.StringType && typ.Key != ast.IntType && !enumKey) || (!intSlice(typ.Value) && !recordValue && typ.Value != ast.IntType && typ.Value != ast.StringType && !enumVal) {
		c.stop("expected map[string]int or map[int]int")
	}
	switch x := e.(type) {
	case *ir.EnvExpr:
		return value{dict: &dictionary{size: c.domain(ast.StringType, 0), element: c.domain(ast.StringType, 0)}}
	case *ir.NetCallExpr:
		if x.Kind == types.NetCallResponseHeaders {
			c.checkNetHandle(s, x.Args[0], "response")
			return value{dict: &dictionary{size: c.domain(ast.StringType, 0), element: c.domain(ast.StringType, 0)}}
		}
		c.stop("unsupported net map expression")
	case *ir.FieldExpr:
		slot := c.fieldSlot(s, x.Object)
		v := (*s[slot].v.fields)[x.Field]
		if v.dict == nil {
			c.stop("missing map field")
		}
		return v
	case *ir.MapLiteral:
		if typ.Key != ast.StringType && !enumKey {
			c.stop("expected string keys")
		}
		d := &dictionary{keys: map[string]value{}}
		for _, entry := range x.Entries {
			key, v := c.eval(s, entry.Key), c.eval(s, entry.Value)
			ks, ok := dictKey(typ.Key, key)
			if !ok {
				c.stop("unknown map key")
			}
			d.keys[ks] = v
			d.element = join(d.element, v)
		}
		d.size = point(int64(len(d.keys)))
		return value{dict: d}
	case *ir.MakeExpr:
		return value{dict: &dictionary{keys: map[string]value{}}}
	case *ir.CallExpr:
		return c.call(s, x)
	case *ir.IdentExpr:
		if i := s.find(x.Name); i >= 0 && s[i].v.dict != nil {
			return s[i].v
		}
	}
	c.stop("unknown map source")
	return value{}
}

func (c *checker) lookup(s scope, m, key ir.Expr) (value, value) {
	d := c.dictionary(s, m).dict
	k := c.eval(s, key)
	if t, ok := m.Type().(*ast.MapType).Value.(*ast.StructType); ok {
		return c.recordDomain(t, 0), value{hi: 1}
	}
	if k.knownText && d.lastKey != nil && k.text == d.lastKey.text {
		return d.lastValue, truth(true)
	}
	if d.size.hi == 0 {
		return point(0), truth(false)
	}
	if key.Type() == ast.IntType && d.singleKey != nil && k.same(*d.singleKey) {
		return d.element, truth(true)
	}
	if ks, ok := dictKey(key.Type(), k); ok && d.keys != nil {
		v, found := d.keys[ks]
		return v, truth(found)
	}
	return join(point(0), d.element), value{hi: 1}
}

func (c *checker) insert(s scope, t *ir.IndexAssignStmt) {
	id, ok := t.Target.Collection.(*ir.IdentExpr)
	var field *ir.FieldExpr
	if !ok {
		field, ok = t.Target.Collection.(*ir.FieldExpr)
	}
	if !ok || t.Operator != "" {
		c.stop("expected local map assignment")
	}
	d := c.dictionary(s, t.Target.Collection).dict
	key := c.eval(s, t.Target.Index)
	var v value
	if intSlice(t.Value.Type()) {
		m := c.takeRow(s, t.Value)
		v.mem = &m
	} else {
		v = c.eval(s, t.Value)
	}
	c.charge(len(s) + len(d.keys))
	next := &dictionary{element: join(d.element, v)}
	if t.Target.Index.Type() == ast.IntType && (d.size.hi == 0 || d.singleKey != nil && key.same(*d.singleKey)) {
		next.singleKey = &key
		next.size = point(1)
		next.element = v
	} else if ks, ok := dictKey(t.Target.Index.Type(), key); ok && d.keys != nil {
		next.keys = maps.Clone(d.keys)
		next.keys[ks] = v
		next.size = point(int64(len(next.keys)))
	} else {
		if d.size.hi >= 1<<30 {
			c.stop("map capacity limit")
		}
		next.size = value{lo: max(1, d.size.lo), hi: d.size.hi + 1}
	}
	if key.knownText {
		next.lastKey = &key
		next.lastValue = v
	}
	if field != nil {
		slot := c.fieldSlot(s, field.Object)
		if !s[slot].v.heap {
			c.stop("expected unique heap record")
		}
		fields := maps.Clone(*s[slot].v.fields)
		fields[field.Field] = value{dict: next}
		s[slot].v.fields = &fields
		return
	}
	s[s.find(id.Name)].v.dict = next
}

func (c *checker) remove(s scope, t *ir.DeleteStmt) {
	id, ok := t.Map.(*ir.IdentExpr)
	if !ok {
		c.stop("expected local map")
	}
	d := c.dictionary(s, id).dict
	key := c.eval(s, t.Key)
	if d.singleKey != nil && key.same(*d.singleKey) {
		s[s.find(id.Name)].v.dict = &dictionary{keys: map[string]value{}}
		return
	}
	if ks, ok := dictKey(t.Key.Type(), key); ok && d.keys != nil {
		c.charge(len(d.keys))
		next := &dictionary{keys: maps.Clone(d.keys), element: d.element}
		delete(next.keys, ks)
		next.size = point(int64(len(next.keys)))
		s[s.find(id.Name)].v.dict = next
		return
	}
	c.stop("cannot prove deleted key")
}

// Traversal order is unspecified. Any key or value may occupy each slot.
func (c *checker) entries(s scope, e ir.Expr, keys bool) view {
	d := c.dictionary(s, e).dict
	if d.keys == nil {
		c.stop("unknown map contents")
	}
	cells := map[int]value{}
	c.charge(len(d.keys))
	var possible value
	first := true
	for k, v := range d.keys {
		if keys {
			v = literalText(k)
		}
		if first {
			possible = v
			first = false
		} else {
			possible = join(possible, v)
		}
	}
	for i := range len(d.keys) {
		cells[i] = possible
	}
	return view{&storage{cells: cells}, 0, len(cells)}
}
