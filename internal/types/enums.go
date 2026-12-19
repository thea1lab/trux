package types

import (
	"fmt"
	"strings"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/token"
)

type EnumSig struct {
	Name         string
	DisplayName  string
	Variants     []string
	VariantIndex map[string]int64
}

type EnumVariantRef struct {
	EnumName    string
	DisplayName string
	VariantName string
	Ordinal     int64
	Type        *ast.EnumType
}

func (c *checker) collectEnums(program *ast.Program) error {
	for _, decl := range program.Enums {
		targetName := decl.TargetName()
		if _, exists := c.info.Enums[targetName]; exists {
			return typeError(decl.Pos, "duplicate enum %q", decl.Name)
		}
		if _, exists := c.info.Structs[targetName]; exists {
			return typeError(decl.Pos, "type %q declared as both struct and enum", decl.Name)
		}
		if len(decl.Variants) == 0 {
			return typeError(decl.Pos, "enum %q must declare at least one variant", decl.Name)
		}
		variantNames := make([]string, 0, len(decl.Variants))
		variantIndex := make(map[string]int64, len(decl.Variants))
		for i, v := range decl.Variants {
			if _, dup := variantIndex[v.Name]; dup {
				return typeError(v.Pos, "duplicate variant %q in enum %q", v.Name, decl.Name)
			}
			variantNames = append(variantNames, v.Name)
			variantIndex[v.Name] = int64(i)
		}
		c.info.Enums[targetName] = EnumSig{
			Name:         targetName,
			DisplayName:  decl.Name,
			Variants:     variantNames,
			VariantIndex: variantIndex,
		}
	}
	return nil
}

func (c *checker) normalizeType(typ ast.Type) ast.Type {
	switch t := typ.(type) {
	case nil, ast.ScalarType, *ast.EnumType:
		return typ
	case *ast.StructType:
		if sig, ok := c.info.Enums[t.TargetName()]; ok {
			return &ast.EnumType{
				Package:      t.Package,
				Name:         t.Name,
				ResolvedName: sig.Name,
			}
		}
		return typ
	case *ast.ArrayType:
		t.Elem = c.normalizeType(t.Elem)
		return t
	case *ast.SliceType:
		t.Elem = c.normalizeType(t.Elem)
		return t
	case *ast.ListType:
		t.Elem = c.normalizeType(t.Elem)
		return t
	case *ast.GPUBufferType:
		t.Elem = c.normalizeType(t.Elem)
		return t
	case *ast.PointerType:
		t.Elem = c.normalizeType(t.Elem)
		return t
	case *ast.MapType:
		t.Key = c.normalizeType(t.Key)
		t.Value = c.normalizeType(t.Value)
		return t
	case *ast.TupleType:
		for i, elem := range t.Types {
			t.Types[i] = c.normalizeType(elem)
		}
		return t
	default:
		return typ
	}
}

func (c *checker) normalizeProgramTypes(program *ast.Program) {
	if len(c.info.Enums) == 0 {
		return
	}
	for _, decl := range program.Consts {
		decl.Type = c.normalizeType(decl.Type)
		c.normalizeExprTypes(decl.Value)
	}
	for _, st := range program.Structs {
		for i := range st.Fields {
			st.Fields[i].Type = c.normalizeType(st.Fields[i].Type)
		}
	}
	for _, fn := range program.Functions {
		for i := range fn.Params {
			fn.Params[i].Type = c.normalizeType(fn.Params[i].Type)
		}
		fn.ReturnType = c.normalizeType(fn.ReturnType)
		c.normalizeBlockTypes(fn.Body.Statements)
	}
}

func (c *checker) normalizeBlockTypes(stmts []ast.Statement) {
	for _, stmt := range stmts {
		c.normalizeStmtTypes(stmt)
	}
}

