package types

import "github.com/claudioscheer/trux/internal/ast"

// Follow calls while checking bodies so declaration order is immaterial.
// A helper cannot inherit a loop from its caller or recurse on the GPU.
func (c *checker) checkDevice(fn *ast.FuncDecl) error {
	const (
		active = 1
		done   = 2
	)
	if c.deviceState == nil {
		c.deviceState = make(map[*ast.FuncDecl]uint8)
	}
	switch c.deviceState[fn] {
	case active:
		return typeError(fn.Pos, "recursive device call to %q", fn.Name)
	case done:
		return nil
	}
	c.deviceState[fn] = active
	depth := c.loopDepth
	c.loopDepth = 0
	err := c.checkKernelFunc(fn)
	c.loopDepth = depth
	if err != nil {
		return err
	}
	if !c.blockTerminates(fn.Body) {
		return typeError(fn.Pos, "device function %q must return on all paths", fn.Name)
	}
	c.deviceState[fn] = done
	return nil
}

func (c *checker) checkDeviceCall(locals *scope, expr *ast.CallExpr, fn *ast.FuncDecl) (ast.Type, error) {
	if len(expr.Args) != len(fn.Params) {
		return nil, typeError(expr.Start, "%s expects %d arguments, got %d", expr.SourceName(), len(fn.Params), len(expr.Args))
	}
	for i, arg := range expr.Args {
		got, err := c.checkKernelExpr(locals, arg)
		if err != nil {
			return nil, err
		}
		want := fn.Params[i].Type
		if got = c.coerceNil(arg, got, want); !ast.TypeEqual(got, want) {
			return nil, typeError(arg.Pos(), "argument %d to %s has type %s, want %s", i+1, expr.SourceName(), got, want)
		}
	}
	if err := c.checkDevice(fn); err != nil {
		return nil, err
	}
	c.info.ResolvedCalls[expr] = FuncSig{Name: fn.Name, Params: fn.Params, ReturnType: fn.ReturnType}
	c.setExpr(expr, fn.ReturnType, OriginOwned)
	return fn.ReturnType, nil
}
