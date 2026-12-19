package types

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/modules"
	"github.com/claudioscheer/trux/internal/parser"
)

func TestCheckValidIntegerProgram(t *testing.T) {
	program := mustParse(t, `package main
func add(a int, b int) int {
    return a + b
}

func main() int {
    let x int = add(1, 2)
    print(x)
    return 0
}`)

	info, err := Check(program)
	if err != nil {
		t.Fatal(err)
	}

	mainFn := program.Functions[1]
	letStmt := mainFn.Body.Statements[0].(*ast.LetStmt)
	call := letStmt.Value.(*ast.CallExpr)
	if info.ExprTypes[call] != ast.IntType {
		t.Fatalf("call type = %q, want %q", info.ExprTypes[call], ast.IntType)
	}
	if info.ResolvedCalls[call].Name != "add" {
		t.Fatalf("resolved call = %q, want add", info.ResolvedCalls[call].Name)
	}

	printStmt := mainFn.Body.Statements[1].(*ast.ExprStmt)
	printCall := printStmt.Expr.(*ast.CallExpr)
	if !sameTypes(info.PrintCalls[printCall], []ast.Type{ast.IntType}) {
		t.Fatalf("print call types = %q, want %q", info.PrintCalls[printCall], []ast.Type{ast.IntType})
	}
}

func TestCheckValidPrimitiveProgram(t *testing.T) {
	program := mustParse(t, `package main
func label() string {
    return "trux"
}

func ready() bool {
    return true
}

func main() int {
    let name string = label()
    let ok bool = ready()
    print(name, " ", 1)
    print(ok)
    print(1)
    return 0
}`)

	info, err := Check(program)
	if err != nil {
		t.Fatal(err)
	}

	mainFn := program.Functions[2]
	nameLet := mainFn.Body.Statements[0].(*ast.LetStmt)
	labelCall := nameLet.Value.(*ast.CallExpr)
	if info.ExprTypes[labelCall] != ast.StringType {
		t.Fatalf("label call type = %q, want %q", info.ExprTypes[labelCall], ast.StringType)
	}

	stringPrint := mainFn.Body.Statements[2].(*ast.ExprStmt).Expr.(*ast.CallExpr)
	wantStringPrint := []ast.Type{ast.StringType, ast.StringType, ast.IntType}
	if !sameTypes(info.PrintCalls[stringPrint], wantStringPrint) {
		t.Fatalf("string print types = %q, want %q", info.PrintCalls[stringPrint], wantStringPrint)
	}

	boolPrint := mainFn.Body.Statements[3].(*ast.ExprStmt).Expr.(*ast.CallExpr)
	if !sameTypes(info.PrintCalls[boolPrint], []ast.Type{ast.BoolType}) {
		t.Fatalf("bool print types = %q, want %q", info.PrintCalls[boolPrint], []ast.Type{ast.BoolType})
	}
}

func TestCheckAllowsAssertStatement(t *testing.T) {
	program := mustParse(t, `package main
func main() int {
    let x int = 2
    assert(x > 0, "x must be positive")
    return x
}`)

	info, err := Check(program)
	if err != nil {
		t.Fatal(err)
	}

	assertCall := program.Functions[0].Body.Statements[1].(*ast.ExprStmt).Expr.(*ast.CallExpr)
	if _, ok := info.AssertCalls[assertCall]; !ok {
		t.Fatalf("assert call was not recorded")
	}
}

func TestCheckRejectsInvalidAssertCalls(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "expression position",
			src: `package main
func main() int {
    return assert(true, "ok")
}`,
			want: "assert can only be used as a statement",
		},
		{
			name: "wrong arity",
			src: `package main
func main() int {
    assert(true)
    return 0
}`,
			want: "assert expects 2 arguments, got 1",
		},
		{
			name: "non bool condition",
			src: `package main
func main() int {
    assert(1, "bad")
    return 0
}`,
			want: "assert condition has type int, want bool",
		},
		{
			name: "non string message",
			src: `package main
func main() int {
    assert(true, 1)
    return 0
}`,
			want: "assert message has type int, want string",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			program := mustParse(t, tt.src)
			_, err := Check(program)
			if err == nil {
				t.Fatal("expected error")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %q, want it to contain %q", err.Error(), tt.want)
			}
		})
	}
}

func TestCheckValidControlFlowProgram(t *testing.T) {
	program := mustParse(t, `package main
func more(value float) float {
    return value + 1.25
}

func main() int {
    let text string = "trux compiler"
    let ok bool = "compiler" in text
    let total float = more(1.5)
    let i int = 0

    if ok {
        total = total * 2.0
    } else if i == 0 {
        total = total + 1.0
    } else {
        total = 0.0
    }

    for i < 3 {
        i = i + 1
    }

    print(total, " ", i == 3, " ", text != "other")
    return 0
}`)

	info, err := Check(program)
	if err != nil {
		t.Fatal(err)
	}

	mainFn := program.Functions[1]
	okLet := mainFn.Body.Statements[1].(*ast.LetStmt)
	if info.ExprTypes[okLet.Value] != ast.BoolType {
		t.Fatalf("in expression type = %q, want bool", info.ExprTypes[okLet.Value])
	}

	totalLet := mainFn.Body.Statements[2].(*ast.LetStmt)
	if info.ExprTypes[totalLet.Value] != ast.FloatType {
		t.Fatalf("float call type = %q, want float", info.ExprTypes[totalLet.Value])
	}

	printCall := mainFn.Body.Statements[6].(*ast.ExprStmt).Expr.(*ast.CallExpr)
	if !sameTypes(info.PrintCalls[printCall], []ast.Type{ast.FloatType, ast.StringType, ast.BoolType, ast.StringType, ast.BoolType}) {
		t.Fatalf("print call types = %q, want float string bool string bool", info.PrintCalls[printCall])
	}
}

