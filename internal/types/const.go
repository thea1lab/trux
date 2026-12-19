package types

import (
	"math"
	"strconv"
	"strings"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/token"
)

type ConstValue struct {
	Type    ast.Type
	Int     int64
	Int32   int32
	Uint8   uint8
	Uint32  uint32
	Float   float64
	Float32 float32
	Bool    bool
	String  string
}

func isConstType(typ ast.Type) bool {
	if _, isEnum := typ.(*ast.EnumType); isEnum {
		return true
	}
	return ast.IsNumericType(typ) ||
		ast.TypeEqual(typ, ast.BoolType) ||
		ast.TypeEqual(typ, ast.StringType)
}

func (c *checker) collectConsts(program *ast.Program) error {
	for _, decl := range program.Consts {
		target := decl.TargetName()
		if _, exists := c.constDecls[target]; exists {
			return typeError(decl.Pos, "duplicate constant %q", decl.Name)
		}
		c.constDecls[target] = decl
	}
	for _, decl := range program.Consts {
		if _, err := c.resolveTopConst(decl.Pos, decl.TargetName()); err != nil {
			return err
		}
	}
	return nil
}

func (c *checker) resolveTopConst(pos token.Position, target string) (ConstValue, error) {
	if val, ok := c.consts[target]; ok {
		return val, nil
	}
	decl, ok := c.constDecls[target]
	if !ok {
		return ConstValue{}, typeError(pos, "undefined constant %q", target)
	}
	if c.constState[target] == 1 {
		return ConstValue{}, typeError(decl.Pos, "constant initialization cycle involving %q", decl.Name)
	}
	c.constState[target] = 1
	if decl.Type != nil {
		if err := c.validateType(decl.Pos, decl.Type); err != nil {
			return ConstValue{}, err
		}
		if !isConstType(decl.Type) {
			return ConstValue{}, typeError(decl.Pos, "constant %q has unsupported type %s", decl.Name, decl.Type)
		}
	}
	val, err := c.evalConstExpr(nil, decl.Value, decl.Type)
	if err != nil {
		return ConstValue{}, err
	}
	if decl.Type != nil && !ast.TypeEqual(val.Type, decl.Type) {
		return ConstValue{}, typeError(decl.Value.Pos(), "cannot assign %s to constant %q of type %s", val.Type, decl.Name, decl.Type)
	}
	if !isConstType(val.Type) {
		return ConstValue{}, typeError(decl.Pos, "constant %q has unsupported type %s", decl.Name, val.Type)
	}
	c.constState[target] = 2
	c.consts[target] = val
	c.info.Consts[target] = val
	return val, nil
}

func (c *checker) lookupConst(locals *scope, ident *ast.IdentExpr) (ConstValue, bool) {
	if locals != nil {
		if local, ok := locals.lookup(ident.Name); ok {
			if local.isConst {
				return local.constVal, true
			}
			return ConstValue{}, false
		}
	}
	target := ident.ResolvedConst
	if target == "" {
		target = ident.Name
	}
	if val, ok := c.consts[target]; ok {
		return val, true
	}
	return ConstValue{}, false
}

func isUntypedNumericLiteralExpr(expr ast.Expression) bool {
	switch e := expr.(type) {
	case *ast.IntLiteral, *ast.FloatLiteral:
		return true
	case *ast.UnaryExpr:
		if e.Operator == "-" {
			_, isInt := e.Operand.(*ast.IntLiteral)
			_, isFloat := e.Operand.(*ast.FloatLiteral)
			return isInt || isFloat
		}
		if e.Operator == "~" {
			_, isInt := e.Operand.(*ast.IntLiteral)
			return isInt
		}
	}
	return false
}

