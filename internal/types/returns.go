package types

import (
	"strings"

	"github.com/claudioscheer/trux/internal/ast"
)

// A returned collection can be a copy or a view into a particular parameter.
// Keep the field path so returning a nested field does not borrow its siblings.
type resultSource struct {
	param  int // one-based, zero when no parameter is known
	path   string
	copied bool
}

func (c *checker) checkFunction(fn *ast.FuncDecl) error {
	// Locals is populated on entry. A recursive edge uses the conservative
	// fallback until all return paths in the callee have been checked.
	if c.info.Locals[fn] != nil {
		return nil
	}
	child := &checker{
		info:       c.info,
		functions:  c.functions,
		constDecls: c.constDecls,
		consts:     c.consts,
		constState: c.constState,
		summaries:  c.summaries,
		calls:      c.calls,
	}
	if err := child.checkFunc(fn); err != nil {
		return err
	}
	if c.firstGPUUse == nil {
		c.firstGPUUse = child.firstGPUUse
	}
	c.summaries[fn.Name] = child.exits
	return nil
}

func (c *checker) sourceOf(locals *scope, value ast.Expression) resultSource {
	switch e := value.(type) {
	case *ast.SliceExpr:
		return c.sourceOf(locals, e.Collection)
	case *ast.CallExpr:
		if results := c.calls[e]; len(results) == 1 {
			return results[0].source
		}
	case *ast.IdentExpr:
		local, _ := locals.lookup(e.Name)
		return local.source
	case *ast.FieldExpr:
		if _, ok := c.info.ExprTypes[e.Object].(*ast.StructType); ok {
			src := c.sourceOf(locals, e.Object)
			if src.param != 0 {
				if src.path != "" {
					src.path += "."
				}
				src.path += e.Field
				return src
			}
		}
	}
	return resultSource{}
}

func (c *checker) recordExit(locals *scope, stmt *ast.ReturnStmt, values []ast.Expression) {
	if c.deadCode > 0 || len(values) == 0 {
		return
	}
	var exit []resultSource
	if call, ok := values[0].(*ast.CallExpr); ok && len(values) == 1 && len(c.calls[call]) > 1 {
		// A forwarded tuple can contain views into locals of this function.
		// Copy just those fields before destroying its frame.
		results := c.calls[call]
		copies := make([]bool, len(results))
		for i, r := range results {
			src := r.source
			if originCopiesOut(r.origin) {
				copies[i] = true
				src = resultSource{copied: true}
			}
			exit = append(exit, src)
		}
		c.info.TupleCopies[stmt] = copies
	} else {
		for _, v := range values {
			src := c.sourceOf(locals, v)
			if originCopiesOut(c.exprOrigin(v)) {
				src = resultSource{copied: true}
			}
			exit = append(exit, src)
		}
	}
	c.exits = append(c.exits, exit)
}

func (c *checker) callResults(locals *scope, call *ast.CallExpr, sig FuncSig) []localInfo {
	types := []ast.Type{sig.ReturnType}
	if tuple, ok := sig.ReturnType.(*ast.TupleType); ok {
		types = tuple.Types
	}
	out := make([]localInfo, len(types))
	for i, typ := range types {
		out[i] = localInfo{typ: typ, origin: c.originForCallResult(typ)}
		_, isStruct := typ.(*ast.StructType)
		if !isStruct && !isMutableCollection(typ) {
			continue
		}
		for n, exit := range c.summaries[sig.Name] {
			result := localInfo{typ: typ, origin: OriginUnknown}
			if i < len(exit) {
				src := exit[i]
				switch {
				case src.copied:
					result.origin = OriginFrameOwned
				case src.param != 0:
					arg := call.Args[src.param-1]
					result.origin = c.exprOrigin(arg)
					result.fields = c.fieldsOf(locals, arg)
					result.source = c.sourceOf(locals, arg)
					if src.path != "" {
						result.origin = result.fields.get(src.path, result.origin)
						result.fields = result.fields.children(src.path)
						if result.source.param != 0 {
							result.source.path = strings.TrimPrefix(result.source.path+"."+src.path, ".")
						}
					}
				}
			}
			if n == 0 {
				out[i] = result
			} else {
				out[i], _ = joinLocal(out[i], result)
			}
		}
	}
	return out
}
