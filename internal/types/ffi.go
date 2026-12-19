package types

import (
	"regexp"

	"github.com/claudioscheer/trux/internal/ast"
)

var nativeHeader = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*[.]h$`)
var nativeSymbol = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)

func (c *checker) checkFFI(locals *scope, expr *ast.CallExpr) (ast.Type, error) {
	var result ast.Type
	switch expr.Callee {
	case "callInt":
		result = ast.IntType
	case "callFloat":
		result = ast.FloatType
	default:
		return nil, typeError(expr.Start, "unknown ffi operation %q", expr.Callee)
	}
	if len(expr.Args) < 2 {
		return nil, typeError(expr.Start, "ffi.%s requires a header and symbol", expr.Callee)
	}
	for i, pattern := range []*regexp.Regexp{nativeHeader, nativeSymbol} {
		lit, ok := expr.Args[i].(*ast.StringLiteral)
		if !ok || !pattern.MatchString(lit.Value) {
			return nil, typeError(expr.Args[i].Pos(), "expected a literal local .h filename and C identifier")
		}
		c.setExpr(lit, ast.StringType, OriginOwned)
	}
	for _, arg := range expr.Args[2:] {
		t, err := c.checkExpr(locals, arg, false)
		if err != nil {
			return nil, err
		}
		if t == ast.StringType {
			continue
		}
		elem := t
		if slice, ok := t.(*ast.SliceType); ok {
			elem = slice.Elem
		}
		switch elem {
		case ast.IntType, ast.Int32Type, ast.Uint8Type, ast.Uint32Type, ast.FloatType, ast.Float32Type, ast.BoolType:
		default:
			return nil, typeError(arg.Pos(), "unsupported native argument %s", t)
		}
	}
	t := &ast.TupleType{Types: []ast.Type{result, ast.ErrorType}}
	c.setExpr(expr, t, OriginFrameOwned)
	return t, nil
}
