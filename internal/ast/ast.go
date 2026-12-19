package ast

import (
	"fmt"
	"strings"

	"github.com/claudioscheer/trux/internal/token"
)

type Program struct {
	PackageName string
	Imports     []*ImportDecl
	Consts      []*ConstDecl
	Structs     []*StructDecl
	Enums       []*EnumDecl
	Functions   []*FuncDecl
}

type ConstDecl struct {
	Pos          token.Position
	NamePos      token.Position
	Name         string
	InternalName string
	Public       bool
	Type         Type
	Value        Expression
}

func (c *ConstDecl) TargetName() string {
	if c.InternalName != "" {
		return c.InternalName
	}
	return c.Name
}

type ImportDecl struct {
	Pos  token.Position
	Path string
}

type StructField struct {
	Pos  token.Position
	Name string
	Type Type
}

type StructDecl struct {
	Pos          token.Position
	NamePos      token.Position
	Name         string
	InternalName string
	Public       bool
	Fields       []StructField
}

func (s *StructDecl) TargetName() string {
	if s.InternalName != "" {
		return s.InternalName
	}
	return s.Name
}

type EnumVariant struct {
	Pos  token.Position
	Name string
}

type EnumDecl struct {
	Pos          token.Position
	NamePos      token.Position
	Name         string
	InternalName string
	Public       bool
	Variants     []EnumVariant
}

func (e *EnumDecl) TargetName() string {
	if e.InternalName != "" {
		return e.InternalName
	}
	return e.Name
}

type Contract struct {
	Synthetic bool `json:",omitempty"`
	Pos       token.Position
	Kind      string
	Condition Expression
}

type FuncDecl struct {
	Method string `json:",omitempty"`
	TypeParams []string `json:",omitempty"`
	Contracts []Contract `json:",omitempty"`

	Pos        token.Position
	NamePos    token.Position
	Name       string
	Public     bool
	Kernel     bool
	Device     bool
	Params     []Param
	ReturnType Type
	Body       Block
}

type Param struct {
	Pos     token.Position
	Name    string
	Type    Type
	Mutable bool
}

type Type interface {
	fmt.Stringer
	typeNode()
}

type TypeParam string

func (t TypeParam) String() string { return string(t) }
func (TypeParam) typeNode() {}

type ScalarType string

const (
	IntType     ScalarType = "int"
	Int32Type   ScalarType = "int32"
	Uint8Type   ScalarType = "uint8"
	Uint32Type  ScalarType = "uint32"
	FloatType   ScalarType = "float"
	Float32Type ScalarType = "float32"
	StringType  ScalarType = "string"
	BoolType    ScalarType = "bool"
	ErrorType   ScalarType = "error"
)

func IsSignedIntType(t Type) bool {
	return TypeEqual(t, IntType) || TypeEqual(t, Int32Type)
}

func IsUnsignedIntType(t Type) bool {
	return TypeEqual(t, Uint8Type) || TypeEqual(t, Uint32Type)
}

func IsIntType(t Type) bool {
	return IsSignedIntType(t) || IsUnsignedIntType(t)
}

func IsFloatType(t Type) bool {
	return TypeEqual(t, FloatType) || TypeEqual(t, Float32Type)
}

func IsNumericType(t Type) bool {
	return IsIntType(t) || IsFloatType(t)
}

func (t ScalarType) String() string { return string(t) }

func (ScalarType) typeNode() {}

type ArrayType struct {
	Length int
	Elem   Type
}

func (t *ArrayType) String() string {
	return fmt.Sprintf("[%d]%s", t.Length, t.Elem)
}

func (*ArrayType) typeNode() {}

type SliceType struct {
	Elem Type
}

func (t *SliceType) String() string {
	return fmt.Sprintf("[]%s", t.Elem)
}

func (*SliceType) typeNode() {}

type ListType struct {
	Elem Type
}

func (t *ListType) String() string {
	return fmt.Sprintf("list[%s]", t.Elem)
}

func (*ListType) typeNode() {}

type GPUBufferType struct {
	Elem Type
}

func (t *GPUBufferType) String() string {
	return fmt.Sprintf("gpu.Buffer[%s]", t.Elem)
}

func (*GPUBufferType) typeNode() {}

type FunctionType struct {
	Params []Type
	Result Type
}

func (*FunctionType) typeNode() {}

