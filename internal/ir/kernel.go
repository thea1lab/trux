package ir

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/claudioscheer/trux/internal/ast"
)

// UniformTerm is one product term coeff * vars[0] * ... in a normalized
// thread-invariant integer expression. Empty Vars represents a constant term.
type UniformTerm struct {
	Coeff int64
	Vars  []string `json:",omitempty"`
}

// UniformExpr is a canonical polynomial of thread-invariant kernel parameters
// and integer literals. Empty Terms represents 0.
type UniformExpr struct {
	Terms []UniformTerm `json:",omitempty"`
}

func constUniform(v int64) UniformExpr {
	if v == 0 {
		return UniformExpr{}
	}
	return UniformExpr{Terms: []UniformTerm{{Coeff: v}}}
}

func paramUniform(name string) UniformExpr {
	return UniformExpr{Terms: []UniformTerm{{Coeff: 1, Vars: []string{name}}}}
}

func (u UniformExpr) IsZero() bool {
	return len(u.Terms) == 0
}

func (u UniformExpr) ConstValue() (int64, bool) {
	if len(u.Terms) == 0 {
		return 0, true
	}
	if len(u.Terms) == 1 && len(u.Terms[0].Vars) == 0 {
		return u.Terms[0].Coeff, true
	}
	return 0, false
}

func (u UniformExpr) SingleParam() (string, bool) {
	if len(u.Terms) == 1 && u.Terms[0].Coeff == 1 && len(u.Terms[0].Vars) == 1 {
		return u.Terms[0].Vars[0], true
	}
	return "", false
}

func (u UniformExpr) Equal(other UniformExpr) bool {
	if len(u.Terms) != len(other.Terms) {
		return false
	}
	for i := range u.Terms {
		if u.Terms[i].Coeff != other.Terms[i].Coeff || !slices.Equal(u.Terms[i].Vars, other.Terms[i].Vars) {
			return false
		}
	}
	return true
}

func (u UniformExpr) String() string {
	if len(u.Terms) == 0 {
		return "0"
	}
	var b strings.Builder
	for i, term := range u.Terms {
		coeff := term.Coeff
		if i > 0 {
			if coeff < 0 {
				b.WriteString(" - ")
				coeff = -coeff
			} else {
				b.WriteString(" + ")
			}
		} else if coeff < 0 {
			b.WriteByte('-')
			coeff = -coeff
		}
		if len(term.Vars) == 0 {
			b.WriteString(strconv.FormatInt(coeff, 10))
			continue
		}
		if coeff != 1 {
			b.WriteString(strconv.FormatInt(coeff, 10))
			b.WriteString(" * ")
		}
		b.WriteString(strings.Join(term.Vars, " * "))
	}
	return b.String()
}

func checkedAddInt64(a, b int64) (int64, bool) {
	if (b > 0 && a > math.MaxInt64-b) || (b < 0 && a < math.MinInt64-b) {
		return 0, false
	}
	return a + b, true
}

func checkedMulInt64(a, b int64) (int64, bool) {
	if a == 0 || b == 0 {
		return 0, true
	}
	if (a == -1 && b == math.MinInt64) || (b == -1 && a == math.MinInt64) {
		return 0, false
	}
	if a > 0 {
		if b > 0 {
			if a > math.MaxInt64/b {
				return 0, false
			}
		} else if b < math.MinInt64/a {
			return 0, false
		}
	} else {
		if b > 0 {
			if a < math.MinInt64/b {
				return 0, false
			}
		} else if a < math.MaxInt64/b {
			return 0, false
		}
	}
	return a * b, true
}

func compareVars(a, b []string) int {
	if len(a) != len(b) {
		if len(a) < len(b) {
			return -1
		}
		return 1
	}
	for i := range a {
		if a[i] != b[i] {
			if a[i] < b[i] {
				return -1
			}
			return 1
		}
	}
	return 0
}

func normalizeTerms(terms []UniformTerm) (UniformExpr, bool) {
	if len(terms) == 0 {
		return UniformExpr{}, true
	}
	sorted := make([]UniformTerm, 0, len(terms))
	for _, t := range terms {
		if t.Coeff == 0 {
			continue
		}
		vars := slices.Clone(t.Vars)
		sort.Strings(vars)
		sorted = append(sorted, UniformTerm{Coeff: t.Coeff, Vars: vars})
	}
	sort.Slice(sorted, func(i, j int) bool {
		return compareVars(sorted[i].Vars, sorted[j].Vars) < 0
	})
	merged := make([]UniformTerm, 0, len(sorted))
	for _, t := range sorted {
		if len(merged) > 0 && slices.Equal(merged[len(merged)-1].Vars, t.Vars) {
			sum, ok := checkedAddInt64(merged[len(merged)-1].Coeff, t.Coeff)
			if !ok {
				return UniformExpr{}, false
			}
			if sum == 0 {
				merged = merged[:len(merged)-1]
			} else {
				merged[len(merged)-1].Coeff = sum
			}
			continue
		}
		merged = append(merged, t)
	}
	return UniformExpr{Terms: merged}, true
}

