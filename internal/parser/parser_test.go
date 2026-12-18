package parser

import (
	"os"
	"strings"
	"testing"

	"github.com/claudioscheer/trux/internal/ast"
)

func TestParsesHelloExample(t *testing.T) {
	src, err := os.ReadFile("../../examples/hello.tx")
	if err != nil {
		t.Fatal(err)
	}

	program, err := Parse(string(src))
	if err != nil {
		t.Fatal(err)
	}

	if program.PackageName != "main" {
		t.Fatalf("package = %q, want %q", program.PackageName, "main")
	}
	if len(program.Functions) != 2 {
		t.Fatalf("function count = %d, want 2", len(program.Functions))
	}

	add := program.Functions[0]
	if add.Name != "add" {
		t.Fatalf("first function = %q, want %q", add.Name, "add")
	}
	if add.ReturnType != ast.IntType {
		t.Fatalf("add return type = %q, want %q", add.ReturnType, ast.IntType)
	}
	wantParams := []ast.Param{
		{Name: "a", Type: ast.IntType},
		{Name: "b", Type: ast.IntType},
	}
	if len(add.Params) != len(wantParams) {
		t.Fatalf("param count = %d, want %d", len(add.Params), len(wantParams))
	}
	for i := range wantParams {
		if add.Params[i].Name != wantParams[i].Name || !ast.TypeEqual(add.Params[i].Type, wantParams[i].Type) {
			t.Fatalf("param %d = %#v, want %#v", i, add.Params[i], wantParams[i])
		}
	}
}

func TestParsesImportsAndPublicFunctions(t *testing.T) {
	program := mustParse(t, `package main
import "math.tx"
import "text/format.tx"

pub func add(a int, b int) int {
    return a + b
}

func main() int {
    return add(1, 2)
}`)

	if len(program.Imports) != 2 {
		t.Fatalf("import count = %d, want 2", len(program.Imports))
	}
	if program.Imports[0].Path != "math.tx" {
		t.Fatalf("first import = %q, want math.tx", program.Imports[0].Path)
	}
	if program.Imports[1].Path != "text/format.tx" {
		t.Fatalf("second import = %q, want text/format.tx", program.Imports[1].Path)
	}
	if len(program.Functions) != 2 {
		t.Fatalf("function count = %d, want 2", len(program.Functions))
	}
	if !program.Functions[0].Public {
		t.Fatal("first function should be public")
	}
	if program.Functions[1].Public {
		t.Fatal("main function should be private")
	}
}

func TestParsesMutableParameters(t *testing.T) {
	program := mustParse(t, `package main
func push(mut xs list[int], value int) int {
    append(xs, value)
    return len(xs)
}

func main() int {
    return 0
}`)

	push := program.Functions[0]
	if len(push.Params) != 2 {
		t.Fatalf("param count = %d, want 2", len(push.Params))
	}
	if !push.Params[0].Mutable {
		t.Fatalf("first param = %#v, want mutable", push.Params[0])
	}
	if push.Params[0].Name != "xs" || !ast.TypeEqual(push.Params[0].Type, &ast.ListType{Elem: ast.IntType}) {
		t.Fatalf("first param = %#v, want mut xs list[int]", push.Params[0])
	}
	if push.Params[1].Mutable {
		t.Fatalf("second param = %#v, want non-mutable", push.Params[1])
	}
}

func TestRejectsImportAfterFunctionDeclaration(t *testing.T) {
	_, err := Parse(`package main
func main() int {
    return 0
}
import "late.tx"`)
	if err == nil {
		t.Fatal("expected error")
	}

	if !strings.Contains(err.Error(), "imports must appear after package and before functions") {
		t.Fatalf("error = %q, want import placement error", err.Error())
	}
}

