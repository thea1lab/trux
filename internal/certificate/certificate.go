// Package certificate checks partitions of the complete input domain using
// a separate symbolic interpreter. It does not import the interval verifier.
package certificate

import (
	"fmt"
	"math"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
)

// Each row describes a closed interval. On this fragment the result on
// each interval is either constant, the input itself, or out of domain.
type Row struct {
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
		var rows []Row
		var split func(int64, int64) error
		split = func(a, b int64) error {
			if len(rows) >= maxRows {
				return fmt.Errorf("certificate row limit exceeded")
			}
			row, err := machine.evaluate(fn, a, b)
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
		if err := split(lo, hi); err != nil {
			return Proof{}, fmt.Errorf("%s: %w", fn.Name, err)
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
		next, last := domain(fn)
		if len(rows) == 0 || len(rows) > maxRows {
			return 0, fmt.Errorf("%s: invalid certificate size", fn.Name)
		}
		feasible := false
		for i, row := range rows {
			if row.Low != next || row.High < next || row.High > last || (row.High == last) != (i == len(rows)-1) {
				return 0, fmt.Errorf("%s: incomplete or overlapping partition", fn.Name)
			}
			actual, err := m.evaluate(fn, row.Low, row.High)
			if err != nil || row != actual {
				return 0, fmt.Errorf("%s: invalid proof row %d", fn.Name, i)
			}
			if row.Kind != "excluded" {
				feasible = true
			}
			if row.High != last {
				next = row.High + 1
			}
		}
		if !feasible {
			return 0, fmt.Errorf("%s: empty contract domain", fn.Name)
		}
	}
	return proof.Functions["main"][0].Constant, nil
}
