package certificate

import (
	"slices"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
)

// Each proof row has fresh local storage. Views retain their backing
// cells across nested blocks. A clone has its own allocation.
type memory struct{ cells []term }

func (m *machine) allocate(n int64) {
	if n < 0 || n > int64(m.fuel) {
		reject("invalid or excessive certificate allocation")
	}
	m.fuel -= int(n)
}

func (m *machine) slice(s env, e ir.Expr) *memory {
	m.tick()
	t, ok := e.Type().(*ast.SliceType)
	if !ok || t.Elem != ast.IntType && t.Elem != ast.BoolType {
		reject("unsupported certificate storage")
	}
	switch x := e.(type) {
	case *ir.IdentExpr:
		if a := s[x.Name].memory; a != nil {
			return a
		}
	case *ir.MakeExpr:
		n := m.expr(s, x.Len).number()
		m.allocate(n)
		return &memory{make([]term, n)}
	case *ir.CloneExpr:
		a := m.slice(s, x.Value)
		m.allocate(int64(len(a.cells)))
		return &memory{slices.Clone(a.cells)}
	case *ir.SliceExpr:
		a := m.slice(s, x.Collection)
		lo, hi := int64(0), int64(len(a.cells))
		if x.Start != nil {
			lo = m.expr(s, x.Start).number()
		}
		if x.End != nil {
			hi = m.expr(s, x.End).number()
		}
		if lo < 0 || hi < lo || hi > int64(len(a.cells)) {
			reject("slice bounds")
		}
		return &memory{a.cells[lo:hi]}
	}
	reject("unsupported certificate slice")
	return nil
}

func (m *machine) cell(s env, x *ir.IndexExpr) *term {
	a := m.slice(s, x.Collection)
	i := m.expr(s, x.Index).number()
	if i < 0 || i >= int64(len(a.cells)) {
		reject("index out of bounds")
	}
	return &a.cells[i]
}
