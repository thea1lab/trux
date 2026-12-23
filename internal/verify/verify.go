// Package verify checks total correctness for a subset of typed host IR.
package verify

import (
	"fmt"
	"github.com/claudioscheer/trux/internal/types"
	"math"
	"slices"
	"strconv"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
	"github.com/claudioscheer/trux/internal/token"
)

const DefaultLimit = 100000

type Result struct {
	Name       string
	Pos        token.Position
	Status     string
	Reason     string `json:",omitempty"`
	Work       int
	Functional bool
}

type Report struct {
	Roots              []string
	Results            []*Result
	Checked, Unchecked int
}

func (r Report) Passed() bool {
	if len(r.Roots) == 0 || len(r.Results) != len(r.Roots) || r.Unchecked != 0 {
		return false
	}
	for _, f := range r.Results {
		if f.Status != "proven" || !f.Functional {
			return false
		}
	}
	return true
}

type program struct {
	group     map[string]int
	layout    int
	attention bool
	batches   map[string]map[int]value
	roles     map[string]callback
	input     *ir.Program
	functions map[string]*ir.Func
	results   map[string]*Result
	limit     int
	report    Report
}

// Check requires a postcondition on every loaded declaration, including
// unused helpers and dependencies. No caller can select a weaker policy.
func Check(input *ir.Program, limit int) Report {
	report := checkLayout(input, limit, 0)
	for _, f := range input.Functions {
		if f.Name != "main" {
			continue
		}
		if guard := mountGuard(f); guard != nil {
			// Recheck the entire call graph, including registered callbacks, with
			// fresh summaries. No proof can mix facts from different layouts.
			for i := 1; i < len(guard.Layouts) && report.Passed(); i++ {
				next := checkLayout(input, limit, i)
				if !next.Passed() {
					return next
				}
				byName := map[string]int{}
				for _, r := range next.Results {
					byName[r.Name] = r.Work
				}
				for j, r := range report.Results {
					report.Results[j].Work += byName[r.Name]
					if report.Results[j].Work > limit {
						report.Results[j].Status = "unknown"
						report.Results[j].Reason = "work limit exceeded across model layouts"
					}
				}
			}
		}
	}
	return report
}
func checkLayout(input *ir.Program, limit, layout int) Report {
	funcs := slices.Concat(input.Functions, input.Devices, input.Kernels)
	p := program{layout: layout, input: input, functions: make(map[string]*ir.Func, len(funcs)), results: make(map[string]*Result), limit: limit}
	for _, f := range funcs {
		p.functions[f.Name] = f
		if f.Kernel && attentionOp(f) != "" {
			p.attention = true
		}
		p.report.Roots = append(p.report.Roots, f.Name)
	}
	p.group = recursionGroups(input.Callers, p.functions)
	p.roles = callbacks(p.functions["main"])
	for _, fn := range input.Functions {
		if p.roles[fn.Name] != route {
			continue
		}
		for _, stmt := range fn.Body {
			if x, ok := stmt.(*ir.GPUFinishStmt); ok {
				p.roles[x.HandlerName] |= continuation
			}
		}
	}
	for _, name := range p.report.Roots {
		p.check(name)
	}
	p.report.Checked = len(p.report.Results)
	p.report.Unchecked = len(funcs) - p.report.Checked
	return p.report
}

func (p *program) check(name string) *Result {
	if r := p.results[name]; r != nil {
		return r
	}
	f := p.functions[name]
	r := &Result{Name: name, Pos: f.Pos, Status: "checking"}
	p.results[name] = r
	p.report.Results = append(p.report.Results, r)
	c := checker{program: p, fn: f, Result: r}
	c.run()
	return r
}

// Intern deterministic arithmetic on known operands. Negative identities
// distinguish expressions from parameters without relying on a hash alone.
type operation struct {
	op          string
	left, right value
}

type checker struct {
	blockDepth int
	graphDepth int
	stream     string
	events     map[string]gpuEvent
	indices    map[string]string
	split      bool
	grids      map[grid]*grid
	before     scope
	after      scope
	identities map[operation]int
	fieldID    int
	depth      int
	inlined    bool
	proved     map[int64]int64
	returns    []value
	defers     []deferredEntry
	deferVals  []value
	*program
	fn *ir.Func
	*Result
}

type stopped struct{}

func (c *checker) stop(reason string) {
	c.Status = "unknown"
	c.Reason = reason
	panic(stopped{})
}

func (c *checker) charge(n int) {
	c.Work += n
	if c.Work > c.limit {
		c.stop("work limit exceeded")
	}
}