func TestParsesLetWithCallExpression(t *testing.T) {
	program := mustParse(t, `package main
func main() int {
    let x int = add(1, 2)
}`)

	mainFn := program.Functions[0]
	if len(mainFn.Body.Statements) != 1 {
		t.Fatalf("statement count = %d, want 1", len(mainFn.Body.Statements))
	}

	stmt, ok := mainFn.Body.Statements[0].(*ast.LetStmt)
	if !ok {
		t.Fatalf("statement = %T, want ast.LetStmt", mainFn.Body.Statements[0])
	}
	if stmt.Name != "x" || stmt.Type != ast.IntType {
		t.Fatalf("let statement = %#v, want name x and int type", stmt)
	}

	call, ok := stmt.Value.(*ast.CallExpr)
	if !ok {
		t.Fatalf("let value = %T, want ast.CallExpr", stmt.Value)
	}
	if call.Callee != "add" {
		t.Fatalf("callee = %q, want %q", call.Callee, "add")
	}
	if len(call.Args) != 2 {
		t.Fatalf("arg count = %d, want 2", len(call.Args))
	}
}

func TestParsesQualifiedCallExpression(t *testing.T) {
	program := mustParse(t, `package main
import "math.tx"

func main() int {
    let x int = math.add(1, 2)
}`)

	mainFn := program.Functions[0]
	stmt := mainFn.Body.Statements[0].(*ast.LetStmt)
	call, ok := stmt.Value.(*ast.CallExpr)
	if !ok {
		t.Fatalf("let value = %T, want ast.CallExpr", stmt.Value)
	}
	if call.Package != "math" || call.Callee != "add" {
		t.Fatalf("call = %s.%s, want math.add", call.Package, call.Callee)
	}
	if call.SourceName() != "math.add" {
		t.Fatalf("source name = %q, want math.add", call.SourceName())
	}
}

func TestParsesBinaryOperatorPrecedence(t *testing.T) {
	program := mustParse(t, `package main
func main() int {
    return a + b * 2
}`)

	stmt := program.Functions[0].Body.Statements[0].(*ast.ReturnStmt)
	expr, ok := stmt.Value.(*ast.BinaryExpr)
	if !ok {
		t.Fatalf("return value = %T, want ast.BinaryExpr", stmt.Value)
	}
	if expr.Operator != "+" {
		t.Fatalf("root operator = %q, want +", expr.Operator)
	}

	right, ok := expr.Right.(*ast.BinaryExpr)
	if !ok {
		t.Fatalf("right expression = %T, want ast.BinaryExpr", expr.Right)
	}
	if right.Operator != "*" {
		t.Fatalf("right operator = %q, want *", right.Operator)
	}
}

func TestParsesPrimitiveTypesAndLiterals(t *testing.T) {
	program := mustParse(t, `package main
func label() string {
    return "trux"
}

func ready() bool {
    return true
}

func main() int {
    let name string = label()
    let ok bool = false
    print(name)
    print(ok)
    return 0
}`)

	label := program.Functions[0]
	if label.ReturnType != ast.StringType {
		t.Fatalf("label return type = %q, want %q", label.ReturnType, ast.StringType)
	}
	stringReturn := label.Body.Statements[0].(*ast.ReturnStmt)
	stringLiteral, ok := stringReturn.Value.(*ast.StringLiteral)
	if !ok || stringLiteral.Value != "trux" {
		t.Fatalf("label return = %#v, want string literal trux", stringReturn.Value)
	}

	ready := program.Functions[1]
	if ready.ReturnType != ast.BoolType {
		t.Fatalf("ready return type = %q, want %q", ready.ReturnType, ast.BoolType)
	}
	boolReturn := ready.Body.Statements[0].(*ast.ReturnStmt)
	boolLiteral, ok := boolReturn.Value.(*ast.BoolLiteral)
	if !ok || !boolLiteral.Value {
		t.Fatalf("ready return = %#v, want true bool literal", boolReturn.Value)
	}

	mainFn := program.Functions[2]
	nameLet := mainFn.Body.Statements[0].(*ast.LetStmt)
	if nameLet.Type != ast.StringType {
		t.Fatalf("name type = %q, want %q", nameLet.Type, ast.StringType)
	}
	okLet := mainFn.Body.Statements[1].(*ast.LetStmt)
	if okLet.Type != ast.BoolType {
		t.Fatalf("ok type = %q, want %q", okLet.Type, ast.BoolType)
	}
}

