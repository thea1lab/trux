package types

import (
	"maps"
	"strings"

	"github.com/claudioscheer/trux/internal/ast"
)

// Keep field origins separate from the aggregate's return lifetime. A struct
// assignment copies these facts, while the collections themselves still alias.
// Maps are immutable after publication so branch snapshots can share them.
type fieldOrigins map[string]Origin

func (f fieldOrigins) get(path string, fallback Origin) Origin {
	for {
		if v, ok := f[path]; ok {
			return v
		}
		i := strings.LastIndexByte(path, '.')
		if i < 0 {
			return fallback
		}
		path = path[:i]
	}
}

func (f fieldOrigins) replace(path string, origin Origin, children fieldOrigins) fieldOrigins {
	out := make(fieldOrigins, len(f)+len(children)+1)
	prefix := path + "."
	for key, v := range f {
		if !strings.HasPrefix(key, prefix) {
			out[key] = v
		}
	}
	out[path] = origin
	for key, v := range children {
		out[prefix+key] = v
	}
	return out
}

func joinLocal(a, b localInfo) (localInfo, bool) {
	next := a
	if a.source != b.source {
		next.source = resultSource{}
	}
	next.origin = joinOrigin(a.origin, b.origin)
	if len(b.addressed) > 0 {
		next.addressed = make(map[string]bool, len(a.addressed)+len(b.addressed))
		maps.Copy(next.addressed, a.addressed)
		maps.Copy(next.addressed, b.addressed)
	}
	if len(a.fields)+len(b.fields) > 0 {
		next.fields = make(fieldOrigins)
		for k, v := range a.fields {
			next.fields[k] = joinOrigin(v, b.fields.get(k, b.origin))
		}
		for k, v := range b.fields {
			next.fields[k] = joinOrigin(a.fields.get(k, a.origin), v)
		}
	}
	return next, next.source != a.source || next.origin != a.origin || len(next.addressed) != len(a.addressed) || !maps.Equal(a.fields, next.fields)
}

// Only direct fields of by-value locals have a unique assignment target.
// For indirect stores we must protect every possible alias instead.
func (c *checker) fieldPath(expr ast.Expression) (string, string, bool) {
	switch e := expr.(type) {
	case *ast.IdentExpr:
		return e.Name, "", true
	case *ast.FieldExpr:
		if _, ok := c.info.ExprTypes[e.Object].(*ast.StructType); !ok {
			return "", "", false
		}
		root, path, ok := c.fieldPath(e.Object)
		if path != "" {
			path += "."
		}
		return root, path + e.Field, ok
	}
	return "", "", false
}

func (c *checker) fieldsOf(locals *scope, value ast.Expression) fieldOrigins {
	if _, ok := c.info.ExprTypes[value].(*ast.StructType); !ok {
		return nil
	}
	if call, ok := value.(*ast.CallExpr); ok && len(c.calls[call]) == 1 {
		return c.calls[call][0].fields
	}
	if lit, ok := value.(*ast.StructLiteral); ok {
		fields := make(fieldOrigins)
		for _, field := range c.info.Structs[lit.Type.TargetName()].Fields {
			if c.isDynamicType(field.Type) {
				fields[field.Name] = OriginScratch
			}
		}
		for _, init := range lit.Fields {
			if !c.isDynamicType(c.info.ExprTypes[init.Value]) {
				continue
			}
			fields[init.Name] = c.exprOrigin(init.Value)
			for name, v := range c.fieldsOf(locals, init.Value) {
				fields[init.Name+"."+name] = v
			}
		}
		return fields
	}
	root, path, ok := c.fieldPath(value)
	if !ok {
		if field, ok := value.(*ast.FieldExpr); ok {
			return c.fieldsOf(locals, field.Object).children(field.Field)
		}
		return nil
	}
	local, _ := locals.lookup(root)
	if path == "" {
		return local.fields
	}
	return local.fields.children(path)
}

func (f fieldOrigins) children(path string) fieldOrigins {
	fields := make(fieldOrigins)
	for k, v := range f {
		if child, ok := strings.CutPrefix(k, path+"."); ok {
			fields[child] = v
		}
	}
	return fields
}

func (c *checker) storeField(locals *scope, target *ast.FieldExpr, value ast.Expression) error {
	root, path, ok := c.fieldPath(target)
	if !ok {
		return c.checkCollectionStore(value)
	}
	local, _ := locals.lookup(root)
	// Only ancestors and descendants overlap the storage behind this pointer.
	for alias := range local.addressed {
		if alias != "" && alias != path && !strings.HasPrefix(path, alias+".") && !strings.HasPrefix(alias, path+".") {
			continue
		}
		if err := c.checkCollectionStore(value); err != nil {
			return err
		}
	}
	local.source = resultSource{}
	local.fields = local.fields.replace(path, c.exprOrigin(value), c.fieldsOf(locals, value))
	// Rebuild from the current siblings. Joining with the old aggregate
	// forever would keep a borrow alive after its last field was replaced.
	for object := target.Object; ; {
		_, parent, _ := c.fieldPath(object)
		st := c.info.ExprTypes[object].(*ast.StructType)
		origin := OriginScratch
		for _, field := range c.info.Structs[st.TargetName()].Fields {
			_, nested := field.Type.(*ast.StructType)
			if !nested && !isMutableCollection(field.Type) {
				continue
			}
			key := field.Name
			if parent != "" {
				key = parent + "." + key
			}
			origin = joinOrigin(origin, local.fields.get(key, local.origin))
		}
		if parent == "" {
			local.origin = origin
			break
		}
		local.fields[parent] = origin
		object = object.(*ast.FieldExpr).Object
	}
	locals.assign(root, local)
	return nil
}

func (c *checker) takeAddress(locals *scope, expr ast.Expression) error {
	if err := c.checkWritableStorage(expr); err != nil {
		return err
	}
	if !c.isDynamicType(c.info.ExprTypes[expr]) {
		return nil
	}
	if err := c.checkCollectionStore(expr); err != nil {
		return err
	}
	if name, path, ok := c.fieldPath(expr); ok {
		local, _ := locals.lookup(name)
		paths := make(map[string]bool, len(local.addressed)+1)
		maps.Copy(paths, local.addressed)
		paths[path] = true
		local.addressed = paths
		// A writable alias can rebind this handle, including to a mut
		// parameter. Preserve unrelated siblings and all readonly facts.
		local.source = resultSource{}
		local.origin = joinOrigin(local.origin, OriginShared)
		local.fields = maps.Clone(local.fields)
		for key, old := range local.fields {
			if path == "" || key == path || strings.HasPrefix(key, path+".") || strings.HasPrefix(path, key+".") {
				local.fields[key] = joinOrigin(old, OriginShared)
			}
		}
		locals.assign(name, local)
	}
	return nil
}
