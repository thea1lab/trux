package ir

import (
	"fmt"
	"maps"
	"math"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/stdlib"
	"github.com/claudioscheer/trux/internal/token"
	"github.com/claudioscheer/trux/internal/types"
)

type Program struct {
	Callers map[string][]string `json:"-"`
	Callbacks map[string]*ast.FunctionType `json:",omitempty"`
	NativeHeaders []string `json:",omitempty"`
	GPUFunctions map[string]bool `json:",omitempty"`
	PackageName  string
	Functions    []*Func
	Kernels      []*Func
	Devices      []*Func
	Structs      map[string]types.StructSig
	Enums        map[string]types.EnumSig
	UsesGPULibrary bool
	UsesHTTP     bool
	UsesSQLite   bool
	UsesJSON     bool
	UsesJWT      bool
	UsesNet      bool
	UsesEnv      bool
	UsesArgs     bool
	UsedTypes    []ast.Type
}

// Built-in GPU operations may run without user-declared kernels.
func (p *Program) UsesCUDA() bool {
	return len(p.Kernels) > 0 || p.UsesGPULibrary
}

type Contract struct {
	Pos       token.Position
	Kind      string
	Condition Expr
}

type Func struct {
	HasCallbackCall bool `json:"-"`
	Contracts    []Contract          `json:",omitempty"`
	Independent  bool                `json:",omitempty"`
	RowStride    string              `json:",omitempty"`
	AccessProofs []KernelAccessProof `json:",omitempty"`
	TrackReason  string              `json:",omitempty"`
	BufferWrites map[string]bool     `json:",omitempty"`
	Memory       *FuncMemoryPlan     `json:"memory,omitempty"`
	Name         string
	Pos          token.Position
	Kernel       bool
	Device       bool
	Cooperative  bool
	Injected     int
	Params       []Param
	ReturnType   ast.Type
	Body         []Stmt
}

type Param struct {
	Name    string
	Type    ast.Type
	Mutable bool
}

type Stmt interface {
	stmtNode()
}

// A BlockLocal is shared by a nested declaration and all its uses. Taking
// its address anywhere in the block changes storage from the declaration
// onward, including uses before the first &. Function locals and parameters
// already live until return.
type BlockLocal struct {
	Offset       int
	AddressTaken bool
}

type LetBinding struct {
	Local *BlockLocal `json:",omitempty"`
	Pos   token.Position
	Name  string
	Type  ast.Type
}

type LetStmt struct {
	Local    *BlockLocal `json:",omitempty"`
	Name     string
	Pos      token.Position
	Type     ast.Type
	Bindings []LetBinding
	Value    Expr
}

func (*LetStmt) stmtNode() {}

type ReturnStmt struct {
	TupleCopies []bool `json:",omitempty"`
	Pos         token.Position
	Value       Expr
	Values      []Expr
}

func (*ReturnStmt) stmtNode() {}

type AssignTarget struct {
	Local *BlockLocal `json:",omitempty"`
	Pos   token.Position
	Name  string
}

type AssignStmt struct {
	Local    *BlockLocal `json:",omitempty"`
	Name     string
	Operator string `json:",omitempty"`
	Pos      token.Position
	Targets  []AssignTarget
	Value    Expr
}

func (*AssignStmt) stmtNode() {}

type IndexAssignStmt struct {
	Target   *IndexExpr
	Operator string `json:",omitempty"`
	Pos      token.Position
	Value    Expr
}

func (*IndexAssignStmt) stmtNode() {}

type FieldAssignStmt struct {
	Target   *FieldExpr
	Operator string `json:",omitempty"`
	Pos      token.Position
	Value    Expr
}

func (*FieldAssignStmt) stmtNode() {}

type DerefAssignStmt struct {
	Target   Expr
	Operator string `json:",omitempty"`
	Pos      token.Position
	Value    Expr
}

func (*DerefAssignStmt) stmtNode() {}

type DeleteStmt struct {
	Map     Expr
	Key     Expr
	Pos     token.Position
	MapType ast.Type
	KeyType ast.Type
}

func (*DeleteStmt) stmtNode() {}

type IfStmt struct {
	Pos       token.Position
	Condition Expr
	Then      []Stmt
	Else      []Stmt
}

func (*IfStmt) stmtNode() {}

type SwitchCase struct {
	Pos       token.Position
	IsDefault bool
	Values    []Expr
	Body      []Stmt
}

type SwitchStmt struct {
	Pos   token.Position
	Value Expr
	Cases []SwitchCase
}

func (*SwitchStmt) stmtNode() {}

type ForStmt struct {
	Contracts []Contract `json:",omitempty"`
	Pos       token.Position
	Init      Stmt
	Condition Expr
	Post      Stmt
	Body      []Stmt
}

func (*ForStmt) stmtNode() {}

type ForRangeStmt struct {
	Pos      token.Position
	Bindings []LetBinding
	Iterable Expr
	Body     []Stmt
}

func (*ForRangeStmt) stmtNode() {}

type BreakStmt struct {
	Pos token.Position
}

func (*BreakStmt) stmtNode() {}

type ContinueStmt struct {
	Pos token.Position
}

func (*ContinueStmt) stmtNode() {}

type DeferStmt struct {
	Pos    token.Position
	Args   []Expr
	Action Stmt
}

func (*DeferStmt) stmtNode() {}

type PrintStmt struct {
	Args  []Expr
	Pos   token.Position
	Types []ast.Type
}

func (*PrintStmt) stmtNode() {}

type AssertStmt struct {
	Condition Expr
	Message   Expr
	Pos       token.Position
}

func (*AssertStmt) stmtNode() {}

type AppendStmt struct {
	List     Expr
	Pos      token.Position
	Value    Expr
	ListType ast.Type
	ElemType ast.Type
}

func (*AppendStmt) stmtNode() {}

type ReserveStmt struct {
	List     Expr
	Capacity Expr
	Pos      token.Position
	ListType ast.Type
}

func (*ReserveStmt) stmtNode() {}

type WriteFileStmt struct {
	Pos      token.Position
	Path     Expr
	Contents Expr
}

func (*WriteFileStmt) stmtNode() {}

type WriteCSVStmt struct {
	Pos     token.Position
	Path    Expr
	Cells   Expr
	Columns Expr
}

func (*WriteCSVStmt) stmtNode() {}

type WritePPMStmt struct {
	Pos    token.Position
	Path   Expr
	Pixels Expr
	Width  Expr
	Height Expr
}

func (*WritePPMStmt) stmtNode() {}

type GPUCopyStmt struct {
	Kind   types.GPUCallKind
	Pos    token.Position
	First  Expr
	Second Expr
}

func (*GPUCopyStmt) stmtNode() {}

type GPUFreeStmt struct {
	Pos    token.Position
	Buffer Expr
}

func (*GPUFreeStmt) stmtNode() {}

type GPUAtomicStmt struct {
	Pos token.Position
	Kind types.GPUCallKind
	Buffer, Index, Value Expr
}

func (*GPUAtomicStmt) stmtNode() {}

type GPUSharedStmt struct {
	Pos  token.Position
	Name string
	Type *ast.ArrayType
}

func (*GPUSharedStmt) stmtNode() {}

type GPUBarrierStmt struct {
	Pos token.Position
}

func (*GPUBarrierStmt) stmtNode() {}

type GPUStreamStmt struct {
	Pos token.Position
	Kind types.GPUCallKind
	Name string
}

func (*GPUStreamStmt) stmtNode() {}

type GPUSyncStmt struct {
	Pos token.Position
}

func (*GPUSyncStmt) stmtNode() {}

type GPUMountStmt struct {
	Pos  token.Position
	Path Expr
}

func (*GPUMountStmt) stmtNode() {}

type GPUWorkspaceStmt struct {
	Pos   token.Position
	Kind  types.GPUCallKind
	Name  Expr
	Count Expr
}

func (*GPUWorkspaceStmt) stmtNode() {}

type GPUFinishStmt struct {
	Pos         token.Position
	Request     Expr
	HandlerName string
}

func (*GPUFinishStmt) stmtNode() {}

type GPULaunchStmt struct {
	Pos        token.Position
	KernelName string
	Axes       int
	Dims       []Expr
	Args       []Expr
}

func (*GPULaunchStmt) stmtNode() {}

type TimeSleepStmt struct {
	Pos    token.Position
	Millis Expr
}

func (*TimeSleepStmt) stmtNode() {}

type HTTPServeStmt struct {
	Pos     token.Position
	Host    Expr
	Port    Expr
	Workers Expr
}

func (*HTTPServeStmt) stmtNode() {}

type HTTPListenStmt struct {
	Pos  token.Position
	Port Expr
}

func (*HTTPListenStmt) stmtNode() {}

type HTTPUseStmt struct {
	Pos         token.Position
	Prefix      Expr
	HandlerName string
}

func (*HTTPUseStmt) stmtNode() {}

type HTTPRouteStmt struct {
	Pos         token.Position
	Method      Expr
	Path        Expr
	HandlerName string
}

func (*HTTPRouteStmt) stmtNode() {}

type HTTPNotFoundStmt struct {
	Pos         token.Position
	HandlerName string
}

func (*HTTPNotFoundStmt) stmtNode() {}

type HTTPSetStmt struct {
	Pos     token.Position
	Request Expr
	Key     Expr
	Val     Expr
}

func (*HTTPSetStmt) stmtNode() {}

type HTTPSetHeaderStmt struct {
	Pos     token.Position
	Request Expr
	Name    Expr
	Val     Expr
}

func (*HTTPSetHeaderStmt) stmtNode() {}

type HTTPTextStmt struct {
	Pos     token.Position
	Request Expr
	Status  Expr
	Body    Expr
}

func (*HTTPTextStmt) stmtNode() {}

type HTTPJSONStmt struct {
	Pos     token.Position
	Request Expr
	Status  Expr
	Body    Expr
}

func (*HTTPJSONStmt) stmtNode() {}

type HTTPStatusStmt struct {
	Pos     token.Position
	Request Expr
	Status  Expr
}

func (*HTTPStatusStmt) stmtNode() {}

type HTTPRespondStmt struct {
	Pos         token.Position
	Request     Expr
	Status      Expr
	ContentType Expr
	Body        Expr
}

func (*HTTPRespondStmt) stmtNode() {}

type ExprStmt struct {
	Pos  token.Position
	Expr Expr
}

func (*ExprStmt) stmtNode() {}

type Expr interface {
	Type() ast.Type
	Ownership() types.Origin
	exprNode()
}

type IdentExpr struct {
	Local  *BlockLocal `json:",omitempty"`
	Name   string
	Typ    ast.Type
	Origin types.Origin
}

func (e *IdentExpr) Type() ast.Type { return e.Typ }

func (e *IdentExpr) Ownership() types.Origin { return e.Origin }

func (*IdentExpr) exprNode() {}

type DeferArgExpr struct {
	DeferID int `json:",omitempty"`
	Index   int
	Typ     ast.Type
	Origin  types.Origin
}

func (e *DeferArgExpr) Type() ast.Type { return e.Typ }

func (e *DeferArgExpr) Ownership() types.Origin { return e.Origin }

func (*DeferArgExpr) exprNode() {}

type IntLiteral struct {
	Value  string
	Typ    ast.Type
	Origin types.Origin
}

func (e *IntLiteral) Type() ast.Type { return e.Typ }

func (e *IntLiteral) Ownership() types.Origin { return e.Origin }

func (*IntLiteral) exprNode() {}

type FloatLiteral struct {
	Value  string
	Typ    ast.Type
	Origin types.Origin
}

func (e *FloatLiteral) Type() ast.Type { return e.Typ }

func (e *FloatLiteral) Ownership() types.Origin { return e.Origin }

