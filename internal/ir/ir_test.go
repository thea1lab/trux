package ir

import (
	"path/filepath"
	"testing"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/modules"
	"github.com/claudioscheer/trux/internal/parser"
	semtypes "github.com/claudioscheer/trux/internal/types"
)

func TestBuildCreatesTypedIRForIntegerProgram(t *testing.T) {
	program := mustParse(t, `package main
func add(a int, b int) int {
    return a + b
}

func main() int {
    let x int = add(1, 2)
    print(x)
    return 0
}`)
	info, err := semtypes.Check(program)
	if err != nil {
		t.Fatal(err)
	}

	irProgram, err := Build(program, info)
	if err != nil {
		t.Fatal(err)
	}

	if irProgram.PackageName != "main" {
		t.Fatalf("package = %q, want main", irProgram.PackageName)
	}
	if len(irProgram.Functions) != 2 {
		t.Fatalf("function count = %d, want 2", len(irProgram.Functions))
	}

	add := irProgram.Functions[0]
	if add.Name != "add" || add.ReturnType != ast.IntType {
		t.Fatalf("add function = %#v, want int-returning add", add)
	}
	returnStmt := add.Body[0].(*ReturnStmt)
	binary := returnStmt.Value.(*BinaryExpr)
	if binary.Operator != "+" || binary.Type() != ast.IntType {
		t.Fatalf("binary = %#v, want typed + expression", binary)
	}

	mainFn := irProgram.Functions[1]
	letStmt := mainFn.Body[0].(*LetStmt)
	call := letStmt.Value.(*CallExpr)
	if letStmt.Name != "x" || letStmt.Type != ast.IntType {
		t.Fatalf("let = %#v, want x int", letStmt)
	}
	if call.Callee != "add" || call.Type() != ast.IntType {
		t.Fatalf("call = %#v, want resolved int add call", call)
	}

	printStmt := mainFn.Body[1].(*PrintStmt)
	if !sameTypes(printStmt.Types, []ast.Type{ast.IntType}) {
		t.Fatalf("print types = %q, want %q", printStmt.Types, []ast.Type{ast.IntType})
	}
	if len(printStmt.Args) != 1 || printStmt.Args[0].Type() != ast.IntType {
		t.Fatalf("print args = %#v, want one int arg", printStmt.Args)
	}
}

func TestBuildCreatesTypedIRForAssert(t *testing.T) {
	program := mustParse(t, `package main
func main() int {
    let x int = 1
    assert(x > 0, "x must be positive")
    return x
}`)
	info, err := semtypes.Check(program)
	if err != nil {
		t.Fatal(err)
	}

	irProgram, err := Build(program, info)
	if err != nil {
		t.Fatal(err)
	}

	mainFn := irProgram.Functions[0]
	assertStmt, ok := mainFn.Body[1].(*AssertStmt)
	if !ok {
		t.Fatalf("second statement = %T, want AssertStmt", mainFn.Body[1])
	}
	if !ast.TypeEqual(assertStmt.Condition.Type(), ast.BoolType) {
		t.Fatalf("assert condition type = %s, want bool", assertStmt.Condition.Type())
	}
	if !ast.TypeEqual(assertStmt.Message.Type(), ast.StringType) {
		t.Fatalf("assert message type = %s, want string", assertStmt.Message.Type())
	}
}

func TestBuildCreatesTypedIRForPrimitiveProgram(t *testing.T) {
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
    print(name, " ", 1)
    print(ok)
    return 0
}`)
	info, err := semtypes.Check(program)
	if err != nil {
		t.Fatal(err)
	}

	irProgram, err := Build(program, info)
	if err != nil {
		t.Fatal(err)
	}

	label := irProgram.Functions[0]
	if label.ReturnType != ast.StringType {
		t.Fatalf("label return type = %q, want %q", label.ReturnType, ast.StringType)
	}
	stringReturn := label.Body[0].(*ReturnStmt)
	stringLiteral := stringReturn.Value.(*StringLiteral)
	if stringLiteral.Value != "trux" || stringLiteral.Type() != ast.StringType {
		t.Fatalf("string literal = %#v, want typed trux", stringLiteral)
	}

	ready := irProgram.Functions[1]
	boolReturn := ready.Body[0].(*ReturnStmt)
	boolLiteral := boolReturn.Value.(*BoolLiteral)
	if !boolLiteral.Value || boolLiteral.Type() != ast.BoolType {
		t.Fatalf("bool literal = %#v, want typed true", boolLiteral)
	}

	mainFn := irProgram.Functions[2]
	nameLet := mainFn.Body[0].(*LetStmt)
	nameCall := nameLet.Value.(*CallExpr)
	if nameLet.Type != ast.StringType || nameCall.Type() != ast.StringType {
		t.Fatalf("name let/call = %#v/%#v, want string", nameLet, nameCall)
	}

	stringPrint := mainFn.Body[2].(*PrintStmt)
	if !sameTypes(stringPrint.Types, []ast.Type{ast.StringType, ast.StringType, ast.IntType}) {
		t.Fatalf("string print types = %q, want string string int", stringPrint.Types)
	}
	if len(stringPrint.Args) != 3 || stringPrint.Args[0].Type() != ast.StringType || stringPrint.Args[1].Type() != ast.StringType || stringPrint.Args[2].Type() != ast.IntType {
		t.Fatalf("string print args = %#v, want string string int", stringPrint.Args)
	}

	boolPrint := mainFn.Body[3].(*PrintStmt)
	if !sameTypes(boolPrint.Types, []ast.Type{ast.BoolType}) || len(boolPrint.Args) != 1 || boolPrint.Args[0].Type() != ast.BoolType {
		t.Fatalf("bool print = %#v, want bool print", boolPrint)
	}
}

func TestBuildPreservesMutableParameters(t *testing.T) {
	program := mustParse(t, `package main