func (c *checker) run() {
	defer func() {
		if v := recover(); v != nil && v != (stopped{}) {
			panic(v)
		}
	}()
	if op := attentionOp(c.fn); op != "" {
		c.attentionProof(op)
		c.Functional = true
		c.Status = "proven"
		return
	}
	if tensorOp(c.fn) != "" {
		c.tensorProof(c.fn)
		c.Functional = true
		c.Status = "proven"
		return
	}
	if c.fn.Kernel {
		if kernelContract(c.fn, "$gather") {
			c.gatherKernel(c.fn)
		} else if atomicOp(c.fn) != "" {
			c.atomicKernel(c.fn)
		} else if c.fn.Injected == 1 && len(c.fn.Params) == 6 {
			c.rbfKernel(c.fn)
		} else if c.fn.Injected == 1 && len(c.fn.Params) == 7 {
			c.rotationKernel(c.fn)
		} else if c.fn.Injected == 2 {
			c.gridKernel(c.fn)
		} else if pointwiseKernel(c.fn) {
			c.laneTransform(c.fn)
		} else if reluKernel(c.fn) {
			c.checkRelu(c.fn)
		} else if indexFill(c.fn) {
			c.indexKernel(c.fn)
		} else {
			c.scaleKernel(c.fn)
		}
		c.Functional = true
		c.Status = "proven"
		return
	}
	for _, cl := range c.fn.Contracts {
		c.charge(1)
		switch cl.Kind {
		case "ensures":
			c.Functional = true
			if call, ok := cl.Condition.(*ir.CallExpr); ok && call.Callee == "$serving" {
				c.checkService(call.Args[0])
				c.Status = "proven"
				return
			}
		case "requires":
			if c.roles[c.Name] != 0 {
				c.stop("HTTP callback must accept every request")
			}
			if c.Name == "main" {
				c.stop("main must be unconditional")
			}
		default:
			c.stop("unknown contract clause")
		}
	}
	if !c.Functional {
		c.stop("missing ensures clause")
	}
	if batchFunction(c.fn) {
		c.proveBatch()
		c.Status = "proven"
		c.Pos = c.fn.Pos
		return
	}
	if c.tableInputs() || c.fixedInputs() || c.referenceInputs() || c.sequenceInputs() {
		c.Status = "proven"
		c.Pos = c.fn.Pos
		return
	}
	env := make(scope, 0, len(c.fn.Params)+1)
	for i, p := range c.fn.Params {
		c.charge(1)
		if p.Mutable {
			c.stop("mutable parameter")
		}
		env = append(env, binding{p.Name, c.domain(p.Type, i+1)})
	}
	_, recordResult := c.fn.ReturnType.(*ast.StructType)
	if _, ptr := c.fn.ReturnType.(*ast.PointerType); !ptr && !recordResult && !errorPair(c.fn.ReturnType) && !collectionType(c.fn.ReturnType) {
		c.domain(c.fn.ReturnType, 0)
	}
	hasPre := false
	for _, cl := range c.fn.Contracts {
		if cl.Kind == "requires" {
			hasPre = true
			c.Pos = cl.Pos
			if !c.assume(env, cl.Condition, true) {
				c.stop("contradictory preconditions")
			}
		}
	}
	env = c.checkCallback(env)
	if hasPre && !c.feasible(env) {
		c.stop("could not establish satisfiable preconditions")
	}
	c.Pos = c.fn.Pos
	if len(env) == 1 && c.fn.Params[0].Type == ast.IntType && c.fn.ReturnType == ast.IntType && uint64(env[0].v.hi)-uint64(env[0].v.lo) < 128 && !hasLoop(c.fn.Body) {
		c.finite(env)
	} else if c.block(env, c.fn.Body) {
		c.stop("missing return")
	}
	c.Status = "proven"
	c.Pos = c.fn.Pos
}

func (c *checker) domain(t ast.Type, id int) value {
	if _, ok := t.(*ast.FunctionType); ok {
		return value{lo: 1, hi: int64(len(c.input.Functions)), source: id}
	}
	if record, ok := t.(*ast.StructType); ok {
		return c.recordDomain(record, id)
	}
	if en, ok := t.(*ast.EnumType); ok {
		sig, exists := c.program.input.Enums[en.TargetName()]
		if !exists || len(sig.Variants) == 0 {
			c.stop("unknown enum " + en.String())
		}
		return value{lo: 0, hi: int64(len(sig.Variants) - 1), source: id}
	}
	switch t {
	case ast.FloatType:
		return value{lo: rank(-math.MaxFloat64), hi: rank(math.MaxFloat64), source: id}
	case ast.Float32Type:
		return value{lo: rank(-math.MaxFloat32), hi: rank(math.MaxFloat32), source: id}
	case ast.IntType:
		return value{lo: math.MinInt64, hi: math.MaxInt64, source: id}
	case ast.Int32Type:
		return value{lo: math.MinInt32, hi: math.MaxInt32, source: id}
	case ast.Uint8Type:
		return value{lo: 0, hi: math.MaxUint8, source: id}
	case ast.Uint32Type:
		return value{lo: 0, hi: math.MaxUint32, source: id}
	case ast.StringType:
		return value{hi: math.MaxInt64, source: id}
	case ast.ErrorType, ast.BoolType:
		return value{hi: 1, source: id}
	default:
		c.stop(fmt.Sprintf("unsupported type %v", t))
		return value{}
	}
}

type binding struct {
	name string
	v    value
}

type scope []binding

func (s scope) find(name string) int {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i].name == name {
			return i
		}
	}
	return -1
}