func TestParsesControlFlowAssignmentFloatAndIn(t *testing.T) {
	program := mustParse(t, `package main
func main() int {
    let text string = "trux"
    let x float = 1.5
    if "ru" in text {
        x = x + 1.0
    } else {
        x = 0.0
    }
    for x >= 1.0 {
        x = x - 1.0
    }
    return 0
}`)

	mainFn := program.Functions[0]
	ifStmt, ok := mainFn.Body.Statements[2].(*ast.IfStmt)
	if !ok {
		t.Fatalf("statement = %T, want ast.IfStmt", mainFn.Body.Statements[2])
	}
	if _, ok := ifStmt.Condition.(*ast.BinaryExpr); !ok {
		t.Fatalf("if condition = %T, want ast.BinaryExpr", ifStmt.Condition)
	}
	if len(ifStmt.Then.Statements) != 1 || len(ifStmt.Else.Statements) != 1 {
		t.Fatalf("if branches = %#v/%#v, want one statement each", ifStmt.Then, ifStmt.Else)
	}
	if _, ok := ifStmt.Then.Statements[0].(*ast.AssignStmt); !ok {
		t.Fatalf("then statement = %T, want ast.AssignStmt", ifStmt.Then.Statements[0])
	}

	forStmt, ok := mainFn.Body.Statements[3].(*ast.ForStmt)
	if !ok {
		t.Fatalf("statement = %T, want ast.ForStmt", mainFn.Body.Statements[3])
	}
	if _, ok := forStmt.Condition.(*ast.BinaryExpr); !ok {
		t.Fatalf("for condition = %T, want ast.BinaryExpr", forStmt.Condition)
	}
}

func TestParsesForForms(t *testing.T) {
	program := mustParse(t, `package main
func main() int {
    let sum int = 0
    for {
        sum = sum + 1
    }
    for sum < 10 {
        sum = sum + 1
    }
    for let i int = 0; i < 10; i = i + 1 {
        sum = sum + i
    }
    return sum
}`)

	mainFn := program.Functions[0]

	infiniteStmt, ok := mainFn.Body.Statements[1].(*ast.ForStmt)
	if !ok {
		t.Fatalf("statement = %T, want ast.ForStmt", mainFn.Body.Statements[1])
	}
	if infiniteStmt.Init != nil || infiniteStmt.Condition != nil || infiniteStmt.Post != nil {
		t.Fatalf("infinite for = %#v, want empty header", infiniteStmt)
	}

	conditionStmt, ok := mainFn.Body.Statements[2].(*ast.ForStmt)
	if !ok {
		t.Fatalf("statement = %T, want ast.ForStmt", mainFn.Body.Statements[2])
	}
	if conditionStmt.Init != nil || conditionStmt.Post != nil {
		t.Fatalf("condition for init/post = %#v/%#v, want nil", conditionStmt.Init, conditionStmt.Post)
	}
	if _, ok := conditionStmt.Condition.(*ast.BinaryExpr); !ok {
		t.Fatalf("condition for condition = %T, want ast.BinaryExpr", conditionStmt.Condition)
	}

	cStyleStmt, ok := mainFn.Body.Statements[3].(*ast.ForStmt)
	if !ok {
		t.Fatalf("statement = %T, want ast.ForStmt", mainFn.Body.Statements[3])
	}
	if _, ok := cStyleStmt.Init.(*ast.LetStmt); !ok {
		t.Fatalf("c-style for init = %T, want ast.LetStmt", cStyleStmt.Init)
	}
	if _, ok := cStyleStmt.Condition.(*ast.BinaryExpr); !ok {
		t.Fatalf("c-style for condition = %T, want ast.BinaryExpr", cStyleStmt.Condition)
	}
	if _, ok := cStyleStmt.Post.(*ast.AssignStmt); !ok {
		t.Fatalf("c-style for post = %T, want ast.AssignStmt", cStyleStmt.Post)
	}
}

func TestParsesForHeaderEdges(t *testing.T) {
	program := mustParse(t, `package main
func main() int {
    let i int = 0
    for ; i < 3; i = i + 1 {
        print(i)
    }
    for let n int = 0; n < 3; {
        i = i + 1
    }
    return i
}`)

	mainFn := program.Functions[0]
	emptyInit, ok := mainFn.Body.Statements[1].(*ast.ForStmt)
	if !ok || emptyInit.Init != nil || emptyInit.Condition == nil || emptyInit.Post == nil {
		t.Fatalf("empty init for = %#v", emptyInit)
	}
	emptyPost, ok := mainFn.Body.Statements[2].(*ast.ForStmt)
	if !ok || emptyPost.Init == nil || emptyPost.Condition == nil || emptyPost.Post != nil {
		t.Fatalf("empty post for = %#v", emptyPost)
	}
}

