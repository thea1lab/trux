package certificate

import (
	"errors"
	"fmt"
	"maps"
	"math/big"
	"slices"
	"strconv"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
)

// A nonconstant term is exactly the original input on the current row.
// Arithmetic requires singleton operands. In particular, endpoint tests
// never stand in for a proof of nonlinear arithmetic.
type term struct {
	low, high int64
	memory    *memory
}
type env map[string]term
type machine struct {
	functions map[string]*ir.Func
	fuel      int
	depth     int
}

var errSplit = errors.New("split the input interval")

type rejection struct{ error }

func reject(msg string)     { panic(rejection{errors.New(msg)}) }
func constant(n int64) term { return term{low: n, high: n} }
func boolean(b bool) term {
	if b {
		return constant(1)
	}
	return constant(0)
}
func (t term) number() int64 {
	if t.memory != nil {
		reject("expected scalar")
	}
	if t.low != t.high {
		panic(rejection{errSplit})
	}
	return t.low
}
func (m *machine) tick() {
	m.fuel--
	if m.fuel < 0 {
		reject("certificate work limit exceeded")
	}
}

func newMachine(p *ir.Program) (*machine, error) {
	m := &machine{functions: map[string]*ir.Func{}, fuel: 2000000}
	if p.UsesCUDA() || len(p.Devices) > 0 {
		return nil, fmt.Errorf("GPU functions outside certificate rules")
	}
	for _, f := range p.Functions {
		if f.Kernel || m.functions[f.Name] != nil || f.ReturnType != ast.IntType && f.ReturnType != ast.BoolType {
			return nil, fmt.Errorf("%s: certificate requires scalar inputs and result", f.Name)
		}
		for _, arg := range f.Params {
			if arg.Mutable || arg.Type != ast.IntType && arg.Type != ast.BoolType {
				return nil, fmt.Errorf("%s: unsupported parameter", f.Name)
			}
		}
		post := false
		for _, cl := range f.Contracts {
			if cl.Kind == "ensures" {
				post = true
			} else if cl.Kind != "requires" || f.Name == "main" {
				return nil, fmt.Errorf("%s: invalid contract", f.Name)
			}
		}
		if !post {
			return nil, fmt.Errorf("%s: missing postcondition", f.Name)
		}
		m.functions[f.Name] = f
	}
	if main := m.functions["main"]; main == nil || len(main.Params) != 0 || main.ReturnType != ast.IntType {
		return nil, fmt.Errorf("invalid main")
	}
	return m, nil
}

func (m *machine) evaluate(f *ir.Func, a, b int64, coordinates []int64) (row Row, err error) {
	defer func() {
		if v := recover(); v != nil {
			if r, ok := v.(rejection); ok {
				err = r.error
			} else {
				panic(v)
			}
		}
	}()
	row.Low, row.High = a, b
	var args []term
	if len(f.Params) >= 1 {
		args = []term{{low: a, high: b}}
	}
	if len(coordinates) > 0 {
		row.Second = coordinates[0]
		row.Extra = slices.Clone(coordinates[1:])
		for _, n := range coordinates {
			args = append(args, constant(n))
		}
	}
	v, allowed := m.call(f, args)
	switch {
	case !allowed:
		row.Kind = "excluded"
	case v.low == v.high:
		row.Kind = "constant"
		row.Constant = v.low
	case v == (term{low: a, high: b}):
		row.Kind = "identity"
	default:
		reject("invalid symbolic result")
	}
	return row, nil
}

func (m *machine) call(f *ir.Func, args []term) (term, bool) {
	if f == nil || len(f.Params) != len(args) || m.depth >= 128 {
		reject("unsupported call or excessive call depth")
	}
	m.depth++
	defer func() { m.depth-- }()
	s := env{}
	for i, arg := range args {
		s[f.Params[i].Name] = arg
	}
	for _, cl := range f.Contracts {
		if cl.Kind == "requires" && m.expr(s, cl.Condition).number() == 0 {
			return term{}, false
		}
	}
	v, returned := m.block(maps.Clone(s), f.Body)
	if !returned {
		reject("function fell through")
	}
	s["result"] = v
	for _, cl := range f.Contracts {
		if cl.Kind == "ensures" && m.expr(s, cl.Condition).number() != 1 {
			reject("failed postcondition")
		}
	}
	return v, true
}