func TestCheckRequiresReturnOnAllFunctionPaths(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "empty function body",
			src: `package main
func missing() int {
}

func main() int {
    return 0
}`,
			want: `function "missing" must return on all paths`,
		},
		{
			name: "main missing return",
			src: `package main
func main() int {
    let x int = 1
}`,
			want: `function "main" must return on all paths`,
		},
		{
			name: "if without else",
			src: `package main
func pick(flag bool) int {
    if flag {
        return 42
    }
}

func main() int {
    return 0
}`,
			want: `function "pick" must return on all paths`,
		},
		{
			name: "else branch falls through",
			src: `package main
func pick(flag bool) int {
    if flag {
        return 42
    } else {
        print("no value")
    }
}

func main() int {
    return 0
}`,
			want: `function "pick" must return on all paths`,
		},
		{
			name: "for loop body return does not prove termination",
			src: `package main
func pick() int {
    for true {
        return 42
    }
}

func main() int {
    return 0
}`,
			want: `function "pick" must return on all paths`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			program := mustParse(t, tt.src)
			_, err := Check(program)
			if err == nil {
				t.Fatal("expected error")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %q, want it to contain %q", err.Error(), tt.want)
			}
		})
	}
}

func TestCheckAllowsIfElseReturnOnAllPaths(t *testing.T) {
	program := mustParse(t, `package main
func pick(flag bool) int {
    if flag {
        return 42
    } else {
        return 7
    }
}

func main() int {
    return pick(true)
}`)

	if _, err := Check(program); err != nil {
		t.Fatal(err)
	}
}

func TestCheckAllowsCStyleForLoopScopedLocal(t *testing.T) {
	program := mustParse(t, `package main
func main() int {
    let sum int = 0
    for let i int = 0; i < 3; i = i + 1 {
        sum = sum + i
    }
    for let i int = 0; i < 2; i = i + 1 {
        sum = sum + i
    }
    return sum
}`)

	if _, err := Check(program); err != nil {
		t.Fatal(err)
	}
}

func TestCheckAllowsStringConcatenation(t *testing.T) {
	program := mustParse(t, `package main
func main() int {
    let first string = "tru"
    let second string = "x"
    let name string = first + second
    print(name)
    return 0
}`)

	info, err := Check(program)
	if err != nil {
		t.Fatal(err)
	}

	mainFn := program.Functions[0]
	nameLet := mainFn.Body.Statements[2].(*ast.LetStmt)
	if !ast.TypeEqual(info.ExprTypes[nameLet.Value], ast.StringType) {
		t.Fatalf("concat type = %q, want string", info.ExprTypes[nameLet.Value])
	}
}

func TestCheckAllowsCollections(t *testing.T) {
	program := mustParse(t, `package main
func main() int {
    let xs [3]int = [3]int{1, 2, 3}
    let ys []int = xs[1:]
    ys[0] = 9
    let zs list[int] = list[int]{xs[1]}
    append(zs, ys[0])
    let made []int = make([]int, len(zs))
    made[0] = zs[1]
    let ch string = "abc"[1]
    let sub string = "abcd"[1:3]
    let rows list[list[int]] = list[list[int]]{list[int]{1, 2}, list[int]{3}}
    append(rows, list[int]{4, 5, 6})
    rows[1] = list[int]{7}
    let fixed [2][2]int = [2][2]int{[2]int{1, 2}, [2]int{3, 4}}
    let jagged [][]float = make([][]float, 2)
    jagged[0] = make([]float, 1)
    jagged[0][0] = 1.5
    print(len(xs), " ", len(ys), " ", len(zs), " ", xs[1], " ", made[0], " ", ch, " ", sub, " ", len(rows[0]), " ", fixed[1][1], " ", jagged[0][0])
    return 0
}`)

	info, err := Check(program)
	if err != nil {
		t.Fatal(err)
	}

	mainFn := program.Functions[0]
	sliceLet := mainFn.Body.Statements[1].(*ast.LetStmt)
	if !ast.TypeEqual(info.ExprTypes[sliceLet.Value], &ast.SliceType{Elem: ast.IntType}) {
		t.Fatalf("slice expression type = %s, want []int", info.ExprTypes[sliceLet.Value])
	}
	listLet := mainFn.Body.Statements[3].(*ast.LetStmt)
	if !ast.TypeEqual(info.ExprTypes[listLet.Value], &ast.ListType{Elem: ast.IntType}) {
		t.Fatalf("list literal type = %s, want list[int]", info.ExprTypes[listLet.Value])
	}
	appendCall := mainFn.Body.Statements[4].(*ast.ExprStmt).Expr.(*ast.CallExpr)
	if !ast.TypeEqual(info.AppendCalls[appendCall].ElemType, ast.IntType) {
		t.Fatalf("append elem type = %s, want int", info.AppendCalls[appendCall].ElemType)
	}
	chLet := mainFn.Body.Statements[7].(*ast.LetStmt)
	if !ast.TypeEqual(info.ExprTypes[chLet.Value], ast.StringType) {
		t.Fatalf("string index type = %s, want string", info.ExprTypes[chLet.Value])
	}
	rowsLet := mainFn.Body.Statements[9].(*ast.LetStmt)
	if !ast.TypeEqual(info.ExprTypes[rowsLet.Value], &ast.ListType{Elem: &ast.ListType{Elem: ast.IntType}}) {
		t.Fatalf("nested list literal type = %s, want list[list[int]]", info.ExprTypes[rowsLet.Value])
	}
	fixedLet := mainFn.Body.Statements[12].(*ast.LetStmt)
	if !ast.TypeEqual(info.ExprTypes[fixedLet.Value], &ast.ArrayType{Length: 2, Elem: &ast.ArrayType{Length: 2, Elem: ast.IntType}}) {
		t.Fatalf("nested array literal type = %s, want [2][2]int", info.ExprTypes[fixedLet.Value])
	}
	jaggedLet := mainFn.Body.Statements[13].(*ast.LetStmt)
	if !ast.TypeEqual(info.ExprTypes[jaggedLet.Value], &ast.SliceType{Elem: &ast.SliceType{Elem: ast.FloatType}}) {
		t.Fatalf("nested slice make type = %s, want [][]float", info.ExprTypes[jaggedLet.Value])
	}
}

