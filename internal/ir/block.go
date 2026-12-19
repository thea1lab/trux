package ir

import (
	"fmt"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/token"
)

// Every physical thread must reach each barrier the same number of times.
// Accept unconditional barriers and those in a top-level integer range
// whose bound depends only on constants and immutable launch parameters.
func checkBlockProtocol(fn *Func, changes map[string]bool) error {
	var uniform func(Expr) bool
	uniform = func(expr Expr) bool {
		switch x := expr.(type) {
		case *IntLiteral:
			return true
		case *IdentExpr:
			for _, p := range fn.Params[fn.Injected:] {
				if p.Name == x.Name && p.Type == ast.IntType && !changes[p.Name] {
					return true
				}
			}
		case *BinaryExpr:
			return uniform(x.Left) && uniform(x.Right)
		}
		return false
	}
	fail := func(pos token.Position, msg string) error {
		return fmt.Errorf("%s:%d:%d: %s", pos.File, pos.Line, pos.Column, msg)
	}
	bytes := 0
	var branch *token.Position
	var walk func([]Stmt, bool, bool) error
	walk = func(body []Stmt, top, convergent bool) error {
		for _, stmt := range body {
			switch x := stmt.(type) {
			case *GPUSharedStmt:
				if !top {
					return fail(x.Pos, "shared arrays must be declared at kernel scope")
				}
				width := 8
				switch x.Type.Elem {
				case ast.Uint8Type:
					width = 1
				case ast.Int32Type, ast.Uint32Type, ast.Float32Type:
					width = 4
				}
				bytes = (bytes + width - 1) / width * width
				if x.Type.Length > (48*1024-bytes)/width {
					return fail(x.Pos, "shared arrays exceed 48 KiB per block")
				}
				bytes += x.Type.Length * width
			case *GPUBarrierStmt:
				if !convergent {
					return fail(x.Pos, "gpu.barrier requires uniform control flow across the block")
				}
				fn.Cooperative = true
			case *IfStmt:
				if err := walk(x.Then, false, false); err != nil {
					return err
				}
				if err := walk(x.Else, false, false); err != nil {
					return err
				}
			case *SwitchStmt:
				for _, arm := range x.Cases {
					if err := walk(arm.Body, false, false); err != nil {
						return err
					}
				}
			case *ForStmt:
				if err := walk([]Stmt{x.Init, x.Post}, false, false); err != nil {
					return err
				}
				if err := walk(x.Body, false, false); err != nil {
					return err
				}
			case *ForRangeStmt:
				if err := walk(x.Body, false, top && uniform(x.Iterable)); err != nil {
					return err
				}
			case *BreakStmt:
				branch = &x.Pos
			case *ContinueStmt:
				branch = &x.Pos
			}
		}
		return nil
	}
	if err := walk(fn.Body, true, true); err != nil {
		return err
	}
	if fn.Cooperative && branch != nil {
		return fail(*branch, "break and continue cannot bypass a block barrier")
	}
	return nil
}