func (c *checker) normalizeStmtTypes(stmt ast.Statement) {
	switch s := stmt.(type) {
	case nil:
	case *ast.LetStmt:
		s.Type = c.normalizeType(s.Type)
		for i := range s.Bindings {
			s.Bindings[i].Type = c.normalizeType(s.Bindings[i].Type)
		}
		c.normalizeExprTypes(s.Value)
	case *ast.ConstStmt:
		s.Type = c.normalizeType(s.Type)
		c.normalizeExprTypes(s.Value)
	case *ast.AssignStmt:
		c.normalizeExprTypes(s.Value)
	case *ast.IndexAssignStmt:
		c.normalizeExprTypes(s.Target)
		c.normalizeExprTypes(s.Value)
	case *ast.FieldAssignStmt:
		c.normalizeExprTypes(s.Target)
		c.normalizeExprTypes(s.Value)
	case *ast.DerefAssignStmt:
		c.normalizeExprTypes(s.Target)
		c.normalizeExprTypes(s.Value)
	case *ast.ReturnStmt:
		c.normalizeExprTypes(s.Value)
		for _, v := range s.Values {
			c.normalizeExprTypes(v)
		}
	case *ast.IfStmt:
		c.normalizeExprTypes(s.Condition)
		c.normalizeBlockTypes(s.Then.Statements)
		if s.Else != nil {
			c.normalizeBlockTypes(s.Else.Statements)
		}
	case *ast.SwitchStmt:
		c.normalizeExprTypes(s.Value)
		for _, sc := range s.Cases {
			for _, v := range sc.Values {
				c.normalizeExprTypes(v)
			}
			c.normalizeBlockTypes(sc.Body.Statements)
		}
	case *ast.ForStmt:
		c.normalizeStmtTypes(s.Init)
		c.normalizeExprTypes(s.Condition)
		c.normalizeStmtTypes(s.Post)
		c.normalizeBlockTypes(s.Body.Statements)
	case *ast.ForRangeStmt:
		for i := range s.Bindings {
			s.Bindings[i].Type = c.normalizeType(s.Bindings[i].Type)
		}
		c.normalizeExprTypes(s.Iterable)
		c.normalizeBlockTypes(s.Body.Statements)
	case *ast.ExprStmt:
		c.normalizeExprTypes(s.Expr)
	case *ast.DeferStmt:
		c.normalizeExprTypes(s.Call)
	}
}

func (c *checker) normalizeExprTypes(expr ast.Expression) {
	switch e := expr.(type) {
	case nil:
	case *ast.UnaryExpr:
		c.normalizeExprTypes(e.Operand)
	case *ast.BinaryExpr:
		c.normalizeExprTypes(e.Left)
		c.normalizeExprTypes(e.Right)
	case *ast.CallExpr:
		for _, arg := range e.Args {
			c.normalizeExprTypes(arg)
		}
	case *ast.ConvertExpr:
		e.TargetType = c.normalizeType(e.TargetType)
		c.normalizeExprTypes(e.Value)
	case *ast.IndexExpr:
		c.normalizeExprTypes(e.Collection)
		c.normalizeExprTypes(e.Index)
	case *ast.SliceExpr:
		c.normalizeExprTypes(e.Collection)
		c.normalizeExprTypes(e.StartIndex)
		c.normalizeExprTypes(e.EndIndex)
	case *ast.FieldExpr:
		c.normalizeExprTypes(e.Object)
	case *ast.ArrayLiteral:
		e.Type = c.normalizeType(e.Type)
		for _, el := range e.Elements {
			c.normalizeExprTypes(el)
		}
	case *ast.ListLiteral:
		e.Type = c.normalizeType(e.Type)
		for _, el := range e.Elements {
			c.normalizeExprTypes(el)
		}
	case *ast.MapLiteral:
		e.Type.Key = c.normalizeType(e.Type.Key)
		e.Type.Value = c.normalizeType(e.Type.Value)
		for _, entry := range e.Entries {
			c.normalizeExprTypes(entry.Key)
			c.normalizeExprTypes(entry.Value)
		}
	case *ast.StructLiteral:
		for _, f := range e.Fields {
			c.normalizeExprTypes(f.Value)
		}
	case *ast.MakeExpr:
		e.Type = c.normalizeType(e.Type)
		c.normalizeExprTypes(e.Len)
	case *ast.NewExpr:
		e.ElemType = c.normalizeType(e.ElemType)
	}
}