func (c *checker) block(s scope, body []ir.Stmt) bool {
	c.blockDepth++
	// A let can reallocate the scope. Propagate writes to outer bindings
	// regardless of slice capacity, but discard block-local declarations.
	outer := s
	defer func() {
		c.blockDepth--
		copy(outer, s)
	}()
	for pc := 0; pc < len(body); pc++ {
		stmt := body[pc]
		c.charge(1)
		switch t := stmt.(type) {
		case *ir.LetStmt:
			c.Pos = t.Pos
			if c.exchange(s, body[pc:]) {
				pc += 2
				continue
			}
			if gpu, ok := t.Value.(*ir.GPUNameExpr); ok {
				if c.fn.Name == "main" && (gpu.Kind == types.GPUCallHostInts || gpu.Kind == types.GPUCallHostFloats || gpu.Kind == types.GPUCallFloats) {
					spec := c.tensor(gpu)
					if (gpu.Kind == types.GPUCallHostInts) != (spec.Kind == "int" || spec.Kind == "counts") {
						c.stop("incorrect tensor type")
					}
					s = append(s, binding{t.Name, value{device: gpu.Kind == types.GPUCallFloats, grid: &grid{op: "table", w: spec.Count, h: 1, elem: tensorRange(spec)}}})
					continue
				}
				if gpu.Kind == types.GPUCallHostInts || gpu.Kind == types.GPUCallHostFloats {
					s = append(s, binding{t.Name, c.hostTensor(gpu)})
					continue
				}
				if gpu.Kind == types.GPUCallDim {
					s = append(s, binding{t.Name, c.modelExpr(s, gpu)})
					continue
				}
				if gpu.Kind == types.GPUCallReady {
					s = append(s, binding{t.Name, c.ready(s, gpu)})
					continue
				}
				if len(body) != len(c.fn.Body) || &body[0] != &c.fn.Body[0] {
					c.stop("nested GPU handoff")
				}
				c.dispatch(s, body[pc:], gpu)
				pc += 3
				continue
			}
			if x, ok := t.Value.(*ir.MapLookupExpr); ok && len(t.Bindings) == 2 {
				v, found := c.lookup(s, x.Map, x.Key)
				s = append(s, binding{t.Bindings[0].Name, v}, binding{t.Bindings[1].Name, found})
				continue
			}
			if len(t.Bindings) == 2 {
				if call, ok := t.Value.(*ir.CallExpr); ok {
					v := c.call(s, call)
					if v.pair == nil {
						c.stop("unproven tuple call")
					}
					s = append(s, binding{t.Bindings[0].Name, v.pair[0]}, binding{t.Bindings[1].Name, v.pair[1]})
					continue
				}
				if a, b, ok := c.readInput(s, t.Value); ok {
					s = append(s, binding{t.Bindings[0].Name, a}, binding{t.Bindings[1].Name, b})
					continue
				}
			}
			if len(t.Bindings) > 1 {
				c.stop("unsupported tuple binding")
			}
			s = append(s, c.local(s, t))
		case *ir.IfStmt:
			c.Pos = t.Pos
			c.charge(len(s))
			baseDefers := slices.Clone(c.defers)
			yes, no := slices.Clone(s), slices.Clone(s)
			takeYes, takeNo := c.assume(yes, t.Condition, true), c.assume(no, t.Condition, false)
			c.defers = slices.Clone(baseDefers)
			if takeYes && takeNo && c.blockDepth == 1 && !c.inlined && c.before == nil && c.graphAlternatives(yes, no, t) {
				c.merge(s, yes, no)
				continue
			}
			if takeYes && takeNo && c.forkGraph(yes, no, t, body[pc+1:]) {
				return false
			}
			thenLive := takeYes && c.block(yes, t.Then)
			thenDefers := slices.Clone(c.defers)
			c.Pos = t.Pos
			c.defers = slices.Clone(baseDefers)
			elseLive := takeNo && c.block(no, t.Else)
			elseDefers := slices.Clone(c.defers)
			switch {
			case !thenLive && !elseLive:
				c.defers = baseDefers
				return false
			case !thenLive:
				copy(s, no)
				c.defers = elseDefers
			case !elseLive:
				copy(s, yes)
				c.defers = thenDefers
			default:
				c.merge(s, yes, no)
				c.mergeDefers(baseDefers, [][]deferredEntry{thenDefers, elseDefers})
			}
		case *ir.DeferStmt:
			c.Pos = t.Pos
			c.pushDefer(s, t)
		case *ir.SwitchStmt:
			c.Pos = t.Pos
			c.charge(len(s))
			if !c.execSwitch(s, t) {
				return false
			}
		case *ir.ForStmt:
			c.Pos = t.Pos
			if !c.loop(s, t) {
				return false
			}
		case *ir.ForRangeStmt:
			c.Pos = t.Pos
			if !c.rangeLoop(s, t) {
				return false
			}
		case *ir.AssignStmt:
			c.Pos = t.Pos
			c.assign(s, t)
		case *ir.DerefAssignStmt:
			c.Pos = t.Pos
			if c.outputWrite(s, t) {
				continue
			}
			if obj := c.nodeValue(s, t.Target); obj != nil {
				if c.split || c.before != nil || t.Value.Type() != ast.IntType || t.Operator != "" {
					c.stop("unsupported shared pointer mutation")
				}
				obj.content = c.eval(s, t.Value)
				continue
			}
			i := c.dereference(s, t.Target)
			v := c.eval(s, t.Value)
			if t.Operator != "" {
				v = c.math(s, t.Operator, s[i].v, v)
			}
			s[i].v = v
		case *ir.DeleteStmt:
			c.Pos = t.Pos
			c.remove(s, t)
		case *ir.AppendStmt:
			c.Pos = t.Pos
			c.grow(s, t)
		case *ir.ReserveStmt:
			c.Pos = t.Pos
			c.reserve(s, t)
		case *ir.FieldAssignStmt:
			c.Pos = t.Pos
			c.writeField(s, t)
		case *ir.IndexAssignStmt:
			c.Pos = t.Pos
			if c.gridWrite(s, t) {
				continue
			}
			if _, ok := t.Target.Collection.Type().(*ast.MapType); ok {
				c.insert(s, t)
			} else {
				if _, row := t.Target.Collection.(*ir.IndexExpr); row || nested(t.Target.Collection.Type()) {
					c.nestedWrite(s, t)
				} else {
					c.write(s, t)
				}
			}
		case *ir.ExprStmt:
			c.Pos = t.Pos
			if osCall, ok := t.Expr.(*ir.OSCallExpr); ok && osCall.Kind == types.OSCallExit {
				c.eval(s, osCall.Args[0])
				return false
			}
			c.statementValue(s, t.Expr)
		case *ir.GPUWorkspaceStmt:
			if c.fn.Name != "main" || mountGuard(c.fn) == nil || pc < 1 || pc >= len(c.fn.Body) || c.fn.Body[pc] != stmt {
				c.stop("expected top-level workspace")
			}
			if pc > 1 {
				if _, ok := body[pc-1].(*ir.GPUWorkspaceStmt); !ok {
					c.stop("group workspaces directly after model guard")
				}
			}
			c.workspaceSize(t.Name, t.Kind == types.GPUCallWorkspaceInt)
		case *ir.GPULaunchStmt:
			c.Pos = t.Pos
			c.launch(s, t)
		case *ir.GPUCopyStmt:
			c.Pos = t.Pos
			if t.Kind == types.GPUCallCopyToDevice {
				if c.roles[c.fn.Name] != route {
					c.uploadCells(s, t)
					continue
				}
				if len(body) != len(c.fn.Body) || &body[0] != &c.fn.Body[0] {
					c.stop("nested score dispatch")
				}
				c.scoreDispatch(s, body[pc:])
				pc += 2
				continue
			}
			c.transfer(s, t)
		case *ir.GPUStreamStmt:
			c.Pos = t.Pos
			if c.fn.Name != "main" || len(body) != len(c.fn.Body) || &body[0] != &c.fn.Body[0] {
				c.stop("stream proofs require top-level statements in main")
			}
			c.streamStep(t, pc)
		case *ir.GPUSyncStmt:
			for i := range s {
				s[i].v.pending = false
			}
		case *ir.GPUFreeStmt:
			i := c.gridSlot(s, t.Buffer, true)
			if s[i].v.deviceRoot != 0 {
				c.stop("gpu.free cannot release a view")
			}
			for j := range s {
				if s[j].v.deviceRoot == i+1 {
					s[j].v = value{}
				}
			}
			if s[i].v.pending {
				c.stop("synchronize before freeing device storage")
			}
			s[i].v = value{}
		case *ir.TimeSleepStmt:
			c.Pos = t.Pos
			if c.eval(s, t.Millis).lo < 0 {
				c.stop("sleep duration may be negative")
			}
		case *ir.HTTPTextStmt:
			c.response(s, t.Request, t.Status, t.Body)
		case *ir.HTTPJSONStmt:
			c.response(s, t.Request, t.Status, t.Body)
		case *ir.HTTPStatusStmt:
			c.response(s, t.Request, t.Status, nil)
		case *ir.HTTPSetHeaderStmt:
			c.request(s, t.Request)
			c.routeText(t.Name)
			c.routeText(t.Val)
		case *ir.HTTPSetStmt:
			c.request(s, t.Request)
			c.routeText(t.Key)
			if c.eval(s, t.Val).hi > requestLimit {
				c.stop("unbounded context value")
			}
		case *ir.PrintStmt:
			c.Pos = t.Pos
			// Output is an external effect. Prove evaluation of every argument,
			// assuming the stream accepts each scalar or literal write.
			for _, a := range t.Args {
				if _, literal := a.(*ir.StringLiteral); !literal {
					c.eval(s, a)
				}
			}
		case *ir.AssertStmt:
			c.Pos = t.Pos
			if _, ok := t.Message.(*ir.StringLiteral); !ok && t.Message != nil {
				c.stop("unsupported assertion message")
			}
			if c.eval(s, t.Condition).lo != 1 {
				c.violation(s, "assertion may fail")
			}
		case *ir.ReturnStmt:
			c.Pos = t.Pos
			var v value
			if tup, ok := c.fn.ReturnType.(*ast.TupleType); ok {
				lists := len(tup.Types) == 2 && intList(tup.Types[0]) && intList(tup.Types[1])
				if !lists && !errorPair(tup) {
					c.stop("expected a pair of integer lists or a scalar and error")
				}
				if len(t.Values) == 2 {
					v.pair = &[2]value{}
					for i, e := range t.Values {
						v.pair[i] = c.eval(s, e)
						v.pair[i].listHandle = lists
					}
				} else if call, ok := t.Value.(*ir.CallExpr); ok {
					v = c.call(s, call)
				}
				if v.pair == nil {
					c.stop("unproven tuple result")
				}
			} else {
				v = c.returned(s, t.Value)
			}
			c.runDefers(s)
			c.callbackReturn(s, v)
			c.released(s, 0)
			if v.mem != nil && v.mem.borrowed && !c.returnsView(s, t.Value, v.mem) {
				c.stop("cannot prove ownership of returned view")
			}
			if c.proved != nil || c.inlined {
				c.returns = append(c.returns, v)
			}
			entry := s[:len(c.fn.Params):len(c.fn.Params)]
			if c.before != nil {
				c.after = slices.Clone(entry)
				entry = c.before[:len(c.before):len(c.before)]
			}
			post := append(entry, binding{"result", v})
			if v.pair != nil {
				post = append(post, binding{"result0", v.pair[0]}, binding{"result1", v.pair[1]})
			}
			for _, cl := range c.fn.Contracts {
				if cl.Kind != "ensures" {
					continue
				}
				if c.eval(post, cl.Condition).lo != 1 {
					c.violation(s, fmt.Sprintf("cannot prove ensures at line %d", cl.Pos.Line))
				}
			}
			return false
		default:
			c.stop(fmt.Sprintf("unsupported statement %T", stmt))
		}
	}
	c.released(s, len(outer))
	return true
}

