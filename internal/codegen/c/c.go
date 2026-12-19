package c

import (
	"bytes"
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
	runtimec "github.com/claudioscheer/trux/internal/runtime/c"
	"github.com/claudioscheer/trux/internal/token"
	semtypes "github.com/claudioscheer/trux/internal/types"
)

const (
	durableArena = "trux_ctx->arena"
	frameArena   = "&trux_frame"
	resultArena  = "trux_result_arena"
)

var runtimeTuples = map[string]bool{
	"trux_tuple_string_error":      true,
	"trux_tuple_list_string_error": true,
	"trux_tuple_slice_int_error":   true,
}

// C parses the magnitude before applying unary minus. The magnitude of
// INT64_MIN does not fit a signed 64-bit decimal literal.
func intLiteral(value string) string {
	if value == "-9223372036854775808" {
		return "INT64_MIN"
	}
	return value
}

type funcEmitter struct {
	gpuAllocation      bool
	program            *ir.Program
	opts               Options
	fn                 *ir.Func
	temp               int
	loops              []string
	loopID             int
	marks              int
	scratch            string
	directResultLocals map[string]bool
}

func (e *funcEmitter) pushLoop() string {
	label := fmt.Sprintf("trux_continue_%d", e.loopID)
	e.loopID++
	e.loops = append(e.loops, label)
	return label
}

func (e *funcEmitter) popLoop() {
	e.loops = e.loops[:len(e.loops)-1]
}

func functionNeedsFrame(fn *ir.Func) bool {
	return stmtsNeedFrame(fn.Body)
}

func stmtsNeedFrame(stmts []ir.Stmt) bool {
	for _, stmt := range stmts {
		if stmt != nil && stmtNeedsFrame(stmt) {
			return true
		}
	}
	return false
}

func stmtNeedsFrame(stmt ir.Stmt) bool {
	switch stmt := stmt.(type) {
	case *ir.LetStmt:
		for _, binding := range stmt.Bindings {
			if binding.Local != nil && binding.Local.AddressTaken {
				return true
			}
		}
		return exprNeedsFrame(stmt.Value)
	case *ir.ReturnStmt:
		for _, val := range returnExprs(stmt) {
			if exprNeedsFrame(val) {
				return true
			}
		}
		return false
	case *ir.AssignStmt:
		return exprNeedsFrame(stmt.Value)
	case *ir.IndexAssignStmt, *ir.AppendStmt:
		return true
	case *ir.FieldAssignStmt:
		return exprNeedsFrame(stmt.Target) || exprNeedsFrame(stmt.Value)
	case *ir.DerefAssignStmt:
		return exprNeedsFrame(stmt.Target) || exprNeedsFrame(stmt.Value)
	case *ir.DeleteStmt:
		return exprNeedsFrame(stmt.Map) || exprNeedsFrame(stmt.Key)
	case *ir.IfStmt:
		return exprNeedsFrame(stmt.Condition) || stmtsNeedFrame(stmt.Then) || stmtsNeedFrame(stmt.Else)
	case *ir.ForStmt:
		return stmtNeedsFrame(stmt.Init) || exprNeedsFrame(stmt.Condition) || stmtsNeedFrame(stmt.Body) || stmtNeedsFrame(stmt.Post)
	case *ir.BreakStmt, *ir.ContinueStmt, *ir.GPUSyncStmt:
		return false
	case *ir.PrintStmt:
		for _, arg := range stmt.Args {
			if exprNeedsFrame(arg) {
				return true
			}
		}
		return false
	case *ir.AssertStmt:
		return exprNeedsFrame(stmt.Condition) || exprNeedsFrame(stmt.Message)
	case *ir.WriteFileStmt:
		return exprNeedsFrame(stmt.Path) || exprNeedsFrame(stmt.Contents)
	case *ir.WriteCSVStmt:
		return exprNeedsFrame(stmt.Path) || exprNeedsFrame(stmt.Cells) || exprNeedsFrame(stmt.Columns)
	case *ir.WritePPMStmt:
		return exprNeedsFrame(stmt.Path) || exprNeedsFrame(stmt.Pixels) || exprNeedsFrame(stmt.Width) || exprNeedsFrame(stmt.Height)
	case *ir.GPUCopyStmt:
		return exprNeedsFrame(stmt.First) || exprNeedsFrame(stmt.Second)
	case *ir.GPUFreeStmt:
		return exprNeedsFrame(stmt.Buffer)
	case *ir.GPULaunchStmt:
		return true
	case *ir.TimeSleepStmt:
		return exprNeedsFrame(stmt.Millis)
	case *ir.HTTPServeStmt, *ir.HTTPListenStmt, *ir.HTTPRouteStmt, *ir.HTTPUseStmt, *ir.HTTPNotFoundStmt:
		return true
	case *ir.HTTPRespondStmt:
		return exprNeedsFrame(stmt.Request) || exprNeedsFrame(stmt.Status) || exprNeedsFrame(stmt.ContentType) || exprNeedsFrame(stmt.Body)
	case *ir.HTTPTextStmt:
		return exprNeedsFrame(stmt.Request) || exprNeedsFrame(stmt.Status) || exprNeedsFrame(stmt.Body)
	case *ir.HTTPJSONStmt:
		return exprNeedsFrame(stmt.Request) || exprNeedsFrame(stmt.Status) || exprNeedsFrame(stmt.Body)
	case *ir.HTTPStatusStmt:
		return exprNeedsFrame(stmt.Request) || exprNeedsFrame(stmt.Status)
	case *ir.HTTPSetStmt:
		return exprNeedsFrame(stmt.Request) || exprNeedsFrame(stmt.Key) || exprNeedsFrame(stmt.Val)
	case *ir.HTTPSetHeaderStmt:
		return exprNeedsFrame(stmt.Request) || exprNeedsFrame(stmt.Name) || exprNeedsFrame(stmt.Val)
	case *ir.ExprStmt:
		return exprNeedsFrame(stmt.Expr)
	default:
		return true
	}
}

func exprNeedsFrame(expr ir.Expr) bool {
	if expr == nil {
		return false
	}
	switch expr := expr.(type) {
	case *ir.IdentExpr, *ir.IntLiteral, *ir.FloatLiteral, *ir.StringLiteral, *ir.BoolLiteral, *ir.NilLiteral, *ir.GPUCoordExpr, *ir.TimeNowExpr:
		return false
	case *ir.ReadIntExpr, *ir.ReadFloatExpr, *ir.ReadBoolExpr:
		return true
	case *ir.ImageDimensionExpr:
		return exprNeedsFrame(expr.Path)
	case *ir.PathQueryExpr:
		return exprNeedsFrame(expr.Path)
	case *ir.ArrayLiteral, *ir.ListLiteral, *ir.StructLiteral, *ir.MapLiteral, *ir.NewExpr, *ir.KeysExpr, *ir.ValuesExpr, *ir.MakeExpr, *ir.CloneExpr, *ir.ReadLineExpr, *ir.ReadFileExpr, *ir.ReadCSVExpr, *ir.ReadPPMExpr, *ir.HTTPRequestStringExpr, *ir.GPUAllocExpr, *ir.GPUFromExpr, *ir.CreateDirExpr, *ir.RemoveExpr, *ir.ReadDirExpr, *ir.EnvExpr:
		return true
	case *ir.FieldExpr:
		return exprNeedsFrame(expr.Object)
	case *ir.MapLookupExpr:
		return exprNeedsFrame(expr.Map) || exprNeedsFrame(expr.Key)
	case *ir.CallExpr:
		if isDynamicType(expr.Type()) {
			return true
		}
		for _, arg := range expr.Args {
			if exprNeedsFrame(arg) {
				return true
			}
		}
		return false
	case *ir.MathCallExpr:
		return exprNeedsFrame(expr.Arg)
	case *ir.SQLiteCallExpr:
		if isDynamicType(expr.Type()) {
			return true
		}
		for _, arg := range expr.Args {
			if exprNeedsFrame(arg) {
				return true
			}
		}
		return false
	case *ir.JSONCallExpr:
		if isDynamicType(expr.Type()) {
			return true
		}
		for _, arg := range expr.Args {
			if exprNeedsFrame(arg) {
				return true
			}
		}
		return false
	case *ir.JWTCallExpr:
		if isDynamicType(expr.Type()) {
			return true
		}
		for _, arg := range expr.Args {
			if exprNeedsFrame(arg) {
				return true
			}
		}
		return false
	case *ir.StringsCallExpr:
		if isDynamicType(expr.Type()) {
			return true
		}
		for _, arg := range expr.Args {
			if exprNeedsFrame(arg) {
				return true
			}
		}
		return false
	case *ir.BinaryExpr:
		if expr.Operator == "+" && ast.TypeEqual(expr.Type(), ast.StringType) {
			return true
		}
		return exprNeedsFrame(expr.Left) || exprNeedsFrame(expr.Right)
	case *ir.UnaryExpr:
		if expr.Operator == "&" {
			return true
		}
		return exprNeedsFrame(expr.Operand)
	case *ir.LenExpr:
		return exprNeedsFrame(expr.Value)
	case *ir.IndexExpr:
		return exprNeedsFrame(expr.Collection) || exprNeedsFrame(expr.Index)
	case *ir.SliceExpr:
		return exprNeedsFrame(expr.Collection) || exprNeedsFrame(expr.Start) || exprNeedsFrame(expr.End)
	default:
		return true
	}
}

func loopHasContinue(stmts []ir.Stmt) bool {
	for _, stmt := range stmts {
		switch stmt := stmt.(type) {
		case *ir.ContinueStmt:
			return true
		case *ir.IfStmt:
			if loopHasContinue(stmt.Then) || loopHasContinue(stmt.Else) {
				return true
			}
		}
	}
	return false
}

// forLoopCanRewind reports whether memory allocated by this loop dies at the
// end of the iteration. A return copies its value out and jumps to the
// epilogue, so it does not by itself keep the loop from rewinding.
func forLoopCanRewind(program *ir.Program, stmt *ir.ForStmt) bool {
	return forLoopAllocates(stmt) && !iterationPublishesFrame(program, stmt, map[*ir.BlockLocal]bool{})
}

func iterationPublishesFrame(program *ir.Program, stmt *ir.ForStmt, tainted map[*ir.BlockLocal]bool) bool {
	// Only declarations in the body die at the end of this iteration.
	// A nested loop can publish a pointer saved in a previous iteration.
	declared := map[*ir.BlockLocal]bool{}
	return exprPublishesFrame(program, stmt.Condition, declared, tainted) ||
		stmtsPublishFrame(program, stmt.Body, declared, tainted) ||
		(stmt.Post != nil && stmtPublishesFrame(program, stmt.Post, declared, tainted))
}

func forLoopAllocates(stmt *ir.ForStmt) bool {
	return exprNeedsFrame(stmt.Condition) || stmtsAllocateInLoop(stmt.Body) || stmtAllocatesInLoop(stmt.Post)
}

func stmtsAllocateInLoop(stmts []ir.Stmt) bool {
	for _, stmt := range stmts {
		if stmt != nil && stmtAllocatesInLoop(stmt) {
			return true
		}
	}
	return false
}

func stmtAllocatesInLoop(stmt ir.Stmt) bool {
	if stmt == nil {
		return false
	}
	switch stmt := stmt.(type) {
	case *ir.AppendStmt:
		return exprNeedsFrame(stmt.Value) || exprNeedsFrame(stmt.List)
	case *ir.IndexAssignStmt:
		return exprNeedsFrame(stmt.Value) || exprNeedsFrame(stmt.Target.Collection) || exprNeedsFrame(stmt.Target.Index)
	case *ir.ForStmt:
		return stmtAllocatesInLoop(stmt.Init) || forLoopAllocates(stmt)
	default:
		return stmtNeedsFrame(stmt)
	}
}

func stmtsPublishFrame(program *ir.Program, stmts []ir.Stmt, declared map[*ir.BlockLocal]bool, tainted map[*ir.BlockLocal]bool) bool {
	for _, stmt := range stmts {
		if stmt != nil && stmtPublishesFrame(program, stmt, declared, tainted) {
			return true
		}
	}
	return false
}

func localStructFieldRoot(expr ir.Expr) (*ir.BlockLocal, bool) {
	for {
		switch target := expr.(type) {
		case *ir.FieldExpr:
			if _, isPtr := target.Object.Type().(*ast.PointerType); isPtr {
				return nil, false
			}
			expr = target.Object
		case *ir.IdentExpr:
			return target.Local, target.Local != nil && !target.Local.AddressTaken
		default:
			return nil, false
		}
	}
}

func stmtPublishesFrame(program *ir.Program, stmt ir.Stmt, declared map[*ir.BlockLocal]bool, tainted map[*ir.BlockLocal]bool) bool {
	switch stmt := stmt.(type) {
	case *ir.LetStmt:
		if exprPublishesFrame(program, stmt.Value, declared, tainted) {
			return true
		}
		refs := valueReferencesFrame(program, stmt.Value, tainted)
		for _, binding := range stmt.Bindings {
			if binding.Local != nil {
				declared[binding.Local] = true
				if refs && (binding.Type == nil || isDynamicType(binding.Type)) {
					tainted[binding.Local] = true
				}
			}
		}
		return false
	case *ir.AssignStmt:
		if exprPublishesFrame(program, stmt.Value, declared, tainted) {
			return true
		}
		refs := valueReferencesFrame(program, stmt.Value, tainted)
		tuple, isTuple := stmt.Value.Type().(*ast.TupleType)
		for i, target := range stmt.Targets {
			if target.Name == "_" {
				continue
			}
			targetRefs := refs
			if isTuple && i < len(tuple.Types) && !isDynamicType(tuple.Types[i]) {
				targetRefs = false
			}
			if !declared[target.Local] {
				if targetRefs {
					return true
				}
				continue
			}
			if targetRefs {
				tainted[target.Local] = true
			} else {
				delete(tainted, target.Local)
			}
		}
		return false
	case *ir.AppendStmt:
		if exprPublishesFrame(program, stmt.List, declared, tainted) || exprPublishesFrame(program, stmt.Value, declared, tainted) {
			return true
		}
		return valueReferencesFrame(program, stmt.Value, tainted)
	case *ir.IndexAssignStmt:
		if exprPublishesFrame(program, stmt.Target.Collection, declared, tainted) || exprPublishesFrame(program, stmt.Target.Index, declared, tainted) || exprPublishesFrame(program, stmt.Value, declared, tainted) {
			return true
		}
		if _, isMap := stmt.Target.Collection.Type().(*ast.MapType); isMap && valueReferencesFrame(program, stmt.Target.Index, tainted) {
			return true
		}
		return valueReferencesFrame(program, stmt.Value, tainted)
	case *ir.FieldAssignStmt:
		if exprPublishesFrame(program, stmt.Target, declared, tainted) || exprPublishesFrame(program, stmt.Value, declared, tainted) {
			return true
		}
		if !valueReferencesFrame(program, stmt.Value, tainted) {
			return false
		}
		if local, ok := localStructFieldRoot(stmt.Target); ok && declared[local] {
			tainted[local] = true
			return false
		}
		return true
	case *ir.DerefAssignStmt:
		if exprPublishesFrame(program, stmt.Target, declared, tainted) || exprPublishesFrame(program, stmt.Value, declared, tainted) {
			return true
		}
		return valueReferencesFrame(program, stmt.Value, tainted)
	case *ir.DeleteStmt:
		return exprPublishesFrame(program, stmt.Map, declared, tainted) || exprPublishesFrame(program, stmt.Key, declared, tainted)
	case *ir.IfStmt:
		if exprPublishesFrame(program, stmt.Condition, declared, tainted) {
			return true
		}
		thenDeclared := maps.Clone(declared)
		thenTainted := maps.Clone(tainted)
		if stmtsPublishFrame(program, stmt.Then, thenDeclared, thenTainted) {
			return true
		}
		elseDeclared := maps.Clone(declared)
		elseTainted := maps.Clone(tainted)
		if stmtsPublishFrame(program, stmt.Else, elseDeclared, elseTainted) {
			return true
		}
		for local := range declared {
			if thenTainted[local] || elseTainted[local] {
				tainted[local] = true
			} else {
				delete(tainted, local)
			}
		}
		return false
	case *ir.ForStmt:
		if stmt.Init != nil && stmtPublishesFrame(program, stmt.Init, declared, tainted) {
			return true
		}
		return iterationPublishesFrame(program, stmt, maps.Clone(tainted))
	case *ir.ReturnStmt:
		for _, val := range returnExprs(stmt) {
			if exprPublishesFrame(program, val, declared, tainted) {
				return true
			}
		}
		return false
	case *ir.PrintStmt:
		for _, arg := range stmt.Args {
			if exprPublishesFrame(program, arg, declared, tainted) {
				return true
			}
		}
		return false
	case *ir.AssertStmt:
		return exprPublishesFrame(program, stmt.Condition, declared, tainted) || exprPublishesFrame(program, stmt.Message, declared, tainted)
	case *ir.ExprStmt:
		return exprPublishesFrame(program, stmt.Expr, declared, tainted)
	case *ir.WriteFileStmt:
		return exprPublishesFrame(program, stmt.Path, declared, tainted) || exprPublishesFrame(program, stmt.Contents, declared, tainted)
	case *ir.WriteCSVStmt:
		return exprPublishesFrame(program, stmt.Path, declared, tainted) || exprPublishesFrame(program, stmt.Cells, declared, tainted) || exprPublishesFrame(program, stmt.Columns, declared, tainted)
	case *ir.WritePPMStmt:
		return exprPublishesFrame(program, stmt.Path, declared, tainted) || exprPublishesFrame(program, stmt.Pixels, declared, tainted) || exprPublishesFrame(program, stmt.Width, declared, tainted) || exprPublishesFrame(program, stmt.Height, declared, tainted)
	case *ir.TimeSleepStmt:
		return exprPublishesFrame(program, stmt.Millis, declared, tainted)
	case *ir.BreakStmt, *ir.ContinueStmt, *ir.GPUSyncStmt:
		return false
	case *ir.GPUCopyStmt, *ir.GPUFreeStmt, *ir.GPULaunchStmt, *ir.HTTPServeStmt, *ir.HTTPListenStmt, *ir.HTTPRouteStmt, *ir.HTTPUseStmt, *ir.HTTPNotFoundStmt, *ir.HTTPSetStmt, *ir.HTTPSetHeaderStmt, *ir.HTTPTextStmt, *ir.HTTPJSONStmt, *ir.HTTPStatusStmt, *ir.HTTPRespondStmt:
		return true
	default:
		return true
	}
}

func exprPublishesFrame(program *ir.Program, expr ir.Expr, declared map[*ir.BlockLocal]bool, tainted map[*ir.BlockLocal]bool) bool {
	if expr == nil {
		return false
	}
	switch expr := expr.(type) {
	case *ir.IdentExpr, *ir.IntLiteral, *ir.FloatLiteral, *ir.StringLiteral, *ir.BoolLiteral, *ir.NilLiteral, *ir.NewExpr, *ir.GPUCoordExpr, *ir.TimeNowExpr, *ir.ReadLineExpr, *ir.ReadIntExpr, *ir.ReadFloatExpr, *ir.ReadBoolExpr, *ir.EnvExpr:
		return false
	case *ir.FieldExpr:
		return exprPublishesFrame(program, expr.Object, declared, tainted)
	case *ir.MapLookupExpr:
		return exprPublishesFrame(program, expr.Map, declared, tainted) || exprPublishesFrame(program, expr.Key, declared, tainted)
	case *ir.KeysExpr:
		return exprPublishesFrame(program, expr.Map, declared, tainted)
	case *ir.ValuesExpr:
		return exprPublishesFrame(program, expr.Map, declared, tainted)
	case *ir.StructLiteral:
		for _, f := range expr.Fields {
			if exprPublishesFrame(program, f.Value, declared, tainted) {
				return true
			}
		}
		return false
	case *ir.MapLiteral:
		for _, entry := range expr.Entries {
			if exprPublishesFrame(program, entry.Key, declared, tainted) || exprPublishesFrame(program, entry.Value, declared, tainted) {
				return true
			}
		}
		return false
	case *ir.CallExpr:
		callee := findProgramFunc(program, expr.Callee)
		for i, arg := range expr.Args {
			if valueReferencesFrame(program, arg, tainted) || exprPublishesFrame(program, arg, declared, tainted) {
				return true
			}
			if callee != nil && i < len(callee.Params) {
				p := callee.Params[i]
				if (p.Mutable || typeContainsPointer(program, p.Type, nil)) && typeCanStoreDynamicInCollectionArena(program, p.Type, nil) {
					return true
				}
			}
		}
		return false
	case *ir.MathCallExpr:
		return exprPublishesFrame(program, expr.Arg, declared, tainted)
	case *ir.SQLiteCallExpr:
		for _, arg := range expr.Args {
			if valueReferencesFrame(program, arg, tainted) || exprPublishesFrame(program, arg, declared, tainted) {
				return true
			}
		}
		return false
	case *ir.JSONCallExpr:
		for _, arg := range expr.Args {
			if valueReferencesFrame(program, arg, tainted) || exprPublishesFrame(program, arg, declared, tainted) {
				return true
			}
		}
		return false
	case *ir.JWTCallExpr:
		for _, arg := range expr.Args {
			if valueReferencesFrame(program, arg, tainted) || exprPublishesFrame(program, arg, declared, tainted) {
				return true
			}
		}
		return false
	case *ir.StringsCallExpr:
		// strings.append copies bytes into the builder's own growable buffer, so
		// temporary frame strings passed to append do not escape the iteration.
		for _, arg := range expr.Args {
			if exprPublishesFrame(program, arg, declared, tainted) {
				return true
			}
		}
		return false
	case *ir.BinaryExpr:
		return exprPublishesFrame(program, expr.Left, declared, tainted) || exprPublishesFrame(program, expr.Right, declared, tainted)
	case *ir.UnaryExpr:
		return exprPublishesFrame(program, expr.Operand, declared, tainted)
	case *ir.LenExpr:
		return exprPublishesFrame(program, expr.Value, declared, tainted)
	case *ir.IndexExpr:
		return exprPublishesFrame(program, expr.Collection, declared, tainted) || exprPublishesFrame(program, expr.Index, declared, tainted)
	case *ir.SliceExpr:
		return exprPublishesFrame(program, expr.Collection, declared, tainted) || exprPublishesFrame(program, expr.Start, declared, tainted) || exprPublishesFrame(program, expr.End, declared, tainted)
	case *ir.CloneExpr:
		return exprPublishesFrame(program, expr.Value, declared, tainted)
	case *ir.MakeExpr:
		return exprPublishesFrame(program, expr.Len, declared, tainted)
	case *ir.ArrayLiteral:
		for _, elem := range expr.Elements {
			if exprPublishesFrame(program, elem, declared, tainted) {
				return true
			}
		}
		return false
	case *ir.ListLiteral:
		for _, elem := range expr.Elements {
			if exprPublishesFrame(program, elem, declared, tainted) {
				return true
			}
		}
		return false
	case *ir.ReadFileExpr, *ir.ImageDimensionExpr, *ir.CreateDirExpr, *ir.RemoveExpr, *ir.ReadDirExpr, *ir.PathQueryExpr:
		return exprPublishesFrame(program, exprPath(expr), declared, tainted)
	case *ir.ReadCSVExpr:
		return exprPublishesFrame(program, expr.Path, declared, tainted) || exprPublishesFrame(program, expr.Columns, declared, tainted)
	case *ir.ReadPPMExpr:
		return exprPublishesFrame(program, expr.Path, declared, tainted)
	case *ir.HTTPRequestStringExpr:
		return exprPublishesFrame(program, expr.Request, declared, tainted) || exprPublishesFrame(program, expr.Name, declared, tainted)
	case *ir.GPUAllocExpr:
		return exprPublishesFrame(program, expr.Len, declared, tainted)
	case *ir.GPUFromExpr:
		return exprPublishesFrame(program, expr.Host, declared, tainted)
	default:
		return true
	}
}

func exprPath(expr ir.Expr) ir.Expr {
	switch expr := expr.(type) {
	case *ir.ReadFileExpr:
		return expr.Path
	case *ir.CreateDirExpr:
		return expr.Path
	case *ir.RemoveExpr:
		return expr.Path
	case *ir.ReadDirExpr:
		return expr.Path
	case *ir.PathQueryExpr:
		return expr.Path
	case *ir.ImageDimensionExpr:
		return expr.Path
	default:
		return nil
	}
}

