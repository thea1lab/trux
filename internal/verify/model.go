package verify

import (
	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
	"github.com/claudioscheer/trux/internal/types"
)

// Layout assumptions are available only on the success path of a guard
// at the very start of main. Every failed validation returns status one
// before a tensor can be read or a worker can start.
func mountGuard(main *ir.Func) *ir.GPUNameExpr {
	if main == nil || len(main.Body) == 0 {
		return nil
	}
	guard, ok := main.Body[0].(*ir.IfStmt)
	if !ok || len(guard.Else) != 0 || len(guard.Then) != 1 {
		return nil
	}
	ret, ok := guard.Then[0].(*ir.ReturnStmt)
	neg, unary := guard.Condition.(*ir.UnaryExpr)
	if !ok || !integer("1")(ret.Value) || !unary || neg.Operator != "!" {
		return nil
	}
	mount, ok := neg.Operand.(*ir.GPUNameExpr)
	if !ok || mount.Kind != types.GPUCallTryMount {
		return nil
	}
	return mount
}

func (c *checker) tensor(x *ir.GPUNameExpr) ir.TensorSpec {
	guard := mountGuard(c.functions["main"])
	name, ok := x.Name.(*ir.StringLiteral)
	if guard == nil || !ok || c.fn.Name != "main" && c.roles[c.fn.Name] == 0 && !batchFunction(c.fn) {
		c.stop("expected guarded model access")
	}
	if c.layout >= len(guard.Layouts) {
		c.stop("missing model layout")
	}
	c.charge(len(guard.Layouts[c.layout]))
	for _, t := range guard.Layouts[c.layout] {
		if t.Name == name.Value {
			return t
		}
	}
	c.stop("tensor absent from checked layout")
	return ir.TensorSpec{}
}
func (c *checker) modelExpr(s scope, x *ir.GPUNameExpr) value {
	if x.Kind == types.GPUCallTryMount && x == mountGuard(c.fn) && c.fn.Name == "main" {
		c.outputPath(s, x.Name)
		return value{hi: 1}
	}
	t := c.tensor(x)
	if x.Kind != types.GPUCallDim {
		c.stop("unsupported tensor operation")
	}
	axis := c.eval(s, x.Axis)
	if axis.lo != axis.hi || axis.lo < 0 || axis.lo >= int64(len(t.Dims)) {
		c.stop("invalid model axis")
	}
	return point(t.Dims[axis.lo])
}

func tensorRange(t ir.TensorSpec) value {
	if t.Kind == "int" || t.Kind == "counts" {
		return value{lo: -1 << 63, hi: 1<<63 - 1}
	}
	lo, hi := t.FloatBounds()
	return value{lo: rank(lo), hi: rank(hi)}
}

func (c *checker) hostTensor(x *ir.GPUNameExpr) value {
	t := c.tensor(x)
	if (t.Kind == "int" || t.Kind == "counts") != (x.Kind == types.GPUCallHostInts) {
		c.stop("tensor element type mismatch")
	}
	if t.Count > int64(c.limit-c.Work) {
		c.stop("tensor expansion exceeds budget")
	}
	c.charge(int(t.Count))
	cells := map[int]value{}
	for i := range int(t.Count) {
		cells[i] = tensorRange(t)
		if len(t.Values) > 0 {
			cells[i] = point(t.Values[i])
		}
	}
	return value{mem: &view{&storage{cells: cells, borrowed: true}, 0, int(t.Count)}}
}