func (c *checker) evalConstExpr(locals *scope, expr ast.Expression, expected ast.Type) (ConstValue, error) {
	switch expr := expr.(type) {
	case *ast.IntLiteral:
		if expected != nil {
			switch {
			case ast.TypeEqual(expected, ast.Int32Type):
				if v, err := strconv.ParseInt(expr.Value, 10, 32); err == nil {
					return ConstValue{Type: ast.Int32Type, Int32: int32(v)}, nil
				}
			case ast.TypeEqual(expected, ast.Uint8Type):
				if v, err := strconv.ParseUint(expr.Value, 10, 8); err == nil {
					return ConstValue{Type: ast.Uint8Type, Uint8: uint8(v)}, nil
				}
			case ast.TypeEqual(expected, ast.Uint32Type):
				if v, err := strconv.ParseUint(expr.Value, 10, 32); err == nil {
					return ConstValue{Type: ast.Uint32Type, Uint32: uint32(v)}, nil
				}
			}
		}
		v, err := strconv.ParseInt(expr.Value, 10, 64)
		if err != nil {
			return ConstValue{}, typeError(expr.Start, "integer constant out of range for int")
		}
		return ConstValue{Type: ast.IntType, Int: v}, nil

	case *ast.FloatLiteral:
		if expected != nil && ast.TypeEqual(expected, ast.Float32Type) {
			v, err := strconv.ParseFloat(expr.Value, 32)
			if err != nil {
				return ConstValue{}, typeError(expr.Start, "float32 constant out of range")
			}
			return ConstValue{Type: ast.Float32Type, Float32: float32(v)}, nil
		}
		v, err := strconv.ParseFloat(expr.Value, 64)
		if err != nil {
			return ConstValue{}, typeError(expr.Start, "float constant out of range")
		}
		return ConstValue{Type: ast.FloatType, Float: v}, nil

	case *ast.BoolLiteral:
		return ConstValue{Type: ast.BoolType, Bool: expr.Value}, nil

	case *ast.StringLiteral:
		return ConstValue{Type: ast.StringType, String: expr.Value}, nil

	case *ast.IdentExpr:
		if locals != nil {
			if local, ok := locals.lookup(expr.Name); ok {
				if !local.isConst {
					return ConstValue{}, typeError(expr.Start, "variable %q is not a compile-time constant", expr.Name)
				}
				return local.constVal, nil
			}
		}
		target := expr.ResolvedConst
		if target == "" {
			target = expr.Name
		}
		if _, exists := c.constDecls[target]; exists {
			return c.resolveTopConst(expr.Start, target)
		}
		if val, exists := c.consts[target]; exists {
			return val, nil
		}
		return ConstValue{}, typeError(expr.Start, "undefined constant %q", expr.Name)

	case *ast.FieldExpr:
		if ref, isEnum, err := c.resolveEnumVariant(locals, expr); isEnum || err != nil {
			if err != nil {
				return ConstValue{}, err
			}
			return ConstValue{Type: ref.Type, Int: ref.Ordinal}, nil
		}
		if expr.ResolvedConst != "" {
			if ident, ok := expr.Object.(*ast.IdentExpr); ok && locals != nil {
				if _, shadowed := locals.lookup(ident.Name); shadowed {
					return ConstValue{}, typeError(expr.Start, "constant initializer must be a compile-time constant expression")
				}
			}
			return c.resolveTopConst(expr.Start, expr.ResolvedConst)
		}
		return ConstValue{}, typeError(expr.Start, "constant initializer must be a compile-time constant expression")

	case *ast.UnaryExpr:
		if expr.Operator == "-" {
			if inner, ok := expr.Operand.(*ast.IntLiteral); ok && expected != nil && ast.TypeEqual(expected, ast.Int32Type) {
				if v, err := strconv.ParseInt("-"+inner.Value, 10, 32); err == nil {
					return ConstValue{Type: ast.Int32Type, Int32: int32(v)}, nil
				}
			}
			if inner, ok := expr.Operand.(*ast.FloatLiteral); ok && expected != nil && ast.TypeEqual(expected, ast.Float32Type) {
				if v, err := strconv.ParseFloat("-"+inner.Value, 32); err == nil {
					return ConstValue{Type: ast.Float32Type, Float32: float32(v)}, nil
				}
			}
		}
		if expr.Operator == "~" {
			if _, ok := expr.Operand.(*ast.IntLiteral); ok && expected != nil && ast.IsIntType(expected) {
				val, err := c.evalConstExpr(locals, expr.Operand, expected)
				if err != nil {
					return ConstValue{}, err
				}
				return evalConstUnary(expr.Start, "~", val)
			}
		}
		val, err := c.evalConstExpr(locals, expr.Operand, nil)
		if err != nil {
			return ConstValue{}, err
		}
		return evalConstUnary(expr.Start, expr.Operator, val)

	case *ast.ConvertExpr:
		if err := c.validateType(expr.Start, expr.TargetType); err != nil {
			return ConstValue{}, err
		}
		val, err := c.evalConstExpr(locals, expr.Value, nil)
		if err != nil {
			return ConstValue{}, err
		}
		if _, err := numericConversionType(expr.Start, expr.TargetType, val.Type); err != nil {
			return ConstValue{}, err
		}
		return evalConstConvert(expr.Start, expr.TargetType, val)

	case *ast.BinaryExpr:
		var left, right ConstValue
		var err error
		leftUntyped := isUntypedNumericLiteralExpr(expr.Left)
		rightUntyped := isUntypedNumericLiteralExpr(expr.Right)
		if leftUntyped && !rightUntyped {
			right, err = c.evalConstExpr(locals, expr.Right, nil)
			if err != nil {
				return ConstValue{}, err
			}
			left, err = c.evalConstExpr(locals, expr.Left, right.Type)
			if err != nil {
				return ConstValue{}, err
			}
		} else if !leftUntyped && rightUntyped {
			left, err = c.evalConstExpr(locals, expr.Left, nil)
			if err != nil {
				return ConstValue{}, err
			}
			right, err = c.evalConstExpr(locals, expr.Right, left.Type)
			if err != nil {
				return ConstValue{}, err
			}
		} else {
			left, err = c.evalConstExpr(locals, expr.Left, nil)
			if err != nil {
				return ConstValue{}, err
			}
			right, err = c.evalConstExpr(locals, expr.Right, nil)
			if err != nil {
				return ConstValue{}, err
			}
		}
		return evalConstBinary(expr.Start, expr.Operator, left, right)

	default:
		return ConstValue{}, typeError(expr.Pos(), "constant initializer must be a compile-time constant expression")
	}
}