func (*FloatLiteral) exprNode() {}

type StringLiteral struct {
	Value  string
	Typ    ast.Type
	Origin types.Origin
}

func (e *StringLiteral) Type() ast.Type { return e.Typ }

func (e *StringLiteral) Ownership() types.Origin { return e.Origin }

func (*StringLiteral) exprNode() {}

type BoolLiteral struct {
	Value  bool
	Typ    ast.Type
	Origin types.Origin
}

func (e *BoolLiteral) Type() ast.Type { return e.Typ }

func (e *BoolLiteral) Ownership() types.Origin { return e.Origin }

func (*BoolLiteral) exprNode() {}

type EnumLiteral struct {
	EnumName string
	Variant  string
	Ordinal  int64
	Typ      *ast.EnumType
	Origin   types.Origin
}

func (e *EnumLiteral) Type() ast.Type { return e.Typ }

func (e *EnumLiteral) Ownership() types.Origin { return e.Origin }

func (*EnumLiteral) exprNode() {}

type NilLiteral struct {
	Typ    ast.Type
	Origin types.Origin
}

func (e *NilLiteral) Type() ast.Type { return e.Typ }

func (e *NilLiteral) Ownership() types.Origin { return e.Origin }

func (*NilLiteral) exprNode() {}

type ArrayLiteral struct {
	Elements []Expr
	Typ      ast.Type
	Origin   types.Origin
}

func (e *ArrayLiteral) Type() ast.Type { return e.Typ }

func (e *ArrayLiteral) Ownership() types.Origin { return e.Origin }

func (*ArrayLiteral) exprNode() {}

type ListLiteral struct {
	Elements []Expr
	Typ      ast.Type
	Origin   types.Origin
}

func (e *ListLiteral) Type() ast.Type { return e.Typ }

func (e *ListLiteral) Ownership() types.Origin { return e.Origin }

func (*ListLiteral) exprNode() {}

type StructFieldInit struct {
	Name  string
	Value Expr
}

type StructLiteral struct {
	Fields []StructFieldInit
	Typ    ast.Type
	Origin types.Origin
}

func (e *StructLiteral) Type() ast.Type { return e.Typ }

func (e *StructLiteral) Ownership() types.Origin { return e.Origin }

func (*StructLiteral) exprNode() {}

type MapEntry struct {
	Key   Expr
	Value Expr
}

type MapLiteral struct {
	Entries []MapEntry
	Typ     ast.Type
	Origin  types.Origin
}

func (e *MapLiteral) Type() ast.Type { return e.Typ }

func (e *MapLiteral) Ownership() types.Origin { return e.Origin }

func (*MapLiteral) exprNode() {}

type NewExpr struct {
	ElemType ast.Type
	Typ      ast.Type
	Origin   types.Origin
}

func (e *NewExpr) Type() ast.Type { return e.Typ }

func (e *NewExpr) Ownership() types.Origin { return e.Origin }

func (*NewExpr) exprNode() {}

type FieldExpr struct {
	Object Expr
	Field  string
	Pos    token.Position
	Typ    ast.Type
	Origin types.Origin
}

func (e *FieldExpr) Type() ast.Type { return e.Typ }

func (e *FieldExpr) Ownership() types.Origin { return e.Origin }

func (*FieldExpr) exprNode() {}

type MapLookupExpr struct {
	Map     Expr
	Key     Expr
	MapType *ast.MapType
	Typ     ast.Type
	Origin  types.Origin
}

func (e *MapLookupExpr) Type() ast.Type { return e.Typ }

func (e *MapLookupExpr) Ownership() types.Origin { return e.Origin }

func (*MapLookupExpr) exprNode() {}

type KeysExpr struct {
	Map     Expr
	MapType *ast.MapType
	Typ     ast.Type
	Origin  types.Origin
}

func (e *KeysExpr) Type() ast.Type { return e.Typ }

func (e *KeysExpr) Ownership() types.Origin { return e.Origin }

func (*KeysExpr) exprNode() {}

type ValuesExpr struct {
	Map     Expr
	MapType *ast.MapType
	Typ     ast.Type
	Origin  types.Origin
}

func (e *ValuesExpr) Type() ast.Type { return e.Typ }

func (e *ValuesExpr) Ownership() types.Origin { return e.Origin }

func (*ValuesExpr) exprNode() {}

type MakeExpr struct {
	Len    Expr
	Typ    ast.Type
	Origin types.Origin
}

func (e *MakeExpr) Type() ast.Type { return e.Typ }

func (e *MakeExpr) Ownership() types.Origin { return e.Origin }

func (*MakeExpr) exprNode() {}

type FunctionRef struct {
	Name string
	Typ  *ast.FunctionType
}

func (e *FunctionRef) Type() ast.Type         { return e.Typ }
func (*FunctionRef) Ownership() types.Origin { return types.OriginOwned }
func (*FunctionRef) exprNode()               {}

type CallExpr struct {
	Callback   Expr `json:",omitempty"`
	Callee     string
	ReturnType ast.Type
	Args       []Expr
	Origin     types.Origin
}

func (e *CallExpr) Type() ast.Type { return e.ReturnType }

func (e *CallExpr) Ownership() types.Origin { return e.Origin }

func (*CallExpr) exprNode() {}

type CloneExpr struct {
	Value  Expr
	Typ    ast.Type
	Origin types.Origin
}

func (e *CloneExpr) Type() ast.Type { return e.Typ }

func (e *CloneExpr) Ownership() types.Origin { return e.Origin }

func (*CloneExpr) exprNode() {}

type ReadLineExpr struct {
	Typ    ast.Type
	Origin types.Origin
}

func (e *ReadLineExpr) Type() ast.Type { return e.Typ }

func (e *ReadLineExpr) Ownership() types.Origin { return e.Origin }

func (*ReadLineExpr) exprNode() {}

type ReadIntExpr struct {
	Checked bool
	Typ     ast.Type
	Origin  types.Origin
}

func (e *ReadIntExpr) Type() ast.Type { return e.Typ }

func (e *ReadIntExpr) Ownership() types.Origin { return e.Origin }

func (*ReadIntExpr) exprNode() {}

type ReadFloatExpr struct {
	Typ    ast.Type
	Origin types.Origin
}

func (e *ReadFloatExpr) Type() ast.Type { return e.Typ }

func (e *ReadFloatExpr) Ownership() types.Origin { return e.Origin }

func (*ReadFloatExpr) exprNode() {}

type ReadBoolExpr struct {
	Typ    ast.Type
	Origin types.Origin
}

func (e *ReadBoolExpr) Type() ast.Type { return e.Typ }

func (e *ReadBoolExpr) Ownership() types.Origin { return e.Origin }

func (*ReadBoolExpr) exprNode() {}

type ReadFileExpr struct {
	Path   Expr
	Typ    ast.Type
	Origin types.Origin
}

func (e *ReadFileExpr) Type() ast.Type { return e.Typ }

func (e *ReadFileExpr) Ownership() types.Origin { return e.Origin }

func (*ReadFileExpr) exprNode() {}

type ErrorsNewExpr struct {
	Message Expr
	Typ     ast.Type
	Origin  types.Origin
}

func (e *ErrorsNewExpr) Type() ast.Type { return e.Typ }

func (e *ErrorsNewExpr) Ownership() types.Origin { return e.Origin }

func (*ErrorsNewExpr) exprNode() {}

type ErrorsMessageExpr struct {
	Err    Expr
	Typ    ast.Type
	Origin types.Origin
}

func (e *ErrorsMessageExpr) Type() ast.Type { return e.Typ }

func (e *ErrorsMessageExpr) Ownership() types.Origin { return e.Origin }

func (*ErrorsMessageExpr) exprNode() {}

type ReadCSVExpr struct {
	Path    Expr
	Columns Expr
	Typ     ast.Type
	Origin  types.Origin
}

func (e *ReadCSVExpr) Type() ast.Type { return e.Typ }

func (e *ReadCSVExpr) Ownership() types.Origin { return e.Origin }

func (*ReadCSVExpr) exprNode() {}

type WriteFileExpr struct {
	Path     Expr
	Contents Expr
	Typ      ast.Type
	Origin   types.Origin
}

func (e *WriteFileExpr) Type() ast.Type { return e.Typ }

func (e *WriteFileExpr) Ownership() types.Origin { return e.Origin }

func (*WriteFileExpr) exprNode() {}

type CreateDirExpr struct {
	Path   Expr
	Typ    ast.Type
	Origin types.Origin
}

func (e *CreateDirExpr) Type() ast.Type { return e.Typ }

func (e *CreateDirExpr) Ownership() types.Origin { return e.Origin }

func (*CreateDirExpr) exprNode() {}

type RemoveExpr struct {
	Path   Expr
	Typ    ast.Type
	Origin types.Origin
}

func (e *RemoveExpr) Type() ast.Type { return e.Typ }

func (e *RemoveExpr) Ownership() types.Origin { return e.Origin }

func (*RemoveExpr) exprNode() {}

type ReadDirExpr struct {
	Path   Expr
	Typ    ast.Type
	Origin types.Origin
}

func (e *ReadDirExpr) Type() ast.Type { return e.Typ }

func (e *ReadDirExpr) Ownership() types.Origin { return e.Origin }

func (*ReadDirExpr) exprNode() {}

type EnvExpr struct {
	Typ    ast.Type
	Origin types.Origin
}

func (e *EnvExpr) Type() ast.Type { return e.Typ }

func (e *EnvExpr) Ownership() types.Origin { return e.Origin }

func (*EnvExpr) exprNode() {}

type PathQueryExpr struct {
	Kind   types.IOCallKind
	Path   Expr
	Typ    ast.Type
	Origin types.Origin
}

func (e *PathQueryExpr) Type() ast.Type { return e.Typ }

func (e *PathQueryExpr) Ownership() types.Origin { return e.Origin }

func (*PathQueryExpr) exprNode() {}

type WriteCSVExpr struct {
	Path    Expr
	Cells   Expr
	Columns Expr
	Typ     ast.Type
	Origin  types.Origin
}

func (e *WriteCSVExpr) Type() ast.Type { return e.Typ }

func (e *WriteCSVExpr) Ownership() types.Origin { return e.Origin }

func (*WriteCSVExpr) exprNode() {}

type WritePPMExpr struct {
	Path   Expr
	Pixels Expr
	Width  Expr
	Height Expr
	Typ    ast.Type
	Origin types.Origin
}

func (e *WritePPMExpr) Type() ast.Type { return e.Typ }

func (e *WritePPMExpr) Ownership() types.Origin { return e.Origin }

func (*WritePPMExpr) exprNode() {}

type ImageDimensionExpr struct {
	Kind   types.IOCallKind
	Path   Expr
	Typ    ast.Type
	Origin types.Origin
}

func (e *ImageDimensionExpr) Type() ast.Type { return e.Typ }

func (e *ImageDimensionExpr) Ownership() types.Origin { return e.Origin }

func (*ImageDimensionExpr) exprNode() {}

type SQLiteCallExpr struct {
	Kind   types.SQLiteCallKind
	Args   []Expr
	Typ    ast.Type
	Origin types.Origin
}

func (e *SQLiteCallExpr) Type() ast.Type { return e.Typ }

func (e *SQLiteCallExpr) Ownership() types.Origin { return e.Origin }

func (*SQLiteCallExpr) exprNode() {}

type JSONCallExpr struct {
	Kind   types.JSONCallKind
	Args   []Expr
	Typ    ast.Type
	Origin types.Origin
}

func (e *JSONCallExpr) Type() ast.Type { return e.Typ }

func (e *JSONCallExpr) Ownership() types.Origin { return e.Origin }

func (*JSONCallExpr) exprNode() {}