func TestCheckRejectsParameterOwnedCollectionMutation(t *testing.T) {
	tests := []struct {
		name string
		src  string
	}{
		{
			name: "append list parameter",
			src: `package main
func push(xs list[int], value int) int {
    append(xs, value)
    return len(xs)
}
func main() int {
    return 0
}`,
		},
		{
			name: "append list parameter alias",
			src: `package main
func push(xs list[int], value int) int {
    let alias list[int] = xs
    append(alias, value)
    return len(alias)
}
func main() int {
    return 0
}`,
		},
		{
			name: "assign through slice parameter",
			src: `package main
func write(xs []int) int {
    xs[0] = 1
    return xs[0]
}
func main() int {
    return 0
}`,
		},
		{
			name: "assign through parameter slice view",
			src: `package main
func write(xs []int) int {
    let view []int = xs[:]
    view[0] = 1
    return view[0]
}
func main() int {
    return 0
}`,
		},
		{
			name: "append nested list parameter element",
			src: `package main
func push(xs list[list[int]], value int) int {
    append(xs[0], value)
    return len(xs[0])
}
func main() int {
    return 0
}`,
		},
		{
			name: "assign through nested slice parameter element",
			src: `package main
func write(xs [][]int) int {
    xs[0][0] = 1
    return xs[0][0]
}
func main() int {
    return 0
}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			program := mustParse(t, tt.src)
			_, err := Check(program)
			if err == nil {
				t.Fatal("expected error")
			}
			if !strings.Contains(err.Error(), "cannot mutate parameter-owned collection") {
				t.Fatalf("error = %q, want parameter-owned collection mutation error", err.Error())
			}
		})
	}
}

func TestCheckAllowsMutableParameterMutation(t *testing.T) {
	program := mustParse(t, `package main
func push(mut xs list[int], value int) int {
    append(xs, value)
    let alias list[int] = xs
    append(alias, value + 1)
    return len(xs)
}

func write(mut xs []int) int {
    xs[0] = 1
    let view []int = xs[:]
    view[1] = 2
    return view[1]
}

func pushNested(mut rows list[list[int]], value int) int {
    append(rows[0], value)
    return len(rows[0])
}

func main() int {
    let items list[int] = list[int]{}
    let rows list[list[int]] = list[list[int]]{list[int]{}}
    let xs [2]int = [2]int{0, 0}
    print(push(items, 1), " ", write(xs[:]), " ", pushNested(rows, 3))
    return 0
}`)

	if _, err := Check(program); err != nil {
		t.Fatal(err)
	}
}

func TestCheckRejectsInvalidMutableParameters(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "scalar",
			src: `package main
func write(mut value int) int {
    return value
}
func main() int {
    return 0
}`,
			want: `mut parameter "value" must be array, slice, list, or map, got int`,
		},
		{
			name: "string",
			src: `package main
func write(mut value string) string {
    return value
}
func main() int {
    return 0
}`,
			want: `mut parameter "value" must be array, slice, list, or map, got string`,
		},
		{
			name: "kernel",
			src: `package main
import "gpu"

kernel func fill(mut out gpu.Buffer[int], n int) {
    let i int = gpu.globalX()
    if i < n {
        out[i] = 1
    }
}

func main() int {
    return 0
}`,
			want: `kernel parameter "out" cannot be mut`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			program := mustParse(t, tt.src)
			_, err := Check(program)
			if err == nil {
				t.Fatal("expected error")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %q, want %q", err.Error(), tt.want)
			}
		})
	}
}

func TestCheckRejectsNonMutableArgumentsForMutableParameters(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "borrowed parameter",
			src: `package main
func push(mut xs list[int], value int) int {
    append(xs, value)
    return len(xs)
}

func outer(xs list[int]) int {
    return push(xs, 1)
}

func main() int {
    return 0
}`,
			want: `cannot pass borrowed collection to mut parameter "xs"`,
		},
		{
			name: "unknown call result",
			src: `package main
func push(mut xs list[int], value int) int {
    append(xs, value)
    return len(xs)
}

func build(xs list[int], flag bool) list[int] {
    if flag { return xs }
    return list[int]{}
}

func outer(xs list[int]) int {
    return push(build(xs, true), 1)
}

func main() int { return 0 }`,
			want: `cannot pass collection with unknown ownership to mut parameter "xs"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			program := mustParse(t, tt.src)
			_, err := Check(program)
			if err == nil {
				t.Fatal("expected error")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %q, want %q", err.Error(), tt.want)
			}
		})
	}
}

func TestCheckAllowsLocalCollectionMutationInFunction(t *testing.T) {
	program := mustParse(t, `package main
func build(value int) int {
    let xs list[int] = list[int]{}
    append(xs, value)
    xs[0] = xs[0] + 1
    return xs[0]
}
func main() int {
    return build(1)
}`)

	if _, err := Check(program); err != nil {
		t.Fatal(err)
	}
}

func TestCheckAllowsCloneForDynamicValues(t *testing.T) {
	program := mustParse(t, `package main
func id(xs []int) []int {
    return xs
}
func main() int {
    let name string = clone("trux")
    let xs [3]int = [3]int{1, 2, 3}
    let ys []int = clone(xs[:])
    let zs []int = clone(id(xs[:]))
    let items list[string] = clone(list[string]{name})
    let rows list[list[int]] = clone(list[list[int]]{list[int]{1, 2}, list[int]{3}})
    ys[0] = 9
    zs[0] = 8
    append(items, "x")
    append(rows[0], 4)
    return ys[0]
}`)

	info, err := Check(program)
	if err != nil {
		t.Fatal(err)
	}
	mainFn := program.Functions[1]
	nameClone := mainFn.Body.Statements[0].(*ast.LetStmt).Value.(*ast.CallExpr)
	if !ast.TypeEqual(info.CloneCalls[nameClone].Type, ast.StringType) {
		t.Fatalf("clone type = %s, want string", info.CloneCalls[nameClone].Type)
	}
	if info.ExprOrigins[nameClone] != OriginFrameOwned {
		t.Fatalf("clone origin = %s, want %s", info.ExprOrigins[nameClone], OriginFrameOwned)
	}
	sliceClone := mainFn.Body.Statements[2].(*ast.LetStmt).Value.(*ast.CallExpr)
	if !ast.TypeEqual(info.CloneCalls[sliceClone].Type, &ast.SliceType{Elem: ast.IntType}) {
		t.Fatalf("slice clone type = %s, want []int", info.CloneCalls[sliceClone].Type)
	}
	if info.ExprOrigins[sliceClone] != OriginFrameOwned {
		t.Fatalf("slice clone origin = %s, want %s", info.ExprOrigins[sliceClone], OriginFrameOwned)
	}
	rowsClone := mainFn.Body.Statements[5].(*ast.LetStmt).Value.(*ast.CallExpr)
	if !ast.TypeEqual(info.CloneCalls[rowsClone].Type, &ast.ListType{Elem: &ast.ListType{Elem: ast.IntType}}) {
		t.Fatalf("nested clone type = %s, want list[list[int]]", info.CloneCalls[rowsClone].Type)
	}
	if info.ExprOrigins[rowsClone] != OriginFrameOwned {
		t.Fatalf("nested clone origin = %s, want %s", info.ExprOrigins[rowsClone], OriginFrameOwned)
	}
}

