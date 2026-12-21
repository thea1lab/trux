package verify

import (
	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
	"github.com/claudioscheer/trux/internal/types"
	"regexp"
)

var validWorkspace = regexp.MustCompile(`^[A-Za-z_][A-Za-z_0-9]{0,62}$`)

func indexFill(f *ir.Func) bool {
	if f == nil || !f.Kernel || f.Injected != 1 || (len(f.Params) != 2 && len(f.Params) != 3) {
		return false
	}
	buf, ok := f.Params[1].Type.(*ast.GPUBufferType)
	return ok && buf.Elem == ast.IntType && (len(f.Params) == 2 || f.Params[2].Type == ast.IntType)
}

// An index fill writes the lane number once, with no reads. The host
// establishes that the optional offset is zero and the launch covers dst.
func (c *checker) indexKernel(f *ir.Func) {
	if !f.Independent || len(f.Contracts) != 1 || f.Contracts[0].Kind != "ensures" || len(f.Body) != 1 {
		c.stop("expected one independent index write and its postcondition")
	}
	lane := variable(f.Params[0].Name)
	index := lane
	if len(f.Params) == 3 {
		index = binary(lane, "+", variable(f.Params[2].Name))
	}
	cell := at(f.Params[1].Name, index)
	write, ok := f.Body[0].(*ir.IndexAssignStmt)
	if !ok || write.Operator != "" || !cell(write.Target) || !lane(write.Value) ||
		!binary(cell, "==", lane)(f.Contracts[0].Condition) {
		c.stop("expected the kernel and postcondition to write the lane index")
	}
}

// A pointwise kernel is quantified over the active lanes of a launch.
// The host must prove exact coverage, initialization and finite arithmetic.
// Requiring both the load and store at the injected coordinate proves
// that no two active threads access the same element.
func reluKernel(f *ir.Func) bool { return kernelContract(f, "$relu") }

// Each lane only replaces its own negative input with zero. The launch
// proof separately requires complete coverage of initialized storage.
func (c *checker) checkRelu(f *ir.Func) {
	if !f.Independent || f.Injected != 1 || len(f.Params) != 2 || len(f.Body) != 1 {
		c.stop("expected one independent ReLU kernel branch")
	}
	buf := f.Params[1]
	gpu, ok := buf.Type.(*ast.GPUBufferType)
	spec := f.Contracts[0].Condition.(*ir.CallExpr)
	if !ok || gpu.Elem != ast.FloatType || len(spec.Args) != 1 || !named(spec.Args[0], buf.Name) {
		c.stop("expected ReLU on the float buffer")
	}
	cell := at(buf.Name, variable(f.Params[0].Name))
	zero := func(e ir.Expr) bool {
		x, ok := e.(*ir.FloatLiteral)
		return ok && c.floatLiteral(x.Value).same(point(0))
	}
	branch, ok := f.Body[0].(*ir.IfStmt)
	if !ok || !binary(cell, "<", zero)(branch.Condition) || len(branch.Then) != 1 || len(branch.Else) != 0 {
		c.stop("expected a negative lane test")
	}
	write, ok := branch.Then[0].(*ir.IndexAssignStmt)
	if !ok || write.Operator != "" || !cell(write.Target) || !zero(write.Value) {
		c.stop("expected a zero store to the same lane")
	}
}

func (c *checker) scaleKernel(f *ir.Func) value {
	if len(f.Contracts) != 1 || f.Contracts[0].Kind != "ensures" || len(f.Params) != 2 || f.Injected != 1 || !f.Independent || len(f.Body) != 1 {
		c.stop("expected an independent pointwise kernel with a scales contract")
	}
	buf := f.Params[1]
	gpu, ok := buf.Type.(*ast.GPUBufferType)
	if !ok || gpu.Elem != ast.FloatType {
		c.stop("expected float device storage")
	}
	spec, ok := f.Contracts[0].Condition.(*ir.CallExpr)
	if !ok || spec.Callee != "$scales" || !named(spec.Args[0], buf.Name) {
		c.stop("expected a scales postcondition")
	}
	step, ok := f.Body[0].(*ir.IndexAssignStmt)
	sameLane := func(x *ir.IndexExpr) bool { return named(x.Collection, buf.Name) && named(x.Index, f.Params[0].Name) }
	if !ok || step.Operator != "" || !sameLane(step.Target) {
		c.stop("unproved lane write")
	}
	// A proven, unconditional scalar helper may implement the same lane
	// multiplication. Match the body as well as checking its own contract.
	value := step.Value
	var input ir.Expr
	readName := ""
	if call, isCall := value.(*ir.CallExpr); isCall {
		helper := c.functions[call.Callee]
		if helper == nil || !helper.Device || len(helper.Params) != 1 || len(call.Args) != 1 ||
			len(helper.Body) != 1 || len(helper.Contracts) != 1 || helper.Contracts[0].Kind != "ensures" ||
			c.check(helper.Name).Status != "proven" {
			c.stop("expected a proven unconditional scale helper")
		}
		ret, returns := helper.Body[0].(*ir.ReturnStmt)
		if !returns {
			c.stop("expected a scale helper return")
		}
		input = call.Args[0]
		readName = helper.Params[0].Name
		value = ret.Value
	}
	product, ok := value.(*ir.BinaryExpr)
	if !ok || product.Operator != "*" {
		c.stop("expected pointwise multiplication")
	}
	operand := product.Left
	if input != nil {
		if !named(operand, readName) {
			c.stop("scale helper must multiply its input")
		}
		operand = input
	}
	read, ok := operand.(*ir.IndexExpr)
	factor, literal := product.Right.(*ir.FloatLiteral)
	if !ok || !sameLane(read) || !literal {
		c.stop("unproved lane read or factor")
	}
	n := c.floatLiteral(factor.Value)
	if !n.same(c.eval(nil, spec.Args[1])) {
		c.stop("kernel factor differs from contract")
	}
	return n
}