type JWTCallExpr struct {
	Kind   types.JWTCallKind
	Args   []Expr
	Typ    ast.Type
	Origin types.Origin
}

func (e *JWTCallExpr) Type() ast.Type { return e.Typ }

func (e *JWTCallExpr) Ownership() types.Origin { return e.Origin }

func (*JWTCallExpr) exprNode() {}

type StringsCallExpr struct {
	Kind   types.StringsCallKind
	Args   []Expr
	Typ    ast.Type
	Origin types.Origin
}

func (e *StringsCallExpr) Type() ast.Type { return e.Typ }

func (e *StringsCallExpr) Ownership() types.Origin { return e.Origin }

func (*StringsCallExpr) exprNode() {}

type StrconvCallExpr struct {
	Kind   types.StrconvCallKind
	Args   []Expr
	Typ    ast.Type
	Origin types.Origin
}

func (e *StrconvCallExpr) Type() ast.Type { return e.Typ }

func (e *StrconvCallExpr) Ownership() types.Origin { return e.Origin }

func (*StrconvCallExpr) exprNode() {}

type FmtCallExpr struct {
	Kind     types.FmtCallKind
	Args     []Expr
	ArgTypes []ast.Type
	Typ      ast.Type
	Origin   types.Origin
}

func (e *FmtCallExpr) Type() ast.Type { return e.Typ }

func (e *FmtCallExpr) Ownership() types.Origin { return e.Origin }

func (*FmtCallExpr) exprNode() {}

type OSCallExpr struct {
	Kind   types.OSCallKind
	Args   []Expr
	Typ    ast.Type
	Origin types.Origin
}

func (e *OSCallExpr) Type() ast.Type { return e.Typ }

func (e *OSCallExpr) Ownership() types.Origin { return e.Origin }

func (*OSCallExpr) exprNode() {}

type BytesCallExpr struct {
	Kind   types.BytesCallKind
	Args   []Expr
	Typ    ast.Type
	Origin types.Origin
}

func (e *BytesCallExpr) Type() ast.Type { return e.Typ }

func (e *BytesCallExpr) Ownership() types.Origin { return e.Origin }

func (*BytesCallExpr) exprNode() {}

type SortCallExpr struct {
	Kind   types.SortCallKind
	Args   []Expr
	Typ    ast.Type
	Origin types.Origin
}

func (e *SortCallExpr) Type() ast.Type { return e.Typ }

func (e *SortCallExpr) Ownership() types.Origin { return e.Origin }

func (*SortCallExpr) exprNode() {}

type RandCallExpr struct {
	Kind   types.RandCallKind
	Args   []Expr
	Typ    ast.Type
	Origin types.Origin
}

func (e *RandCallExpr) Type() ast.Type { return e.Typ }

func (e *RandCallExpr) Ownership() types.Origin { return e.Origin }

func (*RandCallExpr) exprNode() {}

type TestingCallExpr struct {
	Kind      types.TestingCallKind
	ValueType ast.Type
	Args      []Expr
	Pos       token.Position
	Typ       ast.Type
	Origin    types.Origin
}

func (e *TestingCallExpr) Type() ast.Type { return e.Typ }

func (e *TestingCallExpr) Ownership() types.Origin { return e.Origin }

func (*TestingCallExpr) exprNode() {}

type NetCallExpr struct {
	Kind   types.NetCallKind
	Args   []Expr
	Typ    ast.Type
	Origin types.Origin
}

func (e *NetCallExpr) Type() ast.Type { return e.Typ }

func (e *NetCallExpr) Ownership() types.Origin { return e.Origin }

func (*NetCallExpr) exprNode() {}

type ReadPPMExpr struct {
	Width, Height Expr `json:",omitempty"`
	Path          Expr
	Typ           ast.Type
	Origin        types.Origin
}

func (e *ReadPPMExpr) Type() ast.Type { return e.Typ }

func (e *ReadPPMExpr) Ownership() types.Origin { return e.Origin }

func (*ReadPPMExpr) exprNode() {}

type GPUAllocExpr struct {
	Len    Expr
	Typ    ast.Type
	Origin types.Origin
}

func (e *GPUAllocExpr) Type() ast.Type { return e.Typ }

func (e *GPUAllocExpr) Ownership() types.Origin { return e.Origin }

func (*GPUAllocExpr) exprNode() {}

type GPUCopyCountExpr struct {
	Kind types.GPUCallKind
}

func (*GPUCopyCountExpr) Type() ast.Type { return ast.IntType }
func (*GPUCopyCountExpr) Ownership() types.Origin { return types.OriginOwned }
func (*GPUCopyCountExpr) exprNode() {}

type GPUElapsedExpr struct {
	Start, End string
}

func (*GPUElapsedExpr) Type() ast.Type { return ast.IntType }
func (*GPUElapsedExpr) Ownership() types.Origin { return types.OriginOwned }
func (*GPUElapsedExpr) exprNode() {}

type FFICallExpr struct {
	Symbol string
	Args []Expr
	Typ ast.Type
}

func (e *FFICallExpr) Type() ast.Type { return e.Typ }
func (*FFICallExpr) Ownership() types.Origin { return types.OriginFrameOwned }
func (*FFICallExpr) exprNode() {}

type TensorExpr struct {
	Op string
	Args []Expr
	Typ ast.Type
}

func (e *TensorExpr) Type() ast.Type { return e.Typ }
func (*TensorExpr) Ownership() types.Origin { return types.OriginOwned }
func (*TensorExpr) exprNode() {}

type GPUViewExpr struct {
	Buffer, Start, End Expr
}

func (e *GPUViewExpr) Type() ast.Type { return e.Buffer.Type() }
func (e *GPUViewExpr) Ownership() types.Origin { return types.OriginOwned }
func (*GPUViewExpr) exprNode() {}

type GPUReduceExpr struct {
	Kind   types.GPUCallKind
	Buffer Expr
	Typ    ast.Type
}

func (e *GPUReduceExpr) Type() ast.Type { return e.Typ }
func (e *GPUReduceExpr) Ownership() types.Origin { return types.OriginOwned }
func (*GPUReduceExpr) exprNode() {}

type GPUFromExpr struct {
	Host   Expr
	Typ    ast.Type
	Origin types.Origin
}

func (e *GPUFromExpr) Type() ast.Type { return e.Typ }

func (e *GPUFromExpr) Ownership() types.Origin { return e.Origin }

func (*GPUFromExpr) exprNode() {}

type GPUCoordExpr struct {
	Kind   types.GPUCallKind
	Typ    ast.Type
	Origin types.Origin
}

func (e *GPUCoordExpr) Type() ast.Type { return e.Typ }

func (e *GPUCoordExpr) Ownership() types.Origin { return e.Origin }

func (*GPUCoordExpr) exprNode() {}

type GPUNameExpr struct {
	Layouts [][]TensorSpec `json:",omitempty"`
	Kind    types.GPUCallKind
	Name    Expr
	Axis    Expr
	Typ     ast.Type
	Origin  types.Origin
}

func (e *GPUNameExpr) Type() ast.Type { return e.Typ }

func (e *GPUNameExpr) Ownership() types.Origin { return e.Origin }

func (*GPUNameExpr) exprNode() {}

type GPUExpExpr struct {
	Arg    Expr
	Typ    ast.Type
	Origin types.Origin
}

func (e *GPUExpExpr) Type() ast.Type { return e.Typ }

func (e *GPUExpExpr) Ownership() types.Origin { return e.Origin }

func (*GPUExpExpr) exprNode() {}

type GPUSqrtExpr struct {
	Arg    Expr
	Typ    ast.Type
	Origin types.Origin
}

func (e *GPUSqrtExpr) Type() ast.Type { return e.Typ }

func (e *GPUSqrtExpr) Ownership() types.Origin { return e.Origin }

func (*GPUSqrtExpr) exprNode() {}

type MathCallExpr struct {
	Kind   types.MathCallKind
	Arg    Expr
	Typ    ast.Type
	Origin types.Origin
}

func (e *MathCallExpr) Type() ast.Type { return e.Typ }

func (e *MathCallExpr) Ownership() types.Origin { return e.Origin }

func (*MathCallExpr) exprNode() {}

type TimeNowExpr struct {
	Kind   types.IOCallKind
	Typ    ast.Type
	Origin types.Origin
}

func (e *TimeNowExpr) Type() ast.Type { return e.Typ }

func (e *TimeNowExpr) Ownership() types.Origin { return e.Origin }

func (*TimeNowExpr) exprNode() {}

type HTTPRequestStringExpr struct {
	Kind    types.HTTPCallKind
	Request Expr
	Name    Expr
	Typ     ast.Type
	Origin  types.Origin
}

func (e *HTTPRequestStringExpr) Type() ast.Type { return e.Typ }

func (e *HTTPRequestStringExpr) Ownership() types.Origin { return e.Origin }

func (*HTTPRequestStringExpr) exprNode() {}

type ConvertExpr struct {
	TargetType ast.Type
	Value      Expr
	Pos        token.Position
	Origin     types.Origin
}

func (e *ConvertExpr) Type() ast.Type { return e.TargetType }

func (e *ConvertExpr) Ownership() types.Origin { return e.Origin }

func (*ConvertExpr) exprNode() {}

type UnaryExpr struct {
	Operator string
	Operand  Expr
	Pos      token.Position
	Typ      ast.Type
	Origin   types.Origin
}

func (e *UnaryExpr) Type() ast.Type { return e.Typ }

func (e *UnaryExpr) Ownership() types.Origin { return e.Origin }

func (*UnaryExpr) exprNode() {}

type BinaryExpr struct {
	Left     Expr
	Operator string
	Right    Expr
	Typ      ast.Type
	Origin   types.Origin
}

func (e *BinaryExpr) Type() ast.Type { return e.Typ }

func (e *BinaryExpr) Ownership() types.Origin { return e.Origin }

func (*BinaryExpr) exprNode() {}

type LenExpr struct {
	Value  Expr
	Typ    ast.Type
	Origin types.Origin
}

func (e *LenExpr) Type() ast.Type { return e.Typ }

func (e *LenExpr) Ownership() types.Origin { return e.Origin }

func (*LenExpr) exprNode() {}

type CapExpr struct {
	Value  Expr
	Typ    ast.Type
	Origin types.Origin
}

func (e *CapExpr) Type() ast.Type { return e.Typ }

func (e *CapExpr) Ownership() types.Origin { return e.Origin }

func (*CapExpr) exprNode() {}

type ListRemoveExpr struct {
	Pos      token.Position
	List     Expr
	Index    Expr
	ListType ast.Type
	Typ      ast.Type
	Origin   types.Origin
}

func (e *ListRemoveExpr) Type() ast.Type { return e.Typ }

func (e *ListRemoveExpr) Ownership() types.Origin { return e.Origin }

func (*ListRemoveExpr) exprNode() {}

type PopExpr struct {
	Pos      token.Position
	List     Expr
	ListType ast.Type
	Typ      ast.Type
	Origin   types.Origin
}

func (e *PopExpr) Type() ast.Type { return e.Typ }

func (e *PopExpr) Ownership() types.Origin { return e.Origin }

func (*PopExpr) exprNode() {}

type IndexExpr struct {
	RowCovered bool `json:",omitempty"`
	Pos        token.Position
	Collection Expr
	Index      Expr
	Typ        ast.Type
	Origin     types.Origin
}

func (e *IndexExpr) Type() ast.Type { return e.Typ }

func (e *IndexExpr) Ownership() types.Origin { return e.Origin }

func (*IndexExpr) exprNode() {}

type SliceExpr struct {
	Collection Expr
	Start      Expr
	End        Expr
	Typ        ast.Type
	Origin     types.Origin
}