func TestCheckAllowsStandardIOPackages(t *testing.T) {
	program := mustLoadProgram(t, `package main
import "io"
import "csv"

func main() int {
    let line string = io.readLine()
    let count int = io.readInt()
    let ratio float = io.readFloat()
    let ready bool = io.readBool()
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
    print(line, " ", count, " ", ratio, " ", ready, " ", len(cells), " ", len(entries), " ", ex, " ", isF, " ", isD)
    return 0
}`)

	info, err := Check(program)
	if err != nil {
		t.Fatal(err)
	}

	kinds := map[IOCallKind]int{}
	for _, sig := range info.IOCalls {
		kinds[sig.Kind]++
	}
	for _, kind := range []IOCallKind{
		IOCallReadLine,
		IOCallReadInt,
		IOCallReadFloat,
		IOCallReadBool,
		IOCallReadFile,
		IOCallWriteFile,
		IOCallCreateDir,
		IOCallRemove,
		IOCallReadDir,
		IOCallExists,
		IOCallIsFile,
		IOCallIsDir,
		IOCallReadCSV,
		IOCallWriteCSV,
	} {
		if kinds[kind] != 1 {
			t.Fatalf("IO call count for %s = %d, want 1", kind, kinds[kind])
		}
	}

	mainFn := program.Functions[0]
	readDirLet := mainFn.Body.Statements[8].(*ast.LetStmt)
	wantType := &ast.TupleType{Types: []ast.Type{&ast.ListType{Elem: ast.StringType}, ast.ErrorType}}
	if !ast.TypeEqual(info.ExprTypes[readDirLet.Value], wantType) {
		t.Fatalf("readDir type = %s, want (list[string], error)", info.ExprTypes[readDirLet.Value])
	}
	if info.ExprOrigins[readDirLet.Value] != OriginFrameOwned {
		t.Fatalf("readDir origin = %s, want %s", info.ExprOrigins[readDirLet.Value], OriginFrameOwned)
	}

	readCsvLet := mainFn.Body.Statements[12].(*ast.LetStmt)
	if !ast.TypeEqual(info.ExprTypes[readCsvLet.Value], wantType) {
		t.Fatalf("readCsv type = %s, want (list[string], error)", info.ExprTypes[readCsvLet.Value])
	}
	if info.ExprOrigins[readCsvLet.Value] != OriginFrameOwned {
		t.Fatalf("readCsv origin = %s, want %s", info.ExprOrigins[readCsvLet.Value], OriginFrameOwned)
	}
}

func TestCheckAllowsStandardImagePackage(t *testing.T) {
	program := mustLoadProgram(t, `package main
import "image"

func main() int {
    let width int = image.width("in.ppm")
    let height int = image.height("in.ppm")
    let pixels []int, err1 error = image.readPpm("in.ppm")
    let err2 error = image.writePpm("out.ppm", pixels, width, height)
    print(width, " ", height, " ", len(pixels))
    return 0
}`)

	info, err := Check(program)
	if err != nil {
		t.Fatal(err)
	}

	kinds := map[IOCallKind]int{}
	for _, sig := range info.IOCalls {
		kinds[sig.Kind]++
	}
	for _, kind := range []IOCallKind{
		IOCallImageWidth,
		IOCallImageHeight,
		IOCallReadPPM,
		IOCallWritePPM,
	} {
		if kinds[kind] != 1 {
			t.Fatalf("image call count for %s = %d, want 1", kind, kinds[kind])
		}
	}

	mainFn := program.Functions[0]
	readPPMLet := mainFn.Body.Statements[2].(*ast.LetStmt)
	wantType := &ast.TupleType{Types: []ast.Type{&ast.SliceType{Elem: ast.IntType}, ast.ErrorType}}
	if !ast.TypeEqual(info.ExprTypes[readPPMLet.Value], wantType) {
		t.Fatalf("readPpm type = %s, want ([]int, error)", info.ExprTypes[readPPMLet.Value])
	}
	if info.ExprOrigins[readPPMLet.Value] != OriginFrameOwned {
		t.Fatalf("readPpm origin = %s, want %s", info.ExprOrigins[readPPMLet.Value], OriginFrameOwned)
	}
}

func TestCheckAllowsStandardHTTPPackage(t *testing.T) {
	program := mustLoadProgram(t, `package main
import "http"

func mw(request int) int {
    http.set(request, "user", "alice")
    let u string = http.context(request, "user")
    http.setHeader(request, "X-User", u)
    return 0
}

func handle(request int) int {
    let method string = http.method(request)
    let path string = http.path(request)
    let query string = http.query(request)
    let agent string = http.header(request, "User-Agent")
    let id string = http.param(request, "id")
    let body string = http.body(request)
    http.text(request, 200, method + path + query + agent + id + body)
    http.json(request, 200, "{}")
    http.status(request, 204)
    http.respond(request, 200, "text/plain", "ok")
    return 0
}

func main() int {
    http.use(mw)
    http.useAt("/api", mw)
    http.get("/users/:id", handle)
    http.post("/users", handle)
    http.put("/users", handle)
    http.delete("/users", handle)
    http.patch("/users", handle)
    http.route("OPTIONS", "/users", handle)
    http.notFound(handle)
    http.listen(8080)
    http.serve("127.0.0.1", 8080, 8)
    return 0
}`)

	info, err := Check(program)
	if err != nil {
		t.Fatal(err)
	}

	kinds := map[HTTPCallKind]int{}
	for _, sig := range info.HTTPCalls {
		kinds[sig.Kind]++
	}
	for _, kind := range []HTTPCallKind{
		HTTPCallMethod,
		HTTPCallPath,
		HTTPCallQuery,
		HTTPCallHeader,
		HTTPCallBody,
		HTTPCallParam,
		HTTPCallSet,
		HTTPCallContext,
		HTTPCallSetHeader,
		HTTPCallText,
		HTTPCallJSON,
		HTTPCallStatus,
		HTTPCallRespond,
		HTTPCallUse,
		HTTPCallUseAt,
		HTTPCallGet,
		HTTPCallPost,
		HTTPCallPut,
		HTTPCallDelete,
		HTTPCallPatch,
		HTTPCallRoute,
		HTTPCallNotFound,
		HTTPCallListen,
		HTTPCallServe,
	} {
		if kinds[kind] < 1 {
			t.Fatalf("HTTP call count for %s = %d, want >= 1", kind, kinds[kind])
		}
	}
}