func (c *checker) eval(s scope, e ir.Expr) value {
	c.charge(1)
	if e == nil {
		c.stop("missing expression")
	}
	if x, ok := e.(*ir.TensorExpr); ok {
		return c.tensorExtent(s, x)
	}
	if _, ok := e.(*ir.GPUCopyCountExpr); ok {
		return value{hi: math.MaxInt64}
	}
	if x, ok := e.(*ir.GPUElapsedExpr); ok {
		start, a := c.events[x.Start]
		end, b := c.events[x.End]
		if !a || !b || start.stream != end.stream || start.pc > end.pc {
			c.stop("timing needs two events recorded in order on the same stream")
		}
		return value{hi: math.MaxInt64}
	}
	if x, ok := e.(*ir.GPUReduceExpr); ok {
		return c.reduce(s, x)
	}
	if x, ok := e.(*ir.GPUNameExpr); ok {
		return c.modelExpr(s, x)
	}
	if x, ok := e.(*ir.JSONCallExpr); ok {
		return c.json(s, x)
	}
	if nested(e.Type()) {
		return c.nestedValue(s, e)
	}
	if _, ok := ast.ElementType(e.Type()); ok {
		m := c.collection(s, e)
		return value{mem: &m}
	}
	if _, ok := e.Type().(*ast.MapType); ok {
		return c.dictionary(s, e)
	}
	if _, ptr := e.Type().(*ast.PointerType); ptr {
		if addr, ok := e.(*ir.UnaryExpr); ok && addr.Operator == "&" {
			return c.addressOfInt(s, e)
		}
		if _, nilValue := e.(*ir.NilLiteral); nilValue {
			return value{}
		}
		if ref := c.nodeValue(s, e); ref != nil {
			return value{ref: ref}
		}
		if d, ok := e.(*ir.DeferArgExpr); ok {
			if d.Index < 0 || d.Index >= len(c.deferVals) {
				c.stop("unknown deferred argument")
			}
			return c.deferVals[d.Index]
		}
		if id, ok := e.(*ir.IdentExpr); ok {
			if i := s.find(id.Name); i >= len(c.fn.Params) && (s[i].v.heap || s[i].v.netKind != "" || s[i].v.rng) {
				return s[i].v
			}
		}
		c.stop("expected uniquely owned heap record")
	}
	if _, record := e.Type().(*ast.StructType); !record {
		c.domain(e.Type(), 0)
	}
	switch x := e.(type) {
	case *ir.ErrorsNewExpr:
		msg := c.eval(s, x.Message)
		return value{lo: 1, hi: 1, message: &msg}
	case *ir.ErrorsMessageExpr:
		err := c.eval(s, x.Err)
		if err.message == nil {
			c.stop("unknown error message")
		}
		return *err.message
	case *ir.StringsCallExpr:
		return c.builderResult(s, x)
	case *ir.StrconvCallExpr:
		return c.strconvFormat(s, x)
	case *ir.FmtCallExpr:
		return c.fmtCall(s, x)
	case *ir.OSCallExpr:
		switch x.Kind {
		case types.OSCallArgs:
			return c.unknownList(ast.StringType)
		case types.OSCallGetenv:
			c.eval(s, x.Args[0])
			return c.domain(ast.StringType, 0)
		}
		c.stop("unsupported os call")
	case *ir.BytesCallExpr:
		return c.bytesExpr(s, x)
	case *ir.SortCallExpr:
		return c.sortExpr(s, x)
	case *ir.RandCallExpr:
		return c.randExpr(s, x)
	case *ir.NetCallExpr:
		return c.netExpr(s, x)
	case *ir.ConvertExpr:
		return c.convertValue(s, x)
	case *ir.NilLiteral:
		if x.Type() == ast.ErrorType {
			return point(0)
		}
	case *ir.HTTPRequestStringExpr:
		c.request(s, x.Request)
		if x.Name != nil {
			c.routeText(x.Name)
		}
		return value{hi: requestLimit}
	case *ir.TimeNowExpr:
		if x.Kind == types.IOCallTimeMonotonicNanos {
			return value{hi: math.MaxInt64}
		}
	case *ir.ReadIntExpr:
		c.stop("use io.tryReadInt to handle invalid input")
	case *ir.ReadLineExpr:
		return c.domain(ast.StringType, 0)
	case *ir.WritePPMExpr:
		c.outputPath(s, x.Path)
		w, h := c.dimension(s, x.Width), c.dimension(s, x.Height)
		var length int64
		if id, ok := x.Pixels.(*ir.IdentExpr); ok && s.find(id.Name) >= 0 && s[s.find(id.Name)].v.grid != nil {
			length = s[c.gridSlot(s, x.Pixels, false)].v.grid.length()
		} else {
			m := c.collection(s, x.Pixels)
			length = int64(m.end - m.start)
		}
		if w*h*3 != length {
			c.stop("pixel count does not match dimensions")
		}
		return value{hi: 1}
	case *ir.CreateDirExpr:
		c.outputPath(s, x.Path)
		return value{hi: 1}
	case *ir.RemoveExpr:
		c.outputPath(s, x.Path)
		return value{hi: 1}
	case *ir.PathQueryExpr:
		// Each observation can change independently of earlier calls.
		c.outputPath(s, x.Path)
		return value{hi: 1}
	case *ir.WriteFileExpr:
		c.outputPath(s, x.Path)
		c.eval(s, x.Contents)
		return value{hi: 1}
	case *ir.WriteCSVExpr:
		c.outputPath(s, x.Path)
		if dynamicSlot(s, x.Cells) < 0 {
			c.collection(s, x.Cells)
		}
		if c.eval(s, x.Columns).lo < 1 {
			c.stop("unproved CSV width")
		}
		return value{hi: 1}
	case *ir.CloneExpr:
		if _, id := x.Value.(*ir.IdentExpr); id {
			return c.copyGraph(c.eval(s, x.Value))
		}
		return c.cloneRecord(s, x)
	case *ir.StructLiteral:
		fields := record{}
		for _, field := range x.Fields {
			if collectionType(field.Value.Type()) && !nested(field.Value.Type()) {
				_, fresh := field.Value.(*ir.MakeExpr)
				if _, ok := field.Value.(*ir.ListLiteral); !ok && !fresh {
					c.stop("expected fresh list field")
				}
			}
			v := c.eval(s, field.Value)
			if v.heap {
				c.stop("aliased heap record")
			}
			fields[field.Name] = v
		}
		return value{fields: &fields}
	case *ir.FieldExpr:
		return c.fieldValue(s, x)
	case *ir.StringLiteral:
		return literalText(x.Value)
	case *ir.SliceExpr:
		if x.Collection.Type() == ast.StringType {
			return c.substring(s, x.Collection, x.Start, x.End, false)
		}
	case *ir.IndexExpr:
		if g := c.readGrid(s, x.Collection, false); g != nil {
			i := c.eval(s, x.Index)
			if i.lo < 0 || i.hi >= g.length() {
				c.stop("unproved table index")
			}
			return g.elem
		}
		if slot := dynamicSlot(s, x.Collection); slot >= 0 {
			c.Pos = x.Pos
			return c.dynamicRead(s, slot, x.Index)
		}
		if x.Collection.Type() == ast.StringType {
			return c.substring(s, x.Collection, x.Index, nil, true)
		}
		if _, ok := x.Collection.Type().(*ast.MapType); ok {
			v, found := c.lookup(s, x.Collection, x.Index)
			if found.lo != 1 {
				c.stop("cannot prove key present")
			}
			return v
		}
		return c.read(s, x)
	case *ir.LenExpr:
		if part, ok := x.Value.(*ir.SliceExpr); ok && ir.CheckedFreshSlice(part) {
			size := c.eval(s, part.Collection.(*ir.MakeExpr).Len)
			lo, hi := point(0), size
			if part.Start != nil {
				lo = c.eval(s, part.Start)
			}
			if part.End != nil {
				hi = c.eval(s, part.End)
			}
			if lo.lo < 0 || hi.hi > size.lo || compare("<=", lo, hi).lo != 1 {
				c.stop("unproved fresh slice bounds")
			}
			return c.math(s, "-", hi, lo)
		}
		if g := c.readGrid(s, x.Value, false); g != nil {
			return point(g.length())
		}
		if slot := dynamicSlot(s, x.Value); slot >= 0 {
			v := s[slot].v
			return c.dynamicLength(v)
		}
		if row, ok := x.Value.(*ir.IndexExpr); ok && jagged(row.Collection.Type()) {
			_, _, n := c.jaggedRow(s, row)
			return n
		}
		if row, ok := x.Value.(*ir.IndexExpr); ok && fixedMatrix(row.Collection.Type()) {
			c.matrixAccess(s, row)
			return point(int64(row.Type().(*ast.ArrayType).Length))
		}
		if fixedMatrix(x.Value.Type()) {
			c.nestedValue(s, x.Value)
			return point(int64(x.Value.Type().(*ast.ArrayType).Length))
		}
		if nested(x.Value.Type()) {
			v := c.nestedValue(s, x.Value)
			return point(int64(len(*v.rows)))
		}
		if _, ok := x.Value.Type().(*ast.MapType); ok {
			return c.dictionary(s, x.Value).dict.size
		}
		if x.Value.Type() == ast.StringType {
			v := c.eval(s, x.Value)
			if v.byteCount != nil {
				return *v.byteCount
			}
			return value{lo: v.lo, hi: v.hi}
		}
		m := c.collection(s, x.Value)
		return point(int64(m.end - m.start))
	case *ir.CapExpr:
		if slot := dynamicSlot(s, x.Value); slot >= 0 {
			if s[slot].v.symbolicList {
				return value{lo: s[slot].v.lo, hi: math.MaxInt64}
			}
			return value{lo: s[slot].v.lo, hi: 1 << 30}
		}
		m := c.collection(s, x.Value)
		lo, hi := listCap(m)
		return value{lo: lo, hi: hi}
	case *ir.ListRemoveExpr:
		return c.removeList(s, x)
	case *ir.PopExpr:
		return c.popList(s, x)
	case *ir.FloatLiteral:
		return c.floatLiteral(x.Value)
	case *ir.IntLiteral:
		n, err := strconv.ParseInt(x.Value, 0, 64)
		if err != nil {
			c.stop("invalid integer")
		}
		return point(n)
	case *ir.BoolLiteral:
		return truth(x.Value)
	case *ir.EnumLiteral:
		return point(x.Ordinal)
	case *ir.FunctionRef:
		for i, fn := range c.input.Functions {
			if fn.Name == x.Name {
				return point(int64(i + 1))
			}
		}
		c.stop("unknown callback " + x.Name)
	case *ir.IdentExpr:
		i := s.find(x.Name)
		c.charge(len(s) - i)
		if i < 0 || s[i].v.mem != nil || s[i].v.box != nil {
			c.stop("unknown binding " + x.Name)
		}
		return s[i].v
	case *ir.DeferArgExpr:
		if x.Index < 0 || x.Index >= len(c.deferVals) {
			c.stop("unknown deferred argument")
		}
		return c.deferVals[x.Index]
	case *ir.UnaryExpr:
		if x.Operator == "*" {
			if obj := c.nodeValue(s, x.Operand); obj != nil {
				return obj.content
			}
			return s[c.dereference(s, x.Operand)].v
		}
		v := c.eval(s, x.Operand)
		switch x.Operator {
		case "!":
			return c.identify(negate(v), "!", v, point(0))
		case "-":
			if ast.IsFloatType(x.Type()) {
				return c.floatOp("-", point(0), v)
			}
			return c.math(s, "-", point(0), v)
		}
	case *ir.BinaryExpr:
		if _, ptr := x.Left.Type().(*ast.PointerType); ptr {
			c.stop("pointer comparison")
		}
		if x.Left.Type() == ast.ErrorType {
			_, leftNil := x.Left.(*ir.NilLiteral)
			_, rightNil := x.Right.(*ir.NilLiteral)
			if !leftNil && !rightNil {
				c.stop("errors can only be compared to nil")
			}
		}
		a := c.eval(s, x.Left)
		if ast.IsFloatType(x.Left.Type()) {
			return c.floatOp(x.Operator, a, c.eval(s, x.Right))
		}
		if x.Left.Type() == ast.StringType {
			return c.textOp(x.Operator, a, c.eval(s, x.Right))
		}
		switch x.Operator {
		case "&&", "||":
			and := x.Operator == "&&"
			if !a.contains(truth(and).lo) {
				return truth(!and)
			}
			if a.lo == a.hi {
				return c.eval(s, x.Right)
			}
			c.charge(len(s))
			branch := slices.Clone(s)
			if !c.refine(branch, x.Left, and) {
				return truth(!and)
			}
			b := c.eval(branch, x.Right)
			if b.same(truth(!and)) {
				return b
			}
			return value{hi: 1}
		case "==", "!=", "<", "<=", ">", ">=":
			b := c.eval(s, x.Right)
			v := compare(x.Operator, a, b)
			if c.fn.ReturnType == ast.BoolType {
				return c.identify(v, x.Operator, a, b)
			}
			return v
		case "min", "max":
			return extrema(x.Operator, a, c.eval(s, x.Right))
		default:
			return c.math(s, x.Operator, a, c.eval(s, x.Right))
		}
	case *ir.CallExpr:
		if x.Callee == "$allBetween" {
			return c.allBetween(s, x)
		}
		return c.call(s, x)
	}
	c.stop(fmt.Sprintf("unsupported expression %T", e))
	return value{}
}