func (e *SliceExpr) Type() ast.Type { return e.Typ }

func (e *SliceExpr) Ownership() types.Origin { return e.Origin }

func (*SliceExpr) exprNode() {}

func Build(program *ast.Program, info *types.Info) (*Program, error) {
	builder := builder{info: info, used: &usedTypes{info: info, seen: map[string]bool{}}}
	out, err := builder.buildProgram(program)
	if err != nil {
		return nil, err
	}
	if out.UsesSQLite {
		builder.used.note(stdlib.SQLiteDBType)
		builder.used.note(stdlib.SQLiteStmtType)
		builder.used.note(stdlib.SQLiteRowListType)
		builder.used.note(&ast.TupleType{Types: []ast.Type{stdlib.SQLiteDBType, ast.ErrorType}})
		builder.used.note(&ast.TupleType{Types: []ast.Type{stdlib.SQLiteStmtType, ast.ErrorType}})
		builder.used.note(&ast.TupleType{Types: []ast.Type{ast.BoolType, ast.ErrorType}})
		builder.used.note(&ast.TupleType{Types: []ast.Type{stdlib.SQLiteRowListType, ast.ErrorType}})
	}
	if out.UsesJSON {
		builder.used.note(stdlib.JSONDocType)
		builder.used.note(stdlib.JSONValType)
		builder.used.note(stdlib.JSONMutDocType)
		builder.used.note(stdlib.JSONMutValType)
		builder.used.note(stdlib.JSONMapType)
		builder.used.note(&ast.TupleType{Types: []ast.Type{stdlib.JSONDocType, ast.ErrorType}})
		builder.used.note(&ast.TupleType{Types: []ast.Type{stdlib.JSONMapType, ast.ErrorType}})
	}
	if out.UsesJWT {
		builder.used.note(stdlib.JWTClaimsType)
		builder.used.note(&ast.TupleType{Types: []ast.Type{ast.StringType, ast.ErrorType}})
		builder.used.note(&ast.TupleType{Types: []ast.Type{stdlib.JWTClaimsType, ast.ErrorType}})
	}
	if out.UsesNet {
		builder.used.note(stdlib.NetConnType)
		builder.used.note(stdlib.NetListenerType)
		builder.used.note(stdlib.NetUdpConnType)
		builder.used.note(stdlib.NetResponseType)
		builder.used.note(stdlib.NetHeadersMapType)
		builder.used.note(&ast.TupleType{Types: []ast.Type{stdlib.NetConnType, ast.ErrorType}})
		builder.used.note(&ast.TupleType{Types: []ast.Type{stdlib.NetListenerType, ast.ErrorType}})
		builder.used.note(&ast.TupleType{Types: []ast.Type{stdlib.NetUdpConnType, ast.ErrorType}})
		builder.used.note(&ast.TupleType{Types: []ast.Type{stdlib.NetResponseType, ast.ErrorType}})
	}
	if out.UsesEnv {
		builder.used.note(&ast.MapType{Key: ast.StringType, Value: ast.StringType})
	}
	out.UsedTypes = builder.used.list
	AnalyzeMemory(out)
	return out, nil
}

type usedTypes struct {
	info *types.Info
	list []ast.Type
	seen map[string]bool
}

func canonicalTypeKey(typ ast.Type) string {
	switch t := typ.(type) {
	case ast.ScalarType:
		return string(t)
	case *ast.StructType:
		return "struct:" + t.TargetName()
	case *ast.EnumType:
		return "enum:" + t.TargetName()
	case *ast.PointerType:
		return "*" + canonicalTypeKey(t.Elem)
	case *ast.ArrayType:
		return fmt.Sprintf("[%d]%s", t.Length, canonicalTypeKey(t.Elem))
	case *ast.SliceType:
		return "[]" + canonicalTypeKey(t.Elem)
	case *ast.ListType:
		return "list[" + canonicalTypeKey(t.Elem) + "]"
	case *ast.MapType:
		return "map[" + canonicalTypeKey(t.Key) + "]" + canonicalTypeKey(t.Value)
	case *ast.GPUBufferType:
		return "gpu.Buffer[" + canonicalTypeKey(t.Elem) + "]"
	case *ast.TupleType:
		var parts []string
		for _, elem := range t.Types {
			parts = append(parts, canonicalTypeKey(elem))
		}
		return "(" + strings.Join(parts, ", ") + ")"
	default:
		return typ.String()
	}
}

func (u *usedTypes) note(typ ast.Type) {
	if u == nil || typ == nil {
		return
	}
	key := canonicalTypeKey(typ)
	if u.seen[key] {
		return
	}
	u.seen[key] = true
	switch t := typ.(type) {
	case *ast.ArrayType:
		u.note(t.Elem)
	case *ast.SliceType:
		u.note(t.Elem)
	case *ast.ListType:
		u.note(t.Elem)
	case *ast.MapType:
		u.note(t.Key)
		u.note(t.Value)
	case *ast.PointerType:
		u.note(t.Elem)
	case *ast.GPUBufferType:
		u.note(t.Elem)
	case *ast.TupleType:
		for _, elem := range t.Types {
			u.note(elem)
		}
	case *ast.StructType:
		if u.info != nil {
			if sig, ok := u.info.Structs[t.TargetName()]; ok {
				for _, field := range sig.Fields {
					u.note(field.Type)
				}
			}
		}
	}
	u.list = append(u.list, typ)
}

type builder struct {
	nativeHeaders *[]string
	locals        map[string]*BlockLocal
	accesses      *kernelAccesses
	kernelLoop    *ForStmt
	bufferWrites  map[string]bool
	current       string
	callers       map[string][]string
	callbacks     map[string]*ast.FunctionType
	seenCallbacks map[*ast.FunctionType]bool
	gpu           map[string]bool
	info          *types.Info
	used          *usedTypes
}

func (b builder) buildProgram(program *ast.Program) (*Program, error) {
	structs := make(map[string]types.StructSig, len(b.info.Structs))
	for k, v := range b.info.Structs {
		structs[k] = v
	}
	enums := make(map[string]types.EnumSig, len(b.info.Enums))
	for k, v := range b.info.Enums {
		enums[k] = v
	}
	out := &Program{PackageName: program.PackageName, Structs: structs, Enums: enums, UsesHTTP: len(b.info.HTTPCalls) > 0, UsesSQLite: b.info.UsesSQLite, UsesJSON: b.info.UsesJSON, UsesJWT: b.info.UsesJWT, UsesNet: b.info.UsesNet, UsesEnv: b.info.UsesEnv, UsesArgs: b.info.UsesArgs}
	// Record calls while lowering every expression. A separate traversal of
	// selected statement types can miss a GPU helper nested in an argument.
	out.Callers = make(map[string][]string)
	b.callers = out.Callers
	b.nativeHeaders = &out.NativeHeaders
	out.Callbacks = make(map[string]*ast.FunctionType)
	for ref, name := range b.info.FunctionRefs {
		out.Callbacks[name] = b.info.ExprTypes[ref].(*ast.FunctionType)
	}
	b.callbacks = out.Callbacks
	out.UsesGPULibrary = b.info.UsesGPULibrary
	if out.UsesHTTP && (len(b.info.Kernels) > 0 || out.UsesGPULibrary) {
		b.gpu = make(map[string]bool)
	}
	for _, fn := range program.Functions {
		irFn, err := b.buildFunc(fn)
		if err != nil {
			return nil, err
		}
		if fn.Device {
			out.Devices = append(out.Devices, irFn)
		} else if fn.Kernel {
			out.Kernels = append(out.Kernels, irFn)
		} else {
			out.Functions = append(out.Functions, irFn)
		}
	}

	// Mark each caller once, including mutually recursive handlers.
	var queue []string
	for name := range b.gpu {
		queue = append(queue, name)
	}
	for len(queue) > 0 {
		callee := queue[0]
		queue = queue[1:]
		for _, caller := range b.callers[callee] {
			if !b.gpu[caller] {
				b.gpu[caller] = true
				queue = append(queue, caller)
			}
		}
	}
	out.GPUFunctions = b.gpu
	return out, nil
}

// Lowering visits one function at a time, so duplicate edges are adjacent.
func (b builder) recordCall(name string) {
	callers := b.callers[name]
	if len(callers) == 0 || callers[len(callers)-1] != b.current {
		b.callers[name] = append(callers, b.current)
	}
}

func (b builder) buildFunc(fn *ast.FuncDecl) (*Func, error) {
	b.current = fn.Name
	if len(b.callbacks) != 0 {
		b.seenCallbacks = make(map[*ast.FunctionType]bool)
	}
	b.used.note(fn.ReturnType)
	out := &Func{
		Name:       fn.Name,
		Pos:        fn.Pos,
		Kernel:     fn.Kernel,
		Device:     fn.Device,
		Injected:   b.info.KernelAxes[fn.Name],
		ReturnType: fn.ReturnType,
	}
	if fn.Kernel {
		out.BufferWrites = make(map[string]bool)
		b.bufferWrites = out.BufferWrites
	}
	for _, param := range fn.Params {
		b.used.note(param.Type)
		out.Params = append(out.Params, Param{Name: param.Name, Type: param.Type, Mutable: param.Mutable})
	}
	if fn.Kernel {
		b.accesses = newKernelAccesses(out)
	}
	for _, clause := range fn.Contracts {
		cond, err := b.buildExpr(clause.Condition)
		if err != nil {
			return nil, err
		}
		out.Contracts = append(out.Contracts, Contract{clause.Pos, clause.Kind, cond})
	}
	for _, stmt := range fn.Body.Statements {
		irStmt, err := b.buildStmt(stmt)
		if err != nil {
			return nil, err
		}
		if irStmt != nil {
			out.Body = append(out.Body, irStmt)
		}
	}

	if fn.Kernel {
		if err := checkBlockProtocol(out, b.accesses.changed); err != nil {
			return nil, err
		}
		b.accesses.analyze(out)
	}
	out.HasCallbackCall = len(b.seenCallbacks) != 0
	return out, nil
}

// The builder has value receivers, so entering a scope only replaces the
// local name map for that block. Outer declarations remain shared.
func (b builder) nestedLocals() map[string]*BlockLocal {
	if b.locals == nil {
		return make(map[string]*BlockLocal)
	}
	return maps.Clone(b.locals)
}

func (b builder) declare(name string, pos token.Position) *BlockLocal {
	if b.locals == nil || name == "_" || name == "" {
		return nil
	}
	local := &BlockLocal{Offset: pos.Offset}
	b.locals[name] = local
	return local
}

func markAddressTaken(operand Expr) {
	// Fields of a value struct live inside the containing local. Following
	// a pointer or indexing a collection reaches separate storage.
	for {
		switch v := operand.(type) {
		case *IdentExpr:
			if v.Local != nil {
				v.Local.AddressTaken = true
			}
			return
		case *FieldExpr:
			if _, ok := v.Object.Type().(*ast.PointerType); ok {
				return
			}
			operand = v.Object
		default:
			return
		}
	}
}

