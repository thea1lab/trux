package types

import (
	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/token"
)

func (c *checker) validateBindingType(pos token.Position, typ ast.Type) error {
	cb, ok := typ.(*ast.FunctionType)
	if !ok {
		return c.validateType(pos, typ)
	}
	scalar := func(t ast.Type) bool { return ast.IsNumericType(t) || t == ast.BoolType }
	if !scalar(cb.Result) {
		return typeError(pos, "callback result must be numeric or bool")
	}
	for _, t := range cb.Params {
		if !scalar(t) {
			return typeError(pos, "callback arguments must be numeric or bool")
		}
	}
	return nil
}

func (c *checker) functionRef(expr ast.Expression, fn *ast.FuncDecl) (ast.Type, error) {
	if fn.Kernel || fn.Device || fn.Name == "main" || fn.Method != "" {
		return nil, typeError(expr.Pos(), "cannot use %s as a callback", fn.Name)
	}
	cb := &ast.FunctionType{Result: fn.ReturnType}
	for _, param := range fn.Params {
		if param.Mutable {
			return nil, typeError(expr.Pos(), "callback cannot have mutable parameters")
		}
		cb.Params = append(cb.Params, param.Type)
	}
	if err := c.validateBindingType(expr.Pos(), cb); err != nil {
		return nil, err
	}
	c.info.FunctionRefs[expr] = fn.Name
	c.setExpr(expr, cb, OriginOwned)
	return cb, nil
}

func (c *checker) checkCallback(expr *ast.CallExpr, cb *ast.FunctionType, args []ast.Type) (ast.Type, error) {
	if len(args) != len(cb.Params) {
		return nil, typeError(expr.Pos(), "callback %s expects %d arguments, got %d", expr.Callee, len(cb.Params), len(args))
	}
	for i, t := range args {
		if !ast.TypeEqual(t, cb.Params[i]) {
			return nil, typeError(expr.Args[i].Pos(), "callback %s argument %d expects %s, got %s", expr.Callee, i+1, cb.Params[i], t)
		}
	}
	c.info.CallbackCalls[expr] = cb
	c.setExpr(expr, cb.Result, OriginOwned)
	return cb.Result, nil
}