func evalConstUnary(pos token.Position, op string, val ConstValue) (ConstValue, error) {
	if _, err := unaryType(pos, op, val.Type); err != nil {
		return ConstValue{}, err
	}
	switch op {
	case "!":
		return ConstValue{Type: ast.BoolType, Bool: !val.Bool}, nil
	case "-":
		switch {
		case ast.TypeEqual(val.Type, ast.IntType):
			if val.Int == math.MinInt64 {
				return ConstValue{}, typeError(pos, "constant integer overflow in -")
			}
			return ConstValue{Type: ast.IntType, Int: -val.Int}, nil
		case ast.TypeEqual(val.Type, ast.Int32Type):
			if val.Int32 == math.MinInt32 {
				return ConstValue{}, typeError(pos, "constant integer overflow in -")
			}
			return ConstValue{Type: ast.Int32Type, Int32: -val.Int32}, nil
		case ast.TypeEqual(val.Type, ast.FloatType):
			return ConstValue{Type: ast.FloatType, Float: -val.Float}, nil
		case ast.TypeEqual(val.Type, ast.Float32Type):
			return ConstValue{Type: ast.Float32Type, Float32: -val.Float32}, nil
		}
	case "~":
		switch {
		case ast.TypeEqual(val.Type, ast.IntType):
			return ConstValue{Type: ast.IntType, Int: ^val.Int}, nil
		case ast.TypeEqual(val.Type, ast.Int32Type):
			return ConstValue{Type: ast.Int32Type, Int32: ^val.Int32}, nil
		case ast.TypeEqual(val.Type, ast.Uint8Type):
			return ConstValue{Type: ast.Uint8Type, Uint8: ^val.Uint8}, nil
		case ast.TypeEqual(val.Type, ast.Uint32Type):
			return ConstValue{Type: ast.Uint32Type, Uint32: ^val.Uint32}, nil
		}
	}
	return ConstValue{}, typeError(pos, "unsupported constant unary operator %q", op)
}