func (b builder) buildStmt(stmt ast.Statement) (Stmt, error) {
	switch stmt := stmt.(type) {
	case *ast.ConstStmt:
		return nil, nil
	case *ast.LetStmt:
		if call, ok := stmt.Value.(*ast.CallExpr); ok && b.info.GPUCalls[call].Kind == types.GPUCallShared {
			return &GPUSharedStmt{Pos: stmt.Pos(), Name: stmt.Name, Type: stmt.Type.(*ast.ArrayType)}, nil
		}
		for _, binding := range stmt.Bindings {
			if binding.Type != nil {
				b.used.note(binding.Type)
			}
		}
		if stmt.Type != nil {
			b.used.note(stmt.Type)
		}
		value, err := b.buildExpr(stmt.Value)
		if err != nil {
			return nil, err
		}
		if b.accesses != nil {
			if len(stmt.Bindings) > 1 {
				for _, binding := range stmt.Bindings {
					b.accesses.changed[binding.Name] = true
				}
			} else {
				b.accesses.define(stmt.Name, value)
			}
		}
		stmtType := stmt.Type
		if stmtType == nil && len(stmt.Bindings) <= 1 && stmt.Name != "_" {
			stmtType = value.Type()
			b.used.note(stmtType)
		}
		tuple, isTuple := value.Type().(*ast.TupleType)
		var bindings []LetBinding
		for i, binding := range stmt.Bindings {
			bType := binding.Type
			if bType == nil {
				if isTuple && i < len(tuple.Types) {
					bType = tuple.Types[i]
				} else if len(stmt.Bindings) == 1 && binding.Name != "_" {
					bType = stmtType
				}
			}
			if bType != nil {
				b.used.note(bType)
			}
			bindings = append(bindings, LetBinding{
				Local: b.declare(binding.Name, binding.Pos),
				Pos:   binding.Pos,
				Name:  binding.Name,
				Type:  bType,
			})
		}
		return &LetStmt{
			Local:    b.locals[stmt.Name],
			Name:     stmt.Name,
			Pos:      stmt.Start,
			Type:     stmtType,
			Bindings: bindings,
			Value:    value,
		}, nil
	case *ast.ReturnStmt:
		astValues := stmt.Values
		if len(astValues) == 0 && stmt.Value != nil {
			astValues = []ast.Expression{stmt.Value}
		}
		values, err := b.buildExprs(astValues)
		if err != nil {
			return nil, err
		}
		var first Expr
		if len(values) > 0 {
			first = values[0]
		}
		return &ReturnStmt{Pos: stmt.Pos(), Value: first, Values: values, TupleCopies: b.info.TupleCopies[stmt]}, nil
	case *ast.AssignStmt:
		if b.accesses != nil {
			b.accesses.changed[stmt.Name] = true
			for _, target := range stmt.Targets {
				b.accesses.changed[target.Name] = true
			}
		}
		value, err := b.buildExpr(stmt.Value)
		if err != nil {
			return nil, err
		}
		var targets []AssignTarget
		for _, t := range stmt.Targets {
			targets = append(targets, AssignTarget{
				Local: b.locals[t.Name],
				Pos:   t.Pos,
				Name:  t.Name,
			})
		}
		return &AssignStmt{
			Local:    b.locals[stmt.Name],
			Name:     stmt.Name,
			Operator: stmt.Operator,
			Pos:      stmt.Start,
			Targets:  targets,
			Value:    value,
		}, nil
	case *ast.IndexAssignStmt:
		if _, global := b.info.ExprTypes[stmt.Target.Collection].(*ast.GPUBufferType); global && b.bufferWrites != nil {
			// Kernels have no local buffer aliases or calls to other kernels.
			ident, ok := stmt.Target.Collection.(*ast.IdentExpr)
			if !ok {
				return nil, fmt.Errorf("unsupported kernel buffer target %T", stmt.Target.Collection)
			}
			b.bufferWrites[ident.Name] = true
		}
		target, err := b.buildExpr(stmt.Target)
		if err != nil {
			return nil, err
		}
		value, err := b.buildExpr(stmt.Value)
		if err != nil {
			return nil, err
		}
		return &IndexAssignStmt{Target: target.(*IndexExpr), Operator: stmt.Operator, Pos: stmt.Pos(), Value: value}, nil
	case *ast.FieldAssignStmt:
		target, err := b.buildExpr(stmt.Target)
		if err != nil {
			return nil, err
		}
		value, err := b.buildExpr(stmt.Value)
		if err != nil {
			return nil, err
		}
		return &FieldAssignStmt{Target: target.(*FieldExpr), Operator: stmt.Operator, Pos: stmt.Pos(), Value: value}, nil
	case *ast.DerefAssignStmt:
		target, err := b.buildExpr(stmt.Target.Operand)
		if err != nil {
			return nil, err
		}
		value, err := b.buildExpr(stmt.Value)
		if err != nil {
			return nil, err
		}
		return &DerefAssignStmt{Target: target, Operator: stmt.Operator, Pos: stmt.Pos(), Value: value}, nil
	case *ast.IfStmt:
		condition, err := b.buildExpr(stmt.Condition)
		if err != nil {
			return nil, err
		}
		thenStmts, err := b.buildStmts(stmt.Then.Statements)
		if err != nil {
			return nil, err
		}
		var elseStmts []Stmt
		if stmt.Else != nil {
			elseStmts, err = b.buildStmts(stmt.Else.Statements)
			if err != nil {
				return nil, err
			}
		}
		return &IfStmt{Pos: stmt.Pos(), Condition: condition, Then: thenStmts, Else: elseStmts}, nil
	case *ast.SwitchStmt:
		value, err := b.buildExpr(stmt.Value)
		if err != nil {
			return nil, err
		}
		cases := make([]SwitchCase, 0, len(stmt.Cases))
		for _, sc := range stmt.Cases {
			var vals []Expr
			if !sc.IsDefault {
				vals, err = b.buildExprs(sc.Values)
				if err != nil {
					return nil, err
				}
			}
			body, err := b.buildStmts(sc.Body.Statements)
			if err != nil {
				return nil, err
			}
			cases = append(cases, SwitchCase{
				Pos:       sc.Start,
				IsDefault: sc.IsDefault,
				Values:    vals,
				Body:      body,
			})
		}
		return &SwitchStmt{Pos: stmt.Pos(), Value: value, Cases: cases}, nil
	case *ast.ForStmt:
		b.locals = b.nestedLocals()
		var init Stmt
		if stmt.Init != nil {
			var err error
			init, err = b.buildStmt(stmt.Init)
			if err != nil {
				return nil, err
			}
		}
		var condition Expr
		if stmt.Condition != nil {
			var err error
			condition, err = b.buildExpr(stmt.Condition)
			if err != nil {
				return nil, err
			}
		}
		loop := &ForStmt{Pos: stmt.Pos(), Init: init, Condition: condition}
		inner := b
		inner.kernelLoop = loop
		body, err := inner.buildStmts(stmt.Body.Statements)
		if err != nil {
			return nil, err
		}
		var post Stmt
		if stmt.Post != nil {
			post, err = b.buildStmt(stmt.Post)
			if err != nil {
				return nil, err
			}
		}
		var contracts []Contract
		for _, cl := range stmt.Contracts {
			cond, err := b.buildExpr(cl.Condition)
			if err != nil {
				return nil, err
			}
			contracts = append(contracts, Contract{cl.Pos, cl.Kind, cond})
		}
		loop.Contracts, loop.Post, loop.Body = contracts, post, body
		return loop, nil
	case *ast.ForRangeStmt:
		iterable, err := b.buildExpr(stmt.Iterable)
		if err != nil {
			return nil, err
		}
		if mt, isMap := iterable.Type().(*ast.MapType); isMap {
			b.used.note(&ast.ListType{Elem: mt.Key})
		}
		b.locals = b.nestedLocals()
		resolvedTypes := b.info.RangeTypes[stmt]
		bindings := make([]LetBinding, 0, len(stmt.Bindings))
		for i, binding := range stmt.Bindings {
			bType := binding.Type
			if bType == nil && i < len(resolvedTypes) {
				bType = resolvedTypes[i]
			}
			if bType != nil {
				b.used.note(bType)
			}
			if b.accesses != nil && binding.Name != "_" {
				b.accesses.changed[binding.Name] = true
			}
			bindings = append(bindings, LetBinding{
				Local: b.declare(binding.Name, binding.Pos),
				Pos:   binding.Pos,
				Name:  binding.Name,
				Type:  bType,
			})
		}
		body, err := b.buildStmts(stmt.Body.Statements)
		if err != nil {
			return nil, err
		}
		return &ForRangeStmt{Pos: stmt.Pos(), Bindings: bindings, Iterable: iterable, Body: body}, nil
	case *ast.BreakStmt:
		return &BreakStmt{Pos: stmt.Pos()}, nil
	case *ast.ContinueStmt:
		return &ContinueStmt{Pos: stmt.Pos()}, nil
	case *ast.DeferStmt:
		action, err := b.buildStmt(&ast.ExprStmt{Expr: stmt.Call})
		if err != nil {
			return nil, err
		}
		args, err := extractDeferArgs(action)
		if err != nil {
			return nil, err
		}
		return &DeferStmt{Pos: stmt.Pos(), Args: args, Action: action}, nil
	case *ast.ExprStmt:
		if call, ok := stmt.Expr.(*ast.CallExpr); ok {
			if _, ok := b.info.AssertCalls[call]; ok {
				args, err := b.buildExprs(call.Args)
				if err != nil {
					return nil, err
				}
				return &AssertStmt{Condition: args[0], Message: args[1], Pos: call.Start}, nil
			}
			if printTypes, ok := b.info.PrintCalls[call]; ok {
				args, err := b.buildExprs(call.Args)
				if err != nil {
					return nil, err
				}
				return &PrintStmt{Args: args, Pos: stmt.Pos(), Types: printTypes}, nil
			}
			if appendSig, ok := b.info.AppendCalls[call]; ok {
				args, err := b.buildExprs(call.Args)
				if err != nil {
					return nil, err
				}
				return &AppendStmt{List: args[0], Pos: stmt.Pos(), Value: args[1], ListType: appendSig.ListType, ElemType: appendSig.ElemType}, nil
			}
			if reserveSig, ok := b.info.ReserveCalls[call]; ok {
				args, err := b.buildExprs(call.Args)
				if err != nil {
					return nil, err
				}
				return &ReserveStmt{List: args[0], Capacity: args[1], Pos: stmt.Pos(), ListType: reserveSig}, nil
			}
			if deleteSig, ok := b.info.DeleteCalls[call]; ok {
				args, err := b.buildExprs(call.Args)
				if err != nil {
					return nil, err
				}
				return &DeleteStmt{Map: args[0], Key: args[1], Pos: stmt.Pos(), MapType: deleteSig, KeyType: deleteSig.Key}, nil
			}
			if ioSig, ok := b.info.IOCalls[call]; ok {
				switch ioSig.Kind {
				case types.IOCallWriteFile:
					args, err := b.buildExprs(call.Args)
					if err != nil {
						return nil, err
					}
					return &WriteFileStmt{Pos: stmt.Pos(), Path: args[0], Contents: args[1]}, nil
				case types.IOCallWriteCSV:
					args, err := b.buildExprs(call.Args)
					if err != nil {
						return nil, err
					}
					return &WriteCSVStmt{Pos: stmt.Pos(), Path: args[0], Cells: args[1], Columns: args[2]}, nil
				case types.IOCallWritePPM:
					args, err := b.buildExprs(call.Args)
					if err != nil {
						return nil, err
					}
					return &WritePPMStmt{Pos: stmt.Pos(), Path: args[0], Pixels: args[1], Width: args[2], Height: args[3]}, nil
				case types.IOCallTimeSleepMillis:
					args, err := b.buildExprs(call.Args)
					if err != nil {
						return nil, err
					}
					return &TimeSleepStmt{Pos: stmt.Pos(), Millis: args[0]}, nil
				}
			}
			if httpSig, ok := b.info.HTTPCalls[call]; ok {
				switch httpSig.Kind {
				case types.HTTPCallListen:
					arg, err := b.buildExpr(call.Args[0])
					if err != nil {
						return nil, err
					}
					return &HTTPListenStmt{Pos: stmt.Pos(), Port: arg}, nil
				case types.HTTPCallServe:
					args, err := b.buildExprs(call.Args)
					if err != nil {
						return nil, err
					}
					return &HTTPServeStmt{Pos: stmt.Pos(), Host: args[0], Port: args[1], Workers: args[2]}, nil
				case types.HTTPCallUse:
					return &HTTPUseStmt{Pos: stmt.Pos(), HandlerName: httpSig.HandlerName}, nil
				case types.HTTPCallUseAt:
					prefix, err := b.buildExpr(call.Args[0])
					if err != nil {
						return nil, err
					}
					return &HTTPUseStmt{Pos: stmt.Pos(), Prefix: prefix, HandlerName: httpSig.HandlerName}, nil
				case types.HTTPCallGet, types.HTTPCallPost, types.HTTPCallPut, types.HTTPCallDelete, types.HTTPCallPatch:
					path, err := b.buildExpr(call.Args[0])
					if err != nil {
						return nil, err
					}
					method := &StringLiteral{Value: strings.ToUpper(string(httpSig.Kind))}
					return &HTTPRouteStmt{Pos: stmt.Pos(), Method: method, Path: path, HandlerName: httpSig.HandlerName}, nil
				case types.HTTPCallRoute:
					method, err := b.buildExpr(call.Args[0])
					if err != nil {
						return nil, err
					}
					path, err := b.buildExpr(call.Args[1])
					if err != nil {
						return nil, err
					}
					return &HTTPRouteStmt{Pos: stmt.Pos(), Method: method, Path: path, HandlerName: httpSig.HandlerName}, nil
				case types.HTTPCallNotFound:
					return &HTTPNotFoundStmt{Pos: stmt.Pos(), HandlerName: httpSig.HandlerName}, nil
				case types.HTTPCallSet:
					args, err := b.buildExprs(call.Args)
					if err != nil {
						return nil, err
					}
					return &HTTPSetStmt{Pos: stmt.Pos(), Request: args[0], Key: args[1], Val: args[2]}, nil
				case types.HTTPCallSetHeader:
					args, err := b.buildExprs(call.Args)
					if err != nil {
						return nil, err
					}
					return &HTTPSetHeaderStmt{Pos: stmt.Pos(), Request: args[0], Name: args[1], Val: args[2]}, nil
				case types.HTTPCallText:
					args, err := b.buildExprs(call.Args)
					if err != nil {
						return nil, err
					}
					return &HTTPTextStmt{Pos: stmt.Pos(), Request: args[0], Status: args[1], Body: args[2]}, nil
				case types.HTTPCallJSON:
					args, err := b.buildExprs(call.Args)
					if err != nil {
						return nil, err
					}
					return &HTTPJSONStmt{Pos: stmt.Pos(), Request: args[0], Status: args[1], Body: args[2]}, nil
				case types.HTTPCallStatus:
					args, err := b.buildExprs(call.Args)
					if err != nil {
						return nil, err
					}
					return &HTTPStatusStmt{Pos: stmt.Pos(), Request: args[0], Status: args[1]}, nil
				case types.HTTPCallRespond:
					args, err := b.buildExprs(call.Args)
					if err != nil {
						return nil, err
					}
					return &HTTPRespondStmt{Pos: stmt.Pos(), Request: args[0], Status: args[1], ContentType: args[2], Body: args[3]}, nil
				}
			}
			if gpuSig, ok := b.info.GPUCalls[call]; ok {
				if b.gpu != nil {
					b.gpu[b.current] = true
				}
				if gpuSig.Kind == types.GPUCallLaunch || gpuSig.Kind == types.GPUCallLaunch1D || gpuSig.Kind == types.GPUCallLaunch2D {
					dimCount := 6
					axes := 0
					switch gpuSig.Kind {
					case types.GPUCallLaunch1D:
						dimCount = 1
						axes = 1
					case types.GPUCallLaunch2D:
						dimCount = 2
						axes = 2
					}
					dims, err := b.buildExprs(call.Args[1 : 1+dimCount])
					if err != nil {
						return nil, err
					}
					kernelArgs, err := b.buildExprs(call.Args[1+dimCount:])
					if err != nil {
						return nil, err
					}
					return &GPULaunchStmt{Pos: stmt.Pos(), KernelName: gpuSig.KernelName, Axes: axes, Dims: dims, Args: kernelArgs}, nil
				}
				if gpuSig.Kind == types.GPUCallFinish {
					request, err := b.buildExpr(call.Args[0])
					if err != nil {
						return nil, err
					}
					return &GPUFinishStmt{Pos: stmt.Pos(), Request: request, HandlerName: gpuSig.HandlerName}, nil
				}
				args, err := b.buildExprs(call.Args)
				if err != nil {
					return nil, err
				}
				switch gpuSig.Kind {
				case types.GPUCallCopyToDevice, types.GPUCallCopyToHost:
					return &GPUCopyStmt{Kind: gpuSig.Kind, Pos: stmt.Pos(), First: args[0], Second: args[1]}, nil
				case types.GPUCallAtomicAdd, types.GPUCallAtomicMin, types.GPUCallAtomicMax:
					b.bufferWrites[args[0].(*IdentExpr).Name] = true
					b.accesses.atomic = true
					return &GPUAtomicStmt{Pos: stmt.Pos(), Kind: gpuSig.Kind, Buffer: args[0], Index: args[1], Value: args[2]}, nil
				case types.GPUCallBarrier:
					return &GPUBarrierStmt{Pos: stmt.Pos()}, nil
				case types.GPUCallFree:
					return &GPUFreeStmt{Pos: stmt.Pos(), Buffer: args[0]}, nil
				case types.GPUCallUseStream, types.GPUCallRecord, types.GPUCallWait:
					return &GPUStreamStmt{Pos: stmt.Pos(), Kind: gpuSig.Kind, Name: args[0].(*StringLiteral).Value}, nil
				case types.GPUCallSync:
					return &GPUSyncStmt{Pos: stmt.Pos()}, nil
				case types.GPUCallMount:
					return &GPUMountStmt{Pos: stmt.Pos(), Path: args[0]}, nil
				case types.GPUCallWorkspaceFloat, types.GPUCallWorkspaceInt:
					return &GPUWorkspaceStmt{Pos: stmt.Pos(), Kind: gpuSig.Kind, Name: args[0], Count: args[1]}, nil
				}
			}
		}

		expr, err := b.buildExpr(stmt.Expr)
		if err != nil {
			return nil, err
		}
		return &ExprStmt{Pos: stmt.Pos(), Expr: expr}, nil
	default:
		return nil, fmt.Errorf("unsupported AST statement %T", stmt)
	}
}