func push(mut xs list[int], value int) int {
    append(xs, value)
    return len(xs)
}

func main() int {
    let xs list[int] = list[int]{}
    return push(xs, 1)
}`)
	info, err := semtypes.Check(program)
	if err != nil {
		t.Fatal(err)
	}

	irProgram, err := Build(program, info)
	if err != nil {
		t.Fatal(err)
	}

	push := irProgram.Functions[0]
	if len(push.Params) != 2 {
		t.Fatalf("param count = %d, want 2", len(push.Params))
	}
	if !push.Params[0].Mutable {
		t.Fatalf("first param = %#v, want mutable", push.Params[0])
	}
	if push.Params[1].Mutable {
		t.Fatalf("second param = %#v, want non-mutable", push.Params[1])
	}
}

func TestBuildCreatesTypedIRForControlFlowProgram(t *testing.T) {
	program := mustParse(t, `package main
func main() int {
    let text string = "trux"
    let x float = 1.5
    if "ru" in text {
        x = x + 1.0
    }
    for x > 0.0 {
        x = x - 1.0
    }
    print(x)
    return 0
}`)
	info, err := semtypes.Check(program)
	if err != nil {
		t.Fatal(err)
	}

	irProgram, err := Build(program, info)
	if err != nil {
		t.Fatal(err)
	}

	mainFn := irProgram.Functions[0]
	floatLet := mainFn.Body[1].(*LetStmt)
	if floatLet.Type != ast.FloatType || floatLet.Value.Type() != ast.FloatType {
		t.Fatalf("float let = %#v, want float", floatLet)
	}

	ifStmt := mainFn.Body[2].(*IfStmt)
	if ifStmt.Condition.Type() != ast.BoolType {
		t.Fatalf("if condition type = %q, want bool", ifStmt.Condition.Type())
	}
	if _, ok := ifStmt.Then[0].(*AssignStmt); !ok {
		t.Fatalf("then statement = %T, want AssignStmt", ifStmt.Then[0])
	}

	forStmt := mainFn.Body[3].(*ForStmt)
	if forStmt.Condition.Type() != ast.BoolType {
		t.Fatalf("for condition type = %q, want bool", forStmt.Condition.Type())
	}

	printStmt := mainFn.Body[4].(*PrintStmt)
	if !sameTypes(printStmt.Types, []ast.Type{ast.FloatType}) {
		t.Fatalf("print types = %q, want float", printStmt.Types)
	}
}

func TestBuildCreatesTypedIRForCStyleFor(t *testing.T) {
	program := mustParse(t, `package main
func main() int {
    let sum int = 0
    for let i int = 0; i < 3; i = i + 1 {
        sum = sum + i
    }
    return sum
}`)
	info, err := semtypes.Check(program)
	if err != nil {
		t.Fatal(err)
	}

	irProgram, err := Build(program, info)
	if err != nil {
		t.Fatal(err)
	}

	forStmt := irProgram.Functions[0].Body[1].(*ForStmt)
	if _, ok := forStmt.Init.(*LetStmt); !ok {
		t.Fatalf("for init = %T, want LetStmt", forStmt.Init)
	}
	if forStmt.Condition.Type() != ast.BoolType {
		t.Fatalf("for condition type = %q, want bool", forStmt.Condition.Type())
	}
	if _, ok := forStmt.Post.(*AssignStmt); !ok {
		t.Fatalf("for post = %T, want AssignStmt", forStmt.Post)
	}
}

func TestBuildCreatesTypedIRForStringConcatenation(t *testing.T) {
	program := mustParse(t, `package main