func named(e ir.Expr, name string) bool {
	id, ok := e.(*ir.IdentExpr)
	return ok && id.Name == name
}

func (c *checker) workspace(e ir.Expr) int { return c.workspaceSize(e, false) }
func (c *checker) workspaceSize(e ir.Expr, ints bool) int {
	name, ok := e.(*ir.StringLiteral)
	if !ok || name.Value == "" {
		c.stop("expected a named workspace")
	}
	body := c.functions["main"].Body
	if len(body) == 0 {
		c.stop("missing workspace")
	}
	var ws *ir.GPUWorkspaceStmt
	start := 0
	if mountGuard(c.functions["main"]) != nil {
		start = 1
	}
	for i := start; i < len(body); i++ {
		item, ok := body[i].(*ir.GPUWorkspaceStmt)
		if !ok {
			break
		}
		if i-start >= 16 || item.Kind != types.GPUCallWorkspaceFloat && item.Kind != types.GPUCallWorkspaceInt {
			c.stop("unsupported workspace declaration")
		}
		declared, ok := item.Name.(*ir.StringLiteral)
		if !ok || !validWorkspace.MatchString(declared.Value) {
			c.stop("invalid workspace name")
		}
		if declared.Value == name.Value {
			if ws != nil {
				c.stop("duplicate workspace")
			}
			ws = item
		}
	}
	if ws == nil || ints != (ws.Kind == types.GPUCallWorkspaceInt) {
		c.stop("undeclared workspace")
	}
	n := c.eval(nil, ws.Count)
	if n.lo != n.hi || n.lo < 1 || n.hi > 1<<20 {
		c.stop("invalid workspace length")
	}
	return int(n.lo)
}

// A borrowed workspace follows a linear protocol. Verify the entire
// transfer, launch and handoff together so a continuation cannot read
// before completion, or a route respond while its request is parked.
func (c *checker) dispatch(s scope, tail []ir.Stmt, borrow *ir.GPUNameExpr) {
	if mountGuard(c.functions["main"]) != nil || c.roles[c.fn.Name] != route || len(tail) != 5 || borrow.Kind != types.GPUCallBorrowFloat {
		c.stop("invalid GPU dispatch")
	}
	name := tail[0].(*ir.LetStmt).Name
	if name == "_" || s.find(name) >= 0 {
		c.stop("expected fresh workspace binding")
	}
	copyIn, ok := tail[1].(*ir.GPUCopyStmt)
	if !ok || copyIn.Kind != types.GPUCallCopyToDevice || !named(copyIn.Second, name) {
		c.stop("initialize workspace before launch")
	}
	n := c.workspace(borrow.Name)
	src, ok := copyIn.First.(*ir.IdentExpr)
	if !ok || src.Name == name {
		c.stop("expected a local host input")
	}
	m := c.collection(s, src)
	if m.end-m.start != n {
		c.stop("transfer length mismatch")
	}
	launch, ok := tail[2].(*ir.GPULaunchStmt)
	if !ok || launch.Axes != 1 || len(launch.Args) != 1 || !named(launch.Args[0], name) || !c.eval(s, launch.Dims[0]).same(point(int64(n))) {
		c.stop("launch must cover the workspace")
	}
	f := c.functions[launch.KernelName]
	if f == nil || !f.Kernel || c.check(f.Name).Status != "proven" {
		c.stop("unproven kernel")
	}
	factor := c.scaleKernel(f)
	c.charge(n)
	for j := m.start; j < m.end; j++ {
		c.floatOp("*", m.cells[j], factor)
	}
	finish, ok := tail[3].(*ir.GPUFinishStmt)
	if !ok || c.roles[finish.HandlerName] != continuation || c.check(finish.HandlerName).Status != "proven" {
		c.stop("unproven GPU continuation")
	}
	c.request(s, finish.Request)
	if _, ok := tail[4].(*ir.ReturnStmt); !ok {
		c.stop("return immediately after GPU handoff")
	}
	s[1].v = truth(true)
}

func (c *checker) ready(s scope, x *ir.GPUNameExpr) value {
	if x.Kind != types.GPUCallReady || c.roles[c.fn.Name] != continuation || s[1].v.hi != 0 {
		c.stop("ready requires a GPU continuation")
	}
	n := c.workspace(x.Name)
	c.charge(n)
	cells := map[int]value{}
	for i := range n {
		cells[i] = c.domain(ast.FloatType, 0)
		if mountGuard(c.functions["main"]) != nil {
			first, ok := c.fn.Body[0].(*ir.LetStmt)
			if !ok || first.Value != x {
				c.stop("expected a single score workspace read")
			}
			cells[i] = value{hi: rank(1)}
		}
	}
	return value{mem: &view{&storage{cells: cells, borrowed: true}, 0, n}}
}