func (b builder) buildExpr(expr ast.Expression) (Expr, error) {
	if cv, ok := b.info.ConstExprs[expr]; ok {
		b.used.note(cv.Type)
		return buildConstLiteral(cv), nil
	}
	typ, ok := b.info.ExprTypes[expr]
	if !ok {
		return nil, fmt.Errorf("missing type for AST expression %T", expr)
	}
	origin, ok := b.info.ExprOrigins[expr]
	if !ok {
		origin = types.OriginUnknown
	}
	b.used.note(typ)
	if name := b.info.FunctionRefs[expr]; name != "" {
		return &FunctionRef{Name: name, Typ: typ.(*ast.FunctionType)}, nil
	}

	switch expr := expr.(type) {
	case *ast.IntLiteral:
		return &IntLiteral{Value: expr.Value, Typ: typ, Origin: origin}, nil
	case *ast.FloatLiteral:
		return &FloatLiteral{Value: expr.Value, Typ: typ, Origin: origin}, nil
	case *ast.StringLiteral:
		return &StringLiteral{Value: expr.Value, Typ: typ, Origin: origin}, nil
	case *ast.BoolLiteral:
		return &BoolLiteral{Value: expr.Value, Typ: typ, Origin: origin}, nil
	case *ast.NilLiteral:
		return &NilLiteral{Typ: typ, Origin: origin}, nil
	case *ast.ArrayLiteral:
		elements, err := b.buildExprs(expr.Elements)
		if err != nil {
			return nil, err
		}
		return &ArrayLiteral{Elements: elements, Typ: typ, Origin: origin}, nil
	case *ast.ListLiteral:
		elements, err := b.buildExprs(expr.Elements)
		if err != nil {
			return nil, err
		}
		return &ListLiteral{Elements: elements, Typ: typ, Origin: origin}, nil
	case *ast.StructLiteral:
		var fields []StructFieldInit
		for _, field := range expr.Fields {
			val, err := b.buildExpr(field.Value)
			if err != nil {
				return nil, err
			}
			fields = append(fields, StructFieldInit{Name: field.Name, Value: val})
		}
		return &StructLiteral{Fields: fields, Typ: typ, Origin: origin}, nil
	case *ast.MapLiteral:
		var entries []MapEntry
		for _, entry := range expr.Entries {
			k, err := b.buildExpr(entry.Key)
			if err != nil {
				return nil, err
			}
			v, err := b.buildExpr(entry.Value)
			if err != nil {
				return nil, err
			}
			entries = append(entries, MapEntry{Key: k, Value: v})
		}
		return &MapLiteral{Entries: entries, Typ: typ, Origin: origin}, nil
	case *ast.NewExpr:
		b.used.note(expr.ElemType)
		return &NewExpr{ElemType: expr.ElemType, Typ: typ, Origin: origin}, nil
	case *ast.MakeExpr:
		var length Expr
		if expr.Len != nil {
			var err error
			length, err = b.buildExpr(expr.Len)
			if err != nil {
				return nil, err
			}
		}
		return &MakeExpr{Len: length, Typ: typ, Origin: origin}, nil
	case *ast.IdentExpr:
		return &IdentExpr{Local: b.locals[expr.Name], Name: expr.Name, Typ: typ, Origin: origin}, nil
	case *ast.CallExpr:
		if expr.Package == "ffi" {
			header := filepath.Join(filepath.Dir(expr.Start.File), expr.Args[0].(*ast.StringLiteral).Value)
			found := false
			for _, path := range *b.nativeHeaders {
				if path == header {
					found = true
					break
				}
			}
			if !found {
				*b.nativeHeaders = append(*b.nativeHeaders, header)
			}
			args, err := b.buildExprs(expr.Args[2:])
			if err != nil {
				return nil, err
			}
			return &FFICallExpr{Symbol: expr.Args[1].(*ast.StringLiteral).Value, Args: args, Typ: typ}, nil
		}
		if expr.Package == "tensor" {
			args, err := b.buildExprs(expr.Args)
			if err != nil {
				return nil, err
			}
			return &TensorExpr{Op: expr.Callee, Args: args, Typ: typ}, nil
		}
		if types.ContractBuiltin(expr.ResolvedCallee) {
			args, err := b.buildExprs(expr.Args)
			if err != nil {
				return nil, err
			}
			return &CallExpr{Callee: expr.ResolvedCallee, Args: args, ReturnType: typ}, nil
		}
		if expr.ResolvedCallee == "$min" || expr.ResolvedCallee == "$max" {
			args, err := b.buildExprs(expr.Args)
			if err != nil {
				return nil, err
			}
			return &BinaryExpr{Left: args[0], Right: args[1], Operator: expr.Callee, Typ: typ}, nil
		}
		if gpuSig, ok := b.info.GPUCalls[expr]; ok {
			if b.gpu != nil {
				b.gpu[b.current] = true
			}
			switch gpuSig.Kind {
			case types.GPUCallAlloc:
				length, err := b.buildExpr(expr.Args[0])
				if err != nil {
					return nil, err
				}
				return &GPUAllocExpr{Len: length, Typ: typ, Origin: origin}, nil
			case types.GPUCallUploadCount, types.GPUCallDownloadCount:
				return &GPUCopyCountExpr{Kind: gpuSig.Kind}, nil
			case types.GPUCallElapsedMicros:
				return &GPUElapsedExpr{Start: expr.Args[0].(*ast.StringLiteral).Value, End: expr.Args[1].(*ast.StringLiteral).Value}, nil
			case types.GPUCallView:
				args, err := b.buildExprs(expr.Args)
				if err != nil {
					return nil, err
				}
				return &GPUViewExpr{Buffer: args[0], Start: args[1], End: args[2]}, nil
			case types.GPUCallSum, types.GPUCallMax, types.GPUCallArgmax:
				buffer, err := b.buildExpr(expr.Args[0])
				if err != nil {
					return nil, err
				}
				return &GPUReduceExpr{Kind: gpuSig.Kind, Buffer: buffer, Typ: typ}, nil
			case types.GPUCallFrom:
				host, err := b.buildExpr(expr.Args[0])
				if err != nil {
					return nil, err
				}
				return &GPUFromExpr{Host: host, Typ: typ, Origin: origin}, nil
			case types.GPUCallGlobalX, types.GPUCallGlobalY, types.GPUCallGlobalZ, types.GPUCallThreadX, types.GPUCallThreadY, types.GPUCallThreadZ, types.GPUCallBlockX, types.GPUCallBlockY, types.GPUCallBlockZ, types.GPUCallBlockDimX, types.GPUCallBlockDimY, types.GPUCallBlockDimZ:
				return &GPUCoordExpr{Kind: gpuSig.Kind, Typ: typ, Origin: origin}, nil
			case types.GPUCallExp:
				arg, err := b.buildExpr(expr.Args[0])
				if err != nil {
					return nil, err
				}
				return &GPUExpExpr{Arg: arg, Typ: typ, Origin: origin}, nil
			case types.GPUCallSqrt:
				arg, err := b.buildExpr(expr.Args[0])
				if err != nil {
					return nil, err
				}
				return &GPUSqrtExpr{Arg: arg, Typ: typ, Origin: origin}, nil
			case types.GPUCallFloats, types.GPUCallInts, types.GPUCallBorrowFloat, types.GPUCallBorrowInt, types.GPUCallHostFloats, types.GPUCallHostInts, types.GPUCallScalar, types.GPUCallReady:
				name, err := b.buildExpr(expr.Args[0])
				if err != nil {
					return nil, err
				}
				return &GPUNameExpr{Kind: gpuSig.Kind, Name: name, Typ: typ, Origin: origin}, nil
			case types.GPUCallTryMount:
				args, err := b.buildExprs(expr.Args)
				if err != nil {
					return nil, err
				}
				layouts, err := parseLayouts(args[1].(*StringLiteral).Value)
				if err != nil {
					return nil, fmt.Errorf("%v: gpu.tryMount: %w", expr.Pos(), err)
				}
				return &GPUNameExpr{Kind: gpuSig.Kind, Name: args[0], Layouts: layouts, Typ: typ, Origin: origin}, nil
			case types.GPUCallDim:
				name, err := b.buildExpr(expr.Args[0])
				if err != nil {
					return nil, err
				}
				axis, err := b.buildExpr(expr.Args[1])
				if err != nil {
					return nil, err
				}
				return &GPUNameExpr{Kind: gpuSig.Kind, Name: name, Axis: axis, Typ: typ, Origin: origin}, nil
			}
		}
		if mathSig, ok := b.info.MathCalls[expr]; ok {
			arg, err := b.buildExpr(expr.Args[0])
			if err != nil {
				return nil, err
			}
			return &MathCallExpr{Kind: mathSig.Kind, Arg: arg, Typ: typ, Origin: origin}, nil
		}
		if ioSig, ok := b.info.IOCalls[expr]; ok {
			return b.buildIOExpr(expr, ioSig, typ, origin)
		}
		if sqliteSig, ok := b.info.SQLiteCalls[expr]; ok {
			args, err := b.buildExprs(expr.Args)
			if err != nil {
				return nil, err
			}
			return &SQLiteCallExpr{Kind: sqliteSig.Kind, Args: args, Typ: typ, Origin: origin}, nil
		}
		if jsonSig, ok := b.info.JSONCalls[expr]; ok {
			args, err := b.buildExprs(expr.Args)
			if err != nil {
				return nil, err
			}
			return &JSONCallExpr{Kind: jsonSig.Kind, Args: args, Typ: typ, Origin: origin}, nil
		}
		if jwtSig, ok := b.info.JWTCalls[expr]; ok {
			args, err := b.buildExprs(expr.Args)
			if err != nil {
				return nil, err
			}
			return &JWTCallExpr{Kind: jwtSig.Kind, Args: args, Typ: typ, Origin: origin}, nil
		}
		if stringsSig, ok := b.info.StringsCalls[expr]; ok {
			args, err := b.buildExprs(expr.Args)
			if err != nil {
				return nil, err
			}
			return &StringsCallExpr{Kind: stringsSig.Kind, Args: args, Typ: typ, Origin: origin}, nil
		}
		if strconvSig, ok := b.info.StrconvCalls[expr]; ok {
			args, err := b.buildExprs(expr.Args)
			if err != nil {
				return nil, err
			}
			return &StrconvCallExpr{Kind: strconvSig.Kind, Args: args, Typ: typ, Origin: origin}, nil
		}
		if fmtSig, ok := b.info.FmtCalls[expr]; ok {
			args, err := b.buildExprs(expr.Args)
			if err != nil {
				return nil, err
			}
			return &FmtCallExpr{Kind: fmtSig.Kind, Args: args, ArgTypes: fmtSig.ArgTypes, Typ: typ, Origin: origin}, nil
		}
		if osSig, ok := b.info.OSCalls[expr]; ok {
			if osSig.Kind == types.OSCallEnv {
				return &EnvExpr{Typ: typ, Origin: origin}, nil
			}
			args, err := b.buildExprs(expr.Args)
			if err != nil {
				return nil, err
			}
			return &OSCallExpr{Kind: osSig.Kind, Args: args, Typ: typ, Origin: origin}, nil
		}
		if bytesSig, ok := b.info.BytesCalls[expr]; ok {
			args, err := b.buildExprs(expr.Args)
			if err != nil {
				return nil, err
			}
			return &BytesCallExpr{Kind: bytesSig.Kind, Args: args, Typ: typ, Origin: origin}, nil
		}
		if sortSig, ok := b.info.SortCalls[expr]; ok {
			args, err := b.buildExprs(expr.Args)
			if err != nil {
				return nil, err
			}
			return &SortCallExpr{Kind: sortSig.Kind, Args: args, Typ: typ, Origin: origin}, nil
		}
		if randSig, ok := b.info.RandCalls[expr]; ok {
			args, err := b.buildExprs(expr.Args)
			if err != nil {
				return nil, err
			}
			return &RandCallExpr{Kind: randSig.Kind, Args: args, Typ: typ, Origin: origin}, nil
		}
		if testSig, ok := b.info.TestingCalls[expr]; ok {
			args, err := b.buildExprs(expr.Args)
			if err != nil {
				return nil, err
			}
			return &TestingCallExpr{Kind: testSig.Kind, ValueType: testSig.ValueType, Args: args, Pos: expr.Start, Typ: typ, Origin: origin}, nil
		}
		if netSig, ok := b.info.NetCalls[expr]; ok {
			args, err := b.buildExprs(expr.Args)
			if err != nil {
				return nil, err
			}
			return &NetCallExpr{Kind: netSig.Kind, Args: args, Typ: typ, Origin: origin}, nil
		}
		if httpSig, ok := b.info.HTTPCalls[expr]; ok {
			return b.buildHTTPExpr(expr, httpSig, typ, origin)
		}
		if _, ok := b.info.CloneCalls[expr]; ok {
			arg, err := b.buildExpr(expr.Args[0])
			if err != nil {
				return nil, err
			}
			return &CloneExpr{Value: arg, Typ: typ, Origin: origin}, nil
		}
		if _, ok := b.info.LenCalls[expr]; ok {
			arg, err := b.buildExpr(expr.Args[0])
			if err != nil {
				return nil, err
			}
			return &LenExpr{Value: arg, Typ: typ, Origin: origin}, nil
		}
		if _, ok := b.info.CapCalls[expr]; ok {
			arg, err := b.buildExpr(expr.Args[0])
			if err != nil {
				return nil, err
			}
			return &CapExpr{Value: arg, Typ: typ, Origin: origin}, nil
		}
		if listType, ok := b.info.RemoveCalls[expr]; ok {
			args, err := b.buildExprs(expr.Args)
			if err != nil {
				return nil, err
			}
			return &ListRemoveExpr{Pos: expr.Pos(), List: args[0], Index: args[1], ListType: listType, Typ: typ, Origin: origin}, nil
		}
		if listType, ok := b.info.PopCalls[expr]; ok {
			arg, err := b.buildExpr(expr.Args[0])
			if err != nil {
				return nil, err
			}
			return &PopExpr{Pos: expr.Pos(), List: arg, ListType: listType, Typ: typ, Origin: origin}, nil
		}
		if mt, ok := b.info.KeysCalls[expr]; ok {
			arg, err := b.buildExpr(expr.Args[0])
			if err != nil {
				return nil, err
			}
			return &KeysExpr{Map: arg, MapType: mt, Typ: typ, Origin: origin}, nil
		}
		if mt, ok := b.info.ValuesCalls[expr]; ok {
			arg, err := b.buildExpr(expr.Args[0])
			if err != nil {
				return nil, err
			}
			return &ValuesExpr{Map: arg, MapType: mt, Typ: typ, Origin: origin}, nil
		}
		if callback := b.info.CallbackCalls[expr]; callback != nil {
			args, err := b.buildExprs(expr.Args)
			if err != nil {
				return nil, err
			}
			if b.seenCallbacks != nil && !b.seenCallbacks[callback] {
				b.seenCallbacks[callback] = true
				for name, typ := range b.callbacks {
					if ast.TypeEqual(callback, typ) {
						b.recordCall(name)
					}
				}
			}
			target := &IdentExpr{Local: b.locals[expr.Callee], Name: expr.Callee, Typ: callback, Origin: types.OriginOwned}
			return &CallExpr{Callback: target, ReturnType: typ, Args: args, Origin: origin}, nil
		}
		sig, ok := b.info.ResolvedCalls[expr]
		if !ok {
			return nil, fmt.Errorf("missing resolved call for %q", expr.SourceName())
		}
		args, err := b.buildExprs(expr.Args)
		if err != nil {
			return nil, err
		}
		b.recordCall(sig.Name)
		return &CallExpr{Callee: sig.Name, ReturnType: sig.ReturnType, Args: args, Origin: origin}, nil
	case *ast.ConvertExpr:
		val, err := b.buildExpr(expr.Value)
		if err != nil {
			return nil, err
		}
		return &ConvertExpr{TargetType: expr.TargetType, Value: val, Pos: expr.Start, Origin: origin}, nil
	case *ast.UnaryExpr:
		if expr.Operator == "-" && ast.TypeEqual(typ, ast.Int32Type) {
			if lit, ok := expr.Operand.(*ast.IntLiteral); ok && lit.Value == "2147483648" {
				return &IntLiteral{Value: "-2147483648", Typ: ast.Int32Type, Origin: origin}, nil
			}
		}
		operand, err := b.buildExpr(expr.Operand)
		if err != nil {
			return nil, err
		}
		if expr.Operator == "&" {
			markAddressTaken(operand)
		}
		return &UnaryExpr{Operator: expr.Operator, Operand: operand, Pos: expr.Start, Typ: typ, Origin: origin}, nil
	case *ast.FieldExpr:
		if ref, ok := b.info.EnumVariants[expr]; ok {
			return &EnumLiteral{
				EnumName: ref.EnumName,
				Variant:  ref.VariantName,
				Ordinal:  ref.Ordinal,
				Typ:      ref.Type,
				Origin:   origin,
			}, nil
		}
		object, err := b.buildExpr(expr.Object)
		if err != nil {
			return nil, err
		}
		return &FieldExpr{Object: object, Field: expr.Field, Pos: expr.Start, Typ: typ, Origin: origin}, nil
	case *ast.BinaryExpr:
		left, err := b.buildExpr(expr.Left)
		if err != nil {
			return nil, err
		}
		right, err := b.buildExpr(expr.Right)
		if err != nil {
			return nil, err
		}
		return &BinaryExpr{Left: left, Operator: expr.Operator, Right: right, Typ: typ, Origin: origin}, nil
	case *ast.IndexExpr:
		collection, err := b.buildExpr(expr.Collection)
		if err != nil {
			return nil, err
		}
		index, err := b.buildExpr(expr.Index)
		if err != nil {
			return nil, err
		}
		if mt, ok := b.info.MapLookups[expr]; ok {
			return &MapLookupExpr{Map: collection, Key: index, MapType: mt, Typ: typ, Origin: origin}, nil
		}
		cell := &IndexExpr{Pos: expr.Pos(), Collection: collection, Index: index, Typ: typ, Origin: origin}
		if _, global := collection.Type().(*ast.GPUBufferType); global && b.accesses != nil {
			id, ok := collection.(*IdentExpr)
			if !ok {
				return nil, fmt.Errorf("unsupported kernel buffer %T", collection)
			}
			b.accesses.indices[id.Name] = append(b.accesses.indices[id.Name], cell)
			b.accesses.loops[cell] = b.kernelLoop
		}
		return cell, nil
	case *ast.SliceExpr:
		collection, err := b.buildExpr(expr.Collection)
		if err != nil {
			return nil, err
		}
		var start Expr
		if expr.StartIndex != nil {
			start, err = b.buildExpr(expr.StartIndex)
			if err != nil {
				return nil, err
			}
		}
		var end Expr
		if expr.EndIndex != nil {
			end, err = b.buildExpr(expr.EndIndex)
			if err != nil {
				return nil, err
			}
		}
		return &SliceExpr{Collection: collection, Start: start, End: end, Typ: typ, Origin: origin}, nil
	default:
		return nil, fmt.Errorf("unsupported AST expression %T", expr)
	}
}

