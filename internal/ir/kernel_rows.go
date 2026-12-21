package ir

import "github.com/claudioscheer/trux/internal/ast"

func rowName(x Expr) string {
	if id, ok := x.(*IdentExpr); ok {
		return id.Name
	}
	return ""
}

func rowOp(x Expr, op string) *BinaryExpr {
	if e, ok := x.(*BinaryExpr); ok && e.Operator == op {
		return e
	}
	return nil
}

func rowInt(x Expr, n string) bool {
	i, ok := x.(*IntLiteral)
	return ok && i.Value == n
}

// The quotient and remainder in a causal softmax reconstruct the lane:
// h=i/rows, t=i-h*rows, base=(h*rows+t)*width. For positive rows,
// t is in [0,rows), including when the final group is partial.
func (k *kernelAccesses) rowBase(fn *Func, base Expr) (width, rows, rem string) {
	lane := fn.Params[0].Name
	if id := rowName(base); id != "" && !k.changed[id] {
		base = k.defs[id]
	}
	product := rowOp(base, "*")
	if product == nil {
		return "", "", ""
	}
	width = rowName(product.Right)
	param := func(name string) bool {
		for _, p := range fn.Params[1:] {
			if p.Name == name && p.Type == ast.IntType && !k.changed[name] {
				return true
			}
		}
		return false
	}
	if !param(width) {
		return "", "", ""
	}
	if rowName(product.Left) == lane {
		return width, "", ""
	}
	add := rowOp(product.Left, "+")
	if add == nil {
		return "", "", ""
	}
	mul := rowOp(add.Left, "*")
	if mul == nil {
		return "", "", ""
	}
	h, rows, rem := rowName(mul.Left), rowName(mul.Right), rowName(add.Right)
	div, sub := rowOp(k.defs[h], "/"), rowOp(k.defs[rem], "-")
	if h == "" || rem == "" || k.changed[h] || k.changed[rem] || !param(rows) ||
		div == nil || rowName(div.Left) != lane || rowName(div.Right) != rows || sub == nil || rowName(sub.Left) != lane {
		return "", "", ""
	}
	back := rowOp(sub.Right, "*")
	if back == nil || rowName(back.Left) != h || rowName(back.Right) != rows {
		return "", "", ""
	}
	return width, rows, rem
}

// Restrict column uses to the body of their own unit-step loop. Reject
// even conditional counter writes, shadowing, and unmodeled effects.
func rowBody(body []Stmt, name string) bool {
	for _, st := range body {
		switch x := st.(type) {
		case *LetStmt:
			if x.Name == name || len(x.Bindings) > 1 {
				return false
			}
		case *AssignStmt:
			if x.Name == name || len(x.Targets) > 1 {
				return false
			}
		case *IndexAssignStmt:
		case *IfStmt:
			if !rowBody(x.Then, name) || !rowBody(x.Else, name) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func (k *kernelAccesses) rowColumn(loop *ForStmt, col Expr, width, rows, rem string) bool {
	if loop == nil {
		return false
	}
	// Reflecting a column about the row midpoint preserves its range.
	if mirror := rowOp(col, "-"); mirror != nil {
		end := rowOp(mirror.Left, "-")
		if end == nil || rowName(end.Left) != width || !rowInt(end.Right, "1") {
			return false
		}
		col = mirror.Right
	}
	id, ok := col.(*IdentExpr)
	init, decl := loop.Init.(*LetStmt)
	step, post := loop.Post.(*AssignStmt)
	if !ok || !decl || !post || id.Local == nil || id.Local != init.Local || init.Type != ast.IntType ||
		step.Name != id.Name || len(step.Targets) > 1 {
		return false
	}
	// Each use has the same induction variable, checked by local
	// identity above. Inspect the loop body only once across buffers.
	if !k.checkedRows[loop] {
		if !rowBody(loop.Body, id.Name) {
			return false
		}
		if k.checkedRows == nil {
			k.checkedRows = make(map[*ForStmt]bool)
		}
		k.checkedRows[loop] = true
	}
	test, ok := loop.Condition.(*BinaryExpr)
	if !ok || rowName(test.Left) != id.Name {
		return false
	}
	unit := func(op string) bool {
		update := rowOp(step.Value, op)
		return step.Operator == op && rowInt(step.Value, "1") || step.Operator == "" && update != nil && rowName(update.Left) == id.Name && rowInt(update.Right, "1")
	}
	if end := rowOp(init.Value, "-"); end != nil {
		return rowName(end.Left) == width && rowInt(end.Right, "1") && test.Operator == ">=" && rowInt(test.Right, "0") && unit("-")
	}
	if (!rowInt(init.Value, "0") && !rowInt(init.Value, "1")) || !unit("+") {
		return false
	}
	if test.Operator == "<" {
		return rowName(test.Right) == width
	}
	if test.Operator != "<=" || rem == "" {
		return false
	}
	if rows == width && rowName(test.Right) == rem {
		return true
	}
	// In the cached variant the last column is t+(width-rows) < width.
	end := rowOp(test.Right, "+")
	if end == nil || rowName(end.Left) != rem {
		return false
	}
	gap := rowOp(end.Right, "-")
	return gap != nil && rowName(gap.Left) == width && rowName(gap.Right) == rows
}

func (k *kernelAccesses) disjointRows(fn *Func, name string) (KernelAccessProof, bool) {
	var proof KernelAccessProof
	if fn.Injected != 1 || fn.Cooperative || k.changed[name] || k.changed[fn.Params[0].Name] {
		return proof, false
	}
	hasLoop := false
	for _, cell := range k.indices[name] {
		base := cell.Index
		add := rowOp(base, "+")
		if add != nil {
			base = add.Left
		}
		width, rows, rem := k.rowBase(fn, base)
		if width == "" || proof.RowWidth != "" && (width != proof.RowWidth || rows != proof.RowDivisor) {
			return proof, false
		}
		if add != nil {
			if !k.rowColumn(k.loops[cell], add.Right, width, rows, rem) {
				return proof, false
			}
			hasLoop = true
		}
		proof = KernelAccessProof{Buffer: name, RowWidth: width, RowDivisor: rows, RowStride: paramUniform(width)}
	}
	return proof, hasLoop
}