func main() int {
    let first string = "tru"
    let name string = first + "x"
    print(name)
    return 0
}`)
	info, err := semtypes.Check(program)
	if err != nil {
		t.Fatal(err)
	}

	irProgram, err := Build(program, info)
	if err != nil {
		t.Fatal(err)
	}

	mainFn := irProgram.Functions[0]
	nameLet := mainFn.Body[1].(*LetStmt)
	concat := nameLet.Value.(*BinaryExpr)
	if concat.Operator != "+" || concat.Type() != ast.StringType {
		t.Fatalf("concat = %#v, want typed string + expression", concat)
	}
}

func TestBuildCreatesTypedIRForCollections(t *testing.T) {
	program := mustParse(t, `package main
func main() int {
    let xs [2]int = [2]int{1, 2}
    let view []int = xs[:]
    view[1] = 4
    let items list[int] = list[int]{view[0]}
    append(items, view[1])
    let made []int = make([]int, len(items))
    made[0] = items[1]
	print(len(xs), " ", made[0])
    return 0
}`)
	info, err := semtypes.Check(program)
	if err != nil {
		t.Fatal(err)
	}

	irProgram, err := Build(program, info)
	if err != nil {
		t.Fatal(err)
	}

	mainFn := irProgram.Functions[0]
	arrayLet := mainFn.Body[0].(*LetStmt)
	if !ast.TypeEqual(arrayLet.Type, &ast.ArrayType{Length: 2, Elem: ast.IntType}) {
		t.Fatalf("array let type = %s, want [2]int", arrayLet.Type)
	}
	if _, ok := arrayLet.Value.(*ArrayLiteral); !ok {
		t.Fatalf("array let value = %T, want ArrayLiteral", arrayLet.Value)
	}
	if _, ok := mainFn.Body[2].(*IndexAssignStmt); !ok {
		t.Fatalf("third statement = %T, want IndexAssignStmt", mainFn.Body[2])
	}
	if _, ok := mainFn.Body[4].(*AppendStmt); !ok {
		t.Fatalf("append statement = %T, want AppendStmt", mainFn.Body[4])
	}
	makeLet := mainFn.Body[5].(*LetStmt)
	if _, ok := makeLet.Value.(*MakeExpr); !ok {
		t.Fatalf("make let value = %T, want MakeExpr", makeLet.Value)
	}
	printStmt := mainFn.Body[7].(*PrintStmt)
	if !sameTypes(printStmt.Types, []ast.Type{ast.IntType, ast.StringType, ast.IntType}) {
		t.Fatalf("print types = %q, want int string int", printStmt.Types)
	}
}

func TestBuildCreatesTypedIRForClone(t *testing.T) {
	program := mustParse(t, `package main
func main() int {
    let xs [2]int = [2]int{1, 2}
    let ys []int = clone(xs[:])
    print(ys[0])
    return 0
}`)
	info, err := semtypes.Check(program)
	if err != nil {
		t.Fatal(err)
	}

	irProgram, err := Build(program, info)
	if err != nil {
		t.Fatal(err)
	}

	mainFn := irProgram.Functions[0]
	cloneLet := mainFn.Body[1].(*LetStmt)
	cloneExpr, ok := cloneLet.Value.(*CloneExpr)
	if !ok {
		t.Fatalf("clone let value = %T, want CloneExpr", cloneLet.Value)
	}
	if !ast.TypeEqual(cloneExpr.Type(), &ast.SliceType{Elem: ast.IntType}) {
		t.Fatalf("clone type = %s, want []int", cloneExpr.Type())
	}
}

func TestBuildCreatesTypedIRForIO(t *testing.T) {
	program := mustLoadProgram(t, `package main
import "io"
import "csv"