func TestParsesTrailingCommaInParameterList(t *testing.T) {
	program := mustParse(t, `package main
func push(mut xs list[int], value int,) int {
    return value
}

func main() int {
    return 0
}`)

	params := program.Functions[0].Params
	if len(params) != 2 || params[0].Name != "xs" || !params[0].Mutable || params[1].Name != "value" {
		t.Fatalf("params = %#v, want xs and value", params)
	}
}

func TestParsesLogicalPrecedence(t *testing.T) {
	program := mustParse(t, `package main
func main() int {
    let flag bool = 1 == 1 && 2 == 2 || 3 == 4
    return 0
}`)

	root := program.Functions[0].Body.Statements[0].(*ast.LetStmt).Value.(*ast.BinaryExpr)
	if root.Operator != "||" {
		t.Fatalf("root operator = %q, want ||", root.Operator)
	}
	left := root.Left.(*ast.BinaryExpr)
	if left.Operator != "&&" {
		t.Fatalf("left operator = %q, want &&", left.Operator)
	}
	if _, ok := left.Left.(*ast.BinaryExpr); !ok {
		t.Fatalf("comparison = %T, want binary", left.Left)
	}
	if _, ok := left.Right.(*ast.BinaryExpr); !ok {
		t.Fatalf("comparison = %T, want binary", left.Right)
	}
}

func TestParsesRemainderPrecedence(t *testing.T) {
	program := mustParse(t, `package main
func main() int {
    let n int = 10 % 3 * 2
    return n
}`)

	expr := program.Functions[0].Body.Statements[0].(*ast.LetStmt).Value.(*ast.BinaryExpr)
	if expr.Operator != "*" {
		t.Fatalf("root operator = %q, want *", expr.Operator)
	}
	left, ok := expr.Left.(*ast.BinaryExpr)
	if !ok || left.Operator != "%" {
		t.Fatalf("left = %#v, want remainder", expr.Left)
	}
}

func TestParsesPrefixOperators(t *testing.T) {
	program := mustParse(t, `package main
func main() int {
    let n int = -1
    let f float = -1.5
    let flag bool = !false
    let grouped bool = !(n == 0)
    return 0
}`)

	mainFn := program.Functions[0]
	n := mainFn.Body.Statements[0].(*ast.LetStmt).Value.(*ast.UnaryExpr)
	if n.Operator != "-" {
		t.Fatalf("int operator = %q, want -", n.Operator)
	}
	f := mainFn.Body.Statements[1].(*ast.LetStmt).Value.(*ast.UnaryExpr)
	if f.Operator != "-" {
		t.Fatalf("float operator = %q, want -", f.Operator)
	}
	flag := mainFn.Body.Statements[2].(*ast.LetStmt).Value.(*ast.UnaryExpr)
	if flag.Operator != "!" {
		t.Fatalf("bool operator = %q, want !", flag.Operator)
	}
	grouped := mainFn.Body.Statements[3].(*ast.LetStmt).Value.(*ast.UnaryExpr)
	if grouped.Operator != "!" {
		t.Fatalf("grouped operator = %q, want !", grouped.Operator)
	}
	if _, ok := grouped.Operand.(*ast.BinaryExpr); !ok {
		t.Fatalf("grouped operand = %T, want comparison", grouped.Operand)
	}
}

func TestParsesTrailingCommaInExpressionList(t *testing.T) {
	program := mustParse(t, `package main
func main() int {
    let xs [3]int = [3]int{1, 2, 3,}
    print(xs[0], xs[1],)
    return 0
}`)

	letStmt := program.Functions[0].Body.Statements[0].(*ast.LetStmt)
	literal := letStmt.Value.(*ast.ArrayLiteral)
	if len(literal.Elements) != 3 {
		t.Fatalf("element count = %d, want 3", len(literal.Elements))
	}
}

