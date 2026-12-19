package verify

import "github.com/claudioscheer/trux/internal/ir"

func capture(target *ir.Expr) pattern {
	return func(e ir.Expr) bool {
		if _, ok := e.(*ir.IdentExpr); !ok {
			return false
		}
		*target = e
		return true
	}
}

func assignment(stmt ir.Stmt, name string, rhs pattern) bool {
	x, ok := stmt.(*ir.AssignStmt)
	return ok && len(x.Targets) <= 1 && x.Operator == "" && x.Name == name && rhs(x.Value)
}

// Match the inverse mapping from an output pixel to an input coordinate.
// For an odd turn the output column is in [0,height) and its row in
// [0,width). For even turns the original bounds apply. Reflection about
// the last valid index preserves each bound. RGB offsets 3*i+[0,2] form
// disjoint triples covering the entire output vector.
func rotation(body []ir.Stmt, pixel string) ([]ir.Expr, bool) {
	if len(body) != 11 {
		return nil, false
	}
	var params [6]ir.Expr
	var locals [7]*ir.LetStmt
	names := []string{pixel}
	for i, j := range []int{0, 1, 2, 3, 5, 6, 7} {
		x, ok := body[j].(*ir.LetStmt)
		if !ok || len(x.Bindings) > 1 {
			return nil, false
		}
		locals[i] = x
		names = append(names, x.Name)
	}
	row, col := variable(locals[0].Name), variable(locals[1].Name)
	srcRow, srcCol := locals[2].Name, locals[3].Name
	if !binary(variable(pixel), "/", capture(&params[4]))(locals[0].Value) {
		return nil, false
	}
	stride := variable(params[4].(*ir.IdentExpr).Name)
	if !binary(variable(pixel), "-", binary(row, "*", stride))(locals[1].Value) || !row(locals[2].Value) || !col(locals[3].Value) {
		return nil, false
	}
	rest := body[4:5]
	for j, n := range []string{"1", "2", "3"} {
		if len(rest) != 1 {
			return nil, false
		}
		branch, ok := rest[0].(*ir.IfStmt)
		if !ok || len(branch.Then) != 2 {
			return nil, false
		}
		turns := capture(&params[5])
		if j != 0 {
			turns = variable(params[5].(*ir.IdentExpr).Name)
		}
		if !binary(turns, "==", integer(n))(branch.Condition) {
			return nil, false
		}
		reflect := func(size, coord pattern) pattern { return binary(binary(size, "-", integer("1")), "-", coord) }
		var y, x pattern
		switch j {
		case 0:
			y, x = reflect(capture(&params[3]), col), row
		case 1:
			y, x = reflect(variable(params[3].(*ir.IdentExpr).Name), row), reflect(capture(&params[2]), col)
		case 2:
			y, x = col, reflect(variable(params[2].(*ir.IdentExpr).Name), row)
		}
		if !assignment(branch.Then[0], srcRow, y) || !assignment(branch.Then[1], srcCol, x) {
			return nil, false
		}
		rest = branch.Else
	}
	if len(rest) != 0 || !offset(variable(srcRow), params[2].(*ir.IdentExpr).Name, variable(srcCol))(locals[4].Value) || !binary(variable(pixel), "*", integer("3"))(locals[5].Value) || !binary(variable(locals[4].Name), "*", integer("3"))(locals[6].Value) {
		return nil, false
	}
	for j, k := range []string{"0", "1", "2"} {
		store, ok := body[8+j].(*ir.IndexAssignStmt)
		if !ok || store.Operator != "" {
			return nil, false
		}
		read, ok := store.Value.(*ir.IndexExpr)
		if !ok {
			return nil, false
		}
		dst, src := variable(locals[5].Name), variable(locals[6].Name)
		if j == 0 {
			if !capture(&params[0])(read.Collection) || !capture(&params[1])(store.Target.Collection) {
				return nil, false
			}
		} else {
			if !named(read.Collection, params[0].(*ir.IdentExpr).Name) || !named(store.Target.Collection, params[1].(*ir.IdentExpr).Name) {
				return nil, false
			}
			dst, src = binary(dst, "+", integer(k)), binary(src, "+", integer(k))
		}
		if !dst(store.Target.Index) || !src(read.Index) {
			return nil, false
		}
	}
	for _, e := range params {
		names = append(names, e.(*ir.IdentExpr).Name)
	}
	return params[:], fresh(names...)
}

func (c *checker) rotationKernel(f *ir.Func) {
	if f.Injected != 1 || len(f.Params) != 7 || len(f.Contracts) != 1 || f.Contracts[0].Kind != "ensures" {
		c.stop("expected rotation contract")
	}
	spec, ok := f.Contracts[0].Condition.(*ir.CallExpr)
	if !ok || spec.Callee != "$rotateRGB" || len(spec.Args) != 6 {
		c.stop("expected rotateRGB")
	}
	args, ok := rotation(f.Body, f.Params[0].Name)
	if !ok {
		c.stop("unproved RGB coordinate mapping")
	}
	for i, e := range args {
		if !named(e, f.Params[i+1].Name) || !named(spec.Args[i], f.Params[i+1].Name) {
			c.stop("incorrect rotation argument order")
		}
	}
}

func (c *checker) rotate(s scope, pixels int64, args []ir.Expr, device bool) {
	in, out := c.gridSlot(s, args[0], device), c.gridSlot(s, args[1], device)
	if s[in].v.grid.prefix != 0 {
		c.stop("partial image")
	}
	w, h := c.dimension(s, args[2]), c.dimension(s, args[3])
	stride, turns := c.dimension(s, args[4]), c.eval(s, args[5])
	src := s[in].v.grid
	if in == out || src.op == "uninitialized" || pixels != w*h || src.length() != pixels*3 || s[out].v.grid.length() != pixels*3 || turns.lo != turns.hi || turns.lo < 0 || turns.hi > 3 {
		c.stop("invalid RGB rotation shape or input")
	}
	if turns.lo%2 == 1 && stride != h || turns.lo%2 == 0 && stride != w {
		c.stop("wrong rotated width")
	}
	c.setGrid(s, out, grid{op: "rotateRGB", w: w * 3, h: h, a: src, turns: turns.lo, elem: src.elem})
}