func main() int {
    let line string = io.readLine()
    let count int = io.readInt()
    let text string, err1 error = io.readFile("input.txt")
    let err2 error = io.writeFile("out.txt", text + line)
    let err5 error = io.createDir("dir")
    let err6 error = io.remove("dir")
    let entries list[string], err7 error = io.readDir("dir")
    let ex bool = io.exists("dir")
    let isF bool = io.isFile("dir")
    let isD bool = io.isDir("dir")
    let cells list[string], err3 error = csv.read("in.csv", 2)
    let err4 error = csv.write("out.csv", cells, 2)
    print(line, " ", count, " ", len(cells), " ", len(entries), " ", ex, " ", isF, " ", isD)
    return 0
}`)
	info, err := semtypes.Check(program)
	if err != nil {
		t.Fatal(err)
	}

	irProgram, err := Build(program, info)
	if err != nil {
		t.Fatal(err)
	}

	mainFn := irProgram.Functions[0]
	if _, ok := mainFn.Body[0].(*LetStmt).Value.(*ReadLineExpr); !ok {
		t.Fatalf("line let value = %T, want ReadLineExpr", mainFn.Body[0].(*LetStmt).Value)
	}
	if _, ok := mainFn.Body[1].(*LetStmt).Value.(*ReadIntExpr); !ok {
		t.Fatalf("count let value = %T, want ReadIntExpr", mainFn.Body[1].(*LetStmt).Value)
	}
	if _, ok := mainFn.Body[2].(*LetStmt).Value.(*ReadFileExpr); !ok {
		t.Fatalf("text let value = %T, want ReadFileExpr", mainFn.Body[2].(*LetStmt).Value)
	}
	if _, ok := mainFn.Body[3].(*LetStmt).Value.(*WriteFileExpr); !ok {
		t.Fatalf("fourth statement = %T, want WriteFileExpr", mainFn.Body[3].(*LetStmt).Value)
	}
	if _, ok := mainFn.Body[4].(*LetStmt).Value.(*CreateDirExpr); !ok {
		t.Fatalf("createDir statement = %T, want CreateDirExpr", mainFn.Body[4].(*LetStmt).Value)
	}
	if _, ok := mainFn.Body[5].(*LetStmt).Value.(*RemoveExpr); !ok {
		t.Fatalf("remove statement = %T, want RemoveExpr", mainFn.Body[5].(*LetStmt).Value)
	}
	if _, ok := mainFn.Body[6].(*LetStmt).Value.(*ReadDirExpr); !ok {
		t.Fatalf("readDir statement = %T, want ReadDirExpr", mainFn.Body[6].(*LetStmt).Value)
	}
	if _, ok := mainFn.Body[7].(*LetStmt).Value.(*PathQueryExpr); !ok {
		t.Fatalf("exists statement = %T, want PathQueryExpr", mainFn.Body[7].(*LetStmt).Value)
	}
	if _, ok := mainFn.Body[8].(*LetStmt).Value.(*PathQueryExpr); !ok {
		t.Fatalf("isFile statement = %T, want PathQueryExpr", mainFn.Body[8].(*LetStmt).Value)
	}
	if _, ok := mainFn.Body[9].(*LetStmt).Value.(*PathQueryExpr); !ok {
		t.Fatalf("isDir statement = %T, want PathQueryExpr", mainFn.Body[9].(*LetStmt).Value)
	}
	readCsv := mainFn.Body[10].(*LetStmt).Value
	wantCsvType := &ast.TupleType{Types: []ast.Type{&ast.ListType{Elem: ast.StringType}, ast.ErrorType}}
	if !ast.TypeEqual(readCsv.Type(), wantCsvType) {
		t.Fatalf("readCsv type = %s, want (list[string], error)", readCsv.Type())
	}
	if _, ok := readCsv.(*ReadCSVExpr); !ok {
		t.Fatalf("cells let value = %T, want ReadCSVExpr", readCsv)
	}
	if _, ok := mainFn.Body[11].(*LetStmt).Value.(*WriteCSVExpr); !ok {
		t.Fatalf("twelfth statement = %T, want WriteCSVExpr", mainFn.Body[11].(*LetStmt).Value)
	}
}

func TestBuildCreatesTypedIRForImage(t *testing.T) {
	program := mustLoadProgram(t, `package main
import "image"

