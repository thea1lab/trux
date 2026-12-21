package c

import (
	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
)

// An isolated iteration can reclaim a buffer in a local aggregate, even
// when the aggregate came from a callee. Reject stores, returns, defers
// and calls with arguments that could publish handles through aliases.
func isolatedGPUIteration(program *ir.Program, body []ir.Stmt, condition ir.Expr, post ir.Stmt) bool {
	aggregate, allocates := false, false
	var local func(ir.Expr) bool
	local = func(e ir.Expr) bool {
		switch x := e.(type) {
		case nil, *ir.IdentExpr, *ir.IntLiteral, *ir.FloatLiteral, *ir.BoolLiteral, *ir.StringLiteral:
			return true
		case *ir.BinaryExpr:
			return local(x.Left) && local(x.Right)
		case *ir.IndexExpr:
			return local(x.Collection) && local(x.Index)
		case *ir.FieldExpr:
			return local(x.Object)
		case *ir.GPUAllocExpr:
			allocates = true
			return local(x.Len)
		case *ir.GPUFromExpr:
			allocates = true
			return local(x.Host)
		case *ir.MakeExpr:
			return local(x.Len)
		case *ir.StructLiteral:
			for _, field := range x.Fields {
				if !local(field.Value) {
					return false
				}
			}
			return true
		case *ir.CallExpr:
			allocates = allocates || carriesGPU(program, x.Type(), map[string]bool{})
			if x.Callback != nil {
				return false
			}
			for _, a := range x.Args {
				if _, ok := a.Type().(ast.ScalarType); !ok || !local(a) {
					return false
				}
			}
			return true
		}
		return false
	}
	scalarAssignment := func(stmt ir.Stmt) bool {
		a, ok := stmt.(*ir.AssignStmt)
		if !ok || len(a.Targets) > 1 {
			return false
		}
		_, scalar := a.Value.Type().(ast.ScalarType)
		return scalar && local(a.Value)
	}
	if !local(condition) || post != nil && !scalarAssignment(post) {
		return false
	}
	var isolated func([]ir.Stmt) bool
	isolated = func(body []ir.Stmt) bool {
		for _, st := range body {
			switch x := st.(type) {
			case *ir.IfStmt:
				if !local(x.Condition) || !isolated(x.Then) || !isolated(x.Else) {
					return false
				}
			case *ir.LetStmt:
				if !local(x.Value) {
					return false
				}
				switch x.Value.Type().(type) {
				case *ast.StructType, *ast.ListType, *ast.SliceType, *ast.MapType, *ast.TupleType:
					aggregate = aggregate || carriesGPU(program, x.Value.Type(), map[string]bool{})
				}
			case *ir.AssignStmt:
				if !scalarAssignment(st) {
					return false
				}
			case *ir.GPUCopyStmt:
				if !local(x.First) || !local(x.Second) {
					return false
				}
			case *ir.GPULaunchStmt:
				for _, e := range x.Dims {
					if !local(e) {
						return false
					}
				}
				for _, e := range x.Args {
					if !local(e) {
						return false
					}
				}
			case *ir.AssertStmt:
				if !local(x.Condition) || !local(x.Message) {
					return false
				}
			case *ir.GPUFreeStmt:
				if !local(x.Buffer) {
					return false
				}
			case *ir.GPUSyncStmt, *ir.BreakStmt, *ir.ContinueStmt:
			default:
				return false
			}
		}
		return true
	}
	return isolated(body) && aggregate && allocates
}

// A handle can escape through a nested aggregate or a caller-provided
// reference. Walk recursive record definitions only once per query.
func carriesGPU(program *ir.Program, typ ast.Type, visited map[string]bool) bool {
	switch t := typ.(type) {
	case *ast.GPUBufferType:
		return true
	case *ast.PointerType:
		return carriesGPU(program, t.Elem, visited)
	case *ast.ListType:
		return carriesGPU(program, t.Elem, visited)
	case *ast.ArrayType:
		return carriesGPU(program, t.Elem, visited)
	case *ast.SliceType:
		return carriesGPU(program, t.Elem, visited)
	case *ast.MapType:
		return carriesGPU(program, t.Value, visited)
	case *ast.TupleType:
		for _, elem := range t.Types {
			if carriesGPU(program, elem, visited) {
				return true
			}
		}
	case *ast.StructType:
		name := t.TargetName()
		if visited[name] {
			return false
		}
		sig, ok := program.Structs[name]
		if !ok {
			return true
		}
		visited[name] = true
		for _, field := range sig.Fields {
			if carriesGPU(program, field.Type, visited) {
				return true
			}
		}
	case ast.ScalarType, *ast.EnumType:
	default:
		return true
	}
	return false
}

func isolatesGPUStorage(program *ir.Program, fn *ir.Func) bool {
	visited := map[string]bool{}
	if carriesGPU(program, fn.ReturnType, visited) {
		return false
	}
	for _, p := range fn.Params {
		if carriesGPU(program, p.Type, visited) {
			return false
		}
	}
	return true
}