func TestParsesElseIfAsNestedElseBlock(t *testing.T) {
	program := mustParse(t, `package main
func main() int {
    let x int = 2
    if x > 2 {
        print("big")
    } else if x == 2 {
        print("exact")
    } else {
        print("small")
    }
    return 0
}`)

	mainFn := program.Functions[0]
	ifStmt, ok := mainFn.Body.Statements[1].(*ast.IfStmt)
	if !ok {
		t.Fatalf("statement = %T, want ast.IfStmt", mainFn.Body.Statements[1])
	}
	if ifStmt.Else == nil || len(ifStmt.Else.Statements) != 1 {
		t.Fatalf("else block = %#v, want one nested if statement", ifStmt.Else)
	}
	elseIf, ok := ifStmt.Else.Statements[0].(*ast.IfStmt)
	if !ok {
		t.Fatalf("else statement = %T, want ast.IfStmt", ifStmt.Else.Statements[0])
	}
	if elseIf.Else == nil || len(elseIf.Else.Statements) != 1 {
		t.Fatalf("nested else block = %#v, want final else statement", elseIf.Else)
	}
}

func TestRejectsSameLineBareIfAfterBlock(t *testing.T) {
	_, err := Parse(`package main
func main() int {
    if true {
        print("one")
    } if true {
        print("two")
    }
    return 0
}`)
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), `unexpected "if" after block on the same line`) {
		t.Fatalf("error = %q, want same-line if error", err.Error())
	}
}

func TestRejectsLetInForPost(t *testing.T) {
	_, err := Parse(`package main
func main() int {
    for let i int = 0; i < 10; let next int = i + 1 {
        print(i)
    }
    return 0
}`)
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "for post statement cannot be let") {
		t.Fatalf("error = %q, want for post statement error", err.Error())
	}
}

func TestAllowsNextLineIfAfterBlock(t *testing.T) {
	program := mustParse(t, `package main
func main() int {
    if true {
        print("one")
    }
    if true {
        print("two")
    }
    return 0
}`)

	mainFn := program.Functions[0]
	if len(mainFn.Body.Statements) != 3 {
		t.Fatalf("statement count = %d, want 3", len(mainFn.Body.Statements))
	}
	if _, ok := mainFn.Body.Statements[0].(*ast.IfStmt); !ok {
		t.Fatalf("first statement = %T, want ast.IfStmt", mainFn.Body.Statements[0])
	}
	if _, ok := mainFn.Body.Statements[1].(*ast.IfStmt); !ok {
		t.Fatalf("second statement = %T, want ast.IfStmt", mainFn.Body.Statements[1])
	}
}

func TestRejectsElseElif(t *testing.T) {
	_, err := Parse(`package main
func main() int {
    if true {
        print("one")
    } else elif true {
        print("two")
    }
    return 0
}`)
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), `expected "{", got "elif"`) {
		t.Fatalf("error = %q, want elif to remain unsupported", err.Error())
	}
}

func TestParsesCollections(t *testing.T) {
	program := mustParse(t, `package main
func head(xs []int) int {
    return xs[0]
}

func main() int {
    let xs [3]int = [3]int{1, 2, 3}
    let ys []int = xs[1:]
    let zs list[int] = list[int]{head(ys), xs[:2][1]}
    let made []int = make([]int, len(xs))
    xs[0] = head(made)
    append(zs, xs[0])
    return head(ys)
}`)

	head := program.Functions[0]
	if !ast.TypeEqual(head.Params[0].Type, &ast.SliceType{Elem: ast.IntType}) {
		t.Fatalf("head param type = %s, want []int", head.Params[0].Type)
	}

	mainFn := program.Functions[1]
	arrayLet := mainFn.Body.Statements[0].(*ast.LetStmt)
	if !ast.TypeEqual(arrayLet.Type, &ast.ArrayType{Length: 3, Elem: ast.IntType}) {
		t.Fatalf("array let type = %s, want [3]int", arrayLet.Type)
	}
	if _, ok := arrayLet.Value.(*ast.ArrayLiteral); !ok {
		t.Fatalf("array let value = %T, want ast.ArrayLiteral", arrayLet.Value)
	}

	sliceLet := mainFn.Body.Statements[1].(*ast.LetStmt)
	if !ast.TypeEqual(sliceLet.Type, &ast.SliceType{Elem: ast.IntType}) {
		t.Fatalf("slice let type = %s, want []int", sliceLet.Type)
	}
	if _, ok := sliceLet.Value.(*ast.SliceExpr); !ok {
		t.Fatalf("slice let value = %T, want ast.SliceExpr", sliceLet.Value)
	}

	listLet := mainFn.Body.Statements[2].(*ast.LetStmt)
	if !ast.TypeEqual(listLet.Type, &ast.ListType{Elem: ast.IntType}) {
		t.Fatalf("list let type = %s, want list[int]", listLet.Type)
	}
	if _, ok := listLet.Value.(*ast.ListLiteral); !ok {
		t.Fatalf("list let value = %T, want ast.ListLiteral", listLet.Value)
	}

	makeLet := mainFn.Body.Statements[3].(*ast.LetStmt)
	if _, ok := makeLet.Value.(*ast.MakeExpr); !ok {
		t.Fatalf("make let value = %T, want ast.MakeExpr", makeLet.Value)
	}
	if _, ok := mainFn.Body.Statements[4].(*ast.IndexAssignStmt); !ok {
		t.Fatalf("statement = %T, want ast.IndexAssignStmt", mainFn.Body.Statements[4])
	}
	appendStmt := mainFn.Body.Statements[5].(*ast.ExprStmt)
	if call, ok := appendStmt.Expr.(*ast.CallExpr); !ok || call.Callee != "append" {
		t.Fatalf("append statement = %#v, want append call", appendStmt.Expr)
	}
}