func main() int {
    let width int = image.width("in.ppm")
    let height int = image.height("in.ppm")
    let pixels []int, err1 error = image.readPpm("in.ppm")
    let err2 error = image.writePpm("out.ppm", pixels, width, height)
    return 0
}`)
	info, err := semtypes.Check(program)
	if err != nil {
		t.Fatal(err)
	}

	irProgram, err := Build(program, info)
	if err != nil {
		t.Fatal(err)
	}

	mainFn := irProgram.Functions[0]
	if _, ok := mainFn.Body[0].(*LetStmt).Value.(*ImageDimensionExpr); !ok {
		t.Fatalf("width let value = %T, want ImageDimensionExpr", mainFn.Body[0].(*LetStmt).Value)
	}
	if _, ok := mainFn.Body[1].(*LetStmt).Value.(*ImageDimensionExpr); !ok {
		t.Fatalf("height let value = %T, want ImageDimensionExpr", mainFn.Body[1].(*LetStmt).Value)
	}
	readPPM := mainFn.Body[2].(*LetStmt).Value
	wantPpmType := &ast.TupleType{Types: []ast.Type{&ast.SliceType{Elem: ast.IntType}, ast.ErrorType}}
	if !ast.TypeEqual(readPPM.Type(), wantPpmType) {
		t.Fatalf("readPpm type = %s, want ([]int, error)", readPPM.Type())
	}
	if _, ok := readPPM.(*ReadPPMExpr); !ok {
		t.Fatalf("pixels let value = %T, want ReadPPMExpr", readPPM)
	}
	if _, ok := mainFn.Body[3].(*LetStmt).Value.(*WritePPMExpr); !ok {
		t.Fatalf("fourth statement = %T, want WritePPMExpr", mainFn.Body[3].(*LetStmt).Value)
	}
}

func TestBuildCreatesTypedIRForHTTP(t *testing.T) {
	program := mustLoadProgram(t, `package main
import "http"

func handle(request int) int {
    let path string = http.path(request)
    let agent string = http.header(request, "User-Agent")
    http.respond(request, 200, "text/plain", path + agent)
    return 0
}

func main() int {
    http.get("/hello", handle)
    http.listen(8080)
    return 0
}`)
	info, err := semtypes.Check(program)
	if err != nil {
		t.Fatal(err)
	}

	irProgram, err := Build(program, info)
	if err != nil {
		t.Fatal(err)
	}

	if !irProgram.UsesHTTP {
		t.Fatalf("UsesHTTP = false, want true")
	}
	handle := irProgram.Functions[0]
	pathExpr, ok := handle.Body[0].(*LetStmt).Value.(*HTTPRequestStringExpr)
	if !ok {
		t.Fatalf("path let value = %T, want HTTPRequestStringExpr", handle.Body[0].(*LetStmt).Value)
	}
	if pathExpr.Kind != semtypes.HTTPCallPath {
		t.Fatalf("path kind = %s, want path", pathExpr.Kind)
	}
	headerExpr, ok := handle.Body[1].(*LetStmt).Value.(*HTTPRequestStringExpr)
	if !ok {
		t.Fatalf("header let value = %T, want HTTPRequestStringExpr", handle.Body[1].(*LetStmt).Value)
	}
	if headerExpr.Kind != semtypes.HTTPCallHeader || headerExpr.Name == nil {
		t.Fatalf("header expr = %#v, want header with name", headerExpr)
	}
	if _, ok := handle.Body[2].(*HTTPRespondStmt); !ok {
		t.Fatalf("third handler statement = %T, want HTTPRespondStmt", handle.Body[2])
	}
	route, ok := irProgram.Functions[1].Body[0].(*HTTPRouteStmt)
	if !ok {
		t.Fatalf("main first statement = %T, want HTTPRouteStmt", irProgram.Functions[1].Body[0])
	}
	if route.HandlerName != "handle" {
		t.Fatalf("handler = %q, want handle", route.HandlerName)
	}
	listen, ok := irProgram.Functions[1].Body[1].(*HTTPListenStmt)
	if !ok {
		t.Fatalf("main second statement = %T, want HTTPListenStmt", irProgram.Functions[1].Body[1])
	}
	_ = listen
}

func sameTypes(got []ast.Type, want []ast.Type) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if !ast.TypeEqual(got[i], want[i]) {
			return false
		}
	}
	return true
}

func TestBuildRecordsNestedCollectionTypes(t *testing.T) {
	program := mustParse(t, `package main
func main() int {
    let rows list[list[int]] = list[list[int]]{list[int]{1, 2}, list[int]{3}}
    let grid [][]float = make([][]float, 2)
    print(len(rows), len(grid))
    return 0
}`)
	info, err := semtypes.Check(program)
	if err != nil {
		t.Fatal(err)
	}
	built, err := Build(program, info)
	if err != nil {
		t.Fatal(err)
	}
	var sawList bool
	var sawSlice bool
	for _, typ := range built.UsedTypes {
		if typ.String() == "list[list[int]]" {
			sawList = true
		}
		if typ.String() == "[][]float" {
			sawSlice = true
		}
	}
	if !sawList || !sawSlice {
		t.Fatalf("used types = %v, want list[list[int]] and [][]float", built.UsedTypes)
	}
}

func TestBuildCreatesTypedIRForStructsPointersAndMaps(t *testing.T) {
	program := mustParse(t, `package main
type Point struct {
    x int
    y int
}

