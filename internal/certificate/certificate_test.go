package certificate

import (
	"strings"
	"testing"

	"github.com/claudioscheer/trux/internal/ir"
	"github.com/claudioscheer/trux/internal/modules"
	"github.com/claudioscheer/trux/internal/types"
)

func TestCertificateRejectsForgedEvidence(t *testing.T) {
	loaded, err := modules.Load("../../examples/projects/verified_scores/main.tx")
	if err != nil {
		t.Fatal(err)
	}
	info, err := types.Check(loaded.Program)
	if err != nil {
		t.Fatal(err)
	}
	p, err := ir.Build(loaded.Program, info)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name   string
		tamper func(*Proof)
	}{
		{"source", func(q *Proof) { q.Snapshot = "different" }},
		{"version", func(q *Proof) { q.Version++ }},
		{"coverage", func(q *Proof) { q.Functions["capScore"] = q.Functions["capScore"][1:] }},
		{"gap", func(q *Proof) { q.Functions["capScore"][0].High-- }},
		{"result", func(q *Proof) { q.Functions["main"][0].Constant++ }},
		{"excluded", func(q *Proof) { q.Functions["main"][0].Kind = "excluded" }},
		{"missing", func(q *Proof) { delete(q.Functions, "curve") }},
	} {
		t.Run(test.name, func(t *testing.T) {
			proof, err := Generate(p, "source")
			if err != nil {
				t.Fatal(err)
			}
			if n, err := Check(p, "source", proof); err != nil || n != 0 {
				t.Fatal(n, err)
			}
			test.tamper(&proof)
			if _, err := Check(p, "source", proof); err == nil {
				t.Fatal("accepted altered certificate")
			}
		})
	}
	// Even with a matching claimed snapshot, the checker rederives the IR
	// semantics. A bad comparison must not pass the previous proof.
	proof, err := Generate(p, "source")
	if err != nil {
		t.Fatal(err)
	}
	p.Functions[0].Body[0].(*ir.IfStmt).Condition.(*ir.BinaryExpr).Right.(*ir.IntLiteral).Value = "98"
	if _, err := Check(p, "source", proof); err == nil || !strings.Contains(err.Error(), "invalid proof") {
		t.Fatal(err)
	}
	if _, err := Generate(p, "source"); err == nil {
		t.Fatal("proved false postcondition")
	}
}
