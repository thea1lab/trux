package types

import "github.com/claudioscheer/trux/internal/ast"

// Operator parameters after the injected lane (device) or lane count
// (host). B and T denote binary64 and integer buffers respectively.
var attentionTypes = map[string]string{
	"greedyToken": "BTTiiii", "cachedToken": "BTTiiiii",
	"cachedScores": "BBBiiifi", "cachedSoftmax": "Bii", "cachedWeighted": "BBBiiii",
	"embedding": "TBBBi", "normalizeRows": "BBBBiiff",
	"projection": "BBBBiiiii", "residual": "BBBBiiii",
	"causalScores": "BBBiiif", "causalSoftmax": "Bi", "weightedRows": "BBBiii",
}

func ContractBuiltin(name string) bool {
	switch name {
	case "$gather", "$histogram", "$scatterSum", "$scatterMin", "$scatterMax", "$fitsTensor", "$denseLayer", "$fitsDense", "$rbf", "$conv3Relu", "$fitsConv3", "$ramp", "$fitsRamp", "$rotateRGB", "$matmul", "$jacobi", "$scales", "$pointwise", "$relu", "$allBetween", "$serving":
		return true
	}
	return len(name) > 1 && name[0] == '$' && AttentionOp(name[1:])
}

func AttentionOp(name string) bool { _, ok := attentionTypes[name]; return ok }

// Contracts have their own namespace. Only entry parameters, the return
// value and pure contract builtins are visible, even in imports.
func (c *checker) checkContracts(fn *ast.FuncDecl) error {
	inputs := map[string]ast.Type{}
	for _, p := range fn.Params {
		if p.Name == "result" {
			return typeError(p.Pos, "result is reserved in contracted functions")
		}
		inputs[p.Name] = p.Type
	}
	for _, clause := range fn.Contracts {
		if clause.Kind == "ensures" {
			inputs["result"] = fn.ReturnType
			if tuple, ok := fn.ReturnType.(*ast.TupleType); ok && len(tuple.Types) == 2 {
				for i, k := range []string{"result0", "result1"} {
					for _, p := range fn.Params {
						if p.Name == k {
							return typeError(p.Pos, "reserved tuple result name")
						}
					}
					inputs[k] = tuple.Types[i]
				}
			}
		} else {
			delete(inputs, "result")
			if _, ok := fn.ReturnType.(*ast.TupleType); ok {
				delete(inputs, "result0")
				delete(inputs, "result1")
			}
		}
		typ, err := c.contractExpr(clause.Condition, inputs, 0, fn.Kernel && clause.Kind == "ensures")
		if err != nil {
			return err
		}
		if typ != ast.BoolType {
			return typeError(clause.Pos, "%s must be a boolean expression", clause.Kind)
		}
	}
	return nil
}