func main() int {
    let p Point = Point{x: 1, y: 2}
    p.x = 3
    let ptr *Point = new(Point)
    *ptr = p
    let m map[string]int = map[string]int{"a": ptr.x}
    m["b"] = 10
    let val int, ok bool = m["b"]
    delete(m, "a")
    let ks list[string] = keys(m)
    let vs list[int] = values(m)
    if ok {
        return val + len(ks) + len(vs)
    }
    return 0
}`)
	info, err := semtypes.Check(program)
	if err != nil {
		t.Fatal(err)
	}
	built, err := Build(program, info)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := built.Structs["Point"]; !ok {
		t.Fatalf("expected Point in built.Structs: %#v", built.Structs)
	}
	mainFn := built.Functions[0]
	if _, ok := mainFn.Body[0].(*LetStmt).Value.(*StructLiteral); !ok {
		t.Fatalf("stmt 0 value = %T, want StructLiteral", mainFn.Body[0].(*LetStmt).Value)
	}
	if _, ok := mainFn.Body[1].(*FieldAssignStmt); !ok {
		t.Fatalf("stmt 1 = %T, want FieldAssignStmt", mainFn.Body[1])
	}
	if _, ok := mainFn.Body[2].(*LetStmt).Value.(*NewExpr); !ok {
		t.Fatalf("stmt 2 value = %T, want NewExpr", mainFn.Body[2].(*LetStmt).Value)
	}
	if _, ok := mainFn.Body[3].(*DerefAssignStmt); !ok {
		t.Fatalf("stmt 3 = %T, want DerefAssignStmt", mainFn.Body[3])
	}
	if _, ok := mainFn.Body[4].(*LetStmt).Value.(*MapLiteral); !ok {
		t.Fatalf("stmt 4 value = %T, want MapLiteral", mainFn.Body[4].(*LetStmt).Value)
	}
	if _, ok := mainFn.Body[6].(*LetStmt).Value.(*MapLookupExpr); !ok {
		t.Fatalf("stmt 6 value = %T, want MapLookupExpr", mainFn.Body[6].(*LetStmt).Value)
	}
	if _, ok := mainFn.Body[7].(*DeleteStmt); !ok {
		t.Fatalf("stmt 7 = %T, want DeleteStmt", mainFn.Body[7])
	}
	if _, ok := mainFn.Body[8].(*LetStmt).Value.(*KeysExpr); !ok {
		t.Fatalf("stmt 8 value = %T, want KeysExpr", mainFn.Body[8].(*LetStmt).Value)
	}
	if _, ok := mainFn.Body[9].(*LetStmt).Value.(*ValuesExpr); !ok {
		t.Fatalf("stmt 9 value = %T, want ValuesExpr", mainFn.Body[9].(*LetStmt).Value)
	}
}

func TestBuildEnvCall(t *testing.T) {
	program := mustLoadProgram(t, `package main
import "io"

func main() int {
    let env map[string]string = io.env()
    print(env["PORT"])
    return 0
}`)
	info, err := semtypes.Check(program)
	if err != nil {
		t.Fatal(err)
	}
	irProgram, err := Build(program, info)
	if err != nil {
		t.Fatal(err)
	}
	if !irProgram.UsesEnv {
		t.Fatal("UsesEnv = false")
	}
	env, ok := irProgram.Functions[0].Body[0].(*LetStmt).Value.(*EnvExpr)
	if !ok {
		t.Fatalf("env value = %T, want EnvExpr", irProgram.Functions[0].Body[0].(*LetStmt).Value)
	}
	if !ast.TypeEqual(env.Type(), &ast.MapType{Key: ast.StringType, Value: ast.StringType}) {
		t.Fatalf("env type = %s", env.Type())
	}
}

func mustParse(t *testing.T, src string) *ast.Program {
	t.Helper()

	program, err := parser.Parse(src)
	if err != nil {
		t.Fatal(err)
	}

	return program
}

func mustLoadProgram(t *testing.T, src string) *ast.Program {
	t.Helper()

	path := filepath.Join(t.TempDir(), "main.tx")
	result, err := modules.LoadWithSources(path, map[string]string{path: src})
	if err != nil {
		t.Fatal(err)
	}
	return result.Program
}

func TestKernelIndependentIndices(t *testing.T) {
	for _, tc := range []struct {
		body string
		fast bool
	}{
		{"buf[r * w + c] = 0", true},
		{"let i int = r * w + c\n buf[i] = buf[i] + 1", true},
		{"buf[r * c + c] = 0", false},
		{"buf[r * r + c] = 0", false},
		{"w = 0\n buf[r * w + c] = 0", false},
		{"if c > 0 { let r int = 0\n buf[r * w + c] = 0 }", false},
		{"let i int = r * w + c\n i = 0\n buf[i] = 0", false},
		{"buf[r * w + c] = buf[c]", false},
		{"if buf[0] > 0 { buf[r * w + c] = 1 }", false},
		{"for let j int = 0; j < 2; j = j + 1 { buf[j] = 1 }", false},
	} {
		t.Run(tc.body, func(t *testing.T) {
			src := mustParse(t, `package main
