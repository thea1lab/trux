package verify

import (
	"fmt"
	"maps"
	"math/big"
	"slices"
	"strconv"
	"strings"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
)

// Concrete replay uses arbitrary precision intermediates and checks each
// operation for representability independently of the interval rules.
type replay struct {
	*checker
	preOnly bool
	failure string
}

type abortReplay struct{}

func (r *replay) fail(reason string) {
	r.failure = reason
	panic(abortReplay{})
}

type inputs map[string]int64

func (c *checker) feasible(s scope) bool {
	for _, p := range c.fn.Params {
		if p.Type == ast.FloatType {
			candidate := slices.Clone(s)
			for i, b := range s {
				if !b.v.contains(b.v.lo) {
					return false
				}
				candidate[i].v = point(b.v.lo)
			}
			for _, cl := range c.fn.Contracts {
				if cl.Kind == "requires" && c.eval(candidate, cl.Condition).lo != 1 {
					return false
				}
			}
			return true
		}
	}
	for _, b := range s {
		if b.v.fields != nil {
			return c.recordWitness(s)
		}
	}
	return c.tryInputs(s, func(in inputs) bool {
		r := replay{checker: c}
		return r.run(in, true)
	})
}

func (c *checker) violation(s scope, reason string) {
	c.tryInputs(s, func(in inputs) bool {
		r := replay{checker: c}
		if !r.run(in, false) || r.failure == "" {
			return false
		}
		var values []string
		for _, p := range c.fn.Params {
			values = append(values, fmt.Sprintf("%s = %d", p.Name, in[p.Name]))
		}
		values = append(values, r.failure)
		c.Reason = reason + ": " + strings.Join(values, ", ")
		c.Status = "disproven"
		panic(stopped{})
	})
	c.stop(reason)
}

func (c *checker) tryInputs(s scope, try func(inputs) bool) bool {
	if len(s) < len(c.fn.Params) {
		return false
	}
	for k := 0; k < 7; k++ {
		in := inputs{}
		for i, p := range c.fn.Params {
			v := s[i].v
			n := []int64{v.lo, v.hi, 0, 1, -1, v.lo, v.hi}[k]
			if k >= 5 && i%2 == 1 {
				n = []int64{v.hi, v.lo}[k-5]
			}
			in[p.Name] = max(v.lo, min(v.hi, n))
		}
		if try(in) {
			return true
		}
	}
	return false
}

func (r *replay) run(in inputs, preOnly bool) (valid bool) {
	defer func() {
		if v := recover(); v != nil && v != (abortReplay{}) {
			panic(v)
		}
	}()
	r.preOnly = preOnly
	for _, cl := range r.fn.Contracts {
		if cl.Kind == "requires" && r.expr(in, cl.Condition) == 0 {
			return false
		}
	}
	valid = true
	if !preOnly {
		r.charge(len(in))
		r.invoke(r.fn, maps.Clone(in))
	}
	return valid
}

func (r *replay) invoke(f *ir.Func, in inputs) int64 {
	for _, cl := range f.Contracts {
		if cl.Kind == "requires" && r.expr(in, cl.Condition) == 0 {
			r.fail("precondition failed for " + f.Name)
		}
	}
	result, ok := r.block(maps.Clone(in), f.Body)
	if !ok {
		panic(abortReplay{})
	}
	in["result"] = result
	for _, cl := range f.Contracts {
		if cl.Kind != "ensures" || r.expr(in, cl.Condition) != 0 {
			continue
		}
		msg := fmt.Sprintf("result = %d", result)
		if eq, ok := cl.Condition.(*ir.BinaryExpr); ok && eq.Operator == "==" {
			if id, ok := eq.Left.(*ir.IdentExpr); ok && id.Name == "result" {
				msg += fmt.Sprintf(", expected = %d", r.expr(in, eq.Right))
			}
		}
		r.fail(msg)
	}
	return result
}

func (r *replay) block(in inputs, body []ir.Stmt) (int64, bool) {
	for _, stmt := range body {
		r.charge(1)
		switch x := stmt.(type) {
		case *ir.ReturnStmt:
			return r.expr(in, x.Value), true
		case *ir.LetStmt:
			in[x.Name] = r.expr(in, x.Value)
		case *ir.IfStmt:
			branch := x.Then
			if r.expr(in, x.Condition) == 0 {
				branch = x.Else
			}
			r.charge(len(in))
			if v, ok := r.block(maps.Clone(in), branch); ok {
				return v, true
			}
		case *ir.AssertStmt:
			if r.expr(in, x.Condition) == 0 {
				r.fail("assertion failed")
			}
		default:
			panic(abortReplay{})
		}
	}
	return 0, false
}

func (r *replay) expr(in inputs, e ir.Expr) int64 {
	r.charge(1)
	if e.Type() == ast.StringType || e.Type() == ast.FloatType {
		panic(abortReplay{})
	}
	switch x := e.(type) {
	case *ir.LenExpr:
		if id, ok := x.Value.(*ir.IdentExpr); ok && id.Type() == ast.StringType && r.preOnly {
			return in[id.Name]
		}
	case *ir.IntLiteral:
		n, err := strconv.ParseInt(x.Value, 10, 64)
		if err == nil {
			return n
		}
	case *ir.BoolLiteral:
		return bit(x.Value)
	case *ir.IdentExpr:
		if n, ok := in[x.Name]; ok {
			return n
		}
	case *ir.CallExpr:
		f := r.functions[x.Callee]
		if f == nil || len(f.Params) != len(x.Args) {
			panic(abortReplay{})
		}
		args := inputs{}
		for i, p := range f.Params {
			args[p.Name] = r.expr(in, x.Args[i])
		}
		if r.results[f.Name] == nil || r.results[f.Name].Status != "proven" {
			panic(abortReplay{})
		}
		return r.invoke(f, args)
	case *ir.UnaryExpr:
		a := r.expr(in, x.Operand)
		switch x.Operator {
		case "!":
			return bit(a == 0)
		case "-":
			return r.calculate("-", 0, a)
		}
	case *ir.BinaryExpr:
		a := r.expr(in, x.Left)
		if x.Operator == "&&" && a == 0 {
			return 0
		}
		if x.Operator == "||" && a != 0 {
			return 1
		}
		b := r.expr(in, x.Right)
		switch x.Operator {
		case "&&", "||":
			return b
		case "==":
			return bit(a == b)
		case "!=":
			return bit(a != b)
		case ">":
			return bit(a > b)
		case ">=":
			return bit(a >= b)
		case "<":
			return bit(a < b)
		case "<=":
			return bit(a <= b)
		case "min":
			return min(a, b)
		case "max":
			return max(a, b)
		default:
			return r.calculate(x.Operator, a, b)
		}
	}
	panic(abortReplay{})
}

func bit(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

func (r *replay) calculate(op string, a, b int64) int64 {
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
			r.fail("zero divisor in " + op)
		}
		n.Quo(x, y)
		if op == "%" && n.IsInt64() {
			n.Rem(x, y)
		}
	default:
		panic(abortReplay{})
	}
	if !n.IsInt64() {
		r.fail("overflow in " + op)
	}
	return n.Int64()
}