func uniformNeg(u UniformExpr) (UniformExpr, bool) {
	if len(u.Terms) == 0 {
		return UniformExpr{}, true
	}
	out := make([]UniformTerm, len(u.Terms))
	for i, t := range u.Terms {
		if t.Coeff == math.MinInt64 {
			return UniformExpr{}, false
		}
		out[i] = UniformTerm{Coeff: -t.Coeff, Vars: slices.Clone(t.Vars)}
	}
	return UniformExpr{Terms: out}, true
}

func uniformAdd(a, b UniformExpr) (UniformExpr, bool) {
	if a.IsZero() {
		return b, true
	}
	if b.IsZero() {
		return a, true
	}
	combined := make([]UniformTerm, 0, len(a.Terms)+len(b.Terms))
	combined = append(combined, a.Terms...)
	combined = append(combined, b.Terms...)
	return normalizeTerms(combined)
}

func uniformSub(a, b UniformExpr) (UniformExpr, bool) {
	negB, ok := uniformNeg(b)
	if !ok {
		return UniformExpr{}, false
	}
	return uniformAdd(a, negB)
}

func uniformMul(a, b UniformExpr) (UniformExpr, bool) {
	if a.IsZero() || b.IsZero() {
		return UniformExpr{}, true
	}
	// Cap expansion to keep pathological nested products bounded.
	if len(a.Terms)*len(b.Terms) > 32 {
		return UniformExpr{}, false
	}
	prod := make([]UniformTerm, 0, len(a.Terms)*len(b.Terms))
	for _, ta := range a.Terms {
		for _, tb := range b.Terms {
			coeff, ok := checkedMulInt64(ta.Coeff, tb.Coeff)
			if !ok {
				return UniformExpr{}, false
			}
			vars := make([]string, 0, len(ta.Vars)+len(tb.Vars))
			vars = append(vars, ta.Vars...)
			vars = append(vars, tb.Vars...)
			prod = append(prod, UniformTerm{Coeff: coeff, Vars: vars})
		}
	}
	return normalizeTerms(prod)
}

// KernelAccessProof records the compiler's thread-independence proof for one
// writable buffer parameter of a kernel.
type KernelAccessProof struct {
	RowWidth   string      `json:",omitempty"`
	RowDivisor string      `json:",omitempty"`
	Buffer     string      `json:",omitempty"`
	RowStride  UniformExpr `json:",omitempty"` // 1D: index stride; 2D: row stride
	ColStride  UniformExpr `json:",omitempty"` // 2D: col stride
	Offset     UniformExpr `json:",omitempty"`
}

// ExplainSafety returns a plain-English summary of whether the kernel can skip
// runtime race tracking and which runtime conditions enable the faster path.
func (fn *Func) ExplainSafety() string {
	if !fn.Kernel {
		return ""
	}
	if !fn.Independent {
		if fn.TrackReason != "" {
			return "tracked: " + fn.TrackReason
		}
		return "tracked: compiler could not prove thread-independent writes"
	}
	var conditions []string
	seen := make(map[string]bool)
	addCond := func(cond string) {
		if !seen[cond] {
			seen[cond] = true
			conditions = append(conditions, cond)
		}
	}
	for _, proof := range fn.AccessProofs {
		if proof.RowWidth != "" {
			addCond(fmt.Sprintf("disjoint rows of %s elements fit %s", proof.RowWidth, proof.Buffer))
			if proof.RowDivisor != "" {
				addCond(proof.RowDivisor + " > 0")
			}
		} else if fn.Injected == 1 {
			if _, isConst := proof.RowStride.ConstValue(); !isConst {
				addCond(fmt.Sprintf("%s != 0", proof.RowStride.String()))
			}
		} else if fn.Injected == 2 {
			addCond(fmt.Sprintf("2D strides (row: %s, col: %s) separate threads for launch dimensions", proof.RowStride.String(), proof.ColStride.String()))
		}
	}
	buffers := 0
	writers := 0
	for _, param := range fn.Params[fn.Injected:] {
		if _, ok := param.Type.(*ast.GPUBufferType); ok {
			buffers++
			if fn.BufferWrites[param.Name] {
				writers++
			}
		}
	}
	if writers > 0 && buffers > 1 {
		addCond("writable buffer arguments do not alias other buffer arguments")
	}
	if len(conditions) == 0 {
		return "fast path: compiler proved thread-independent accesses with no runtime guards needed"
	}
	return "fast path when " + strings.Join(conditions, " and ") + "; otherwise runtime race tracking runs"
}