func TestCheckRejectsInvalidHTTPServeCalls(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "expression position",
			src: `package main
import "http"

func main() int {
    return http.serve("127.0.0.1", 8080, 1)
}`,
			want: "http.serve can only be used as a statement",
		},
		{
			name: "non identifier handler in get",
			src: `package main
import "http"

func handle(request int) int {
    return 0
}

func main() int {
    http.get("/", handle(1))
    return 0
}`,
			want: "http.get argument must be a handler function name",
		},
		{
			name: "wrong handler signature in get",
			src: `package main
import "http"

func handle(request string) int {
    return 0
}

func main() int {
    http.get("/", handle)
    return 0
}`,
			want: `http handler "handle" must have signature func handle(request int) int`,
		},
		{
			name: "bad workers type",
			src: `package main
import "http"

func main() int {
    http.serve("127.0.0.1", 8080, "many")
    return 0
}`,
			want: "http.serve workers has type string, want int",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			program := mustLoadProgram(t, tt.src)
			_, err := Check(program)
			if err == nil {
				t.Fatal("expected error")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %q, want it to contain %q", err.Error(), tt.want)
			}
		})
	}
}

func TestCheckRejectsUnsupportedClone(t *testing.T) {
	program := mustParse(t, `package main
func main() int {
    return clone(1)
}`)

	_, err := Check(program)
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "clone does not support int") {
		t.Fatalf("error = %q, want unsupported clone", err.Error())
	}
}

func TestCheckResolvesReturnedViewOwnership(t *testing.T) {
	program := mustParse(t, `package main
func id(xs []int) []int {
    return xs
}
func main() int {
    let xs [2]int = [2]int{1, 2}
    let ys []int = id(xs[:])
    ys[0] = 9
    return ys[0]
}`)

	if _, err := Check(program); err != nil {
		t.Fatalf("view of a local array must stay writable: %v", err)
	}
}

func TestCheckRejectsBlockLocalEscape(t *testing.T) {
	program := mustParse(t, `package main
func main() int {
    if true {
        let x int = 1
    }
    return x
}`)

	_, err := Check(program)
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), `undefined variable "x"`) {
		t.Fatalf("error = %q, want undefined block local", err.Error())
	}
}