func (b builder) buildIOExpr(expr *ast.CallExpr, sig types.IOCallSig, typ ast.Type, origin types.Origin) (Expr, error) {
	switch sig.Kind {
	case types.IOCallReadLine:
		return &ReadLineExpr{Typ: typ, Origin: origin}, nil
	case types.IOCallReadInt, types.IOCallTryReadInt:
		return &ReadIntExpr{Checked: sig.Kind == types.IOCallTryReadInt, Typ: typ, Origin: origin}, nil
	case types.IOCallReadFloat:
		return &ReadFloatExpr{Typ: typ, Origin: origin}, nil
	case types.IOCallReadBool:
		return &ReadBoolExpr{Typ: typ, Origin: origin}, nil
	case types.IOCallReadFile:
		path, err := b.buildExpr(expr.Args[0])
		if err != nil {
			return nil, err
		}
		return &ReadFileExpr{Path: path, Typ: typ, Origin: origin}, nil
	case types.IOCallReadCSV:
		path, err := b.buildExpr(expr.Args[0])
		if err != nil {
			return nil, err
		}
		columns, err := b.buildExpr(expr.Args[1])
		if err != nil {
			return nil, err
		}
		return &ReadCSVExpr{Path: path, Columns: columns, Typ: typ, Origin: origin}, nil
	case types.IOCallImageWidth, types.IOCallImageHeight:
		path, err := b.buildExpr(expr.Args[0])
		if err != nil {
			return nil, err
		}
		return &ImageDimensionExpr{Kind: sig.Kind, Path: path, Typ: typ, Origin: origin}, nil
	case types.IOCallReadPPMSized:
		args, err := b.buildExprs(expr.Args)
		if err != nil {
			return nil, err
		}
		return &ReadPPMExpr{Path: args[0], Width: args[1], Height: args[2], Typ: typ, Origin: origin}, nil
	case types.IOCallReadPPM:
		path, err := b.buildExpr(expr.Args[0])
		if err != nil {
			return nil, err
		}
		return &ReadPPMExpr{Path: path, Typ: typ, Origin: origin}, nil
	case types.IOCallTimeNowUnixMillis, types.IOCallTimeMonotonicNanos:
		return &TimeNowExpr{Kind: sig.Kind, Typ: typ, Origin: origin}, nil
	case types.IOCallErrorsNew:
		msg, err := b.buildExpr(expr.Args[0])
		if err != nil {
			return nil, err
		}
		return &ErrorsNewExpr{Message: msg, Typ: typ, Origin: origin}, nil
	case types.IOCallErrorsMessage:
		errExpr, err := b.buildExpr(expr.Args[0])
		if err != nil {
			return nil, err
		}
		return &ErrorsMessageExpr{Err: errExpr, Typ: typ, Origin: origin}, nil
	case types.IOCallWriteFile:
		args, err := b.buildExprs(expr.Args)
		if err != nil {
			return nil, err
		}
		return &WriteFileExpr{Path: args[0], Contents: args[1], Typ: typ, Origin: origin}, nil
	case types.IOCallCreateDir:
		path, err := b.buildExpr(expr.Args[0])
		if err != nil {
			return nil, err
		}
		return &CreateDirExpr{Path: path, Typ: typ, Origin: origin}, nil
	case types.IOCallRemove:
		path, err := b.buildExpr(expr.Args[0])
		if err != nil {
			return nil, err
		}
		return &RemoveExpr{Path: path, Typ: typ, Origin: origin}, nil
	case types.IOCallReadDir:
		path, err := b.buildExpr(expr.Args[0])
		if err != nil {
			return nil, err
		}
		return &ReadDirExpr{Path: path, Typ: typ, Origin: origin}, nil
	case types.IOCallEnv:
		return &EnvExpr{Typ: typ, Origin: origin}, nil
	case types.IOCallExists, types.IOCallIsFile, types.IOCallIsDir:
		path, err := b.buildExpr(expr.Args[0])
		if err != nil {
			return nil, err
		}
		return &PathQueryExpr{Kind: sig.Kind, Path: path, Typ: typ, Origin: origin}, nil
	case types.IOCallWriteCSV:
		args, err := b.buildExprs(expr.Args)
		if err != nil {
			return nil, err
		}
		return &WriteCSVExpr{Path: args[0], Cells: args[1], Columns: args[2], Typ: typ, Origin: origin}, nil
	case types.IOCallWritePPM:
		args, err := b.buildExprs(expr.Args)
		if err != nil {
			return nil, err
		}
		return &WritePPMExpr{Path: args[0], Pixels: args[1], Width: args[2], Height: args[3], Typ: typ, Origin: origin}, nil
	default:
		return nil, fmt.Errorf("%s can only be used as a statement", sig.Kind)
	}
}

