package verify

import (
	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
	"github.com/claudioscheer/trux/internal/types"
)

// launch2d uses 16x16 blocks. Match a complete tile protocol: every lane
// owns one slot per array, loads or zero pads it, and crosses both barriers
// on every iteration. Only the global loads and final store are conditional.
func (p plane) tiledProduct(body []ir.Stmt, a, b, out string) bool {
	if len(body) != 8 || p.width != p.height {
		return false
	}
	shared := func(i int) string {
		d, ok := body[i].(*ir.GPUSharedStmt)
		if !ok || d.Type.Length != 256 || d.Type.Elem != ast.IntType {
			return ""
		}
		return d.Name
	}
	coord := func(kind types.GPUCallKind) pattern {
		return func(e ir.Expr) bool { x, ok := e.(*ir.GPUCoordExpr); return ok && x.Kind == kind }
	}
	binding := func(stmt ir.Stmt, match pattern) string {
		d, ok := stmt.(*ir.LetStmt)
		if !ok || len(d.Bindings) > 1 || !match(d.Value) {
			return ""
		}
		return d.Name
	}
	tileIndex := func(y, x string) pattern { return binary(binary(variable(y), "*", integer("16")), "+", variable(x)) }
	left, right := shared(0), shared(1)
	x, y := binding(body[2], coord(types.GPUCallThreadX)), binding(body[3], coord(types.GPUCallThreadY))
	lane, sum := binding(body[4], tileIndex(y, x)), binding(body[5], integer("0"))
	tiles, ok := body[6].(*ir.ForRangeStmt)
	n := variable(p.width)
	if !ok || len(tiles.Bindings) != 1 || len(tiles.Body) != 9 || !binary(binary(n, "+", integer("15")), "/", integer("16"))(tiles.Iterable) {
		return false
	}
	tile := tiles.Bindings[0].Name
	loop := tiles.Body
	ac, br := binding(loop[0], tileIndex(tile, x)), binding(loop[1], tileIndex(tile, y))
	inner, ok := loop[7].(*ir.ForRangeStmt)
	if !ok || len(inner.Bindings) != 1 || len(inner.Body) != 1 || !integer("16")(inner.Iterable) {
		return false
	}
	k := inner.Bindings[0].Name
	if !fresh(p.row, p.col, p.width, a, b, out, left, right, x, y, lane, sum, tile, ac, br, k) {
		return false
	}
	store := func(stmt ir.Stmt, dst, src pattern) bool {
		st, ok := stmt.(*ir.IndexAssignStmt)
		return ok && st.Operator == "" && dst(st.Target) && src(st.Value)
	}
	guarded := func(stmt ir.Stmt, r, c string, dst, src pattern) bool {
		branch, ok := stmt.(*ir.IfStmt)
		cond := binary(binary(variable(r), "<", n), "&&", binary(variable(c), "<", n))
		return ok && len(branch.Then) == 1 && len(branch.Else) == 0 && cond(branch.Condition) && store(branch.Then[0], dst, src)
	}
	l, r := at(left, variable(lane)), at(right, variable(lane))
	if !store(loop[2], l, integer("0")) || !store(loop[3], r, integer("0")) ||
		!guarded(loop[4], p.row, ac, l, at(a, offset(variable(p.row), p.width, variable(ac)))) ||
		!guarded(loop[5], br, p.col, r, at(b, offset(variable(br), p.width, variable(p.col)))) {
		return false
	}
	_, ready := loop[6].(*ir.GPUBarrierStmt)
	_, done := loop[8].(*ir.GPUBarrierStmt)
	update, ok := inner.Body[0].(*ir.AssignStmt)
	product := binary(at(left, tileIndex(y, k)), "*", at(right, tileIndex(k, x)))
	return ready && done && ok && update.Name == sum && len(update.Targets) <= 1 && update.Operator == "" &&
		binary(variable(sum), "+", product)(update.Value) && guarded(body[7], p.row, p.col, at(out, p.index()), variable(sum))
}
