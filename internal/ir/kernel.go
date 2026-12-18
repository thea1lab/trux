package ir

// Record every subscript during lowering, including reads in expressions,
// conditions and loop headers. A shadowed or reassigned name is not a proof
// of a thread coordinate, even if it looks like one at the store.
type kernelAccesses struct {
	indices map[string][]Expr
	defs    map[string]Expr
	changed map[string]bool
}

func newKernelAccesses(fn *Func) *kernelAccesses {
	k := &kernelAccesses{make(map[string][]Expr), make(map[string]Expr), make(map[string]bool)}
	for _, p := range fn.Params {
		k.defs[p.Name] = nil
	}
	return k
}

func (k *kernelAccesses) define(name string, value Expr) {
	if _, exists := k.defs[name]; exists {
		k.changed[name] = true
	}
	k.defs[name] = value
}

func (k *kernelAccesses) stable(expr Expr) string {
	if id, ok := expr.(*IdentExpr); ok && !k.changed[id.Name] {
		return id.Name
	}
	return ""
}

// Each writable parameter must use the same injective index for every
// access. The host still has to check buffer aliases and the actual stride.
func (k *kernelAccesses) independent(fn *Func) (bool, string) {
	if fn.Injected == 0 {
		return false, ""
	}
	stride := ""
	for name := range fn.BufferWrites {
		if len(k.indices[name]) == 0 {
			return false, ""
		}
		for _, index := range k.indices[name] {
			if value := k.defs[k.stable(index)]; value != nil {
				index = value
			}
			if fn.Injected == 1 {
				if k.stable(index) != fn.Params[0].Name {
					return false, ""
				}
				continue
			}
			sum, ok := index.(*BinaryExpr)
			if !ok || sum.Operator != "+" || k.stable(sum.Right) != fn.Params[1].Name {
				return false, ""
			}
			product, ok := sum.Left.(*BinaryExpr)
			if !ok || product.Operator != "*" || k.stable(product.Left) != fn.Params[0].Name {
				return false, ""
			}
			width := k.stable(product.Right)
			if width == "" || width == fn.Params[0].Name || width == fn.Params[1].Name ||
				k.defs[width] != nil || (stride != "" && stride != width) {
				return false, ""
			}
			stride = width
		}
	}
	return true, stride
}