func TestCheckRejectsSemanticErrors(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "undefined variable",
			src: `package main
func main() int {
    return missing
}`,
			want: `undefined variable "missing"`,
		},
		{
			name: "undefined function",
			src: `package main
func main() int {
    return missing()
}`,
			want: `undefined function "missing"`,
		},
		{
			name: "duplicate function",
			src: `package main
func main() int {
    return 0
}
func main() int {
    return 0
}`,
			want: `duplicate function "main"`,
		},
		{
			name: "duplicate local",
			src: `package main
func main() int {
    let x int = 1
    let x int = 2
    return x
}`,
			want: `duplicate local variable "x"`,
		},
		{
			name: "wrong argument count",
			src: `package main
func add(a int, b int) int {
    return a + b
}
func main() int {
    return add(1)
}`,
			want: `add expects 2 arguments, got 1`,
		},
		{
			name: "missing main",
			src: `package main
func add(a int, b int) int {
    return a + b
}`,
			want: `missing main function`,
		},
		{
			name: "main parameter",
			src: `package main
func main(x int) int {
    return x
}`,
			want: `main must not have parameters`,
		},
		{
			name: "print arity",
			src: `package main
func main() int {
    print()
    return 0
}`,
			want: `print expects at least 1 argument, got 0`,
		},
		{
			name: "print expression",
			src: `package main
func main() int {
    return print(1)
}`,
			want: `print can only be used as a statement`,
		},
		{
			name: "assign string to int",
			src: `package main
func main() int {
    let x int = "bad"
    return x
}`,
			want: `cannot assign string to int`,
		},
		{
			name: "assign int to string",
			src: `package main
func main() int {
    let x string = 1
    return 0
}`,
			want: `cannot assign int to string`,
		},
		{
			name: "assign bool to int",
			src: `package main
func main() int {
    let x int = true
    return x
}`,
			want: `cannot assign bool to int`,
		},
		{
			name: "return wrong type",
			src: `package main
func bad() bool {
    return "bad"
}
func main() int {
    return 0
}`,
			want: `cannot return string from function returning bool`,
		},
		{
			name: "wrong argument type",
			src: `package main
func takesString(value string) int {
    return 0
}
func main() int {
    return takesString(true)
}`,
			want: `argument 1 to takesString has type bool, want string`,
		},
		{
			name: "mixed string concatenation",
			src: `package main
func main() int {
    let x string = "a" + 1
    return 0
}`,
			want: `operator "+" requires matching numeric operands or string operands, got string and int`,
		},
		{
			name: "bool arithmetic",
			src: `package main
func main() int {
    let x int = true + false
    return x
}`,
			want: `operator "+" requires matching numeric operands or string operands, got bool and bool`,
		},
		{
			name: "if condition not bool",
			src: `package main
func main() int {
    if 1 {
        print("bad")
    }
    return 0
}`,
			want: `if condition must be bool, got int`,
		},
		{
			name: "for condition not bool",
			src: `package main
func main() int {
    for "bad" {
        print("bad")
    }
    return 0
}`,
			want: `for condition must be bool, got string`,
		},
		{
			name: "for init local outside loop",
			src: `package main
func main() int {
    for let i int = 0; i < 3; i = i + 1 {
        print(i)
    }
    return i
}`,
			want: `undefined variable "i"`,
		},
		{
			name: "assignment undefined variable",
			src: `package main
func main() int {
    missing = 1
    return 0
}`,
			want: `undefined variable "missing"`,
		},
		{
			name: "assignment wrong type",
			src: `package main
func main() int {
    let x float = 1.0
    x = 1
    return 0
}`,
			want: `cannot assign int to float`,
		},
		{
			name: "mixed numeric arithmetic",
			src: `package main
func main() int {
    let x float = 1.0 + 1
    return 0
}`,
			want: `operator "+" requires matching numeric operands or string operands, got float and int`,
		},
		{
			name: "mixed numeric comparison",
			src: `package main
func main() int {
    let ok bool = 1.0 == 1
    return 0
}`,
			want: `operator "==" requires matching comparable operands, got float and int`,
		},
		{
			name: "string in wrong type",
			src: `package main
func main() int {
    let ok bool = "x" in 1
    return 0
}`,
			want: `operator "in" requires string operands, got string and int`,
		},
		{
			name: "array literal length mismatch",
			src: `package main
func main() int {
    let xs [2]int = [2]int{1}
    return 0
}`,
			want: `array literal for [2]int has 1 elements, want 2`,
		},
		{
			name: "invalid index type",
			src: `package main
func main() int {
    let xs [1]int = [1]int{1}
    return xs[true]
}`,
			want: `index must be int, got bool`,
		},
		{
			name: "invalid slice bound type",
			src: `package main
func main() int {
    let xs [1]int = [1]int{1}
    let ys []int = xs["bad":]
    return 0
}`,
			want: `slice start must be int, got string`,
		},
		{
			name: "append wrong value type",
			src: `package main
func main() int {
    let xs list[int] = list[int]{}
    append(xs, "bad")
    return 0
}`,
			want: `append value has type string, want int`,
		},
		{
			name: "append expression",
			src: `package main
func main() int {
    let xs list[int] = list[int]{}
    return append(xs, 1)
}`,
			want: `append can only be used as a statement`,
		},
		{
			name: "string index assignment",
			src: `package main
func main() int {
    let text string = "abc"
    text[0] = "x"
    return 0
}`,
			want: `cannot assign through string index`,
		},
		{
			name: "make non-slice",
			src: `package main
func main() int {
    let x int = make(int, 1)
    return x
}`,
			want: `make expects slice type, got int`,
		},
		{
			name: "readLine arity",
			src: `package main
import "io"

func main() int {
    let line string = io.readLine("prompt")
    return 0
}`,
			want: `io.readLine expects 0 arguments, got 1`,
		},
		{
			name: "env arity",
			src: `package main
import "io"

func main() int {
    let env map[string]string = io.env("PORT")
    return 0
}`,
			want: `io.env expects 0 arguments, got 1`,
		},
		{
			name: "readFile path type",
			src: `package main
import "io"

func main() int {
    let text string, err error = io.readFile(1)
    return 0
}`,
			want: `io.readFile path has type int, want string`,
		},
		{
			name: "createDir path type",
			src: `package main
import "io"

func main() int {
    let err error = io.createDir(true)
    return 0
}`,
			want: `io.createDir path has type bool, want string`,
		},
		{
			name: "readDir path type",
			src: `package main
import "io"

func main() int {
    let entries list[string], err error = io.readDir(10)
    return 0
}`,
			want: `io.readDir path has type int, want string`,
		},
		{
			name: "writeFile expression",
			src: `package main
import "io"

func main() int {
    return io.writeFile("out.txt", "contents")
}`,
			want: `cannot return error from function returning int`,
		},
		{
			name: "readCsv columns type",
			src: `package main
import "csv"

func main() int {
    let cells list[string], err error = csv.read("in.csv", "2")
    return 0
}`,
			want: `csv.read columns has type string, want int`,
		},
		{
			name: "writeCsv cells type",
			src: `package main
import "csv"

func main() int {
    let cells list[int] = list[int]{1}
    let err error = csv.write("out.csv", cells, 1)
    return 0
}`,
			want: `csv.write cells has type list[int], want list[string]`,
		},
		{
			name: "legacy io builtin",
			src: `package main
func main() int {
    let text string = readFile("in.txt")
    return len(text)
}`,
			want: `undefined function "readFile"; use io.readFile after import "io"`,
		},
		{
			name: "tuple parameter rejected",
			src: `package main
func f(x (int, int)) int {
    return 0
}
func main() int { return 0 }`,
			want: `tuple types can only be used as function return types`,
		},
		{
			name: "tuple variable rejected",
			src: `package main
func pair() (int, int) { return 1, 2 }
func main() int {
    let x (int, int) = pair()
    return 0
}`,
			want: `tuple types can only be used as function return types`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			program := mustParseOrLoadProgram(t, tt.src)
			_, err := Check(program)
			if err == nil {
				t.Fatal("expected error")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %q, want it to contain %q", err.Error(), tt.want)
			}
		})
	}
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

func TestCheckRejectsBreakAndContinueOutsideLoop(t *testing.T) {
	_, err := Check(mustParse(t, `package main
func main() int {
    break
    return 0
}`))
	if err == nil || !strings.Contains(err.Error(), "break outside of a loop") {
		t.Fatalf("error = %v, want break outside", err)
	}

	_, err = Check(mustParse(t, `package main
func main() int {
    continue
    return 0
}`))
	if err == nil || !strings.Contains(err.Error(), "continue outside of a loop") {
		t.Fatalf("error = %v, want continue outside", err)
	}
}

func TestCheckRejectsNonBoolLogicalOperands(t *testing.T) {
	_, err := Check(mustParse(t, `package main
func main() int {
    let bad bool = 1 && 2
    return 0
}`))
	if err == nil || !strings.Contains(err.Error(), "requires bool operands") {
		t.Fatalf("error = %v, want bool operands", err)
	}
}

func TestCheckRejectsFloatRemainder(t *testing.T) {
	_, err := Check(mustParse(t, `package main
func main() int {
    let bad float = 1.5 % 2.0
    return 0
}`))
	if err == nil || !strings.Contains(err.Error(), "requires matching integer operands") {
		t.Fatalf("error = %v, want matching integer operands", err)
	}
}

