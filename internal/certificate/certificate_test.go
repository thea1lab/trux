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

func TestReplayLoopsAndAssignments(t *testing.T) {
	const source = `package main
func count(n int) int requires n>=0 requires n<=20 ensures result==n {
  let sum=0
  for let i=0; i<n; i+=1 invariant i>=0 decreases 20-i {
    if i==2 {let sum=10 assert(sum==10,"shadow")}
    if i<10 {sum+=1} else {sum=sum+1}
  }
  return sum
}
func main() int ensures result==0 {return count(15)-15}`
	for _, tc := range []struct{ from, to string }{
		{"", ""}, {"sum+=1", "sum+=2"}, {"i>=0", "i<10"}, {"20-i", "20+i"}, {"i+=1", "i+=0"},
	} {
		loaded, err := modules.LoadWithSources("main.tx", map[string]string{"main.tx": strings.Replace(source, tc.from, tc.to, 1)})
		if err != nil {
			t.Fatal(err)
		}
		info, err := types.Check(loaded.Program)
		if err != nil {
			t.Fatal(err)
		}
		prog, err := ir.Build(loaded.Program, info)
		if err != nil {
			t.Fatal(err)
		}
		_, err = Generate(prog, "snapshot")
		if (err == nil) != (tc.from == "") {
			t.Fatalf("substitution %q: %v", tc.to, err)
		}
	}
}

func TestSecondAxisCoverage(t *testing.T) {
	const src = `package main
func shift(x int, delta int) int requires delta>=-2 && delta<=2 requires x>=0 && x<=4 ensures result==x+delta {return x+delta}
func selectValue(x int, positive bool) int ensures result>=0 {
	if positive {if x>0{return x}}
	return 0
}
func main() int ensures result==0 {return shift(1,-1)}`
	loaded, err := modules.LoadWithSources("main.tx", map[string]string{"main.tx": src})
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
	proof, err := Generate(p, "s")
	if err != nil {
		t.Fatal(err)
	}
	rows := proof.Functions["shift"]
	if rows[0].Second != -2 || rows[len(rows)-1].Second != 2 || sampledFlags(proof.Functions["selectValue"]) != 2 {
		t.Fatal("missing second argument values")
	}
	rows[0].Second++
	if _, err = Check(p, "s", proof); err == nil {
		t.Fatal("accepted duplicate second argument")
	}
	rows[0].Second--
	proof.Functions["shift"] = rows[:len(rows)-1]
	if _, err = Check(p, "s", proof); err == nil {
		t.Fatal("accepted missing final interval")
	}
}

func sampledFlags(rows []Row) int {
	flags := map[int64]bool{}
	for _, row := range rows {
		flags[row.Second] = true
	}
	return len(flags)
}

func TestCertificateLocalViewsAndAxes(t *testing.T) {
	const source = `package main
func shift(n int, pos bool, delta int, scale int) int
requires delta>=0 && delta<=1
requires scale>=1 && scale<=2
requires n>=0 && n<=4
ensures result==n+delta*scale {
 let a=make([]int,3)
 let view=a[1:3]
 view[0]=n
 a[1]+=delta*scale
 let copy=clone(a)
 view[0]=0
 print("length",len(view))
 return copy[1]
}
func main() int ensures result==0 {return shift(0,true,0,1)}`
	build := func(src string) *ir.Program {
		l, err := modules.LoadWithSources("main.tx", map[string]string{"main.tx": src})
		if err != nil {
			t.Fatal(err)
		}
		info, err := types.Check(l.Program)
		if err != nil {
			t.Fatal(err)
		}
		p, err := ir.Build(l.Program, info)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	p := build(source)
	proof, err := Generate(p, "src")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range [][2]string{{"view[0]=n", "view[2]=n"}, {"copy[1]", "a[1]"}, {"delta<=1", "delta<=256"}, {"delta>=0", "scale>=0"}, {"a[1:3]", "a[2:1]"}} {
		if _, err := Generate(build(strings.Replace(source, tc[0], tc[1], 1)), "src"); err == nil {
			t.Fatalf("accepted %v", tc)
		}
	}
	rows := proof.Functions["shift"]
	rows[0].Extra[1]++
	if _, err = Check(p, "src", proof); err == nil {
		t.Fatal("forged coordinate")
	}
	rows[0].Extra[1]--
	proof.Functions["shift"] = rows[:len(rows)-1]
	if _, err = Check(p, "src", proof); err == nil {
		t.Fatal("missing last combination")
	}
}
