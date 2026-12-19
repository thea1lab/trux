package token

type Type string

const (
	Illegal Type = "ILLEGAL"
	EOF     Type = "EOF"

	Ident  Type = "IDENT"
	Int    Type = "INT"
	Float  Type = "FLOAT"
	String Type = "STRING"

	Package     Type = "PACKAGE"
	Import      Type = "IMPORT"
	Pub         Type = "PUB"
	Kernel      Type = "KERNEL"
	Func        Type = "FUNC"
	Return      Type = "RETURN"
	Let         Type = "LET"
	Const       Type = "CONST"
	Mut         Type = "MUT"
	If          Type = "IF"
	Else        Type = "ELSE"
	For         Type = "FOR"
	Break       Type = "BREAK"
	Continue    Type = "CONTINUE"
	Defer       Type = "DEFER"
	IntType     Type = "INT_TYPE"
	Int64Type   Type = "INT64_TYPE"
	Int32Type   Type = "INT32_TYPE"
	Uint8Type   Type = "UINT8_TYPE"
	Uint32Type  Type = "UINT32_TYPE"
	FloatType   Type = "FLOAT_TYPE"
	Float64Type Type = "FLOAT64_TYPE"
	Float32Type Type = "FLOAT32_TYPE"
	StringType  Type = "STRING_TYPE"
	BoolType    Type = "BOOL_TYPE"
	ErrorType   Type = "ERROR_TYPE"
	Nil         Type = "NIL"
	True        Type = "TRUE"
	False       Type = "FALSE"
	In          Type = "IN"
	List        Type = "LIST"
	Map         Type = "MAP"
	TypeKw      Type = "TYPE"
	Struct      Type = "STRUCT"
	Enum        Type = "ENUM"
	Switch      Type = "SWITCH"
	Case        Type = "CASE"
	Default     Type = "DEFAULT"

	Assign          Type = "="
	PlusAssign      Type = "+="
	MinusAssign     Type = "-="
	AsteriskAssign  Type = "*="
	SlashAssign     Type = "/="
	PercentAssign   Type = "%="
	AmpersandAssign Type = "&="
	PipeAssign      Type = "|="
	CaretAssign     Type = "^="
	ShlAssign       Type = "<<="
	ShrAssign       Type = ">>="
	Equal           Type = "=="
	NotEqual        Type = "!="
	Not             Type = "!"
	Less            Type = "<"
	LessEqual       Type = "<="
	Greater         Type = ">"
	GreaterEqual    Type = ">="
	Plus            Type = "+"
	Minus           Type = "-"
	Asterisk        Type = "*"
	Slash           Type = "/"
	Percent         Type = "%"
	Ampersand       Type = "&"
	Pipe            Type = "|"
	Caret           Type = "^"
	Tilde           Type = "~"
	Shl             Type = "<<"
	Shr             Type = ">>"
	And             Type = "&&"
	Or              Type = "||"

	Comma     Type = ","
	Colon     Type = ":"
	Dot       Type = "."
	Semicolon Type = ";"

	LParen   Type = "("
	RParen   Type = ")"
	LBrace   Type = "{"
	RBrace   Type = "}"
	LBracket Type = "["
	RBracket Type = "]"
)

type Position struct {
	File   string
	Offset int
	Line   int
	Column int
}

type Token struct {
	Type   Type
	Lexeme string
	Pos    Position
}

var keywords = map[string]Type{
	"package":  Package,
	"import":   Import,
	"pub":      Pub,
	"kernel":   Kernel,
	"func":     Func,
	"return":   Return,
	"let":      Let,
	"const":    Const,
	"mut":      Mut,
	"if":       If,
	"else":     Else,
	"for":      For,
	"break":    Break,
	"continue": Continue,
	"defer":    Defer,
	"int":      IntType,
	"int64":    Int64Type,
	"int32":    Int32Type,
	"uint8":    Uint8Type,
	"uint32":   Uint32Type,
	"float":    FloatType,
	"float64":  Float64Type,
	"float32":  Float32Type,
	"string":   StringType,
	"bool":     BoolType,
	"error":    ErrorType,
	"nil":      Nil,
	"true":     True,
	"false":    False,
	"in":       In,
	"list":     List,
	"map":      Map,
	"type":     TypeKw,
	"struct":   Struct,
	"enum":     Enum,
	"switch":   Switch,
	"case":     Case,
	"default":  Default,
}

func LookupIdent(ident string) Type {
	if typ, ok := keywords[ident]; ok {
		return typ
	}

	return Ident
}

func IsAssignment(typ Type) bool {
	switch typ {
	case Assign, PlusAssign, MinusAssign, AsteriskAssign, SlashAssign, PercentAssign,
		AmpersandAssign, PipeAssign, CaretAssign, ShlAssign, ShrAssign:
		return true
	default:
		return false
	}
}
