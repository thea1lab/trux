package types

import (
	"github.com/claudioscheer/trux/internal/ast"
)

func (c *checker) checkTensor(locals *scope, expr *ast.CallExpr) (ast.Type, error) {
	minArgs, maxArgs, buffers := 1, 1, 1
	switch expr.Callee {
	case "reshape":
		minArgs, maxArgs = 2, 5
	case "rank", "transpose":
	case "dim":
		minArgs, maxArgs = 2, 2
	case "slice":
		minArgs, maxArgs = 3, 3
	case "matmul", "add":
		minArgs, maxArgs, buffers = 2, 2, 2
	default:
		return nil, typeError(expr.Start, "unknown tensor operation %q", expr.Callee)
	}
	if len(expr.Args) < minArgs || len(expr.Args) > maxArgs {
		return nil, typeError(expr.Start, "wrong argument count for tensor.%s", expr.Callee)
	}
	var buf *ast.GPUBufferType
	for i, arg := range expr.Args {
		typ, err := c.checkExpr(locals, arg, false)
		if err != nil {
			return nil, err
		}
		if i >= buffers {
			if typ != ast.IntType {
				return nil, typeError(arg.Pos(), "expected int tensor dimension or index")
			}
			continue
		}
		b, ok := typ.(*ast.GPUBufferType)
		if !ok || buf != nil && !ast.TypeEqual(b, buf) {
			return nil, typeError(arg.Pos(), "tensor.%s requires matching GPU buffer types", expr.Callee)
		}
		buf = b
	}
	var result ast.Type = buf
	switch expr.Callee {
	case "rank", "dim":
		result = ast.IntType
	case "matmul", "add":
		if buf.Elem != ast.FloatType && buf.Elem != ast.Float32Type {
			return nil, typeError(expr.Start, "tensor.%s requires float or float32 elements", expr.Callee)
		}
	}
	c.info.UsesGPULibrary = true
	c.setExpr(expr, result, OriginOwned)
	return result, nil
}