func evalConstConvert(pos token.Position, target ast.Type, val ConstValue) (ConstValue, error) {
	if ast.TypeEqual(target, val.Type) {
		return val, nil
	}
	switch {
	case ast.TypeEqual(target, ast.FloatType):
		switch {
		case ast.TypeEqual(val.Type, ast.IntType):
			return ConstValue{Type: ast.FloatType, Float: float64(val.Int)}, nil
		case ast.TypeEqual(val.Type, ast.Int32Type):
			return ConstValue{Type: ast.FloatType, Float: float64(val.Int32)}, nil
		case ast.TypeEqual(val.Type, ast.Uint8Type):
			return ConstValue{Type: ast.FloatType, Float: float64(val.Uint8)}, nil
		case ast.TypeEqual(val.Type, ast.Uint32Type):
			return ConstValue{Type: ast.FloatType, Float: float64(val.Uint32)}, nil
		case ast.TypeEqual(val.Type, ast.Float32Type):
			return ConstValue{Type: ast.FloatType, Float: float64(val.Float32)}, nil
		}
	case ast.TypeEqual(target, ast.Float32Type):
		switch {
		case ast.TypeEqual(val.Type, ast.IntType):
			return ConstValue{Type: ast.Float32Type, Float32: float32(val.Int)}, nil
		case ast.TypeEqual(val.Type, ast.Int32Type):
			return ConstValue{Type: ast.Float32Type, Float32: float32(val.Int32)}, nil
		case ast.TypeEqual(val.Type, ast.Uint8Type):
			return ConstValue{Type: ast.Float32Type, Float32: float32(val.Uint8)}, nil
		case ast.TypeEqual(val.Type, ast.Uint32Type):
			return ConstValue{Type: ast.Float32Type, Float32: float32(val.Uint32)}, nil
		case ast.TypeEqual(val.Type, ast.FloatType):
			return ConstValue{Type: ast.Float32Type, Float32: float32(val.Float)}, nil
		}
	case ast.TypeEqual(target, ast.IntType):
		switch {
		case ast.TypeEqual(val.Type, ast.Int32Type):
			return ConstValue{Type: ast.IntType, Int: int64(val.Int32)}, nil
		case ast.TypeEqual(val.Type, ast.Uint8Type):
			return ConstValue{Type: ast.IntType, Int: int64(val.Uint8)}, nil
		case ast.TypeEqual(val.Type, ast.Uint32Type):
			return ConstValue{Type: ast.IntType, Int: int64(val.Uint32)}, nil
		case ast.TypeEqual(val.Type, ast.FloatType):
			if math.IsNaN(val.Float) || !(val.Float >= -9223372036854775808.0 && val.Float < 9223372036854775808.0) {
				return ConstValue{}, typeError(pos, "constant float-to-int conversion out of range")
			}
			return ConstValue{Type: ast.IntType, Int: int64(val.Float)}, nil
		case ast.TypeEqual(val.Type, ast.Float32Type):
			f := float64(val.Float32)
			if math.IsNaN(f) || !(val.Float32 >= -9223372036854775808.0 && val.Float32 < 9223372036854775808.0) {
				return ConstValue{}, typeError(pos, "constant float32-to-int conversion out of range")
			}
			return ConstValue{Type: ast.IntType, Int: int64(val.Float32)}, nil
		}
	case ast.TypeEqual(target, ast.Int32Type):
		switch {
		case ast.TypeEqual(val.Type, ast.IntType):
			if val.Int < math.MinInt32 || val.Int > math.MaxInt32 {
				return ConstValue{}, typeError(pos, "constant int-to-int32 conversion out of range")
			}
			return ConstValue{Type: ast.Int32Type, Int32: int32(val.Int)}, nil
		case ast.TypeEqual(val.Type, ast.Uint8Type):
			return ConstValue{Type: ast.Int32Type, Int32: int32(val.Uint8)}, nil
		case ast.TypeEqual(val.Type, ast.Uint32Type):
			if val.Uint32 > math.MaxInt32 {
				return ConstValue{}, typeError(pos, "constant uint32-to-int32 conversion out of range")
			}
			return ConstValue{Type: ast.Int32Type, Int32: int32(val.Uint32)}, nil
		case ast.TypeEqual(val.Type, ast.FloatType):
			if math.IsNaN(val.Float) || !(val.Float > -2147483649.0 && val.Float < 2147483648.0) {
				return ConstValue{}, typeError(pos, "constant float-to-int32 conversion out of range")
			}
			return ConstValue{Type: ast.Int32Type, Int32: int32(val.Float)}, nil
		case ast.TypeEqual(val.Type, ast.Float32Type):
			f := float64(val.Float32)
			if math.IsNaN(f) || !(val.Float32 >= -2147483648.0 && val.Float32 < 2147483648.0) {
				return ConstValue{}, typeError(pos, "constant float32-to-int32 conversion out of range")
			}
			return ConstValue{Type: ast.Int32Type, Int32: int32(val.Float32)}, nil
		}
	case ast.TypeEqual(target, ast.Uint8Type):
		switch {
		case ast.TypeEqual(val.Type, ast.IntType):
			if val.Int < 0 || val.Int > math.MaxUint8 {
				return ConstValue{}, typeError(pos, "constant int-to-uint8 conversion out of range")
			}
			return ConstValue{Type: ast.Uint8Type, Uint8: uint8(val.Int)}, nil
		case ast.TypeEqual(val.Type, ast.Int32Type):
			if val.Int32 < 0 || val.Int32 > math.MaxUint8 {
				return ConstValue{}, typeError(pos, "constant int32-to-uint8 conversion out of range")
			}
			return ConstValue{Type: ast.Uint8Type, Uint8: uint8(val.Int32)}, nil
		case ast.TypeEqual(val.Type, ast.Uint32Type):
			if val.Uint32 > math.MaxUint8 {
				return ConstValue{}, typeError(pos, "constant uint32-to-uint8 conversion out of range")
			}
			return ConstValue{Type: ast.Uint8Type, Uint8: uint8(val.Uint32)}, nil
		case ast.TypeEqual(val.Type, ast.FloatType):
			if math.IsNaN(val.Float) || !(val.Float >= 0.0 && val.Float < 256.0) {
				return ConstValue{}, typeError(pos, "constant float-to-uint8 conversion out of range")
			}
			return ConstValue{Type: ast.Uint8Type, Uint8: uint8(val.Float)}, nil
		case ast.TypeEqual(val.Type, ast.Float32Type):
			f := float64(val.Float32)
			if math.IsNaN(f) || !(val.Float32 >= 0.0 && val.Float32 < 256.0) {
				return ConstValue{}, typeError(pos, "constant float32-to-uint8 conversion out of range")
			}
			return ConstValue{Type: ast.Uint8Type, Uint8: uint8(val.Float32)}, nil
		}
	case ast.TypeEqual(target, ast.Uint32Type):
		switch {
		case ast.TypeEqual(val.Type, ast.IntType):
			if val.Int < 0 || val.Int > math.MaxUint32 {
				return ConstValue{}, typeError(pos, "constant int-to-uint32 conversion out of range")
			}
			return ConstValue{Type: ast.Uint32Type, Uint32: uint32(val.Int)}, nil
		case ast.TypeEqual(val.Type, ast.Int32Type):
			if val.Int32 < 0 {
				return ConstValue{}, typeError(pos, "constant int32-to-uint32 conversion out of range")
			}
			return ConstValue{Type: ast.Uint32Type, Uint32: uint32(val.Int32)}, nil
		case ast.TypeEqual(val.Type, ast.Uint8Type):
			return ConstValue{Type: ast.Uint32Type, Uint32: uint32(val.Uint8)}, nil
		case ast.TypeEqual(val.Type, ast.FloatType):
			if math.IsNaN(val.Float) || !(val.Float >= 0.0 && val.Float < 4294967296.0) {
				return ConstValue{}, typeError(pos, "constant float-to-uint32 conversion out of range")
			}
			return ConstValue{Type: ast.Uint32Type, Uint32: uint32(val.Float)}, nil
		case ast.TypeEqual(val.Type, ast.Float32Type):
			f := float64(val.Float32)
			if math.IsNaN(f) || !(val.Float32 >= 0.0 && val.Float32 < 4294967296.0) {
				return ConstValue{}, typeError(pos, "constant float32-to-uint32 conversion out of range")
			}
			return ConstValue{Type: ast.Uint32Type, Uint32: uint32(val.Float32)}, nil
		}
	}
	return ConstValue{}, typeError(pos, "cannot convert constant %s to %s", val.Type, target)
}