func TestCheckPrefixOperators(t *testing.T) {
	info, err := Check(mustParse(t, `package main
func main() int {
    let n int = -3
    let f float = -1.5
    let flag bool = !false
    let grouped bool = !(n == 0)
    print(n, f, flag, grouped)
    return 0
}`))
	if err != nil {
		t.Fatal(err)
	}
	if info == nil {
		t.Fatal("missing type info")
	}

	_, err = Check(mustParse(t, `package main
func main() int {
    let bad bool = !1
    return 0
}`))
	if err == nil || !strings.Contains(err.Error(), "requires a bool operand") {
		t.Fatalf("error = %v, want bool operand", err)
	}

	_, err = Check(mustParse(t, `package main
func main() int {
    let bad int = -true
    return 0
}`))
	if err == nil || !strings.Contains(err.Error(), "requires a numeric operand") {
		t.Fatalf("error = %v, want numeric operand", err)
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

func mustParseOrLoadProgram(t *testing.T, src string) *ast.Program {
	t.Helper()

	if strings.Contains(src, "\nimport ") {
		return mustLoadProgram(t, src)
	}
	return mustParse(t, src)
}

func TestTypeCheckMultiReturnAndErrors(t *testing.T) {
	src := `package main

import "errors"

func divide(a int, b int) (int, error) {
    if b == 0 {
        return 0, errors.new("division by zero")
    }
    return a / b, nil
}

func main() int {
    let result int, err error = divide(10, 2)
    if err != nil {
        print(errors.message(err))
        return 1
    }
    print(err)
    let _, err2 error = divide(10, 0)
    let _ int, _ error = divide(20, 2)
    result, err = divide(30, 3)
    _, err = divide(40, 4)
    return 0
}
`
	program := mustParseOrLoadProgram(t, src)
	info, err := Check(program)
	if err != nil {
		t.Fatalf("unexpected type check error: %v", err)
	}
	if info == nil {
		t.Fatal("info is nil")
	}
}

func TestTypeCheckRejectsBareErrorAndMultiReturnCalls(t *testing.T) {
	src := `package main

func fail() error {
    return nil
}

func main() int {
    fail()
    return 0
}
`
	program := mustParseOrLoadProgram(t, src)
	_, err := Check(program)
	if err == nil {
		t.Fatal("expected type check error for bare call to error-returning function")
	}

	src2 := `package main

func pair() (int, int) {
    return 1, 2
}

func main() int {
    pair()
    return 0
}
`
	program2 := mustParseOrLoadProgram(t, src2)
	_, err2 := Check(program2)
	if err2 == nil {
		t.Fatal("expected type check error for bare call to multi-return function")
	}
}

func TestTypeCheckStructsPointersAndMaps(t *testing.T) {
	src := `package main

type Node struct {
    val int
    next *Node
}

func setNext(n *Node, next *Node) int {
    n.next = next
    return 0
}

func insert(mut m map[string]int, k string, v int) int {
    m[k] = v
    return len(m)
}

func main() int {
    let head Node = Node{val: 1, next: nil}
    let second *Node = &Node{val: 2}
    let third *Node = new(Node)
    *third = Node{val: 3}
    setNext(&head, second)
    setNext(second, third)
    if head.next != nil && head.next.next == third {
        head.next.val = 20
    }
    let m map[string]int = map[string]int{"a": 1}
    insert(m, "b", 2)
    let val int, ok bool = m["b"]
    if ok {
        delete(m, "a")
    }
    let ks list[string] = keys(m)
    let vs list[int] = values(m)
    let cloned map[string]int = clone(m)
    return val + len(ks) + len(vs) + len(cloned)
}
`
	program := mustParseOrLoadProgram(t, src)
	info, err := Check(program)
	if err != nil {
		t.Fatalf("unexpected type check error: %v", err)
	}
	if len(info.Structs) != 1 {
		t.Fatalf("expected 1 struct, got %d", len(info.Structs))
	}
	if len(info.DeleteCalls) != 1 || len(info.KeysCalls) != 1 || len(info.ValuesCalls) != 1 || len(info.MapLookups) != 1 {
		t.Fatalf("unexpected map call metadata: delete=%d keys=%d values=%d lookups=%d",
			len(info.DeleteCalls), len(info.KeysCalls), len(info.ValuesCalls), len(info.MapLookups))
	}
}

func TestTypeCheckRejectsInvalidStructsPointersAndMaps(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "recursive value struct",
			src: `package main
type Bad struct {
    self Bad
}
func main() int {
    return 0
}`,
			want: `invalid recursive struct "Bad"`,
		},
		{
			name: "invalid map key type",
			src: `package main
func main() int {
    let m map[float]int = make(map[float]int)
    return 0
}`,
			want: `invalid map key type float`,
		},
		{
			name: "non-mut map parameter mutation",
			src: `package main
func put(m map[string]int) int {
    m["a"] = 1
    return 0
}
func main() int {
    return 0
}`,
			want: `cannot mutate parameter-owned collection`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			program := mustParseOrLoadProgram(t, tt.src)
			_, err := Check(program)
			if err == nil {
				t.Fatal("expected error")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %q, want substring %q", err.Error(), tt.want)
			}
		})
	}
}

func TestCheckLoopPostAfterUnconditionalBreak(t *testing.T) {
	_, err := Check(mustParse(t, `package main
func main() int {
    for let i int = 0; i < 1; i = missing { break }
    return 0
}`))
	if err == nil || !strings.Contains(err.Error(), `undefined variable "missing"`) {
		t.Fatalf("error = %v, want undefined variable in loop post", err)
	}

	program := mustParse(t, `package main
func run(xs list[int]) int {
    let items list[int] = list[int]{}
    for ; true; items = xs { break }
    append(items, 1)
    return len(items)
}
func main() int { return 0 }`)
	info, err := Check(program)
	if err != nil {
		t.Fatal(err)
	}
	post := program.Functions[0].Body.Statements[1].(*ast.ForStmt).Post.(*ast.AssignStmt)
	if info.ExprTypes[post.Value] == nil {
		t.Fatal("missing type information for the unreachable post")
	}
}