func defaultValueAllocatesInFrame(program *ir.Program, typ ast.Type) bool {
	switch t := typ.(type) {
	case *ast.ArrayType, *ast.ListType, *ast.MapType:
		return true
	case *ast.StructType:
		if program == nil {
			return false
		}
		sig, ok := program.Structs[t.TargetName()]
		if !ok {
			return false
		}
		for _, f := range sig.Fields {
			if defaultValueAllocatesInFrame(program, f.Type) {
				return true
			}
		}
	}
	return false
}

func valueReferencesFrame(program *ir.Program, expr ir.Expr, tainted map[*ir.BlockLocal]bool) bool {
	if expr == nil || !isDynamicType(expr.Type()) {
		return false
	}
	switch expr := expr.(type) {
	case *ir.IdentExpr:
		return tainted[expr.Local]
	case *ir.IntLiteral, *ir.FloatLiteral, *ir.StringLiteral, *ir.BoolLiteral, *ir.NilLiteral, *ir.GPUCoordExpr, *ir.TimeNowExpr, *ir.ReadIntExpr, *ir.ReadFloatExpr, *ir.ReadBoolExpr, *ir.ImageDimensionExpr, *ir.GPUAllocExpr, *ir.GPUFromExpr:
		return false
	case *ir.BinaryExpr:
		if expr.Operator == "+" && ast.TypeEqual(expr.Type(), ast.StringType) {
			return true
		}
		return false
	case *ir.UnaryExpr:
		return expr.Operator == "&" || isDynamicType(expr.Type())
	case *ir.LenExpr, *ir.PathQueryExpr:
		return false
	case *ir.StructLiteral:
		provided := make(map[string]ir.Expr, len(expr.Fields))
		for _, f := range expr.Fields {
			if valueReferencesFrame(program, f.Value, tainted) {
				return true
			}
			provided[f.Name] = f.Value
		}
		if program == nil {
			return true
		}
		st, ok := expr.Type().(*ast.StructType)
		if !ok {
			return true
		}
		sig, ok := program.Structs[st.TargetName()]
		if !ok {
			return true
		}
		for _, f := range sig.Fields {
			if _, ok := provided[f.Name]; !ok && defaultValueAllocatesInFrame(program, f.Type) {
				return true
			}
		}
		return false
	case *ir.ArrayLiteral, *ir.ListLiteral, *ir.MapLiteral, *ir.NewExpr, *ir.KeysExpr, *ir.ValuesExpr, *ir.MakeExpr, *ir.CloneExpr, *ir.ReadLineExpr, *ir.ReadFileExpr, *ir.ReadCSVExpr, *ir.ReadPPMExpr, *ir.HTTPRequestStringExpr, *ir.CreateDirExpr, *ir.RemoveExpr, *ir.ReadDirExpr, *ir.EnvExpr:
		return true
	case *ir.FieldExpr:
		if !isDynamicType(expr.Type()) && !ast.TypeEqual(expr.Type(), ast.StringType) {
			return false
		}
		return valueReferencesFrame(program, expr.Object, tainted)
	case *ir.MapLookupExpr:
		return valueReferencesFrame(program, expr.Map, tainted)
	case *ir.CallExpr, *ir.SQLiteCallExpr, *ir.JSONCallExpr, *ir.JWTCallExpr, *ir.StringsCallExpr:
		return isDynamicType(expr.Type())
	case *ir.MathCallExpr:
		return false
	case *ir.IndexExpr, *ir.SliceExpr:
		return dynamicValueReferencesCollection(program, expr, tainted)
	default:
		return true
	}
}

func dynamicValueReferencesCollection(program *ir.Program, expr ir.Expr, tainted map[*ir.BlockLocal]bool) bool {
	switch expr := expr.(type) {
	case *ir.IndexExpr:
		if !isDynamicType(expr.Type()) && !ast.TypeEqual(expr.Type(), ast.StringType) {
			return false
		}
		return valueReferencesFrame(program, expr.Collection, tainted)
	case *ir.SliceExpr:
		return valueReferencesFrame(program, expr.Collection, tainted)
	default:
		return true
	}
}

type emittedExpr struct {
	prelude []string
	value   string
}

type collectionFamily struct {
	name    string
	cType   string
	cloneFn string
}

type Options struct {
	SourceRoot string
}

func Generate(program *ir.Program) (string, error) {
	return GenerateWithOptions(program, Options{})
}

func GenerateWithOptions(program *ir.Program, opts Options) (string, error) {
	var out bytes.Buffer

	if program.UsesHTTP {
		out.WriteString("#ifndef _GNU_SOURCE\n#define _GNU_SOURCE\n#endif\n")
	}
	if len(program.Kernels) > 0 {
		out.WriteString("#define TRUX_RUNTIME_CUDA 1\n")
	}
	fmt.Fprintf(&out, "#include %s\n", cStringLiteral(runtimec.HeaderName))
	if program.UsesHTTP {
		fmt.Fprintf(&out, "#include %s\n", cStringLiteral(runtimec.HTTPHeaderName))
	}
	if program.UsesSQLite {
		fmt.Fprintf(&out, "#include %s\n", cStringLiteral(runtimec.SQLiteHeaderName))
	}
	if program.UsesJSON {
		fmt.Fprintf(&out, "#include %s\n", cStringLiteral(runtimec.JSONHeaderName))
	}
	if program.UsesJWT {
		fmt.Fprintf(&out, "#include %s\n", cStringLiteral(runtimec.JWTHeaderName))
	}
	fmt.Fprintln(&out)

	if err := emitProgramTypes(&out, program); err != nil {
		return "", err
	}

	envMap := ""
	if program.UsesEnv {
		name, err := mapRuntimeName(&ast.MapType{Key: ast.StringType, Value: ast.StringType})
		if err != nil {
			return "", err
		}
		envMap = name
		fmt.Fprintf(&out, "static rt_map_%s* trux_env_snapshot;\n", envMap)
	}

	tuples, err := collectTupleTypes(program)
	if err != nil {
		return "", err
	}
	if len(tuples) > 0 {
		for _, tuple := range tuples {
			tName, err := tupleTypeName(tuple)
			if err != nil {
				return "", err
			}
			if runtimeTuples[tName] {
				continue
			}
			fmt.Fprintf(&out, "typedef struct {\n")
			for i, elem := range tuple.Types {
				cTyp, err := emitType(elem)
				if err != nil {
					return "", err
				}
				fmt.Fprintf(&out, "    %s f%d;\n", cTyp, i)
			}
			fmt.Fprintf(&out, "} %s;\n\n", tName)
		}
	}

	if program.UsesSQLite {
		fmt.Fprintf(&out, "\n%s\n", runtimec.SQLiteImplSource)
	}
	if program.UsesJSON {
		fmt.Fprintf(&out, "\n%s\n", runtimec.JSONImplSource)
	}
	if program.UsesJWT {
		fmt.Fprintf(&out, "\n%s\n", runtimec.JWTImplSource)
	}

	for _, fn := range program.Functions {
		if err := emitPrototype(&out, fn); err != nil {
			return "", err
		}
	}
	if len(program.Kernels) > 0 {
		for _, kernel := range program.Kernels {
			if err := emitKernelPrototype(&out, kernel); err != nil {
				return "", err
			}
		}
	}
	fmt.Fprintln(&out)

	for _, kernel := range program.Kernels {
		if err := emitKernelFunc(&out, kernel, opts); err != nil {
			return "", err
		}
		fmt.Fprintln(&out)
	}

	for _, fn := range program.Functions {
		if err := emitFunc(&out, program, fn, opts); err != nil {
			return "", err
		}
		fmt.Fprintln(&out)
	}

	fmt.Fprintln(&out, "int main(void) {")
	fmt.Fprintln(&out, "    rt_stdio_binary();")
	fmt.Fprintln(&out, "    rt_arena trux_arena;")
	fmt.Fprintln(&out, "    rt_arena_init(&trux_arena);")
	fmt.Fprintln(&out, "    rt_context trux_ctx = {&trux_arena, NULL, 0, 0};")
	if program.UsesEnv {
		fmt.Fprintln(&out, "    rt_env_load(&trux_arena);")
		fmt.Fprintf(&out, "    trux_env_snapshot = rt_map_%s_new(&trux_arena, rt_env_len());\n", envMap)
		fmt.Fprintln(&out, "    for (int64_t trux_env_i = 0; trux_env_i < rt_env_len(); trux_env_i++) {")
		fmt.Fprintf(&out, "        rt_map_%s_set(trux_env_snapshot, rt_env_key(trux_env_i), rt_env_value(trux_env_i));\n", envMap)
		fmt.Fprintln(&out, "    }")
	}
	fmt.Fprintf(&out, "    int64_t trux_exit_code = %s(&trux_ctx, &trux_arena);\n", mangleFunc("main"))
	if program.UsesSQLite {
		fmt.Fprintln(&out, "    rt_sqlite_cleanup_all();")
	}
	fmt.Fprintln(&out, "    rt_context_free_chunks(&trux_ctx);")
	fmt.Fprintln(&out, "    rt_arena_deinit(&trux_arena);")
	fmt.Fprintln(&out, "    return (int)trux_exit_code;")
	fmt.Fprintln(&out, "}")

	return out.String(), nil
}

// cxxInitializedDecl matches one emitted local: `T name = expr;` or `T* name = expr;`.
var cxxInitializedDecl = regexp.MustCompile(`^(\s*)([A-Za-z_][A-Za-z0-9_]*)(\s*\*\s*|\s+)(trux_[A-Za-z0-9_]+)\s*=\s*(.*);\s*$`)

func splitCXXInitializedDecls(src string) string {
	var b strings.Builder
	for _, line := range strings.SplitAfter(src, "\n") {
		m := cxxInitializedDecl.FindStringSubmatch(strings.TrimRight(line, "\n"))
		if m == nil {
			b.WriteString(line)
			continue
		}
		indent, typ, gap, name, expr := m[1], m[2], m[3], m[4], m[5]
		fmt.Fprintf(&b, "%s%s%s%s;\n", indent, typ, gap, name)
		fmt.Fprintf(&b, "%s%s = %s;\n", indent, name, expr)
	}
	return b.String()
}

func emitPrototype(out *bytes.Buffer, fn *ir.Func) error {
	return emitSignature(out, fn, true)
}

func emitFunc(out *bytes.Buffer, program *ir.Program, fn *ir.Func, opts Options) error {
	emitLine(out, "", fn.Pos, opts.SourceRoot)
	if err := emitSignature(out, fn, false); err != nil {
		return err
	}
	returnType, err := emitType(fn.ReturnType)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, " {")
	fmt.Fprintln(out, "    (void)trux_ctx;")
	fmt.Fprintln(out, "    (void)trux_result_arena;")

	if len(program.Kernels) > 0 {
		fmt.Fprintln(out, "    rt_gpu_scope trux_gpu_function;")
	}
	needsFrame := functionNeedsFrame(fn)
	scratch := resultArena
	if needsFrame {
		fmt.Fprintln(out, "    rt_arena trux_frame;")
		fmt.Fprintln(out, "    rt_arena_init_frame(&trux_frame, trux_ctx);")
		scratch = frameArena
	}
	fmt.Fprintf(out, "    %s trux_return_value;\n", returnType)
	emitter := &funcEmitter{
		program:            program,
		opts:               opts,
		fn:                 fn,
		scratch:            scratch,
		directResultLocals: findDirectResultLocals(program, fn),
	}
	var body bytes.Buffer
	for _, stmt := range fn.Body {
		if err := emitter.emitStmt(&body, stmt, 1, opts); err != nil {
			return err
		}
	}
	// nvcc compiles host code as C++. A goto to trux_return cannot jump over
	// an initialized declaration. Split `T name = expr;` into a declaration
	// and an assignment when this program also has kernels.
	emitted := body.String()
	if len(program.Kernels) > 0 {
		emitted = splitCXXInitializedDecls(emitted)
	}
	fmt.Fprint(out, emitted)
	fmt.Fprintln(out, "    rt_runtime_fail(\"missing return\");")
	fmt.Fprintln(out, "trux_return:")
	if needsFrame {
		fmt.Fprintln(out, "    rt_arena_deinit(&trux_frame);")
	}
	fmt.Fprintln(out, "    return trux_return_value;")
	fmt.Fprintln(out, "}")
	return nil
}

func emitKernelSignature(out *bytes.Buffer, fn *ir.Func, prototype bool) error {
	if prototype {
		fmt.Fprintln(out, "template<bool trux_track = true>")
	} else {
		fmt.Fprintln(out, "template<bool trux_track>")
	}
	fmt.Fprintf(out, "__global__ void %s(", mangleKernel(fn.Name))
	sep := false
	writeParam := func(typ string, name string) {
		if sep {
			fmt.Fprint(out, ", ")
		}
		sep = true
		fmt.Fprintf(out, "%s %s", typ, name)
	}
	if fn.Injected >= 1 {
		writeParam("int64_t", "trux_dim_x")
	}
	if fn.Injected == 2 {
		writeParam("int64_t", "trux_dim_y")
	}
	for i, param := range fn.Params {
		if i < fn.Injected {
			continue
		}
		paramType, err := emitKernelType(param.Type)
		if err != nil {
			return err
		}
		writeParam(paramType, mangleIdent(param.Name))
	}
	fmt.Fprint(out, ")")
	if prototype {
		fmt.Fprintln(out, ";")
	}
	return nil
}

func emitKernelPrototype(out *bytes.Buffer, fn *ir.Func) error {
	return emitKernelSignature(out, fn, true)
}

const (
	gpuGlobalX = "((int64_t)blockIdx.x * blockDim.x + threadIdx.x)"
	gpuGlobalY = "((int64_t)blockIdx.y * blockDim.y + threadIdx.y)"
	gpuGlobalZ = "((int64_t)blockIdx.z * blockDim.z + threadIdx.z)"
)

func emitKernelFunc(out *bytes.Buffer, fn *ir.Func, opts Options) error {
	emitLine(out, "", fn.Pos, opts.SourceRoot)
	if err := emitKernelSignature(out, fn, false); err != nil {
		return err
	}
	fmt.Fprintln(out, " {")
	bodyLevel := 1
	if fn.Injected == 1 {
		name := mangleIdent(fn.Params[0].Name)
		fmt.Fprintf(out, "    int64_t %s = %s;\n", name, gpuGlobalX)
		fmt.Fprintf(out, "    if (%s < trux_dim_x) {\n", name)
		bodyLevel = 2
	} else if fn.Injected == 2 {
		row := mangleIdent(fn.Params[0].Name)
		col := mangleIdent(fn.Params[1].Name)
		fmt.Fprintf(out, "    int64_t %s = %s;\n", row, gpuGlobalY)
		fmt.Fprintf(out, "    int64_t %s = %s;\n", col, gpuGlobalX)
		fmt.Fprintf(out, "    if (%s < trux_dim_y && %s < trux_dim_x) {\n", row, col)
		bodyLevel = 2
	}
	if err := emitKernelStmts(out, fn.Body, bodyLevel, opts, &loopStack{}); err != nil {
		return err
	}
	if fn.Injected > 0 {
		fmt.Fprintln(out, "    }")
	}
	fmt.Fprintln(out, "}")
	return nil
}

func emitSignature(out *bytes.Buffer, fn *ir.Func, prototype bool) error {
	cType, err := emitType(fn.ReturnType)
	if err != nil {
		return err
	}

	fmt.Fprintf(out, "%s %s(", cType, mangleFunc(fn.Name))
	fmt.Fprint(out, "rt_context* trux_ctx, rt_arena* trux_result_arena")
	for _, param := range fn.Params {
		fmt.Fprint(out, ", ")
		paramType, err := emitType(param.Type)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "%s %s", paramType, mangleIdent(param.Name))
	}
	fmt.Fprint(out, ")")
	if prototype {
		fmt.Fprintln(out, ";")
	}

	return nil
}

func localValue(name string, local *ir.BlockLocal) string {
	if local != nil && local.AddressTaken {
		return fmt.Sprintf("(*trux_slot_%d)", local.Offset)
	}
	return mangleIdent(name)
}

func (e *funcEmitter) emitLocal(out *bytes.Buffer, indent, typ, name, value string, local *ir.BlockLocal) {
	if local == nil || !local.AddressTaken {
		fmt.Fprintf(out, "%s%s %s = %s;\n", indent, typ, mangleIdent(name), value)
		return
	}
	// Allocate at the declaration so successive iterations get distinct
	// pointees and every alias, including the local itself, sees writes.
	slot := fmt.Sprintf("trux_slot_%d", local.Offset)
	fmt.Fprintf(out, "%s%s* %s;\n", indent, typ, slot)
	fmt.Fprintf(out, "%s%s = (%s*)rt_arena_alloc(%s, sizeof(%s));\n", indent, slot, typ, e.scratch, typ)
	fmt.Fprintf(out, "%s*%s = %s;\n", indent, slot, value)
}