func (c *checker) math(s scope, op string, a, b value) value {
	if op == "+" && a.same(point(0)) {
		return b
	}
	v, problem := arithmetic(op, a, b)
	if problem != "" {
		c.violation(s, problem)
	}
	// A nonnegative predecessor is still below the same upper bound.
	if op == "-" && b.lo >= 0 {
		v.rangeOf = a.rangeOf
		if a.lengthOf != nil && b.lo > 0 {
			v.rangeOf = a.lengthOf
		}
	}
	return c.identify(v, op, a, b)
}

func (c *checker) identify(v value, op string, a, b value) value {
	if op == "concat" && ((!a.knownText && a.source == 0) || (!b.knownText && b.source == 0)) {
		return v
	}
	if (v.lo != v.hi || op == "concat") && (a.source != 0 || a.lo == a.hi) && (b.source != 0 || b.lo == b.hi) {
		if c.identities == nil {
			c.identities = make(map[operation]int)
		}
		key := operation{op, a, b}
		if c.identities[key] == 0 {
			c.identities[key] = -1 - len(c.identities)
		}
		v.source = c.identities[key]
	}
	return v
}

func (c *checker) call(s scope, x *ir.CallExpr) value {
	if x.Callback != nil {
		return c.callback(s, x)
	}
	return c.directCall(s, x, nil)
}