func TestCheckRejectsConditionalBorrowedMutation(t *testing.T) {
	for _, tt := range []struct{ name, body string }{
		{"branch", `if flag { a = xs }
    append(a, 1)`},
		{"continue", `for flag {
        append(a, 1)
        a = xs
        continue
    }`},
		{"post", `for ; flag; a = xs {
        append(a, 1)
    }`},
		{"later iteration", `for flag {
        append(a, 1)
        a = b
        b = xs
    }`},
		{"break", `for flag {
        a = xs
        break
    }
    append(a, 1)`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Check(mustParse(t, `package main
func run(xs list[int], flag bool) int {
    let a list[int] = list[int]{}
    let b list[int] = list[int]{}
    `+tt.body+`
    return len(a)
}
func main() int { return 0 }`))
			if err == nil || !strings.Contains(err.Error(), "cannot mutate") {
				t.Fatalf("error = %v, want invalid mutation", err)
			}
		})
	}
}

func TestCheckCollectionElementMutability(t *testing.T) {
	for _, statement := range []string{
		"xs[0].n = 1",
		"let p *int = &xs[0].n",
		"let p *Item = &xs[0]",
		"let p *list[Item] = &xs",
		"append(xs[0].values, 1)",
	} {
		t.Run(statement, func(t *testing.T) {
			src := `package main
type Item struct { n int, values list[int] }
func run(xs list[Item]) int {
    ` + statement + `
    return 0
}
func main() int { return 0 }`
			_, err := Check(mustParse(t, src))
			if err == nil || !strings.Contains(err.Error(), "cannot mutate parameter-owned collection") {
				t.Fatalf("error = %v, want invalid mutation", err)
			}
			if _, err := Check(mustParse(t, strings.Replace(src, "run(xs", "run(mut xs", 1))); err != nil {
				t.Fatalf("mut parameter rejected: %v", err)
			}
		})
	}
}

func TestCheckMapLookupPreservesBorrowedValue(t *testing.T) {
	for _, lookup := range []string{
		"let items list[int], ok bool = m[1]",
		"let items list[int] = list[int]{}\n    items, _ = m[1]",
	} {
		src := `package main
func run(m map[int]list[int]) int {
    ` + lookup + `
    append(items, 1)
    return 0
}
func main() int { return 0 }`
		if _, err := Check(mustParse(t, src)); err == nil || !strings.Contains(err.Error(), "cannot mutate parameter-owned collection") {
			t.Fatalf("lookup %q: error = %v, want invalid mutation", lookup, err)
		}
		if _, err := Check(mustParse(t, strings.Replace(src, "run(m", "run(mut m", 1))); err != nil {
			t.Fatalf("mut map rejected: %v", err)
		}
	}
}

func TestCheckBorrowedStructCollections(t *testing.T) {
	for _, test := range []struct{ params, setup string }{
		{"b Box", ""},
		{"xs list[int]", "let b Box = Box{items: xs}"},
		{"xs list[int]", "let b Box = Box{items: list[int]{}}\n    b.items = xs"},
	} {
		src := `package main
type Box struct { items list[int] }
func change(` + test.params + `) int {
    ` + test.setup + `
    append(b.items, 42)
    return 0
}
func main() int { return 0 }`
		if _, err := Check(mustParse(t, src)); err == nil || !strings.Contains(err.Error(), "cannot mutate") {
			t.Fatalf("parameter %s: got %v, want invalid mutation", test.params, err)
		}
		if _, err := Check(mustParse(t, strings.Replace(src, "append(b.items", "let own list[int] = clone(b.items)\n    append(own", 1))); err != nil {
			t.Fatalf("cloned list rejected: %v", err)
		}
	}
}

func TestCheckBorrowedCollectionInLiteral(t *testing.T) {
	for _, typ := range []string{"list[list[int]]", "[1]list[int]", "map[int]list[int]"} {
		value := "xs"
		if strings.HasPrefix(typ, "map") {
			value = "0: xs"
		}
		src := `package main
func change(xs list[int]) int {
    let nested ` + typ + ` = ` + typ + `{` + value + `}
    append(nested[0], 42)
    return 0
}
func main() int { return 0 }`
		if _, err := Check(mustParse(t, src)); err == nil || !strings.Contains(err.Error(), "cannot mutate") {
			t.Fatalf("%s: got %v, want invalid mutation", typ, err)
		}
	}
}

func TestCheckCollectionStoreThroughAlias(t *testing.T) {
	for _, store := range []string{"append(rows, xs)", "rows[0] = xs"} {
		src := `package main
func change(xs list[int]) int {
    let rows list[list[int]] = list[list[int]]{list[int]{}}
    let alias list[list[int]] = rows
    ` + store + `
    append(alias[0], 42)
    return 0
}
func main() int { return 0 }`
		if _, err := Check(mustParse(t, src)); err == nil || !strings.Contains(err.Error(), "use clone") {
			t.Fatalf("store %q: got %v, want invalid store", store, err)
		}
		cloned := strings.Replace(src, store, strings.Replace(store, "xs", "clone(xs)", 1), 1)
		if _, err := Check(mustParse(t, cloned)); err != nil {
			t.Fatalf("store %q with clone: %v", store, err)
		}
	}
}

func TestCheckStringsBuilder(t *testing.T) {
	src := `package main
import "strings"

func addPart(b *strings.Builder, part string) int {
    strings.append(b, part)
    return strings.len(b)
}

func main() int {
    let b *strings.Builder = strings.builder()
    let n int = addPart(b, "hi")
    let out string = strings.build(b)
    strings.reset(b)
    print(n, " ", out)
    return 0
}`
	if _, err := Check(mustParseOrLoadProgram(t, src)); err != nil {
		t.Fatalf("valid strings.Builder rejected: %v", err)
	}
	for _, bad := range []struct {
		expr string
		want string
	}{
		{`let b strings.Builder = strings.Builder{}`, "cannot instantiate strings.Builder directly"},
		{`let b *strings.Builder = new(strings.Builder)`, "cannot allocate strings.Builder with new"},
	} {
		src := "package main\nimport \"strings\"\nfunc main() int {\n" + bad.expr + "\nreturn 0\n}"
		if _, err := Check(mustParseOrLoadProgram(t, src)); err == nil || !strings.Contains(err.Error(), bad.want) {
			t.Fatalf("%q: got %v, want %q", bad.expr, err, bad.want)
		}
	}
}