func (e *funcEmitter) emitStmt(out *bytes.Buffer, stmt ir.Stmt, level int, opts Options) error {
	indent := strings.Repeat("    ", level)
	emitLine(out, indent, stmtPos(stmt), opts.SourceRoot)
	switch stmt := stmt.(type) {
	case *ir.LetStmt:
		if len(stmt.Bindings) > 1 {
			val, err := e.emitOrderedExpr(stmt.Value, e.scratch)
			if err != nil {
				return err
			}
			e.writePrelude(out, indent, val.prelude)
			hasNonBlank := false
			for _, target := range stmt.Bindings {
				if target.Name != "_" {
					hasNonBlank = true
					break
				}
			}
			if !hasNonBlank {
				fmt.Fprintf(out, "%s(void)(%s);\n", indent, val.value)
				return nil
			}
			tupleType, err := emitType(stmt.Value.Type())
			if err != nil {
				return err
			}
			tmpName := fmt.Sprintf("trux_tmp_%d", e.temp)
			e.temp++
			fmt.Fprintf(out, "%s%s %s = %s;\n", indent, tupleType, tmpName, val.value)
			for i, binding := range stmt.Bindings {
				if binding.Name == "_" {
					continue
				}
				typ, err := emitType(binding.Type)
				if err != nil {
					return err
				}
				e.emitLocal(out, indent, typ, binding.Name, fmt.Sprintf("%s.f%d", tmpName, i), binding.Local)
			}
			return nil
		}
		if stmt.Name == "_" {
			val, err := e.emitOrderedExpr(stmt.Value, e.scratch)
			if err != nil {
				return err
			}
			e.writePrelude(out, indent, val.prelude)
			fmt.Fprintf(out, "%s(void)(%s);\n", indent, val.value)
			return nil
		}
		typ, err := emitType(stmt.Type)
		if err != nil {
			return err
		}
		letArena := e.scratch
		if e.directResultLocals[stmt.Name] {
			letArena = resultArena
		}
		value, err := e.emitOrderedExpr(stmt.Value, letArena)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, value.prelude)
		e.emitLocal(out, indent, typ, stmt.Name, value.value, stmt.Local)
	case *ir.ReturnStmt:
		// Transfer before goto destroys any nested iteration scopes.
		keep := func() {
			switch typ := e.fn.ReturnType.(type) {
			case *ast.GPUBufferType:
				fmt.Fprintf(out, "%strux_gpu_function.keep(trux_return_value);\n", indent)
			case *ast.TupleType:
				for i, field := range typ.Types {
					if _, ok := field.(*ast.GPUBufferType); ok {
						fmt.Fprintf(out, "%strux_gpu_function.keep(trux_return_value.f%d);\n", indent, i)
					}
				}
			}
		}
		if len(stmt.Values) == 0 {
			fmt.Fprintf(out, "%sgoto trux_return;\n", indent)
			return nil
		}
		if len(stmt.Values) == 1 {
			targetArena := e.scratch
			directTarget := e.allocatesDirectlyInResultArena(stmt.Values[0])
			if directTarget {
				targetArena = resultArena
			} else if (ast.TypeEqual(stmt.Values[0].Type(), ast.StringType) || isDynamicType(stmt.Values[0].Type())) && !needsReturnCopyOut(stmt.Values[0]) {
				targetArena = resultArena
			} else if tuple, ok := stmt.Values[0].Type().(*ast.TupleType); ok && isDynamicType(tuple) {
				targetArena = resultArena
			}
			value, err := e.emitOrderedExpr(stmt.Values[0], targetArena)
			if err != nil {
				return err
			}
			e.writePrelude(out, indent, value.prelude)
			result := value.value
			if !directTarget && needsReturnCopyOut(stmt.Values[0]) {
				if _, ok := stmt.Values[0].Type().(*ast.TupleType); !ok {
					result, err = emitClone(stmt.Values[0].Type(), resultArena, result)
					if err != nil {
						return err
					}
				}
			}
			fmt.Fprintf(out, "%strux_return_value = %s;\n", indent, result)
			for i, copyOut := range stmt.TupleCopies {
				if !copyOut {
					continue
				}
				field := fmt.Sprintf("trux_return_value.f%d", i)
				cloned, err := emitClone(stmt.Values[0].Type().(*ast.TupleType).Types[i], resultArena, field)
				if err != nil {
					return err
				}
				fmt.Fprintf(out, "%s%s = %s;\n", indent, field, cloned)
			}
			keep()
			fmt.Fprintf(out, "%sgoto trux_return;\n", indent)
			return nil
		}
		var fieldInits []string
		for _, valExpr := range stmt.Values {
			targetArena := e.scratch
			directTarget := e.allocatesDirectlyInResultArena(valExpr)
			if directTarget {
				targetArena = resultArena
			} else if (ast.TypeEqual(valExpr.Type(), ast.StringType) || isDynamicType(valExpr.Type())) && !needsReturnCopyOut(valExpr) {
				targetArena = resultArena
			}
			val, err := e.emitOrderedExpr(valExpr, targetArena)
			if err != nil {
				return err
			}
			e.writePrelude(out, indent, val.prelude)
			res := val.value
			if !directTarget && needsReturnCopyOut(valExpr) {
				res, err = emitClone(valExpr.Type(), resultArena, res)
				if err != nil {
					return err
				}
			}
			fieldInits = append(fieldInits, res)
		}
		tupleType, err := emitType(e.fn.ReturnType)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "%strux_return_value = RT_LIT(%s, %s);\n", indent, tupleType, strings.Join(fieldInits, ", "))
		keep()
		fmt.Fprintf(out, "%sgoto trux_return;\n", indent)
	case *ir.AssignStmt:
		// A loop can assign to a buffer declared outside the iteration.
		retain := func(value string, typ ast.Type) {
			if _, ok := typ.(*ast.GPUBufferType); ok && len(e.loops) > 0 {
				fmt.Fprintf(out, "%strux_gpu_function.retain(%s);\n", indent, value)
			}
		}
		if len(stmt.Targets) > 1 {
			val, err := e.emitOrderedExpr(stmt.Value, e.scratch)
			if err != nil {
				return err
			}
			e.writePrelude(out, indent, val.prelude)
			hasNonBlank := false
			for _, target := range stmt.Targets {
				if target.Name != "_" {
					hasNonBlank = true
					break
				}
			}
			if !hasNonBlank {
				fmt.Fprintf(out, "%s(void)(%s);\n", indent, val.value)
				return nil
			}
			tupleType, err := emitType(stmt.Value.Type())
			if err != nil {
				return err
			}
			tmpName := fmt.Sprintf("trux_tmp_%d", e.temp)
			e.temp++
			fmt.Fprintf(out, "%s%s %s = %s;\n", indent, tupleType, tmpName, val.value)
			for i, target := range stmt.Targets {
				if target.Name == "_" {
					continue
				}
				dest := localValue(target.Name, target.Local)
				fmt.Fprintf(out, "%s%s = %s.f%d;\n", indent, dest, tmpName, i)
				retain(dest, stmt.Value.Type().(*ast.TupleType).Types[i])
			}
			return nil
		}
		if stmt.Name == "_" {
			val, err := e.emitOrderedExpr(stmt.Value, e.scratch)
			if err != nil {
				return err
			}
			e.writePrelude(out, indent, val.prelude)
			fmt.Fprintf(out, "%s(void)(%s);\n", indent, val.value)
			return nil
		}
		value, err := e.emitOrderedExpr(stmt.Value, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, value.prelude)
		dest := localValue(stmt.Name, stmt.Local)
		fmt.Fprintf(out, "%s%s = %s;\n", indent, dest, value.value)
		retain(dest, stmt.Value.Type())
	case *ir.IndexAssignStmt:
		collection, err := e.emitOrderedOperand(stmt.Target.Collection, e.scratch)
		if err != nil {
			return err
		}
		valueArena := e.collectionValueArena(stmt.Target.Collection)
		_, isMap := stmt.Target.Collection.Type().(*ast.MapType)
		var dstArenaPrelude []string
		if valueArena == durableArena && (needsDurableCopy(stmt.Value) || (isMap && needsDurableCopy(stmt.Target.Index))) {
			var arenaFn string
			switch colTyp := stmt.Target.Collection.Type().(type) {
			case *ast.ListType:
				arenaFn, err = listHelper("arena", colTyp)
				if err != nil {
					return err
				}
			case *ast.MapType:
				mapName, err := mapRuntimeName(colTyp)
				if err != nil {
					return err
				}
				arenaFn = "rt_map_" + mapName + "_arena"
			}
			if arenaFn != "" {
				if _, isIdent := stmt.Target.Collection.(*ir.IdentExpr); !isIdent {
					tmp, err := e.newTemp(stmt.Target.Collection.Type(), collection.value)
					if err != nil {
						return err
					}
					collection.prelude = append(collection.prelude, tmp.decl)
					collection.value = tmp.name
				}
				arenaTmp := fmt.Sprintf("trux_dst_arena_%d", e.temp)
				e.temp++
				dstArenaPrelude = append(dstArenaPrelude, fmt.Sprintf("rt_arena* %s = %s(%s, %s);", arenaTmp, arenaFn, collection.value, durableArena))
				valueArena = arenaTmp
			}
		}
		indexArena := e.scratch
		if isMap {
			indexArena = valueArena
		}
		index, err := e.emitStoredOperand(stmt.Target.Index, indexArena)
		if err != nil {
			return err
		}
		value, err := e.emitStoredOperand(stmt.Value, valueArena)
		if err != nil {
			return err
		}
		setter, err := collectionHelper("set", stmt.Target.Collection.Type())
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, collection.prelude)
		e.writePrelude(out, indent, dstArenaPrelude)
		e.writePrelude(out, indent, index.prelude)
		e.writePrelude(out, indent, value.prelude)
		fmt.Fprintf(out, "%s%s(%s, %s, %s);\n", indent, setter, collection.value, index.value, value.value)
	case *ir.FieldAssignStmt:
		target, err := e.emitLValue(stmt.Target, e.scratch)
		if err != nil {
			return err
		}
		valueArena := e.lvalueValueArena(stmt.Target)
		value, err := e.emitStoredOperand(stmt.Value, valueArena)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, target.prelude)
		e.writePrelude(out, indent, value.prelude)
		fmt.Fprintf(out, "%s%s = %s;\n", indent, target.value, value.value)
	case *ir.DerefAssignStmt:
		target, err := e.emitOrderedOperand(stmt.Target, e.scratch)
		if err != nil {
			return err
		}
		valueArena := e.collectionValueArena(stmt.Target)
		value, err := e.emitStoredOperand(stmt.Value, valueArena)
		if err != nil {
			return err
		}
		elemCType, err := emitType(stmt.Value.Type())
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, target.prelude)
		e.writePrelude(out, indent, value.prelude)
		fmt.Fprintf(out, "%s(*((%s*)rt_check_not_null_at(%s, %s, %d, %d))) = %s;\n",
			indent,
			elemCType,
			target.value,
			cStringLiteral(sourcePath(stmt.Pos.File, opts.SourceRoot)),
			stmt.Pos.Line,
			stmt.Pos.Column,
			value.value,
		)
	case *ir.DeleteStmt:
		mapVal, err := e.emitOrderedOperand(stmt.Map, e.scratch)
		if err != nil {
			return err
		}
		keyVal, err := e.emitOrderedOperand(stmt.Key, e.scratch)
		if err != nil {
			return err
		}
		mapName, err := mapRuntimeName(stmt.MapType.(*ast.MapType))
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, mapVal.prelude)
		e.writePrelude(out, indent, keyVal.prelude)
		fmt.Fprintf(out, "%srt_map_%s_delete(%s, %s);\n", indent, mapName, mapVal.value, keyVal.value)
	case *ir.IfStmt:
		condition, err := e.emitCondition(stmt.Condition)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, condition.prelude)
		fmt.Fprintf(out, "%sif (%s) {\n", indent, condition.value)
		if err := e.emitStmts(out, stmt.Then, level+1, opts); err != nil {
			return err
		}
		if len(stmt.Else) == 0 {
			fmt.Fprintf(out, "%s}\n", indent)
			break
		}
		fmt.Fprintf(out, "%s} else {\n", indent)
		if err := e.emitStmts(out, stmt.Else, level+1, opts); err != nil {
			return err
		}
		fmt.Fprintf(out, "%s}\n", indent)
	case *ir.ForStmt:
		fmt.Fprintf(out, "%s{\n", indent)
		if stmt.Init != nil {
			if err := e.emitStmt(out, stmt.Init, level+1, opts); err != nil {
				return err
			}
		}
		// A CUDA program can also have tight CPU loops. Emit an iteration
		// guard only where an allocation or a returned handle needs one.
		var iteration *bytes.Buffer
		if len(e.program.Kernels) > 0 {
			outer := e.gpuAllocation
			e.gpuAllocation = false
			parent := out
			defer func() {
				if iteration != nil {
					if e.gpuAllocation {
						fmt.Fprintf(parent, "%s        rt_gpu_scope trux_gpu_iteration;\n", indent)
					}
					parent.Write(iteration.Bytes())
				}
				e.gpuAllocation = outer
			}()
		}
		beginIteration := func() {
			fmt.Fprintf(out, "%s    for (;;) {\n", indent)
			if len(e.program.Kernels) > 0 {
				iteration = new(bytes.Buffer)
				out = iteration
			}
		}
		// Only the function frame can be rewound. trux_result_arena belongs to the caller.
		if e.scratch == frameArena && forLoopCanRewind(e.program, stmt) {
			mark := fmt.Sprintf("trux_loop_mark_%d", e.marks)
			e.marks++
			beginIteration()
			fmt.Fprintf(out, "%s        rt_arena_mark %s = rt_arena_mark_current(%s);\n", indent, mark, e.scratch)
			if stmt.Condition != nil {
				condition, err := e.emitCondition(stmt.Condition)
				if err != nil {
					return err
				}
				e.writePrelude(out, indent+"        ", condition.prelude)
				fmt.Fprintf(out, "%s        if (!(%s)) {\n", indent, condition.value)
				fmt.Fprintf(out, "%s            rt_arena_rewind(%s, %s);\n", indent, e.scratch, mark)
				fmt.Fprintf(out, "%s            break;\n", indent)
				fmt.Fprintf(out, "%s        }\n", indent)
			}
			label := e.pushLoop()
			if err := e.emitStmts(out, stmt.Body, level+2, opts); err != nil {
				return err
			}
			if loopHasContinue(stmt.Body) {
				fmt.Fprintf(out, "%s%s:\n", indent+"        ", label)
				if stmt.Post == nil {
					fmt.Fprintf(out, "%s(void)0;\n", indent+"        ")
				}
			}
			if stmt.Post != nil {
				if err := e.emitStmt(out, stmt.Post, level+2, opts); err != nil {
					return err
				}
			}
			fmt.Fprintf(out, "%s        rt_arena_rewind(%s, %s);\n", indent, e.scratch, mark)
			e.popLoop()
			fmt.Fprintf(out, "%s    }\n", indent)
			fmt.Fprintf(out, "%s}\n", indent)
			break
		}
		if stmt.Condition == nil {
			beginIteration()
		} else {
			condition, err := e.emitCondition(stmt.Condition)
			if err != nil {
				return err
			}
			if len(condition.prelude) == 0 && len(e.program.Kernels) == 0 {
				fmt.Fprintf(out, "%s    for (; %s;) {\n", indent, condition.value)
			} else {
				beginIteration()
				e.writePrelude(out, indent+"        ", condition.prelude)
				fmt.Fprintf(out, "%s        if (!(%s)) {\n", indent, condition.value)
				fmt.Fprintf(out, "%s            break;\n", indent)
				fmt.Fprintf(out, "%s        }\n", indent)
			}
		}
		label := e.pushLoop()
		if err := e.emitStmts(out, stmt.Body, level+2, opts); err != nil {
			return err
		}
		if loopHasContinue(stmt.Body) {
			fmt.Fprintf(out, "%s%s:\n", indent+"        ", label)
			if stmt.Post == nil {
				fmt.Fprintf(out, "%s(void)0;\n", indent+"        ")
			}
		}
		if stmt.Post != nil {
			if err := e.emitStmt(out, stmt.Post, level+2, opts); err != nil {
				return err
			}
		}
		e.popLoop()
		fmt.Fprintf(out, "%s    }\n", indent)
		fmt.Fprintf(out, "%s}\n", indent)
	case *ir.BreakStmt:
		fmt.Fprintf(out, "%sbreak;\n", indent)
	case *ir.ContinueStmt:
		fmt.Fprintf(out, "%sgoto %s;\n", indent, e.loops[len(e.loops)-1])
	case *ir.PrintStmt:
		if len(stmt.Args) != len(stmt.Types) {
			return fmt.Errorf("print arg/type count mismatch")
		}
		for i, argExpr := range stmt.Args {
			arg, err := e.emitOrderedExpr(argExpr, e.scratch)
			if err != nil {
				return err
			}
			e.writePrelude(out, indent, arg.prelude)
			switch {
			case ast.TypeEqual(stmt.Types[i], ast.IntType):
				fmt.Fprintf(out, "%srt_print_int(%s);\n", indent, arg.value)
			case ast.TypeEqual(stmt.Types[i], ast.FloatType):
				fmt.Fprintf(out, "%srt_print_float(%s);\n", indent, arg.value)
			case ast.TypeEqual(stmt.Types[i], ast.StringType):
				fmt.Fprintf(out, "%srt_print_string(%s);\n", indent, arg.value)
			case ast.TypeEqual(stmt.Types[i], ast.BoolType):
				fmt.Fprintf(out, "%srt_print_bool(%s);\n", indent, arg.value)
			case ast.TypeEqual(stmt.Types[i], ast.ErrorType):
				fmt.Fprintf(out, "%srt_print_error(%s);\n", indent, arg.value)
			default:
				return fmt.Errorf("unsupported print type %s", stmt.Types[i])
			}
		}
		fmt.Fprintf(out, "%srt_print_newline();\n", indent)
	case *ir.AssertStmt:
		condition, err := e.emitCondition(stmt.Condition)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, condition.prelude)
		fmt.Fprintf(out, "%sif (!(%s)) {\n", indent, condition.value)
		message, err := e.emitOrderedExpr(stmt.Message, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent+"    ", message.prelude)
		fmt.Fprintf(out, "%s    rt_assert_fail_at(%s, %s, %d, %d);\n",
			indent,
			message.value,
			cStringLiteral(sourcePath(stmt.Pos.File, opts.SourceRoot)),
			stmt.Pos.Line,
			stmt.Pos.Column,
		)
		fmt.Fprintf(out, "%s}\n", indent)
	case *ir.AppendStmt:
		list, err := e.emitOrderedOperand(stmt.List, e.scratch)
		if err != nil {
			return err
		}
		valueArena := e.collectionValueArena(stmt.List)
		var dstArenaPrelude []string
		if valueArena == durableArena && needsDurableCopy(stmt.Value) {
			arenaFn, err := listHelper("arena", stmt.ListType)
			if err != nil {
				return err
			}
			if _, isIdent := stmt.List.(*ir.IdentExpr); !isIdent {
				tmp, err := e.newTemp(stmt.List.Type(), list.value)
				if err != nil {
					return err
				}
				list.prelude = append(list.prelude, tmp.decl)
				list.value = tmp.name
			}
			arenaTmp := fmt.Sprintf("trux_dst_arena_%d", e.temp)
			e.temp++
			dstArenaPrelude = append(dstArenaPrelude, fmt.Sprintf("rt_arena* %s = %s(%s, %s);", arenaTmp, arenaFn, list.value, durableArena))
			valueArena = arenaTmp
		}
		value, err := e.emitStoredOperand(stmt.Value, valueArena)
		if err != nil {
			return err
		}
		appendFn, err := listHelper("append", stmt.ListType)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, list.prelude)
		e.writePrelude(out, indent, dstArenaPrelude)
		e.writePrelude(out, indent, value.prelude)
		fmt.Fprintf(out, "%s%s(%s, %s);\n", indent, appendFn, list.value, value.value)
	case *ir.WriteFileStmt:
		path, err := e.emitOrderedOperand(stmt.Path, e.scratch)
		if err != nil {
			return err
		}
		contents, err := e.emitOrderedOperand(stmt.Contents, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, path.prelude)
		e.writePrelude(out, indent, contents.prelude)
		fmt.Fprintf(out, "%srt_write_file(%s, %s, %s);\n", indent, e.scratch, path.value, contents.value)
	case *ir.WriteCSVStmt:
		path, err := e.emitOrderedOperand(stmt.Path, e.scratch)
		if err != nil {
			return err
		}
		cells, err := e.emitOrderedOperand(stmt.Cells, e.scratch)
		if err != nil {
			return err
		}
		columns, err := e.emitOrderedOperand(stmt.Columns, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, path.prelude)
		e.writePrelude(out, indent, cells.prelude)
		e.writePrelude(out, indent, columns.prelude)
		fmt.Fprintf(out, "%srt_write_csv(%s, %s, %s, %s);\n", indent, e.scratch, path.value, cells.value, columns.value)
	case *ir.WritePPMStmt:
		path, err := e.emitOrderedOperand(stmt.Path, e.scratch)
		if err != nil {
			return err
		}
		pixels, err := e.emitOrderedOperand(stmt.Pixels, e.scratch)
		if err != nil {
			return err
		}
		width, err := e.emitOrderedOperand(stmt.Width, e.scratch)
		if err != nil {
			return err
		}
		height, err := e.emitOrderedOperand(stmt.Height, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, path.prelude)
		e.writePrelude(out, indent, pixels.prelude)
		e.writePrelude(out, indent, width.prelude)
		e.writePrelude(out, indent, height.prelude)
		fmt.Fprintf(out, "%srt_write_ppm(%s, %s, %s, %s, %s);\n", indent, e.scratch, path.value, pixels.value, width.value, height.value)
	case *ir.GPUCopyStmt:
		first, err := e.emitOrderedOperand(stmt.First, e.scratch)
		if err != nil {
			return err
		}
		second, err := e.emitOrderedOperand(stmt.Second, e.scratch)
		if err != nil {
			return err
		}
		var elem ast.Type
		if stmt.Kind == semtypes.GPUCallCopyToDevice {
			elem = stmt.Second.Type().(*ast.GPUBufferType).Elem
		} else {
			elem = stmt.First.Type().(*ast.GPUBufferType).Elem
		}
		name, err := gpuElemName(elem)
		if err != nil {
			return err
		}
		if stmt.Kind == semtypes.GPUCallCopyToDevice {
			e.writePrelude(out, indent, first.prelude)
			e.writePrelude(out, indent, second.prelude)
			fmt.Fprintf(out, "%srt_gpu_copy_to_device_%s(%s, %s);\n", indent, name, first.value, second.value)
		} else {
			e.writePrelude(out, indent, first.prelude)
			e.writePrelude(out, indent, second.prelude)
			fmt.Fprintf(out, "%srt_gpu_copy_to_host_%s(%s, %s);\n", indent, name, first.value, second.value)
		}
	case *ir.GPUFreeStmt:
		buffer, err := e.emitOrderedOperand(stmt.Buffer, e.scratch)
		if err != nil {
			return err
		}
		name, err := gpuElemName(stmt.Buffer.Type().(*ast.GPUBufferType).Elem)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, buffer.prelude)
		fmt.Fprintf(out, "%srt_gpu_free_%s(%s);\n", indent, name, buffer.value)
	case *ir.GPUSyncStmt:
		fmt.Fprintf(out, "%srt_gpu_sync();\n", indent)
	case *ir.GPUMountStmt:
		path, err := e.emitOrderedOperand(stmt.Path, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, path.prelude)
		fmt.Fprintf(out, "%srt_gpu_mount(%s);\n", indent, path.value)
	case *ir.GPUWorkspaceStmt:
		name, err := e.emitOrderedOperand(stmt.Name, e.scratch)
		if err != nil {
			return err
		}
		count, err := e.emitOrderedOperand(stmt.Count, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, name.prelude)
		e.writePrelude(out, indent, count.prelude)
		fn := "rt_gpu_workspace_float"
		if stmt.Kind == semtypes.GPUCallWorkspaceInt {
			fn = "rt_gpu_workspace_int"
		}
		fmt.Fprintf(out, "%s%s(%s, %s);\n", indent, fn, name.value, count.value)
	case *ir.GPUFinishStmt:
		request, err := e.emitOrderedOperand(stmt.Request, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, request.prelude)
		fmt.Fprintf(out, "%srt_http_gpu_finish(%s, %s);\n", indent, request.value, mangleFunc(stmt.HandlerName))
	case *ir.GPULaunchStmt:
		dims := make([]emittedExpr, 0, len(stmt.Dims))
		for _, dim := range stmt.Dims {
			value, err := e.emitOrderedOperand(dim, e.scratch)
			if err != nil {
				return err
			}
			dims = append(dims, value)
		}
		args := make([]emittedExpr, 0, len(stmt.Args))
		var kernel *ir.Func
		for _, k := range e.program.Kernels {
			if k.Name == stmt.KernelName {
				kernel = k
				break
			}
		}
		var targets, buffers, guards []string
		var bufferWrites []bool
		for i, arg := range stmt.Args {
			writes := kernel == nil || kernel.BufferWrites == nil || kernel.BufferWrites[kernel.Params[i+stmt.Axes].Name]
			value, err := e.emitOrderedOperand(arg, e.scratch)
			if err != nil {
				return err
			}
			if _, buffer := arg.Type().(*ast.GPUBufferType); buffer {
				// Use the same handle for access tracking and launch, even
				// when the argument is a workspace lookup or function call.
				if _, ident := arg.(*ir.IdentExpr); !ident {
					tmp, err := e.newTemp(arg.Type(), value.value)
					if err != nil {
						return err
					}
					value.prelude = append(value.prelude, tmp.decl)
					value.value = tmp.name
				}
				if writes {
					targets = append(targets, value.value)
				}
				buffers = append(buffers, value.value)
				bufferWrites = append(bufferWrites, writes)
				value.value = fmt.Sprintf("rt_gpu_arg(%s, %t)", value.value, writes)
			}
			args = append(args, value)
		}
		dimValues := make([]string, 0, len(dims))
		for _, dim := range dims {
			e.writePrelude(out, indent, dim.prelude)
			dimValues = append(dimValues, dim.value)
		}
		argValues := make([]string, 0, len(args))
		for _, arg := range args {
			e.writePrelude(out, indent, arg.prelude)
			argValues = append(argValues, arg.value)
		}
		if kernel != nil && kernel.Independent {
			paramArgs := make(map[string]string, len(argValues))
			for i, param := range kernel.Params[stmt.Axes:] {
				paramArgs[param.Name] = argValues[i]
			}
			seenGuards := make(map[string]bool)
			addGuard := func(g string) {
				if g != "" && !seenGuards[g] {
					seenGuards[g] = true
					guards = append(guards, g)
				}
			}
			for _, proof := range kernel.AccessProofs {
				if stmt.Axes == 1 {
					if _, isConst := proof.RowStride.ConstValue(); !isConst {
						strideVal, okVar := e.emitUniformGuardExpr(out, indent, proof.RowStride, paramArgs)
						addGuard(okVar)
						addGuard(fmt.Sprintf("(%s) != 0", strideVal))
					}
				} else if stmt.Axes == 2 {
					rowVal, rowOk := e.emitUniformGuardExpr(out, indent, proof.RowStride, paramArgs)
					colVal, colOk := e.emitUniformGuardExpr(out, indent, proof.ColStride, paramArgs)
					addGuard(rowOk)
					addGuard(colOk)
					addGuard(fmt.Sprintf("rt_gpu_2d_independent(%s, %s, %s, %s)", rowVal, colVal, dimValues[1], dimValues[0]))
				}
			}
			// All GPU handles describe whole buffers. Distinct base addresses
			// prove that a writable buffer cannot alias any other buffer argument.
			for i, a := range buffers {
				for j, b := range buffers[:i] {
					if bufferWrites[i] || bufferWrites[j] {
						addGuard(fmt.Sprintf("(void*)%s.data != (void*)%s.data", a, b))
					}
				}
			}
		}
		var launch string
		switch stmt.Axes {
		case 1:
			launch = fmt.Sprintf("%s<<<dim3(rt_gpu_launch_dim(%s, 256), 1u, 1u), dim3(256u, 1u, 1u), 0, rt_gpu_launch_stream()>>>(%s)", mangleKernel(stmt.KernelName), dimValues[0], strings.Join(append([]string{dimValues[0]}, argValues...), ", "))
		case 2:
			launch = fmt.Sprintf("%s<<<dim3(rt_gpu_launch_dim(%s, 16), rt_gpu_launch_dim(%s, 16), 1u), dim3(16u, 16u, 1u), 0, rt_gpu_launch_stream()>>>(%s)", mangleKernel(stmt.KernelName), dimValues[0], dimValues[1], strings.Join(append([]string{dimValues[0], dimValues[1]}, argValues...), ", "))
		default:
			launch = fmt.Sprintf("%s<<<dim3(rt_gpu_launch_dim(%s, 1), rt_gpu_launch_dim(%s, 1), rt_gpu_launch_dim(%s, 1)), dim3(rt_gpu_launch_dim(%s, 1), rt_gpu_launch_dim(%s, 1), rt_gpu_launch_dim(%s, 1)), 0, rt_gpu_launch_stream()>>>(%s)", mangleKernel(stmt.KernelName), dimValues[0], dimValues[1], dimValues[2], dimValues[3], dimValues[4], dimValues[5], strings.Join(argValues, ", "))
		}
		fast := kernel != nil && kernel.Independent
		if fast {
			untracked := strings.Replace(launch, "<<<", "<false><<<", 1)
			if len(guards) == 0 {
				fmt.Fprintf(out, "%s%s;\n", indent, untracked)
			} else {
				fmt.Fprintf(out, "%sif (%s) {\n%s    %s;\n%s} else {\n", indent, strings.Join(guards, " && "), indent, untracked, indent)
			}
		}
		if !fast || len(guards) > 0 {
			prefix := indent
			if fast {
				prefix += "    "
			}
			for _, target := range targets {
				fmt.Fprintf(out, "%srt_gpu_watch(%s);\n", prefix, target)
			}
			fmt.Fprintf(out, "%s%s;\n", prefix, launch)
			if fast {
				fmt.Fprintf(out, "%s}\n", indent)
			}
		}
		fmt.Fprintf(out, "%srt_gpu_check_launch();\n", indent)
	case *ir.TimeSleepStmt:
		millis, err := e.emitOrderedOperand(stmt.Millis, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, millis.prelude)
		fmt.Fprintf(out, "%srt_time_sleep_millis(%s);\n", indent, millis.value)
	case *ir.HTTPListenStmt:
		port, err := e.emitOrderedOperand(stmt.Port, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, port.prelude)
		fmt.Fprintf(out, "%srt_http_listen(%s);\n", indent, port.value)
	case *ir.HTTPServeStmt:
		host, err := e.emitOrderedOperand(stmt.Host, e.scratch)
		if err != nil {
			return err
		}
		port, err := e.emitOrderedOperand(stmt.Port, e.scratch)
		if err != nil {
			return err
		}
		workers, err := e.emitOrderedOperand(stmt.Workers, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, host.prelude)
		e.writePrelude(out, indent, port.prelude)
		e.writePrelude(out, indent, workers.prelude)
		fmt.Fprintf(out, "%srt_http_serve(%s, %s, %s);\n", indent, host.value, port.value, workers.value)
	case *ir.HTTPUseStmt:
		if stmt.Prefix != nil {
			prefix, err := e.emitOrderedOperand(stmt.Prefix, e.scratch)
			if err != nil {
				return err
			}
			e.writePrelude(out, indent, prefix.prelude)
			fmt.Fprintf(out, "%srt_http_register_middleware(%s, %s);\n", indent, prefix.value, mangleFunc(stmt.HandlerName))
		} else {
			fmt.Fprintf(out, "%srt_http_register_middleware(RT_LIT(rt_string, NULL, 0), %s);\n", indent, mangleFunc(stmt.HandlerName))
		}
	case *ir.HTTPRouteStmt:
		method, err := e.emitOrderedOperand(stmt.Method, e.scratch)
		if err != nil {
			return err
		}
		path, err := e.emitOrderedOperand(stmt.Path, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, method.prelude)
		e.writePrelude(out, indent, path.prelude)
		if e.program.GPUFunctions[stmt.HandlerName] {
			fmt.Fprintf(out, "%srt_http_register_route_gpu(%s, %s, %s);\n", indent, method.value, path.value, mangleFunc(stmt.HandlerName))
		} else {
			fmt.Fprintf(out, "%srt_http_register_route(%s, %s, %s);\n", indent, method.value, path.value, mangleFunc(stmt.HandlerName))
		}
	case *ir.HTTPNotFoundStmt:
		fmt.Fprintf(out, "%srt_http_register_not_found(%s);\n", indent, mangleFunc(stmt.HandlerName))
	case *ir.HTTPSetStmt:
		request, err := e.emitOrderedOperand(stmt.Request, e.scratch)
		if err != nil {
			return err
		}
		key, err := e.emitOrderedOperand(stmt.Key, e.scratch)
		if err != nil {
			return err
		}
		val, err := e.emitOrderedOperand(stmt.Val, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, request.prelude)
		e.writePrelude(out, indent, key.prelude)
		e.writePrelude(out, indent, val.prelude)
		fmt.Fprintf(out, "%srt_http_set_context(%s, %s, %s);\n", indent, request.value, key.value, val.value)
	case *ir.HTTPSetHeaderStmt:
		request, err := e.emitOrderedOperand(stmt.Request, e.scratch)
		if err != nil {
			return err
		}
		name, err := e.emitOrderedOperand(stmt.Name, e.scratch)
		if err != nil {
			return err
		}
		val, err := e.emitOrderedOperand(stmt.Val, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, request.prelude)
		e.writePrelude(out, indent, name.prelude)
		e.writePrelude(out, indent, val.prelude)
		fmt.Fprintf(out, "%srt_http_set_header(%s, %s, %s);\n", indent, request.value, name.value, val.value)
	case *ir.HTTPTextStmt:
		request, err := e.emitOrderedOperand(stmt.Request, e.scratch)
		if err != nil {
			return err
		}
		status, err := e.emitOrderedOperand(stmt.Status, e.scratch)
		if err != nil {
			return err
		}
		body, err := e.emitOrderedOperand(stmt.Body, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, request.prelude)
		e.writePrelude(out, indent, status.prelude)
		e.writePrelude(out, indent, body.prelude)
		fmt.Fprintf(out, "%srt_http_text(%s, %s, %s);\n", indent, request.value, status.value, body.value)
	case *ir.HTTPJSONStmt:
		request, err := e.emitOrderedOperand(stmt.Request, e.scratch)
		if err != nil {
			return err
		}
		status, err := e.emitOrderedOperand(stmt.Status, e.scratch)
		if err != nil {
			return err
		}
		body, err := e.emitOrderedOperand(stmt.Body, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, request.prelude)
		e.writePrelude(out, indent, status.prelude)
		e.writePrelude(out, indent, body.prelude)
		fmt.Fprintf(out, "%srt_http_json(%s, %s, %s);\n", indent, request.value, status.value, body.value)
	case *ir.HTTPStatusStmt:
		request, err := e.emitOrderedOperand(stmt.Request, e.scratch)
		if err != nil {
			return err
		}
		status, err := e.emitOrderedOperand(stmt.Status, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, request.prelude)
		e.writePrelude(out, indent, status.prelude)
		fmt.Fprintf(out, "%srt_http_status(%s, %s);\n", indent, request.value, status.value)
	case *ir.HTTPRespondStmt:
		request, err := e.emitOrderedOperand(stmt.Request, e.scratch)
		if err != nil {
			return err
		}
		status, err := e.emitOrderedOperand(stmt.Status, e.scratch)
		if err != nil {
			return err
		}
		contentType, err := e.emitOrderedOperand(stmt.ContentType, e.scratch)
		if err != nil {
			return err
		}
		body, err := e.emitOrderedOperand(stmt.Body, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, request.prelude)
		e.writePrelude(out, indent, status.prelude)
		e.writePrelude(out, indent, contentType.prelude)
		e.writePrelude(out, indent, body.prelude)
		fmt.Fprintf(out, "%srt_http_respond(%s, %s, %s, %s);\n", indent, request.value, status.value, contentType.value, body.value)
	case *ir.ExprStmt:
		expr, err := e.emitOrderedExpr(stmt.Expr, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, expr.prelude)
		fmt.Fprintf(out, "%s%s;\n", indent, expr.value)
	default:
		return fmt.Errorf("unsupported IR statement %T", stmt)
	}

	return nil
}