import "gpu"
kernel func f(r int, c int, buf gpu.Buffer[int], w int) {
`+tc.body+`
}
func main() int {
  let buf gpu.Buffer[int] = gpu.alloc(4)
  gpu.launch2d(f, 2, 2, buf, 2)
  return 0
}`)
			info, err := semtypes.Check(src)
			if err != nil {
				t.Fatal(err)
			}
			program, err := Build(src, info)
			if err != nil {
				t.Fatal(err)
			}
			k := program.Kernels[0]
			if k.Independent != tc.fast || tc.fast && k.RowStride != "w" {
				t.Fatalf("independent=%v stride=%q", k.Independent, k.RowStride)
			}
		})
	}
}

func TestKernelAffineIndependenceAndExplanations(t *testing.T) {
	t.Run("1d", func(t *testing.T) {
		const causal = "let h = i / batch\n let t = i - h * batch\n let start = (h * batch + t) * size\n"
		for _, tc := range []struct {
			name        string
			body        string
			fast        bool
			wantExplain string
		}{
			{"direct", "dst[i] = i", true, "no runtime guards needed"},
			{"rows", "for let j int = 0; j < size; j += 1 { dst[i * size + j] = j }", true, "disjoint rows of size elements fit dst"},
			{"mirror", "for let j=0;j<size;j+=1 { dst[i*size+(size-1-j)]=j }", true, "disjoint rows"},
			{"mirror_oob", "for let j=0;j<size;j+=1 { dst[i*size+(size-j)]=j }", false, "tracked:"},
			{"reverse_rows", "for let j = size - 1; j >= 0; j -= 1 { dst[i * size + j] = j }", true, "disjoint rows"},
			{"reverse_overflow", "for let j = size - 1; j >= 0; j += 1 { dst[i * size + j] = j }", false, "tracked:"},
			{"causal_rows", causal + "for let j = 0; j <= t + (size - batch); j += 1 { dst[start + j] = j }", true, "batch > 0"},
			{"unbounded_remainder", causal + "for let j = 0; j <= t; j += 1 { dst[start + j] = j }", false, "tracked:"},
			{"wrong_gap", causal + "for let j = 0; j <= t + (batch - size); j += 1 { dst[start + j] = j }", false, "tracked:"},
			{"changed_remainder", causal + "t += 1\n for let j = 0; j <= t + (size - batch); j += 1 { dst[start + j] = j }", false, "tracked:"},
			{"overlap", "for let j int = 0; j <= size; j += 1 { dst[i * size + j] = j }", false, "tracked:"},
			{"mutate_counter", "for let j int = 0; j < size; j += 1 { j += 1\n dst[i * size + j] = j }", false, "tracked:"},
			{"mutate_width", "size = i\n for let j int = 0; j < size; j += 1 { dst[i * size + j] = j }", false, "tracked:"},
			{"neighbor", "for let j int = 0; j < size; j += 1 { dst[i * size + j] = dst[i] }", false, "tracked:"},
			{"offset", "dst[i + base] = i", true, "no runtime guards needed"},
			{"commuted_offset", "dst[base + i] = dst[i + base] + 1", true, "no runtime guards needed"},
			{"sub_offset", "dst[i - base] = i", true, "no runtime guards needed"},
			{"const_stride", "dst[i * 2 + base] = i", true, "no runtime guards needed"},
			{"param_stride", "dst[i * stride] = i", true, "stride != 0"},
			{"batch_offset", "let off int = batch * size\n dst[off + i] = i", true, "no runtime guards needed"},
			{"batch_and_stride", "dst[batch * size + i * stride + base] = i", true, "stride != 0"},
			{"constant_index", "dst[base] = i", false, "does not depend on thread coordinate"},
			{"cancelled_coord", "dst[i - i + base] = i", false, "does not depend on thread coordinate"},
			{"mismatched_read_write", "dst[i + base] = dst[i] + 1", false, "different index expressions"},
			{"nonlinear", "dst[i * i] = i", false, "non-linear product"},
			{"reassigned_base", "base = 0\n dst[i + base] = i", false, "reassigned or shadowed"},
			{"modulo", "dst[(i + base) % 4] = i", false, "non-affine operator"},
			{"data_dependent", "let idx int = src[i]\n dst[idx] = i", false, "non-affine or buffer-dependent"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				src := mustParse(t, `package main