type affineIndex struct {
	c0     UniformExpr
	c1     UniformExpr
	offset UniformExpr
}

func (a affineIndex) equal(b affineIndex) bool {
	return a.c0.Equal(b.c0) && a.c1.Equal(b.c1) && a.offset.Equal(b.offset)
}

func (a affineIndex) isUniform() bool {
	return a.c0.IsZero() && a.c1.IsZero()
}

func affineAdd(a, b affineIndex) (affineIndex, bool) {
	c0, ok := uniformAdd(a.c0, b.c0)
	if !ok {
		return affineIndex{}, false
	}
	c1, ok := uniformAdd(a.c1, b.c1)
	if !ok {
		return affineIndex{}, false
	}
	off, ok := uniformAdd(a.offset, b.offset)
	if !ok {
		return affineIndex{}, false
	}
	return affineIndex{c0: c0, c1: c1, offset: off}, true
}

func affineSub(a, b affineIndex) (affineIndex, bool) {
	c0, ok := uniformSub(a.c0, b.c0)
	if !ok {
		return affineIndex{}, false
	}
	c1, ok := uniformSub(a.c1, b.c1)
	if !ok {
		return affineIndex{}, false
	}
	off, ok := uniformSub(a.offset, b.offset)
	if !ok {
		return affineIndex{}, false
	}
	return affineIndex{c0: c0, c1: c1, offset: off}, true
}

func affineNeg(a affineIndex) (affineIndex, bool) {
	c0, ok := uniformNeg(a.c0)
	if !ok {
		return affineIndex{}, false
	}
	c1, ok := uniformNeg(a.c1)
	if !ok {
		return affineIndex{}, false
	}
	off, ok := uniformNeg(a.offset)
	if !ok {
		return affineIndex{}, false
	}
	return affineIndex{c0: c0, c1: c1, offset: off}, true
}

func affineScale(a affineIndex, factor UniformExpr) (affineIndex, bool) {
	c0, ok := uniformMul(a.c0, factor)
	if !ok {
		return affineIndex{}, false
	}
	c1, ok := uniformMul(a.c1, factor)
	if !ok {
		return affineIndex{}, false
	}
	off, ok := uniformMul(a.offset, factor)
	if !ok {
		return affineIndex{}, false
	}
	return affineIndex{c0: c0, c1: c1, offset: off}, true
}

// Record every subscript during lowering, including reads in expressions,
// conditions and loop headers. A shadowed or reassigned name is not a proof
// of a thread coordinate, even if it looks like one at the store.
type kernelAccesses struct {
	atomic      bool
	indices     map[string][]*IndexExpr
	loops       map[*IndexExpr]*ForStmt
	checkedRows map[*ForStmt]bool
	defs        map[string]Expr
	changed     map[string]bool
}