func evalConstBinary(pos token.Position, op string, left ConstValue, right ConstValue) (ConstValue, error) {
	if _, err := binaryType(pos, op, left.Type, right.Type); err != nil {
		return ConstValue{}, err
	}
	switch {
	case isEnumType(left.Type):
		switch op {
		case "==":
			return ConstValue{Type: ast.BoolType, Bool: left.Int == right.Int}, nil
		case "!=":
			return ConstValue{Type: ast.BoolType, Bool: left.Int != right.Int}, nil
		}
	case ast.TypeEqual(left.Type, ast.StringType):
		switch op {
		case "+":
			return ConstValue{Type: ast.StringType, String: left.String + right.String}, nil
		case "==":
			return ConstValue{Type: ast.BoolType, Bool: left.String == right.String}, nil
		case "!=":
			return ConstValue{Type: ast.BoolType, Bool: left.String != right.String}, nil
		case "in":
			return ConstValue{Type: ast.BoolType, Bool: strings.Contains(right.String, left.String)}, nil
		}
	case ast.TypeEqual(left.Type, ast.BoolType):
		switch op {
		case "&&":
			return ConstValue{Type: ast.BoolType, Bool: left.Bool && right.Bool}, nil
		case "||":
			return ConstValue{Type: ast.BoolType, Bool: left.Bool || right.Bool}, nil
		case "==":
			return ConstValue{Type: ast.BoolType, Bool: left.Bool == right.Bool}, nil
		case "!=":
			return ConstValue{Type: ast.BoolType, Bool: left.Bool != right.Bool}, nil
		}
	case ast.TypeEqual(left.Type, ast.IntType):
		return evalConstInt64Binary(pos, op, left.Int, right.Int)
	case ast.TypeEqual(left.Type, ast.Int32Type):
		return evalConstInt32Binary(pos, op, left.Int32, right.Int32)
	case ast.TypeEqual(left.Type, ast.Uint8Type):
		return evalConstUint8Binary(pos, op, left.Uint8, right.Uint8)
	case ast.TypeEqual(left.Type, ast.Uint32Type):
		return evalConstUint32Binary(pos, op, left.Uint32, right.Uint32)
	case ast.TypeEqual(left.Type, ast.FloatType):
		return evalConstFloat64Binary(pos, op, left.Float, right.Float)
	case ast.TypeEqual(left.Type, ast.Float32Type):
		return evalConstFloat32Binary(pos, op, left.Float32, right.Float32)
	}
	return ConstValue{}, typeError(pos, "unsupported constant operator %q", op)
}