func (c *checker) rbfKernel(f *ir.Func) {
	if len(f.Contracts) != 1 || f.Contracts[0].Kind != "ensures" || f.Injected != 1 || len(f.Params) != 6 || len(f.Body) != 3 {
		c.stop("expected RBF kernel contract")
	}
	spec, ok := f.Contracts[0].Condition.(*ir.CallExpr)
	if !ok || spec.Callee != "$rbf" || len(spec.Args) != 5 {
		c.stop("expected rbf contract")
	}
	var names []string
	for i, p := range f.Params {
		if i > 0 && !named(spec.Args[i-1], p.Name) {
			c.stop("RBF argument order mismatch")
		}
		names = append(names, p.Name)
	}
	dist := localName(f.Body[0], floatZero)
	i, loop := asLoop(f.Body[1], variable(names[5]))
	if len(loop) != 2 {
		c.stop("expected a squared distance reduction")
	}
	left := at(names[1], offset(variable(names[0]), names[5], variable(i)))
	d := localName(loop[0], binary(left, "-", at(names[2], variable(i))))
	if !fresh(append(names, dist, i, d)...) || !assignment(loop[1], dist, binary(variable(dist), "+", binary(variable(d), "*", variable(d)))) {
		c.stop("unproved RBF distance")
	}
	store, ok := f.Body[2].(*ir.IndexAssignStmt)
	if !ok || store.Operator != "" || !at(names[3], variable(names[0]))(store.Target) {
		c.stop("invalid RBF lane")
	}
	exp, ok := store.Value.(*ir.GPUExpExpr)
	if !ok || !binary(floatZero, "-", binary(variable(names[4]), "*", variable(dist)))(exp.Arg) {
		c.stop("invalid RBF exponent")
	}
}

func gpuArg(c *checker, e ir.Expr, kind types.GPUCallKind) *ir.GPUNameExpr {
	arg, ok := e.(*ir.GPUNameExpr)
	if !ok || arg.Kind != kind {
		c.stop("expected gpu." + string(kind))
	}
	return arg
}
func sameWorkspace(a, b *ir.GPUNameExpr) bool {
	x, ok := a.Name.(*ir.StringLiteral)
	y, other := b.Name.(*ir.StringLiteral)
	return ok && other && x.Value == y.Value
}

// Squared differences of bounded features are nonnegative, at most
// 4e12 each. With at most 2^30 components, and gamma in [0,1e6], the
// exponent is finite and nonpositive. Every score lies in [0,1].
func (c *checker) scoreDispatch(s scope, tail []ir.Stmt) {
	if len(tail) != 4 || c.roles[c.fn.Name] != route || mountGuard(c.functions["main"]) == nil {
		c.stop("expected guarded inference route")
	}
	upload := tail[0].(*ir.GPUCopyStmt)
	launch, ok := tail[1].(*ir.GPULaunchStmt)
	finish, done := tail[2].(*ir.GPUFinishStmt)
	_, returns := tail[3].(*ir.ReturnStmt)
	if upload.Kind != types.GPUCallCopyToDevice || !ok || launch.Axes != 1 || len(launch.Args) != 5 || !done || !returns {
		c.stop("expected complete RBF dispatch")
	}
	f := c.functions[launch.KernelName]
	if f == nil || !f.Kernel || c.check(f.Name).Status != "proven" {
		c.stop("unproven RBF kernel")
	}
	c.rbfKernel(f)
	support := c.tensor(gpuArg(c, launch.Args[0], types.GPUCallFloats))
	input := gpuArg(c, launch.Args[1], types.GPUCallBorrowFloat)
	output := gpuArg(c, launch.Args[2], types.GPUCallBorrowFloat)
	gamma := c.tensor(gpuArg(c, launch.Args[3], types.GPUCallScalar))
	rows, features := c.dimension(s, launch.Dims[0]), c.dimension(s, launch.Args[4])
	if gamma.Kind != "nonnegative" || gamma.Count != 1 || support.Kind != "float" || len(support.Dims) != 2 || rows != support.Dims[0] || features != support.Dims[1] {
		c.stop("unproved RBF shape or scale")
	}
	if !sameWorkspace(input, gpuArg(c, upload.Second, types.GPUCallBorrowFloat)) || sameWorkspace(input, output) || int64(c.workspace(input.Name)) != features || int64(c.workspace(output.Name)) != rows {
		c.stop("inconsistent RBF workspace")
	}
	m := c.collection(s, upload.First)
	if int64(m.end-m.start) != features {
		c.stop("wrong feature count")
	}
	c.charge(int(features))
	for i := m.start; i < m.end; i++ {
		if v := m.cells[i]; v.lo < rank(-1e6) || v.hi > rank(1e6) {
			c.stop("unbounded RBF input")
		}
	}
	next := c.functions[finish.HandlerName]
	if next == nil || len(next.Body) == 0 || c.roles[next.Name] != continuation || c.check(next.Name).Status != "proven" {
		c.stop("unproven score continuation")
	}
	read, ok := next.Body[0].(*ir.LetStmt)
	if !ok || !sameWorkspace(output, gpuArg(c, read.Value, types.GPUCallReady)) {
		c.stop("read scores from the completed workspace")
	}
	c.request(s, finish.Request)
	s[1].v = truth(true)
}

