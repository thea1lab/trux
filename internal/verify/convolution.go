package verify

import (
	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
	"math"
)

func tensorOp(f *ir.Func) string {
	if f != nil {
		for _, cl := range f.Contracts {
			if x, ok := cl.Condition.(*ir.CallExpr); ok && (x.Callee == "$denseLayer" || x.Callee == "$conv3Relu" || x.Callee == "$ramp") {
				return x.Callee
			}
		}
	}
	return ""
}

func (c *checker) tensorProof(f *ir.Func) {
	op := tensorOp(f)
	params := f.Params
	body := f.Body
	predicate := "$fitsConv3"
	mutable := 2
	if op == "$denseLayer" {
		predicate = "$fitsDense"
		mutable = 3
	}
	if op == "$ramp" {
		predicate = "$fitsRamp"
		mutable = 0
	}
	if f.Kernel {
		if f.Injected != 1 || len(f.Contracts) != 1 || op != "$conv3Relu" && op != "$denseLayer" {
			c.stop("expected 1D tensor kernel")
		}
		params = params[1:]
	} else {
		if f.Name == "main" || c.roles[f.Name] != 0 || f.ReturnType != ast.IntType || len(f.Contracts) != 3 || len(body) < 2 {
			c.stop("missing tensor obligations")
		}
		post := f.Contracts[2]
		ret, ok := body[len(body)-1].(*ir.ReturnStmt)
		if f.Contracts[0].Kind != "requires" || post.Kind != "ensures" || !binary(variable("result"), "==", integer("0"))(post.Condition) || !ok || !integer("0")(ret.Value) {
			c.stop("expected a zero status contract and return")
		}
		body = body[:len(body)-1]
	}
	names := []string{}
	for i, p := range params {
		if !f.Kernel {
			_, slice := p.Type.(*ast.SliceType)
			if p.Mutable != (i == mutable) || slice != (i <= mutable) {
				c.stop("incorrect host tensor signature")
			}
		}
		names = append(names, p.Name)
	}
	for i, cl := range f.Contracts {
		if !f.Kernel && i == 2 {
			break
		}
		spec, ok := cl.Condition.(*ir.CallExpr)
		if !ok || len(spec.Args) != len(params) {
			c.stop("invalid tensor contract")
		}
		if !f.Kernel && i == 0 {
			if spec.Callee != predicate {
				c.stop("expected tensor input constraints")
			}
		} else if cl.Kind != "ensures" || spec.Callee != op {
			c.stop("missing tensor postcondition")
		}
		for j, e := range spec.Args {
			if !named(e, names[j]) {
				c.stop("incorrect tensor contract parameter")
			}
		}
	}
	if op == "$ramp" {
		if !rampBody(body, names) {
			c.stop("invalid ramp update")
		}
		return
	}
	lane := ""
	if f.Kernel {
		lane = f.Params[0].Name
	}
	if op == "$denseLayer" {
		if !denseBody(body, lane, names) {
			c.stop("unproved dense layer indices or reduction")
		}
		return
	}
	if !convolution(body, lane, names) {
		c.stop("unproved convolution indices or reduction")
	}
}