func (c *checker) resolveEnumVariant(locals *scope, expr *ast.FieldExpr) (EnumVariantRef, bool, error) {
	if expr.ResolvedEnum != "" {
		if id, ok := expr.Object.(*ast.IdentExpr); ok && locals != nil {
			if _, shadowed := locals.lookup(id.Name); shadowed {
				return EnumVariantRef{}, false, nil
			}
		}
		sig, ok := c.info.Enums[expr.ResolvedEnum]
		if !ok {
			return EnumVariantRef{}, false, typeError(expr.Pos(), "undefined enum %q", expr.ResolvedEnum)
		}
		ord, ok := sig.VariantIndex[expr.Field]
		if !ok {
			return EnumVariantRef{}, true, typeError(expr.Pos(), "enum %s has no variant %q", sig.DisplayName, expr.Field)
		}
		pkg := ""
		if inner, ok := expr.Object.(*ast.FieldExpr); ok {
			if pkgIdent, ok := inner.Object.(*ast.IdentExpr); ok {
				pkg = pkgIdent.Name
			}
		}
		return EnumVariantRef{
			EnumName:    sig.Name,
			DisplayName: sig.DisplayName,
			VariantName: expr.Field,
			Ordinal:     ord,
			Type: &ast.EnumType{
				Package:      pkg,
				Name:         sig.DisplayName,
				ResolvedName: sig.Name,
			},
		}, true, nil
	}
	if id, ok := expr.Object.(*ast.IdentExpr); ok && id.Package == "" {
		if locals != nil {
			if _, shadowed := locals.lookup(id.Name); shadowed {
				return EnumVariantRef{}, false, nil
			}
		}
		if sig, ok := c.info.Enums[id.Name]; ok {
			ord, ok := sig.VariantIndex[expr.Field]
			if !ok {
				return EnumVariantRef{}, true, typeError(expr.Pos(), "enum %s has no variant %q", sig.DisplayName, expr.Field)
			}
			return EnumVariantRef{
				EnumName:    sig.Name,
				DisplayName: sig.DisplayName,
				VariantName: expr.Field,
				Ordinal:     ord,
				Type: &ast.EnumType{
					Name:         sig.DisplayName,
					ResolvedName: sig.Name,
				},
			}, true, nil
		}
	}
	return EnumVariantRef{}, false, nil
}

func isEnumType(typ ast.Type) bool {
	_, ok := typ.(*ast.EnumType)
	return ok
}

func isSwitchableType(typ ast.Type, kernel bool) bool {
	if _, ok := typ.(*ast.EnumType); ok {
		return true
	}
	if ast.IsIntType(typ) || ast.TypeEqual(typ, ast.BoolType) {
		return true
	}
	if !kernel && ast.TypeEqual(typ, ast.StringType) {
		return true
	}
	return false
}

type switchCaseKey struct {
	kind   string
	intVal int64
	uVal   uint64
	strVal string
	boolV  bool
}