// Bound a reduction over a known segment by checking the summand at
// an arbitrary valid index. The index and accumulator cannot be rebound.
func (c *checker) floatSegment(s scope, t *ir.ForStmt) bool {
	if len(t.Body) != 2 || len(t.Contracts) != 0 {
		return false
	}
	cond, ok := t.Condition.(*ir.BinaryExpr)
	if !ok {
		return false
	}
	if !simpleIndex(cond.Right) {
		return false
	}
	i, body := asLoop(t, func(e ir.Expr) bool { return e == cond.Right })
	if len(body) != 2 || s.find(i) >= 0 {
		return false
	}
	addr, ok := body[0].(*ir.LetStmt)
	add, updates := body[1].(*ir.AssignStmt)
	if !ok || !updates || addr.Value.Type() != ast.IntType || len(addr.Bindings) > 1 || s.find(addr.Name) >= 0 || len(add.Targets) > 1 || add.Operator != "" || !fresh(i, addr.Name, add.Name) {
		return false
	}
	slot := s.find(add.Name)
	rhs, ok := add.Value.(*ir.BinaryExpr)
	if slot < len(c.fn.Params) || !ok || rhs.Type() != ast.FloatType || rhs.Operator != "+" || !named(rhs.Left, add.Name) {
		return false
	}
	mul, ok := rhs.Right.(*ir.BinaryExpr)
	if !ok || mul.Operator != "*" {
		return false
	}
	for _, e := range []ir.Expr{mul.Left, mul.Right} {
		read, ok := e.(*ir.IndexExpr)
		if !ok || !plainID(read.Collection) || !named(read.Index, addr.Name) && !isOffset(read.Index, addr.Name, binary(plainID, "*", plainID)) {
			return false
		}
	}
	n := c.eval(s, cond.Right)
	if n.lo != n.hi || n.lo < 0 || n.hi >= 1<<30 {
		return false
	}
	if n.hi == 0 {
		return true
	}
	inner := append(s[:len(s):len(s)], binding{i, value{hi: n.hi - 1}})
	// An integer offset cannot depend on the float accumulator in this fragment.
	if !isOffset(addr.Value, i, simpleIndex) {
		return false
	}
	inner = append(inner, c.local(inner, addr))
	v := c.eval(inner, mul)
	s[slot].v = floatSum(c, join(s[slot].v, v), n.hi+1)
	return true
}
func plainID(e ir.Expr) bool { _, ok := e.(*ir.IdentExpr); return ok }
func simpleIndex(e ir.Expr) bool {
	x, ok := e.(*ir.IndexExpr)
	return ok && plainID(x.Collection) && plainID(x.Index)
}
func isOffset(e ir.Expr, idx string, base pattern) bool {
	b, ok := e.(*ir.BinaryExpr)
	return ok && b.Operator == "+" && base(b.Left) && named(b.Right, idx)
}