import "gpu"
kernel func f(i int, dst gpu.Buffer[int], src gpu.Buffer[int], base int, stride int, batch int, size int) {
`+tc.body+`
}
func main() int {
  let dst gpu.Buffer[int] = gpu.alloc(16)
  let src gpu.Buffer[int] = gpu.alloc(16)
  gpu.launch1d(f, 4, dst, src, 0, 1, 0, 4)
  return 0
}`)
				info, err := semtypes.Check(src)
				if err != nil {
					t.Fatal(err)
				}
				program, err := Build(src, info)
				if err != nil {
					t.Fatal(err)
				}
				k := program.Kernels[0]
				if k.Independent != tc.fast {
					t.Fatalf("independent = %v, want %v (%s)", k.Independent, tc.fast, k.ExplainSafety())
				}
				explain := k.ExplainSafety()
				if tc.fast && tc.wantExplain == "no runtime guards needed" {
					// This kernel has two buffer parameters (dst, src), so alias check applies.
					if !containsAll(explain, "fast path when", "do not alias") {
						t.Fatalf("explain = %q", explain)
					}
					return
				}
				if !containsAll(explain, tc.wantExplain) {
					t.Fatalf("explain = %q, want substring %q", explain, tc.wantExplain)
				}
			})
		}
	})

	t.Run("2d", func(t *testing.T) {
		for _, tc := range []struct {
			name        string
			body        string
			fast        bool
			wantExplain string
		}{
			{"row_major_offset", "dst[batch * size + row * width + col] = row", true, "2D strides (row: width, col: 1)"},
			{"shifted_row_col", "dst[(row + 1) * width + (col + 2)] = row", true, "2D strides (row: width, col: 1)"},
			{"col_major", "dst[col * height + row] = col", true, "2D strides (row: 1, col: height)"},
			{"strided_2d", "dst[(row * width + col) * 2] = row", true, "2D strides (row: 2 * width, col: 2)"},
			{"missing_row", "dst[col + batch] = col", false, "must depend on both"},
			{"missing_col", "dst[row * width] = row", false, "must depend on both"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				src := mustParse(t, `package main
import "gpu"
kernel func f(row int, col int, dst gpu.Buffer[int], width int, height int, batch int, size int) {
`+tc.body+`
}
func main() int {
  let dst gpu.Buffer[int] = gpu.alloc(32)
  gpu.launch2d(f, 2, 2, dst, 2, 2, 0, 4)
  return 0
}`)
				info, err := semtypes.Check(src)
				if err != nil {
					t.Fatal(err)
				}
				program, err := Build(src, info)
				if err != nil {
					t.Fatal(err)
				}
				k := program.Kernels[0]
				if k.Independent != tc.fast {
					t.Fatalf("independent = %v, want %v (%s)", k.Independent, tc.fast, k.ExplainSafety())
				}
				if !containsAll(k.ExplainSafety(), tc.wantExplain) {
					t.Fatalf("explain = %q, want %q", k.ExplainSafety(), tc.wantExplain)
				}
			})
		}
	})

	t.Run("raw_launch", func(t *testing.T) {
		src := mustParse(t, `package main
import "gpu"
kernel func raw(dst gpu.Buffer[int]) {
  dst[0] = 1
}
func main() int {
  let dst gpu.Buffer[int] = gpu.alloc(4)
  gpu.launch(raw, 1, 1, 1, 1, 1, 1, dst)
  return 0
}`)
		info, err := semtypes.Check(src)
		if err != nil {
			t.Fatal(err)
		}
		program, err := Build(src, info)
		if err != nil {
			t.Fatal(err)
		}
		k := program.Kernels[0]
		if k.Independent || !containsAll(k.ExplainSafety(), "tracked:", "injected launch coordinates") {
			t.Fatalf("raw kernel safety = %v %q", k.Independent, k.ExplainSafety())
		}
	})
}

func containsAll(s string, subs ...string) bool {
	for _, sub := range subs {
		found := false
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func TestRepeatedCallbackEdges(t *testing.T) {
	program := mustParse(t, `package main
    func id(x int) int {return x}
    func main() int {
        let f func(int) int=id
        print(f(1))
        f=id
        return f(2)
    }`)
	info, err := semtypes.Check(program)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Build(program, info)
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Callers["id"]; len(got) != 1 || got[0] != "main" {
		t.Fatalf("duplicate or missing callback edges: %v", got)
	}
}