func TestReportsSyntaxErrorWithExpectedActualAndPosition(t *testing.T) {
	_, err := Parse(`package main
func main( int {
    return 0
}`)
	if err == nil {
		t.Fatal("expected error")
	}

	want := `parse error at 2:12: expected IDENT, got "int"`
	if err.Error() != want {
		t.Fatalf("error = %q, want %q", err.Error(), want)
	}
}

func TestReportsIllegalTokenAsLexError(t *testing.T) {
	_, err := Parse("@")
	if err == nil {
		t.Fatal("expected error")
	}

	if !strings.Contains(err.Error(), `lex error: illegal character "@"`) {
		t.Fatalf("error = %q, want lex error", err.Error())
	}
}

func TestReportsStringLexErrors(t *testing.T) {
	_, err := Parse(`package main
func main() int {
    print("bad\x")
    return 0
}`)
	if err == nil {
		t.Fatal("expected error")
	}

	if !strings.Contains(err.Error(), `unknown escape \x`) {
		t.Fatalf("error = %q, want unknown escape", err.Error())
	}
}

func mustParse(t *testing.T, src string) *ast.Program {
	t.Helper()

	program, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}

	return program
}

func TestParseMultiReturnAndError(t *testing.T) {
	src := `package main

func divide(a int, b int) (int, error) {
    if b == 0 {
        return 0, nil
    }
    return a / b, nil
}

func main() int {
    let result int, err error = divide(10, 2)
    let _, err2 error = divide(5, 0)
    result, err = divide(20, 4)
    _, err = divide(1, 0)
    return 0
}
`
	program, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}

	if len(program.Functions) != 2 {
		t.Fatalf("got %d functions, want 2", len(program.Functions))
	}
	divFn := program.Functions[0]
	tuple, ok := divFn.ReturnType.(*ast.TupleType)
	if !ok || len(tuple.Types) != 2 {
		t.Fatalf("expected *ast.TupleType with 2 types, got %#v", divFn.ReturnType)
	}
	if tuple.Types[0] != ast.IntType || tuple.Types[1] != ast.ErrorType {
		t.Fatalf("unexpected tuple types: %v", tuple.Types)
	}

	mainFn := program.Functions[1]
	let1, ok := mainFn.Body.Statements[0].(*ast.LetStmt)
	if !ok || len(let1.Bindings) != 2 {
		t.Fatalf("expected let with 2 bindings, got %#v", mainFn.Body.Statements[0])
	}
	if let1.Bindings[0].Name != "result" || let1.Bindings[0].Type != ast.IntType {
		t.Errorf("binding 0 mismatch: %#v", let1.Bindings[0])
	}
	if let1.Bindings[1].Name != "err" || let1.Bindings[1].Type != ast.ErrorType {
		t.Errorf("binding 1 mismatch: %#v", let1.Bindings[1])
	}

	let2, ok := mainFn.Body.Statements[1].(*ast.LetStmt)
	if !ok || len(let2.Bindings) != 2 {
		t.Fatalf("expected let with 2 bindings, got %#v", mainFn.Body.Statements[1])
	}
	if let2.Bindings[0].Name != "_" {
		t.Errorf("binding 0 name want _, got %q", let2.Bindings[0].Name)
	}
}