func (t *FunctionType) String() string {
	args := (&TupleType{Types: t.Params}).String()
	return "func" + args + " " + t.Result.String()
}

type TupleType struct {
	Types []Type
}

func (t *TupleType) String() string {
	parts := make([]string, len(t.Types))
	for i, typ := range t.Types {
		parts[i] = typ.String()
	}
	return "(" + strings.Join(parts, ", ") + ")"
}

func (*TupleType) typeNode() {}

type StructType struct {
	Package      string
	Name         string
	ResolvedName string
}

func (t *StructType) String() string {
	if t.Package != "" {
		return t.Package + "." + t.Name
	}
	return t.Name
}

func (t *StructType) TargetName() string {
	if t.ResolvedName != "" {
		return t.ResolvedName
	}
	if t.Package != "" {
		return t.Package + "." + t.Name
	}
	return t.Name
}

func (*StructType) typeNode() {}

type EnumType struct {
	Package      string
	Name         string
	ResolvedName string
}

func (t *EnumType) String() string {
	if t.Package != "" {
		return t.Package + "." + t.Name
	}
	return t.Name
}

func (t *EnumType) TargetName() string {
	if t.ResolvedName != "" {
		return t.ResolvedName
	}
	if t.Package != "" {
		return t.Package + "." + t.Name
	}
	return t.Name
}

func (*EnumType) typeNode() {}

type PointerType struct {
	Elem Type
}

func (t *PointerType) String() string {
	return "*" + t.Elem.String()
}

func (*PointerType) typeNode() {}

type MapType struct {
	Key   Type
	Value Type
}

func (t *MapType) String() string {
	return fmt.Sprintf("map[%s]%s", t.Key, t.Value)
}

func (*MapType) typeNode() {}

func TypeEqual(left Type, right Type) bool {
	switch left := left.(type) {
	case ScalarType:
		right, ok := right.(ScalarType)
		return ok && left == right
	case *ArrayType:
		right, ok := right.(*ArrayType)
		return ok && left.Length == right.Length && TypeEqual(left.Elem, right.Elem)
	case *SliceType:
		right, ok := right.(*SliceType)
		return ok && TypeEqual(left.Elem, right.Elem)
	case *ListType:
		right, ok := right.(*ListType)
		return ok && TypeEqual(left.Elem, right.Elem)
	case *GPUBufferType:
		right, ok := right.(*GPUBufferType)
		return ok && TypeEqual(left.Elem, right.Elem)
	case *StructType:
		right, ok := right.(*StructType)
		return ok && left.TargetName() == right.TargetName()
	case *EnumType:
		right, ok := right.(*EnumType)
		return ok && left.TargetName() == right.TargetName()
	case *PointerType:
		right, ok := right.(*PointerType)
		return ok && TypeEqual(left.Elem, right.Elem)
	case *MapType:
		right, ok := right.(*MapType)
		return ok && TypeEqual(left.Key, right.Key) && TypeEqual(left.Value, right.Value)
	case *FunctionType:
		right, ok := right.(*FunctionType)
		return ok && TypeEqual(left.Result, right.Result) &&
			TypeEqual(&TupleType{Types: left.Params}, &TupleType{Types: right.Params})
	case *TupleType:
		right, ok := right.(*TupleType)
		if !ok || len(left.Types) != len(right.Types) {
			return false
		}
		for i := range left.Types {
			if !TypeEqual(left.Types[i], right.Types[i]) {
				return false
			}
		}
		return true
	default:
		return left == nil && right == nil
	}
}

func ElementType(typ Type) (Type, bool) {
	switch typ := typ.(type) {
	case *ArrayType:
		return typ.Elem, true
	case *SliceType:
		return typ.Elem, true
	case *ListType:
		return typ.Elem, true
	default:
		return nil, false
	}
}

type Block struct {
	Start      token.Position
	End        token.Position
	Statements []Statement
}

type Statement interface {
	Pos() token.Position
	statementNode()
}

type LetBinding struct {
	Synthetic bool `json:",omitempty"`
	Pos  token.Position
	Name string
	Type Type
}

type LetStmt struct {
	Start    token.Position
	NamePos  token.Position
	Name     string
	Type     Type
	Bindings []LetBinding
	Value    Expression
}

func (s *LetStmt) Pos() token.Position { return s.Start }

func (*LetStmt) statementNode() {}