func (e *funcEmitter) emitStmts(out *bytes.Buffer, stmts []ir.Stmt, level int, opts Options) error {
	for _, stmt := range stmts {
		if err := e.emitStmt(out, stmt, level, opts); err != nil {
			return err
		}
	}

	return nil
}

func (e *funcEmitter) writePrelude(out *bytes.Buffer, indent string, lines []string) {
	for _, line := range lines {
		fmt.Fprintf(out, "%s%s\n", indent, line)
	}
}

func returnExprs(stmt *ir.ReturnStmt) []ir.Expr {
	if len(stmt.Values) > 0 {
		return stmt.Values
	}
	if stmt.Value != nil {
		return []ir.Expr{stmt.Value}
	}
	return nil
}

func isOpaqueRuntimeStructName(name string) bool {
	return name == "trux_sqlite_db" || name == "trux_sqlite_stmt" || isOpaqueRuntimeStruct(name)
}

func isOpaqueRuntimePointer(typ ast.Type) bool {
	ptr, ok := typ.(*ast.PointerType)
	if !ok {
		return false
	}
	st, ok := ptr.Elem.(*ast.StructType)
	return ok && isOpaqueRuntimeStructName(st.TargetName())
}

func isStringBuilderPointer(typ ast.Type) bool {
	ptr, ok := typ.(*ast.PointerType)
	if !ok {
		return false
	}
	st, ok := ptr.Elem.(*ast.StructType)
	return ok && st.TargetName() == "trux_string_builder"
}

func exprSafeForDirectTarget(expr ir.Expr) bool {
	if expr == nil {
		return true
	}
	if !isDynamicType(expr.Type()) {
		return true
	}
	switch expr.(type) {
	case *ir.StringLiteral, *ir.NilLiteral:
		return true
	}
	return allocatesDirectlyInTargetArena(expr)
}

func allocatesDirectlyInTargetArena(expr ir.Expr) bool {
	switch expr := expr.(type) {
	case *ir.CloneExpr, *ir.MakeExpr, *ir.NewExpr, *ir.ReadLineExpr, *ir.EnvExpr,
		*ir.CreateDirExpr, *ir.RemoveExpr, *ir.WriteFileExpr, *ir.WriteCSVExpr, *ir.WritePPMExpr,
		*ir.ReadFileExpr, *ir.ReadDirExpr, *ir.ReadCSVExpr, *ir.ReadPPMExpr:
		return true
	case *ir.StringsCallExpr:
		return expr.Kind == semtypes.StringsCallBuilder || expr.Kind == semtypes.StringsCallBuild
	case *ir.BinaryExpr:
		return expr.Operator == "+" && ast.TypeEqual(expr.Type(), ast.StringType)
	case *ir.ErrorsNewExpr:
		return exprSafeForDirectTarget(expr.Message)
	case *ir.ArrayLiteral:
		for _, elem := range expr.Elements {
			if !exprSafeForDirectTarget(elem) {
				return false
			}
		}
		return true
	case *ir.ListLiteral:
		for _, elem := range expr.Elements {
			if !exprSafeForDirectTarget(elem) {
				return false
			}
		}
		return true
	case *ir.MapLiteral:
		for _, entry := range expr.Entries {
			if !exprSafeForDirectTarget(entry.Key) || !exprSafeForDirectTarget(entry.Value) {
				return false
			}
		}
		return true
	case *ir.StructLiteral:
		for _, f := range expr.Fields {
			if !exprSafeForDirectTarget(f.Value) {
				return false
			}
		}
		return true
	case *ir.UnaryExpr:
		if expr.Operator == "&" {
			if lit, ok := expr.Operand.(*ir.StructLiteral); ok {
				return allocatesDirectlyInTargetArena(lit)
			}
		}
		return false
	case *ir.KeysExpr:
		return !isDynamicType(expr.MapType.Key)
	case *ir.ValuesExpr:
		return !isDynamicType(expr.MapType.Value)
	default:
		return false
	}
}

func (e *funcEmitter) allocatesDirectlyInResultArena(expr ir.Expr) bool {
	if allocatesDirectlyInTargetArena(expr) {
		return true
	}
	if ident, ok := expr.(*ir.IdentExpr); ok && e.directResultLocals[ident.Name] {
		return true
	}
	return false
}

func findProgramFunc(program *ir.Program, name string) *ir.Func {
	if program == nil {
		return nil
	}
	for _, fn := range program.Functions {
		if fn.Name == name {
			return fn
		}
	}
	return nil
}