// Function values are indices into the closed program. An unknown parameter
// ranges over every address-taken function of the same signature.
func (c *checker) callback(s scope, x *ir.CallExpr) value {
	target := c.eval(s, x.Callback)
	args := make([]value, len(x.Args))
	for i, arg := range x.Args {
		args[i] = c.eval(s, arg)
	}
	var result value
	found := false
	for i, fn := range c.input.Functions {
		c.charge(1)
		slot := int64(i + 1)
		if slot < target.lo || slot > target.hi || c.input.Callbacks[fn.Name] == nil || !ast.TypeEqual(x.Callback.Type(), c.input.Callbacks[fn.Name]) {
			continue
		}
		call := *x
		call.Callee, call.Callback = fn.Name, nil
		v := c.directCall(s, &call, args)
		if found {
			result = join(result, v)
		} else {
			result, found = v, true
		}
	}
	if !found {
		c.stop("no matching callback target")
	}
	return result
}

func (c *checker) directCall(s scope, x *ir.CallExpr, values []value) value {
	if c.roles[x.Callee] != 0 || x.Callee == "main" {
		c.stop("direct callback or entry call")
	}
	f := c.functions[x.Callee]
	if f == nil || len(f.Params) != len(x.Args) {
		c.stop("unsupported call " + x.Callee)
	}
	if batchFunction(f) || attentionOp(f) != "" || tensorOp(f) != "" || effectful(f) {
		c.stop("bind the result of a mutable call before use")
	}
	args := make(scope, len(x.Args), len(x.Args)+1)
	for i, a := range x.Args {
		if values != nil {
			args[i] = binding{f.Params[i].Name, values[i]}
		} else if slot := dynamicSlot(s, a); slot >= 0 {
			args[i] = binding{f.Params[i].Name, s[slot].v}
		} else if g := c.readGrid(s, a, false); g != nil && tables(f) {
			args[i] = binding{f.Params[i].Name, value{grid: &grid{op: "table", w: g.length(), h: 1, elem: g.elem}}}
		} else {
			args[i] = binding{f.Params[i].Name, c.eval(s, a)}
		}
	}
	r := c.check(x.Callee)
	if f == c.fn && c.proved != nil && args[0].v.lo == args[0].v.hi {
		if result, ok := c.proved[args[0].v.lo]; ok {
			return point(result)
		}
	}
	// Every edge inside a mutually recursive component must decrease,
	// even calls to a member whose body was checked earlier.
	mutual := f != c.fn && c.group[c.fn.Name] != 0 && c.group[c.fn.Name] == c.group[f.Name]
	inductive := mutual || r.Status == "checking"
	if inductive && (f != c.fn && !mutual || values != nil || !c.decreasingCall(s, x, f, args)) {
		c.stop("recursive call to " + x.Callee)
	}
	if r.Status != "proven" && r.Status != "checking" {
		c.stop("unproven callee " + x.Callee)
	}
	for _, cl := range f.Contracts {
		if cl.Kind == "requires" && c.eval(args, cl.Condition).lo != 1 {
			c.violation(s, "cannot prove requires for "+x.Callee)
		}
	}
	exact := c.group[f.Name] == 0 && len(args) == 2 && f.ReturnType == ast.IntType && !hasLoop(f.Body)
	for i, b := range args {
		exact = exact && f.Params[i].Type == ast.IntType && b.v.lo == b.v.hi
	}
	if !inductive && (needsBody(f) && !tables(f) || exact) {
		return c.specialize(f, args)
	}
	// Use only facts proved for the callee. An exact equality transfers
	// parameter identity as well as its range.
	result := c.domain(f.ReturnType, 0)
	for _, cl := range f.Contracts {
		if cl.Kind != "ensures" {
			continue
		}
		if eq, ok := cl.Condition.(*ir.BinaryExpr); ok && eq.Operator == "==" {
			if id, ok := eq.Left.(*ir.IdentExpr); ok && id.Name == "result" {
				return c.eval(append(args, binding{"result", result}), eq.Right)
			}
		}
		post := append(args, binding{"result", result})
		if !c.refine(post, cl.Condition, true) {
			c.stop("inconsistent callee summary")
		}
		result = post[len(args)].v
	}
	return result
}

// On small integer domains, prove each admissible input in ascending
// order. A recursive call may use only a completed case. This proves
// termination as well as the postconditions, without a recursion-depth
// assumption or an unchecked induction hypothesis.
func (c *checker) finite(env scope) {
	c.proved = map[int64]int64{}
	for n := env[0].v.lo; ; n++ {
		c.charge(1)
		args := scope{{env[0].name, point(n)}}
		allowed := true
		for _, cl := range c.fn.Contracts {
			if cl.Kind == "requires" {
				v := c.eval(args, cl.Condition)
				if v.lo != v.hi {
					c.stop("inconclusive finite precondition")
				}
				if v.hi == 0 {
					allowed = false
					break
				}
			}
		}
		if allowed {
			c.returns = nil
			if c.block(args, c.fn.Body) || len(c.returns) == 0 {
				c.stop("missing return")
			}
			result := c.returns[0]
			for _, other := range c.returns[1:] {
				result = join(result, other)
			}
			if result.lo == result.hi {
				c.proved[n] = result.lo
			}
		}
		if n == env[0].v.hi {
			break
		}
	}
}