type ConstStmt struct {
	Start   token.Position
	NamePos token.Position
	Name    string
	Type    Type
	Value   Expression
}

func (s *ConstStmt) Pos() token.Position { return s.Start }

func (*ConstStmt) statementNode() {}

type ReturnStmt struct {
	Start  token.Position
	Value  Expression
	Values []Expression
}

func (s *ReturnStmt) Pos() token.Position { return s.Start }

func (*ReturnStmt) statementNode() {}

type BreakStmt struct {
	Start token.Position
}

func (s *BreakStmt) Pos() token.Position { return s.Start }

func (*BreakStmt) statementNode() {}

type ContinueStmt struct {
	Start token.Position
}

func (s *ContinueStmt) Pos() token.Position { return s.Start }

func (*ContinueStmt) statementNode() {}

type DeferStmt struct {
	Start token.Position
	Call  *CallExpr
}

func (s *DeferStmt) Pos() token.Position { return s.Start }

func (*DeferStmt) statementNode() {}

type AssignTarget struct {
	Pos  token.Position
	Name string
}

type AssignStmt struct {
	Start    token.Position
	Name     string
	Operator string
	Targets  []AssignTarget
	Value    Expression
}

func (s *AssignStmt) Pos() token.Position { return s.Start }

func (*AssignStmt) statementNode() {}

type IndexAssignStmt struct {
	Start    token.Position
	Operator string
	Target   *IndexExpr
	Value    Expression
}

func (s *IndexAssignStmt) Pos() token.Position { return s.Start }

func (*IndexAssignStmt) statementNode() {}

type FieldAssignStmt struct {
	Start    token.Position
	Operator string
	Target   *FieldExpr
	Value    Expression
}

func (s *FieldAssignStmt) Pos() token.Position { return s.Start }

func (*FieldAssignStmt) statementNode() {}

type DerefAssignStmt struct {
	Start    token.Position
	Operator string
	Target   *UnaryExpr
	Value    Expression
}

func (s *DerefAssignStmt) Pos() token.Position { return s.Start }

func (*DerefAssignStmt) statementNode() {}

type IfStmt struct {
	Start     token.Position
	Condition Expression
	Then      Block
	Else      *Block
}

func (s *IfStmt) Pos() token.Position { return s.Start }

func (*IfStmt) statementNode() {}

type SwitchCase struct {
	Start     token.Position
	IsDefault bool
	Values    []Expression
	Body      Block
}

type SwitchStmt struct {
	Start token.Position
	Value Expression
	Cases []SwitchCase
}

func (s *SwitchStmt) Pos() token.Position { return s.Start }

func (*SwitchStmt) statementNode() {}

type ForStmt struct {
	Contracts []Contract `json:",omitempty"`
	Start     token.Position
	Init      Statement
	Condition Expression
	Post      Statement
	Body      Block
}

func (s *ForStmt) Pos() token.Position { return s.Start }

func (*ForStmt) statementNode() {}

type ForRangeStmt struct {
	Start    token.Position
	Bindings []LetBinding
	Iterable Expression
	Body     Block
}

func (s *ForRangeStmt) Pos() token.Position { return s.Start }

func (*ForRangeStmt) statementNode() {}

type ExprStmt struct {
	Expr Expression
}

func (s *ExprStmt) Pos() token.Position { return s.Expr.Pos() }

func (*ExprStmt) statementNode() {}

type Expression interface {
	Pos() token.Position
	expressionNode()
}

type IdentExpr struct {
	Start         token.Position
	Package       string
	Name          string
	ResolvedConst string
}

func (e *IdentExpr) SourceName() string {
	if e.Package != "" {
		return e.Package + "." + e.Name
	}
	return e.Name
}

func (e *IdentExpr) Pos() token.Position { return e.Start }

func (*IdentExpr) expressionNode() {}

type IntLiteral struct {
	Start token.Position
	Value string
}

func (e *IntLiteral) Pos() token.Position { return e.Start }

func (*IntLiteral) expressionNode() {}

type FloatLiteral struct {
	Start token.Position
	Value string
}

func (e *FloatLiteral) Pos() token.Position { return e.Start }

func (*FloatLiteral) expressionNode() {}

type StringLiteral struct {
	Start token.Position
	Value string
}

func (e *StringLiteral) Pos() token.Position { return e.Start }

func (*StringLiteral) expressionNode() {}