func newKernelAccesses(fn *Func) *kernelAccesses {
	k := &kernelAccesses{indices: make(map[string][]*IndexExpr), loops: make(map[*IndexExpr]*ForStmt), defs: make(map[string]Expr), changed: make(map[string]bool)}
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

func (k *kernelAccesses) parseAffine(fn *Func, expr Expr, depth int) (affineIndex, string, bool) {
	if depth > 32 || expr == nil {
		return affineIndex{}, "exceeds analysis depth", false
	}
	switch e := expr.(type) {
	case *IntLiteral:
		v, err := strconv.ParseInt(e.Value, 10, 64)
		if err != nil {
			return affineIndex{}, "uses out-of-range integer literal", false
		}
		return affineIndex{offset: constUniform(v)}, "", true
	case *IdentExpr:
		if k.changed[e.Name] {
			return affineIndex{}, fmt.Sprintf("uses reassigned or shadowed variable %q", e.Name), false
		}
		if fn.Injected >= 1 && e.Name == fn.Params[0].Name {
			return affineIndex{c0: constUniform(1)}, "", true
		}
		if fn.Injected >= 2 && e.Name == fn.Params[1].Name {
			return affineIndex{c1: constUniform(1)}, "", true
		}
		def, ok := k.defs[e.Name]
		if !ok {
			return affineIndex{}, fmt.Sprintf("uses non-uniform variable %q", e.Name), false
		}
		if def == nil {
			return affineIndex{offset: paramUniform(e.Name)}, "", true
		}
		return k.parseAffine(fn, def, depth+1)
	case *ConvertExpr:
		if ast.TypeEqual(e.TargetType, ast.IntType) && ast.TypeEqual(e.Value.Type(), ast.IntType) {
			return k.parseAffine(fn, e.Value, depth+1)
		}
		return affineIndex{}, fmt.Sprintf("uses numeric conversion to %s", e.TargetType), false
	case *UnaryExpr:
		inner, reason, ok := k.parseAffine(fn, e.Operand, depth+1)
		if !ok {
			return affineIndex{}, reason, false
		}
		switch e.Operator {
		case "-":
			neg, ok := affineNeg(inner)
			if !ok {
				return affineIndex{}, "overflows constant folding", false
			}
			return neg, "", true
		case "+":
			return inner, "", true
		default:
			return affineIndex{}, fmt.Sprintf("uses unsupported unary operator %q", e.Operator), false
		}
	case *BinaryExpr:
		left, reason, ok := k.parseAffine(fn, e.Left, depth+1)
		if !ok {
			return affineIndex{}, reason, false
		}
		right, reason, ok := k.parseAffine(fn, e.Right, depth+1)
		if !ok {
			return affineIndex{}, reason, false
		}
		switch e.Operator {
		case "+":
			sum, ok := affineAdd(left, right)
			if !ok {
				return affineIndex{}, "overflows constant folding", false
			}
			return sum, "", true
		case "-":
			diff, ok := affineSub(left, right)
			if !ok {
				return affineIndex{}, "overflows constant folding", false
			}
			return diff, "", true
		case "*":
			if left.isUniform() {
				scaled, ok := affineScale(right, left.offset)
				if !ok {
					return affineIndex{}, "overflows constant folding", false
				}
				return scaled, "", true
			}
			if right.isUniform() {
				scaled, ok := affineScale(left, right.offset)
				if !ok {
					return affineIndex{}, "overflows constant folding", false
				}
				return scaled, "", true
			}
			return affineIndex{}, "uses non-linear product of thread coordinates", false
		default:
			return affineIndex{}, fmt.Sprintf("uses non-affine operator %q", e.Operator), false
		}
	default:
		return affineIndex{}, "uses non-affine or buffer-dependent index", false
	}
}

// Each writable parameter must use the same injective affine index for every
// access. The host still checks non-constant strides and buffer aliases.
func (k *kernelAccesses) analyze(fn *Func) {
	if k.atomic {
		fn.TrackReason = "atomic updates require tracking to reject mixed ordinary accesses"
		return
	}
	if fn.Injected == 0 {
		fn.Independent = false
		fn.TrackReason = "kernel does not use injected launch coordinates"
		return
	}
	writers := make([]string, 0, len(fn.BufferWrites))
	for name := range fn.BufferWrites {
		writers = append(writers, name)
	}
	sort.Strings(writers)

	proofs := make([]KernelAccessProof, 0, len(writers))
	commonRowStride := ""
	commonRowStrideValid := fn.Injected == 2

	for _, name := range writers {
		if len(k.indices[name]) == 0 {
			fn.Independent = false
			fn.TrackReason = fmt.Sprintf("writable buffer %q has no recorded accesses", name)
			return
		}
		if proof, ok := k.disjointRows(fn, name); ok {
			proofs = append(proofs, proof)
			continue
		}
		var first affineIndex
		for idxPos, cell := range k.indices[name] {
			parsed, reason, ok := k.parseAffine(fn, cell.Index, 0)
			if !ok {
				fn.Independent = false
				fn.TrackReason = fmt.Sprintf("buffer %q index %s", name, reason)
				return
			}
			if idxPos == 0 {
				first = parsed
			} else if !parsed.equal(first) {
				fn.Independent = false
				fn.TrackReason = fmt.Sprintf("buffer %q uses different index expressions across accesses", name)
				return
			}
		}

		if fn.Injected == 1 {
			if first.c0.IsZero() {
				fn.Independent = false
				fn.TrackReason = fmt.Sprintf("buffer %q index does not depend on thread coordinate %q", name, fn.Params[0].Name)
				return
			}
			proofs = append(proofs, KernelAccessProof{
				Buffer:    name,
				RowStride: first.c0,
				Offset:    first.offset,
			})
			continue
		}

		if first.c0.IsZero() || first.c1.IsZero() {
			fn.Independent = false
			fn.TrackReason = fmt.Sprintf("buffer %q index must depend on both %q and %q coordinates", name, fn.Params[0].Name, fn.Params[1].Name)
			return
		}
		proofs = append(proofs, KernelAccessProof{
			Buffer:    name,
			RowStride: first.c0,
			ColStride: first.c1,
			Offset:    first.offset,
		})
		if commonRowStrideValid {
			colConst, isConst := first.c1.ConstValue()
			rowParam, isParam := first.c0.SingleParam()
			if !isConst || colConst != 1 || !isParam || (commonRowStride != "" && commonRowStride != rowParam) {
				commonRowStrideValid = false
			} else {
				commonRowStride = rowParam
			}
		}
	}

	fn.Independent = true
	fn.AccessProofs = proofs
	for _, proof := range proofs {
		if proof.RowWidth != "" {
			for _, cell := range k.indices[proof.Buffer] {
				cell.RowCovered = true
			}
		}
	}
	if commonRowStrideValid {
		fn.RowStride = commonRowStride
	}
}