func evalConstInt64Binary(pos token.Position, op string, a, b int64) (ConstValue, error) {
	switch op {
	case "+":
		if (b > 0 && a > math.MaxInt64-b) || (b < 0 && a < math.MinInt64-b) {
			return ConstValue{}, typeError(pos, "constant integer overflow in +")
		}
		return ConstValue{Type: ast.IntType, Int: a + b}, nil
	case "-":
		if (b < 0 && a > math.MaxInt64+b) || (b > 0 && a < math.MinInt64+b) {
			return ConstValue{}, typeError(pos, "constant integer overflow in -")
		}
		return ConstValue{Type: ast.IntType, Int: a - b}, nil
	case "*":
		if a == -1 && b == math.MinInt64 || b == -1 && a == math.MinInt64 {
			return ConstValue{}, typeError(pos, "constant integer overflow in *")
		}
		res := a * b
		if a != 0 && res/a != b {
			return ConstValue{}, typeError(pos, "constant integer overflow in *")
		}
		return ConstValue{Type: ast.IntType, Int: res}, nil
	case "/":
		if b == 0 {
			return ConstValue{}, typeError(pos, "constant integer division by zero")
		}
		if a == math.MinInt64 && b == -1 {
			return ConstValue{}, typeError(pos, "constant integer overflow in /")
		}
		return ConstValue{Type: ast.IntType, Int: a / b}, nil
	case "%":
		if b == 0 {
			return ConstValue{}, typeError(pos, "constant integer remainder by zero")
		}
		if a == math.MinInt64 && b == -1 {
			return ConstValue{}, typeError(pos, "constant integer overflow in %%")
		}
		return ConstValue{Type: ast.IntType, Int: a % b}, nil
	case "&":
		return ConstValue{Type: ast.IntType, Int: a & b}, nil
	case "|":
		return ConstValue{Type: ast.IntType, Int: a | b}, nil
	case "^":
		return ConstValue{Type: ast.IntType, Int: a ^ b}, nil
	case "<<":
		if b < 0 || b >= 64 {
			return ConstValue{}, typeError(pos, "constant shift count out of range")
		}
		return ConstValue{Type: ast.IntType, Int: int64(uint64(a) << uint(b))}, nil
	case ">>":
		if b < 0 || b >= 64 {
			return ConstValue{}, typeError(pos, "constant shift count out of range")
		}
		return ConstValue{Type: ast.IntType, Int: a >> uint(b)}, nil
	case "==":
		return ConstValue{Type: ast.BoolType, Bool: a == b}, nil
	case "!=":
		return ConstValue{Type: ast.BoolType, Bool: a != b}, nil
	case "<":
		return ConstValue{Type: ast.BoolType, Bool: a < b}, nil
	case "<=":
		return ConstValue{Type: ast.BoolType, Bool: a <= b}, nil
	case ">":
		return ConstValue{Type: ast.BoolType, Bool: a > b}, nil
	case ">=":
		return ConstValue{Type: ast.BoolType, Bool: a >= b}, nil
	}
	return ConstValue{}, typeError(pos, "unsupported constant operator %q", op)
}