func asLoop(stmt ir.Stmt, bound pattern) (string, []ir.Stmt) {
	t, ok := stmt.(*ir.ForStmt)
	if !ok || len(t.Contracts) != 0 {
		return "", nil
	}
	init, ok := t.Init.(*ir.LetStmt)
	step, post := t.Post.(*ir.AssignStmt)
	if !ok || len(init.Bindings) > 1 || !integer("0")(init.Value) || !post || step.Name != init.Name || len(step.Targets) > 1 || !unitStep(step, "+") || !binary(variable(init.Name), "<", bound)(t.Condition) {
		return "", nil
	}
	return init.Name, t.Body
}
func localName(stmt ir.Stmt, rhs pattern) string {
	x, ok := stmt.(*ir.LetStmt)
	if !ok || len(x.Bindings) > 1 || !rhs(x.Value) {
		return ""
	}
	return x.Name
}
func rampBody(body []ir.Stmt, n []string) bool {
	if len(body) != 2 {
		return false
	}
	step := variable(n[1])
	cursor := localName(body[0], step)
	index, loop := asLoop(body[1], func(e ir.Expr) bool { x, ok := e.(*ir.LenExpr); return ok && named(x.Value, n[0]) })
	if len(loop) != 3 || !fresh(append(n, cursor, index)...) {
		return false
	}
	store, ok := loop[0].(*ir.IndexAssignStmt)
	reset, branch := loop[2].(*ir.IfStmt)
	return ok && store.Operator == "" && at(n[0], variable(index))(store.Target) && named(store.Value, cursor) && assignment(loop[1], cursor, binary(variable(cursor), "+", step)) && branch && len(reset.Else) == 0 && len(reset.Then) == 1 && binary(variable(cursor), ">", variable(n[2]))(reset.Condition) && assignment(reset.Then[0], cursor, step)
}

func floatZero(e ir.Expr) bool { x, ok := e.(*ir.FloatLiteral); return ok && x.Value == "0.0" }

// Normalize the two ways of enumerating CHW coordinates. Division and
// remainder on a launch covering all outputs give the same (oc,y,x) as
// three nested loops. Each lane has a private, ordered reduction.
func convolution(body []ir.Stmt, lane string, n []string) bool {
	if len(n) != 7 {
		return false
	}
	input, weight, output, w, h, channels, count := n[0], n[1], n[2], n[3], n[4], n[5], n[6]
	var oc, y, x string
	var dst pattern
	names := append([]string{}, n...)
	if lane != "" {
		if len(body) != 9 {
			return false
		}
		spatial := localName(body[0], binary(variable(w), "*", variable(h)))
		oc = localName(body[1], binary(variable(lane), "/", variable(spatial)))
		rem := localName(body[2], binary(variable(lane), "-", binary(variable(oc), "*", variable(spatial))))
		y = localName(body[3], binary(variable(rem), "/", variable(w)))
		x = localName(body[4], binary(variable(rem), "-", binary(variable(y), "*", variable(w))))
		names = append(names, lane, spatial, rem)
		body = body[5:]
		dst = variable(lane)
	} else {
		if len(body) != 1 {
			return false
		}
		oc, body = asLoop(body[0], variable(count))
		if len(body) != 1 {
			return false
		}
		y, body = asLoop(body[0], variable(h))
		if len(body) != 1 {
			return false
		}
		x, body = asLoop(body[0], variable(w))
		dst = offset(offset(variable(oc), h, variable(y)), w, variable(x))
	}
	if len(body) != 4 {
		return false
	}
	sum := localName(body[0], floatZero)
	ic, inner := asLoop(body[1], variable(channels))
	if len(inner) != 1 {
		return false
	}
	ky, inner := asLoop(inner[0], integer("3"))
	if len(inner) != 1 {
		return false
	}
	kx, inner := asLoop(inner[0], integer("3"))
	if len(inner) != 3 {
		return false
	}
	tap := func(pos, k string) pattern { return binary(binary(variable(pos), "+", variable(k)), "-", integer("1")) }
	iy, ix := localName(inner[0], tap(y, ky)), localName(inner[1], tap(x, kx))
	guard, ok := inner[2].(*ir.IfStmt)
	if !ok || len(guard.Then) != 3 || len(guard.Else) != 0 {
		return false
	}
	valid := binary(binary(variable(iy), ">=", integer("0")), "&&", binary(variable(iy), "<", variable(h)))
	valid = binary(valid, "&&", binary(variable(ix), ">=", integer("0")))
	valid = binary(valid, "&&", binary(variable(ix), "<", variable(w)))
	if !valid(guard.Condition) {
		return false
	}
	src := localName(guard.Then[0], offset(offset(variable(ic), h, variable(iy)), w, variable(ix)))
	pack := func(base pattern, k string) pattern { return binary(binary(base, "*", integer("3")), "+", variable(k)) }
	coeff := localName(guard.Then[1], pack(pack(offset(variable(oc), channels, variable(ic)), ky), kx))
	if !fresh(append(names, oc, x, y, sum, ic, ky, kx, iy, ix, src, coeff)...) {
		return false
	}
	product := binary(at(input, variable(src)), "*", at(weight, variable(coeff)))
	if !assignment(guard.Then[2], sum, binary(variable(sum), "+", product)) {
		return false
	}
	relu, ok := body[2].(*ir.IfStmt)
	store, writes := body[3].(*ir.IndexAssignStmt)
	return ok && len(relu.Else) == 0 && len(relu.Then) == 1 && binary(variable(sum), "<", floatZero)(relu.Condition) && assignment(relu.Then[0], sum, floatZero) && writes && store.Operator == "" && at(output, dst)(store.Target) && named(store.Value, sum)
}

