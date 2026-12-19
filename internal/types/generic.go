package types

import (
	"fmt"
	"reflect"

	"github.com/claudioscheer/trux/internal/ast"
)

type instantiation struct {
	args []ast.Type
	name string
}

// Fully specialize before inferring ownership, checking contracts or
// building IR. Every use with the same concrete types shares one body.
func specialize(program *ast.Program) error {
	templates := map[string]*ast.FuncDecl{}
	concrete := make([]*ast.FuncDecl, 0, len(program.Functions))
	names := map[string]bool{}
	for _, fn := range program.Functions {
		if len(fn.TypeParams) > 0 {
			if names[fn.Name] {
				return typeError(fn.Pos, "duplicate generic function %q", fn.Name)
			}
			templates[fn.Name] = fn
		} else {
			if templates[fn.Name] != nil {
				return typeError(fn.Pos, "duplicate function %q", fn.Name)
			}
			concrete = append(concrete, fn)
		}
		names[fn.Name] = true
	}
	if len(templates) == 0 {
		return nil
	}
	instances := map[string][]instantiation{}
	active := map[string]bool{}
	var resolve func(*ast.CallExpr) error
	resolve = func(call *ast.CallExpr) error {
		target := call.TargetName()
		fn := templates[target]
		if fn == nil || call.Stdlib || len(call.MethodTargets)>0 {
			return nil
		}
		if len(fn.TypeParams) != len(call.TypeArgs) {
			return typeError(call.Start, "%s expects %d type arguments", call.SourceName(), len(fn.TypeParams))
		}
		for _, instance := range instances[target] {
			if ast.TypeEqual(&ast.TupleType{Types: instance.args}, &ast.TupleType{Types: call.TypeArgs}) {
				call.ResolvedCallee, call.TypeArgs = instance.name, nil
				return nil
			}
		}
		if active[target] {
			return typeError(call.Start, "generic recursion changes the type arguments of %s", call.SourceName())
		}
		active[target] = true
		defer delete(active, target)
		name := ""
		for i := len(instances[target]); ; i++ {
			name = fmt.Sprintf("__trux_inst_%d_%s", i, target)
			if !names[name] {
				break
			}
		}
		names[name] = true
		instances[target] = append(instances[target], instantiation{call.TypeArgs, name})
		subst := map[ast.TypeParam]ast.Type{}
		for i, param := range fn.TypeParams {
			subst[ast.TypeParam(param)] = call.TypeArgs[i]
		}
		call.ResolvedCallee, call.TypeArgs = name, nil
		cloned, err := specializeNode(reflect.ValueOf(fn), subst, resolve)
		if err != nil {
			return err
		}
		instance := cloned.Interface().(*ast.FuncDecl)
		instance.Name, instance.TypeParams = name, nil
		concrete = append(concrete, instance)
		return nil
	}
	for _, fn := range concrete {
		if _, err := specializeNode(reflect.ValueOf(fn), nil, resolve); err != nil {
			return err
		}
	}
	program.Functions = concrete
	return nil
}

// The syntactic tree has only exported fields, slices, pointers and
// scalar leaves. Clone all mutable syntax of a template, including types
// in local declarations and nested calls. Ordinary call sites are visited
// in place so diagnostics and editor bindings retain their source nodes.
func specializeNode(v reflect.Value, subst map[ast.TypeParam]ast.Type, visit func(*ast.CallExpr) error) (reflect.Value, error) {
	if !v.IsValid() {
		return v, nil
	}
	if v.Kind() == reflect.Interface && !v.IsNil() {
		if p, ok := v.Interface().(ast.TypeParam); ok {
			if t := subst[p]; t != nil {
				return reflect.ValueOf(t), nil
			}
		}
	}
	dst := v
	copyChild := func(to, from reflect.Value) error {
		part, err := specializeNode(from, subst, visit)
		if err == nil && subst != nil {
			to.Set(part)
		}
		return err
	}
	switch v.Kind() {
	case reflect.Interface, reflect.Pointer:
		if v.IsNil() {
			return v, nil
		}
		if v.Kind() == reflect.Interface {
			return specializeNode(v.Elem(), subst, visit)
		}
		if subst != nil {
			dst = reflect.New(v.Type().Elem())
		}
		if err := copyChild(dst.Elem(), v.Elem()); err != nil {
			return v, err
		}
		if call, ok := dst.Interface().(*ast.CallExpr); ok {
			return dst, visit(call)
		}
	case reflect.Slice:
		if v.IsNil() {
			return v, nil
		}
		if subst != nil {
			dst = reflect.MakeSlice(v.Type(), v.Len(), v.Len())
		}
		for i := 0; i < v.Len(); i++ {
			if err := copyChild(dst.Index(i), v.Index(i)); err != nil {
				return v, err
			}
		}
	case reflect.Struct:
		if subst != nil {
			dst = reflect.New(v.Type()).Elem()
		}
		for i := 0; i < v.NumField(); i++ {
			if err := copyChild(dst.Field(i), v.Field(i)); err != nil {
				return v, err
			}
		}
	}
	return dst, nil
}