// A block may update an outer binding, but its declarations disappear on
// exit. Shadowed names are restored even on a return from a nested branch.
func (m *machine) block(s env, body []ir.Stmt) (term, bool) {
	type saved struct {
		name   string
		old    term
		exists bool
	}
	var locals []saved
	defer func() {
		for i := len(locals) - 1; i >= 0; i-- {
			b := locals[i]
			if b.exists {
				s[b.name] = b.old
			} else {
				delete(s, b.name)
			}
		}
	}()
	for _, stmt := range body {
		m.tick()
		switch x := stmt.(type) {
		case *ir.LetStmt:
			if len(x.Bindings) > 1 {
				reject("tuple binding")
			}
			old, exists := s[x.Name]
			locals = append(locals, saved{x.Name, old, exists})
			s[x.Name] = m.expr(s, x.Value)
		case *ir.IndexAssignStmt:
			cell := m.cell(s, x.Target)
			v := m.expr(s, x.Value)
			if x.Operator != "" {
				v = calculate(x.Operator, cell.number(), v.number())
			}
			*cell = v
		case *ir.PrintStmt:
			// Prove argument evaluation only. Output is external.
			for _, arg := range x.Args {
				if _, ok := arg.(*ir.StringLiteral); !ok {
					if m.expr(s, arg).memory != nil {
						reject("unsupported print argument")
					}
				}
			}
		case *ir.AssignStmt:
			old, ok := s[x.Name]
			if !ok || len(x.Targets) > 1 {
				reject("unsupported assignment")
			}
			v := m.expr(s, x.Value)
			if x.Operator != "" {
				v = calculate(x.Operator, old.number(), v.number())
			}
			s[x.Name] = v
		case *ir.ForStmt:
			if v, returned := m.loop(s, x); returned {
				return v, true
			}
		case *ir.ReturnStmt:
			if len(x.Values) > 1 {
				reject("tuple return")
			}
			return m.expr(s, x.Value), true
		case *ir.IfStmt:
			branch := x.Then
			if m.expr(s, x.Condition).number() == 0 {
				branch = x.Else
			}
			if v, ok := m.block(s, branch); ok {
				return v, true
			}
		case *ir.AssertStmt:
			if _, ok := x.Message.(*ir.StringLiteral); !ok || m.expr(s, x.Condition).number() != 1 {
				reject("unsupported or failed assertion")
			}
		default:
			reject(fmt.Sprintf("no certificate rule for %T", stmt))
		}
	}
	return term{}, false
}

// Replay every step under the same fuel limit as expression evaluation.
// An inconclusive test splits the input row, never an assumed exit.
func (m *machine) loop(s env, loop *ir.ForStmt) (term, bool) {
	if init, ok := loop.Init.(*ir.LetStmt); ok {
		if len(init.Bindings) > 1 {
			reject("tuple loop initializer")
		}
		old, exists := s[init.Name]
		defer func() {
			if exists {
				s[init.Name] = old
			} else {
				delete(s, init.Name)
			}
		}()
		s[init.Name] = m.expr(s, init.Value)
	} else if loop.Init != nil {
		if _, ok := loop.Init.(*ir.AssignStmt); !ok {
			reject("unsupported loop initializer")
		}
		m.block(s, []ir.Stmt{loop.Init})
	}
	var previous, current []int64
	for {
		m.tick()
		for _, cl := range loop.Contracts {
			if cl.Kind == "invariant" {
				if m.expr(s, cl.Condition).number() != 1 {
					reject("failed loop invariant")
				}
			} else if cl.Kind != "decreases" {
				reject("unsupported loop clause")
			}
		}
		if loop.Condition != nil && m.expr(s, loop.Condition).number() == 0 {
			return term{}, false
		}
		current = current[:0]
		for _, cl := range loop.Contracts {
			if cl.Kind == "decreases" {
				n := m.expr(s, cl.Condition).number()
				if n < 0 {
					reject("invalid loop progress")
				}
				current = append(current, n)
			}
		}
		if len(previous) > 0 && slices.Compare(current, previous) >= 0 {
			reject("invalid loop progress")
		}
		previous, current = current, previous
		if v, returned := m.block(s, loop.Body); returned {
			return v, true
		}
		if loop.Post != nil {
			if _, ok := loop.Post.(*ir.AssignStmt); !ok {
				reject("unsupported loop update")
			}
			m.block(s, []ir.Stmt{loop.Post})
		}
	}
}