func (c *checker) contractExpr(expr ast.Expression, inputs map[string]ast.Type, depth int, kernelPost bool) (ast.Type, error) {
	if depth > 128 {
		return nil, typeError(expr.Pos(), "contract nesting limit exceeded")
	}
	child := func(e ast.Expression) (ast.Type, error) { return c.contractExpr(e, inputs, depth+1, kernelPost) }
	var typ ast.Type
	var err error
	switch e := expr.(type) {
	case *ast.NilLiteral:
		typ = ast.ErrorType
	case *ast.StringLiteral:
		typ = ast.StringType
	case *ast.FloatLiteral:
		typ = ast.FloatType
	case *ast.IntLiteral:
		typ = ast.IntType
	case *ast.BoolLiteral:
		typ = ast.BoolType
	case *ast.IdentExpr:
		typ = inputs[e.Name]
		if typ == nil {
			return nil, typeError(e.Pos(), "unknown contract input %q (result is only available in ensures)", e.Name)
		}
	case *ast.FieldExpr:
		if ref, isEnum, err := c.resolveEnumVariant(nil, e); isEnum || err != nil {
			if err != nil {
				return nil, err
			}
			c.info.EnumVariants[e] = ref
			typ = ref.Type
			break
		}
		id, ok := e.Object.(*ast.IdentExpr)
		if !ok {
			return nil, typeError(e.Pos(), "contract field requires a struct binding")
		}
		base := inputs[id.Name]
		if p, ok := base.(*ast.PointerType); ok {
			base = p.Elem
		}
		record, ok := base.(*ast.StructType)
		if !ok {
			return nil, typeError(e.Pos(), "unknown contract struct %s", id.Name)
		}
		c.setExpr(id, inputs[id.Name], OriginOwned)
		typ = c.info.Structs[record.TargetName()].FieldMap[e.Field]
		if typ == nil {
			return nil, typeError(e.Pos(), "unknown field %s", e.Field)
		}
	case *ast.UnaryExpr:
		if e.Operator == "*" {
			t, err := child(e.Operand)
			if err != nil {
				return nil, err
			}
			ptr, ok := t.(*ast.PointerType)
			if !ok || ptr.Elem != ast.IntType {
				return nil, typeError(e.Pos(), "expected a live integer pointer")
			}
			typ = ast.IntType
			break
		}
		if e.Operator != "!" && e.Operator != "-" {
			return nil, typeError(e.Pos(), "invalid contract operator %s", e.Operator)
		}
		arg, errArg := child(e.Operand)
		if errArg != nil {
			return nil, errArg
		}
		typ, err = unaryType(e.Pos(), e.Operator, arg)
	case *ast.BinaryExpr:
		l, errL := child(e.Left)
		if errL != nil {
			return nil, errL
		}
		r, errR := child(e.Right)
		if errR != nil {
			return nil, errR
		}
		typ, err = binaryType(e.Pos(), e.Operator, l, r)
	case *ast.IndexExpr:
		if id, ok := e.Collection.(*ast.IdentExpr); ok && kernelPost {
			if buf, ok := inputs[id.Name].(*ast.GPUBufferType); ok && (buf.Elem == ast.IntType || buf.Elem == ast.FloatType) {
				c.setExpr(id, buf, OriginOwned)
				typ = buf.Elem
			}
		}
		if typ == nil {
			base, err := child(e.Collection)
			if err != nil {
				return nil, err
			}
			elem, ok := ast.ElementType(base)
			if !ok {
				return nil, typeError(e.Pos(), "expected an indexed collection")
			}
			typ = elem
		}
		index, err := child(e.Index)
		if err != nil {
			return nil, err
		}
		if index != ast.IntType {
			return nil, typeError(e.Pos(), "expected int index")
		}
	case *ast.CallExpr:
		if e.Callee == "fitsTensor" && depth == 0 && e.Package == "" {
			for _, a := range e.Args {
				id, ok := a.(*ast.IdentExpr)
				if !ok || inputs[id.Name] == nil {
					return nil, typeError(a.Pos(), "expected tensor parameter")
				}
				c.setExpr(a, inputs[id.Name], OriginOwned)
			}
			e.ResolvedCallee = "$fitsTensor"
			typ = ast.BoolType
			break
		}
		if signature, ok := attentionTypes[e.Callee]; ok && depth == 0 && e.Package == "" {
			host := len(e.Args) == len(signature)+1
			if host {
				signature = "i" + signature
			}
			if len(e.Args) != len(signature) {
				return nil, typeError(e.Pos(), "incorrect tensor parameters")
			}
			for i, a := range e.Args {
				id, ok := a.(*ast.IdentExpr)
				if !ok {
					return nil, typeError(a.Pos(), "expected tensor parameter")
				}
				typ := inputs[id.Name]
				t := typ
				if signature[i] == 'B' || signature[i] == 'T' {
					t = nil
					if b, ok := typ.(*ast.GPUBufferType); ok && !host {
						t = b.Elem
					}
					if b, ok := typ.(*ast.SliceType); ok && host {
						t = b.Elem
					}
				}
				want := ast.IntType
				if signature[i] == 'B' || signature[i] == 'f' {
					want = ast.FloatType
				}
				if t != want {
					return nil, typeError(a.Pos(), "incorrect tensor parameter type")
				}
				c.setExpr(a, typ, OriginOwned)
			}
			e.ResolvedCallee = "$" + e.Callee
			typ = ast.BoolType
			break
		}
		if e.Package == "" && e.Callee == "rbf" && len(e.Args) == 5 && depth == 0 {
			for i, a := range e.Args {
				id, ok := a.(*ast.IdentExpr)
				if !ok {
					return nil, typeError(a.Pos(), "expected RBF parameter")
				}
				t := inputs[id.Name]
				buf, ok := t.(*ast.GPUBufferType)
				if i < 3 && (!ok || buf.Elem != ast.FloatType) || i == 3 && t != ast.FloatType || i == 4 && t != ast.IntType {
					return nil, typeError(a.Pos(), "invalid RBF parameter")
				}
				c.setExpr(id, t, OriginOwned)
			}
			e.ResolvedCallee = "$rbf"
			typ = ast.BoolType
			break
		}
		if e.Package == "" && depth == 0 && (e.Callee == "denseLayer" || e.Callee == "fitsDense" || e.Callee == "conv3Relu" || e.Callee == "fitsConv3" || e.Callee == "ramp" || e.Callee == "fitsRamp") {
			arity, buffers := 7, 3
			if e.Callee == "denseLayer" || e.Callee == "fitsDense" {
				buffers = 4
				if len(e.Args) == 8 {
					arity = 8
				}
			}
			if e.Callee == "ramp" || e.Callee == "fitsRamp" {
				arity = 3
			}
			if len(e.Args) != arity {
				return nil, typeError(e.Pos(), "expected %d parameters", arity)
			}
			for i, a := range e.Args {
				id, ok := a.(*ast.IdentExpr)
				if !ok {
					return nil, typeError(a.Pos(), "expected a tensor parameter")
				}
				arg := inputs[id.Name]
				if arity == 3 && i > 0 {
					if arg != ast.FloatType {
						return nil, typeError(a.Pos(), "expected float")
					}
				} else if i < buffers {
					var elem ast.Type
					switch x := arg.(type) {
					case *ast.GPUBufferType:
						elem = x.Elem
					case *ast.SliceType:
						elem = x.Elem
					}
					if elem != ast.FloatType {
						return nil, typeError(a.Pos(), "expected float buffer")
					}
				} else if arg != ast.IntType {
					return nil, typeError(a.Pos(), "expected integer dimension")
				}
				c.setExpr(id, arg, OriginOwned)
			}
			e.ResolvedCallee = "$" + e.Callee
			typ = ast.BoolType
			break
		}
		if e.Package == "" && depth == 0 && kernelPost && e.Callee == "gather" {
			if len(e.Args) != 3 {
				return nil, typeError(e.Pos(), "gather expects data, indices and output buffers")
			}
			for i, a := range e.Args {
				id, ok := a.(*ast.IdentExpr)
				if !ok {
					return nil, typeError(a.Pos(), "expected a buffer parameter")
				}
				buf, ok := inputs[id.Name].(*ast.GPUBufferType)
				want := ast.FloatType
				if i == 1 {
					want = ast.IntType
				}
				if !ok || buf.Elem != want {
					return nil, typeError(a.Pos(), "expected gpu.Buffer[%s]", want)
				}
				c.setExpr(id, buf, OriginOwned)
			}
			e.ResolvedCallee = "$gather"
			typ = ast.BoolType
			break
		}
		if e.Package == "" && depth == 0 && (e.Callee == "histogram" || e.Callee == "scatterSum" || e.Callee == "scatterMin" || e.Callee == "scatterMax") {
			want := 3
			if e.Callee == "histogram" {
				want = 2
			}
			if len(e.Args) != want {
				return nil, typeError(e.Pos(), "%s expects %d buffers", e.Callee, want)
			}
			for _, a := range e.Args {
				id, ok := a.(*ast.IdentExpr)
				if !ok {
					return nil, typeError(a.Pos(), "expected a buffer parameter")
				}
				buf, ok := inputs[id.Name].(*ast.GPUBufferType)
				if !ok || buf.Elem != ast.IntType {
					return nil, typeError(a.Pos(), "expected gpu.Buffer[int]")
				}
				c.setExpr(id, buf, OriginOwned)
			}
			e.ResolvedCallee = "$" + e.Callee
			typ = ast.BoolType
			break
		}
		if e.Package == "" && ((e.Callee == "matmul" || e.Callee == "jacobi") && len(e.Args) == 4 || e.Callee == "rotateRGB" && len(e.Args) == 6) && depth == 0 {
			buffers := 3
			if e.Callee == "jacobi" || e.Callee == "rotateRGB" {
				buffers = 2
			}
			for i, a := range e.Args {
				id, ok := a.(*ast.IdentExpr)
				if !ok {
					return nil, typeError(a.Pos(), "expected a grid parameter")
				}
				typ := inputs[id.Name]
				gpu, ok := typ.(*ast.GPUBufferType)
				if i < buffers && (!ok || gpu.Elem != ast.IntType) || i >= buffers && typ != ast.IntType {
					return nil, typeError(a.Pos(), "invalid grid parameter")
				}
				c.setExpr(id, typ, OriginOwned)
			}
			e.ResolvedCallee = "$" + e.Callee
			typ = ast.BoolType
			break
		}
		relu := kernelPost && e.Callee == "relu" && len(e.Args) == 1
		pointwise := kernelPost && e.Callee == "pointwise" && len(e.Args) == 2
		if e.Package == "" && depth == 0 && (relu || pointwise || e.Callee == "scales" && len(e.Args) == 2) {
			id, ok := e.Args[0].(*ast.IdentExpr)
			if !ok {
				return nil, typeError(e.Pos(), "expected device buffer")
			}
			buf, ok := inputs[id.Name].(*ast.GPUBufferType)
			if !ok || buf.Elem != ast.FloatType {
				return nil, typeError(e.Pos(), "expected float device buffer")
			}
			c.setExpr(id, buf, OriginOwned)
			if pointwise {
				typ, err := child(e.Args[1])
				if err != nil {
					return nil, err
				}
				if typ != ast.FloatType {
					return nil, typeError(e.Pos(), "expected a float expression over the input lane")
				}
			} else if !relu {
				if _, ok := e.Args[1].(*ast.FloatLiteral); !ok {
					return nil, typeError(e.Pos(), "expected float scale factor")
				}
				if _, err := child(e.Args[1]); err != nil {
					return nil, err
				}
			}
			e.ResolvedCallee = "$" + e.Callee
			typ = ast.BoolType
			break
		}
		if e.Package == "" && e.Callee == "serving" && len(e.Args) == 1 && depth == 0 && inputs["result"] == ast.IntType {
			if _, ok := e.Args[0].(*ast.IntLiteral); !ok {
				return nil, typeError(e.Pos(), "serving requires an integer port literal")
			}
			if _, err := child(e.Args[0]); err != nil {
				return nil, err
			}
			e.ResolvedCallee = "$serving"
			typ = ast.BoolType
			break
		}
		if e.Package == "" && e.Callee == "allBetween" && len(e.Args) == 3 {
			var element ast.Type
			for i, a := range e.Args {
				t, err := child(a)
				if err != nil {
					return nil, err
				}
				elem, ok := ast.ElementType(t)
				if i == 0 {
					element = elem
				}
				if i == 0 && (!ok || elem != ast.IntType && elem != ast.FloatType) || i > 0 && t != element {
					return nil, typeError(a.Pos(), "expected numeric collection and matching lower and upper bounds")
				}
			}
			e.ResolvedCallee = "$allBetween"
			typ = ast.BoolType
			break
		}
		if e.Package == "" && e.Callee == "len" && len(e.Args) == 1 {
			arg, err := child(e.Args[0])
			if err != nil {
				return nil, err
			}
			_, sequence := ast.ElementType(arg)
			_, dict := arg.(*ast.MapType)
			if arg != ast.StringType && !sequence && !dict {
				return nil, typeError(e.Pos(), "contract len requires a string or collection")
			}
			c.info.LenCalls[e] = arg
			typ = ast.IntType
			break
		}
		if e.Package == "" && e.Callee == "cap" && len(e.Args) == 1 {
			arg, err := child(e.Args[0])
			if err != nil {
				return nil, err
			}
			if _, isList := arg.(*ast.ListType); !isList {
				return nil, typeError(e.Pos(), "contract cap requires a list")
			}
			c.info.CapCalls[e] = arg
			typ = ast.IntType
			break
		}
		if e.Package != "" || (e.Callee != "min" && e.Callee != "max") || len(e.Args) != 2 {
			return nil, typeError(e.Pos(), "expected len(string), min(int, int) or max(int, int)")
		}
		for _, a := range e.Args {
			t, err := child(a)
			if err != nil {
				return nil, err
			}
			if t != ast.IntType {
				return nil, typeError(a.Pos(), "expected int in %s", e.Callee)
			}
		}
		e.ResolvedCallee = "$" + e.Callee
		typ = ast.IntType
	default:
		return nil, typeError(expr.Pos(), "unsupported contract expression %T", expr)
	}
	if err != nil {
		return nil, err
	}
	_, ptr := typ.(*ast.PointerType)
	_, seq := ast.ElementType(typ)
	_, dict := typ.(*ast.MapType)
	_, enumTyp := typ.(*ast.EnumType)
	if typ != ast.ErrorType && typ != ast.FloatType && typ != ast.IntType && typ != ast.BoolType && typ != ast.StringType && !enumTyp && !(depth > 0 && (ptr || seq || dict)) {
		return nil, typeError(expr.Pos(), "contracts support int, float, bool, string, error, and enum, got %s", typ)
	}
	c.setExpr(expr, typ, OriginOwned)
	return typ, nil
}

// Loop clauses refer to the current values at the loop head. Body locals
// are out of scope, and no runtime calls are permitted in annotations.
func (c *checker) checkLoopContracts(locals *scope, clauses []ast.Contract) error {
	inputs := map[string]ast.Type{}
	for layer := locals; layer != nil; layer = layer.parent {
		for name, l := range layer.locals {
			if _, seen := inputs[name]; !seen && !l.isConst {
				inputs[name] = l.typ
			}
		}
	}
	for _, cl := range clauses {
		t, err := c.contractExpr(cl.Condition, inputs, 0, false)
		if err != nil {
			return err
		}
		expected := ast.BoolType
		if cl.Kind == "decreases" {
			expected = ast.IntType
		}
		if t != expected {
			return typeError(cl.Pos, "%s must have type %s", cl.Kind, expected)
		}
	}
	return nil
}