func (c *checker) switchConstantKey(locals *scope, expr ast.Expression, targetType ast.Type) (switchCaseKey, string, bool) {
	if ref, ok := c.info.EnumVariants[asFieldExpr(expr)]; ok {
		return switchCaseKey{kind: "enum", intVal: ref.Ordinal}, ref.DisplayName + "." + ref.VariantName, true
	}
	if cv, ok := c.info.ConstExprs[expr]; ok {
		return constValueSwitchKey(cv, targetType)
	}
	switch e := expr.(type) {
	case *ast.BoolLiteral:
		return switchCaseKey{kind: "bool", boolV: e.Value}, fmt.Sprintf("%t", e.Value), true
	case *ast.StringLiteral:
		return switchCaseKey{kind: "string", strVal: e.Value}, fmt.Sprintf("%q", e.Value), true
	case *ast.IntLiteral, *ast.UnaryExpr:
		if cv, err := c.evalConstExpr(locals, expr, targetType); err == nil {
			return constValueSwitchKey(cv, targetType)
		}
	}
	return switchCaseKey{}, "", false
}

func asFieldExpr(expr ast.Expression) *ast.FieldExpr {
	f, _ := expr.(*ast.FieldExpr)
	return f
}

func constValueSwitchKey(cv ConstValue, targetType ast.Type) (switchCaseKey, string, bool) {
	switch targetType.(type) {
	case *ast.EnumType:
		return switchCaseKey{kind: "enum", intVal: cv.Int}, fmt.Sprintf("%d", cv.Int), true
	}
	switch {
	case ast.TypeEqual(targetType, ast.IntType):
		return switchCaseKey{kind: "int", intVal: cv.Int}, fmt.Sprintf("%d", cv.Int), true
	case ast.TypeEqual(targetType, ast.Int32Type):
		return switchCaseKey{kind: "int", intVal: int64(cv.Int32)}, fmt.Sprintf("%d", cv.Int32), true
	case ast.TypeEqual(targetType, ast.Uint8Type):
		return switchCaseKey{kind: "uint", uVal: uint64(cv.Uint8)}, fmt.Sprintf("%d", cv.Uint8), true
	case ast.TypeEqual(targetType, ast.Uint32Type):
		return switchCaseKey{kind: "uint", uVal: uint64(cv.Uint32)}, fmt.Sprintf("%d", cv.Uint32), true
	case ast.TypeEqual(targetType, ast.BoolType):
		return switchCaseKey{kind: "bool", boolV: cv.Bool}, fmt.Sprintf("%t", cv.Bool), true
	case ast.TypeEqual(targetType, ast.StringType):
		return switchCaseKey{kind: "string", strVal: cv.String}, fmt.Sprintf("%q", cv.String), true
	}
	return switchCaseKey{}, "", false
}

func (c *checker) checkSwitchStmt(fn *ast.FuncDecl, locals *scope, stmt *ast.SwitchStmt) error {
	targetType, err := c.checkExpr(locals, stmt.Value, false)
	if err != nil {
		return err
	}
	if !isSwitchableType(targetType, false) {
		return typeError(stmt.Value.Pos(), "switch value must be an enum, integer, bool, or string, got %s", targetType)
	}

	hasDefault := false
	seenKeys := map[switchCaseKey]token.Position{}
	coveredEnum := map[int64]bool{}
	seenTrue, seenFalse := false, false

	before := snapshotOrigins(locals)
	var exits []originSnap

	for _, sc := range stmt.Cases {
		if sc.IsDefault {
			if hasDefault {
				return typeError(sc.Start, "duplicate default clause in switch")
			}
			hasDefault = true
		} else {
			for _, v := range sc.Values {
				valType, err := c.checkExpr(locals, v, false)
				if err != nil {
					return err
				}
				valType = c.coerceNil(v, valType, targetType)
				if !ast.TypeEqual(valType, targetType) {
					return typeError(v.Pos(), "switch case has type %s, want %s", valType, targetType)
				}
				if key, label, ok := c.switchConstantKey(locals, v, targetType); ok {
					if _, dup := seenKeys[key]; dup {
						return typeError(v.Pos(), "duplicate switch case %s", label)
					}
					seenKeys[key] = v.Pos()
					if key.kind == "enum" {
						coveredEnum[key.intVal] = true
					}
					if key.kind == "bool" {
						if key.boolV {
							seenTrue = true
						} else {
							seenFalse = true
						}
					}
				}
			}
		}

		branchScope := newScope(locals)
		reaches, err := c.checkStmtList(fn, branchScope, sc.Body.Statements)
		if err != nil {
			return err
		}
		if reaches {
			exits = append(exits, snapshotOrigins(locals))
		}
		restoreOrigins(locals, before)
	}

	exhaustive := hasDefault
	if enumType, isEnum := targetType.(*ast.EnumType); isEnum {
		sig := c.info.Enums[enumType.TargetName()]
		var missing []string
		for i, name := range sig.Variants {
			if !coveredEnum[int64(i)] {
				missing = append(missing, sig.DisplayName+"."+name)
			}
		}
		if len(missing) == 0 {
			exhaustive = true
		} else if !hasDefault {
			return typeError(stmt.Start, "non-exhaustive switch on enum %s: missing %s", sig.DisplayName, strings.Join(missing, ", "))
		}
	} else if ast.TypeEqual(targetType, ast.BoolType) && seenTrue && seenFalse {
		exhaustive = true
	}

	if exhaustive {
		c.info.ExhaustiveSwitches[stmt] = true
	} else {
		exits = append(exits, before)
	}
	if len(exits) == 0 {
		c.reachesEnd = false
		return nil
	}
	joinExitOrigins(locals, exits)
	c.reachesEnd = true
	return nil
}