func typeContainsPointer(program *ir.Program, typ ast.Type, visited map[string]bool) bool {
	switch t := typ.(type) {
	case *ast.PointerType:
		return !isStringBuilderPointer(t) && !isOpaqueRuntimePointer(t)
	case *ast.SliceType:
		return typeContainsPointer(program, t.Elem, visited)
	case *ast.ArrayType:
		return typeContainsPointer(program, t.Elem, visited)
	case *ast.ListType:
		return typeContainsPointer(program, t.Elem, visited)
	case *ast.MapType:
		return typeContainsPointer(program, t.Key, visited) || typeContainsPointer(program, t.Value, visited)
	case *ast.StructType:
		if program == nil {
			return true
		}
		name := t.TargetName()
		if visited[name] {
			return false
		}
		sig, ok := program.Structs[name]
		if !ok {
			return true
		}
		if visited == nil {
			visited = make(map[string]bool)
		}
		visited[name] = true
		for _, f := range sig.Fields {
			if typeContainsPointer(program, f.Type, visited) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func typeCanStoreDynamicInCollectionArena(program *ir.Program, typ ast.Type, visited map[string]bool) bool {
	switch t := typ.(type) {
	case *ast.ListType:
		return typeHasDynamicData(program, t.Elem) || typeCanStoreDynamicInCollectionArena(program, t.Elem, visited)
	case *ast.MapType:
		return typeHasDynamicData(program, t.Key) || typeHasDynamicData(program, t.Value) ||
			typeCanStoreDynamicInCollectionArena(program, t.Key, visited) ||
			typeCanStoreDynamicInCollectionArena(program, t.Value, visited)
	case *ast.SliceType:
		return typeCanStoreDynamicInCollectionArena(program, t.Elem, visited)
	case *ast.ArrayType:
		return typeCanStoreDynamicInCollectionArena(program, t.Elem, visited)
	case *ast.PointerType:
		if isStringBuilderPointer(t) || isOpaqueRuntimePointer(t) {
			return false
		}
		return typeCanStoreDynamicInCollectionArena(program, t.Elem, visited)
	case *ast.StructType:
		if program == nil {
			return true
		}
		name := t.TargetName()
		if visited[name] {
			return false
		}
		sig, ok := program.Structs[name]
		if !ok {
			return true
		}
		if visited == nil {
			visited = make(map[string]bool)
		}
		visited[name] = true
		for _, f := range sig.Fields {
			if typeCanStoreDynamicInCollectionArena(program, f.Type, visited) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func typeHasDynamicData(program *ir.Program, typ ast.Type) bool {
	if st, ok := typ.(*ast.StructType); ok && program != nil {
		if sig, ok := program.Structs[st.TargetName()]; ok {
			for _, f := range sig.Fields {
				if typeHasDynamicData(program, f.Type) {
					return true
				}
			}
			return false
		}
	}
	return isDynamicType(typ)
}

func hasMutableDynamicInterior(program *ir.Program, typ ast.Type) bool {
	switch t := typ.(type) {
	case ast.ScalarType:
		return false
	case *ast.SliceType:
		return typeHasDynamicData(program, t.Elem)
	case *ast.ArrayType:
		return typeHasDynamicData(program, t.Elem)
	case *ast.ListType:
		return typeHasDynamicData(program, t.Elem)
	case *ast.MapType:
		return typeHasDynamicData(program, t.Key) || typeHasDynamicData(program, t.Value)
	case *ast.PointerType:
		if isStringBuilderPointer(t) {
			return false
		}
		if isOpaqueRuntimePointer(t) {
			return true
		}
		return typeHasDynamicData(program, t.Elem)
	case *ast.StructType:
		return typeHasDynamicData(program, t)
	default:
		return true
	}
}

func findDirectResultLocals(program *ir.Program, fn *ir.Func) map[string]bool {
	if fn == nil || !isDynamicType(fn.ReturnType) {
		return nil
	}
	params := make(map[string]bool, len(fn.Params))
	for _, p := range fn.Params {
		params[p.Name] = true
	}
	declCounts := make(map[string]int)
	var countDecls func([]ir.Stmt)
	countDecls = func(stmts []ir.Stmt) {
		for _, stmt := range stmts {
			switch s := stmt.(type) {
			case *ir.LetStmt:
				if len(s.Bindings) > 1 {
					for _, b := range s.Bindings {
						if b.Name != "_" {
							declCounts[b.Name]++
						}
					}
				} else if s.Name != "_" {
					declCounts[s.Name]++
				}
			case *ir.IfStmt:
				countDecls(s.Then)
				countDecls(s.Else)
			case *ir.ForStmt:
				if s.Init != nil {
					countDecls([]ir.Stmt{s.Init})
				}
				countDecls(s.Body)
				if s.Post != nil {
					countDecls([]ir.Stmt{s.Post})
				}
			}
		}
	}
	countDecls(fn.Body)

	var result map[string]bool
	for i, stmt := range fn.Body {
		letStmt, ok := stmt.(*ir.LetStmt)
		if !ok || len(letStmt.Bindings) > 1 || letStmt.Name == "" || letStmt.Name == "_" {
			continue
		}
		if params[letStmt.Name] || declCounts[letStmt.Name] != 1 {
			continue
		}
		if letStmt.Local != nil && letStmt.Local.AddressTaken {
			continue
		}
		if !isDynamicType(letStmt.Type) || hasMutableDynamicInterior(program, letStmt.Type) {
			continue
		}
		if !allocatesDirectlyInTargetArena(letStmt.Value) {
			continue
		}
		if localEligibleForResultArena(letStmt.Name, fn.Body[i+1:]) {
			if result == nil {
				result = make(map[string]bool)
			}
			result[letStmt.Name] = true
		}
	}
	return result
}

func localEligibleForResultArena(name string, rest []ir.Stmt) bool {
	returnsSeen := 0
	ok := true
	var walk func([]ir.Stmt)
	walk = func(stmts []ir.Stmt) {
		for _, stmt := range stmts {
			if !ok || stmt == nil {
				return
			}
			switch s := stmt.(type) {
			case *ir.AssignStmt:
				if len(s.Targets) > 1 {
					for _, t := range s.Targets {
						if t.Name == name {
							ok = false
							return
						}
					}
				} else if s.Name == name {
					ok = false
					return
				}
			case *ir.ReturnStmt:
				returnsSeen++
				matches := 0
				for _, val := range returnExprs(s) {
					if ident, isIdent := val.(*ir.IdentExpr); isIdent && ident.Name == name {
						matches++
					}
				}
				if matches != 1 {
					ok = false
					return
				}
			case *ir.IfStmt:
				walk(s.Then)
				walk(s.Else)
			case *ir.ForStmt:
				if s.Init != nil {
					walk([]ir.Stmt{s.Init})
				}
				walk(s.Body)
				if s.Post != nil {
					walk([]ir.Stmt{s.Post})
				}
			}
		}
	}
	walk(rest)
	return ok && returnsSeen > 0
}

func needsReturnCopyOut(expr ir.Expr) bool {
	if !isDynamicType(expr.Type()) {
		return false
	}
	switch expr.Ownership() {
	case semtypes.OriginFrameOwned, semtypes.OriginScratch, semtypes.OriginShared, semtypes.OriginUnknown:
		return true
	default:
		return false
	}
}

func needsDurableCopy(expr ir.Expr) bool {
	if !isDynamicType(expr.Type()) || isOpaqueRuntimePointer(expr.Type()) {
		return false
	}
	switch expr.(type) {
	case *ir.StringLiteral, *ir.NilLiteral:
		return false
	default:
		return true
	}
}

func (e *funcEmitter) collectionValueArena(collection ir.Expr) string {
	if collection.Ownership() == semtypes.OriginOwned || collection.Ownership() == semtypes.OriginShared {
		return durableArena
	}
	return e.scratch
}

func (e *funcEmitter) lvalueValueArena(expr ir.Expr) string {
	for {
		switch target := expr.(type) {
		case *ir.FieldExpr:
			if _, ok := target.Object.Type().(*ast.PointerType); ok {
				return e.collectionValueArena(target.Object)
			}
			expr = target.Object
		case *ir.IndexExpr:
			return e.collectionValueArena(target.Collection)
		case *ir.UnaryExpr:
			if target.Operator == "*" {
				return e.collectionValueArena(target.Operand)
			}
			return e.collectionValueArena(target)
		case *ir.IdentExpr:
			// A by-value local or parameter struct lives in this call frame;
			// any return or durable store of it copies out at that boundary.
			return e.scratch
		default:
			return e.collectionValueArena(expr)
		}
	}
}

func (e *funcEmitter) emitLValue(expr ir.Expr, targetArena string) (emittedExpr, error) {
	switch expr := expr.(type) {
	case *ir.IdentExpr:
		return emittedExpr{value: localValue(expr.Name, expr.Local)}, nil
	case *ir.UnaryExpr:
		if expr.Operator == "*" {
			op, err := e.emitOrderedOperand(expr.Operand, targetArena)
			if err != nil {
				return emittedExpr{}, err
			}
			elemCType, err := emitType(expr.Type())
			if err != nil {
				return emittedExpr{}, err
			}
			val := fmt.Sprintf("(*((%s*)rt_check_not_null_at(%s, %s, %d, %d)))",
				elemCType,
				op.value,
				cStringLiteral(sourcePath(expr.Pos.File, e.opts.SourceRoot)),
				expr.Pos.Line,
				expr.Pos.Column,
			)
			return emittedExpr{prelude: op.prelude, value: val}, nil
		}
	case *ir.FieldExpr:
		if ptrType, ok := expr.Object.Type().(*ast.PointerType); ok {
			obj, err := e.emitOrderedOperand(expr.Object, targetArena)
			if err != nil {
				return emittedExpr{}, err
			}
			structCType, err := emitType(ptrType.Elem)
			if err != nil {
				return emittedExpr{}, err
			}
			val := fmt.Sprintf("(((%s*)rt_check_not_null_at(%s, %s, %d, %d))->%s)",
				structCType,
				obj.value,
				cStringLiteral(sourcePath(expr.Pos.File, e.opts.SourceRoot)),
				expr.Pos.Line,
				expr.Pos.Column,
				mangleIdent(expr.Field),
			)
			return emittedExpr{prelude: obj.prelude, value: val}, nil
		}
		obj, err := e.emitLValue(expr.Object, targetArena)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: obj.prelude, value: fmt.Sprintf("(%s.%s)", obj.value, mangleIdent(expr.Field))}, nil
	case *ir.IndexExpr:
		collection, err := e.emitOrderedOperand(expr.Collection, targetArena)
		if err != nil {
			return emittedExpr{}, err
		}
		index, err := e.emitOrderedOperand(expr.Index, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		addrFn, err := collectionHelper("addr", expr.Collection.Type())
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: joinPreludes(collection, index), value: fmt.Sprintf("(*%s(%s, %s))", addrFn, collection.value, index.value)}, nil
	}
	return e.emitOrderedOperand(expr, targetArena)
}

func (e *funcEmitter) emitDefaultValue(typ ast.Type, targetArena string) (string, error) {
	return emitDefaultValueForProgram(e.program, typ, targetArena)
}

func emitDefaultValueForProgram(program *ir.Program, typ ast.Type, targetArena string) (string, error) {
	switch t := typ.(type) {
	case ast.ScalarType:
		switch {
		case ast.TypeEqual(t, ast.IntType):
			return "0", nil
		case ast.TypeEqual(t, ast.FloatType):
			return "0.0", nil
		case ast.TypeEqual(t, ast.BoolType):
			return "false", nil
		case ast.TypeEqual(t, ast.StringType):
			return "RT_LIT(rt_string, NULL, 0)", nil
		case ast.TypeEqual(t, ast.ErrorType):
			return "NULL", nil
		default:
			return "", fmt.Errorf("unsupported default value type %s", typ)
		}
	case *ast.PointerType:
		return "NULL", nil
	case *ast.SliceType:
		cType, err := emitType(t)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("RT_LIT(%s, NULL, 0)", cType), nil
	case *ast.ArrayType:
		cType, err := emitType(t)
		if err != nil {
			return "", err
		}
		elemCType, err := emitType(t.Elem)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("RT_LIT(%s, (%s*)rt_arena_alloc_count(%s, %d, sizeof(%s), true), %d)", cType, elemCType, targetArena, t.Length, elemCType, t.Length), nil
	case *ast.ListType:
		newFn, err := listHelper("new", t)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%s(%s, 0)", newFn, targetArena), nil
	case *ast.MapType:
		mapName, err := mapRuntimeName(t)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("rt_map_%s_new(%s, 0)", mapName, targetArena), nil
	case *ast.StructType:
		cType, err := emitType(t)
		if err != nil {
			return "", err
		}
		if program == nil {
			return fmt.Sprintf("RT_LIT(%s, 0)", cType), nil
		}
		sig, ok := program.Structs[t.TargetName()]
		if !ok || len(sig.Fields) == 0 {
			return fmt.Sprintf("RT_LIT(%s, 0)", cType), nil
		}
		var vals []string
		for _, f := range sig.Fields {
			v, err := emitDefaultValueForProgram(program, f.Type, targetArena)
			if err != nil {
				return "", err
			}
			vals = append(vals, v)
		}
		return fmt.Sprintf("RT_LIT(%s, %s)", cType, strings.Join(vals, ", ")), nil
	default:
		return "", fmt.Errorf("unsupported default value type %s", typ)
	}
}

func emitCondition(expr ir.Expr) (string, error) {
	condition, err := emitExpr(expr, frameArena)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(condition, "(") && strings.HasSuffix(condition, ")") {
		return condition[1 : len(condition)-1], nil
	}
	return condition, nil
}

func (e *funcEmitter) emitCondition(expr ir.Expr) (emittedExpr, error) {
	condition, err := e.emitOrderedExpr(expr, e.scratch)
	if err != nil {
		return emittedExpr{}, err
	}
	condition.value = trimParens(condition.value)
	return condition, nil
}

func (e *funcEmitter) emitAggregateOperand(expr ir.Expr, arena string) (emittedExpr, error) {
	value, err := e.emitOrderedOperand(expr, arena)
	if _, ok := expr.Type().(*ast.GPUBufferType); ok {
		value.value = "rt_gpu_store(" + value.value + ")"
	}
	return value, err
}

// Selecting a durable allocator only affects new allocations. An existing
// local (or a literal containing one) can still point into the callee frame.
// Copy it before publishing it through a pointer or a mutable parameter.
func (e *funcEmitter) emitStoredOperand(expr ir.Expr, arena string) (emittedExpr, error) {
	if _, ok := expr.Type().(*ast.GPUBufferType); ok {
		return e.emitAggregateOperand(expr, arena)
	}
	if arena == e.scratch || !needsDurableCopy(expr) {
		return e.emitOrderedOperand(expr, arena)
	}
	if allocatesDirectlyInTargetArena(expr) {
		return e.emitOrderedOperand(expr, arena)
	}
	value, err := e.emitOrderedOperand(expr, e.scratch)
	if err != nil {
		return emittedExpr{}, err
	}
	value.value, err = emitClone(expr.Type(), arena, value.value)
	return value, err
}

func (e *funcEmitter) emitOrderedOperand(expr ir.Expr, targetArena string) (emittedExpr, error) {
	value, err := e.emitOrderedExpr(expr, targetArena)
	if err != nil {
		return emittedExpr{}, err
	}
	if !exprHasSideEffect(expr) {
		return value, nil
	}

	tmp, err := e.newTemp(expr.Type(), value.value)
	if err != nil {
		return emittedExpr{}, err
	}
	value.prelude = append(value.prelude, tmp.decl)
	value.value = tmp.name
	return value, nil
}

func (e *funcEmitter) emitOrderedExpr(expr ir.Expr, targetArena string) (emittedExpr, error) {
	switch expr := expr.(type) {
	case *ir.ArrayLiteral:
		values, err := e.emitOrderedValueArray(expr.Elements, targetArena)
		if err != nil {
			return emittedExpr{}, err
		}
		ctor, err := collectionHelper("from_values", expr.Type())
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: values.prelude, value: fmt.Sprintf("%s(%s, %s, %d)", ctor, targetArena, values.value, len(expr.Elements))}, nil
	case *ir.ListLiteral:
		values, err := e.emitOrderedValueArray(expr.Elements, targetArena)
		if err != nil {
			return emittedExpr{}, err
		}
		ctor, err := listHelper("from_values", expr.Type())
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: values.prelude, value: fmt.Sprintf("%s(%s, %s, %d)", ctor, targetArena, values.value, len(expr.Elements))}, nil
	case *ir.StructLiteral:
		st := expr.Type().(*ast.StructType)
		cType, err := emitType(st)
		if err != nil {
			return emittedExpr{}, err
		}
		sig, ok := e.program.Structs[st.TargetName()]
		if !ok {
			return emittedExpr{}, fmt.Errorf("unknown struct %s", st.TargetName())
		}
		provided := make(map[string]string, len(expr.Fields))
		var prelude []string
		for _, f := range expr.Fields {
			val, err := e.emitAggregateOperand(f.Value, targetArena)
			if err != nil {
				return emittedExpr{}, err
			}
			prelude = append(prelude, val.prelude...)
			provided[f.Name] = val.value
		}
		if len(sig.Fields) == 0 {
			return emittedExpr{prelude: prelude, value: fmt.Sprintf("RT_LIT(%s, 0)", cType)}, nil
		}
		fieldVals := make([]string, 0, len(sig.Fields))
		for _, declField := range sig.Fields {
			if val, ok := provided[declField.Name]; ok {
				fieldVals = append(fieldVals, val)
			} else {
				defVal, err := e.emitDefaultValue(declField.Type, targetArena)
				if err != nil {
					return emittedExpr{}, err
				}
				fieldVals = append(fieldVals, defVal)
			}
		}
		return emittedExpr{prelude: prelude, value: fmt.Sprintf("RT_LIT(%s, %s)", cType, strings.Join(fieldVals, ", "))}, nil
	case *ir.MapLiteral:
		mt := expr.Type().(*ast.MapType)
		mapName, err := mapRuntimeName(mt)
		if err != nil {
			return emittedExpr{}, err
		}
		tmp, err := e.newTemp(expr.Type(), fmt.Sprintf("rt_map_%s_new(%s, %d)", mapName, targetArena, len(expr.Entries)))
		if err != nil {
			return emittedExpr{}, err
		}
		prelude := []string{tmp.decl}
		for _, entry := range expr.Entries {
			k, err := e.emitOrderedOperand(entry.Key, targetArena)
			if err != nil {
				return emittedExpr{}, err
			}
			v, err := e.emitAggregateOperand(entry.Value, targetArena)
			if err != nil {
				return emittedExpr{}, err
			}
			prelude = append(prelude, k.prelude...)
			prelude = append(prelude, v.prelude...)
			prelude = append(prelude, fmt.Sprintf("rt_map_%s_set(%s, %s, %s);", mapName, tmp.name, k.value, v.value))
		}
		return emittedExpr{prelude: prelude, value: tmp.name}, nil
	case *ir.NewExpr:
		elemCType, err := emitType(expr.ElemType)
		if err != nil {
			return emittedExpr{}, err
		}
		defVal, err := e.emitDefaultValue(expr.ElemType, targetArena)
		if err != nil {
			return emittedExpr{}, err
		}
		ptrName := fmt.Sprintf("trux_tmp_%d", e.temp)
		e.temp++
		prelude := []string{
			fmt.Sprintf("%s* %s = (%s*)rt_arena_alloc(%s, sizeof(%s));", elemCType, ptrName, elemCType, targetArena, elemCType),
			fmt.Sprintf("*%s = %s;", ptrName, defVal),
		}
		return emittedExpr{prelude: prelude, value: ptrName}, nil
	case *ir.MakeExpr:
		if mt, ok := expr.Type().(*ast.MapType); ok {
			mapName, err := mapRuntimeName(mt)
			if err != nil {
				return emittedExpr{}, err
			}
			if expr.Len == nil {
				return emittedExpr{value: fmt.Sprintf("rt_map_%s_new(%s, 0)", mapName, targetArena)}, nil
			}
			length, err := e.emitOrderedOperand(expr.Len, e.scratch)
			if err != nil {
				return emittedExpr{}, err
			}
			return emittedExpr{prelude: length.prelude, value: fmt.Sprintf("rt_map_%s_new(%s, %s)", mapName, targetArena, length.value)}, nil
		}
		length, err := e.emitOrderedOperand(expr.Len, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		makeFn, err := sliceMakeHelper(expr.Type())
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: length.prelude, value: fmt.Sprintf("%s(%s, %s)", makeFn, targetArena, length.value)}, nil
	case *ir.CloneExpr:
		value, err := e.emitOrderedOperand(expr.Value, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		cloned, err := emitClone(expr.Value.Type(), targetArena, value.value)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: value.prelude, value: cloned}, nil
	case *ir.ReadFileExpr:
		path, err := e.emitOrderedOperand(expr.Path, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: path.prelude, value: fmt.Sprintf("rt_read_file(%s, %s)", targetArena, path.value)}, nil
	case *ir.CreateDirExpr:
		path, err := e.emitOrderedOperand(expr.Path, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: path.prelude, value: fmt.Sprintf("rt_create_dir(%s, %s)", targetArena, path.value)}, nil
	case *ir.RemoveExpr:
		path, err := e.emitOrderedOperand(expr.Path, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: path.prelude, value: fmt.Sprintf("rt_remove(%s, %s)", targetArena, path.value)}, nil
	case *ir.ReadDirExpr:
		path, err := e.emitOrderedOperand(expr.Path, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: path.prelude, value: fmt.Sprintf("rt_read_dir(%s, %s)", targetArena, path.value)}, nil
	case *ir.PathQueryExpr:
		path, err := e.emitOrderedOperand(expr.Path, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		switch expr.Kind {
		case semtypes.IOCallExists:
			return emittedExpr{prelude: path.prelude, value: fmt.Sprintf("rt_exists(%s)", path.value)}, nil
		case semtypes.IOCallIsFile:
			return emittedExpr{prelude: path.prelude, value: fmt.Sprintf("rt_is_file(%s)", path.value)}, nil
		case semtypes.IOCallIsDir:
			return emittedExpr{prelude: path.prelude, value: fmt.Sprintf("rt_is_dir(%s)", path.value)}, nil
		default:
			return emittedExpr{}, fmt.Errorf("unsupported path query expression %s", expr.Kind)
		}
	case *ir.ErrorsNewExpr:
		msgArena := e.scratch
		if exprSafeForDirectTarget(expr.Message) {
			msgArena = targetArena
		}
		msg, err := e.emitOrderedOperand(expr.Message, msgArena)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: msg.prelude, value: fmt.Sprintf("rt_error_new(%s, %s)", targetArena, msg.value)}, nil
	case *ir.ErrorsMessageExpr:
		errVal, err := e.emitOrderedOperand(expr.Err, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: errVal.prelude, value: fmt.Sprintf("rt_error_message(%s)", errVal.value)}, nil
	case *ir.ReadCSVExpr:
		path, err := e.emitOrderedOperand(expr.Path, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		columns, err := e.emitOrderedOperand(expr.Columns, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: joinPreludes(path, columns), value: fmt.Sprintf("rt_read_csv(%s, %s, %s)", targetArena, path.value, columns.value)}, nil
	case *ir.WriteFileExpr:
		path, err := e.emitOrderedOperand(expr.Path, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		contents, err := e.emitOrderedOperand(expr.Contents, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: joinPreludes(path, contents), value: fmt.Sprintf("rt_write_file(%s, %s, %s)", targetArena, path.value, contents.value)}, nil
	case *ir.WriteCSVExpr:
		path, err := e.emitOrderedOperand(expr.Path, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		cells, err := e.emitOrderedOperand(expr.Cells, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		columns, err := e.emitOrderedOperand(expr.Columns, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: joinPreludes(path, cells, columns), value: fmt.Sprintf("rt_write_csv(%s, %s, %s, %s)", targetArena, path.value, cells.value, columns.value)}, nil
	case *ir.WritePPMExpr:
		path, err := e.emitOrderedOperand(expr.Path, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		pixels, err := e.emitOrderedOperand(expr.Pixels, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		width, err := e.emitOrderedOperand(expr.Width, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		height, err := e.emitOrderedOperand(expr.Height, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: joinPreludes(path, pixels, width, height), value: fmt.Sprintf("rt_write_ppm(%s, %s, %s, %s, %s)", targetArena, path.value, pixels.value, width.value, height.value)}, nil
	case *ir.ImageDimensionExpr:
		path, err := e.emitOrderedOperand(expr.Path, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		switch expr.Kind {
		case semtypes.IOCallImageWidth:
			return emittedExpr{prelude: path.prelude, value: fmt.Sprintf("rt_image_width(%s)", path.value)}, nil
		case semtypes.IOCallImageHeight:
			return emittedExpr{prelude: path.prelude, value: fmt.Sprintf("rt_image_height(%s)", path.value)}, nil
		default:
			return emittedExpr{}, fmt.Errorf("unsupported image dimension expression %s", expr.Kind)
		}
	case *ir.ReadPPMExpr:
		path, err := e.emitOrderedOperand(expr.Path, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: path.prelude, value: fmt.Sprintf("rt_read_ppm(%s, %s)", targetArena, path.value)}, nil
	case *ir.HTTPRequestStringExpr:
		request, err := e.emitOrderedOperand(expr.Request, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		switch expr.Kind {
		case semtypes.HTTPCallMethod:
			return emittedExpr{prelude: request.prelude, value: fmt.Sprintf("rt_http_method(%s, %s)", targetArena, request.value)}, nil
		case semtypes.HTTPCallPath:
			return emittedExpr{prelude: request.prelude, value: fmt.Sprintf("rt_http_path(%s, %s)", targetArena, request.value)}, nil
		case semtypes.HTTPCallQuery:
			return emittedExpr{prelude: request.prelude, value: fmt.Sprintf("rt_http_query(%s, %s)", targetArena, request.value)}, nil
		case semtypes.HTTPCallBody:
			return emittedExpr{prelude: request.prelude, value: fmt.Sprintf("rt_http_body(%s, %s)", targetArena, request.value)}, nil
		case semtypes.HTTPCallHeader:
			name, err := e.emitOrderedOperand(expr.Name, e.scratch)
			if err != nil {
				return emittedExpr{}, err
			}
			return emittedExpr{prelude: joinPreludes(request, name), value: fmt.Sprintf("rt_http_header(%s, %s, %s)", targetArena, request.value, name.value)}, nil
		case semtypes.HTTPCallParam:
			name, err := e.emitOrderedOperand(expr.Name, e.scratch)
			if err != nil {
				return emittedExpr{}, err
			}
			return emittedExpr{prelude: joinPreludes(request, name), value: fmt.Sprintf("rt_http_param(%s, %s, %s)", targetArena, request.value, name.value)}, nil
		case semtypes.HTTPCallContext:
			name, err := e.emitOrderedOperand(expr.Name, e.scratch)
			if err != nil {
				return emittedExpr{}, err
			}
			return emittedExpr{prelude: joinPreludes(request, name), value: fmt.Sprintf("rt_http_context(%s, %s, %s)", targetArena, request.value, name.value)}, nil
		default:
			return emittedExpr{}, fmt.Errorf("unsupported HTTP request string expression %s", expr.Kind)
		}
	case *ir.GPUAllocExpr:
		e.gpuAllocation = true
		length, err := e.emitOrderedOperand(expr.Len, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		buf := expr.Type().(*ast.GPUBufferType)
		name, err := gpuElemName(buf.Elem)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: length.prelude, value: fmt.Sprintf("rt_gpu_alloc_%s(%s)", name, length.value)}, nil
	case *ir.GPUNameExpr:
		return e.emitGPUName(expr)
	case *ir.GPUFromExpr:
		e.gpuAllocation = true
		host, err := e.emitOrderedOperand(expr.Host, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		buf := expr.Type().(*ast.GPUBufferType)
		elem, err := gpuElemName(buf.Elem)
		if err != nil {
			return emittedExpr{}, err
		}
		tmp, err := e.newTemp(expr.Type(), fmt.Sprintf("rt_gpu_alloc_%s((int64_t)%s.len)", elem, host.value))
		if err != nil {
			return emittedExpr{}, err
		}
		prelude := append(append([]string{}, host.prelude...), tmp.decl)
		prelude = append(prelude, fmt.Sprintf("rt_gpu_copy_to_device_%s(%s, %s);", elem, host.value, tmp.name))
		return emittedExpr{prelude: prelude, value: tmp.name}, nil
	case *ir.CallExpr:
		switch typ := expr.Type().(type) {
		case *ast.GPUBufferType:
			e.gpuAllocation = true
		case *ast.TupleType:
			for _, field := range typ.Types {
				if _, ok := field.(*ast.GPUBufferType); ok {
					e.gpuAllocation = true
				}
			}
		}
		args := make([]emittedExpr, 0, len(expr.Args)+1)
		callResultArena := e.scratch
		if isDynamicType(expr.Type()) {
			callResultArena = targetArena
		}
		for _, arg := range expr.Args {
			argArena := e.scratch
			if isDynamicType(expr.Type()) && isDynamicType(arg.Type()) {
				argArena = callResultArena
			}
			emitArg, err := e.emitOrderedOperand(arg, argArena)
			if err != nil {
				return emittedExpr{}, err
			}
			args = append(args, emitArg)
		}
		values := []string{"trux_ctx", callResultArena}
		var prelude []string
		for _, arg := range args {
			prelude = append(prelude, arg.prelude...)
			values = append(values, arg.value)
		}
		return emittedExpr{prelude: prelude, value: fmt.Sprintf("%s(%s)", mangleFunc(expr.Callee), strings.Join(values, ", "))}, nil
	case *ir.SQLiteCallExpr:
		args := make([]emittedExpr, 0, len(expr.Args))
		callResultArena := e.scratch
		if isDynamicType(expr.Type()) {
			callResultArena = targetArena
		}
		for _, arg := range expr.Args {
			argArena := e.scratch
			if isDynamicType(expr.Type()) && isDynamicType(arg.Type()) {
				argArena = callResultArena
			}
			emitArg, err := e.emitOrderedOperand(arg, argArena)
			if err != nil {
				return emittedExpr{}, err
			}
			args = append(args, emitArg)
		}
		values := []string{callResultArena}
		var prelude []string
		for _, arg := range args {
			prelude = append(prelude, arg.prelude...)
			values = append(values, arg.value)
		}
		fnName := sqliteRuntimeFnName(expr.Kind)
		return emittedExpr{prelude: prelude, value: fmt.Sprintf("%s(%s)", fnName, strings.Join(values, ", "))}, nil
	case *ir.JSONCallExpr:
		callResultArena := e.scratch
		if isDynamicType(expr.Type()) {
			callResultArena = targetArena
		}
		var args []emittedExpr
		for _, arg := range expr.Args {
			argArena := e.scratch
			if isDynamicType(expr.Type()) && isDynamicType(arg.Type()) {
				argArena = callResultArena
			}
			emitArg, err := e.emitOrderedOperand(arg, argArena)
			if err != nil {
				return emittedExpr{}, err
			}
			args = append(args, emitArg)
		}
		values := []string{callResultArena}
		var prelude []string
		for _, arg := range args {
			prelude = append(prelude, arg.prelude...)
			values = append(values, arg.value)
		}
		fnName := jsonRuntimeFnName(expr.Kind)
		return emittedExpr{prelude: prelude, value: fmt.Sprintf("%s(%s)", fnName, strings.Join(values, ", "))}, nil
	case *ir.JWTCallExpr:
		callResultArena := e.scratch
		if isDynamicType(expr.Type()) {
			callResultArena = targetArena
		}
		var jwtArgs []emittedExpr
		for _, arg := range expr.Args {
			argArena := e.scratch
			if isDynamicType(expr.Type()) && isDynamicType(arg.Type()) {
				argArena = callResultArena
			}
			emitArg, err := e.emitOrderedOperand(arg, argArena)
			if err != nil {
				return emittedExpr{}, err
			}
			jwtArgs = append(jwtArgs, emitArg)
		}
		jwtValues := []string{callResultArena}
		var jwtPrelude []string
		for _, arg := range jwtArgs {
			jwtPrelude = append(jwtPrelude, arg.prelude...)
			jwtValues = append(jwtValues, arg.value)
		}
		return emittedExpr{prelude: jwtPrelude, value: fmt.Sprintf("%s(%s)", jwtRuntimeFnName(expr.Kind), strings.Join(jwtValues, ", "))}, nil
	case *ir.StringsCallExpr:
		callResultArena := e.scratch
		if expr.Kind == semtypes.StringsCallBuilder || expr.Kind == semtypes.StringsCallBuild {
			callResultArena = targetArena
		}
		values := []string{callResultArena}
		var prelude []string
		for _, arg := range expr.Args {
			emitArg, err := e.emitOrderedOperand(arg, e.scratch)
			if err != nil {
				return emittedExpr{}, err
			}
			prelude = append(prelude, emitArg.prelude...)
			values = append(values, emitArg.value)
		}
		return emittedExpr{prelude: prelude, value: fmt.Sprintf("%s(%s)", stringsRuntimeFnName(expr.Kind), strings.Join(values, ", "))}, nil
	case *ir.MathCallExpr:
		arg, err := e.emitOrderedOperand(expr.Arg, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: arg.prelude, value: fmt.Sprintf("%s(%s)", mathFuncName(expr.Kind), arg.value)}, nil
	case *ir.UnaryExpr:
		if expr.Operator == "&" {
			if _, ok := expr.Operand.(*ir.StructLiteral); ok {
				lit, err := e.emitOrderedExpr(expr.Operand, targetArena)
				if err != nil {
					return emittedExpr{}, err
				}
				elemCType, err := emitType(expr.Operand.Type())
				if err != nil {
					return emittedExpr{}, err
				}
				ptrName := fmt.Sprintf("trux_tmp_%d", e.temp)
				e.temp++
				prelude := append([]string{}, lit.prelude...)
				prelude = append(prelude,
					fmt.Sprintf("%s* %s = (%s*)rt_arena_alloc(%s, sizeof(%s));", elemCType, ptrName, elemCType, targetArena, elemCType),
					fmt.Sprintf("*%s = %s;", ptrName, lit.value),
				)
				return emittedExpr{prelude: prelude, value: ptrName}, nil
			}
			lval, err := e.emitLValue(expr.Operand, targetArena)
			if err != nil {
				return emittedExpr{}, err
			}
			return emittedExpr{prelude: lval.prelude, value: fmt.Sprintf("(&(%s))", lval.value)}, nil
		}
		if expr.Operator == "*" {
			operand, err := e.emitOrderedOperand(expr.Operand, targetArena)
			if err != nil {
				return emittedExpr{}, err
			}
			elemCType, err := emitType(expr.Type())
			if err != nil {
				return emittedExpr{}, err
			}
			val := fmt.Sprintf("(*((%s*)rt_check_not_null_at(%s, %s, %d, %d)))",
				elemCType,
				operand.value,
				cStringLiteral(sourcePath(expr.Pos.File, e.opts.SourceRoot)),
				expr.Pos.Line,
				expr.Pos.Column,
			)
			return emittedExpr{prelude: operand.prelude, value: val}, nil
		}
		operand, err := e.emitOrderedOperand(expr.Operand, targetArena)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: operand.prelude, value: emitUnaryValue(expr.Operator, expr.Type(), operand.value)}, nil
	case *ir.FieldExpr:
		obj, err := e.emitOrderedOperand(expr.Object, targetArena)
		if err != nil {
			return emittedExpr{}, err
		}
		if ptrType, ok := expr.Object.Type().(*ast.PointerType); ok {
			structCType, err := emitType(ptrType.Elem)
			if err != nil {
				return emittedExpr{}, err
			}
			val := fmt.Sprintf("(((%s*)rt_check_not_null_at(%s, %s, %d, %d))->%s)",
				structCType,
				obj.value,
				cStringLiteral(sourcePath(expr.Pos.File, e.opts.SourceRoot)),
				expr.Pos.Line,
				expr.Pos.Column,
				mangleIdent(expr.Field),
			)
			return emittedExpr{prelude: obj.prelude, value: val}, nil
		}
		return emittedExpr{prelude: obj.prelude, value: fmt.Sprintf("(%s.%s)", obj.value, mangleIdent(expr.Field))}, nil
	case *ir.MapLookupExpr:
		mVal, err := e.emitOrderedOperand(expr.Map, targetArena)
		if err != nil {
			return emittedExpr{}, err
		}
		kVal, err := e.emitOrderedOperand(expr.Key, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		mapName, err := mapRuntimeName(expr.MapType)
		if err != nil {
			return emittedExpr{}, err
		}
		valCType, err := emitType(expr.MapType.Value)
		if err != nil {
			return emittedExpr{}, err
		}
		tupleCType, err := emitType(expr.Type())
		if err != nil {
			return emittedExpr{}, err
		}
		okName := fmt.Sprintf("trux_ok_%d", e.temp)
		valName := fmt.Sprintf("trux_val_%d", e.temp)
		tmpName := fmt.Sprintf("trux_tmp_%d", e.temp)
		e.temp++
		prelude := joinPreludes(mVal, kVal)
		prelude = append(prelude,
			fmt.Sprintf("bool %s = false;", okName),
			fmt.Sprintf("%s %s = rt_map_%s_get_ok(%s, %s, &%s);", valCType, valName, mapName, mVal.value, kVal.value, okName),
			fmt.Sprintf("%s %s = RT_LIT(%s, %s, %s);", tupleCType, tmpName, tupleCType, valName, okName),
		)
		return emittedExpr{prelude: prelude, value: tmpName}, nil
	case *ir.KeysExpr:
		mVal, err := e.emitOrderedOperand(expr.Map, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		mapName, err := mapRuntimeName(expr.MapType)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: mVal.prelude, value: fmt.Sprintf("rt_map_%s_keys(%s, %s)", mapName, targetArena, mVal.value)}, nil
	case *ir.ValuesExpr:
		mVal, err := e.emitOrderedOperand(expr.Map, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		mapName, err := mapRuntimeName(expr.MapType)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: mVal.prelude, value: fmt.Sprintf("rt_map_%s_values(%s, %s)", mapName, targetArena, mVal.value)}, nil
	case *ir.BinaryExpr:
		if expr.Operator == "&&" || expr.Operator == "||" {
			return e.emitShortCircuit(expr, targetArena)
		}
		left, err := e.emitOrderedOperand(expr.Left, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		right, err := e.emitOrderedOperand(expr.Right, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		value, err := emitBinaryExprValue(expr, targetArena, left.value, right.value)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: joinPreludes(left, right), value: value}, nil
	case *ir.LenExpr:
		value, err := e.emitOrderedOperand(expr.Value, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		if ast.TypeEqual(expr.Value.Type(), ast.StringType) {
			return emittedExpr{prelude: value.prelude, value: fmt.Sprintf("rt_checked_len_i64(%s.len)", value.value)}, nil
		}
		if _, ok := expr.Value.Type().(*ast.ListType); ok {
			return emittedExpr{prelude: value.prelude, value: fmt.Sprintf("rt_checked_len_i64(%s->len)", value.value)}, nil
		}
		if mt, ok := expr.Value.Type().(*ast.MapType); ok {
			mapName, err := mapRuntimeName(mt)
			if err != nil {
				return emittedExpr{}, err
			}
			return emittedExpr{prelude: value.prelude, value: fmt.Sprintf("rt_map_%s_len(%s)", mapName, value.value)}, nil
		}
		return emittedExpr{prelude: value.prelude, value: fmt.Sprintf("rt_checked_len_i64(%s.len)", value.value)}, nil
	case *ir.IndexExpr:
		collection, err := e.emitOrderedOperand(expr.Collection, targetArena)
		if err != nil {
			return emittedExpr{}, err
		}
		index, err := e.emitOrderedOperand(expr.Index, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		if ast.TypeEqual(expr.Collection.Type(), ast.StringType) {
			return emittedExpr{prelude: joinPreludes(collection, index), value: fmt.Sprintf("rt_string_index(%s, %s)", collection.value, index.value)}, nil
		}
		getter, err := collectionHelper("get", expr.Collection.Type())
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: joinPreludes(collection, index), value: fmt.Sprintf("%s(%s, %s)", getter, collection.value, index.value)}, nil
	case *ir.SliceExpr:
		collection, err := e.emitOrderedOperand(expr.Collection, targetArena)
		if err != nil {
			return emittedExpr{}, err
		}
		hasStart, start, err := e.emitOrderedOptionalBound(expr.Start)
		if err != nil {
			return emittedExpr{}, err
		}
		hasEnd, end, err := e.emitOrderedOptionalBound(expr.End)
		if err != nil {
			return emittedExpr{}, err
		}
		prelude := append([]string{}, collection.prelude...)
		prelude = append(prelude, start.prelude...)
		prelude = append(prelude, end.prelude...)
		if ast.TypeEqual(expr.Collection.Type(), ast.StringType) {
			return emittedExpr{prelude: prelude, value: fmt.Sprintf("rt_string_slice(%s, %s, %s, %s, %s)", collection.value, hasStart, start.value, hasEnd, end.value)}, nil
		}
		sliceFn, err := collectionHelper("slice", expr.Collection.Type())
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: prelude, value: fmt.Sprintf("%s(%s, %s, %s, %s, %s)", sliceFn, collection.value, hasStart, start.value, hasEnd, end.value)}, nil
	default:
		value, err := emitExpr(expr, targetArena)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{value: value}, nil
	}
}

type tempExpr struct {
	name string
	decl string
}

func (e *funcEmitter) emitShortCircuit(expr *ir.BinaryExpr, targetArena string) (emittedExpr, error) {
	left, err := e.emitOrderedOperand(expr.Left, targetArena)
	if err != nil {
		return emittedExpr{}, err
	}
	right, err := e.emitOrderedOperand(expr.Right, targetArena)
	if err != nil {
		return emittedExpr{}, err
	}
	tmp, err := e.newTemp(ast.BoolType, left.value)
	if err != nil {
		return emittedExpr{}, err
	}
	cond := tmp.name
	if expr.Operator == "||" {
		cond = "!(" + tmp.name + ")"
	}
	prelude := append([]string{}, left.prelude...)
	prelude = append(prelude, tmp.decl)
	prelude = append(prelude, "if ("+cond+") {")
	for _, line := range right.prelude {
		prelude = append(prelude, "    "+line)
	}
	prelude = append(prelude, "    "+tmp.name+" = "+right.value+";")
	prelude = append(prelude, "}")
	return emittedExpr{prelude: prelude, value: tmp.name}, nil
}

func (e *funcEmitter) newTemp(typ ast.Type, value string) (tempExpr, error) {
	cType, err := emitType(typ)
	if err != nil {
		return tempExpr{}, err
	}
	name := fmt.Sprintf("trux_tmp_%d", e.temp)
	e.temp++
	return tempExpr{
		name: name,
		decl: fmt.Sprintf("%s %s = %s;", cType, name, value),
	}, nil
}

func joinPreludes(values ...emittedExpr) []string {
	var prelude []string
	for _, value := range values {
		prelude = append(prelude, value.prelude...)
	}
	return prelude
}

func (e *funcEmitter) emitOrderedValueArray(elements []ir.Expr, targetArena string) (emittedExpr, error) {
	if len(elements) == 0 {
		return emittedExpr{value: "NULL"}, nil
	}
	elemType := elements[0].Type()
	cType, err := emitType(elemType)
	if err != nil {
		return emittedExpr{}, err
	}
	values := make([]string, 0, len(elements))
	var prelude []string
	for _, elem := range elements {
		value, err := e.emitAggregateOperand(elem, targetArena)
		if err != nil {
			return emittedExpr{}, err
		}
		prelude = append(prelude, value.prelude...)
		values = append(values, value.value)
	}
	return emittedExpr{prelude: prelude, value: fmt.Sprintf("RT_ARRAY(%s, %d, %s)", cType, len(values), strings.Join(values, ", "))}, nil
}

func (e *funcEmitter) emitOrderedOptionalBound(expr ir.Expr) (string, emittedExpr, error) {
	if expr == nil {
		return "false", emittedExpr{value: "0"}, nil
	}
	value, err := e.emitOrderedOperand(expr, e.scratch)
	if err != nil {
		return "", emittedExpr{}, err
	}
	return "true", value, nil
}

func exprHasSideEffect(expr ir.Expr) bool {
	switch expr := expr.(type) {
	case *ir.ReadLineExpr, *ir.ReadIntExpr, *ir.ReadFloatExpr, *ir.ReadBoolExpr,
		*ir.ReadFileExpr, *ir.ReadCSVExpr, *ir.ImageDimensionExpr, *ir.ReadPPMExpr,
		*ir.TimeNowExpr, *ir.HTTPRequestStringExpr, *ir.GPUAllocExpr, *ir.GPUFromExpr, *ir.CallExpr, *ir.SQLiteCallExpr, *ir.JSONCallExpr, *ir.JWTCallExpr, *ir.StringsCallExpr,
		*ir.ErrorsNewExpr, *ir.WriteFileExpr, *ir.WriteCSVExpr, *ir.WritePPMExpr,
		*ir.CreateDirExpr, *ir.RemoveExpr, *ir.ReadDirExpr, *ir.PathQueryExpr, *ir.EnvExpr,
		*ir.StructLiteral, *ir.MapLiteral, *ir.NewExpr, *ir.MapLookupExpr, *ir.KeysExpr, *ir.ValuesExpr:
		return true
	case *ir.MathCallExpr:
		return exprHasSideEffect(expr.Arg)
	case *ir.FieldExpr:
		if _, isPtr := expr.Object.Type().(*ast.PointerType); isPtr {
			return true
		}
		return exprHasSideEffect(expr.Object)
	case *ir.ArrayLiteral:
		for _, elem := range expr.Elements {
			if exprHasSideEffect(elem) {
				return true
			}
		}
	case *ir.ListLiteral:
		for _, elem := range expr.Elements {
			if exprHasSideEffect(elem) {
				return true
			}
		}
	case *ir.MakeExpr:
		return exprHasSideEffect(expr.Len)
	case *ir.CloneExpr:
		return exprHasSideEffect(expr.Value)
	case *ir.UnaryExpr:
		if expr.Operator == "*" || expr.Operator == "&" {
			return true
		}
		return exprHasSideEffect(expr.Operand)
	case *ir.BinaryExpr:
		return exprHasSideEffect(expr.Left) || exprHasSideEffect(expr.Right)
	case *ir.LenExpr:
		return exprHasSideEffect(expr.Value)
	case *ir.IndexExpr:
		return exprHasSideEffect(expr.Collection) || exprHasSideEffect(expr.Index)
	case *ir.SliceExpr:
		return exprHasSideEffect(expr.Collection) || exprHasSideEffect(expr.Start) || exprHasSideEffect(expr.End)
	}
	return false
}

func emitExpr(expr ir.Expr, targetArena string) (string, error) {
	switch expr := expr.(type) {
	case *ir.IdentExpr:
		return localValue(expr.Name, expr.Local), nil
	case *ir.IntLiteral:
		return intLiteral(expr.Value), nil
	case *ir.FloatLiteral:
		return expr.Value, nil
	case *ir.StringLiteral:
		return fmt.Sprintf("RT_LIT(rt_string, (const uint8_t*)%s, %d)", cStringLiteral(expr.Value), len(expr.Value)), nil
	case *ir.BoolLiteral:
		if expr.Value {
			return "true", nil
		}
		return "false", nil
	case *ir.NilLiteral:
		return "NULL", nil
	case *ir.ArrayLiteral:
		arrayType, ok := expr.Type().(*ast.ArrayType)
		if !ok {
			return "", fmt.Errorf("array literal has non-array type %s", expr.Type())
		}
		values, err := emitValueArray(arrayType.Elem, expr.Elements, targetArena)
		if err != nil {
			return "", err
		}
		ctor, err := collectionHelper("from_values", expr.Type())
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%s(%s, %s, %d)", ctor, targetArena, values, len(expr.Elements)), nil
	case *ir.ListLiteral:
		listType, ok := expr.Type().(*ast.ListType)
		if !ok {
			return "", fmt.Errorf("list literal has non-list type %s", expr.Type())
		}
		values, err := emitValueArray(listType.Elem, expr.Elements, targetArena)
		if err != nil {
			return "", err
		}
		ctor, err := listHelper("from_values", expr.Type())
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%s(%s, %s, %d)", ctor, targetArena, values, len(expr.Elements)), nil
	case *ir.MakeExpr:
		length, err := emitExpr(expr.Len, frameArena)
		if err != nil {
			return "", err
		}
		makeFn, err := sliceMakeHelper(expr.Type())
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%s(%s, %s)", makeFn, targetArena, length), nil
	case *ir.CloneExpr:
		value, err := emitExpr(expr.Value, frameArena)
		if err != nil {
			return "", err
		}
		return emitClone(expr.Value.Type(), targetArena, value)
	case *ir.ReadLineExpr:
		return fmt.Sprintf("rt_read_line(%s)", targetArena), nil
	case *ir.ReadIntExpr:
		return fmt.Sprintf("rt_read_int(%s)", targetArena), nil
	case *ir.ReadFloatExpr:
		return fmt.Sprintf("rt_read_float(%s)", targetArena), nil
	case *ir.ReadBoolExpr:
		return fmt.Sprintf("rt_read_bool(%s)", targetArena), nil
	case *ir.ReadFileExpr:
		path, err := emitExpr(expr.Path, frameArena)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("rt_read_file(%s, %s)", targetArena, path), nil
	case *ir.CreateDirExpr:
		path, err := emitExpr(expr.Path, frameArena)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("rt_create_dir(%s, %s)", targetArena, path), nil
	case *ir.RemoveExpr:
		path, err := emitExpr(expr.Path, frameArena)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("rt_remove(%s, %s)", targetArena, path), nil
	case *ir.ReadDirExpr:
		path, err := emitExpr(expr.Path, frameArena)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("rt_read_dir(%s, %s)", targetArena, path), nil
	case *ir.EnvExpr:
		mapName, err := mapRuntimeName(&ast.MapType{Key: ast.StringType, Value: ast.StringType})
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("rt_map_%s_clone(%s, trux_env_snapshot)", mapName, targetArena), nil
	case *ir.PathQueryExpr:
		path, err := emitExpr(expr.Path, frameArena)
		if err != nil {
			return "", err
		}
		switch expr.Kind {
		case semtypes.IOCallExists:
			return fmt.Sprintf("rt_exists(%s)", path), nil
		case semtypes.IOCallIsFile:
			return fmt.Sprintf("rt_is_file(%s)", path), nil
		case semtypes.IOCallIsDir:
			return fmt.Sprintf("rt_is_dir(%s)", path), nil
		default:
			return "", fmt.Errorf("unsupported path query expression %s", expr.Kind)
		}
	case *ir.ErrorsNewExpr:
		msg, err := emitExpr(expr.Message, targetArena)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("rt_error_new(%s, %s)", targetArena, msg), nil
	case *ir.ErrorsMessageExpr:
		errVal, err := emitExpr(expr.Err, targetArena)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("rt_error_message(%s)", errVal), nil
	case *ir.ReadCSVExpr:
		path, err := emitExpr(expr.Path, frameArena)
		if err != nil {
			return "", err
		}
		columns, err := emitExpr(expr.Columns, frameArena)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("rt_read_csv(%s, %s, %s)", targetArena, path, columns), nil
	case *ir.WriteFileExpr:
		path, err := emitExpr(expr.Path, frameArena)
		if err != nil {
			return "", err
		}
		contents, err := emitExpr(expr.Contents, frameArena)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("rt_write_file(%s, %s, %s)", targetArena, path, contents), nil
	case *ir.WriteCSVExpr:
		path, err := emitExpr(expr.Path, frameArena)
		if err != nil {
			return "", err
		}
		cells, err := emitExpr(expr.Cells, frameArena)
		if err != nil {
			return "", err
		}
		columns, err := emitExpr(expr.Columns, frameArena)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("rt_write_csv(%s, %s, %s, %s)", targetArena, path, cells, columns), nil
	case *ir.WritePPMExpr:
		path, err := emitExpr(expr.Path, frameArena)
		if err != nil {
			return "", err
		}
		pixels, err := emitExpr(expr.Pixels, frameArena)
		if err != nil {
			return "", err
		}
		width, err := emitExpr(expr.Width, frameArena)
		if err != nil {
			return "", err
		}
		height, err := emitExpr(expr.Height, frameArena)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("rt_write_ppm(%s, %s, %s, %s, %s)", targetArena, path, pixels, width, height), nil
	case *ir.ImageDimensionExpr:
		path, err := emitExpr(expr.Path, frameArena)
		if err != nil {
			return "", err
		}
		switch expr.Kind {
		case semtypes.IOCallImageWidth:
			return fmt.Sprintf("rt_image_width(%s)", path), nil
		case semtypes.IOCallImageHeight:
			return fmt.Sprintf("rt_image_height(%s)", path), nil
		default:
			return "", fmt.Errorf("unsupported image dimension expression %s", expr.Kind)
		}
	case *ir.ReadPPMExpr:
		path, err := emitExpr(expr.Path, frameArena)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("rt_read_ppm(%s, %s)", targetArena, path), nil
	case *ir.TimeNowExpr:
		switch expr.Kind {
		case semtypes.IOCallTimeNowUnixMillis:
			return "rt_time_now_unix_millis()", nil
		case semtypes.IOCallTimeMonotonicNanos:
			return "rt_time_monotonic_nanos()", nil
		default:
			return "", fmt.Errorf("unsupported time expression %s", expr.Kind)
		}
	case *ir.HTTPRequestStringExpr:
		request, err := emitExpr(expr.Request, frameArena)
		if err != nil {
			return "", err
		}
		switch expr.Kind {
		case semtypes.HTTPCallMethod:
			return fmt.Sprintf("rt_http_method(%s, %s)", targetArena, request), nil
		case semtypes.HTTPCallPath:
			return fmt.Sprintf("rt_http_path(%s, %s)", targetArena, request), nil
		case semtypes.HTTPCallQuery:
			return fmt.Sprintf("rt_http_query(%s, %s)", targetArena, request), nil
		case semtypes.HTTPCallBody:
			return fmt.Sprintf("rt_http_body(%s, %s)", targetArena, request), nil
		case semtypes.HTTPCallHeader:
			name, err := emitExpr(expr.Name, frameArena)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("rt_http_header(%s, %s, %s)", targetArena, request, name), nil
		case semtypes.HTTPCallParam:
			name, err := emitExpr(expr.Name, frameArena)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("rt_http_param(%s, %s, %s)", targetArena, request, name), nil
		case semtypes.HTTPCallContext:
			name, err := emitExpr(expr.Name, frameArena)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("rt_http_context(%s, %s, %s)", targetArena, request, name), nil
		default:
			return "", fmt.Errorf("unsupported HTTP request string expression %s", expr.Kind)
		}
	case *ir.GPUAllocExpr:
		length, err := emitExpr(expr.Len, frameArena)
		if err != nil {
			return "", err
		}
		buf := expr.Type().(*ast.GPUBufferType)
		name, err := gpuElemName(buf.Elem)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("rt_gpu_alloc_%s(%s)", name, length), nil
	case *ir.GPUNameExpr:
		name, err := emitExpr(expr.Name, frameArena)
		if err != nil {
			return "", err
		}
		axis := ""
		if expr.Axis != nil {
			axis, err = emitExpr(expr.Axis, frameArena)
			if err != nil {
				return "", err
			}
		}
		return gpuNameCall(expr.Kind, name, axis)
	case *ir.GPUFromExpr:
		return "", fmt.Errorf("gpu.from must be emitted in statement order")
	case *ir.GPUCoordExpr:
		return emitGPUCoord(expr.Kind)
	case *ir.CallExpr:
		args := make([]string, 0, len(expr.Args)+1)
		callResultArena := frameArena
		if isDynamicType(expr.Type()) {
			callResultArena = targetArena
		}
		args = append(args, "trux_ctx", callResultArena)
		for _, arg := range expr.Args {
			argArena := frameArena
			if isDynamicType(expr.Type()) && ast.TypeEqual(arg.Type(), ast.StringType) {
				argArena = callResultArena
			}
			emitArg, err := emitExpr(arg, argArena)
			if err != nil {
				return "", err
			}
			args = append(args, emitArg)
		}
		return fmt.Sprintf("%s(%s)", mangleFunc(expr.Callee), strings.Join(args, ", ")), nil
	case *ir.SQLiteCallExpr:
		callResultArena := frameArena
		if isDynamicType(expr.Type()) {
			callResultArena = targetArena
		}
		args := []string{callResultArena}
		for _, arg := range expr.Args {
			argArena := frameArena
			if isDynamicType(expr.Type()) && ast.TypeEqual(arg.Type(), ast.StringType) {
				argArena = callResultArena
			}
			emitArg, err := emitExpr(arg, argArena)
			if err != nil {
				return "", err
			}
			args = append(args, emitArg)
		}
		fnName := sqliteRuntimeFnName(expr.Kind)
		return fmt.Sprintf("%s(%s)", fnName, strings.Join(args, ", ")), nil
	case *ir.JSONCallExpr:
		callResultArena := frameArena
		if isDynamicType(expr.Type()) {
			callResultArena = targetArena
		}
		args := []string{callResultArena}
		for _, arg := range expr.Args {
			argArena := frameArena
			if isDynamicType(expr.Type()) && isDynamicType(arg.Type()) {
				argArena = callResultArena
			}
			emitArg, err := emitExpr(arg, argArena)
			if err != nil {
				return "", err
			}
			args = append(args, emitArg)
		}
		fnName := jsonRuntimeFnName(expr.Kind)
		return fmt.Sprintf("%s(%s)", fnName, strings.Join(args, ", ")), nil
	case *ir.JWTCallExpr:
		callResultArena := frameArena
		if isDynamicType(expr.Type()) {
			callResultArena = targetArena
		}
		jwtArgs := []string{callResultArena}
		for _, arg := range expr.Args {
			argArena := frameArena
			if isDynamicType(expr.Type()) && isDynamicType(arg.Type()) {
				argArena = callResultArena
			}
			emitArg, err := emitExpr(arg, argArena)
			if err != nil {
				return "", err
			}
			jwtArgs = append(jwtArgs, emitArg)
		}
		return fmt.Sprintf("%s(%s)", jwtRuntimeFnName(expr.Kind), strings.Join(jwtArgs, ", ")), nil
	case *ir.StringsCallExpr:
		callResultArena := frameArena
		if expr.Kind == semtypes.StringsCallBuilder || expr.Kind == semtypes.StringsCallBuild {
			callResultArena = targetArena
		}
		strArgs := []string{callResultArena}
		for _, arg := range expr.Args {
			emitArg, err := emitExpr(arg, frameArena)
			if err != nil {
				return "", err
			}
			strArgs = append(strArgs, emitArg)
		}
		return fmt.Sprintf("%s(%s)", stringsRuntimeFnName(expr.Kind), strings.Join(strArgs, ", ")), nil
	case *ir.MathCallExpr:
		arg, err := emitExpr(expr.Arg, targetArena)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%s(%s)", mathFuncName(expr.Kind), arg), nil
	case *ir.UnaryExpr:
		operand, err := emitExpr(expr.Operand, targetArena)
		if err != nil {
			return "", err
		}
		return emitUnaryValue(expr.Operator, expr.Type(), operand), nil
	case *ir.BinaryExpr:
		left, err := emitExpr(expr.Left, targetArena)
		if err != nil {
			return "", err
		}
		right, err := emitExpr(expr.Right, targetArena)
		if err != nil {
			return "", err
		}
		return emitBinaryExprValue(expr, targetArena, left, right)
	case *ir.LenExpr:
		value, err := emitExpr(expr.Value, frameArena)
		if err != nil {
			return "", err
		}
		if ast.TypeEqual(expr.Value.Type(), ast.StringType) {
			return fmt.Sprintf("rt_checked_len_i64(%s.len)", value), nil
		}
		if _, ok := expr.Value.Type().(*ast.ListType); ok {
			return fmt.Sprintf("rt_checked_len_i64(%s->len)", value), nil
		}
		return fmt.Sprintf("rt_checked_len_i64(%s.len)", value), nil
	case *ir.IndexExpr:
		collection, err := emitExpr(expr.Collection, targetArena)
		if err != nil {
			return "", err
		}
		index, err := emitExpr(expr.Index, frameArena)
		if err != nil {
			return "", err
		}
		if ast.TypeEqual(expr.Collection.Type(), ast.StringType) {
			return fmt.Sprintf("rt_string_index(%s, %s)", collection, index), nil
		}
		getter, err := collectionHelper("get", expr.Collection.Type())
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%s(%s, %s)", getter, collection, index), nil
	case *ir.SliceExpr:
		collection, err := emitExpr(expr.Collection, targetArena)
		if err != nil {
			return "", err
		}
		hasStart, start, err := emitOptionalBound(expr.Start)
		if err != nil {
			return "", err
		}
		hasEnd, end, err := emitOptionalBound(expr.End)
		if err != nil {
			return "", err
		}
		if ast.TypeEqual(expr.Collection.Type(), ast.StringType) {
			return fmt.Sprintf("rt_string_slice(%s, %s, %s, %s, %s)", collection, hasStart, start, hasEnd, end), nil
		}
		sliceFn, err := collectionHelper("slice", expr.Collection.Type())
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%s(%s, %s, %s, %s, %s)", sliceFn, collection, hasStart, start, hasEnd, end), nil
	default:
		return "", fmt.Errorf("unsupported IR expression %T", expr)
	}
}

func emitUnaryValue(operator string, typ ast.Type, operand string) string {
	switch operator {
	case "!":
		return fmt.Sprintf("!(%s)", operand)
	case "-":
		if ast.TypeEqual(typ, ast.IntType) {
			return fmt.Sprintf("rt_sub_i64(0, %s)", operand)
		}
		return fmt.Sprintf("-(%s)", operand)
	default:
		return fmt.Sprintf("(%s%s)", operator, operand)
	}
}

func emitBinaryExprValue(expr *ir.BinaryExpr, targetArena string, left string, right string) (string, error) {
	if expr.Operator == "in" {
		return fmt.Sprintf("rt_string_contains(%s, %s)", left, right), nil
	}
	if expr.Operator == "+" && ast.TypeEqual(expr.Left.Type(), ast.StringType) {
		return fmt.Sprintf("rt_string_concat(%s, %s, %s)", targetArena, left, right), nil
	}
	if ast.TypeEqual(expr.Left.Type(), ast.StringType) && (expr.Operator == "==" || expr.Operator == "!=") {
		equal := fmt.Sprintf("rt_string_equal(%s, %s)", left, right)
		if expr.Operator == "!=" {
			return fmt.Sprintf("!%s", equal), nil
		}
		return equal, nil
	}
	if ast.TypeEqual(expr.Type(), ast.IntType) {
		if helper, ok := checkedArithmeticHelper(expr.Operator); ok {
			return fmt.Sprintf("%s(%s, %s)", helper, left, right), nil
		}
	}
	return fmt.Sprintf("(%s %s %s)", left, expr.Operator, right), nil
}

func emitType(typ ast.Type) (string, error) {
	switch typ := typ.(type) {
	case ast.ScalarType:
		switch {
		case ast.TypeEqual(typ, ast.IntType):
			return "int64_t", nil
		case ast.TypeEqual(typ, ast.FloatType):
			return "double", nil
		case ast.TypeEqual(typ, ast.StringType):
			return "rt_string", nil
		case ast.TypeEqual(typ, ast.BoolType):
			return "bool", nil
		case ast.TypeEqual(typ, ast.ErrorType):
			return "rt_error", nil
		default:
			return "", fmt.Errorf("unsupported type %s", typ)
		}
	case *ast.TupleType:
		return tupleTypeName(typ)
	case *ast.StructType:
		if typ.TargetName() == "trux_sqlite_db" {
			return "trux_sqlite_db", nil
		}
		if typ.TargetName() == "trux_sqlite_stmt" {
			return "trux_sqlite_stmt", nil
		}
		if typ.TargetName() == "trux_string_builder" {
			return "trux_string_builder", nil
		}
		if isOpaqueRuntimeStruct(typ.TargetName()) {
			return typ.TargetName(), nil
		}
		return mangleStruct(typ.TargetName()), nil
	case *ast.PointerType:
		elem, err := emitType(typ.Elem)
		if err != nil {
			return "", err
		}
		return elem + "*", nil
	case *ast.MapType:
		name, err := mapRuntimeName(typ)
		if err != nil {
			return "", err
		}
		return "rt_map_" + name + "*", nil
	case *ast.ArrayType:
		name, err := elemRuntimeName(typ.Elem)
		if err != nil {
			return "", err
		}
		return "rt_array_" + name, nil
	case *ast.SliceType:
		name, err := elemRuntimeName(typ.Elem)
		if err != nil {
			return "", err
		}
		return "rt_slice_" + name, nil
	case *ast.ListType:
		name, err := elemRuntimeName(typ.Elem)
		if err != nil {
			return "", err
		}
		return "rt_list_" + name + "*", nil
	case *ast.GPUBufferType:
		name, err := gpuElemName(typ.Elem)
		if err != nil {
			return "", err
		}
		return "rt_gpu_buffer_" + name, nil
	default:
		return "", fmt.Errorf("unsupported type %s", typ)
	}
}

func emitKernelType(typ ast.Type) (string, error) {
	switch typ := typ.(type) {
	case ast.ScalarType:
		return emitType(typ)
	case *ast.GPUBufferType:
		elem, err := emitType(typ.Elem)
		if err != nil {
			return "", err
		}
		return "rt_gpu_view<" + elem + ">", nil
	default:
		return "", fmt.Errorf("unsupported kernel type %s", typ)
	}
}

func emitValueArray(elemType ast.Type, elements []ir.Expr, targetArena string) (string, error) {
	if len(elements) == 0 {
		return "NULL", nil
	}
	cType, err := emitType(elemType)
	if err != nil {
		return "", err
	}
	values := make([]string, 0, len(elements))
	for _, elem := range elements {
		value, err := emitExpr(elem, targetArena)
		if err != nil {
			return "", err
		}
		values = append(values, value)
	}
	return fmt.Sprintf("RT_ARRAY(%s, %d, %s)", cType, len(values), strings.Join(values, ", ")), nil
}

func emitClone(typ ast.Type, targetArena string, value string) (string, error) {
	cloneFn, err := cloneHelper(typ)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s(%s, %s)", cloneFn, targetArena, value), nil
}

func emitOptionalBound(expr ir.Expr) (string, string, error) {
	if expr == nil {
		return "false", "0", nil
	}
	value, err := emitExpr(expr, frameArena)
	if err != nil {
		return "", "", err
	}
	return "true", value, nil
}

type loopStack struct {
	labels []string
	next   int
}

func (s *loopStack) push() string {
	label := fmt.Sprintf("trux_continue_%d", s.next)
	s.next++
	s.labels = append(s.labels, label)
	return label
}

func (s *loopStack) pop() {
	s.labels = s.labels[:len(s.labels)-1]
}

func emitKernelStmts(out *bytes.Buffer, stmts []ir.Stmt, level int, opts Options, loops *loopStack) error {
	for _, stmt := range stmts {
		if err := emitKernelStmt(out, stmt, level, opts, loops); err != nil {
			return err
		}
	}
	return nil
}

func emitKernelStmt(out *bytes.Buffer, stmt ir.Stmt, level int, opts Options, loops *loopStack) error {
	indent := strings.Repeat("    ", level)
	emitLine(out, indent, stmtPos(stmt), opts.SourceRoot)
	switch stmt := stmt.(type) {
	case *ir.LetStmt:
		typ, err := emitKernelType(stmt.Type)
		if err != nil {
			return err
		}
		value, err := emitKernelExpr(stmt.Value)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "%s%s %s = %s;\n", indent, typ, mangleIdent(stmt.Name), value)
	case *ir.AssignStmt:
		value, err := emitKernelExpr(stmt.Value)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "%s%s = %s;\n", indent, mangleIdent(stmt.Name), value)
	case *ir.IndexAssignStmt:
		target, err := emitKernelIndex(stmt.Target, true)
		if err != nil {
			return err
		}
		value, err := emitKernelExpr(stmt.Value)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "%s%s = %s;\n", indent, target, value)
	case *ir.IfStmt:
		condition, err := emitKernelExpr(stmt.Condition)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "%sif (%s) {\n", indent, trimParens(condition))
		if err := emitKernelStmts(out, stmt.Then, level+1, opts, loops); err != nil {
			return err
		}
		if len(stmt.Else) == 0 {
			fmt.Fprintf(out, "%s}\n", indent)
			break
		}
		fmt.Fprintf(out, "%s} else {\n", indent)
		if err := emitKernelStmts(out, stmt.Else, level+1, opts, loops); err != nil {
			return err
		}
		fmt.Fprintf(out, "%s}\n", indent)
	case *ir.ForStmt:
		fmt.Fprintf(out, "%s{\n", indent)
		if stmt.Init != nil {
			if err := emitKernelStmt(out, stmt.Init, level+1, opts, loops); err != nil {
				return err
			}
		}
		if stmt.Condition == nil {
			fmt.Fprintf(out, "%s    for (;;) {\n", indent)
		} else {
			condition, err := emitKernelExpr(stmt.Condition)
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "%s    for (; %s;) {\n", indent, trimParens(condition))
		}
		label := loops.push()
		if err := emitKernelStmts(out, stmt.Body, level+2, opts, loops); err != nil {
			return err
		}
		if loopHasContinue(stmt.Body) {
			fmt.Fprintf(out, "%s%s:\n", indent+"        ", label)
			if stmt.Post == nil {
				fmt.Fprintf(out, "%s(void)0;\n", indent+"        ")
			}
		}
		if stmt.Post != nil {
			if err := emitKernelStmt(out, stmt.Post, level+2, opts, loops); err != nil {
				return err
			}
		}
		loops.pop()
		fmt.Fprintf(out, "%s    }\n", indent)
		fmt.Fprintf(out, "%s}\n", indent)
	case *ir.BreakStmt:
		fmt.Fprintf(out, "%sbreak;\n", indent)
	case *ir.ContinueStmt:
		fmt.Fprintf(out, "%sgoto %s;\n", indent, loops.labels[len(loops.labels)-1])
	default:
		return fmt.Errorf("unsupported kernel statement %T", stmt)
	}
	return nil
}

func mathFuncName(kind semtypes.MathCallKind) string {
	switch kind {
	case semtypes.MathCallExp:
		return "exp"
	case semtypes.MathCallSqrt:
		return "sqrt"
	default:
		return ""
	}
}

func emitKernelExpr(expr ir.Expr) (string, error) {
	switch expr := expr.(type) {
	case *ir.IdentExpr:
		return mangleIdent(expr.Name), nil
	case *ir.IntLiteral:
		return intLiteral(expr.Value), nil
	case *ir.FloatLiteral:
		return expr.Value, nil
	case *ir.BoolLiteral:
		if expr.Value {
			return "true", nil
		}
		return "false", nil
	case *ir.UnaryExpr:
		operand, err := emitKernelExpr(expr.Operand)
		if err != nil {
			return "", err
		}
		return emitUnaryValue(expr.Operator, expr.Type(), operand), nil
	case *ir.BinaryExpr:
		left, err := emitKernelExpr(expr.Left)
		if err != nil {
			return "", err
		}
		right, err := emitKernelExpr(expr.Right)
		if err != nil {
			return "", err
		}
		if ast.TypeEqual(expr.Type(), ast.IntType) {
			if helper, ok := checkedArithmeticHelper(expr.Operator); ok {
				return fmt.Sprintf("%s(%s, %s)", helper, left, right), nil
			}
		}
		return fmt.Sprintf("(%s %s %s)", left, expr.Operator, right), nil
	case *ir.IndexExpr:
		return emitKernelIndex(expr, false)
	case *ir.GPUCoordExpr:
		return emitGPUCoord(expr.Kind)
	case *ir.GPUExpExpr:
		arg, err := emitKernelExpr(expr.Arg)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("exp(%s)", arg), nil
	case *ir.GPUSqrtExpr:
		arg, err := emitKernelExpr(expr.Arg)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("sqrt(%s)", arg), nil
	default:
		return "", fmt.Errorf("unsupported kernel expression %T", expr)
	}
}

func emitKernelIndex(expr *ir.IndexExpr, write bool) (string, error) {
	collection, err := emitKernelExpr(expr.Collection)
	if err != nil {
		return "", err
	}
	index, err := emitKernelExpr(expr.Index)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("rt_gpu_at<trux_track>(%s, %s, __FILE__, %d, %t)", collection, index, expr.Pos.Line, write), nil
}

func gpuNameCall(kind semtypes.GPUCallKind, name string, axis string) (string, error) {
	switch kind {
	case semtypes.GPUCallFloats:
		return fmt.Sprintf("rt_gpu_floats(%s)", name), nil
	case semtypes.GPUCallInts:
		return fmt.Sprintf("rt_gpu_ints(%s)", name), nil
	case semtypes.GPUCallBorrowFloat:
		return fmt.Sprintf("rt_gpu_borrow_float(%s)", name), nil
	case semtypes.GPUCallBorrowInt:
		return fmt.Sprintf("rt_gpu_borrow_int(%s)", name), nil
	case semtypes.GPUCallHostFloats:
		return fmt.Sprintf("rt_gpu_host_floats(%s)", name), nil
	case semtypes.GPUCallHostInts:
		return fmt.Sprintf("rt_gpu_host_ints(%s)", name), nil
	case semtypes.GPUCallScalar:
		return fmt.Sprintf("rt_gpu_scalar(%s)", name), nil
	case semtypes.GPUCallReady:
		return fmt.Sprintf("rt_gpu_ready(%s)", name), nil
	case semtypes.GPUCallDim:
		return fmt.Sprintf("rt_gpu_dim(%s, %s)", name, axis), nil
	default:
		return "", fmt.Errorf("unsupported GPU name expression %s", kind)
	}
}

func (e *funcEmitter) emitGPUName(expr *ir.GPUNameExpr) (emittedExpr, error) {
	name, err := e.emitOrderedOperand(expr.Name, e.scratch)
	if err != nil {
		return emittedExpr{}, err
	}
	axis := emittedExpr{}
	if expr.Axis != nil {
		axis, err = e.emitOrderedOperand(expr.Axis, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
	}
	call, err := gpuNameCall(expr.Kind, name.value, axis.value)
	if err != nil {
		return emittedExpr{}, err
	}
	return emittedExpr{prelude: joinPreludes(name, axis), value: call}, nil
}

func emitGPUCoord(kind semtypes.GPUCallKind) (string, error) {
	switch kind {
	case semtypes.GPUCallGlobalX:
		return gpuGlobalX, nil
	case semtypes.GPUCallGlobalY:
		return gpuGlobalY, nil
	case semtypes.GPUCallGlobalZ:
		return gpuGlobalZ, nil
	case semtypes.GPUCallThreadX:
		return "((int64_t)threadIdx.x)", nil
	case semtypes.GPUCallThreadY:
		return "((int64_t)threadIdx.y)", nil
	case semtypes.GPUCallThreadZ:
		return "((int64_t)threadIdx.z)", nil
	case semtypes.GPUCallBlockX:
		return "((int64_t)blockIdx.x)", nil
	case semtypes.GPUCallBlockY:
		return "((int64_t)blockIdx.y)", nil
	case semtypes.GPUCallBlockZ:
		return "((int64_t)blockIdx.z)", nil
	case semtypes.GPUCallBlockDimX:
		return "((int64_t)blockDim.x)", nil
	case semtypes.GPUCallBlockDimY:
		return "((int64_t)blockDim.y)", nil
	case semtypes.GPUCallBlockDimZ:
		return "((int64_t)blockDim.z)", nil
	default:
		return "", fmt.Errorf("unsupported GPU coordinate %s", kind)
	}
}

func trimParens(value string) string {
	if strings.HasPrefix(value, "(") && strings.HasSuffix(value, ")") {
		return value[1 : len(value)-1]
	}
	return value
}

func isCollectionType(typ ast.Type) bool {
	_, ok := ast.ElementType(typ)
	return ok
}

func isDynamicType(typ ast.Type) bool {
	if tuple, ok := typ.(*ast.TupleType); ok {
		for _, elem := range tuple.Types {
			if isDynamicType(elem) {
				return true
			}
		}
		return false
	}
	switch typ.(type) {
	case *ast.StructType, *ast.PointerType, *ast.MapType:
		return true
	}
	return ast.TypeEqual(typ, ast.StringType) || ast.TypeEqual(typ, ast.ErrorType) || isCollectionType(typ)
}

func collectionHelper(op string, typ ast.Type) (string, error) {
	switch typ := typ.(type) {
	case *ast.ArrayType:
		name, err := elemRuntimeName(typ.Elem)
		if err != nil {
			return "", err
		}
		return "rt_array_" + name + "_" + op, nil
	case *ast.SliceType:
		name, err := elemRuntimeName(typ.Elem)
		if err != nil {
			return "", err
		}
		return "rt_slice_" + name + "_" + op, nil
	case *ast.ListType:
		return listHelper(op, typ)
	case *ast.MapType:
		name, err := mapRuntimeName(typ)
		if err != nil {
			return "", err
		}
		return "rt_map_" + name + "_" + op, nil
	default:
		return "", fmt.Errorf("unsupported collection type %s", typ)
	}
}

func listHelper(op string, typ ast.Type) (string, error) {
	listType, ok := typ.(*ast.ListType)
	if !ok {
		return "", fmt.Errorf("unsupported list type %s", typ)
	}
	name, err := elemRuntimeName(listType.Elem)
	if err != nil {
		return "", err
	}
	return "rt_list_" + name + "_" + op, nil
}

func sliceMakeHelper(typ ast.Type) (string, error) {
	sliceType, ok := typ.(*ast.SliceType)
	if !ok {
		return "", fmt.Errorf("make expects slice type, got %s", typ)
	}
	name, err := elemRuntimeName(sliceType.Elem)
	if err != nil {
		return "", err
	}
	return "rt_make_slice_" + name, nil
}

func cloneHelper(typ ast.Type) (string, error) {
	if ast.TypeEqual(typ, ast.StringType) {
		return "rt_string_clone", nil
	}
	if ast.TypeEqual(typ, ast.ErrorType) {
		return "rt_error_clone", nil
	}
	if isCollectionType(typ) {
		return collectionHelper("clone", typ)
	}
	switch t := typ.(type) {
	case *ast.StructType:
		return mangleStruct(t.TargetName()) + "_clone", nil
	case *ast.PointerType:
		name, err := elemRuntimeName(t)
		if err != nil {
			return "", err
		}
		return "rt_" + name + "_clone", nil
	case *ast.MapType:
		name, err := mapRuntimeName(t)
		if err != nil {
			return "", err
		}
		return "rt_map_" + name + "_clone", nil
	}
	return "", fmt.Errorf("clone does not support %s", typ)
}

func mapRuntimeName(typ *ast.MapType) (string, error) {
	k, err := elemRuntimeName(typ.Key)
	if err != nil {
		return "", err
	}
	v, err := elemRuntimeName(typ.Value)
	if err != nil {
		return "", err
	}
	return k + "_" + v, nil
}

func elemRuntimeName(typ ast.Type) (string, error) {
	switch typ := typ.(type) {
	case ast.ScalarType:
		switch {
		case ast.TypeEqual(typ, ast.IntType):
			return "int", nil
		case ast.TypeEqual(typ, ast.FloatType):
			return "float", nil
		case ast.TypeEqual(typ, ast.BoolType):
			return "bool", nil
		case ast.TypeEqual(typ, ast.StringType):
			return "string", nil
		case ast.TypeEqual(typ, ast.ErrorType):
			return "error", nil
		default:
			return "", fmt.Errorf("unsupported element type %s", typ)
		}
	case *ast.StructType:
		name := typ.TargetName()
		return fmt.Sprintf("struct_%d_%s", len(name), name), nil
	case *ast.PointerType:
		name, err := elemRuntimeName(typ.Elem)
		if err != nil {
			return "", err
		}
		return "ptr_" + name, nil
	case *ast.MapType:
		name, err := mapRuntimeName(typ)
		if err != nil {
			return "", err
		}
		return "map_" + name, nil
	case *ast.ArrayType:
		name, err := elemRuntimeName(typ.Elem)
		if err != nil {
			return "", err
		}
		return "array_" + name, nil
	case *ast.SliceType:
		name, err := elemRuntimeName(typ.Elem)
		if err != nil {
			return "", err
		}
		return "slice_" + name, nil
	case *ast.ListType:
		name, err := elemRuntimeName(typ.Elem)
		if err != nil {
			return "", err
		}
		return "list_" + name, nil
	case *ast.GPUBufferType:
		name, err := gpuElemName(typ.Elem)
		if err != nil {
			return "", err
		}
		return "gpu_buffer_" + name, nil
	default:
		return "", fmt.Errorf("unsupported element type %s", typ)
	}
}

func isBuiltinCollectionElem(typ ast.Type) bool {
	return ast.TypeEqual(typ, ast.IntType) ||
		ast.TypeEqual(typ, ast.FloatType) ||
		ast.TypeEqual(typ, ast.BoolType) ||
		ast.TypeEqual(typ, ast.StringType)
}

type mapFamily struct {
	typ      *ast.MapType
	name     string
	keyName  string
	keyCType string
	valName  string
	valCType string
	eqFn     string
	hashFn   string
	zeroVal  string
}

func mapKeyHelpers(keyType ast.Type) (string, string, error) {
	switch {
	case ast.TypeEqual(keyType, ast.IntType):
		return "rt_eq_int", "rt_hash_int", nil
	case ast.TypeEqual(keyType, ast.BoolType):
		return "rt_eq_bool", "rt_hash_bool", nil
	case ast.TypeEqual(keyType, ast.StringType):
		return "rt_eq_string", "rt_hash_string", nil
	case isPointerType(keyType):
		return "rt_eq_ptr", "rt_hash_ptr", nil
	default:
		return "", "", fmt.Errorf("unsupported map key type %s", keyType)
	}
}

func isPointerType(typ ast.Type) bool {
	_, ok := typ.(*ast.PointerType)
	return ok
}

func emitStaticZeroValue(program *ir.Program, typ ast.Type) (string, error) {
	switch t := typ.(type) {
	case ast.ScalarType:
		switch {
		case ast.TypeEqual(t, ast.IntType):
			return "0", nil
		case ast.TypeEqual(t, ast.FloatType):
			return "0.0", nil
		case ast.TypeEqual(t, ast.BoolType):
			return "false", nil
		case ast.TypeEqual(t, ast.StringType):
			return "RT_LIT(rt_string, NULL, 0)", nil
		case ast.TypeEqual(t, ast.ErrorType):
			return "NULL", nil
		default:
			return "", fmt.Errorf("unsupported zero value type %s", typ)
		}
	case *ast.PointerType, *ast.ListType, *ast.MapType:
		return "NULL", nil
	case *ast.ArrayType, *ast.SliceType:
		cType, err := emitType(t)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("RT_LIT(%s, NULL, 0)", cType), nil
	case *ast.StructType:
		cType, err := emitType(t)
		if err != nil {
			return "", err
		}
		if program == nil {
			return fmt.Sprintf("RT_LIT(%s, 0)", cType), nil
		}
		sig, ok := program.Structs[t.TargetName()]
		if !ok || len(sig.Fields) == 0 {
			return fmt.Sprintf("RT_LIT(%s, 0)", cType), nil
		}
		vals := make([]string, 0, len(sig.Fields))
		for _, f := range sig.Fields {
			v, err := emitStaticZeroValue(program, f.Type)
			if err != nil {
				return "", err
			}
			vals = append(vals, v)
		}
		return fmt.Sprintf("RT_LIT(%s, %s)", cType, strings.Join(vals, ", ")), nil
	default:
		return "", fmt.Errorf("unsupported zero value type %s", typ)
	}
}

func emitCloneValueExpr(typ ast.Type, arenaExpr string, valueExpr string) (string, error) {
	switch t := typ.(type) {
	case ast.ScalarType:
		if ast.TypeEqual(typ, ast.IntType) || ast.TypeEqual(typ, ast.FloatType) || ast.TypeEqual(typ, ast.BoolType) {
			return valueExpr, nil
		}
	case *ast.GPUBufferType:
		return valueExpr, nil
	case *ast.PointerType:
		if isOpaqueRuntimePointer(t) {
			return valueExpr, nil
		}
	case *ast.StructType:
		if isOpaqueRuntimeStructName(t.TargetName()) {
			return valueExpr, nil
		}
	}
	fn, err := cloneHelper(typ)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s(%s, %s)", fn, arenaExpr, valueExpr), nil
}

func emitProgramTypes(out *bytes.Buffer, program *ir.Program) error {
	seenStructs := map[string]bool{}
	var structOrder []semtypes.StructSig
	seenPtrs := map[string]bool{}
	var pointers []*ast.PointerType
	seenCols := map[string]bool{}
	var collections []collectionFamily
	colByName := map[string]collectionFamily{}
	seenMaps := map[string]bool{}
	var maps []mapFamily
	mapByName := map[string]mapFamily{}

	var visitType func(typ ast.Type) error
	ensureCollectionElem := func(elem ast.Type) error {
		if err := visitType(elem); err != nil {
			return err
		}
		if isBuiltinCollectionElem(elem) {
			return nil
		}
		name, err := elemRuntimeName(elem)
		if err != nil {
			return err
		}
		if seenCols[name] {
			return nil
		}
		cType, err := emitType(elem)
		if err != nil {
			return err
		}
		cloneFn, err := cloneHelper(elem)
		if err != nil {
			return err
		}
		seenCols[name] = true
		fam := collectionFamily{name: name, cType: cType, cloneFn: cloneFn}
		collections = append(collections, fam)
		colByName[name] = fam
		return nil
	}

	visitStruct := func(name string) error {
		if name == "trux_sqlite_db" || name == "trux_sqlite_stmt" || name == "trux_string_builder" || isOpaqueRuntimeStruct(name) {
			return nil
		}
		if seenStructs[name] {
			return nil
		}
		sig, ok := program.Structs[name]
		if !ok {
			return nil
		}
		seenStructs[name] = true
		for _, f := range sig.Fields {
			if err := visitType(f.Type); err != nil {
				return err
			}
		}
		structOrder = append(structOrder, sig)
		return nil
	}

	visitType = func(typ ast.Type) error {
		if typ == nil {
			return nil
		}
		switch t := typ.(type) {
		case *ast.StructType:
			return visitStruct(t.TargetName())
		case *ast.PointerType:
			if err := visitType(t.Elem); err != nil {
				return err
			}
			name, err := elemRuntimeName(t)
			if err != nil {
				return err
			}
			if !seenPtrs[name] {
				seenPtrs[name] = true
				pointers = append(pointers, t)
			}
			return nil
		case *ast.ArrayType:
			return ensureCollectionElem(t.Elem)
		case *ast.SliceType:
			return ensureCollectionElem(t.Elem)
		case *ast.ListType:
			return ensureCollectionElem(t.Elem)
		case *ast.MapType:
			if err := ensureCollectionElem(t.Key); err != nil {
				return err
			}
			if err := ensureCollectionElem(t.Value); err != nil {
				return err
			}
			mName, err := mapRuntimeName(t)
			if err != nil {
				return err
			}
			if seenMaps[mName] {
				return nil
			}
			kName, err := elemRuntimeName(t.Key)
			if err != nil {
				return err
			}
			kCType, err := emitType(t.Key)
			if err != nil {
				return err
			}
			vName, err := elemRuntimeName(t.Value)
			if err != nil {
				return err
			}
			vCType, err := emitType(t.Value)
			if err != nil {
				return err
			}
			eqFn, hashFn, err := mapKeyHelpers(t.Key)
			if err != nil {
				return err
			}
			zeroVal, err := emitStaticZeroValue(program, t.Value)
			if err != nil {
				return err
			}
			seenMaps[mName] = true
			mf := mapFamily{
				typ:      t,
				name:     mName,
				keyName:  kName,
				keyCType: kCType,
				valName:  vName,
				valCType: vCType,
				eqFn:     eqFn,
				hashFn:   hashFn,
				zeroVal:  zeroVal,
			}
			maps = append(maps, mf)
			mapByName[mName] = mf
			return nil
		case *ast.TupleType:
			for _, elem := range t.Types {
				if err := visitType(elem); err != nil {
					return err
				}
			}
			return nil
		default:
			return nil
		}
	}

	var structNames []string
	for name := range program.Structs {
		structNames = append(structNames, name)
	}
	sort.Strings(structNames)
	for _, name := range structNames {
		if err := visitStruct(name); err != nil {
			return err
		}
	}
	for _, typ := range program.UsedTypes {
		if err := visitType(typ); err != nil {
			return err
		}
	}
	for _, fn := range program.Functions {
		if err := visitType(fn.ReturnType); err != nil {
			return err
		}
		for _, p := range fn.Params {
			if err := visitType(p.Type); err != nil {
				return err
			}
		}
	}

	if len(structOrder) == 0 && len(pointers) == 0 && len(collections) == 0 && len(maps) == 0 {
		return nil
	}

	// Pass 1: Forward declarations for structs, custom lists, and maps.
	for _, sig := range structOrder {
		cType := mangleStruct(sig.Name)
		fmt.Fprintf(out, "typedef struct %s %s;\n", cType, cType)
	}
	for _, col := range collections {
		fmt.Fprintf(out, "typedef struct rt_list_%s rt_list_%s;\n", col.name, col.name)
	}
	for _, m := range maps {
		fmt.Fprintf(out, "typedef struct rt_map_%s rt_map_%s;\n", m.name, m.name)
	}

	// Pass 2: Clone function prototypes and RT_CLONE_VALUE_* macros.
	for _, sig := range structOrder {
		cType := mangleStruct(sig.Name)
		rtName := fmt.Sprintf("struct_%d_%s", len(sig.Name), sig.Name)
		fmt.Fprintf(out, "static RT_UNUSED %s %s_clone(rt_arena* arena, %s value);\n", cType, cType, cType)
		fmt.Fprintf(out, "#define RT_CLONE_VALUE_%s(ARENA, VALUE) %s_clone((ARENA), (VALUE))\n", rtName, cType)
	}
	for _, p := range pointers {
		cType, err := emitType(p)
		if err != nil {
			return err
		}
		rtName, err := elemRuntimeName(p)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "static RT_UNUSED %s rt_%s_clone(rt_arena* arena, %s value);\n", cType, rtName, cType)
		fmt.Fprintf(out, "#define RT_CLONE_VALUE_%s(ARENA, VALUE) rt_%s_clone((ARENA), (VALUE))\n", rtName, rtName)
	}
	for _, m := range maps {
		cType := "rt_map_" + m.name + "*"
		fmt.Fprintf(out, "static RT_UNUSED %s rt_map_%s_clone(rt_arena* arena, %s value);\n", cType, m.name, cType)
		fmt.Fprintf(out, "#define RT_CLONE_VALUE_map_%s(ARENA, VALUE) rt_map_%s_clone((ARENA), (VALUE))\n", m.name, m.name)
	}
	for _, col := range collections {
		if strings.HasPrefix(col.name, "struct_") || strings.HasPrefix(col.name, "ptr_") || strings.HasPrefix(col.name, "map_") || col.name == "error" {
			continue
		}
		fmt.Fprintf(out, "#define RT_CLONE_VALUE_%s(ARENA, VALUE) %s((ARENA), (VALUE))\n", col.name, col.cloneFn)
	}

	// Pass 3: Struct definitions, RT_DEFINE_COLLECTIONS, and RT_DEFINE_MAP in topological order.
	emittedStructs := map[string]bool{}
	emittedCols := map[string]bool{}
	emittedMaps := map[string]bool{}

	var emitStructDef func(name string) error
	var emitColDef func(name string) error
	var emitMapDef func(name string) error
	var ensureValueTypeComplete func(typ ast.Type) error

	ensureValueTypeComplete = func(typ ast.Type) error {
		switch t := typ.(type) {
		case *ast.StructType:
			return emitStructDef(t.TargetName())
		case *ast.ArrayType:
			elemName, err := elemRuntimeName(t.Elem)
			if err != nil {
				return err
			}
			return emitColDef(elemName)
		case *ast.SliceType:
			elemName, err := elemRuntimeName(t.Elem)
			if err != nil {
				return err
			}
			return emitColDef(elemName)
		case *ast.ListType:
			elemName, err := elemRuntimeName(t.Elem)
			if err != nil {
				return err
			}
			return emitColDef(elemName)
		case *ast.MapType:
			mName, err := mapRuntimeName(t)
			if err != nil {
				return err
			}
			return emitMapDef(mName)
		default:
			return nil
		}
	}

	emitStructDef = func(name string) error {
		if emittedStructs[name] {
			return nil
		}
		sig, ok := program.Structs[name]
		if !ok {
			return nil
		}
		emittedStructs[name] = true
		for _, f := range sig.Fields {
			switch ft := f.Type.(type) {
			case *ast.StructType:
				if err := emitStructDef(ft.TargetName()); err != nil {
					return err
				}
			case *ast.ArrayType:
				elemName, err := elemRuntimeName(ft.Elem)
				if err != nil {
					return err
				}
				if err := emitColDef(elemName); err != nil {
					return err
				}
			case *ast.SliceType:
				elemName, err := elemRuntimeName(ft.Elem)
				if err != nil {
					return err
				}
				if err := emitColDef(elemName); err != nil {
					return err
				}
			}
		}
		cType := mangleStruct(sig.Name)
		fmt.Fprintf(out, "struct %s {\n", cType)
		if len(sig.Fields) == 0 {
			fmt.Fprintln(out, "    uint8_t _empty;")
		} else {
			for _, f := range sig.Fields {
				fCType, err := emitType(f.Type)
				if err != nil {
					return err
				}
				fmt.Fprintf(out, "    %s %s;\n", fCType, mangleIdent(f.Name))
			}
		}
		fmt.Fprintln(out, "};")
		return nil
	}

	emitColDef = func(name string) error {
		if emittedCols[name] {
			return nil
		}
		col, ok := colByName[name]
		if !ok {
			return nil
		}
		emittedCols[name] = true
		for _, sig := range structOrder {
			rtName := fmt.Sprintf("struct_%d_%s", len(sig.Name), sig.Name)
			if rtName == name {
				if err := emitStructDef(sig.Name); err != nil {
					return err
				}
			}
		}
		fmt.Fprintf(out, "RT_DEFINE_COLLECTIONS(%s, %s)\n", col.name, col.cType)
		return nil
	}

	emitMapDef = func(name string) error {
		if emittedMaps[name] {
			return nil
		}
		m, ok := mapByName[name]
		if !ok {
			return nil
		}
		emittedMaps[name] = true
		if err := ensureValueTypeComplete(m.typ.Key); err != nil {
			return err
		}
		if err := ensureValueTypeComplete(m.typ.Value); err != nil {
			return err
		}
		fmt.Fprintf(out, "RT_DEFINE_MAP(%s, %s, %s, %s, %s, %s, %s, %s)\n",
			m.name, m.keyName, m.keyCType, m.valName, m.valCType, m.eqFn, m.hashFn, m.zeroVal)
		return nil
	}

	for _, sig := range structOrder {
		if err := emitStructDef(sig.Name); err != nil {
			return err
		}
	}
	for _, col := range collections {
		if err := emitColDef(col.name); err != nil {
			return err
		}
	}
	for _, m := range maps {
		if err := emitMapDef(m.name); err != nil {
			return err
		}
	}

	// Pass 4: RT_DEFINE_MAP_LISTS for all maps.
	for _, m := range maps {
		fmt.Fprintf(out, "RT_DEFINE_MAP_LISTS(%s, %s, %s, %s, %s)\n",
			m.name, m.keyName, m.keyCType, m.valName, m.valCType)
	}

	// Pass 5: Clone function bodies for structs and pointers.
	for _, sig := range structOrder {
		cType := mangleStruct(sig.Name)
		fmt.Fprintf(out, "static RT_UNUSED %s %s_clone(rt_arena* arena, %s value) {\n", cType, cType, cType)
		fmt.Fprintln(out, "    (void)arena;")
		fmt.Fprintln(out, "    (void)value;")
		if len(sig.Fields) == 0 {
			fmt.Fprintf(out, "    return RT_LIT(%s, 0);\n", cType)
		} else {
			fmt.Fprintln(out, "    rt_clone_guard _cg;")
			fmt.Fprintln(out, "    rt_clone_enter(&_cg);")
			clonedFields := make([]string, 0, len(sig.Fields))
			for _, f := range sig.Fields {
				cf, err := emitCloneValueExpr(f.Type, "arena", "value."+mangleIdent(f.Name))
				if err != nil {
					return err
				}
				clonedFields = append(clonedFields, cf)
			}
			fmt.Fprintf(out, "    %s _cloned = RT_LIT(%s, %s);\n", cType, cType, strings.Join(clonedFields, ", "))
			fmt.Fprintln(out, "    rt_clone_leave(&_cg);")
			fmt.Fprintln(out, "    return _cloned;")
		}
		fmt.Fprintln(out, "}")
	}
	for _, p := range pointers {
		cType, err := emitType(p)
		if err != nil {
			return err
		}
		elemCType, err := emitType(p.Elem)
		if err != nil {
			return err
		}
		rtName, err := elemRuntimeName(p)
		if err != nil {
			return err
		}
		if isStringBuilderPointer(p) {
			fmt.Fprintf(out, "static RT_UNUSED %s rt_%s_clone(rt_arena* arena, %s value) {\n", cType, rtName, cType)
			fmt.Fprintln(out, "    return rt_string_builder_clone(arena, value);")
			fmt.Fprintln(out, "}")
			continue
		}
		if isOpaqueRuntimePointer(p) {
			fmt.Fprintf(out, "static RT_UNUSED %s rt_%s_clone(rt_arena* arena, %s value) {\n", cType, rtName, cType)
			fmt.Fprintln(out, "    (void)arena;")
			fmt.Fprintln(out, "    return value;")
			fmt.Fprintln(out, "}")
			continue
		}
		clonedElem, err := emitCloneValueExpr(p.Elem, "arena", "*value")
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "static RT_UNUSED %s rt_%s_clone(rt_arena* arena, %s value) {\n", cType, rtName, cType)
		fmt.Fprintln(out, "    if (value == NULL) {")
		fmt.Fprintln(out, "        return NULL;")
		fmt.Fprintln(out, "    }")
		fmt.Fprintln(out, "    static const uint8_t trux_clone_tag = 0;")
		fmt.Fprintln(out, "    rt_clone_guard _cg;")
		fmt.Fprintln(out, "    rt_clone_enter(&_cg);")
		fmt.Fprintf(out, "    %s existing = (%s)rt_clone_lookup(value, &trux_clone_tag);\n", cType, cType)
		fmt.Fprintln(out, "    if (existing != NULL) {")
		fmt.Fprintln(out, "        rt_clone_leave(&_cg);")
		fmt.Fprintln(out, "        return existing;")
		fmt.Fprintln(out, "    }")
		fmt.Fprintf(out, "    %s copy = (%s)rt_arena_alloc(arena, sizeof(%s));\n", cType, cType, elemCType)
		fmt.Fprintln(out, "    rt_clone_insert(value, &trux_clone_tag, copy);")
		fmt.Fprintf(out, "    *copy = %s;\n", clonedElem)
		fmt.Fprintln(out, "    rt_clone_leave(&_cg);")
		fmt.Fprintln(out, "    return copy;")
		fmt.Fprintln(out, "}")
	}
	fmt.Fprintln(out)
	return nil
}

func mangleStruct(name string) string {
	return fmt.Sprintf("trux_s_%d_%s", len(name), name)
}

func mangleFunc(name string) string {
	return fmt.Sprintf("trux_f_%d_%s", len(name), name)
}

func mangleKernel(name string) string {
	return fmt.Sprintf("trux_k_%d_%s", len(name), name)
}

func mangleIdent(name string) string {
	return fmt.Sprintf("trux_v_%d_%s", len(name), name)
}

func stmtPos(stmt ir.Stmt) token.Position {
	switch stmt := stmt.(type) {
	case *ir.LetStmt:
		return stmt.Pos
	case *ir.ReturnStmt:
		return stmt.Pos
	case *ir.AssignStmt:
		return stmt.Pos
	case *ir.IndexAssignStmt:
		return stmt.Pos
	case *ir.FieldAssignStmt:
		return stmt.Pos
	case *ir.DerefAssignStmt:
		return stmt.Pos
	case *ir.DeleteStmt:
		return stmt.Pos
	case *ir.IfStmt:
		return stmt.Pos
	case *ir.ForStmt:
		return stmt.Pos
	case *ir.BreakStmt:
		return stmt.Pos
	case *ir.ContinueStmt:
		return stmt.Pos
	case *ir.PrintStmt:
		return stmt.Pos
	case *ir.AssertStmt:
		return stmt.Pos
	case *ir.AppendStmt:
		return stmt.Pos
	case *ir.WriteFileStmt:
		return stmt.Pos
	case *ir.WriteCSVStmt:
		return stmt.Pos
	case *ir.WritePPMStmt:
		return stmt.Pos
	case *ir.GPUCopyStmt:
		return stmt.Pos
	case *ir.GPUFreeStmt:
		return stmt.Pos
	case *ir.GPUSyncStmt:
		return stmt.Pos
	case *ir.GPUMountStmt:
		return stmt.Pos
	case *ir.GPUWorkspaceStmt:
		return stmt.Pos
	case *ir.GPUFinishStmt:
		return stmt.Pos
	case *ir.GPULaunchStmt:
		return stmt.Pos
	case *ir.TimeSleepStmt:
		return stmt.Pos
	case *ir.HTTPServeStmt:
		return stmt.Pos
	case *ir.HTTPListenStmt:
		return stmt.Pos
	case *ir.HTTPUseStmt:
		return stmt.Pos
	case *ir.HTTPRouteStmt:
		return stmt.Pos
	case *ir.HTTPNotFoundStmt:
		return stmt.Pos
	case *ir.HTTPSetStmt:
		return stmt.Pos
	case *ir.HTTPSetHeaderStmt:
		return stmt.Pos
	case *ir.HTTPTextStmt:
		return stmt.Pos
	case *ir.HTTPJSONStmt:
		return stmt.Pos
	case *ir.HTTPStatusStmt:
		return stmt.Pos
	case *ir.HTTPRespondStmt:
		return stmt.Pos
	case *ir.ExprStmt:
		return stmt.Pos
	default:
		return token.Position{}
	}
}

func emitLine(out *bytes.Buffer, indent string, pos token.Position, sourceRoot string) {
	if pos.Line <= 0 || pos.File == "" {
		return
	}
	fmt.Fprintf(out, "%s#line %d %s\n", indent, pos.Line, cStringLiteral(sourcePath(pos.File, sourceRoot)))
}

func sourcePath(path string, sourceRoot string) string {
	if path == "" || sourceRoot == "" {
		return path
	}
	rel, err := filepath.Rel(sourceRoot, path)
	if err != nil || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || rel == ".." {
		return path
	}
	return filepath.ToSlash(rel)
}

func checkedArithmeticHelper(operator string) (string, bool) {
	switch operator {
	case "+":
		return "rt_add_i64", true
	case "-":
		return "rt_sub_i64", true
	case "*":
		return "rt_mul_i64", true
	case "/":
		return "rt_div_i64", true
	case "%":
		return "rt_rem_i64", true
	default:
		return "", false
	}
}

func gpuElemName(typ ast.Type) (string, error) {
	switch {
	case ast.TypeEqual(typ, ast.IntType):
		return "int", nil
	case ast.TypeEqual(typ, ast.FloatType):
		return "float", nil
	default:
		return "", fmt.Errorf("unsupported gpu buffer element type %s", typ)
	}
}

func cStringLiteral(value string) string {
	var out strings.Builder
	out.WriteByte('"')
	for i := 0; i < len(value); i++ {
		ch := value[i]
		switch ch {
		case '"':
			out.WriteString("\\\"")
		case '\\':
			out.WriteString("\\\\")
		case '?':
			// C11 expands trigraphs before parsing string literals.
			out.WriteString("\\?")
		case '\n':
			out.WriteString("\\n")
		case '\t':
			out.WriteString("\\t")
		default:
			if ch >= 32 && ch <= 126 {
				out.WriteByte(ch)
			} else {
				fmt.Fprintf(&out, "\\%03o", ch)
			}
		}
	}
	out.WriteByte('"')
	return out.String()
}

func tupleTypeName(typ *ast.TupleType) (string, error) {
	parts := make([]string, len(typ.Types))
	for i, elem := range typ.Types {
		name, err := elemRuntimeName(elem)
		if err != nil {
			return "", err
		}
		parts[i] = name
	}
	return "trux_tuple_" + strings.Join(parts, "_"), nil
}

func collectTupleTypes(program *ir.Program) ([]*ast.TupleType, error) {
	seen := map[string]bool{}
	var tuples []*ast.TupleType
	note := func(typ ast.Type) error {
		if typ == nil {
			return nil
		}
		if tuple, ok := typ.(*ast.TupleType); ok {
			name, err := tupleTypeName(tuple)
			if err != nil {
				return err
			}
			if !seen[name] {
				seen[name] = true
				tuples = append(tuples, tuple)
			}
		}
		return nil
	}
	for _, typ := range program.UsedTypes {
		if err := note(typ); err != nil {
			return nil, err
		}
	}
	for _, fn := range program.Functions {
		if err := note(fn.ReturnType); err != nil {
			return nil, err
		}
		for _, p := range fn.Params {
			if err := note(p.Type); err != nil {
				return nil, err
			}
		}
	}
	return tuples, nil
}

func sqliteRuntimeFnName(kind semtypes.SQLiteCallKind) string {
	switch kind {
	case semtypes.SQLiteCallOpen:
		return "rt_sqlite_open"
	case semtypes.SQLiteCallOpenThreadLocal:
		return "rt_sqlite_open_thread_local"
	case semtypes.SQLiteCallClose:
		return "rt_sqlite_close"
	case semtypes.SQLiteCallExec:
		return "rt_sqlite_exec"
	case semtypes.SQLiteCallQuery:
		return "rt_sqlite_query"
	case semtypes.SQLiteCallLastInsertRowID:
		return "rt_sqlite_last_insert_rowid"
	case semtypes.SQLiteCallChanges:
		return "rt_sqlite_changes"
	case semtypes.SQLiteCallTotalChanges:
		return "rt_sqlite_total_changes"
	case semtypes.SQLiteCallBegin:
		return "rt_sqlite_begin"
	case semtypes.SQLiteCallCommit:
		return "rt_sqlite_commit"
	case semtypes.SQLiteCallRollback:
		return "rt_sqlite_rollback"
	case semtypes.SQLiteCallPrepare:
		return "rt_sqlite_prepare"
	case semtypes.SQLiteCallStep:
		return "rt_sqlite_step"
	case semtypes.SQLiteCallReset:
		return "rt_sqlite_reset"
	case semtypes.SQLiteCallClearBindings:
		return "rt_sqlite_clear_bindings"
	case semtypes.SQLiteCallFinalize:
		return "rt_sqlite_finalize"
	case semtypes.SQLiteCallBindInt:
		return "rt_sqlite_bind_int"
	case semtypes.SQLiteCallBindFloat:
		return "rt_sqlite_bind_float"
	case semtypes.SQLiteCallBindText:
		return "rt_sqlite_bind_text"
	case semtypes.SQLiteCallBindNull:
		return "rt_sqlite_bind_null"
	case semtypes.SQLiteCallBindIndex:
		return "rt_sqlite_bind_index"
	case semtypes.SQLiteCallColumnCount:
		return "rt_sqlite_column_count"
	case semtypes.SQLiteCallColumnName:
		return "rt_sqlite_column_name"
	case semtypes.SQLiteCallColumnIndex:
		return "rt_sqlite_column_index"
	case semtypes.SQLiteCallColumnType:
		return "rt_sqlite_column_type"
	case semtypes.SQLiteCallColumnInt:
		return "rt_sqlite_column_int"
	case semtypes.SQLiteCallColumnFloat:
		return "rt_sqlite_column_float"
	case semtypes.SQLiteCallColumnText:
		return "rt_sqlite_column_text"
	case semtypes.SQLiteCallColumnIsNull:
		return "rt_sqlite_column_is_null"
	default:
		panic("unknown sqlite call kind: " + string(kind))
	}
}

func isOpaqueRuntimeStruct(name string) bool {
	return name == "trux_json_doc" || name == "trux_json_val" || name == "trux_json_mut_doc" || name == "trux_json_mut_val" || name == "trux_jwt_claims"
}

func jwtRuntimeFnName(kind semtypes.JWTCallKind) string {
	switch kind {
	case semtypes.JWTCallSign:
		return "rt_jwt_sign"
	case semtypes.JWTCallVerify:
		return "rt_jwt_verify"
	case semtypes.JWTCallGetString:
		return "rt_jwt_get_string"
	case semtypes.JWTCallGetInt:
		return "rt_jwt_get_int"
	case semtypes.JWTCallGetBool:
		return "rt_jwt_get_bool"
	case semtypes.JWTCallGetFloat:
		return "rt_jwt_get_float"
	default:
		panic("unknown jwt call kind: " + string(kind))
	}
}

func jsonRuntimeFnName(kind semtypes.JSONCallKind) string {
	switch kind {
	case semtypes.JSONCallParse:
		return "rt_json_parse"
	case semtypes.JSONCallRoot:
		return "rt_json_root"
	case semtypes.JSONCallGet:
		return "rt_json_get"
	case semtypes.JSONCallAt:
		return "rt_json_at"
	case semtypes.JSONCallLen:
		return "rt_json_len"
	case semtypes.JSONCallIsObject:
		return "rt_json_is_object"
	case semtypes.JSONCallIsArray:
		return "rt_json_is_array"
	case semtypes.JSONCallIsString:
		return "rt_json_is_string"
	case semtypes.JSONCallIsInt:
		return "rt_json_is_int"
	case semtypes.JSONCallIsFloat:
		return "rt_json_is_float"
	case semtypes.JSONCallIsBool:
		return "rt_json_is_bool"
	case semtypes.JSONCallIsNull:
		return "rt_json_is_null"
	case semtypes.JSONCallGetString:
		return "rt_json_get_string"
	case semtypes.JSONCallGetInt:
		return "rt_json_get_int"
	case semtypes.JSONCallGetFloat:
		return "rt_json_get_float"
	case semtypes.JSONCallGetBool:
		return "rt_json_get_bool"
	case semtypes.JSONCallFieldString:
		return "rt_json_field_string"
	case semtypes.JSONCallFieldInt:
		return "rt_json_field_int"
	case semtypes.JSONCallFieldFloat:
		return "rt_json_field_float"
	case semtypes.JSONCallFieldBool:
		return "rt_json_field_bool"
	case semtypes.JSONCallDecodeMap:
		return "rt_json_decode_map"
	case semtypes.JSONCallEncodeMap:
		return "rt_json_encode_map"
	case semtypes.JSONCallStringify:
		return "rt_json_stringify"
	case semtypes.JSONCallValid:
		return "rt_json_valid"
	case semtypes.JSONCallNewDoc:
		return "rt_json_new_doc"
	case semtypes.JSONCallNewObject:
		return "rt_json_new_object"
	case semtypes.JSONCallNewArray:
		return "rt_json_new_array"
	case semtypes.JSONCallSetRoot:
		return "rt_json_set_root"
	case semtypes.JSONCallAddString:
		return "rt_json_add_string"
	case semtypes.JSONCallAddInt:
		return "rt_json_add_int"
	case semtypes.JSONCallAddFloat:
		return "rt_json_add_float"
	case semtypes.JSONCallAddBool:
		return "rt_json_add_bool"
	case semtypes.JSONCallAddNull:
		return "rt_json_add_null"
	case semtypes.JSONCallAddVal:
		return "rt_json_add_val"
	case semtypes.JSONCallAppendVal:
		return "rt_json_append_val"
	case semtypes.JSONCallWrite:
		return "rt_json_write"
	default:
		panic("unknown json call kind: " + string(kind))
	}
}

func stringsRuntimeFnName(kind semtypes.StringsCallKind) string {
	switch kind {
	case semtypes.StringsCallBuilder:
		return "rt_string_builder_new"
	case semtypes.StringsCallAppend:
		return "rt_string_builder_append"
	case semtypes.StringsCallBuild:
		return "rt_string_builder_build"
	case semtypes.StringsCallLen:
		return "rt_string_builder_len"
	case semtypes.StringsCallReset:
		return "rt_string_builder_reset"
	default:
		panic("unknown strings call kind: " + string(kind))
	}
}

func (e *funcEmitter) emitUniformGuardExpr(out *bytes.Buffer, indent string, expr ir.UniformExpr, paramArgs map[string]string) (string, string) {
	if c, isConst := expr.ConstValue(); isConst {
		return intLiteral(fmt.Sprintf("%d", c)), ""
	}
	if name, isParam := expr.SingleParam(); isParam {
		return paramArgs[name], ""
	}
	valName := fmt.Sprintf("trux_guard_val_%d", e.temp)
	okName := fmt.Sprintf("trux_guard_ok_%d", e.temp)
	e.temp++
	fmt.Fprintf(out, "%sint64_t %s = 0;\n", indent, valName)
	fmt.Fprintf(out, "%sbool %s = true;\n", indent, okName)
	for _, term := range expr.Terms {
		termName := fmt.Sprintf("trux_guard_term_%d", e.temp)
		e.temp++
		fmt.Fprintf(out, "%sint64_t %s = %s;\n", indent, termName, intLiteral(fmt.Sprintf("%d", term.Coeff)))
		for _, v := range term.Vars {
			fmt.Fprintf(out, "%s%s = %s && rt_gpu_i64_try_mul(%s, %s, &%s);\n", indent, okName, okName, termName, paramArgs[v], termName)
		}
		fmt.Fprintf(out, "%s%s = %s && rt_gpu_i64_try_add(%s, %s, &%s);\n", indent, okName, okName, valName, termName, valName)
	}
	return valName, okName
}