// For n <= 2^30 the product of n binary64 rounding factors is below 2.
// A floor of 1 covers the absolute error on subnormals. Bound all partial
// sums, including a sum with omitted taps along an image boundary.
func floatSum(c *checker, term value, n int64) value {
	magnitude := max(1.0, math.Abs(unrank(term.lo)), math.Abs(unrank(term.hi)))
	if n < 1 || n > 1<<30 || magnitude > 1e200 {
		c.stop("unproved binary64 reduction bound")
	}
	hi := rank(4 * float64(n) * magnitude)
	return value{lo: -hi, hi: hi}
}

func (c *checker) convolve(s scope, args []ir.Expr, device bool, lanes int64) {
	a, b, out := c.gridSlot(s, args[0], device), c.gridSlot(s, args[1], device), c.gridSlot(s, args[2], device)
	w, h, inCh, outCh := c.dimension(s, args[3]), c.dimension(s, args[4]), c.dimension(s, args[5]), c.dimension(s, args[6])
	input, weight := s[a].v.grid, s[b].v.grid
	if input.prefix != 0 || weight.prefix != 0 || out == a || out == b || input.op == "uninitialized" || weight.op == "uninitialized" || w*h > 1<<30 || inCh*outCh > 1<<30 || input.length() != w*h*inCh || weight.length() != 9*inCh*outCh || s[out].v.grid.length() != w*h*outCh || device && lanes != w*h*outCh {
		c.stop("incompatible convolution buffers or dimensions")
	}
	for _, src := range []*grid{input, weight} {
		if src.elem.lo < rank(-1e60) || src.elem.hi > rank(1e60) {
			c.stop("unbounded convolution input")
		}
	}
	elem := floatSum(c, c.floatOp("*", input.elem, weight.elem), 9*inCh)
	elem.lo = 0
	c.setGrid(s, out, grid{op: "conv3Relu", w: w * outCh, h: h, channels: outCh, a: input, b: weight, elem: elem})
}

func (c *checker) tensorCall(s scope, x *ir.CallExpr) value {
	f := c.functions[x.Callee]
	if f.Kernel || c.check(f.Name).Status != "proven" {
		c.stop("unproven tensor helper")
	}
	if tensorOp(f) == "$denseLayer" {
		c.dense(s, x.Args, false, 0)
		return point(0)
	}
	if tensorOp(f) == "$conv3Relu" {
		c.convolve(s, x.Args, false, 0)
		return point(0)
	}
	out := c.gridSlot(s, x.Args[0], false)
	step, limit := c.eval(s, x.Args[1]), c.eval(s, x.Args[2])
	if step.lo <= 0 || step.hi > limit.lo || limit.hi > rank(1) {
		c.stop("expected 0 < step <= limit <= 1")
	}
	// Every iteration stores a value in [step,limit]. The tentative sum
	// is at most two and an overshoot resets the next cursor to step.
	s[out].v.grid = &grid{op: "ramp", w: s[out].v.grid.length(), h: 1, elem: value{lo: step.lo, hi: limit.hi}}
	return point(0)
}