type BoolLiteral struct {
	Start token.Position
	Value bool
}

func (e *BoolLiteral) Pos() token.Position { return e.Start }

func (*BoolLiteral) expressionNode() {}

type NilLiteral struct {
	Start token.Position
}

func (e *NilLiteral) Pos() token.Position { return e.Start }

func (*NilLiteral) expressionNode() {}

type ArrayLiteral struct {
	Start    token.Position
	Type     Type
	Elements []Expression
}

func (e *ArrayLiteral) Pos() token.Position { return e.Start }

func (*ArrayLiteral) expressionNode() {}

type ListLiteral struct {
	Start    token.Position
	Type     Type
	Elements []Expression
}

func (e *ListLiteral) Pos() token.Position { return e.Start }

func (*ListLiteral) expressionNode() {}

type MakeExpr struct {
	Start token.Position
	Type  Type
	Len   Expression
}

func (e *MakeExpr) Pos() token.Position { return e.Start }

func (*MakeExpr) expressionNode() {}

type NewExpr struct {
	Start    token.Position
	ElemType Type
}

func (e *NewExpr) Pos() token.Position { return e.Start }

func (*NewExpr) expressionNode() {}

type StructFieldInit struct {
	Pos   token.Position
	Name  string
	Value Expression
}

type StructLiteral struct {
	Start  token.Position
	Type   *StructType
	Fields []StructFieldInit
}

func (e *StructLiteral) Pos() token.Position { return e.Start }

func (*StructLiteral) expressionNode() {}

type MapEntry struct {
	Pos   token.Position
	Key   Expression
	Value Expression
}

type MapLiteral struct {
	Start   token.Position
	Type    *MapType
	Entries []MapEntry
}

func (e *MapLiteral) Pos() token.Position { return e.Start }

func (*MapLiteral) expressionNode() {}

type FieldExpr struct {
	Start         token.Position
	Object        Expression
	Field         string
	ResolvedIdent string
	ResolvedConst string
	ResolvedEnum  string
}

func (e *FieldExpr) Pos() token.Position { return e.Start }

func (*FieldExpr) expressionNode() {}

type CallExpr struct {
	MethodTargets []string `json:",omitempty"`
	TypeArgs []Type `json:",omitempty"`
	Start          token.Position
	Package        string
	Callee         string
	ResolvedCallee string
	Stdlib         bool
	Args           []Expression
}

func (e *CallExpr) Pos() token.Position { return e.Start }

func (*CallExpr) expressionNode() {}

func (e *CallExpr) SourceName() string {
	if e.Package == "" {
		return e.Callee
	}

	return e.Package + "." + e.Callee
}

func (e *CallExpr) TargetName() string {
	if e.ResolvedCallee != "" {
		return e.ResolvedCallee
	}

	return e.Callee
}

type ConvertExpr struct {
	Start      token.Position
	TargetType Type
	Value      Expression
}

func (e *ConvertExpr) Pos() token.Position { return e.Start }

func (*ConvertExpr) expressionNode() {}

type UnaryExpr struct {
	Start    token.Position
	Operator string
	Operand  Expression
}

func (e *UnaryExpr) Pos() token.Position { return e.Start }

func (*UnaryExpr) expressionNode() {}

type BinaryExpr struct {
	Start    token.Position
	Left     Expression
	Operator string
	Right    Expression
}

func (e *BinaryExpr) Pos() token.Position { return e.Start }

func (*BinaryExpr) expressionNode() {}

type IndexExpr struct {
	Start      token.Position
	Collection Expression
	Index      Expression
}

func (e *IndexExpr) Pos() token.Position { return e.Start }

func (*IndexExpr) expressionNode() {}

type SliceExpr struct {
	Start      token.Position
	Collection Expression
	StartIndex Expression
	EndIndex   Expression
}

func (e *SliceExpr) Pos() token.Position { return e.Start }

func (*SliceExpr) expressionNode() {}

// A test succeeds exactly when it reaches its implicit return without
// failing an assertion. The harness gives that return a fixed zero status.
func TestPostcondition(pos token.Position) []Contract {
	return []Contract{{Synthetic: true, Pos: pos, Kind: "ensures", Condition: &BinaryExpr{Start: pos, Operator: "==", Left: &IdentExpr{Start: pos, Name: "result"}, Right: &IntLiteral{Start: pos, Value: "0"}}}}
}