func (m *machine) expr(s env, e ir.Expr) term {
	m.tick()
	if e != nil {
		if t, ok := e.Type().(*ast.SliceType); ok && (t.Elem == ast.IntType || t.Elem == ast.BoolType) {
			return term{memory: m.slice(s, e)}
		}
	}
	if e == nil || e.Type() != ast.IntType && e.Type() != ast.BoolType {
		reject("non-scalar expression")
	}
	switch x := e.(type) {
	case *ir.LenExpr:
		return constant(int64(len(m.slice(s, x.Value).cells)))
	case *ir.IndexExpr:
		return *m.cell(s, x)
	case *ir.IntLiteral:
		n, err := strconv.ParseInt(x.Value, 10, 64)
		if err != nil {
			reject("invalid integer")
		}
		return constant(n)
	case *ir.BoolLiteral:
		return boolean(x.Value)
	case *ir.IdentExpr:
		v, ok := s[x.Name]
		if !ok {
			reject("unbound identifier")
		}
		return v
	case *ir.CallExpr:
		args := make([]term, len(x.Args))
		for i, arg := range x.Args {
			args[i] = m.expr(s, arg)
		}
		v, ok := m.call(m.functions[x.Callee], args)
		if !ok {
			reject("call violates precondition")
		}
		return v
	case *ir.UnaryExpr:
		a := m.expr(s, x.Operand).number()
		if x.Operator == "!" {
			return boolean(a == 0)
		}
		if x.Operator == "-" {
			return calculate("-", 0, a)
		}
	case *ir.BinaryExpr:
		a := m.expr(s, x.Left)
		if x.Operator == "&&" && a.number() == 0 {
			return constant(0)
		}
		if x.Operator == "||" && a.number() == 1 {
			return constant(1)
		}
		b := m.expr(s, x.Right)
		switch x.Operator {
		case "&&", "||":
			return b
		case "==", "!=":
			if a == b {
				return boolean(x.Operator == "==")
			}
			if a.high < b.low || b.high < a.low {
				return boolean(x.Operator == "!=")
			}
		case "<":
			return boolean(less(a, b))
		case ">":
			return boolean(less(b, a))
		case "<=":
			return boolean(!less(b, a))
		case ">=":
			return boolean(!less(a, b))
		case "min", "max":
			if a == b {
				return a
			}
			if a.high <= b.low {
				if x.Operator == "min" {
					return a
				}
				return b
			}
			if b.high <= a.low {
				if x.Operator == "min" {
					return b
				}
				return a
			}
		default:
			return calculate(x.Operator, a.number(), b.number())
		}
		panic(rejection{errSplit})
	}
	reject("unsupported expression")
	return term{}
}

func less(a, b term) bool {
	if a == b || a.low >= b.high {
		return false
	}
	if a.high < b.low {
		return true
	}
	panic(rejection{errSplit})
}

func calculate(op string, a, b int64) term {
	x, y := big.NewInt(a), big.NewInt(b)
	var n big.Int
	switch op {
	case "+":
		n.Add(x, y)
	case "-":
		n.Sub(x, y)
	case "*":
		n.Mul(x, y)
	case "/", "%":
		if b == 0 {
			reject("zero divisor")
		}
		n.Quo(x, y)
		if op == "%" && n.IsInt64() {
			n.Rem(x, y)
		}
	default:
		reject("unsupported arithmetic")
	}
	if !n.IsInt64() {
		reject("integer overflow")
	}
	return constant(n.Int64())
}