func (b builder) buildHTTPExpr(expr *ast.CallExpr, sig types.HTTPCallSig, typ ast.Type, origin types.Origin) (Expr, error) {
	switch sig.Kind {
	case types.HTTPCallMethod, types.HTTPCallPath, types.HTTPCallQuery, types.HTTPCallBody:
		request, err := b.buildExpr(expr.Args[0])
		if err != nil {
			return nil, err
		}
		return &HTTPRequestStringExpr{Kind: sig.Kind, Request: request, Typ: typ, Origin: origin}, nil
	case types.HTTPCallHeader, types.HTTPCallParam, types.HTTPCallContext:
		request, err := b.buildExpr(expr.Args[0])
		if err != nil {
			return nil, err
		}
		name, err := b.buildExpr(expr.Args[1])
		if err != nil {
			return nil, err
		}
		return &HTTPRequestStringExpr{Kind: sig.Kind, Request: request, Name: name, Typ: typ, Origin: origin}, nil
	default:
		return nil, fmt.Errorf("%s can only be used as a statement", sig.Kind)
	}
}

func (b builder) buildStmts(stmts []ast.Statement) ([]Stmt, error) {
	b.locals = b.nestedLocals()
	out := make([]Stmt, 0, len(stmts))
	for _, stmt := range stmts {
		irStmt, err := b.buildStmt(stmt)
		if err != nil {
			return nil, err
		}
		if irStmt != nil {
			out = append(out, irStmt)
		}
	}

	return out, nil
}

func buildConstLiteral(cv types.ConstValue) Expr {
	if et, ok := cv.Type.(*ast.EnumType); ok {
		return &EnumLiteral{EnumName: et.TargetName(), Ordinal: cv.Int, Typ: et, Origin: types.OriginOwned}
	}
	switch {
	case ast.TypeEqual(cv.Type, ast.IntType):
		return &IntLiteral{Value: strconv.FormatInt(cv.Int, 10), Typ: ast.IntType, Origin: types.OriginOwned}
	case ast.TypeEqual(cv.Type, ast.Int32Type):
		return &IntLiteral{Value: strconv.FormatInt(int64(cv.Int32), 10), Typ: ast.Int32Type, Origin: types.OriginOwned}
	case ast.TypeEqual(cv.Type, ast.Uint8Type):
		return &IntLiteral{Value: strconv.FormatUint(uint64(cv.Uint8), 10), Typ: ast.Uint8Type, Origin: types.OriginOwned}
	case ast.TypeEqual(cv.Type, ast.Uint32Type):
		return &IntLiteral{Value: strconv.FormatUint(uint64(cv.Uint32), 10), Typ: ast.Uint32Type, Origin: types.OriginOwned}
	case ast.TypeEqual(cv.Type, ast.FloatType):
		return &FloatLiteral{Value: formatConstFloat64(cv.Float), Typ: ast.FloatType, Origin: types.OriginOwned}
	case ast.TypeEqual(cv.Type, ast.Float32Type):
		return &FloatLiteral{Value: formatConstFloat32(cv.Float32), Typ: ast.Float32Type, Origin: types.OriginOwned}
	case ast.TypeEqual(cv.Type, ast.BoolType):
		return &BoolLiteral{Value: cv.Bool, Typ: ast.BoolType, Origin: types.OriginOwned}
	default:
		return &StringLiteral{Value: cv.String, Typ: ast.StringType, Origin: types.OriginOwned}
	}
}

func formatConstFloat64(v float64) string {
	if math.IsNaN(v) {
		return "((double)NAN)"
	}
	if math.IsInf(v, 1) {
		return "((double)INFINITY)"
	}
	if math.IsInf(v, -1) {
		return "(-((double)INFINITY))"
	}
	s := strconv.FormatFloat(v, 'g', -1, 64)
	if !strings.ContainsAny(s, ".eE") {
		s += ".0"
	}
	return s
}

func formatConstFloat32(v float32) string {
	f := float64(v)
	if math.IsNaN(f) {
		return "((float)NAN)"
	}
	if math.IsInf(f, 1) {
		return "((float)INFINITY)"
	}
	if math.IsInf(f, -1) {
		return "(-((float)INFINITY))"
	}
	s := strconv.FormatFloat(f, 'g', -1, 32)
	if !strings.ContainsAny(s, ".eE") {
		s += ".0"
	}
	return s
}

func (b builder) buildExprs(exprs []ast.Expression) ([]Expr, error) {
	out := make([]Expr, 0, len(exprs))
	for _, expr := range exprs {
		irExpr, err := b.buildExpr(expr)
		if err != nil {
			return nil, err
		}
		out = append(out, irExpr)
	}

	return out, nil
}