func (c *checker) checkKernelSwitchStmt(fn *ast.FuncDecl, locals *scope, stmt *ast.SwitchStmt) error {
	targetType, err := c.checkKernelExpr(locals, stmt.Value)
	if err != nil {
		return err
	}
	if !isSwitchableType(targetType, true) {
		return typeError(stmt.Value.Pos(), "kernel switch value must be an enum, integer, or bool, got %s", targetType)
	}

	hasDefault := false
	seenKeys := map[switchCaseKey]token.Position{}
	coveredEnum := map[int64]bool{}

	for _, sc := range stmt.Cases {
		if sc.IsDefault {
			if hasDefault {
				return typeError(sc.Start, "duplicate default clause in switch")
			}
			hasDefault = true
		} else {
			for _, v := range sc.Values {
				valType, err := c.checkKernelExpr(locals, v)
				if err != nil {
					return err
				}
				valType = c.coerceNil(v, valType, targetType)
				if !ast.TypeEqual(valType, targetType) {
					return typeError(v.Pos(), "switch case has type %s, want %s", valType, targetType)
				}
				if key, label, ok := c.switchConstantKey(locals, v, targetType); ok {
					if _, dup := seenKeys[key]; dup {
						return typeError(v.Pos(), "duplicate switch case %s", label)
					}
					seenKeys[key] = v.Pos()
					if key.kind == "enum" {
						coveredEnum[key.intVal] = true
					}
				}
			}
		}

		branchScope := newScope(locals)
		for _, inner := range sc.Body.Statements {
			if err := c.checkKernelStmt(fn, branchScope, inner); err != nil {
				return err
			}
		}
	}

	enumType, isEnum := targetType.(*ast.EnumType)
	if isEnum && !hasDefault {
		sig := c.info.Enums[enumType.TargetName()]
		var missing []string
		for i, name := range sig.Variants {
			if !coveredEnum[int64(i)] {
				missing = append(missing, sig.DisplayName+"."+name)
			}
		}
		if len(missing) > 0 {
			return typeError(stmt.Start, "non-exhaustive switch on enum %s: missing %s", sig.DisplayName, strings.Join(missing, ", "))
		}
	}
	// Device functions can return from an exhaustive switch.
	_, trueCase := seenKeys[switchCaseKey{kind: "bool", boolV: true}]
	_, falseCase := seenKeys[switchCaseKey{kind: "bool", boolV: false}]
	c.info.ExhaustiveSwitches[stmt] = hasDefault || isEnum || (trueCase && falseCase)
	return nil
}
