// Command lean-scorebook is a proof experiment for one Trux function.
// See docs/CORRECTNESS.md for its assumptions and how to reproduce it.
package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
	"github.com/claudioscheer/trux/internal/modules"
	"github.com/claudioscheer/trux/internal/types"
)

// Only the function body comes from the candidate. The theorem stays fixed.
const proof = `def capScore (x : Int) : Int :=
  %s

theorem capScore_correct (x : Int) :
    capScore x = min 100 (max 0 x) := by
  unfold capScore
  split
  · omega
  · split <;> omega

#print axioms capScore_correct
`

func main() {
	log.SetFlags(0)
	if len(os.Args) != 2 {
		log.Fatal("usage: lean-scorebook <scorebook directory>")
	}
	dir, err := filepath.Abs(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	loaded, err := modules.Load(filepath.Join(dir, "main.tx"))
	if err != nil {
		log.Fatal(err)
	}
	info, err := types.Check(loaded.Program)
	if err != nil {
		log.Fatal(err)
	}
	program, err := ir.Build(loaded.Program, info)
	if err != nil {
		log.Fatal(err)
	}

	// Pin the current resolved symbol and source file. A change in module
	// numbering requires review, even when the function itself is unchanged.
	var target *ir.Func
	for _, f := range program.Functions {
		if f.Name == "__trux_mod_1_capScore" {
			if target != nil || f.Pos.File != filepath.Join(dir, "scores.tx") {
				log.Fatal("unexpected capScore identity")
			}
			target = f
		}
	}
	if target == nil || target.Kernel || len(target.Params) != 1 ||
		target.Params[0].Type != ast.IntType || target.Params[0].Mutable ||
		target.ReturnType != ast.IntType || len(target.Body) != 3 {
		log.Fatal("expected capScore(int) int with two guards and a final return")
	}
	param := target.Params[0].Name
	var body strings.Builder
	for _, stmt := range target.Body[:2] {
		guard, ok := stmt.(*ir.IfStmt)
		if !ok || len(guard.Then) != 1 || len(guard.Else) != 0 {
			log.Fatal("expected a single return under each guard")
		}
		cmp, ok := guard.Condition.(*ir.BinaryExpr)
		if !ok || (cmp.Operator != ">" && cmp.Operator != "<") {
			log.Fatal("expected a strict comparison")
		}
		fmt.Fprintf(&body, "if %s %s %s then %s else\n  ",
			operand(cmp.Left, param), cmp.Operator, operand(cmp.Right, param),
			result(guard.Then[0], param))
	}
	body.WriteString(result(target.Body[2], param))
	source := fmt.Sprintf(proof, body.String())
	fmt.Print(source)
	cmd := exec.Command("lean", "-DwarningAsError=true", "--stdin")
	cmd.Stdin = strings.NewReader(source)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		log.Fatal(err)
	}
}

func result(stmt ir.Stmt, param string) string {
	ret, ok := stmt.(*ir.ReturnStmt)
	if !ok || len(ret.Values) != 1 {
		log.Fatal("expected a scalar return")
	}
	return operand(ret.Values[0], param)
}

// Never interpolate source identifiers or arbitrary literal text into Lean.
func operand(expr ir.Expr, param string) string {
	switch v := expr.(type) {
	case *ir.IdentExpr:
		if v.Name == param && v.Local == nil {
			return "x"
		}
	case *ir.IntLiteral:
		n, err := strconv.ParseInt(v.Value, 10, 64)
		if err == nil && n >= 0 && strconv.FormatInt(n, 10) == v.Value {
			return v.Value
		}
	}
	log.Fatalf("expected the parameter or a canonical nonnegative int literal, got %T", expr)
	return ""
}