func evalConstInt32Binary(pos token.Position, op string, a, b int32) (ConstValue, error) {
	switch op {
	case "+":
		res := int64(a) + int64(b)
		if res < math.MinInt32 || res > math.MaxInt32 {
			return ConstValue{}, typeError(pos, "constant integer overflow in +")
		}
		return ConstValue{Type: ast.Int32Type, Int32: int32(res)}, nil
	case "-":
		res := int64(a) - int64(b)
		if res < math.MinInt32 || res > math.MaxInt32 {
			return ConstValue{}, typeError(pos, "constant integer overflow in -")
		}
		return ConstValue{Type: ast.Int32Type, Int32: int32(res)}, nil
	case "*":
		res := int64(a) * int64(b)
		if res < math.MinInt32 || res > math.MaxInt32 {
			return ConstValue{}, typeError(pos, "constant integer overflow in *")
		}
		return ConstValue{Type: ast.Int32Type, Int32: int32(res)}, nil
	case "/":
		if b == 0 {
			return ConstValue{}, typeError(pos, "constant integer division by zero")
		}
		if a == math.MinInt32 && b == -1 {
			return ConstValue{}, typeError(pos, "constant integer overflow in /")
		}
		return ConstValue{Type: ast.Int32Type, Int32: a / b}, nil
	case "%":
		if b == 0 {
			return ConstValue{}, typeError(pos, "constant integer remainder by zero")
		}
		if a == math.MinInt32 && b == -1 {
			return ConstValue{}, typeError(pos, "constant integer overflow in %%")
		}
		return ConstValue{Type: ast.Int32Type, Int32: a % b}, nil
	case "&":
		return ConstValue{Type: ast.Int32Type, Int32: a & b}, nil
	case "|":
		return ConstValue{Type: ast.Int32Type, Int32: a | b}, nil
	case "^":
		return ConstValue{Type: ast.Int32Type, Int32: a ^ b}, nil
	case "<<":
		if b < 0 || b >= 32 {
			return ConstValue{}, typeError(pos, "constant shift count out of range")
		}
		return ConstValue{Type: ast.Int32Type, Int32: int32(uint32(a) << uint(b))}, nil
	case ">>":
		if b < 0 || b >= 32 {
			return ConstValue{}, typeError(pos, "constant shift count out of range")
		}
		return ConstValue{Type: ast.Int32Type, Int32: a >> uint(b)}, nil
	case "==":
		return ConstValue{Type: ast.BoolType, Bool: a == b}, nil
	case "!=":
		return ConstValue{Type: ast.BoolType, Bool: a != b}, nil
	case "<":
		return ConstValue{Type: ast.BoolType, Bool: a < b}, nil
	case "<=":
		return ConstValue{Type: ast.BoolType, Bool: a <= b}, nil
	case ">":
		return ConstValue{Type: ast.BoolType, Bool: a > b}, nil
	case ">=":
		return ConstValue{Type: ast.BoolType, Bool: a >= b}, nil
	}
	return ConstValue{}, typeError(pos, "unsupported constant operator %q", op)
}

func evalConstUint8Binary(pos token.Position, op string, a, b uint8) (ConstValue, error) {
	switch op {
	case "+":
		res := uint32(a) + uint32(b)
		if res > math.MaxUint8 {
			return ConstValue{}, typeError(pos, "constant integer overflow in +")
		}
		return ConstValue{Type: ast.Uint8Type, Uint8: uint8(res)}, nil
	case "-":
		if a < b {
			return ConstValue{}, typeError(pos, "constant integer underflow in -")
		}
		return ConstValue{Type: ast.Uint8Type, Uint8: a - b}, nil
	case "*":
		res := uint32(a) * uint32(b)
		if res > math.MaxUint8 {
			return ConstValue{}, typeError(pos, "constant integer overflow in *")
		}
		return ConstValue{Type: ast.Uint8Type, Uint8: uint8(res)}, nil
	case "/":
		if b == 0 {
			return ConstValue{}, typeError(pos, "constant integer division by zero")
		}
		return ConstValue{Type: ast.Uint8Type, Uint8: a / b}, nil
	case "%":
		if b == 0 {
			return ConstValue{}, typeError(pos, "constant integer remainder by zero")
		}
		return ConstValue{Type: ast.Uint8Type, Uint8: a % b}, nil
	case "&":
		return ConstValue{Type: ast.Uint8Type, Uint8: a & b}, nil
	case "|":
		return ConstValue{Type: ast.Uint8Type, Uint8: a | b}, nil
	case "^":
		return ConstValue{Type: ast.Uint8Type, Uint8: a ^ b}, nil
	case "<<":
		if b >= 8 {
			return ConstValue{}, typeError(pos, "constant shift count out of range")
		}
		return ConstValue{Type: ast.Uint8Type, Uint8: a << uint(b)}, nil
	case ">>":
		if b >= 8 {
			return ConstValue{}, typeError(pos, "constant shift count out of range")
		}
		return ConstValue{Type: ast.Uint8Type, Uint8: a >> uint(b)}, nil
	case "==":
		return ConstValue{Type: ast.BoolType, Bool: a == b}, nil
	case "!=":
		return ConstValue{Type: ast.BoolType, Bool: a != b}, nil
	case "<":
		return ConstValue{Type: ast.BoolType, Bool: a < b}, nil
	case "<=":
		return ConstValue{Type: ast.BoolType, Bool: a <= b}, nil
	case ">":
		return ConstValue{Type: ast.BoolType, Bool: a > b}, nil
	case ">=":
		return ConstValue{Type: ast.BoolType, Bool: a >= b}, nil
	}
	return ConstValue{}, typeError(pos, "unsupported constant operator %q", op)
}