func TestParseStructsPointersAndMaps(t *testing.T) {
	src := `package main

pub type Point struct {
    x int
    y int
}

type Node struct {
    val int, next *Node
}

func main() int {
    let p Point = Point{x: 1, y: 2}
    let ptr *Point = &p
    let heap *Point = new(Point)
    let heapLit *Point = &Point{x: 3}
    *heap = Point{}
    ptr.x = 10
    let m map[string]int = map[string]int{"a": ptr.x, "b": (*heap).y}
    let m2 map[*Point]bool = make(map[*Point]bool)
    let m3 map[int]string = make(map[int]string, 8)
    let v int, ok bool = m["a"]
    return v
}
`
	program := mustParse(t, src)
	if len(program.Structs) != 2 {
		t.Fatalf("struct count = %d, want 2", len(program.Structs))
	}
	if !program.Structs[0].Public || program.Structs[0].Name != "Point" || len(program.Structs[0].Fields) != 2 {
		t.Fatalf("struct 0 = %#v", program.Structs[0])
	}
	if program.Structs[1].Public || program.Structs[1].Name != "Node" || len(program.Structs[1].Fields) != 2 {
		t.Fatalf("struct 1 = %#v", program.Structs[1])
	}
	if !ast.TypeEqual(program.Structs[1].Fields[1].Type, &ast.PointerType{Elem: &ast.StructType{Name: "Node"}}) {
		t.Fatalf("next field type = %#v", program.Structs[1].Fields[1].Type)
	}

	stmts := program.Functions[0].Body.Statements
	if _, ok := stmts[0].(*ast.LetStmt).Value.(*ast.StructLiteral); !ok {
		t.Fatalf("stmt 0 value = %T, want *ast.StructLiteral", stmts[0].(*ast.LetStmt).Value)
	}
	if u, ok := stmts[1].(*ast.LetStmt).Value.(*ast.UnaryExpr); !ok || u.Operator != "&" {
		t.Fatalf("stmt 1 value = %#v, want &p", stmts[1].(*ast.LetStmt).Value)
	}
	if _, ok := stmts[2].(*ast.LetStmt).Value.(*ast.NewExpr); !ok {
		t.Fatalf("stmt 2 value = %T, want *ast.NewExpr", stmts[2].(*ast.LetStmt).Value)
	}
	if _, ok := stmts[4].(*ast.DerefAssignStmt); !ok {
		t.Fatalf("stmt 4 = %T, want *ast.DerefAssignStmt", stmts[4])
	}
	if _, ok := stmts[5].(*ast.FieldAssignStmt); !ok {
		t.Fatalf("stmt 5 = %T, want *ast.FieldAssignStmt", stmts[5])
	}
	if _, ok := stmts[6].(*ast.LetStmt).Value.(*ast.MapLiteral); !ok {
		t.Fatalf("stmt 6 value = %T, want *ast.MapLiteral", stmts[6].(*ast.LetStmt).Value)
	}
}

func TestDecimalIntegerLiteral(t *testing.T) {
	for input, want := range map[string]string{
		"010":                   "10",
		"00008":                 "8",
		"000":                   "0",
		"9223372036854775807":   "9223372036854775807",
		"-09223372036854775808": "-9223372036854775808",
	} {
		program := mustParse(t, "package main\nfunc main() int { return "+input+" }")
		expr := program.Functions[0].Body.Statements[0].(*ast.ReturnStmt).Value
		lit, ok := expr.(*ast.IntLiteral)
		if !ok || lit.Value != want {
			t.Errorf("parsed %q as %#v, want integer %s", input, expr, want)
		}
	}
}

func TestRejectsIntegerLiteralOutsideSignedRange(t *testing.T) {
	for _, input := range []string{"9223372036854775808", "-9223372036854775809", "18446744073709551616"} {
		_, err := Parse("package main\nfunc main() int { return " + input + " }")
		if err == nil || !strings.Contains(err.Error(), "integer literal out of range") {
			t.Errorf("input %s, got %v, want integer range error", input, err)
		}
	}
}
