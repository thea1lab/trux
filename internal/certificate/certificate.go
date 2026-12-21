// Package certificate checks partitions of the complete input domain using
// a separate symbolic interpreter. It does not import the interval verifier.
package certificate

import (
	"fmt"
	"math"
	"slices"
	"strconv"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
)

// Each row describes a closed interval. On this fragment the result on
// each interval is either constant, the input itself, or out of domain.
type Row struct {
	Extra     []int64 `json:",omitempty"`
	Second    int64   `json:",omitempty"`
	Low, High int64
	Kind      string
	Constant  int64
}
type Proof struct {
	Version   int
	Snapshot  string
	Functions map[string][]Row
}

const maxRows = 8192

// Generate uses bisection to find a covering partition. Check needs no
// search and does not rely on the producer choosing particular splits.
func Generate(p *ir.Program, snapshot string) (Proof, error) {
	proof := Proof{1, snapshot, map[string][]Row{}}
	machine, err := newMachine(p)
	if err != nil {
		return Proof{}, err
	}
	for _, fn := range p.Functions {
		lo, hi := domain(fn)
		axes, err := argumentAxes(fn)
		if err != nil {
			return Proof{}, err
		}
		var rows []Row
		var split func(int64, int64) error
		split = func(a, b int64) error {
			if len(rows) >= maxRows {
				return fmt.Errorf("certificate row limit exceeded")
			}
			row, err := machine.evaluate(fn, a, b, axes.current)
			if err == errSplit && a < b {
				mid := (a & b) + ((a ^ b) >> 1)
				if err := split(a, mid); err != nil {
					return err
				}
				return split(mid+1, b)
			}
			if err != nil {
				return err
			}
			rows = append(rows, row)
			return nil
		}
		for {
			if err := split(lo, hi); err != nil {
				return Proof{}, fmt.Errorf("%s: %w", fn.Name, err)
			}
			if !axes.next() {
				break
			}
		}
		proof.Functions[fn.Name] = rows
	}
	_, err = Check(p, snapshot, proof)
	return proof, err
}

func domain(f *ir.Func) (int64, int64) {
	if len(f.Params) == 0 {
		return 0, 0
	}
	if f.Params[0].Type == ast.BoolType {
		return 0, 1
	}
	return math.MinInt64, math.MaxInt64
}

// The first parameter is partitioned into intervals. Enumerate the
// remaining coordinates in declaration order, with the last varying fastest.
// Only total literal guards may exclude combinations before evaluation.
type axes struct{ low, high, current []int64 }

func argumentAxes(f *ir.Func) (axes, error) {
	var a axes
	combinations, guard := 1, 0
	for i, param := range f.Params {
		if i == 0 {
			continue
		}
		lo, hi := int64(0), int64(1)
		if param.Type == ast.IntType {
			var err error
			lo, hi, err = axisBounds(f, i, guard)
			if err != nil {
				return axes{}, err
			}
			guard++
		}
		combinations *= int(hi - lo + 1)
		if combinations > maxRows {
			return axes{}, fmt.Errorf("%s: too many argument combinations", f.Name)
		}
		a.low = append(a.low, lo)
		a.high = append(a.high, hi)
	}
	a.current = slices.Clone(a.low)
	return a, nil
}

func (a axes) next() bool {
	for i := len(a.current) - 1; i >= 0; i-- {
		if a.current[i] < a.high[i] {
			a.current[i]++
			return true
		}
		a.current[i] = a.low[i]
	}
	return false
}

func axisBounds(f *ir.Func, i, guard int) (int64, int64, error) {
	bad := fmt.Errorf("%s: clause %d must require a literal inclusive range of at most 256 values for %s", f.Name, guard+1, f.Params[i].Name)
	if guard >= len(f.Contracts) || f.Contracts[guard].Kind != "requires" {
		return 0, 0, bad
	}
	test, ok := f.Contracts[guard].Condition.(*ir.BinaryExpr)
	if !ok || test.Operator != "&&" {
		return 0, 0, bad
	}
	bound := func(e ir.Expr, op string) (int64, bool) {
		cmp, ok := e.(*ir.BinaryExpr)
		if !ok || cmp.Operator != op {
			return 0, false
		}
		id, ok := cmp.Left.(*ir.IdentExpr)
		if !ok || id.Name != f.Params[i].Name {
			return 0, false
		}
		right := cmp.Right
		sign := ""
		if minus, ok := right.(*ir.UnaryExpr); ok && minus.Operator == "-" {
			sign = "-"
			right = minus.Operand
		}
		lit, ok := right.(*ir.IntLiteral)
		if !ok {
			return 0, false
		}
		n, err := strconv.ParseInt(sign+lit.Value, 10, 64)
		return n, err == nil
	}
	lo, left := bound(test.Left, ">=")
	hi, right := bound(test.Right, "<=")
	if !left || !right || hi < lo || uint64(hi)-uint64(lo) >= 256 {
		return 0, 0, bad
	}
	return lo, hi, nil
}

// Check validates the source binding, coverage and semantics of each
// row, including excluded inputs. It returns main's proven result.
func Check(p *ir.Program, snapshot string, proof Proof) (int64, error) {
	if proof.Version != 1 || proof.Snapshot != snapshot || len(proof.Functions) != len(p.Functions) {
		return 0, fmt.Errorf("certificate version, source or target mismatch")
	}
	m, err := newMachine(p)
	if err != nil {
		return 0, err
	}
	for _, fn := range p.Functions {
		rows := proof.Functions[fn.Name]
		first, last := domain(fn)
		next := first
		axes, err := argumentAxes(fn)
		if err != nil {
			return 0, err
		}
		if len(rows) == 0 || len(rows) > maxRows {
			return 0, fmt.Errorf("%s: invalid certificate size", fn.Name)
		}
		feasible, complete := false, false
		for i, row := range rows {
			if complete || row.Low != next || row.High < next || row.High > last {
				return 0, fmt.Errorf("%s: incomplete or overlapping partition", fn.Name)
			}
			actual, err := m.evaluate(fn, row.Low, row.High, axes.current)
			if err != nil || row.Kind != actual.Kind || row.Constant != actual.Constant || row.Second != actual.Second || !slices.Equal(row.Extra, actual.Extra) {
				return 0, fmt.Errorf("%s: invalid proof row %d", fn.Name, i)
			}
			if row.Kind != "excluded" {
				feasible = true
			}
			if row.High != last {
				next = row.High + 1
			} else {
				complete = !axes.next()
				next = first
			}
		}
		if !complete {
			return 0, fmt.Errorf("%s: incomplete partition", fn.Name)
		}
		if !feasible {
			return 0, fmt.Errorf("%s: empty contract domain", fn.Name)
		}
	}
	return proof.Functions["main"][0].Constant, nil
}