func evalConstUint32Binary(pos token.Position, op string, a, b uint32) (ConstValue, error) {
	switch op {
	case "+":
		res := uint64(a) + uint64(b)
		if res > math.MaxUint32 {
			return ConstValue{}, typeError(pos, "constant integer overflow in +")
		}
		return ConstValue{Type: ast.Uint32Type, Uint32: uint32(res)}, nil
	case "-":
		if a < b {
			return ConstValue{}, typeError(pos, "constant integer underflow in -")
		}
		return ConstValue{Type: ast.Uint32Type, Uint32: a - b}, nil
	case "*":
		res := uint64(a) * uint64(b)
		if res > math.MaxUint32 {
			return ConstValue{}, typeError(pos, "constant integer overflow in *")
		}
		return ConstValue{Type: ast.Uint32Type, Uint32: uint32(res)}, nil
	case "/":
		if b == 0 {
			return ConstValue{}, typeError(pos, "constant integer division by zero")
		}
		return ConstValue{Type: ast.Uint32Type, Uint32: a / b}, nil
	case "%":
		if b == 0 {
			return ConstValue{}, typeError(pos, "constant integer remainder by zero")
		}
		return ConstValue{Type: ast.Uint32Type, Uint32: a % b}, nil
	case "&":
		return ConstValue{Type: ast.Uint32Type, Uint32: a & b}, nil
	case "|":
		return ConstValue{Type: ast.Uint32Type, Uint32: a | b}, nil
	case "^":
		return ConstValue{Type: ast.Uint32Type, Uint32: a ^ b}, nil
	case "<<":
		if b >= 32 {
			return ConstValue{}, typeError(pos, "constant shift count out of range")
		}
		return ConstValue{Type: ast.Uint32Type, Uint32: a << uint(b)}, nil
	case ">>":
		if b >= 32 {
			return ConstValue{}, typeError(pos, "constant shift count out of range")
		}
		return ConstValue{Type: ast.Uint32Type, Uint32: a >> uint(b)}, nil
	case "==":
		return ConstValue{Type: ast.BoolType, Bool: a == b}, nil
	case "!=":
		return ConstValue{Type: ast.BoolType, Bool: a != b}, nil
	case "<":
		return ConstValue{Type: ast.BoolType, Bool: a < b}, nil
	case "<=":
		return ConstValue{Type: ast.BoolType, Bool: a <= b}, nil
	case ">":
		return ConstValue{Type: ast.BoolType, Bool: a > b}, nil
	case ">=":
		return ConstValue{Type: ast.BoolType, Bool: a >= b}, nil
	}
	return ConstValue{}, typeError(pos, "unsupported constant operator %q", op)
}

func evalConstFloat64Binary(pos token.Position, op string, a, b float64) (ConstValue, error) {
	switch op {
	case "+":
		return ConstValue{Type: ast.FloatType, Float: a + b}, nil
	case "-":
		return ConstValue{Type: ast.FloatType, Float: a - b}, nil
	case "*":
		return ConstValue{Type: ast.FloatType, Float: a * b}, nil
	case "/":
		return ConstValue{Type: ast.FloatType, Float: a / b}, nil
	case "==":
		return ConstValue{Type: ast.BoolType, Bool: a == b}, nil
	case "!=":
		return ConstValue{Type: ast.BoolType, Bool: a != b}, nil
	case "<":
		return ConstValue{Type: ast.BoolType, Bool: a < b}, nil
	case "<=":
		return ConstValue{Type: ast.BoolType, Bool: a <= b}, nil
	case ">":
		return ConstValue{Type: ast.BoolType, Bool: a > b}, nil
	case ">=":
		return ConstValue{Type: ast.BoolType, Bool: a >= b}, nil
	}
	return ConstValue{}, typeError(pos, "unsupported constant operator %q", op)
}

func evalConstFloat32Binary(pos token.Position, op string, a, b float32) (ConstValue, error) {
	switch op {
	case "+":
		return ConstValue{Type: ast.Float32Type, Float32: a + b}, nil
	case "-":
		return ConstValue{Type: ast.Float32Type, Float32: a - b}, nil
	case "*":
		return ConstValue{Type: ast.Float32Type, Float32: a * b}, nil
	case "/":
		return ConstValue{Type: ast.Float32Type, Float32: a / b}, nil
	case "==":
		return ConstValue{Type: ast.BoolType, Bool: a == b}, nil
	case "!=":
		return ConstValue{Type: ast.BoolType, Bool: a != b}, nil
	case "<":
		return ConstValue{Type: ast.BoolType, Bool: a < b}, nil
	case "<=":
		return ConstValue{Type: ast.BoolType, Bool: a <= b}, nil
	case ">":
		return ConstValue{Type: ast.BoolType, Bool: a > b}, nil
	case ">=":
		return ConstValue{Type: ast.BoolType, Bool: a >= b}, nil
	}
	return ConstValue{}, typeError(pos, "unsupported constant operator %q", op)
}
