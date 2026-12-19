package types

import "github.com/claudioscheer/trux/internal/ast"

func (c *checker) checkAtomic(fn *ast.FuncDecl, locals *scope, call *ast.CallExpr) error {
	if !fn.Kernel || len(call.Args) != 3 {
		return typeError(call.Start, "gpu.%s expects a buffer, index and value in a kernel", call.Callee)
	}
	args := call.Args
	typ, err := c.checkKernelExpr(locals, args[0])
	if err != nil {
		return err
	}
	buf, ok := typ.(*ast.GPUBufferType)
	_, named := args[0].(*ast.IdentExpr)
	if !named || !ok || (buf.Elem != ast.IntType && buf.Elem != ast.Int32Type && buf.Elem != ast.Uint32Type) {
		return typeError(args[0].Pos(), "gpu.%s expects a named int, int32 or uint32 device buffer", call.Callee)
	}
	for i, want := range []ast.Type{ast.IntType, buf.Elem} {
		arg := args[i+1]
		got, err := c.checkKernelExpr(locals, arg)
		if err != nil {
			return err
		}
		if got = c.coerceNil(arg, got, want); !ast.TypeEqual(got, want) {
			return typeError(arg.Pos(), "argument %d to gpu.%s has type %s, want %s", i+2, call.Callee, got, want)
		}
	}
	c.info.GPUCalls[call] = GPUCallSig{Kind: GPUCallKind(call.Callee), BufferType: typ}
	return nil
}
