package types

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/stdlib"
	"github.com/claudioscheer/trux/internal/token"
)

type Error struct {
	Pos token.Position
	Msg string
}

func (e *Error) Error() string {
	return fmt.Sprintf("type error at %d:%d: %s", e.Pos.Line, e.Pos.Column, e.Msg)
}

type FuncSig struct {
	Name       string
	Params     []ast.Param
	ReturnType ast.Type
}

type StructSig struct {
	Name        string
	DisplayName string
	Fields      []ast.StructField
	FieldMap    map[string]ast.Type
}

type Info struct {
	FunctionRefs  map[ast.Expression]string
	CallbackCalls map[*ast.CallExpr]*ast.FunctionType
	TupleCopies   map[*ast.ReturnStmt][]bool
	Funcs         map[string]FuncSig
	Kernels       map[string]FuncSig
	Structs            map[string]StructSig
	Enums              map[string]EnumSig
	EnumVariants       map[*ast.FieldExpr]EnumVariantRef
	ExhaustiveSwitches map[*ast.SwitchStmt]bool
	Consts             map[string]ConstValue
	ConstExprs    map[ast.Expression]ConstValue
	RangeTypes    map[*ast.ForRangeStmt][]ast.Type
	Locals        map[*ast.FuncDecl]map[string]ast.Type
	ExprTypes     map[ast.Expression]ast.Type
	ExprOrigins   map[ast.Expression]Origin
	ResolvedCalls map[*ast.CallExpr]FuncSig
	PrintCalls    map[*ast.CallExpr][]ast.Type
	AssertCalls   map[*ast.CallExpr]struct{}
	LenCalls      map[*ast.CallExpr]ast.Type
	CapCalls      map[*ast.CallExpr]ast.Type
	AppendCalls   map[*ast.CallExpr]AppendSig
	ReserveCalls  map[*ast.CallExpr]*ast.ListType
	RemoveCalls   map[*ast.CallExpr]*ast.ListType
	PopCalls      map[*ast.CallExpr]*ast.ListType
	CloneCalls    map[*ast.CallExpr]CloneSig
	DeleteCalls   map[*ast.CallExpr]*ast.MapType
	KeysCalls     map[*ast.CallExpr]*ast.MapType
	ValuesCalls   map[*ast.CallExpr]*ast.MapType
	MapLookups    map[*ast.IndexExpr]*ast.MapType
	IOCalls       map[*ast.CallExpr]IOCallSig
	MathCalls     map[*ast.CallExpr]MathCallSig
	HTTPCalls     map[*ast.CallExpr]HTTPCallSig
	UsesGPULibrary bool
	GPUCalls      map[*ast.CallExpr]GPUCallSig
	SQLiteCalls   map[*ast.CallExpr]SQLiteCallSig
	JSONCalls     map[*ast.CallExpr]JSONCallSig
	JWTCalls      map[*ast.CallExpr]JWTCallSig
	StringsCalls  map[*ast.CallExpr]StringsCallSig
	StrconvCalls  map[*ast.CallExpr]StrconvCallSig
	FmtCalls      map[*ast.CallExpr]FmtCallSig
	OSCalls       map[*ast.CallExpr]OSCallSig
	BytesCalls    map[*ast.CallExpr]BytesCallSig
	SortCalls     map[*ast.CallExpr]SortCallSig
	RandCalls     map[*ast.CallExpr]RandCallSig
	TestingCalls  map[*ast.CallExpr]TestingCallSig
	NetCalls      map[*ast.CallExpr]NetCallSig
	KernelAxes    map[string]int
	UsesSQLite    bool
	UsesJSON      bool
	UsesJWT       bool
	UsesNet       bool
	UsesEnv       bool
	UsesArgs      bool
}

type AppendSig struct {
	ListType ast.Type
	ElemType ast.Type
}

type CloneSig struct {
	Type ast.Type
}

type IOCallKind string

const (
	IOCallReadLine           IOCallKind = IOCallKind(stdlib.CallReadLine)
	IOCallTryReadInt         IOCallKind = IOCallKind(stdlib.CallTryReadInt)
	IOCallReadInt            IOCallKind = IOCallKind(stdlib.CallReadInt)
	IOCallReadFloat          IOCallKind = IOCallKind(stdlib.CallReadFloat)
	IOCallReadBool           IOCallKind = IOCallKind(stdlib.CallReadBool)
	IOCallReadFile           IOCallKind = IOCallKind(stdlib.CallReadFile)
	IOCallWriteFile          IOCallKind = IOCallKind(stdlib.CallWriteFile)
	IOCallCreateDir          IOCallKind = IOCallKind(stdlib.CallCreateDir)
	IOCallRemove             IOCallKind = IOCallKind(stdlib.CallRemove)
	IOCallReadDir            IOCallKind = IOCallKind(stdlib.CallReadDir)
	IOCallExists             IOCallKind = IOCallKind(stdlib.CallExists)
	IOCallIsFile             IOCallKind = IOCallKind(stdlib.CallIsFile)
	IOCallIsDir              IOCallKind = IOCallKind(stdlib.CallIsDir)
	IOCallEnv                IOCallKind = IOCallKind(stdlib.CallEnv)
	IOCallReadCSV            IOCallKind = IOCallKind(stdlib.CallReadCSV)
	IOCallWriteCSV           IOCallKind = IOCallKind(stdlib.CallWriteCSV)
	IOCallImageWidth         IOCallKind = IOCallKind(stdlib.CallImageWidth)
	IOCallImageHeight        IOCallKind = IOCallKind(stdlib.CallImageHeight)
	IOCallReadPPMSized       IOCallKind = IOCallKind(stdlib.CallReadPPMSized)
	IOCallReadPPM            IOCallKind = IOCallKind(stdlib.CallReadPPM)
	IOCallWritePPM           IOCallKind = IOCallKind(stdlib.CallWritePPM)
	IOCallTimeNowUnixMillis  IOCallKind = IOCallKind(stdlib.CallTimeNowUnixMillis)
	IOCallTimeMonotonicNanos IOCallKind = IOCallKind(stdlib.CallTimeMonotonicNanos)
	IOCallTimeSleepMillis    IOCallKind = IOCallKind(stdlib.CallTimeSleepMillis)
	IOCallErrorsNew          IOCallKind = IOCallKind(stdlib.CallErrorsNew)
	IOCallErrorsMessage      IOCallKind = IOCallKind(stdlib.CallErrorsMessage)
)

type IOCallSig struct {
	Kind IOCallKind
}

type MathCallKind string

const (
	MathCallExp  MathCallKind = MathCallKind(stdlib.CallMathExp)
	MathCallSqrt MathCallKind = MathCallKind(stdlib.CallMathSqrt)
)

type MathCallSig struct {
	Kind MathCallKind
}

type SQLiteCallKind string

const (
	SQLiteCallOpen            SQLiteCallKind = SQLiteCallKind(stdlib.CallSQLiteOpen)
	SQLiteCallOpenThreadLocal SQLiteCallKind = SQLiteCallKind(stdlib.CallSQLiteOpenThreadLocal)
	SQLiteCallClose           SQLiteCallKind = SQLiteCallKind(stdlib.CallSQLiteClose)
	SQLiteCallExec            SQLiteCallKind = SQLiteCallKind(stdlib.CallSQLiteExec)
	SQLiteCallQuery           SQLiteCallKind = SQLiteCallKind(stdlib.CallSQLiteQuery)
	SQLiteCallLastInsertRowID SQLiteCallKind = SQLiteCallKind(stdlib.CallSQLiteLastInsertRowID)
	SQLiteCallChanges         SQLiteCallKind = SQLiteCallKind(stdlib.CallSQLiteChanges)
	SQLiteCallTotalChanges    SQLiteCallKind = SQLiteCallKind(stdlib.CallSQLiteTotalChanges)
	SQLiteCallBegin           SQLiteCallKind = SQLiteCallKind(stdlib.CallSQLiteBegin)
	SQLiteCallCommit          SQLiteCallKind = SQLiteCallKind(stdlib.CallSQLiteCommit)
	SQLiteCallRollback        SQLiteCallKind = SQLiteCallKind(stdlib.CallSQLiteRollback)
	SQLiteCallPrepare         SQLiteCallKind = SQLiteCallKind(stdlib.CallSQLitePrepare)
	SQLiteCallStep            SQLiteCallKind = SQLiteCallKind(stdlib.CallSQLiteStep)
	SQLiteCallReset           SQLiteCallKind = SQLiteCallKind(stdlib.CallSQLiteReset)
	SQLiteCallClearBindings   SQLiteCallKind = SQLiteCallKind(stdlib.CallSQLiteClearBindings)
	SQLiteCallFinalize        SQLiteCallKind = SQLiteCallKind(stdlib.CallSQLiteFinalize)
	SQLiteCallBindInt         SQLiteCallKind = SQLiteCallKind(stdlib.CallSQLiteBindInt)
	SQLiteCallBindFloat       SQLiteCallKind = SQLiteCallKind(stdlib.CallSQLiteBindFloat)
	SQLiteCallBindText        SQLiteCallKind = SQLiteCallKind(stdlib.CallSQLiteBindText)
	SQLiteCallBindNull        SQLiteCallKind = SQLiteCallKind(stdlib.CallSQLiteBindNull)
	SQLiteCallBindIndex       SQLiteCallKind = SQLiteCallKind(stdlib.CallSQLiteBindIndex)
	SQLiteCallColumnCount     SQLiteCallKind = SQLiteCallKind(stdlib.CallSQLiteColumnCount)
	SQLiteCallColumnName      SQLiteCallKind = SQLiteCallKind(stdlib.CallSQLiteColumnName)
	SQLiteCallColumnIndex     SQLiteCallKind = SQLiteCallKind(stdlib.CallSQLiteColumnIndex)
	SQLiteCallColumnType      SQLiteCallKind = SQLiteCallKind(stdlib.CallSQLiteColumnType)
	SQLiteCallColumnInt       SQLiteCallKind = SQLiteCallKind(stdlib.CallSQLiteColumnInt)
	SQLiteCallColumnFloat     SQLiteCallKind = SQLiteCallKind(stdlib.CallSQLiteColumnFloat)
	SQLiteCallColumnText      SQLiteCallKind = SQLiteCallKind(stdlib.CallSQLiteColumnText)
	SQLiteCallColumnIsNull    SQLiteCallKind = SQLiteCallKind(stdlib.CallSQLiteColumnIsNull)
)

type SQLiteCallSig struct {
	Kind SQLiteCallKind
}

type JSONCallKind string

const (
	JSONCallParse       JSONCallKind = JSONCallKind(stdlib.CallJSONParse)
	JSONCallRoot        JSONCallKind = JSONCallKind(stdlib.CallJSONRoot)
	JSONCallGet         JSONCallKind = JSONCallKind(stdlib.CallJSONGet)
	JSONCallAt          JSONCallKind = JSONCallKind(stdlib.CallJSONAt)
	JSONCallLen         JSONCallKind = JSONCallKind(stdlib.CallJSONLen)
	JSONCallIsObject    JSONCallKind = JSONCallKind(stdlib.CallJSONIsObject)
	JSONCallIsArray     JSONCallKind = JSONCallKind(stdlib.CallJSONIsArray)
	JSONCallIsString    JSONCallKind = JSONCallKind(stdlib.CallJSONIsString)
	JSONCallIsInt       JSONCallKind = JSONCallKind(stdlib.CallJSONIsInt)
	JSONCallIsFloat     JSONCallKind = JSONCallKind(stdlib.CallJSONIsFloat)
	JSONCallIsBool      JSONCallKind = JSONCallKind(stdlib.CallJSONIsBool)
	JSONCallIsNull      JSONCallKind = JSONCallKind(stdlib.CallJSONIsNull)
	JSONCallGetString   JSONCallKind = JSONCallKind(stdlib.CallJSONGetString)
	JSONCallGetInt      JSONCallKind = JSONCallKind(stdlib.CallJSONGetInt)
	JSONCallGetFloat    JSONCallKind = JSONCallKind(stdlib.CallJSONGetFloat)
	JSONCallGetBool     JSONCallKind = JSONCallKind(stdlib.CallJSONGetBool)
	JSONCallFieldString JSONCallKind = JSONCallKind(stdlib.CallJSONFieldString)
	JSONCallFieldInt    JSONCallKind = JSONCallKind(stdlib.CallJSONFieldInt)
	JSONCallFieldFloat  JSONCallKind = JSONCallKind(stdlib.CallJSONFieldFloat)
	JSONCallFieldBool   JSONCallKind = JSONCallKind(stdlib.CallJSONFieldBool)
	JSONCallDecodeMap   JSONCallKind = JSONCallKind(stdlib.CallJSONDecodeMap)
	JSONCallEncodeMap   JSONCallKind = JSONCallKind(stdlib.CallJSONEncodeMap)
	JSONCallStringify   JSONCallKind = JSONCallKind(stdlib.CallJSONStringify)
	JSONCallValid       JSONCallKind = JSONCallKind(stdlib.CallJSONValid)
	JSONCallNewDoc      JSONCallKind = JSONCallKind(stdlib.CallJSONNewDoc)
	JSONCallNewObject   JSONCallKind = JSONCallKind(stdlib.CallJSONNewObject)
	JSONCallNewArray    JSONCallKind = JSONCallKind(stdlib.CallJSONNewArray)
	JSONCallSetRoot     JSONCallKind = JSONCallKind(stdlib.CallJSONSetRoot)
	JSONCallAddString   JSONCallKind = JSONCallKind(stdlib.CallJSONAddString)
	JSONCallAddInt      JSONCallKind = JSONCallKind(stdlib.CallJSONAddInt)
	JSONCallAddFloat    JSONCallKind = JSONCallKind(stdlib.CallJSONAddFloat)
	JSONCallAddBool     JSONCallKind = JSONCallKind(stdlib.CallJSONAddBool)
	JSONCallAddNull     JSONCallKind = JSONCallKind(stdlib.CallJSONAddNull)
	JSONCallAddVal      JSONCallKind = JSONCallKind(stdlib.CallJSONAddVal)
	JSONCallAppendVal   JSONCallKind = JSONCallKind(stdlib.CallJSONAppendVal)
	JSONCallWrite       JSONCallKind = JSONCallKind(stdlib.CallJSONWrite)
)

type JSONCallSig struct {
	Kind JSONCallKind
}

type JWTCallKind string

const (
	JWTCallSign      JWTCallKind = JWTCallKind(stdlib.CallJWTSign)
	JWTCallVerify    JWTCallKind = JWTCallKind(stdlib.CallJWTVerify)
	JWTCallGetString JWTCallKind = JWTCallKind(stdlib.CallJWTGetString)
	JWTCallGetInt    JWTCallKind = JWTCallKind(stdlib.CallJWTGetInt)
	JWTCallGetBool   JWTCallKind = JWTCallKind(stdlib.CallJWTGetBool)
	JWTCallGetFloat  JWTCallKind = JWTCallKind(stdlib.CallJWTGetFloat)
)

type JWTCallSig struct {
	Kind JWTCallKind
}

type StringsCallKind string

const (
	StringsCallBuilder    StringsCallKind = StringsCallKind(stdlib.CallStringsBuilder)
	StringsCallAppend     StringsCallKind = StringsCallKind(stdlib.CallStringsAppend)
	StringsCallBuild      StringsCallKind = StringsCallKind(stdlib.CallStringsBuild)
	StringsCallLen        StringsCallKind = StringsCallKind(stdlib.CallStringsLen)
	StringsCallReset      StringsCallKind = StringsCallKind(stdlib.CallStringsReset)
	StringsCallSplit      StringsCallKind = StringsCallKind(stdlib.CallStringsSplit)
	StringsCallJoin       StringsCallKind = StringsCallKind(stdlib.CallStringsJoin)
	StringsCallTrim       StringsCallKind = StringsCallKind(stdlib.CallStringsTrim)
	StringsCallTrimLeft   StringsCallKind = StringsCallKind(stdlib.CallStringsTrimLeft)
	StringsCallTrimRight  StringsCallKind = StringsCallKind(stdlib.CallStringsTrimRight)
	StringsCallTrimChars  StringsCallKind = StringsCallKind(stdlib.CallStringsTrimChars)
	StringsCallTrimPrefix StringsCallKind = StringsCallKind(stdlib.CallStringsTrimPrefix)
	StringsCallTrimSuffix StringsCallKind = StringsCallKind(stdlib.CallStringsTrimSuffix)
	StringsCallReplace    StringsCallKind = StringsCallKind(stdlib.CallStringsReplace)
	StringsCallReplaceAll StringsCallKind = StringsCallKind(stdlib.CallStringsReplaceAll)
	StringsCallHasPrefix  StringsCallKind = StringsCallKind(stdlib.CallStringsHasPrefix)
	StringsCallHasSuffix  StringsCallKind = StringsCallKind(stdlib.CallStringsHasSuffix)
	StringsCallIndex      StringsCallKind = StringsCallKind(stdlib.CallStringsIndex)
	StringsCallCount      StringsCallKind = StringsCallKind(stdlib.CallStringsCount)
	StringsCallToLower    StringsCallKind = StringsCallKind(stdlib.CallStringsToLower)
	StringsCallToUpper    StringsCallKind = StringsCallKind(stdlib.CallStringsToUpper)
	StringsCallRepeat     StringsCallKind = StringsCallKind(stdlib.CallStringsRepeat)
)

type StringsCallSig struct {
	Kind StringsCallKind
}

type HTTPCallKind string

const (
	HTTPCallListen    HTTPCallKind = HTTPCallKind(stdlib.CallHTTPListen)
	HTTPCallServe     HTTPCallKind = HTTPCallKind(stdlib.CallHTTPServe)
	HTTPCallUse       HTTPCallKind = HTTPCallKind(stdlib.CallHTTPUse)
	HTTPCallUseAt     HTTPCallKind = HTTPCallKind(stdlib.CallHTTPUseAt)
	HTTPCallGet       HTTPCallKind = HTTPCallKind(stdlib.CallHTTPGet)
	HTTPCallPost      HTTPCallKind = HTTPCallKind(stdlib.CallHTTPPost)
	HTTPCallPut       HTTPCallKind = HTTPCallKind(stdlib.CallHTTPPut)
	HTTPCallDelete    HTTPCallKind = HTTPCallKind(stdlib.CallHTTPDelete)
	HTTPCallPatch     HTTPCallKind = HTTPCallKind(stdlib.CallHTTPPatch)
	HTTPCallRoute     HTTPCallKind = HTTPCallKind(stdlib.CallHTTPRoute)
	HTTPCallNotFound  HTTPCallKind = HTTPCallKind(stdlib.CallHTTPNotFound)
	HTTPCallParam     HTTPCallKind = HTTPCallKind(stdlib.CallHTTPParam)
	HTTPCallSet       HTTPCallKind = HTTPCallKind(stdlib.CallHTTPSet)
	HTTPCallContext   HTTPCallKind = HTTPCallKind(stdlib.CallHTTPContext)
	HTTPCallSetHeader HTTPCallKind = HTTPCallKind(stdlib.CallHTTPSetHeader)
	HTTPCallText      HTTPCallKind = HTTPCallKind(stdlib.CallHTTPText)
	HTTPCallJSON      HTTPCallKind = HTTPCallKind(stdlib.CallHTTPJSON)
	HTTPCallStatus    HTTPCallKind = HTTPCallKind(stdlib.CallHTTPStatus)
	HTTPCallMethod    HTTPCallKind = HTTPCallKind(stdlib.CallHTTPMethod)
	HTTPCallPath      HTTPCallKind = HTTPCallKind(stdlib.CallHTTPPath)
	HTTPCallQuery     HTTPCallKind = HTTPCallKind(stdlib.CallHTTPQuery)
	HTTPCallHeader    HTTPCallKind = HTTPCallKind(stdlib.CallHTTPHeader)
	HTTPCallBody      HTTPCallKind = HTTPCallKind(stdlib.CallHTTPBody)
	HTTPCallRespond   HTTPCallKind = HTTPCallKind(stdlib.CallHTTPRespond)
)

type HTTPCallSig struct {
	Kind        HTTPCallKind
	HandlerName string
	HandlerSig  FuncSig
}

type GPUCallKind string

const (
	GPUCallAlloc          GPUCallKind = "alloc"
	GPUCallCopyToDevice   GPUCallKind = "copyToDevice"
	GPUCallCopyToHost     GPUCallKind = "copyToHost"
	GPUCallFree           GPUCallKind = "free"
	GPUCallUseStream       GPUCallKind = "useStream"
	GPUCallRecord          GPUCallKind = "record"
	GPUCallWait            GPUCallKind = "wait"
	GPUCallElapsedMicros   GPUCallKind = "elapsedMicros"
	GPUCallUploadCount     GPUCallKind = "uploadCount"
	GPUCallDownloadCount   GPUCallKind = "downloadCount"
	GPUCallSync           GPUCallKind = "sync"
	GPUCallLaunch         GPUCallKind = "launch"
	GPUCallLaunch1D       GPUCallKind = "launch1d"
	GPUCallLaunch2D       GPUCallKind = "launch2d"
	GPUCallAtomicAdd      GPUCallKind = "atomicAdd"
	GPUCallAtomicMin      GPUCallKind = "atomicMin"
	GPUCallAtomicMax      GPUCallKind = "atomicMax"
	GPUCallShared         GPUCallKind = "shared"
	GPUCallBarrier        GPUCallKind = "barrier"
	GPUCallSum            GPUCallKind = "sum"
	GPUCallMax            GPUCallKind = "max"
	GPUCallArgmax         GPUCallKind = "argmax"
	GPUCallView           GPUCallKind = "view"
	GPUCallFrom           GPUCallKind = "from"
	GPUCallTryMount       GPUCallKind = "tryMount"
	GPUCallMount          GPUCallKind = "mount"
	GPUCallWorkspaceFloat GPUCallKind = "workspaceFloat"
	GPUCallWorkspaceInt   GPUCallKind = "workspaceInt"
	GPUCallFloats         GPUCallKind = "floats"
	GPUCallInts           GPUCallKind = "ints"
	GPUCallDim            GPUCallKind = "dim"
	GPUCallScalar         GPUCallKind = "scalar"
	GPUCallHostFloats     GPUCallKind = "hostFloats"
	GPUCallHostInts       GPUCallKind = "hostInts"
	GPUCallBorrowFloat    GPUCallKind = "borrowFloat"
	GPUCallBorrowInt      GPUCallKind = "borrowInt"
	GPUCallReady          GPUCallKind = "ready"
	GPUCallFinish         GPUCallKind = "finish"
	GPUCallExp            GPUCallKind = "exp"
	GPUCallSqrt           GPUCallKind = "sqrt"
	GPUCallGlobalX        GPUCallKind = "globalX"
	GPUCallGlobalY        GPUCallKind = "globalY"
	GPUCallGlobalZ        GPUCallKind = "globalZ"
	GPUCallThreadX        GPUCallKind = "threadX"
	GPUCallThreadY        GPUCallKind = "threadY"
	GPUCallThreadZ        GPUCallKind = "threadZ"
	GPUCallBlockX         GPUCallKind = "blockX"
	GPUCallBlockY         GPUCallKind = "blockY"
	GPUCallBlockZ         GPUCallKind = "blockZ"
	GPUCallBlockDimX      GPUCallKind = "blockDimX"
	GPUCallBlockDimY      GPUCallKind = "blockDimY"
	GPUCallBlockDimZ      GPUCallKind = "blockDimZ"
)

type GPUCallSig struct {
	Kind        GPUCallKind
	BufferType  ast.Type
	KernelName  string
	KernelSig   FuncSig
	HandlerName string
}

type Origin string

const (
	OriginBorrowed Origin = "borrowed"
	OriginScratch  Origin = "scratch"
	OriginOwned    Origin = "owned"
	// The value may be a writable caller alias or frame-backed. Stores
	// need durable storage, and returns must copy the value out.
	OriginShared     Origin = "shared"
	OriginFrameOwned Origin = "frame-owned"
	OriginUnknown    Origin = "unknown"
)

type loopExit struct {
	scope     *scope
	breaks    []originSnap
	continues []originSnap
}

type checker struct {
	functions   map[string]*ast.FuncDecl
	deviceState map[*ast.FuncDecl]uint8
	constDecls  map[string]*ast.ConstDecl
	consts      map[string]ConstValue
	constState  map[string]int
	summaries   map[string][][]resultSource
	calls       map[*ast.CallExpr][]localInfo
	exits       [][]resultSource
	firstGPUUse *token.Position
	info        *Info
	loopDepth   int
	loops       []*loopExit
	deadCode    int
	reachesEnd  bool
}

type localInfo struct {
	source    resultSource
	fields    fieldOrigins
	addressed map[string]bool
	typ       ast.Type
	origin    Origin
	isConst   bool
	constVal  ConstValue
}

type scope struct {
	locals map[string]localInfo
	parent *scope
}

func newScope(parent *scope) *scope {
	return &scope{
		locals: map[string]localInfo{},
		parent: parent,
	}
}

func (s *scope) lookup(name string) (localInfo, bool) {
	for scope := s; scope != nil; scope = scope.parent {
		if local, ok := scope.locals[name]; ok {
			return local, true
		}
	}

	return localInfo{}, false
}

type originSnap struct {
	levels []map[string]localInfo
}

func snapshotOrigins(s *scope) originSnap {
	var snap originSnap
	for scope := s; scope != nil; scope = scope.parent {
		level := make(map[string]localInfo, len(scope.locals))
		for name, local := range scope.locals {
			level[name] = local
		}
		snap.levels = append(snap.levels, level)
	}
	return snap
}

func restoreOrigins(s *scope, snap originSnap) {
	i := 0
	for scope := s; scope != nil; scope = scope.parent {
		level := snap.levels[i]
		for name := range scope.locals {
			local, ok := level[name]
			if !ok {
				delete(scope.locals, name)
				continue
			}
			scope.locals[name] = local
		}
		i++
	}
}

func joinExitOrigins(scope *scope, exits []originSnap) {
	if len(exits) == 0 {
		return
	}
	restoreOrigins(scope, exits[0])
	current := exits[0]
	for _, next := range exits[1:] {
		joinOrigins(scope, current, next)
		current = snapshotOrigins(scope)
	}
}

func joinOrigins(s *scope, left originSnap, right originSnap) bool {
	changed := false
	i := 0
	for scope := s; scope != nil; scope = scope.parent {
		for name := range scope.locals {
			local, diff := joinLocal(left.levels[i][name], right.levels[i][name])
			changed = changed || diff
			scope.locals[name] = local
		}
		i++
	}
	return changed
}

func joinOrigin(left Origin, right Origin) Origin {
	if left == right || right == "" {
		return left
	}
	if left == "" {
		return right
	}
	// A value that might borrow a parameter must stay read-only. If the
	// other path allocated locally, a return must also copy the value out.
	if left == OriginUnknown || right == OriginUnknown {
		return OriginUnknown
	}
	if originCopiesOut(left) || originCopiesOut(right) {
		if left == OriginBorrowed || right == OriginBorrowed {
			return OriginUnknown
		}
		if left == OriginOwned || right == OriginOwned || left == OriginShared || right == OriginShared {
			return OriginShared
		}
		if left == OriginFrameOwned || right == OriginFrameOwned {
			return OriginFrameOwned
		}
		return OriginScratch
	}
	if left == OriginBorrowed || right == OriginBorrowed {
		return OriginBorrowed
	}
	return left
}

func originCopiesOut(origin Origin) bool {
	switch origin {
	case OriginScratch, OriginFrameOwned, OriginShared, OriginUnknown:
		return true
	default:
		return false
	}
}

func (s *scope) assign(name string, local localInfo) bool {
	for scope := s; scope != nil; scope = scope.parent {
		if _, ok := scope.locals[name]; ok {
			scope.locals[name] = local
			return true
		}
	}

	return false
}

func Check(program *ast.Program) (*Info, error) {
	if err := specialize(program); err != nil {
		return nil, err
	}
	c := &checker{
		functions:  make(map[string]*ast.FuncDecl),
		constDecls: map[string]*ast.ConstDecl{},
		consts:     map[string]ConstValue{},
		constState: map[string]int{},
		summaries:  make(map[string][][]resultSource),
		calls:      make(map[*ast.CallExpr][]localInfo),
		info: &Info{
			TupleCopies:   make(map[*ast.ReturnStmt][]bool),
			Funcs:         map[string]FuncSig{},
			Kernels:       map[string]FuncSig{},
			Structs:            map[string]StructSig{},
			Enums:              map[string]EnumSig{},
			EnumVariants:       map[*ast.FieldExpr]EnumVariantRef{},
			ExhaustiveSwitches: map[*ast.SwitchStmt]bool{},
			Consts:             map[string]ConstValue{},
			ConstExprs:    map[ast.Expression]ConstValue{},
			RangeTypes:    map[*ast.ForRangeStmt][]ast.Type{},
			Locals:        map[*ast.FuncDecl]map[string]ast.Type{},
			ExprTypes:     map[ast.Expression]ast.Type{},
			ExprOrigins:   map[ast.Expression]Origin{},
			FunctionRefs: map[ast.Expression]string{},
			CallbackCalls: map[*ast.CallExpr]*ast.FunctionType{},
			ResolvedCalls: map[*ast.CallExpr]FuncSig{},
			PrintCalls:    map[*ast.CallExpr][]ast.Type{},
			AssertCalls:   map[*ast.CallExpr]struct{}{},
			LenCalls:      map[*ast.CallExpr]ast.Type{},
			CapCalls:      map[*ast.CallExpr]ast.Type{},
			AppendCalls:   map[*ast.CallExpr]AppendSig{},
			ReserveCalls:  map[*ast.CallExpr]*ast.ListType{},
			RemoveCalls:   map[*ast.CallExpr]*ast.ListType{},
			PopCalls:      map[*ast.CallExpr]*ast.ListType{},
			CloneCalls:    map[*ast.CallExpr]CloneSig{},
			DeleteCalls:   map[*ast.CallExpr]*ast.MapType{},
			KeysCalls:     map[*ast.CallExpr]*ast.MapType{},
			ValuesCalls:   map[*ast.CallExpr]*ast.MapType{},
			MapLookups:    map[*ast.IndexExpr]*ast.MapType{},
			IOCalls:       map[*ast.CallExpr]IOCallSig{},
			MathCalls:     map[*ast.CallExpr]MathCallSig{},
			HTTPCalls:     map[*ast.CallExpr]HTTPCallSig{},
			GPUCalls:      map[*ast.CallExpr]GPUCallSig{},
			SQLiteCalls:   map[*ast.CallExpr]SQLiteCallSig{},
			JSONCalls:     map[*ast.CallExpr]JSONCallSig{},
			JWTCalls:      map[*ast.CallExpr]JWTCallSig{},
			StringsCalls:  map[*ast.CallExpr]StringsCallSig{},
			StrconvCalls:  map[*ast.CallExpr]StrconvCallSig{},
			FmtCalls:      map[*ast.CallExpr]FmtCallSig{},
			OSCalls:       map[*ast.CallExpr]OSCallSig{},
			BytesCalls:    map[*ast.CallExpr]BytesCallSig{},
			SortCalls:     map[*ast.CallExpr]SortCallSig{},
			RandCalls:     map[*ast.CallExpr]RandCallSig{},
			TestingCalls:  map[*ast.CallExpr]TestingCallSig{},
			NetCalls:      map[*ast.CallExpr]NetCallSig{},
			KernelAxes:    map[string]int{},
		},
	}

	for _, imp := range program.Imports {
		if imp.Path == "sqlite" {
			c.info.UsesSQLite = true
			c.registerSQLiteStructs()
		}
		if imp.Path == "json" {
			c.info.UsesJSON = true
			c.registerJSONStructs()
		}
		if imp.Path == "jwt" {
			c.info.UsesJWT = true
			c.registerJWTStructs()
		}
		if imp.Path == "strings" {
			c.registerStringsStructs()
		}
		if imp.Path == "rand" {
			c.registerRandStructs()
		}
		if imp.Path == "net" {
			c.info.UsesNet = true
			c.registerNetStructs()
		}
	}

	if err := c.collectEnums(program); err != nil {
		return nil, err
	}
	c.normalizeProgramTypes(program)
	if err := c.collectStructs(program); err != nil {
		return nil, err
	}
	if err := c.collectConsts(program); err != nil {
		return nil, err
	}
	if err := c.collectFunctions(program); err != nil {
		return nil, err
	}
	if err := c.checkMain(program); err != nil {
		return nil, err
	}
	for _, fn := range program.Functions {
		var err error
		if len(fn.Contracts) > 0 {
			if err := c.checkContracts(fn); err != nil {
				return nil, err
			}
		}
		if fn.Device {
			err = c.checkDevice(fn)
		} else if fn.Kernel {
			err = c.checkKernelFunc(fn)
		} else {
			err = c.checkFunction(fn)
		}
		if err != nil {
			return nil, err
		}
	}

	// Check this last so more specific errors (such as invalid buffer
	// element types) still point to the operation that failed.
	if c.firstGPUUse != nil && len(c.info.Kernels) == 0 && !c.info.UsesGPULibrary {
		return nil, typeError(*c.firstGPUUse, "GPU operations require a kernel func in the program")
	}

	return c.info, nil
}

func (c *checker) registerSQLiteStructs() {
	if _, ok := c.info.Structs["trux_sqlite_db"]; !ok {
		c.info.Structs["trux_sqlite_db"] = StructSig{
			Name:        "trux_sqlite_db",
			DisplayName: "sqlite.DB",
			Fields:      nil,
			FieldMap:    map[string]ast.Type{},
		}
	}
	if _, ok := c.info.Structs["trux_sqlite_stmt"]; !ok {
		c.info.Structs["trux_sqlite_stmt"] = StructSig{
			Name:        "trux_sqlite_stmt",
			DisplayName: "sqlite.Stmt",
			Fields:      nil,
			FieldMap:    map[string]ast.Type{},
		}
	}
}

func (c *checker) registerJSONStructs() {
	if _, ok := c.info.Structs["trux_json_doc"]; !ok {
		c.info.Structs["trux_json_doc"] = StructSig{
			Name:        "trux_json_doc",
			DisplayName: "json.Doc",
			Fields:      nil,
			FieldMap:    map[string]ast.Type{},
		}
	}
	if _, ok := c.info.Structs["trux_json_val"]; !ok {
		c.info.Structs["trux_json_val"] = StructSig{
			Name:        "trux_json_val",
			DisplayName: "json.Val",
			Fields:      nil,
			FieldMap:    map[string]ast.Type{},
		}
	}
	if _, ok := c.info.Structs["trux_json_mut_doc"]; !ok {
		c.info.Structs["trux_json_mut_doc"] = StructSig{
			Name:        "trux_json_mut_doc",
			DisplayName: "json.MutDoc",
			Fields:      nil,
			FieldMap:    map[string]ast.Type{},
		}
	}
	if _, ok := c.info.Structs["trux_json_mut_val"]; !ok {
		c.info.Structs["trux_json_mut_val"] = StructSig{
			Name:        "trux_json_mut_val",
			DisplayName: "json.MutVal",
			Fields:      nil,
			FieldMap:    map[string]ast.Type{},
		}
	}
}

func (c *checker) registerJWTStructs() {
	if _, ok := c.info.Structs["trux_jwt_claims"]; !ok {
		c.info.Structs["trux_jwt_claims"] = StructSig{
			Name:        "trux_jwt_claims",
			DisplayName: "jwt.Claims",
			Fields:      nil,
			FieldMap:    map[string]ast.Type{},
		}
	}
}

func (c *checker) registerStringsStructs() {
	if _, ok := c.info.Structs["trux_string_builder"]; !ok {
		c.info.Structs["trux_string_builder"] = StructSig{
			Name:        "trux_string_builder",
			DisplayName: "strings.Builder",
			Fields:      nil,
			FieldMap:    map[string]ast.Type{},
		}
	}
}

func (c *checker) collectStructs(program *ast.Program) error {
	for _, st := range program.Structs {
		targetName := st.TargetName()
		if _, exists := c.info.Structs[targetName]; exists {
			return typeError(st.Pos, "duplicate struct %q", st.Name)
		}
		fieldMap := make(map[string]ast.Type, len(st.Fields))
		for _, field := range st.Fields {
			if _, exists := fieldMap[field.Name]; exists {
				return typeError(field.Pos, "duplicate field %q in struct %q", field.Name, st.Name)
			}
			fieldMap[field.Name] = field.Type
		}
		c.info.Structs[targetName] = StructSig{
			Name:        targetName,
			DisplayName: st.Name,
			Fields:      st.Fields,
			FieldMap:    fieldMap,
		}
	}

	for _, st := range program.Structs {
		targetName := st.TargetName()
		sig := c.info.Structs[targetName]
		for i, field := range st.Fields {
			if err := c.validateType(field.Pos, field.Type); err != nil {
				return err
			}
			sig.Fields[i].Type = field.Type
			sig.FieldMap[field.Name] = field.Type
		}
		c.info.Structs[targetName] = sig
	}

	for _, st := range program.Structs {
		visited := map[string]bool{}
		if c.hasValueStructCycle(st.TargetName(), st.TargetName(), visited) {
			return typeError(st.Pos, "invalid recursive struct %q", st.Name)
		}
	}

	return nil
}

func (c *checker) hasValueStructCycle(start string, current string, visited map[string]bool) bool {
	sig, ok := c.info.Structs[current]
	if !ok {
		return false
	}
	for _, field := range sig.Fields {
		for _, embedded := range valueEmbeddedStructs(field.Type) {
			if embedded == start {
				return true
			}
			if !visited[embedded] {
				visited[embedded] = true
				if c.hasValueStructCycle(start, embedded, visited) {
					return true
				}
			}
		}
	}
	return false
}

func valueEmbeddedStructs(typ ast.Type) []string {
	switch typ := typ.(type) {
	case *ast.StructType:
		return []string{typ.TargetName()}
	case *ast.ArrayType:
		return valueEmbeddedStructs(typ.Elem)
	default:
		return nil
	}
}

func (c *checker) collectFunctions(program *ast.Program) error {
	for _, fn := range program.Functions {
		target := c.info.Funcs
		if fn.Kernel {
			target = c.info.Kernels
		}
		if _, exists := c.functions[fn.Name]; exists {
			return typeError(fn.Pos, "duplicate function %q", fn.Name)
		}
		if !fn.Kernel {
			if fn.ReturnType == nil {
				return typeError(fn.Pos, "function %q must declare return type", fn.Name)
			}
			if err := c.validateReturnType(fn.Pos, fn.ReturnType); err != nil {
				return err
			}
		}
		for _, param := range fn.Params {
			if err := c.validateBindingType(param.Pos, param.Type); err != nil {
				return err
			}
			if err := validateMutableParam(fn, param); err != nil {
				return err
			}
		}

		c.functions[fn.Name] = fn
		if fn.Device {
			// Device helpers are neither host callbacks nor launch targets.
			if !kernelLocalType(fn.ReturnType) {
				return typeError(fn.Pos, "device function must return a scalar")
			}
			for _, param := range fn.Params {
				if !kernelLocalType(param.Type) {
					return typeError(param.Pos, "device parameter %q must be a scalar", param.Name)
				}
			}
			continue
		}
		target[fn.Name] = FuncSig{
			Name:       fn.Name,
			Params:     fn.Params,
			ReturnType: fn.ReturnType,
		}
	}

	return nil
}

func (c *checker) checkKernelFunc(fn *ast.FuncDecl) error {
	c.info.Locals[fn] = map[string]ast.Type{}
	locals := newScope(nil)
	for _, param := range fn.Params {
		if _, exists := c.info.Locals[fn][param.Name]; exists {
			return typeError(fn.Pos, "duplicate parameter %q", param.Name)
		}
		if _, ok := param.Type.(*ast.GPUBufferType); !ok && !kernelLocalType(param.Type) {
			return typeError(param.Pos, "kernel parameter %q has unsupported type %s", param.Name, param.Type)
		}
		c.info.Locals[fn][param.Name] = param.Type
		locals.locals[param.Name] = localInfo{typ: param.Type, origin: OriginOwned}
	}
	for _, stmt := range fn.Body.Statements {
		if err := c.checkKernelStmt(fn, locals, stmt); err != nil {
			return err
		}
	}
	return nil
}

func (c *checker) checkMain(program *ast.Program) error {
	sig, ok := c.info.Funcs["main"]
	if !ok {
		pos := token.Position{Line: 1, Column: 1}
		if len(program.Functions) > 0 {
			pos = program.Functions[0].Pos
		}
		return typeError(pos, "missing main function")
	}
	if len(sig.Params) != 0 {
		return typeError(findFunc(program, "main").Pos, "main must not have parameters")
	}
	if !ast.TypeEqual(sig.ReturnType, ast.IntType) {
		return typeError(findFunc(program, "main").Pos, "main must return int")
	}

	return nil
}

func (c *checker) checkFunc(fn *ast.FuncDecl) error {
	c.info.Locals[fn] = map[string]ast.Type{}
	locals := newScope(nil)

	for i, param := range fn.Params {
		if _, exists := c.info.Locals[fn][param.Name]; exists {
			return typeError(fn.Pos, "duplicate parameter %q", param.Name)
		}
		c.info.Locals[fn][param.Name] = param.Type
		locals.locals[param.Name] = localInfo{
			typ:    param.Type,
			origin: c.originForParam(param),
			source: resultSource{param: i + 1},
		}
	}

	for _, stmt := range fn.Body.Statements {
		if err := c.checkStmt(fn, locals, stmt); err != nil {
			return err
		}
	}
	if !c.blockTerminates(fn.Body) {
		return typeError(fn.Pos, "function %q must return on all paths", fn.Name)
	}

	return nil
}

func (c *checker) blockTerminates(block ast.Block) bool {
	for _, stmt := range block.Statements {
		if c.stmtTerminates(stmt) {
			return true
		}
	}

	return false
}

func (c *checker) stmtTerminates(stmt ast.Statement) bool {
	switch stmt := stmt.(type) {
	case *ast.ReturnStmt:
		return true
	case *ast.IfStmt:
		return stmt.Else != nil && c.blockTerminates(stmt.Then) && c.blockTerminates(*stmt.Else)
	case *ast.SwitchStmt:
		if !c.info.ExhaustiveSwitches[stmt] || len(stmt.Cases) == 0 {
			return false
		}
		for _, sc := range stmt.Cases {
			if !c.blockTerminates(sc.Body) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func (c *checker) checkStmtList(fn *ast.FuncDecl, locals *scope, stmts []ast.Statement) (bool, error) {
	reachesEnd := true
	for _, stmt := range stmts {
		if !reachesEnd {
			saved := snapshotOrigins(locals)
			c.deadCode++
			err := c.checkStmt(fn, locals, stmt)
			c.deadCode--
			restoreOrigins(locals, saved)
			if err != nil {
				return false, err
			}
			continue
		}
		if err := c.checkStmt(fn, locals, stmt); err != nil {
			return false, err
		}
		if !c.reachesEnd {
			reachesEnd = false
		}
	}
	return reachesEnd, nil
}

func (c *checker) noteLoopJump(continues bool) {
	if c.deadCode > 0 || len(c.loops) == 0 {
		return
	}
	frame := c.loops[len(c.loops)-1]
	snap := snapshotOrigins(frame.scope)
	if continues {
		frame.continues = append(frame.continues, snap)
		return
	}
	frame.breaks = append(frame.breaks, snap)
}

func (c *checker) checkMultiValueExpr(locals *scope, expr ast.Expression) (ast.Type, error) {
	if idx, ok := expr.(*ast.IndexExpr); ok {
		collectionType, err := c.checkExpr(locals, idx.Collection, false)
		if err != nil {
			return nil, err
		}
		if mapType, isMap := collectionType.(*ast.MapType); isMap {
			keyType, err := c.checkExpr(locals, idx.Index, false)
			if err != nil {
				return nil, err
			}
			keyType = c.coerceNil(idx.Index, keyType, mapType.Key)
			if !ast.TypeEqual(keyType, mapType.Key) {
				return nil, typeError(idx.Index.Pos(), "map key has type %s, want %s", keyType, mapType.Key)
			}
			tupleType := &ast.TupleType{Types: []ast.Type{mapType.Value, ast.BoolType}}
			c.info.MapLookups[idx] = mapType
			c.setExpr(idx, tupleType, c.indexOrigin(mapType, c.exprOrigin(idx.Collection)))
			return tupleType, nil
		}
	}
	return c.checkExpr(locals, expr, false)
}

func (c *checker) coerceNil(expr ast.Expression, got ast.Type, want ast.Type) ast.Type {
	if _, isNil := expr.(*ast.NilLiteral); isNil {
		if _, isPtr := want.(*ast.PointerType); isPtr {
			c.setExpr(expr, want, OriginOwned)
			return want
		}
	}
	if ast.TypeEqual(want, ast.Int32Type) && ast.TypeEqual(got, ast.IntType) {
		switch lit := expr.(type) {
		case *ast.IntLiteral:
			if _, err := strconv.ParseInt(lit.Value, 10, 32); err == nil {
				c.setExpr(expr, ast.Int32Type, OriginOwned)
				return ast.Int32Type
			}
		case *ast.UnaryExpr:
			if lit.Operator == "-" {
				if inner, ok := lit.Operand.(*ast.IntLiteral); ok {
					if _, err := strconv.ParseInt("-"+inner.Value, 10, 32); err == nil {
						c.setExpr(inner, ast.Int32Type, OriginOwned)
						c.setExpr(lit, ast.Int32Type, OriginOwned)
						return ast.Int32Type
					}
				}
			} else if lit.Operator == "~" {
				if inner, ok := lit.Operand.(*ast.IntLiteral); ok {
					if _, err := strconv.ParseInt(inner.Value, 10, 32); err == nil {
						c.setExpr(inner, ast.Int32Type, OriginOwned)
						c.setExpr(lit, ast.Int32Type, OriginOwned)
						return ast.Int32Type
					}
				}
			}
		}
	}
	if ast.TypeEqual(want, ast.Uint8Type) && ast.TypeEqual(got, ast.IntType) {
		switch lit := expr.(type) {
		case *ast.IntLiteral:
			if _, err := strconv.ParseUint(lit.Value, 10, 8); err == nil {
				c.setExpr(expr, ast.Uint8Type, OriginOwned)
				return ast.Uint8Type
			}
		case *ast.UnaryExpr:
			if lit.Operator == "~" {
				if inner, ok := lit.Operand.(*ast.IntLiteral); ok {
					if _, err := strconv.ParseUint(inner.Value, 10, 8); err == nil {
						c.setExpr(inner, ast.Uint8Type, OriginOwned)
						c.setExpr(lit, ast.Uint8Type, OriginOwned)
						return ast.Uint8Type
					}
				}
			}
		}
	}
	if ast.TypeEqual(want, ast.Uint32Type) && ast.TypeEqual(got, ast.IntType) {
		switch lit := expr.(type) {
		case *ast.IntLiteral:
			if _, err := strconv.ParseUint(lit.Value, 10, 32); err == nil {
				c.setExpr(expr, ast.Uint32Type, OriginOwned)
				return ast.Uint32Type
			}
		case *ast.UnaryExpr:
			if lit.Operator == "~" {
				if inner, ok := lit.Operand.(*ast.IntLiteral); ok {
					if _, err := strconv.ParseUint(inner.Value, 10, 32); err == nil {
						c.setExpr(inner, ast.Uint32Type, OriginOwned)
						c.setExpr(lit, ast.Uint32Type, OriginOwned)
						return ast.Uint32Type
					}
				}
			}
		}
	}
	if ast.TypeEqual(want, ast.Float32Type) && ast.TypeEqual(got, ast.FloatType) {
		switch lit := expr.(type) {
		case *ast.FloatLiteral:
			c.setExpr(expr, ast.Float32Type, OriginOwned)
			return ast.Float32Type
		case *ast.UnaryExpr:
			if lit.Operator == "-" {
				if inner, ok := lit.Operand.(*ast.FloatLiteral); ok {
					c.setExpr(inner, ast.Float32Type, OriginOwned)
					c.setExpr(lit, ast.Float32Type, OriginOwned)
					return ast.Float32Type
				}
			}
		}
	}
	return got
}

func (c *checker) isAddressable(expr ast.Expression) bool {
	switch expr := expr.(type) {
	case *ast.IdentExpr:
		return true
	case *ast.IndexExpr:
		if _, isMap := c.info.ExprTypes[expr.Collection].(*ast.MapType); isMap {
			return false
		}
		return !ast.TypeEqual(c.info.ExprTypes[expr.Collection], ast.StringType)
	case *ast.FieldExpr:
		if _, isPtr := c.info.ExprTypes[expr.Object].(*ast.PointerType); isPtr {
			return true
		}
		return c.isAddressable(expr.Object)
	case *ast.UnaryExpr:
		return expr.Operator == "*"
	default:
		return false
	}
}

func (c *checker) addressTargetOrigin(expr ast.Expression) Origin {
	for {
		switch target := expr.(type) {
		case *ast.FieldExpr:
			if _, pointer := c.info.ExprTypes[target.Object].(*ast.PointerType); pointer {
				return c.exprOrigin(target.Object)
			}
			expr = target.Object
		case *ast.UnaryExpr:
			return c.exprOrigin(target.Operand)
		case *ast.IndexExpr:
			return c.exprOrigin(target.Collection)
		default:
			return OriginScratch
		}
	}
}

// A field write or a writable pointer can modify the underlying element
// even if the field itself is a scalar with no ownership metadata.
func (c *checker) checkWritableStorage(expr ast.Expression) error {
	switch e := expr.(type) {
	case *ast.FieldExpr:
		return c.checkWritableStorage(e.Object)
	case *ast.IndexExpr:
		return c.checkCanMutate(e.Collection)
	}
	if isMutableCollection(c.info.ExprTypes[expr]) {
		return c.checkCanMutate(expr)
	}
	return nil
}

func (c *checker) checkStmt(fn *ast.FuncDecl, locals *scope, stmt ast.Statement) error {
	c.reachesEnd = true
	switch stmt := stmt.(type) {
	case *ast.LetStmt:
		if len(stmt.Bindings) > 1 {
			valType, err := c.checkMultiValueExpr(locals, stmt.Value)
			if err != nil {
				return err
			}
			tuple, ok := valType.(*ast.TupleType)
			if !ok {
				return typeError(stmt.Value.Pos(), "cannot unpack non-tuple type %s into %d variables", valType, len(stmt.Bindings))
			}
			if len(stmt.Bindings) != len(tuple.Types) {
				return typeError(stmt.Start, "cannot unpack %d values into %d variables", len(tuple.Types), len(stmt.Bindings))
			}
			for i, binding := range stmt.Bindings {
				elemType := tuple.Types[i]
				if binding.Name == "_" {
					if binding.Type != nil {
						if err := c.validateType(binding.Pos, binding.Type); err != nil {
							return err
						}
						if !ast.TypeEqual(binding.Type, elemType) {
							return typeError(binding.Pos, "cannot discard %s with type %s", elemType, binding.Type)
						}
					}
					continue
				}
				if _, exists := locals.locals[binding.Name]; exists {
					return typeError(binding.Pos, "duplicate local variable %q", binding.Name)
				}
				if binding.Type != nil {
					if err := c.validateType(binding.Pos, binding.Type); err != nil {
						return err
					}
					if !ast.TypeEqual(binding.Type, elemType) {
						return typeError(binding.Pos, "cannot assign %s to %s", elemType, binding.Type)
					}
				}
				if _, exists := c.info.Locals[fn][binding.Name]; !exists {
					c.info.Locals[fn][binding.Name] = elemType
				}
				locals.locals[binding.Name] = c.unpackedValue(stmt.Value, i, elemType)
			}
			return nil
		}
		if stmt.Name == "_" {
			valType, err := c.checkExpr(locals, stmt.Value, false)
			if err != nil {
				return err
			}
			if stmt.Type != nil {
				if err := c.validateBindingType(stmt.Start, stmt.Type); err != nil {
					return err
				}
				valType = c.coerceNil(stmt.Value, valType, stmt.Type)
				if !ast.TypeEqual(valType, stmt.Type) {
					return typeError(stmt.Start, "cannot assign %s to _ of type %s", valType, stmt.Type)
				}
			}
			return nil
		}
		if _, exists := locals.locals[stmt.Name]; exists {
			return typeError(stmt.Start, "duplicate local variable %q", stmt.Name)
		}
		if stmt.Type != nil {
			if err := c.validateBindingType(stmt.Start, stmt.Type); err != nil {
				return err
			}
		} else if _, isNil := stmt.Value.(*ast.NilLiteral); isNil {
			return typeError(stmt.Value.Pos(), "cannot infer type of nil; specify an explicit type")
		}

		valueType, err := c.checkLetValue(locals, stmt.Type, stmt.Value)
		if err != nil {
			return err
		}
		declaredType := stmt.Type
		if declaredType == nil {
			if _, isTuple := valueType.(*ast.TupleType); isTuple {
				return typeError(stmt.Value.Pos(), "cannot assign %s to single variable %q", valueType, stmt.Name)
			}
			declaredType = valueType
		} else {
			valueType = c.coerceNil(stmt.Value, valueType, declaredType)
			if !ast.TypeEqual(valueType, declaredType) {
				return typeError(stmt.Value.Pos(), "cannot assign %s to %s", valueType, declaredType)
			}
		}

		if _, exists := c.info.Locals[fn][stmt.Name]; !exists {
			c.info.Locals[fn][stmt.Name] = declaredType
		}
		locals.locals[stmt.Name] = localInfo{
			typ:    declaredType,
			origin: c.exprOrigin(stmt.Value),
			fields: c.fieldsOf(locals, stmt.Value),
			source: c.sourceOf(locals, stmt.Value),
		}
		return nil
	case *ast.ConstStmt:
		if stmt.Name == "_" {
			return typeError(stmt.Start, "cannot declare constant named _")
		}
		if _, exists := locals.locals[stmt.Name]; exists {
			return typeError(stmt.Start, "duplicate local variable %q", stmt.Name)
		}
		if stmt.Type != nil {
			if err := c.validateType(stmt.Start, stmt.Type); err != nil {
				return err
			}
			if !isConstType(stmt.Type) {
				return typeError(stmt.Start, "constant %q has unsupported type %s", stmt.Name, stmt.Type)
			}
		}
		val, err := c.evalConstExpr(locals, stmt.Value, stmt.Type)
		if err != nil {
			return err
		}
		if stmt.Type != nil && !ast.TypeEqual(val.Type, stmt.Type) {
			return typeError(stmt.Value.Pos(), "cannot assign %s to constant %q of type %s", val.Type, stmt.Name, stmt.Type)
		}
		if !isConstType(val.Type) {
			return typeError(stmt.Start, "constant %q has unsupported type %s", stmt.Name, val.Type)
		}
		locals.locals[stmt.Name] = localInfo{
			typ:      val.Type,
			origin:   OriginOwned,
			isConst:  true,
			constVal: val,
		}
		return nil
	case *ast.AssignStmt:
		if len(stmt.Targets) > 1 {
			valueType, err := c.checkMultiValueExpr(locals, stmt.Value)
			if err != nil {
				return err
			}
			tuple, ok := valueType.(*ast.TupleType)
			if !ok {
				return typeError(stmt.Value.Pos(), "cannot unpack non-tuple type %s into %d variables", valueType, len(stmt.Targets))
			}
			if len(stmt.Targets) != len(tuple.Types) {
				return typeError(stmt.Start, "cannot unpack %d values into %d variables", len(tuple.Types), len(stmt.Targets))
			}
			for i, target := range stmt.Targets {
				elemType := tuple.Types[i]
				if target.Name == "_" {
					continue
				}
				local, ok := locals.lookup(target.Name)
				if !ok {
					if _, isTopConst := c.consts[target.Name]; isTopConst {
						return typeError(target.Pos, "cannot assign to constant %q", target.Name)
					}
					return typeError(target.Pos, "undefined variable %q", target.Name)
				}
				if local.isConst {
					return typeError(target.Pos, "cannot assign to constant %q", target.Name)
				}
				if !ast.TypeEqual(elemType, local.typ) {
					return typeError(target.Pos, "cannot assign %s to %s", elemType, local.typ)
				}
				result := c.unpackedValue(stmt.Value, i, elemType)
				local.fields, local.origin, local.source = result.fields, result.origin, result.source
				if len(local.addressed) > 0 && (local.origin == OriginBorrowed || local.origin == OriginUnknown) {
					return typeError(target.Pos, "cannot assign a borrowed value through an addressable alias")
				}
				locals.assign(target.Name, local)
			}
			return nil
		}
		if stmt.Name == "_" {
			if stmt.Operator != "" {
				return typeError(stmt.Start, "cannot use compound assignment with _")
			}
			_, err := c.checkExpr(locals, stmt.Value, false)
			return err
		}
		local, ok := locals.lookup(stmt.Name)
		if !ok {
			if _, isTopConst := c.consts[stmt.Name]; isTopConst {
				return typeError(stmt.Start, "cannot assign to constant %q", stmt.Name)
			}
			return typeError(stmt.Start, "undefined variable %q", stmt.Name)
		}
		if local.isConst {
			return typeError(stmt.Start, "cannot assign to constant %q", stmt.Name)
		}
		valueType, err := c.checkExpr(locals, stmt.Value, false)
		if err != nil {
			return err
		}
		valueType = c.coerceNil(stmt.Value, valueType, local.typ)
		if stmt.Operator != "" {
			resType, err := binaryType(stmt.Start, stmt.Operator, local.typ, valueType)
			if err != nil {
				return err
			}
			if !ast.TypeEqual(resType, local.typ) {
				return typeError(stmt.Value.Pos(), "cannot assign %s to %s", resType, local.typ)
			}
			if stmt.Operator == "+" && ast.TypeEqual(local.typ, ast.StringType) {
				local.source = resultSource{}
				local.fields = nil
				local.origin = OriginScratch
			}
			locals.assign(stmt.Name, local)
			return nil
		}
		if !ast.TypeEqual(valueType, local.typ) {
			return typeError(stmt.Value.Pos(), "cannot assign %s to %s", valueType, local.typ)
		}
		if len(local.addressed) > 0 {
			if err := c.checkCollectionStore(stmt.Value); err != nil {
				return err
			}
		}
		local.source = c.sourceOf(locals, stmt.Value)
		local.fields = c.fieldsOf(locals, stmt.Value)
		local.origin = c.exprOrigin(stmt.Value)
		locals.assign(stmt.Name, local)
		return nil
	case *ast.IndexAssignStmt:
		collectionType, err := c.checkExpr(locals, stmt.Target.Collection, false)
		if err != nil {
			return err
		}
		indexType, err := c.checkExpr(locals, stmt.Target.Index, false)
		if err != nil {
			return err
		}
		if mapType, isMap := collectionType.(*ast.MapType); isMap {
			indexType = c.coerceNil(stmt.Target.Index, indexType, mapType.Key)
			if !ast.TypeEqual(indexType, mapType.Key) {
				return typeError(stmt.Target.Index.Pos(), "map key has type %s, want %s", indexType, mapType.Key)
			}
			if err := c.checkCanMutate(stmt.Target.Collection); err != nil {
				return err
			}
			valueType, err := c.checkExpr(locals, stmt.Value, false)
			if err != nil {
				return err
			}
			valueType = c.coerceNil(stmt.Value, valueType, mapType.Value)
			if stmt.Operator != "" {
				resType, err := binaryType(stmt.Start, stmt.Operator, mapType.Value, valueType)
				if err != nil {
					return err
				}
				if !ast.TypeEqual(resType, mapType.Value) {
					return typeError(stmt.Value.Pos(), "cannot assign %s to %s map value", resType, mapType.Value)
				}
			} else if !ast.TypeEqual(valueType, mapType.Value) {
				return typeError(stmt.Value.Pos(), "cannot assign %s to %s map value", valueType, mapType.Value)
			}
			if err := c.checkCollectionStore(stmt.Value); err != nil {
				return err
			}
			c.setExpr(stmt.Target, mapType.Value, c.indexOrigin(mapType, c.exprOrigin(stmt.Target.Collection)))
			return nil
		}
		if !ast.TypeEqual(indexType, ast.IntType) {
			return typeError(stmt.Target.Index.Pos(), "index must be int, got %s", indexType)
		}
		if ast.TypeEqual(collectionType, ast.StringType) {
			return typeError(stmt.Target.Pos(), "cannot assign through string index")
		}
		elemType, ok := ast.ElementType(collectionType)
		if !ok {
			return typeError(stmt.Target.Collection.Pos(), "cannot index %s", collectionType)
		}
		if err := c.checkCanMutate(stmt.Target.Collection); err != nil {
			return err
		}
		valueType, err := c.checkExpr(locals, stmt.Value, false)
		if err != nil {
			return err
		}
		valueType = c.coerceNil(stmt.Value, valueType, elemType)
		if stmt.Operator != "" {
			resType, err := binaryType(stmt.Start, stmt.Operator, elemType, valueType)
			if err != nil {
				return err
			}
			if !ast.TypeEqual(resType, elemType) {
				return typeError(stmt.Value.Pos(), "cannot assign %s to %s element", resType, elemType)
			}
		} else if !ast.TypeEqual(valueType, elemType) {
			return typeError(stmt.Value.Pos(), "cannot assign %s to %s element", valueType, elemType)
		}
		if err := c.checkCollectionStore(stmt.Value); err != nil {
			return err
		}
		c.setExpr(stmt.Target, elemType, c.indexOrigin(collectionType, c.exprOrigin(stmt.Target.Collection)))
		return nil
	case *ast.FieldAssignStmt:
		fieldType, err := c.checkExpr(locals, stmt.Target, false)
		if err != nil {
			return err
		}
		if _, isPtr := c.info.ExprTypes[stmt.Target.Object].(*ast.PointerType); !isPtr && !c.isAddressable(stmt.Target.Object) {
			return typeError(stmt.Target.Pos(), "cannot assign to field %q of non-addressable struct value", stmt.Target.Field)
		}
		if err := c.checkWritableStorage(stmt.Target); err != nil {
			return err
		}
		valueType, err := c.checkExpr(locals, stmt.Value, false)
		if err != nil {
			return err
		}
		valueType = c.coerceNil(stmt.Value, valueType, fieldType)
		if stmt.Operator != "" {
			resType, err := binaryType(stmt.Start, stmt.Operator, fieldType, valueType)
			if err != nil {
				return err
			}
			if !ast.TypeEqual(resType, fieldType) {
				return typeError(stmt.Value.Pos(), "cannot assign %s to field %q of type %s", resType, stmt.Target.Field, fieldType)
			}
			if stmt.Operator == "+" && ast.TypeEqual(fieldType, ast.StringType) {
				if root, path, ok := c.fieldPath(stmt.Target); ok {
					local, _ := locals.lookup(root)
					local.fields = local.fields.replace(path, OriginScratch, nil)
					local.origin = joinOrigin(local.origin, OriginScratch)
					locals.assign(root, local)
				}
			}
			return nil
		}
		if !ast.TypeEqual(valueType, fieldType) {
			return typeError(stmt.Value.Pos(), "cannot assign %s to field %q of type %s", valueType, stmt.Target.Field, fieldType)
		}
		if c.isDynamicType(fieldType) {
			return c.storeField(locals, stmt.Target, stmt.Value)
		}
		return nil
	case *ast.DerefAssignStmt:
		ptrType, err := c.checkExpr(locals, stmt.Target.Operand, false)
		if err != nil {
			return err
		}
		ptr, ok := ptrType.(*ast.PointerType)
		if !ok {
			return typeError(stmt.Target.Pos(), "cannot dereference non-pointer type %s", ptrType)
		}
		c.setExpr(stmt.Target, ptr.Elem, OriginOwned)
		valueType, err := c.checkExpr(locals, stmt.Value, false)
		if err != nil {
			return err
		}
		valueType = c.coerceNil(stmt.Value, valueType, ptr.Elem)
		if stmt.Operator != "" {
			resType, err := binaryType(stmt.Start, stmt.Operator, ptr.Elem, valueType)
			if err != nil {
				return err
			}
			if !ast.TypeEqual(resType, ptr.Elem) {
				return typeError(stmt.Value.Pos(), "cannot assign %s to %s", resType, ptr.Elem)
			}
			return nil
		}
		if !ast.TypeEqual(valueType, ptr.Elem) {
			return typeError(stmt.Value.Pos(), "cannot assign %s to %s", valueType, ptr.Elem)
		}
		return c.checkCollectionStore(stmt.Value)
	case *ast.ReturnStmt:
		values := stmt.Values
		if len(values) == 0 && stmt.Value != nil {
			values = []ast.Expression{stmt.Value}
		}
		if fn.ReturnType == nil {
			if len(values) > 0 {
				return typeError(stmt.Start, "cannot return value from void function")
			}
			c.reachesEnd = false
			return nil
		}
		if tuple, isTuple := fn.ReturnType.(*ast.TupleType); isTuple {
			if len(values) == 1 {
				valType, err := c.checkExpr(locals, values[0], false)
				if err != nil {
					return err
				}
				if !ast.TypeEqual(valType, tuple) {
					return typeError(values[0].Pos(), "cannot return %s from function returning %s", valType, tuple)
				}
			} else {
				if len(values) != len(tuple.Types) {
					return typeError(stmt.Start, "function returns %d values, but return statement has %d", len(tuple.Types), len(values))
				}
				for i, valExpr := range values {
					valType, err := c.checkExpr(locals, valExpr, false)
					if err != nil {
						return err
					}
					valType = c.coerceNil(valExpr, valType, tuple.Types[i])
					if !ast.TypeEqual(valType, tuple.Types[i]) {
						return typeError(valExpr.Pos(), "cannot return %s from function returning %s", valType, tuple.Types[i])
					}
				}
			}
		} else {
			if len(values) != 1 {
				return typeError(stmt.Start, "function returns 1 value, but return statement has %d", len(values))
			}
			valueType, err := c.checkExpr(locals, values[0], false)
			if err != nil {
				return err
			}
			valueType = c.coerceNil(values[0], valueType, fn.ReturnType)
			if !ast.TypeEqual(valueType, fn.ReturnType) {
				return typeError(values[0].Pos(), "cannot return %s from function returning %s", valueType, fn.ReturnType)
			}
		}
		c.recordExit(locals, stmt, values)
		c.reachesEnd = false
		return nil
	case *ast.IfStmt:
		conditionType, err := c.checkExpr(locals, stmt.Condition, false)
		if err != nil {
			return err
		}
		if !ast.TypeEqual(conditionType, ast.BoolType) {
			return typeError(stmt.Condition.Pos(), "if condition must be bool, got %s", conditionType)
		}
		before := snapshotOrigins(locals)
		thenScope := newScope(locals)
		thenReaches, err := c.checkStmtList(fn, thenScope, stmt.Then.Statements)
		if err != nil {
			return err
		}
		afterThen := snapshotOrigins(locals)
		restoreOrigins(locals, before)
		exits := []originSnap{}
		if thenReaches {
			exits = append(exits, afterThen)
		}
		if stmt.Else != nil {
			elseScope := newScope(locals)
			elseReaches, err := c.checkStmtList(fn, elseScope, stmt.Else.Statements)
			if err != nil {
				return err
			}
			if elseReaches {
				exits = append(exits, snapshotOrigins(locals))
			}
			restoreOrigins(locals, before)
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
	case *ast.SwitchStmt:
		return c.checkSwitchStmt(fn, locals, stmt)
	case *ast.ForStmt:
		loopScope := newScope(locals)
		if stmt.Init != nil {
			if err := c.checkStmt(fn, loopScope, stmt.Init); err != nil {
				return err
			}
		}
		if len(stmt.Contracts) > 0 {
			if err := c.checkLoopContracts(loopScope, stmt.Contracts); err != nil {
				return err
			}
		}
		return c.checkLoop(fn, loopScope, stmt.Condition, stmt.Body, stmt.Post)
	case *ast.ForRangeStmt:
		return c.checkRangeLoop(fn, locals, stmt)
	case *ast.BreakStmt:
		if c.loopDepth == 0 {
			return typeError(stmt.Start, "break outside of a loop")
		}
		c.noteLoopJump(false)
		c.reachesEnd = false
		return nil
	case *ast.ContinueStmt:
		if c.loopDepth == 0 {
			return typeError(stmt.Start, "continue outside of a loop")
		}
		c.noteLoopJump(true)
		c.reachesEnd = false
		return nil
	case *ast.DeferStmt:
		if _, err := c.checkExpr(locals, stmt.Call, true); err != nil {
			return err
		}
		return nil
	case *ast.ExprStmt:
		typ, err := c.checkExpr(locals, stmt.Expr, true)
		if err != nil {
			return err
		}
		if call, ok := stmt.Expr.(*ast.CallExpr); ok && call.Package == "" && (call.Callee == "print" || call.Callee == "assert" || call.Callee == "delete" || call.Callee == "reserve") {
			return nil
		}
		if _, isTuple := typ.(*ast.TupleType); isTuple {
			return typeError(stmt.Pos(), "result of multi-value call must be assigned or discarded with _")
		}
		if ast.TypeEqual(typ, ast.ErrorType) {
			return typeError(stmt.Pos(), "result of call returning error must be handled or assigned to _")
		}
		return nil
	default:
		return typeError(stmt.Pos(), "unsupported statement %T", stmt)
	}
}

func (c *checker) checkRangeLoop(fn *ast.FuncDecl, locals *scope, stmt *ast.ForRangeStmt) error {
	iterType, err := c.checkExpr(locals, stmt.Iterable, false)
	if err != nil {
		return err
	}
	iterOrigin := c.exprOrigin(stmt.Iterable)

	var bindingTypes []ast.Type
	var bindingOrigins []Origin
	switch {
	case ast.TypeEqual(iterType, ast.IntType):
		if len(stmt.Bindings) != 1 {
			return typeError(stmt.Start, "cannot range with %d variables over int", len(stmt.Bindings))
		}
		bindingTypes = []ast.Type{ast.IntType}
		bindingOrigins = []Origin{OriginOwned}
	case ast.TypeEqual(iterType, ast.StringType):
		if len(stmt.Bindings) == 1 {
			bindingTypes = []ast.Type{ast.StringType}
			bindingOrigins = []Origin{iterOrigin}
		} else {
			bindingTypes = []ast.Type{ast.IntType, ast.StringType}
			bindingOrigins = []Origin{OriginOwned, iterOrigin}
		}
	default:
		if mapType, isMap := iterType.(*ast.MapType); isMap {
			keyOrigin := OriginOwned
			if c.isDynamicType(mapType.Key) {
				keyOrigin = iterOrigin
			}
			valOrigin := c.indexOrigin(mapType, iterOrigin)
			if len(stmt.Bindings) == 1 {
				bindingTypes = []ast.Type{mapType.Key}
				bindingOrigins = []Origin{keyOrigin}
			} else {
				bindingTypes = []ast.Type{mapType.Key, mapType.Value}
				bindingOrigins = []Origin{keyOrigin, valOrigin}
			}
		} else if elemType, ok := ast.ElementType(iterType); ok {
			elemOrigin := c.indexOrigin(iterType, iterOrigin)
			if len(stmt.Bindings) == 1 {
				bindingTypes = []ast.Type{elemType}
				bindingOrigins = []Origin{elemOrigin}
			} else {
				bindingTypes = []ast.Type{ast.IntType, elemType}
				bindingOrigins = []Origin{OriginOwned, elemOrigin}
			}
		} else {
			return typeError(stmt.Iterable.Pos(), "cannot range over type %s", iterType)
		}
	}

	loopScope := newScope(locals)
	seen := map[string]struct{}{}
	for i, b := range stmt.Bindings {
		if b.Type != nil {
			if err := c.validateType(b.Pos, b.Type); err != nil {
				return err
			}
			if !ast.TypeEqual(b.Type, bindingTypes[i]) {
				return typeError(b.Pos, "range variable %q has type %s, want %s", b.Name, b.Type, bindingTypes[i])
			}
		}
		if b.Name == "_" {
			continue
		}
		if _, dup := seen[b.Name]; dup {
			return typeError(b.Pos, "duplicate local variable %q", b.Name)
		}
		seen[b.Name] = struct{}{}
		if _, exists := c.info.Locals[fn][b.Name]; !exists {
			c.info.Locals[fn][b.Name] = bindingTypes[i]
		}
		loopScope.locals[b.Name] = localInfo{
			typ:    bindingTypes[i],
			origin: bindingOrigins[i],
		}
	}
	c.info.RangeTypes[stmt] = bindingTypes

	return c.checkLoop(fn, loopScope, nil, stmt.Body, nil)
}

func (c *checker) checkLoop(fn *ast.FuncDecl, loopScope *scope, condition ast.Expression, body ast.Block, post ast.Statement) error {
	frame := &loopExit{scope: loopScope}
	c.loops = append(c.loops, frame)
	c.loopDepth++
	defer func() {
		c.loopDepth--
		c.loops = c.loops[:len(c.loops)-1]
	}()

	// An assignment in one iteration can change the ownership seen by
	// later iterations. Recheck only when the loop header gains a new origin.
	for {
		if condition != nil {
			conditionType, err := c.checkExpr(loopScope, condition, false)
			if err != nil {
				return err
			}
			if !ast.TypeEqual(conditionType, ast.BoolType) {
				return typeError(condition.Pos(), "for condition must be bool, got %s", conditionType)
			}
		}
		header := snapshotOrigins(loopScope)
		frame.breaks, frame.continues = nil, nil
		bodyReaches, err := c.checkStmtList(fn, newScope(loopScope), body.Statements)
		if err != nil {
			return err
		}
		incoming := frame.continues
		if bodyReaches {
			incoming = append(incoming, snapshotOrigins(loopScope))
		}
		joinExitOrigins(loopScope, incoming)
		// Even when every path breaks or returns, lowering still needs
		// type information for the post. Discard its effects in that case.
		if post != nil {
			if err := c.checkStmt(fn, loopScope, post); err != nil {
				return err
			}
		}
		if len(incoming) > 0 && joinOrigins(loopScope, header, snapshotOrigins(loopScope)) {
			continue
		}
		joinExitOrigins(loopScope, append(frame.breaks, header))
		c.reachesEnd = true
		return nil
	}
}

func kernelElement(t ast.Type) (ast.Type, bool) {
	switch v := t.(type) {
	case *ast.GPUBufferType:
		return v.Elem, true
	case *ast.ArrayType:
		return v.Elem, true
	}
	return nil, false
}

func (c *checker) checkKernelStmt(fn *ast.FuncDecl, locals *scope, stmt ast.Statement) error {
	if loop, ok := stmt.(*ast.ForStmt); ok && len(loop.Contracts) > 0 {
		return typeError(loop.Pos(), "loop contracts require a host function")
	}
	switch stmt := stmt.(type) {
	case *ast.LetStmt:
		if _, exists := locals.locals[stmt.Name]; exists {
			return typeError(stmt.Start, "duplicate local variable %q", stmt.Name)
		}
		if call, ok := stmt.Value.(*ast.CallExpr); ok && call.Package == "gpu" && call.Callee == "shared" {
			arr, fixed := stmt.Type.(*ast.ArrayType)
			if !fn.Kernel || len(call.Args) != 0 || !fixed || arr.Length < 1 || !gpuScalarType(arr.Elem) || len(stmt.Bindings) != 1 || stmt.Name == "_" {
				return typeError(stmt.Start, "gpu.shared() requires a named fixed-size numeric array in a kernel")
			}
			c.info.GPUCalls[call] = GPUCallSig{Kind: GPUCallShared}
			c.setExpr(call, arr, OriginOwned)
			c.info.Locals[fn][stmt.Name] = arr
			locals.locals[stmt.Name] = localInfo{typ: arr, origin: OriginOwned}
			return nil
		}
		if stmt.Type != nil && !kernelLocalType(stmt.Type) {
			return typeError(stmt.Start, "kernel local %q has unsupported type %s", stmt.Name, stmt.Type)
		}
		valueType, err := c.checkKernelExpr(locals, stmt.Value)
		if err != nil {
			return err
		}
		declaredType := stmt.Type
		if declaredType == nil {
			if !kernelLocalType(valueType) {
				return typeError(stmt.Start, "kernel local %q has unsupported type %s", stmt.Name, valueType)
			}
			declaredType = valueType
		} else {
			valueType = c.coerceNil(stmt.Value, valueType, declaredType)
			if !ast.TypeEqual(valueType, declaredType) {
				return typeError(stmt.Value.Pos(), "cannot assign %s to %s", valueType, declaredType)
			}
		}
		c.info.Locals[fn][stmt.Name] = declaredType
		locals.locals[stmt.Name] = localInfo{typ: declaredType, origin: OriginOwned}
		return nil
	case *ast.ConstStmt:
		if stmt.Name == "_" {
			return typeError(stmt.Start, "cannot declare constant named _")
		}
		if _, exists := locals.locals[stmt.Name]; exists {
			return typeError(stmt.Start, "duplicate local variable %q", stmt.Name)
		}
		if stmt.Type != nil && !kernelLocalType(stmt.Type) {
			return typeError(stmt.Start, "kernel constant %q has unsupported type %s", stmt.Name, stmt.Type)
		}
		val, err := c.evalConstExpr(locals, stmt.Value, stmt.Type)
		if err != nil {
			return err
		}
		if stmt.Type != nil && !ast.TypeEqual(val.Type, stmt.Type) {
			return typeError(stmt.Value.Pos(), "cannot assign %s to constant %q of type %s", val.Type, stmt.Name, stmt.Type)
		}
		if !kernelLocalType(val.Type) {
			return typeError(stmt.Start, "kernel constant %q has unsupported type %s", stmt.Name, val.Type)
		}
		locals.locals[stmt.Name] = localInfo{
			typ:      val.Type,
			origin:   OriginOwned,
			isConst:  true,
			constVal: val,
		}
		return nil
	case *ast.AssignStmt:
		local, ok := locals.lookup(stmt.Name)
		if !ok {
			if _, isTopConst := c.consts[stmt.Name]; isTopConst {
				return typeError(stmt.Start, "cannot assign to constant %q", stmt.Name)
			}
			return typeError(stmt.Start, "undefined variable %q", stmt.Name)
		}
		if local.isConst {
			return typeError(stmt.Start, "cannot assign to constant %q", stmt.Name)
		}
		if _, shared := local.typ.(*ast.ArrayType); shared {
			return typeError(stmt.Start, "shared arrays can only be assigned by index")
		}
		if _, isBuffer := local.typ.(*ast.GPUBufferType); isBuffer {
			return typeError(stmt.Start, "cannot assign gpu.Buffer variable %q", stmt.Name)
		}
		valueType, err := c.checkKernelExpr(locals, stmt.Value)
		if err != nil {
			return err
		}
		valueType = c.coerceNil(stmt.Value, valueType, local.typ)
		if stmt.Operator != "" {
			resType, err := binaryType(stmt.Start, stmt.Operator, local.typ, valueType)
			if err != nil {
				return err
			}
			if !ast.TypeEqual(resType, local.typ) {
				return typeError(stmt.Value.Pos(), "cannot assign %s to %s", resType, local.typ)
			}
			return nil
		}
		if !ast.TypeEqual(valueType, local.typ) {
			return typeError(stmt.Value.Pos(), "cannot assign %s to %s", valueType, local.typ)
		}
		return nil
	case *ast.IndexAssignStmt:
		collectionType, err := c.checkKernelExpr(locals, stmt.Target.Collection)
		if err != nil {
			return err
		}
		indexType, err := c.checkKernelExpr(locals, stmt.Target.Index)
		if err != nil {
			return err
		}
		if !ast.TypeEqual(indexType, ast.IntType) {
			return typeError(stmt.Target.Index.Pos(), "index must be int, got %s", indexType)
		}
		elem, ok := kernelElement(collectionType)
		if !ok {
			return typeError(stmt.Target.Collection.Pos(), "kernel index assignment expects gpu.Buffer, got %s", collectionType)
		}
		valueType, err := c.checkKernelExpr(locals, stmt.Value)
		if err != nil {
			return err
		}
		valueType = c.coerceNil(stmt.Value, valueType, elem)
		if stmt.Operator != "" {
			resType, err := binaryType(stmt.Start, stmt.Operator, elem, valueType)
			if err != nil {
				return err
			}
			if !ast.TypeEqual(resType, elem) {
				return typeError(stmt.Value.Pos(), "cannot assign %s to %s element", resType, elem)
			}
		} else if !ast.TypeEqual(valueType, elem) {
			return typeError(stmt.Value.Pos(), "cannot assign %s to %s element", valueType, elem)
		}
		c.setExpr(stmt.Target, elem, OriginOwned)
		return nil
	case *ast.IfStmt:
		conditionType, err := c.checkKernelExpr(locals, stmt.Condition)
		if err != nil {
			return err
		}
		if !ast.TypeEqual(conditionType, ast.BoolType) {
			return typeError(stmt.Condition.Pos(), "if condition must be bool, got %s", conditionType)
		}
		thenScope := newScope(locals)
		for _, inner := range stmt.Then.Statements {
			if err := c.checkKernelStmt(fn, thenScope, inner); err != nil {
				return err
			}
		}
		if stmt.Else != nil {
			elseScope := newScope(locals)
			for _, inner := range stmt.Else.Statements {
				if err := c.checkKernelStmt(fn, elseScope, inner); err != nil {
					return err
				}
			}
		}
		return nil
	case *ast.ForStmt:
		loopScope := newScope(locals)
		if stmt.Init != nil {
			if err := c.checkKernelStmt(fn, loopScope, stmt.Init); err != nil {
				return err
			}
		}
		if stmt.Condition != nil {
			conditionType, err := c.checkKernelExpr(loopScope, stmt.Condition)
			if err != nil {
				return err
			}
			if !ast.TypeEqual(conditionType, ast.BoolType) {
				return typeError(stmt.Condition.Pos(), "for condition must be bool, got %s", conditionType)
			}
		}
		c.loopDepth++
		bodyScope := newScope(loopScope)
		for _, inner := range stmt.Body.Statements {
			if err := c.checkKernelStmt(fn, bodyScope, inner); err != nil {
				c.loopDepth--
				return err
			}
		}
		if stmt.Post != nil {
			if err := c.checkKernelStmt(fn, loopScope, stmt.Post); err != nil {
				c.loopDepth--
				return err
			}
		}
		c.loopDepth--
		return nil
	case *ast.ForRangeStmt:
		iterType, err := c.checkKernelExpr(locals, stmt.Iterable)
		if err != nil {
			return err
		}
		if !ast.TypeEqual(iterType, ast.IntType) {
			return typeError(stmt.Iterable.Pos(), "kernel range loop requires int, got %s", iterType)
		}
		if len(stmt.Bindings) != 1 {
			return typeError(stmt.Start, "cannot range with %d variables over int", len(stmt.Bindings))
		}
		b := stmt.Bindings[0]
		if b.Type != nil && !ast.TypeEqual(b.Type, ast.IntType) {
			return typeError(b.Pos, "range variable %q has type %s, want int", b.Name, b.Type)
		}
		c.info.RangeTypes[stmt] = []ast.Type{ast.IntType}
		loopScope := newScope(locals)
		if b.Name != "_" {
			c.info.Locals[fn][b.Name] = ast.IntType
			loopScope.locals[b.Name] = localInfo{typ: ast.IntType, origin: OriginOwned}
		}
		c.loopDepth++
		bodyScope := newScope(loopScope)
		for _, inner := range stmt.Body.Statements {
			if err := c.checkKernelStmt(fn, bodyScope, inner); err != nil {
				c.loopDepth--
				return err
			}
		}
		c.loopDepth--
		return nil
	case *ast.SwitchStmt:
		return c.checkKernelSwitchStmt(fn, locals, stmt)
	case *ast.BreakStmt:
		if c.loopDepth == 0 {
			return typeError(stmt.Start, "break outside of a loop")
		}
		return nil
	case *ast.ContinueStmt:
		if c.loopDepth == 0 {
			return typeError(stmt.Start, "continue outside of a loop")
		}
		return nil
	case *ast.ReturnStmt:
		if !fn.Device {
			return typeError(stmt.Start, "kernel functions cannot return values")
		}
		if len(stmt.Values) != 1 {
			return typeError(stmt.Start, "device function must return one value")
		}
		got, err := c.checkKernelExpr(locals, stmt.Value)
		if err != nil {
			return err
		}
		if got = c.coerceNil(stmt.Value, got, fn.ReturnType); !ast.TypeEqual(got, fn.ReturnType) {
			return typeError(stmt.Start, "device return has type %s, want %s", got, fn.ReturnType)
		}
		return nil
	case *ast.DeferStmt:
		return typeError(stmt.Start, "defer is not supported in GPU kernels")
	case *ast.ExprStmt:
		if call, ok := stmt.Expr.(*ast.CallExpr); ok && call.Package == "gpu" {
			switch call.Callee {
			case "atomicAdd", "atomicMin", "atomicMax":
				return c.checkAtomic(fn, locals, call)
			}
		}
		if call, ok := stmt.Expr.(*ast.CallExpr); ok && call.Package == "gpu" && call.Callee == "barrier" {
			if !fn.Kernel || len(call.Args) != 0 {
				return typeError(call.Start, "gpu.barrier() is a kernel-only statement with no arguments")
			}
			c.info.GPUCalls[call] = GPUCallSig{Kind: GPUCallBarrier}
			return nil
		}
		if call, ok := stmt.Expr.(*ast.CallExpr); ok && call.Package == "gpu" && (call.Callee == "sync" || call.Callee == "free" || call.Callee == "launch") {
			return typeError(stmt.Pos(), "gpu.%s cannot be used inside a kernel", call.Callee)
		}
		_, err := c.checkKernelExpr(locals, stmt.Expr)
		return err
	default:
		return typeError(stmt.Pos(), "unsupported kernel statement %T", stmt)
	}
}

func (c *checker) checkKernelExpr(locals *scope, expr ast.Expression) (ast.Type, error) {
	switch expr := expr.(type) {
	case *ast.IntLiteral:
		c.setExpr(expr, ast.IntType, OriginOwned)
		return ast.IntType, nil
	case *ast.FloatLiteral:
		c.setExpr(expr, ast.FloatType, OriginOwned)
		return ast.FloatType, nil
	case *ast.BoolLiteral:
		c.setExpr(expr, ast.BoolType, OriginOwned)
		return ast.BoolType, nil
	case *ast.NilLiteral:
		return nil, typeError(expr.Pos(), "nil is not supported in kernels")
	case *ast.IdentExpr:
		if local, ok := locals.lookup(expr.Name); ok {
			if local.isConst {
				c.info.ConstExprs[expr] = local.constVal
			}
			c.setExpr(expr, local.typ, local.origin)
			return local.typ, nil
		}
		if val, ok := c.lookupConst(nil, expr); ok {
			if !kernelLocalType(val.Type) {
				return nil, typeError(expr.Start, "kernel constant %q has unsupported type %s", expr.Name, val.Type)
			}
			c.info.ConstExprs[expr] = val
			c.setExpr(expr, val.Type, OriginOwned)
			return val.Type, nil
		}
		return nil, typeError(expr.Start, "undefined variable %q", expr.Name)
	case *ast.FieldExpr:
		if ref, isEnum, err := c.resolveEnumVariant(locals, expr); isEnum || err != nil {
			if err != nil {
				return nil, err
			}
			c.info.EnumVariants[expr] = ref
			c.setExpr(expr, ref.Type, OriginOwned)
			return ref.Type, nil
		}
		if expr.ResolvedConst != "" {
			if val, ok := c.consts[expr.ResolvedConst]; ok {
				if !kernelLocalType(val.Type) {
					return nil, typeError(expr.Start, "kernel constant %q has unsupported type %s", expr.Field, val.Type)
				}
				c.info.ConstExprs[expr] = val
				c.setExpr(expr, val.Type, OriginOwned)
				return val.Type, nil
			}
		}
		return nil, typeError(expr.Pos(), "unsupported kernel expression %T", expr)
	case *ast.ConvertExpr:
		valType, err := c.checkKernelExpr(locals, expr.Value)
		if err != nil {
			return nil, err
		}
		typ, err := numericConversionType(expr.Start, expr.TargetType, valType)
		if err != nil {
			return nil, err
		}
		c.setExpr(expr, typ, OriginOwned)
		return typ, nil
	case *ast.UnaryExpr:
		operandType, err := c.checkKernelExpr(locals, expr.Operand)
		if err != nil {
			return nil, err
		}
		typ, err := unaryType(expr.Start, expr.Operator, operandType)
		if err != nil {
			return nil, err
		}
		c.setExpr(expr, typ, OriginOwned)
		return typ, nil
	case *ast.BinaryExpr:
		leftType, err := c.checkKernelExpr(locals, expr.Left)
		if err != nil {
			return nil, err
		}
		rightType, err := c.checkKernelExpr(locals, expr.Right)
		if err != nil {
			return nil, err
		}
		leftType = c.coerceNil(expr.Left, leftType, rightType)
		rightType = c.coerceNil(expr.Right, rightType, leftType)
		typ, err := binaryType(expr.Start, expr.Operator, leftType, rightType)
		if err != nil {
			return nil, err
		}
		c.setExpr(expr, typ, OriginOwned)
		return typ, nil
	case *ast.IndexExpr:
		collectionType, err := c.checkKernelExpr(locals, expr.Collection)
		if err != nil {
			return nil, err
		}
		indexType, err := c.checkKernelExpr(locals, expr.Index)
		if err != nil {
			return nil, err
		}
		if !ast.TypeEqual(indexType, ast.IntType) {
			return nil, typeError(expr.Index.Pos(), "index must be int, got %s", indexType)
		}
		elem, ok := kernelElement(collectionType)
		if !ok {
			return nil, typeError(expr.Collection.Pos(), "kernel indexing expects gpu.Buffer, got %s", collectionType)
		}
		c.setExpr(expr, elem, OriginOwned)
		return elem, nil
	case *ast.CallExpr:
		if fn := c.functions[expr.TargetName()]; expr.Package == "" && fn != nil && fn.Device {
			return c.checkDeviceCall(locals, expr, fn)
		}
		if expr.Package == "" && (expr.Callee == "exp" || expr.Callee == "sqrt") {
			if len(expr.Args) != 1 {
				return nil, typeError(expr.Start, "%s expects 1 argument, got %d", expr.Callee, len(expr.Args))
			}
			argType, err := c.checkKernelExpr(locals, expr.Args[0])
			if err != nil {
				return nil, err
			}
			if !ast.IsFloatType(argType) {
				return nil, typeError(expr.Args[0].Pos(), "%s argument has type %s, want float or float32", expr.Callee, argType)
			}
			kind := GPUCallExp
			if expr.Callee == "sqrt" {
				kind = GPUCallSqrt
			}
			c.info.GPUCalls[expr] = GPUCallSig{Kind: kind}
			c.setExpr(expr, argType, OriginOwned)
			return argType, nil
		}
		if expr.Package != "gpu" {
			return nil, typeError(expr.Start, "kernel cannot call %q", expr.SourceName())
		}
		typ, origin, err := c.checkGPUCall(locals, expr, false)
		if err != nil {
			return nil, err
		}
		if !isGPUCoordinate(c.info.GPUCalls[expr].Kind) {
			return nil, typeError(expr.Start, "gpu.%s cannot be used inside a kernel", expr.Callee)
		}
		c.setExpr(expr, typ, origin)
		return typ, nil
	default:
		return nil, typeError(expr.Pos(), "unsupported kernel expression %T", expr)
	}
}

func (c *checker) checkLetValue(locals *scope, declared ast.Type, value ast.Expression) (ast.Type, error) {
	if call, ok := value.(*ast.CallExpr); ok && call.Package == "gpu" && call.Callee == "alloc" {
		if declared == nil {
			return nil, typeError(call.Start, "gpu.alloc requires an explicit gpu.Buffer type")
		}
		buf, ok := declared.(*ast.GPUBufferType)
		if !ok {
			return nil, typeError(call.Start, "gpu.alloc result must be assigned to gpu.Buffer, got %s", declared)
		}
		if !gpuScalarType(buf.Elem) {
			return nil, typeError(call.Start, "gpu.Buffer element type must be int, int32, uint8, uint32, float, or float32, got %s", buf.Elem)
		}
		if len(call.Args) != 1 {
			return nil, typeError(call.Start, "gpu.alloc expects 1 argument, got %d", len(call.Args))
		}
		lenType, err := c.checkExpr(locals, call.Args[0], false)
		if err != nil {
			return nil, err
		}
		if !ast.TypeEqual(lenType, ast.IntType) {
			return nil, typeError(call.Args[0].Pos(), "gpu.alloc length has type %s, want int", lenType)
		}
		c.info.GPUCalls[call] = GPUCallSig{Kind: GPUCallAlloc, BufferType: declared}
		c.setExpr(call, declared, OriginOwned)
		return declared, nil
	}
	return c.checkExpr(locals, value, false)
}

// Collection handles inside aggregates can still point to borrowed storage.
// Track the aggregate lifetime separately from direct field access.
func (c *checker) aggregateOrigin(origin Origin, value ast.Expression) Origin {
	t := c.info.ExprTypes[value]
	if _, isStruct := t.(*ast.StructType); isStruct || isMutableCollection(t) {
		return joinOrigin(origin, c.exprOrigin(value))
	}
	return origin
}

func (c *checker) checkExpr(locals *scope, expr ast.Expression, allowPrint bool) (ast.Type, error) {
	switch expr := expr.(type) {
	case *ast.IntLiteral:
		c.setExpr(expr, ast.IntType, OriginOwned)
		return ast.IntType, nil
	case *ast.FloatLiteral:
		c.setExpr(expr, ast.FloatType, OriginOwned)
		return ast.FloatType, nil
	case *ast.StringLiteral:
		c.setExpr(expr, ast.StringType, OriginOwned)
		return ast.StringType, nil
	case *ast.BoolLiteral:
		c.setExpr(expr, ast.BoolType, OriginOwned)
		return ast.BoolType, nil
	case *ast.NilLiteral:
		c.setExpr(expr, ast.ErrorType, OriginOwned)
		return ast.ErrorType, nil
	case *ast.ArrayLiteral:
		if err := c.validateType(expr.Start, expr.Type); err != nil {
			return nil, err
		}
		arrayType, ok := expr.Type.(*ast.ArrayType)
		if !ok {
			return nil, typeError(expr.Start, "array literal must have array type")
		}
		if len(expr.Elements) != arrayType.Length {
			return nil, typeError(expr.Start, "array literal for %s has %d elements, want %d", expr.Type, len(expr.Elements), arrayType.Length)
		}
		origin := OriginScratch
		for i, elem := range expr.Elements {
			elemType, err := c.checkExpr(locals, elem, false)
			if err != nil {
				return nil, err
			}
			elemType = c.coerceNil(elem, elemType, arrayType.Elem)
			if !ast.TypeEqual(elemType, arrayType.Elem) {
				return nil, typeError(elem.Pos(), "array element %d has type %s, want %s", i+1, elemType, arrayType.Elem)
			}
			origin = c.aggregateOrigin(origin, elem)
		}
		c.setExpr(expr, expr.Type, origin)
		return expr.Type, nil
	case *ast.ListLiteral:
		if err := c.validateType(expr.Start, expr.Type); err != nil {
			return nil, err
		}
		listType, ok := expr.Type.(*ast.ListType)
		if !ok {
			return nil, typeError(expr.Start, "list literal must have list type")
		}
		origin := OriginScratch
		for i, elem := range expr.Elements {
			elemType, err := c.checkExpr(locals, elem, false)
			if err != nil {
				return nil, err
			}
			elemType = c.coerceNil(elem, elemType, listType.Elem)
			if !ast.TypeEqual(elemType, listType.Elem) {
				return nil, typeError(elem.Pos(), "list element %d has type %s, want %s", i+1, elemType, listType.Elem)
			}
			origin = c.aggregateOrigin(origin, elem)
		}
		c.setExpr(expr, expr.Type, origin)
		return expr.Type, nil
	case *ast.MapLiteral:
		if err := c.validateType(expr.Start, expr.Type); err != nil {
			return nil, err
		}
		origin := OriginScratch
		for _, entry := range expr.Entries {
			keyType, err := c.checkExpr(locals, entry.Key, false)
			if err != nil {
				return nil, err
			}
			keyType = c.coerceNil(entry.Key, keyType, expr.Type.Key)
			if !ast.TypeEqual(keyType, expr.Type.Key) {
				return nil, typeError(entry.Key.Pos(), "map key has type %s, want %s", keyType, expr.Type.Key)
			}
			valType, err := c.checkExpr(locals, entry.Value, false)
			if err != nil {
				return nil, err
			}
			valType = c.coerceNil(entry.Value, valType, expr.Type.Value)
			if !ast.TypeEqual(valType, expr.Type.Value) {
				return nil, typeError(entry.Value.Pos(), "map value has type %s, want %s", valType, expr.Type.Value)
			}
			origin = c.aggregateOrigin(origin, entry.Value)
		}
		c.setExpr(expr, expr.Type, origin)
		return expr.Type, nil
	case *ast.StructLiteral:
		if _, isEnum := c.info.Enums[expr.Type.TargetName()]; isEnum {
			return nil, typeError(expr.Start, "cannot construct enum %s with a struct literal", expr.Type)
		}
		if expr.Type.Package == "sqlite" {
			return nil, typeError(expr.Start, "cannot instantiate %s directly; use sqlite functions", expr.Type)
		}
		if expr.Type.Package == "json" {
			return nil, typeError(expr.Start, "cannot instantiate %s directly; use json functions", expr.Type)
		}
		if expr.Type.Package == "jwt" {
			return nil, typeError(expr.Start, "cannot instantiate %s directly; use jwt functions", expr.Type)
		}
		if expr.Type.Package == "strings" {
			return nil, typeError(expr.Start, "cannot instantiate %s directly; use strings functions", expr.Type)
		}
		if err := c.validateType(expr.Start, expr.Type); err != nil {
			return nil, err
		}
		sig := c.info.Structs[expr.Type.TargetName()]
		origin := OriginOwned
		if c.isDynamicType(expr.Type) {
			origin = OriginScratch
		}
		seen := make(map[string]struct{}, len(expr.Fields))
		for _, init := range expr.Fields {
			fieldType, ok := sig.FieldMap[init.Name]
			if !ok {
				return nil, typeError(init.Pos, "struct %s has no field %q", sig.DisplayName, init.Name)
			}
			if _, dup := seen[init.Name]; dup {
				return nil, typeError(init.Pos, "duplicate field %q in struct literal", init.Name)
			}
			seen[init.Name] = struct{}{}
			valType, err := c.checkExpr(locals, init.Value, false)
			if err != nil {
				return nil, err
			}
			origin = c.aggregateOrigin(origin, init.Value)
			valType = c.coerceNil(init.Value, valType, fieldType)
			if !ast.TypeEqual(valType, fieldType) {
				return nil, typeError(init.Value.Pos(), "field %q in %s literal has type %s, want %s", init.Name, sig.DisplayName, valType, fieldType)
			}
		}
		c.setExpr(expr, expr.Type, origin)
		return expr.Type, nil
	case *ast.NewExpr:
		if st, ok := expr.ElemType.(*ast.StructType); ok && st.Package == "strings" && st.Name == "Builder" {
			return nil, typeError(expr.Start, "cannot allocate %s with new; use strings.builder()", expr.ElemType)
		}
		if err := c.validateType(expr.Start, expr.ElemType); err != nil {
			return nil, err
		}
		resType := &ast.PointerType{Elem: expr.ElemType}
		c.setExpr(expr, resType, OriginScratch)
		return resType, nil
	case *ast.MakeExpr:
		if err := c.validateType(expr.Start, expr.Type); err != nil {
			return nil, err
		}
		switch expr.Type.(type) {
		case *ast.SliceType:
			if expr.Len == nil {
				return nil, typeError(expr.Start, "make slice requires length argument")
			}
			lenType, err := c.checkExpr(locals, expr.Len, false)
			if err != nil {
				return nil, err
			}
			if !ast.TypeEqual(lenType, ast.IntType) {
				return nil, typeError(expr.Len.Pos(), "make length must be int, got %s", lenType)
			}
		case *ast.MapType:
			if expr.Len != nil {
				lenType, err := c.checkExpr(locals, expr.Len, false)
				if err != nil {
					return nil, err
				}
				if !ast.TypeEqual(lenType, ast.IntType) {
					return nil, typeError(expr.Len.Pos(), "make map capacity must be int, got %s", lenType)
				}
			}
		default:
			return nil, typeError(expr.Start, "make expects slice type, got %s", expr.Type)
		}
		c.setExpr(expr, expr.Type, OriginScratch)
		return expr.Type, nil
	case *ast.IdentExpr:
		if local, ok := locals.lookup(expr.Name); ok {
			if local.isConst {
				c.info.ConstExprs[expr] = local.constVal
			}
			c.setExpr(expr, local.typ, local.origin)
			return local.typ, nil
		}
		if val, ok := c.lookupConst(nil, expr); ok {
			c.info.ConstExprs[expr] = val
			c.setExpr(expr, val.Type, OriginOwned)
			return val.Type, nil
		}
		if fn := c.functions[expr.Name]; fn != nil {
			return c.functionRef(expr, fn)
		}
		return nil, typeError(expr.Start, "undefined variable %q", expr.Name)
	case *ast.FieldExpr:
		if fn := c.functions[expr.ResolvedIdent]; fn != nil {
			return c.functionRef(expr, fn)
		}
		if ref, isEnum, err := c.resolveEnumVariant(locals, expr); isEnum || err != nil {
			if err != nil {
				return nil, err
			}
			c.info.EnumVariants[expr] = ref
			c.setExpr(expr, ref.Type, OriginOwned)
			return ref.Type, nil
		}
		if expr.ResolvedConst != "" {
			shadowed := false
			if ident, ok := expr.Object.(*ast.IdentExpr); ok {
				_, shadowed = locals.lookup(ident.Name)
			}
			if !shadowed {
				if val, ok := c.consts[expr.ResolvedConst]; ok {
					c.info.ConstExprs[expr] = val
					c.setExpr(expr, val.Type, OriginOwned)
					return val.Type, nil
				}
			}
		}
		objType, err := c.checkExpr(locals, expr.Object, false)
		if err != nil {
			return nil, err
		}
		var structType *ast.StructType
		switch t := objType.(type) {
		case *ast.StructType:
			structType = t
		case *ast.PointerType:
			if st, ok := t.Elem.(*ast.StructType); ok {
				structType = st
			}
		}
		if structType == nil {
			return nil, typeError(expr.Object.Pos(), "cannot access field %q on non-struct type %s", expr.Field, objType)
		}
		sig, ok := c.info.Structs[structType.TargetName()]
		if !ok {
			return nil, typeError(expr.Object.Pos(), "undefined struct %q", structType)
		}
		fieldType, ok := sig.FieldMap[expr.Field]
		if !ok {
			return nil, typeError(expr.Pos(), "struct %s has no field %q", sig.DisplayName, expr.Field)
		}
		origin := OriginOwned
		if c.isDynamicType(fieldType) {
			origin = c.exprOrigin(expr.Object)
			if root, path, ok := c.fieldPath(expr); ok {
				local, _ := locals.lookup(root)
				origin = local.fields.get(path, origin)
			} else if _, ok := objType.(*ast.StructType); ok {
				origin = c.fieldsOf(locals, expr.Object).get(expr.Field, origin)
			}
		}
		c.setExpr(expr, fieldType, origin)
		return fieldType, nil
	case *ast.ConvertExpr:
		valType, err := c.checkExpr(locals, expr.Value, false)
		if err != nil {
			return nil, err
		}
		typ, err := numericConversionType(expr.Start, expr.TargetType, valType)
		if err != nil {
			return nil, err
		}
		c.setExpr(expr, typ, OriginOwned)
		return typ, nil
	case *ast.UnaryExpr:
		operandType, err := c.checkExpr(locals, expr.Operand, false)
		if err != nil {
			return nil, err
		}
		switch expr.Operator {
		case "*":
			ptr, ok := operandType.(*ast.PointerType)
			if !ok {
				return nil, typeError(expr.Start, "cannot dereference non-pointer type %s", operandType)
			}
			c.setExpr(expr, ptr.Elem, c.exprOrigin(expr.Operand))
			return ptr.Elem, nil
		case "&":
			if _, isConstExpr := c.info.ConstExprs[expr.Operand]; isConstExpr {
				return nil, typeError(expr.Operand.Pos(), "cannot take address of constant")
			}
			_, isStructLit := expr.Operand.(*ast.StructLiteral)
			if !isStructLit && !c.isAddressable(expr.Operand) {
				return nil, typeError(expr.Operand.Pos(), "cannot take address of non-addressable expression")
			}
			if err := c.takeAddress(locals, expr.Operand); err != nil {
				return nil, err
			}
			resType := &ast.PointerType{Elem: operandType}
			// Addresses of locals and their fields die with this frame.
			// Copy the pointee when the address crosses a return boundary.
			origin := c.addressTargetOrigin(expr.Operand)
			if !isStructLit && c.isDynamicType(operandType) && origin == OriginScratch {
				origin = OriginShared
			}
			c.setExpr(expr, resType, origin)
			return resType, nil
		}
		typ, err := unaryType(expr.Start, expr.Operator, operandType)
		if err != nil {
			return nil, err
		}
		c.setExpr(expr, typ, OriginOwned)
		return typ, nil
	case *ast.BinaryExpr:
		leftType, err := c.checkExpr(locals, expr.Left, false)
		if err != nil {
			return nil, err
		}
		rightType, err := c.checkExpr(locals, expr.Right, false)
		if err != nil {
			return nil, err
		}
		leftType = c.coerceNil(expr.Left, leftType, rightType)
		rightType = c.coerceNil(expr.Right, rightType, leftType)
		typ, err := binaryType(expr.Start, expr.Operator, leftType, rightType)
		if err != nil {
			return nil, err
		}
		c.setExpr(expr, typ, binaryOrigin(expr.Operator, typ))
		return typ, nil
	case *ast.CallExpr:
		return c.checkCall(locals, expr, allowPrint)
	case *ast.IndexExpr:
		collectionType, err := c.checkExpr(locals, expr.Collection, false)
		if err != nil {
			return nil, err
		}
		indexType, err := c.checkExpr(locals, expr.Index, false)
		if err != nil {
			return nil, err
		}
		if mapType, isMap := collectionType.(*ast.MapType); isMap {
			indexType = c.coerceNil(expr.Index, indexType, mapType.Key)
			if !ast.TypeEqual(indexType, mapType.Key) {
				return nil, typeError(expr.Index.Pos(), "map key has type %s, want %s", indexType, mapType.Key)
			}
			c.setExpr(expr, mapType.Value, c.indexOrigin(mapType, c.exprOrigin(expr.Collection)))
			return mapType.Value, nil
		}
		if !ast.TypeEqual(indexType, ast.IntType) {
			return nil, typeError(expr.Index.Pos(), "index must be int, got %s", indexType)
		}
		var typ ast.Type
		if ast.TypeEqual(collectionType, ast.StringType) {
			typ = ast.StringType
		} else {
			elemType, ok := ast.ElementType(collectionType)
			if !ok {
				return nil, typeError(expr.Collection.Pos(), "cannot index %s", collectionType)
			}
			typ = elemType
		}
		c.setExpr(expr, typ, c.indexOrigin(collectionType, c.exprOrigin(expr.Collection)))
		return typ, nil
	case *ast.SliceExpr:
		collectionType, err := c.checkExpr(locals, expr.Collection, false)
		if err != nil {
			return nil, err
		}
		if expr.StartIndex != nil {
			startType, err := c.checkExpr(locals, expr.StartIndex, false)
			if err != nil {
				return nil, err
			}
			if !ast.TypeEqual(startType, ast.IntType) {
				return nil, typeError(expr.StartIndex.Pos(), "slice start must be int, got %s", startType)
			}
		}
		if expr.EndIndex != nil {
			endType, err := c.checkExpr(locals, expr.EndIndex, false)
			if err != nil {
				return nil, err
			}
			if !ast.TypeEqual(endType, ast.IntType) {
				return nil, typeError(expr.EndIndex.Pos(), "slice end must be int, got %s", endType)
			}
		}
		var typ ast.Type
		if ast.TypeEqual(collectionType, ast.StringType) {
			typ = ast.StringType
		} else {
			elemType, ok := ast.ElementType(collectionType)
			if !ok {
				return nil, typeError(expr.Collection.Pos(), "cannot slice %s", collectionType)
			}
			typ = &ast.SliceType{Elem: elemType}
		}
		c.setExpr(expr, typ, c.exprOrigin(expr.Collection))
		return typ, nil
	default:
		return nil, typeError(expr.Pos(), "unsupported expression %T", expr)
	}
}

func (c *checker) checkCall(locals *scope, expr *ast.CallExpr, allowPrint bool) (ast.Type, error) {
	if len(expr.TypeArgs) != 0 {
		return nil, typeError(expr.Start, "%s does not take type arguments", expr.SourceName())
	}
	if expr.Package == "ffi" {
		return c.checkFFI(locals, expr)
	}
	if expr.Package == "tensor" {
		return c.checkTensor(locals, expr)
	}
	if expr.Package == "gpu" {
		typ, origin, err := c.checkGPUCall(locals, expr, allowPrint)
		if err != nil {
			return nil, err
		}
		if isGPUCoordinate(c.info.GPUCalls[expr].Kind) {
			return nil, typeError(expr.Start, "gpu.%s can only be used inside a kernel func", expr.Callee)
		}
		if c.firstGPUUse == nil {
			c.firstGPUUse = &expr.Start
		}
		c.setExpr(expr, typ, origin)
		return typ, nil
	}
	if expr.Package == "http" {
		typ, origin, err := c.checkHTTPCall(locals, expr, allowPrint)
		if err != nil {
			return nil, err
		}
		c.setExpr(expr, typ, origin)
		return typ, nil
	}

	argTypes := make([]ast.Type, 0, len(expr.Args))
	for _, arg := range expr.Args {
		argType, err := c.checkExpr(locals, arg, false)
		if err != nil {
			return nil, err
		}
		argTypes = append(argTypes, argType)
	}

	if expr.Package == "" {
		if local, ok := locals.lookup(expr.Callee); ok {
			if callback, ok := local.typ.(*ast.FunctionType); ok {
				return c.checkCallback(expr, callback, argTypes)
			}
		}
	}

	if len(expr.MethodTargets)>0 {
		for _,target:=range expr.MethodTargets {
			fn:=c.functions[target]
			if fn!=nil && ast.TypeEqual(fn.Params[0].Type,argTypes[0]) {
				expr.ResolvedCallee=target
				break
			}
		}
		if expr.ResolvedCallee=="" {
			return nil,typeError(expr.Start,"%s has no visible method %q",argTypes[0],expr.Callee)
		}
	}
	if expr.Package != "" && expr.ResolvedCallee == "" {
		if expr.Stdlib {
			member, ok := stdlib.LookupMember(expr.Package, expr.Callee)
			if !ok {
				return nil, typeError(expr.Start, "package %q has no function %q", expr.Package, expr.Callee)
			}
			typ, origin, err := c.checkStdlibCall(expr, member, argTypes, allowPrint)
			if err != nil {
				return nil, err
			}
			c.setExpr(expr, typ, origin)
			return typ, nil
		}
		return nil, typeError(expr.Start, "package %q is not imported", expr.Package)
	}

	if expr.Package == "" && expr.Callee == "print" {
		if !allowPrint {
			return nil, typeError(expr.Start, "print can only be used as a statement")
		}
		if len(argTypes) == 0 {
			return nil, typeError(expr.Start, "print expects at least 1 argument, got 0")
		}
		for i, argType := range argTypes {
			if !printableType(argType) {
				return nil, typeError(expr.Args[i].Pos(), "print does not support %s", argType)
			}
		}
		c.info.PrintCalls[expr] = argTypes
		c.setExpr(expr, argTypes[len(argTypes)-1], OriginUnknown)
		return argTypes[len(argTypes)-1], nil
	}
	if expr.Package == "" && expr.Callee == "assert" {
		if !allowPrint {
			return nil, typeError(expr.Start, "assert can only be used as a statement")
		}
		if len(argTypes) != 2 {
			return nil, typeError(expr.Start, "assert expects 2 arguments, got %d", len(argTypes))
		}
		if !ast.TypeEqual(argTypes[0], ast.BoolType) {
			return nil, typeError(expr.Args[0].Pos(), "assert condition has type %s, want bool", argTypes[0])
		}
		if !ast.TypeEqual(argTypes[1], ast.StringType) {
			return nil, typeError(expr.Args[1].Pos(), "assert message has type %s, want string", argTypes[1])
		}
		c.info.AssertCalls[expr] = struct{}{}
		c.setExpr(expr, ast.StringType, OriginUnknown)
		return ast.StringType, nil
	}
	if expr.Package == "" && expr.Callee == "len" {
		if len(argTypes) != 1 {
			return nil, typeError(expr.Start, "len expects 1 argument, got %d", len(argTypes))
		}
		if !hasLength(argTypes[0]) {
			return nil, typeError(expr.Args[0].Pos(), "len does not support %s", argTypes[0])
		}
		c.info.LenCalls[expr] = argTypes[0]
		c.setExpr(expr, ast.IntType, OriginOwned)
		return ast.IntType, nil
	}
	if expr.Package == "" && expr.Callee == "cap" {
		if len(argTypes) != 1 {
			return nil, typeError(expr.Start, "cap expects 1 argument, got %d", len(argTypes))
		}
		if _, isList := argTypes[0].(*ast.ListType); !isList {
			return nil, typeError(expr.Args[0].Pos(), "cap expects list argument, got %s", argTypes[0])
		}
		c.info.CapCalls[expr] = argTypes[0]
		c.setExpr(expr, ast.IntType, OriginOwned)
		return ast.IntType, nil
	}
	if expr.Package == "" && expr.Callee == "reserve" {
		if !allowPrint {
			return nil, typeError(expr.Start, "reserve can only be used as a statement")
		}
		if len(argTypes) != 2 {
			return nil, typeError(expr.Start, "reserve expects 2 arguments, got %d", len(argTypes))
		}
		listType, ok := argTypes[0].(*ast.ListType)
		if !ok {
			return nil, typeError(expr.Args[0].Pos(), "reserve expects list as first argument, got %s", argTypes[0])
		}
		if !ast.TypeEqual(argTypes[1], ast.IntType) {
			return nil, typeError(expr.Args[1].Pos(), "reserve capacity has type %s, want int", argTypes[1])
		}
		if err := c.checkCanMutate(expr.Args[0]); err != nil {
			return nil, err
		}
		c.info.ReserveCalls[expr] = listType
		c.setExpr(expr, argTypes[0], c.exprOrigin(expr.Args[0]))
		return argTypes[0], nil
	}
	if expr.Package == "" && expr.Callee == "remove" {
		if len(argTypes) != 2 {
			return nil, typeError(expr.Start, "remove expects 2 arguments, got %d", len(argTypes))
		}
		listType, ok := argTypes[0].(*ast.ListType)
		if !ok {
			return nil, typeError(expr.Args[0].Pos(), "remove expects list as first argument, got %s", argTypes[0])
		}
		if !ast.TypeEqual(argTypes[1], ast.IntType) {
			return nil, typeError(expr.Args[1].Pos(), "remove index has type %s, want int", argTypes[1])
		}
		if err := c.checkCanMutate(expr.Args[0]); err != nil {
			return nil, err
		}
		c.info.RemoveCalls[expr] = listType
		origin := c.indexOrigin(listType, c.exprOrigin(expr.Args[0]))
		c.setExpr(expr, listType.Elem, origin)
		return listType.Elem, nil
	}
	if expr.Package == "" && expr.Callee == "pop" {
		if len(argTypes) != 1 {
			return nil, typeError(expr.Start, "pop expects 1 argument, got %d", len(argTypes))
		}
		listType, ok := argTypes[0].(*ast.ListType)
		if !ok {
			return nil, typeError(expr.Args[0].Pos(), "pop expects list argument, got %s", argTypes[0])
		}
		if err := c.checkCanMutate(expr.Args[0]); err != nil {
			return nil, err
		}
		c.info.PopCalls[expr] = listType
		origin := c.indexOrigin(listType, c.exprOrigin(expr.Args[0]))
		c.setExpr(expr, listType.Elem, origin)
		return listType.Elem, nil
	}
	if expr.Package == "" && expr.Callee == "clone" {
		if len(argTypes) != 1 {
			return nil, typeError(expr.Start, "clone expects 1 argument, got %d", len(argTypes))
		}
		if !cloneableType(argTypes[0]) {
			return nil, typeError(expr.Args[0].Pos(), "clone does not support %s", argTypes[0])
		}
		c.info.CloneCalls[expr] = CloneSig{Type: argTypes[0]}
		c.setExpr(expr, argTypes[0], OriginFrameOwned)
		return argTypes[0], nil
	}
	if expr.Package == "" && expr.Callee == "append" {
		if !allowPrint {
			return nil, typeError(expr.Start, "append can only be used as a statement")
		}
		if len(argTypes) != 2 {
			return nil, typeError(expr.Start, "append expects 2 arguments, got %d", len(argTypes))
		}
		listType, ok := argTypes[0].(*ast.ListType)
		if !ok {
			return nil, typeError(expr.Args[0].Pos(), "append expects list as first argument, got %s", argTypes[0])
		}
		argTypes[1] = c.coerceNil(expr.Args[1], argTypes[1], listType.Elem)
		if !ast.TypeEqual(argTypes[1], listType.Elem) {
			return nil, typeError(expr.Args[1].Pos(), "append value has type %s, want %s", argTypes[1], listType.Elem)
		}
		if err := c.checkCanMutate(expr.Args[0]); err != nil {
			return nil, err
		}
		if err := c.checkCollectionStore(expr.Args[1]); err != nil {
			return nil, err
		}
		c.info.AppendCalls[expr] = AppendSig{ListType: argTypes[0], ElemType: listType.Elem}
		c.setExpr(expr, argTypes[0], c.exprOrigin(expr.Args[0]))
		return argTypes[0], nil
	}
	if expr.Package == "" && expr.Callee == "delete" {
		if !allowPrint {
			return nil, typeError(expr.Start, "delete can only be used as a statement")
		}
		if len(argTypes) != 2 {
			return nil, typeError(expr.Start, "delete expects 2 arguments, got %d", len(argTypes))
		}
		mapType, ok := argTypes[0].(*ast.MapType)
		if !ok {
			return nil, typeError(expr.Args[0].Pos(), "delete expects map as first argument, got %s", argTypes[0])
		}
		argTypes[1] = c.coerceNil(expr.Args[1], argTypes[1], mapType.Key)
		if !ast.TypeEqual(argTypes[1], mapType.Key) {
			return nil, typeError(expr.Args[1].Pos(), "delete key has type %s, want %s", argTypes[1], mapType.Key)
		}
		if err := c.checkCanMutate(expr.Args[0]); err != nil {
			return nil, err
		}
		c.info.DeleteCalls[expr] = mapType
		c.setExpr(expr, argTypes[0], c.exprOrigin(expr.Args[0]))
		return argTypes[0], nil
	}
	if expr.Package == "" && expr.Callee == "keys" {
		if len(argTypes) != 1 {
			return nil, typeError(expr.Start, "keys expects 1 argument, got %d", len(argTypes))
		}
		mapType, ok := argTypes[0].(*ast.MapType)
		if !ok {
			return nil, typeError(expr.Args[0].Pos(), "keys expects map argument, got %s", argTypes[0])
		}
		resType := &ast.ListType{Elem: mapType.Key}
		c.info.KeysCalls[expr] = mapType
		c.setExpr(expr, resType, OriginFrameOwned)
		return resType, nil
	}
	if expr.Package == "" && expr.Callee == "values" {
		if len(argTypes) != 1 {
			return nil, typeError(expr.Start, "values expects 1 argument, got %d", len(argTypes))
		}
		mapType, ok := argTypes[0].(*ast.MapType)
		if !ok {
			return nil, typeError(expr.Args[0].Pos(), "values expects map argument, got %s", argTypes[0])
		}
		resType := &ast.ListType{Elem: mapType.Value}
		c.info.ValuesCalls[expr] = mapType
		origin := OriginFrameOwned
		if c.isDynamicType(mapType.Value) && !ast.TypeEqual(mapType.Value, ast.StringType) {
			origin = joinOrigin(origin, c.exprOrigin(expr.Args[0]))
		}
		c.setExpr(expr, resType, origin)
		return resType, nil
	}
	targetName := expr.TargetName()
	displayName := expr.SourceName()
	if fn := c.functions[targetName]; fn != nil && fn.Device {
		return nil, typeError(expr.Start, "host cannot call device function %q", displayName)
	}
	sig, ok := c.info.Funcs[targetName]
	if !ok {
		if expr.Package == "" {
			if member, ok := stdlib.LookupLegacy(expr.Callee); ok {
				return nil, typeError(expr.Start, "undefined function %q; use %s after import %q", expr.Callee, member.SourceName(), member.Package)
			}
		}
		return nil, typeError(expr.Start, "undefined function %q", displayName)
	}
	if len(argTypes) != len(sig.Params) {
		return nil, typeError(expr.Start, "%s expects %d arguments, got %d", displayName, len(sig.Params), len(argTypes))
	}
	for i, argType := range argTypes {
		want := sig.Params[i].Type
		argType = c.coerceNil(expr.Args[i], argType, want)
		if !ast.TypeEqual(argType, want) {
			return nil, typeError(expr.Args[i].Pos(), "argument %d to %s has type %s, want %s", i+1, displayName, argType, want)
		}
		if sig.Params[i].Mutable {
			if err := c.checkMutableArgument(sig.Params[i], expr.Args[i]); err != nil {
				return nil, err
			}
		}
	}

	c.info.ResolvedCalls[expr] = sig
	origin := c.originForCallResult(sig.ReturnType)
	if c.isDynamicType(sig.ReturnType) {
		if err := c.checkFunction(c.functions[sig.Name]); err != nil {
			return nil, err
		}
		results := c.callResults(locals, expr, sig)
		c.calls[expr] = results
		if len(results) == 1 {
			origin = results[0].origin
		}
	}
	c.setExpr(expr, sig.ReturnType, origin)
	return sig.ReturnType, nil
}

func (c *checker) checkHTTPHandlerArg(arg ast.Expression, caller string) (FuncSig, error) {
	handlerName := ""
	switch h := arg.(type) {
	case *ast.IdentExpr:
		handlerName = h.Name
	case *ast.FieldExpr:
		if h.ResolvedIdent != "" {
			handlerName = h.ResolvedIdent
		} else if ident, ok := h.Object.(*ast.IdentExpr); ok && ident.Package == "" {
			handlerName = ident.Name + "." + h.Field
		}
	}
	if handlerName == "" {
		return FuncSig{}, typeError(arg.Pos(), "%s argument must be a handler function name", caller)
	}
	handler, ok := c.info.Funcs[handlerName]
	if !ok {
		return FuncSig{}, typeError(arg.Pos(), "undefined handler %q", handlerName)
	}
	if len(handler.Params) != 1 || !ast.TypeEqual(handler.Params[0].Type, ast.IntType) || !ast.TypeEqual(handler.ReturnType, ast.IntType) {
		return FuncSig{}, typeError(arg.Pos(), "http handler %q must have signature func %s(request int) int", handler.Name, handler.Name)
	}
	return handler, nil
}

func (c *checker) checkHTTPCall(locals *scope, expr *ast.CallExpr, allowStatementOnly bool) (ast.Type, Origin, error) {
	switch expr.Callee {
	case "listen":
		if !allowStatementOnly {
			return nil, "", typeError(expr.Start, "http.listen can only be used as a statement")
		}
		if len(expr.Args) != 1 {
			return nil, "", typeError(expr.Start, "http.listen expects 1 argument, got %d", len(expr.Args))
		}
		portType, err := c.checkExpr(locals, expr.Args[0], false)
		if err != nil {
			return nil, "", err
		}
		if !ast.TypeEqual(portType, ast.IntType) {
			return nil, "", typeError(expr.Args[0].Pos(), "http.listen port has type %s, want int", portType)
		}
		c.info.HTTPCalls[expr] = HTTPCallSig{Kind: HTTPCallListen}
		return ast.StringType, OriginUnknown, nil
	case "serve":
		if !allowStatementOnly {
			return nil, "", typeError(expr.Start, "http.serve can only be used as a statement")
		}
		if len(expr.Args) != 3 {
			return nil, "", typeError(expr.Start, "http.serve expects 3 arguments, got %d", len(expr.Args))
		}
		hostType, err := c.checkExpr(locals, expr.Args[0], false)
		if err != nil {
			return nil, "", err
		}
		portType, err := c.checkExpr(locals, expr.Args[1], false)
		if err != nil {
			return nil, "", err
		}
		workersType, err := c.checkExpr(locals, expr.Args[2], false)
		if err != nil {
			return nil, "", err
		}
		if !ast.TypeEqual(hostType, ast.StringType) {
			return nil, "", typeError(expr.Args[0].Pos(), "http.serve host has type %s, want string", hostType)
		}
		if !ast.TypeEqual(portType, ast.IntType) {
			return nil, "", typeError(expr.Args[1].Pos(), "http.serve port has type %s, want int", portType)
		}
		if !ast.TypeEqual(workersType, ast.IntType) {
			return nil, "", typeError(expr.Args[2].Pos(), "http.serve workers has type %s, want int", workersType)
		}
		c.info.HTTPCalls[expr] = HTTPCallSig{Kind: HTTPCallServe}
		return ast.StringType, OriginUnknown, nil
	case "use":
		if !allowStatementOnly {
			return nil, "", typeError(expr.Start, "http.use can only be used as a statement")
		}
		if len(expr.Args) != 1 {
			return nil, "", typeError(expr.Start, "http.use expects 1 argument, got %d", len(expr.Args))
		}
		handler, err := c.checkHTTPHandlerArg(expr.Args[0], "http.use")
		if err != nil {
			return nil, "", err
		}
		c.info.HTTPCalls[expr] = HTTPCallSig{Kind: HTTPCallUse, HandlerName: handler.Name, HandlerSig: handler}
		return ast.StringType, OriginUnknown, nil
	case "useAt":
		if !allowStatementOnly {
			return nil, "", typeError(expr.Start, "http.useAt can only be used as a statement")
		}
		if len(expr.Args) != 2 {
			return nil, "", typeError(expr.Start, "http.useAt expects 2 arguments, got %d", len(expr.Args))
		}
		prefixType, err := c.checkExpr(locals, expr.Args[0], false)
		if err != nil {
			return nil, "", err
		}
		if !ast.TypeEqual(prefixType, ast.StringType) {
			return nil, "", typeError(expr.Args[0].Pos(), "http.useAt prefix has type %s, want string", prefixType)
		}
		handler, err := c.checkHTTPHandlerArg(expr.Args[1], "http.useAt")
		if err != nil {
			return nil, "", err
		}
		c.info.HTTPCalls[expr] = HTTPCallSig{Kind: HTTPCallUseAt, HandlerName: handler.Name, HandlerSig: handler}
		return ast.StringType, OriginUnknown, nil
	case "get", "post", "put", "delete", "patch":
		if !allowStatementOnly {
			return nil, "", typeError(expr.Start, "http.%s can only be used as a statement", expr.Callee)
		}
		if len(expr.Args) != 2 {
			return nil, "", typeError(expr.Start, "http.%s expects 2 arguments, got %d", expr.Callee, len(expr.Args))
		}
		pathType, err := c.checkExpr(locals, expr.Args[0], false)
		if err != nil {
			return nil, "", err
		}
		if !ast.TypeEqual(pathType, ast.StringType) {
			return nil, "", typeError(expr.Args[0].Pos(), "http.%s path has type %s, want string", expr.Callee, pathType)
		}
		handler, err := c.checkHTTPHandlerArg(expr.Args[1], "http."+expr.Callee)
		if err != nil {
			return nil, "", err
		}
		c.info.HTTPCalls[expr] = HTTPCallSig{Kind: HTTPCallKind(expr.Callee), HandlerName: handler.Name, HandlerSig: handler}
		return ast.StringType, OriginUnknown, nil
	case "route":
		if !allowStatementOnly {
			return nil, "", typeError(expr.Start, "http.route can only be used as a statement")
		}
		if len(expr.Args) != 3 {
			return nil, "", typeError(expr.Start, "http.route expects 3 arguments, got %d", len(expr.Args))
		}
		methodType, err := c.checkExpr(locals, expr.Args[0], false)
		if err != nil {
			return nil, "", err
		}
		pathType, err := c.checkExpr(locals, expr.Args[1], false)
		if err != nil {
			return nil, "", err
		}
		if !ast.TypeEqual(methodType, ast.StringType) {
			return nil, "", typeError(expr.Args[0].Pos(), "http.route method has type %s, want string", methodType)
		}
		if !ast.TypeEqual(pathType, ast.StringType) {
			return nil, "", typeError(expr.Args[1].Pos(), "http.route path has type %s, want string", pathType)
		}
		handler, err := c.checkHTTPHandlerArg(expr.Args[2], "http.route")
		if err != nil {
			return nil, "", err
		}
		c.info.HTTPCalls[expr] = HTTPCallSig{Kind: HTTPCallRoute, HandlerName: handler.Name, HandlerSig: handler}
		return ast.StringType, OriginUnknown, nil
	case "notFound":
		if !allowStatementOnly {
			return nil, "", typeError(expr.Start, "http.notFound can only be used as a statement")
		}
		if len(expr.Args) != 1 {
			return nil, "", typeError(expr.Start, "http.notFound expects 1 argument, got %d", len(expr.Args))
		}
		handler, err := c.checkHTTPHandlerArg(expr.Args[0], "http.notFound")
		if err != nil {
			return nil, "", err
		}
		c.info.HTTPCalls[expr] = HTTPCallSig{Kind: HTTPCallNotFound, HandlerName: handler.Name, HandlerSig: handler}
		return ast.StringType, OriginUnknown, nil
	case "param":
		if len(expr.Args) != 2 {
			return nil, "", typeError(expr.Start, "http.param expects 2 arguments, got %d", len(expr.Args))
		}
		reqType, err := c.checkExpr(locals, expr.Args[0], false)
		if err != nil {
			return nil, "", err
		}
		nameType, err := c.checkExpr(locals, expr.Args[1], false)
		if err != nil {
			return nil, "", err
		}
		if !ast.TypeEqual(reqType, ast.IntType) {
			return nil, "", typeError(expr.Args[0].Pos(), "http.param request has type %s, want int", reqType)
		}
		if !ast.TypeEqual(nameType, ast.StringType) {
			return nil, "", typeError(expr.Args[1].Pos(), "http.param name has type %s, want string", nameType)
		}
		c.info.HTTPCalls[expr] = HTTPCallSig{Kind: HTTPCallParam}
		return ast.StringType, OriginFrameOwned, nil
	case "set":
		if !allowStatementOnly {
			return nil, "", typeError(expr.Start, "http.set can only be used as a statement")
		}
		if len(expr.Args) != 3 {
			return nil, "", typeError(expr.Start, "http.set expects 3 arguments, got %d", len(expr.Args))
		}
		reqType, err := c.checkExpr(locals, expr.Args[0], false)
		if err != nil {
			return nil, "", err
		}
		keyType, err := c.checkExpr(locals, expr.Args[1], false)
		if err != nil {
			return nil, "", err
		}
		valType, err := c.checkExpr(locals, expr.Args[2], false)
		if err != nil {
			return nil, "", err
		}
		if !ast.TypeEqual(reqType, ast.IntType) {
			return nil, "", typeError(expr.Args[0].Pos(), "http.set request has type %s, want int", reqType)
		}
		if !ast.TypeEqual(keyType, ast.StringType) {
			return nil, "", typeError(expr.Args[1].Pos(), "http.set key has type %s, want string", keyType)
		}
		if !ast.TypeEqual(valType, ast.StringType) {
			return nil, "", typeError(expr.Args[2].Pos(), "http.set value has type %s, want string", valType)
		}
		c.info.HTTPCalls[expr] = HTTPCallSig{Kind: HTTPCallSet}
		return ast.StringType, OriginUnknown, nil
	case "context":
		if len(expr.Args) != 2 {
			return nil, "", typeError(expr.Start, "http.context expects 2 arguments, got %d", len(expr.Args))
		}
		reqType, err := c.checkExpr(locals, expr.Args[0], false)
		if err != nil {
			return nil, "", err
		}
		keyType, err := c.checkExpr(locals, expr.Args[1], false)
		if err != nil {
			return nil, "", err
		}
		if !ast.TypeEqual(reqType, ast.IntType) {
			return nil, "", typeError(expr.Args[0].Pos(), "http.context request has type %s, want int", reqType)
		}
		if !ast.TypeEqual(keyType, ast.StringType) {
			return nil, "", typeError(expr.Args[1].Pos(), "http.context key has type %s, want string", keyType)
		}
		c.info.HTTPCalls[expr] = HTTPCallSig{Kind: HTTPCallContext}
		return ast.StringType, OriginFrameOwned, nil
	case "setHeader":
		if !allowStatementOnly {
			return nil, "", typeError(expr.Start, "http.setHeader can only be used as a statement")
		}
		if len(expr.Args) != 3 {
			return nil, "", typeError(expr.Start, "http.setHeader expects 3 arguments, got %d", len(expr.Args))
		}
		reqType, err := c.checkExpr(locals, expr.Args[0], false)
		if err != nil {
			return nil, "", err
		}
		nameType, err := c.checkExpr(locals, expr.Args[1], false)
		if err != nil {
			return nil, "", err
		}
		valType, err := c.checkExpr(locals, expr.Args[2], false)
		if err != nil {
			return nil, "", err
		}
		if !ast.TypeEqual(reqType, ast.IntType) {
			return nil, "", typeError(expr.Args[0].Pos(), "http.setHeader request has type %s, want int", reqType)
		}
		if !ast.TypeEqual(nameType, ast.StringType) {
			return nil, "", typeError(expr.Args[1].Pos(), "http.setHeader name has type %s, want string", nameType)
		}
		if !ast.TypeEqual(valType, ast.StringType) {
			return nil, "", typeError(expr.Args[2].Pos(), "http.setHeader value has type %s, want string", valType)
		}
		c.info.HTTPCalls[expr] = HTTPCallSig{Kind: HTTPCallSetHeader}
		return ast.StringType, OriginUnknown, nil
	case "text", "json":
		if !allowStatementOnly {
			return nil, "", typeError(expr.Start, "http.%s can only be used as a statement", expr.Callee)
		}
		if len(expr.Args) != 3 {
			return nil, "", typeError(expr.Start, "http.%s expects 3 arguments, got %d", expr.Callee, len(expr.Args))
		}
		reqType, err := c.checkExpr(locals, expr.Args[0], false)
		if err != nil {
			return nil, "", err
		}
		statusType, err := c.checkExpr(locals, expr.Args[1], false)
		if err != nil {
			return nil, "", err
		}
		bodyType, err := c.checkExpr(locals, expr.Args[2], false)
		if err != nil {
			return nil, "", err
		}
		if !ast.TypeEqual(reqType, ast.IntType) {
			return nil, "", typeError(expr.Args[0].Pos(), "http.%s request has type %s, want int", expr.Callee, reqType)
		}
		if !ast.TypeEqual(statusType, ast.IntType) {
			return nil, "", typeError(expr.Args[1].Pos(), "http.%s status has type %s, want int", expr.Callee, statusType)
		}
		if !ast.TypeEqual(bodyType, ast.StringType) {
			return nil, "", typeError(expr.Args[2].Pos(), "http.%s body has type %s, want string", expr.Callee, bodyType)
		}
		kind := HTTPCallText
		if expr.Callee == "json" {
			kind = HTTPCallJSON
		}
		c.info.HTTPCalls[expr] = HTTPCallSig{Kind: kind}
		return ast.StringType, OriginUnknown, nil
	case "status":
		if !allowStatementOnly {
			return nil, "", typeError(expr.Start, "http.status can only be used as a statement")
		}
		if len(expr.Args) != 2 {
			return nil, "", typeError(expr.Start, "http.status expects 2 arguments, got %d", len(expr.Args))
		}
		reqType, err := c.checkExpr(locals, expr.Args[0], false)
		if err != nil {
			return nil, "", err
		}
		statusType, err := c.checkExpr(locals, expr.Args[1], false)
		if err != nil {
			return nil, "", err
		}
		if !ast.TypeEqual(reqType, ast.IntType) {
			return nil, "", typeError(expr.Args[0].Pos(), "http.status request has type %s, want int", reqType)
		}
		if !ast.TypeEqual(statusType, ast.IntType) {
			return nil, "", typeError(expr.Args[1].Pos(), "http.status status has type %s, want int", statusType)
		}
		c.info.HTTPCalls[expr] = HTTPCallSig{Kind: HTTPCallStatus}
		return ast.StringType, OriginUnknown, nil
	case "method", "path", "query", "body":
		if len(expr.Args) != 1 {
			return nil, "", typeError(expr.Start, "http.%s expects 1 argument, got %d", expr.Callee, len(expr.Args))
		}
		requestType, err := c.checkExpr(locals, expr.Args[0], false)
		if err != nil {
			return nil, "", err
		}
		if !ast.TypeEqual(requestType, ast.IntType) {
			return nil, "", typeError(expr.Args[0].Pos(), "http.%s request has type %s, want int", expr.Callee, requestType)
		}
		c.info.HTTPCalls[expr] = HTTPCallSig{Kind: HTTPCallKind(expr.Callee)}
		return ast.StringType, OriginFrameOwned, nil
	case "header":
		if len(expr.Args) != 2 {
			return nil, "", typeError(expr.Start, "http.header expects 2 arguments, got %d", len(expr.Args))
		}
		requestType, err := c.checkExpr(locals, expr.Args[0], false)
		if err != nil {
			return nil, "", err
		}
		nameType, err := c.checkExpr(locals, expr.Args[1], false)
		if err != nil {
			return nil, "", err
		}
		if !ast.TypeEqual(requestType, ast.IntType) {
			return nil, "", typeError(expr.Args[0].Pos(), "http.header request has type %s, want int", requestType)
		}
		if !ast.TypeEqual(nameType, ast.StringType) {
			return nil, "", typeError(expr.Args[1].Pos(), "http.header name has type %s, want string", nameType)
		}
		c.info.HTTPCalls[expr] = HTTPCallSig{Kind: HTTPCallHeader}
		return ast.StringType, OriginFrameOwned, nil
	case "respond":
		if !allowStatementOnly {
			return nil, "", typeError(expr.Start, "http.respond can only be used as a statement")
		}
		if len(expr.Args) != 4 {
			return nil, "", typeError(expr.Start, "http.respond expects 4 arguments, got %d", len(expr.Args))
		}
		argTypes := make([]ast.Type, 0, len(expr.Args))
		for _, arg := range expr.Args {
			argType, err := c.checkExpr(locals, arg, false)
			if err != nil {
				return nil, "", err
			}
			argTypes = append(argTypes, argType)
		}
		wants := []ast.Type{ast.IntType, ast.IntType, ast.StringType, ast.StringType}
		names := []string{"request", "status", "contentType", "body"}
		for i, want := range wants {
			if !ast.TypeEqual(argTypes[i], want) {
				return nil, "", typeError(expr.Args[i].Pos(), "http.respond %s has type %s, want %s", names[i], argTypes[i], want)
			}
		}
		c.info.HTTPCalls[expr] = HTTPCallSig{Kind: HTTPCallRespond}
		return ast.StringType, OriginUnknown, nil
	default:
		return nil, "", typeError(expr.Start, "package %q has no function %q", expr.Package, expr.Callee)
	}
}

func isGPUCoordinate(kind GPUCallKind) bool {
	switch kind {
	case GPUCallGlobalX, GPUCallGlobalY, GPUCallGlobalZ, GPUCallThreadX, GPUCallThreadY, GPUCallThreadZ, GPUCallBlockX, GPUCallBlockY, GPUCallBlockZ, GPUCallBlockDimX, GPUCallBlockDimY, GPUCallBlockDimZ:
		return true
	}
	return false
}

func (c *checker) checkGPUCall(locals *scope, expr *ast.CallExpr, allowStatementOnly bool) (ast.Type, Origin, error) {
	switch expr.Callee {
	case "alloc":
		return nil, "", typeError(expr.Start, "gpu.alloc must be assigned to an explicitly typed gpu.Buffer")
	case "atomicAdd", "atomicMin", "atomicMax":
		return nil, "", typeError(expr.Start, "gpu.%s is a kernel-only statement", expr.Callee)
	case "shared", "barrier":
		return nil, "", typeError(expr.Start, "gpu.%s requires a kernel shared declaration or barrier statement", expr.Callee)
	case "view":
		if len(expr.Args) != 3 {
			return nil, "", typeError(expr.Start, "gpu.view expects a buffer, start and end")
		}
		t, err := c.checkExpr(locals, expr.Args[0], false)
		if err != nil {
			return nil, "", err
		}
		if _, ok := t.(*ast.GPUBufferType); !ok {
			return nil, "", typeError(expr.Start, "gpu.view expects a gpu.Buffer, got %s", t)
		}
		for _, bound := range expr.Args[1:] {
			bt, err := c.checkExpr(locals, bound, false)
			if err != nil {
				return nil, "", err
			}
			if bt != ast.IntType {
				return nil, "", typeError(bound.Pos(), "gpu.view bounds must be int")
			}
		}
		c.info.UsesGPULibrary = true
		c.info.GPUCalls[expr] = GPUCallSig{Kind: GPUCallView, BufferType: t}
		return t, OriginOwned, nil
	case "sum", "max", "argmax":
		if len(expr.Args) != 1 {
			return nil, "", typeError(expr.Start, "gpu.%s expects 1 argument, got %d", expr.Callee, len(expr.Args))
		}
		t, err := c.checkExpr(locals, expr.Args[0], false)
		if err != nil {
			return nil, "", err
		}
		buf, ok := t.(*ast.GPUBufferType)
		if !ok {
			return nil, "", typeError(expr.Start, "gpu.%s expects a gpu.Buffer, got %s", expr.Callee, t)
		}
		c.info.UsesGPULibrary = true
		c.info.GPUCalls[expr] = GPUCallSig{Kind: GPUCallKind(expr.Callee), BufferType: buf}
		if expr.Callee == "argmax" {
			return ast.IntType, OriginOwned, nil
		}
		return buf.Elem, OriginOwned, nil
	case "from":
		return c.checkGPUFrom(locals, expr)
	case "copyToDevice", "copyToHost", "to":
		if !allowStatementOnly {
			return nil, "", typeError(expr.Start, "gpu.%s can only be used as a statement", expr.Callee)
		}
		if len(expr.Args) != 2 {
			return nil, "", typeError(expr.Start, "gpu.%s expects 2 arguments, got %d", expr.Callee, len(expr.Args))
		}
		left, err := c.checkExpr(locals, expr.Args[0], false)
		if err != nil {
			return nil, "", err
		}
		right, err := c.checkExpr(locals, expr.Args[1], false)
		if err != nil {
			return nil, "", err
		}
		kind := GPUCallKind(expr.Callee)
		host, device := left, right
		hostExpr, deviceExpr := expr.Args[0], expr.Args[1]
		if expr.Callee != "copyToDevice" {
			if expr.Callee == "to" {
				kind = GPUCallCopyToHost
			}
			device, host = left, right
			deviceExpr, hostExpr = expr.Args[0], expr.Args[1]
		}
		hostSlice, ok := host.(*ast.SliceType)
		if !ok {
			return nil, "", typeError(hostExpr.Pos(), "gpu.%s host argument must be slice, got %s", expr.Callee, host)
		}
		deviceBuffer, ok := device.(*ast.GPUBufferType)
		if !ok {
			return nil, "", typeError(deviceExpr.Pos(), "gpu.%s device argument must be gpu.Buffer, got %s", expr.Callee, device)
		}
		if !ast.TypeEqual(hostSlice.Elem, deviceBuffer.Elem) {
			return nil, "", typeError(expr.Start, "gpu.%s element type mismatch: host has %s, device has %s", expr.Callee, hostSlice.Elem, deviceBuffer.Elem)
		}
		if kind == GPUCallCopyToHost {
			if err := c.checkCanMutate(hostExpr); err != nil {
				return nil, "", err
			}
		}
		c.info.GPUCalls[expr] = GPUCallSig{Kind: kind}
		return ast.StringType, OriginUnknown, nil
	case "uploadCount", "downloadCount":
		if len(expr.Args) != 0 {
			return nil, "", typeError(expr.Start, "gpu.%s expects no arguments", expr.Callee)
		}
		c.info.UsesGPULibrary = true
		c.info.GPUCalls[expr] = GPUCallSig{Kind: GPUCallKind(expr.Callee)}
		return ast.IntType, OriginOwned, nil
	case "useStream", "record", "wait", "elapsedMicros":
		want := 1
		if expr.Callee == "elapsedMicros" {
			want = 2
		} else if !allowStatementOnly {
			return nil, "", typeError(expr.Start, "gpu.%s can only be used as a statement", expr.Callee)
		}
		if len(expr.Args) != want {
			return nil, "", typeError(expr.Start, "gpu.%s expects %d literal names", expr.Callee, want)
		}
		for i, arg := range expr.Args {
			lit, ok := arg.(*ast.StringLiteral)
			if !ok || len(lit.Value) > 64 || lit.Value == "" && expr.Callee != "useStream" || strings.Trim(lit.Value, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_.-") != "" {
				return nil, "", typeError(arg.Pos(), "gpu.%s requires a literal name of up to 64 letters, digits, dots, underscores or hyphens", expr.Callee)
			}
			if err := c.checkGPUStringArg(locals, expr, i); err != nil {
				return nil, "", err
			}
		}
		c.info.UsesGPULibrary = true
		c.info.GPUCalls[expr] = GPUCallSig{Kind: GPUCallKind(expr.Callee)}
		if want == 2 {
			return ast.IntType, OriginOwned, nil
		}
		return ast.StringType, OriginUnknown, nil
	case "free", "sync":
		if !allowStatementOnly {
			return nil, "", typeError(expr.Start, "gpu.%s can only be used as a statement", expr.Callee)
		}
		if expr.Callee == "sync" {
			if len(expr.Args) != 0 {
				return nil, "", typeError(expr.Start, "gpu.sync expects 0 arguments, got %d", len(expr.Args))
			}
			c.info.GPUCalls[expr] = GPUCallSig{Kind: GPUCallSync}
			return ast.StringType, OriginUnknown, nil
		}
		if len(expr.Args) != 1 {
			return nil, "", typeError(expr.Start, "gpu.free expects 1 argument, got %d", len(expr.Args))
		}
		argType, err := c.checkExpr(locals, expr.Args[0], false)
		if err != nil {
			return nil, "", err
		}
		if _, ok := argType.(*ast.GPUBufferType); !ok {
			return nil, "", typeError(expr.Args[0].Pos(), "gpu.free expects gpu.Buffer, got %s", argType)
		}
		c.info.GPUCalls[expr] = GPUCallSig{Kind: GPUCallFree}
		return ast.StringType, OriginUnknown, nil
	case "tryMount":
		if len(expr.Args) != 2 {
			return nil, "", typeError(expr.Start, "gpu.tryMount expects a path and a literal layout")
		}
		for i := range expr.Args {
			if err := c.checkGPUStringArg(locals, expr, i); err != nil {
				return nil, "", err
			}
		}
		if _, ok := expr.Args[1].(*ast.StringLiteral); !ok {
			return nil, "", typeError(expr.Start, "expected literal model layout")
		}
		c.info.GPUCalls[expr] = GPUCallSig{Kind: GPUCallTryMount}
		return ast.BoolType, OriginOwned, nil
	case "mount":
		return c.checkGPUMount(locals, expr, allowStatementOnly)
	case "workspaceFloat", "workspaceInt":
		return c.checkGPUWorkspace(locals, expr, allowStatementOnly)
	case "floats", "ints", "borrowFloat", "borrowInt", "hostFloats", "hostInts", "scalar", "dim", "ready":
		return c.checkGPUTensor(locals, expr)
	case "finish":
		return c.checkGPUFinish(locals, expr, allowStatementOnly)
	case "launch":
		return c.checkGPULaunch(locals, expr, allowStatementOnly, 0)
	case "launch1d":
		return c.checkGPULaunch(locals, expr, allowStatementOnly, 1)
	case "launch2d":
		return c.checkGPULaunch(locals, expr, allowStatementOnly, 2)
	case "globalX", "globalY", "globalZ", "threadX", "threadY", "threadZ", "blockX", "blockY", "blockZ", "blockDimX", "blockDimY", "blockDimZ":
		if len(expr.Args) != 0 {
			return nil, "", typeError(expr.Start, "gpu.%s expects 0 arguments, got %d", expr.Callee, len(expr.Args))
		}
		c.info.GPUCalls[expr] = GPUCallSig{Kind: GPUCallKind(expr.Callee)}
		return ast.IntType, OriginOwned, nil
	default:
		return nil, "", typeError(expr.Start, "package %q has no function %q", expr.Package, expr.Callee)
	}
}

func (c *checker) checkGPUStringArg(locals *scope, expr *ast.CallExpr, index int) error {
	argType, err := c.checkExpr(locals, expr.Args[index], false)
	if err != nil {
		return err
	}
	if !ast.TypeEqual(argType, ast.StringType) {
		return typeError(expr.Args[index].Pos(), "gpu.%s name has type %s, want string", expr.Callee, argType)
	}
	return nil
}

func (c *checker) checkGPUMount(locals *scope, expr *ast.CallExpr, allowStatementOnly bool) (ast.Type, Origin, error) {
	if !allowStatementOnly {
		return nil, "", typeError(expr.Start, "gpu.mount can only be used as a statement")
	}
	if len(expr.Args) != 1 {
		return nil, "", typeError(expr.Start, "gpu.mount expects 1 argument, got %d", len(expr.Args))
	}
	if err := c.checkGPUStringArg(locals, expr, 0); err != nil {
		return nil, "", err
	}
	c.info.GPUCalls[expr] = GPUCallSig{Kind: GPUCallMount}
	return ast.StringType, OriginUnknown, nil
}

func (c *checker) checkGPUWorkspace(locals *scope, expr *ast.CallExpr, allowStatementOnly bool) (ast.Type, Origin, error) {
	if !allowStatementOnly {
		return nil, "", typeError(expr.Start, "gpu.%s can only be used as a statement", expr.Callee)
	}
	if len(expr.Args) != 2 {
		return nil, "", typeError(expr.Start, "gpu.%s expects 2 arguments, got %d", expr.Callee, len(expr.Args))
	}
	if err := c.checkGPUStringArg(locals, expr, 0); err != nil {
		return nil, "", err
	}
	countType, err := c.checkExpr(locals, expr.Args[1], false)
	if err != nil {
		return nil, "", err
	}
	if !ast.TypeEqual(countType, ast.IntType) {
		return nil, "", typeError(expr.Args[1].Pos(), "gpu.%s length has type %s, want int", expr.Callee, countType)
	}
	kind := GPUCallWorkspaceFloat
	if expr.Callee == "workspaceInt" {
		kind = GPUCallWorkspaceInt
	}
	c.info.GPUCalls[expr] = GPUCallSig{Kind: kind}
	return ast.StringType, OriginUnknown, nil
}

func (c *checker) checkGPUTensor(locals *scope, expr *ast.CallExpr) (ast.Type, Origin, error) {
	switch expr.Callee {
	case "dim":
		if len(expr.Args) != 2 {
			return nil, "", typeError(expr.Start, "gpu.dim expects 2 arguments, got %d", len(expr.Args))
		}
		if err := c.checkGPUStringArg(locals, expr, 0); err != nil {
			return nil, "", err
		}
		axisType, err := c.checkExpr(locals, expr.Args[1], false)
		if err != nil {
			return nil, "", err
		}
		if !ast.TypeEqual(axisType, ast.IntType) {
			return nil, "", typeError(expr.Args[1].Pos(), "gpu.dim axis has type %s, want int", axisType)
		}
		c.info.GPUCalls[expr] = GPUCallSig{Kind: GPUCallDim}
		return ast.IntType, OriginOwned, nil
	case "scalar":
		if len(expr.Args) != 1 {
			return nil, "", typeError(expr.Start, "gpu.scalar expects 1 argument, got %d", len(expr.Args))
		}
		if err := c.checkGPUStringArg(locals, expr, 0); err != nil {
			return nil, "", err
		}
		c.info.GPUCalls[expr] = GPUCallSig{Kind: GPUCallScalar}
		return ast.FloatType, OriginOwned, nil
	case "ready", "hostFloats", "hostInts", "floats", "ints", "borrowFloat", "borrowInt":
		if len(expr.Args) != 1 {
			return nil, "", typeError(expr.Start, "gpu.%s expects 1 argument, got %d", expr.Callee, len(expr.Args))
		}
		if err := c.checkGPUStringArg(locals, expr, 0); err != nil {
			return nil, "", err
		}
	default:
		return nil, "", typeError(expr.Start, "package %q has no function %q", expr.Package, expr.Callee)
	}
	switch expr.Callee {
	case "floats":
		typ := &ast.GPUBufferType{Elem: ast.FloatType}
		c.info.GPUCalls[expr] = GPUCallSig{Kind: GPUCallFloats, BufferType: typ}
		return typ, OriginBorrowed, nil
	case "ints":
		typ := &ast.GPUBufferType{Elem: ast.IntType}
		c.info.GPUCalls[expr] = GPUCallSig{Kind: GPUCallInts, BufferType: typ}
		return typ, OriginBorrowed, nil
	case "borrowFloat":
		typ := &ast.GPUBufferType{Elem: ast.FloatType}
		c.info.GPUCalls[expr] = GPUCallSig{Kind: GPUCallBorrowFloat, BufferType: typ}
		return typ, OriginBorrowed, nil
	case "borrowInt":
		typ := &ast.GPUBufferType{Elem: ast.IntType}
		c.info.GPUCalls[expr] = GPUCallSig{Kind: GPUCallBorrowInt, BufferType: typ}
		return typ, OriginBorrowed, nil
	case "hostFloats", "ready":
		typ := &ast.SliceType{Elem: ast.FloatType}
		kind := GPUCallHostFloats
		if expr.Callee == "ready" {
			kind = GPUCallReady
		}
		c.info.GPUCalls[expr] = GPUCallSig{Kind: kind}
		return typ, OriginBorrowed, nil
	default:
		typ := &ast.SliceType{Elem: ast.IntType}
		c.info.GPUCalls[expr] = GPUCallSig{Kind: GPUCallHostInts}
		return typ, OriginBorrowed, nil
	}
}

func (c *checker) checkGPUFinish(locals *scope, expr *ast.CallExpr, allowStatementOnly bool) (ast.Type, Origin, error) {
	if !allowStatementOnly {
		return nil, "", typeError(expr.Start, "gpu.finish can only be used as a statement")
	}
	if len(expr.Args) != 2 {
		return nil, "", typeError(expr.Start, "gpu.finish expects 2 arguments, got %d", len(expr.Args))
	}
	requestType, err := c.checkExpr(locals, expr.Args[0], false)
	if err != nil {
		return nil, "", err
	}
	if !ast.TypeEqual(requestType, ast.IntType) {
		return nil, "", typeError(expr.Args[0].Pos(), "gpu.finish request has type %s, want int", requestType)
	}
	handler, err := c.checkHTTPHandlerArg(expr.Args[1], "gpu.finish")
	if err != nil {
		return nil, "", err
	}
	c.info.GPUCalls[expr] = GPUCallSig{Kind: GPUCallFinish, HandlerName: handler.Name}
	return ast.StringType, OriginUnknown, nil
}

func (c *checker) checkGPUFrom(locals *scope, expr *ast.CallExpr) (ast.Type, Origin, error) {
	if len(expr.Args) != 1 {
		return nil, "", typeError(expr.Start, "gpu.from expects 1 argument, got %d", len(expr.Args))
	}
	hostType, err := c.checkExpr(locals, expr.Args[0], false)
	if err != nil {
		return nil, "", err
	}
	hostSlice, ok := hostType.(*ast.SliceType)
	if !ok {
		return nil, "", typeError(expr.Args[0].Pos(), "gpu.from expects a slice, got %s", hostType)
	}
	if !gpuScalarType(hostSlice.Elem) {
		return nil, "", typeError(expr.Args[0].Pos(), "gpu.from element type must be int, int32, float, or float32, got %s", hostSlice.Elem)
	}
	bufferType := &ast.GPUBufferType{Elem: hostSlice.Elem}
	c.info.GPUCalls[expr] = GPUCallSig{Kind: GPUCallFrom, BufferType: bufferType}
	return bufferType, OriginOwned, nil
}

func (c *checker) checkGPULaunch(locals *scope, expr *ast.CallExpr, allowStatementOnly bool, axes int) (ast.Type, Origin, error) {
	launchName := expr.Callee
	if !allowStatementOnly {
		return nil, "", typeError(expr.Start, "gpu.%s can only be used as a statement", launchName)
	}
	dimCount := 6
	if axes > 0 {
		dimCount = axes
	}
	if len(expr.Args) < 1+dimCount {
		if axes == 0 {
			return nil, "", typeError(expr.Start, "gpu.launch expects kernel, 6 launch dimensions, and kernel args")
		}
		return nil, "", typeError(expr.Start, "gpu.%s expects a kernel, %d extents, and kernel arguments", launchName, dimCount)
	}
	kernelIdent, ok := expr.Args[0].(*ast.IdentExpr)
	if !ok {
		return nil, "", typeError(expr.Args[0].Pos(), "gpu.%s first argument must be a kernel name", launchName)
	}
	kernel, ok := c.info.Kernels[kernelIdent.Name]
	if !ok {
		return nil, "", typeError(expr.Args[0].Pos(), "undefined kernel %q", kernelIdent.Name)
	}
	for i := 1; i <= dimCount; i++ {
		argType, err := c.checkExpr(locals, expr.Args[i], false)
		if err != nil {
			return nil, "", err
		}
		if !ast.TypeEqual(argType, ast.IntType) {
			return nil, "", typeError(expr.Args[i].Pos(), "gpu.%s extent %d has type %s, want int", launchName, i, argType)
		}
	}
	if axes > 0 {
		if len(kernel.Params) < axes {
			return nil, "", typeError(expr.Start, "gpu.%s kernel %s needs %d int coordinate parameters before its other arguments", launchName, kernel.Name, axes)
		}
		for i := 0; i < axes; i++ {
			if !ast.TypeEqual(kernel.Params[i].Type, ast.IntType) {
				return nil, "", typeError(expr.Start, "gpu.%s kernel %s coordinate parameter %q must be int, got %s", launchName, kernel.Name, kernel.Params[i].Name, kernel.Params[i].Type)
			}
		}
	}
	if prev, seen := c.info.KernelAxes[kernel.Name]; seen && prev != axes {
		return nil, "", typeError(expr.Start, "kernel %q is launched with two different shapes", kernel.Name)
	}
	c.info.KernelAxes[kernel.Name] = axes

	kernelArgs := expr.Args[1+dimCount:]
	wantParams := kernel.Params
	if axes > 0 {
		wantParams = kernel.Params[axes:]
	}
	if len(kernelArgs) != len(wantParams) {
		return nil, "", typeError(expr.Start, "gpu.%s kernel %s expects %d arguments, got %d", launchName, kernel.Name, len(wantParams), len(kernelArgs))
	}
	for i, arg := range kernelArgs {
		argType, err := c.checkExpr(locals, arg, false)
		if err != nil {
			return nil, "", err
		}
		want := wantParams[i].Type
		argType = c.coerceNil(arg, argType, want)
		if !ast.TypeEqual(argType, want) {
			return nil, "", typeError(arg.Pos(), "argument %d to kernel %s has type %s, want %s", i+1, kernel.Name, argType, want)
		}
	}
	kind := GPUCallLaunch
	if axes == 1 {
		kind = GPUCallLaunch1D
	} else if axes == 2 {
		kind = GPUCallLaunch2D
	}
	c.info.GPUCalls[expr] = GPUCallSig{Kind: kind, KernelName: kernel.Name, KernelSig: kernel}
	return ast.StringType, OriginUnknown, nil
}

func (c *checker) checkStdlibCall(expr *ast.CallExpr, member stdlib.Member, argTypes []ast.Type, allowStatementOnly bool) (ast.Type, Origin, error) {
	if member.Package == "fmt" {
		return c.checkFmtCall(expr, member, argTypes, allowStatementOnly)
	}
	if member.Package == "sort" {
		return c.checkSortCall(expr, member, argTypes, allowStatementOnly)
	}
	if member.Package == "rand" {
		return c.checkRandCall(expr, member, argTypes, allowStatementOnly)
	}
	if member.Package == "testing" {
		return c.checkTestingCall(expr, member, argTypes, allowStatementOnly)
	}
	displayName := member.SourceName()
	if member.StatementOnly && !allowStatementOnly {
		return nil, "", typeError(expr.Start, "%s can only be used as a statement", displayName)
	}
	if len(argTypes) != len(member.Params) {
		return nil, "", typeError(expr.Start, "%s expects %d arguments, got %d", displayName, len(member.Params), len(argTypes))
	}
	for i, argType := range argTypes {
		want := member.Params[i].Type
		argType = c.coerceNil(expr.Args[i], argType, want)
		if !ast.TypeEqual(argType, want) {
			return nil, "", typeError(expr.Args[i].Pos(), "%s %s has type %s, want %s", displayName, member.Params[i].Name, argType, want)
		}
	}

	if member.Package == "sqlite" {
		c.info.UsesSQLite = true
		c.info.SQLiteCalls[expr] = SQLiteCallSig{Kind: SQLiteCallKind(member.Kind)}
	} else if member.Package == "json" {
		c.info.UsesJSON = true
		c.info.JSONCalls[expr] = JSONCallSig{Kind: JSONCallKind(member.Kind)}
	} else if member.Package == "jwt" {
		c.info.UsesJWT = true
		c.info.JWTCalls[expr] = JWTCallSig{Kind: JWTCallKind(member.Kind)}
	} else if member.Package == "strings" {
		c.registerStringsStructs()
		c.info.StringsCalls[expr] = StringsCallSig{Kind: StringsCallKind(member.Kind)}
	} else if member.Package == "strconv" {
		c.info.StrconvCalls[expr] = StrconvCallSig{Kind: StrconvCallKind(member.Kind)}
	} else if member.Package == "os" {
		kind := OSCallKind(member.Kind)
		c.info.OSCalls[expr] = OSCallSig{Kind: kind}
		if kind == OSCallArgs {
			c.info.UsesArgs = true
		}
		if kind == OSCallEnv || kind == OSCallGetenv || kind == OSCallLookupEnv {
			c.info.UsesEnv = true
		}
	} else if member.Package == "bytes" {
		if member.StatementOnly {
			if err := c.checkCanMutate(expr.Args[0]); err != nil {
				return nil, "", err
			}
		}
		c.info.BytesCalls[expr] = BytesCallSig{Kind: BytesCallKind(member.Kind)}
	} else if member.Package == "net" {
		c.info.UsesNet = true
		c.registerNetStructs()
		c.info.NetCalls[expr] = NetCallSig{Kind: NetCallKind(member.Kind)}
	} else if member.Package == "math" {
		c.info.MathCalls[expr] = MathCallSig{Kind: MathCallKind(member.Kind)}
	} else {
		c.info.IOCalls[expr] = IOCallSig{Kind: IOCallKind(member.Kind)}
		if member.Kind == stdlib.CallEnv {
			c.info.UsesEnv = true
		}
	}
	return member.ReturnType, originForStdlibResult(member.ResultOrigin), nil
}

func originForStdlibResult(origin stdlib.ResultOrigin) Origin {
	switch origin {
	case stdlib.ResultOwned:
		return OriginOwned
	case stdlib.ResultFrameOwned:
		return OriginFrameOwned
	default:
		return OriginUnknown
	}
}

func isNumericType(typ ast.Type) bool {
	return ast.IsNumericType(typ)
}

func numericConversionType(pos token.Position, target ast.Type, value ast.Type) (ast.Type, error) {
	if !isNumericType(target) {
		return nil, typeError(pos, "cannot convert to non-numeric type %s", target)
	}
	if !isNumericType(value) {
		return nil, typeError(pos, "cannot convert %s to %s", value, target)
	}
	return target, nil
}

func unaryType(pos token.Position, operator string, operand ast.Type) (ast.Type, error) {
	switch operator {
	case "!":
		if ast.TypeEqual(operand, ast.BoolType) {
			return ast.BoolType, nil
		}
		return nil, typeError(pos, "operator %q requires a bool operand, got %s", operator, operand)
	case "-":
		if ast.IsUnsignedIntType(operand) {
			return nil, typeError(pos, "operator %q cannot negate unsigned type %s", operator, operand)
		}
		if ast.IsNumericType(operand) {
			return operand, nil
		}
		return nil, typeError(pos, "operator %q requires a numeric operand, got %s", operator, operand)
	case "~":
		if ast.IsIntType(operand) {
			return operand, nil
		}
		return nil, typeError(pos, "operator %q requires an integer operand, got %s", operator, operand)
	default:
		return nil, typeError(pos, "unsupported operator %q", operator)
	}
}

func binaryType(pos token.Position, operator string, leftType ast.Type, rightType ast.Type) (ast.Type, error) {
	switch operator {
	case "+":
		if ast.TypeEqual(leftType, ast.StringType) && ast.TypeEqual(rightType, ast.StringType) {
			return ast.StringType, nil
		}
		if ast.TypeEqual(leftType, rightType) && ast.IsNumericType(leftType) {
			return leftType, nil
		}
		return nil, typeError(pos, "operator %q requires matching numeric operands or string operands, got %s and %s", operator, leftType, rightType)
	case "&&", "||":
		if ast.TypeEqual(leftType, ast.BoolType) && ast.TypeEqual(rightType, ast.BoolType) {
			return ast.BoolType, nil
		}
		return nil, typeError(pos, "operator %q requires bool operands, got %s and %s", operator, leftType, rightType)
	case "%", "&", "|", "^", "<<", ">>":
		if ast.TypeEqual(leftType, rightType) && ast.IsIntType(leftType) {
			return leftType, nil
		}
		return nil, typeError(pos, "operator %q requires matching integer operands, got %s and %s", operator, leftType, rightType)
	case "-", "*", "/":
		if ast.TypeEqual(leftType, rightType) && ast.IsNumericType(leftType) {
			return leftType, nil
		}
		return nil, typeError(pos, "operator %q requires matching numeric operands, got %s and %s", operator, leftType, rightType)
	case "==", "!=":
		if ast.TypeEqual(leftType, rightType) && comparableType(leftType) {
			return ast.BoolType, nil
		}
		return nil, typeError(pos, "operator %q requires matching comparable operands, got %s and %s", operator, leftType, rightType)
	case "<", "<=", ">", ">=":
		if ast.TypeEqual(leftType, rightType) && ast.IsNumericType(leftType) {
			return ast.BoolType, nil
		}
		return nil, typeError(pos, "operator %q requires matching numeric operands, got %s and %s", operator, leftType, rightType)
	case "in":
		if ast.TypeEqual(leftType, ast.StringType) && ast.TypeEqual(rightType, ast.StringType) {
			return ast.BoolType, nil
		}
		return nil, typeError(pos, "operator %q requires string operands, got %s and %s", operator, leftType, rightType)
	default:
		return nil, typeError(pos, "unsupported operator %q", operator)
	}
}

func comparableType(typ ast.Type) bool {
	if _, isPtr := typ.(*ast.PointerType); isPtr {
		return true
	}
	return printableType(typ)
}

func printableType(typ ast.Type) bool {
	if _, isEnum := typ.(*ast.EnumType); isEnum {
		return true
	}
	return ast.IsNumericType(typ) ||
		ast.TypeEqual(typ, ast.StringType) ||
		ast.TypeEqual(typ, ast.BoolType) ||
		ast.TypeEqual(typ, ast.ErrorType)
}

func hasLength(typ ast.Type) bool {
	if ast.TypeEqual(typ, ast.StringType) {
		return true
	}
	if _, isMap := typ.(*ast.MapType); isMap {
		return true
	}
	_, ok := ast.ElementType(typ)
	return ok
}

func isMutableCollection(typ ast.Type) bool {
	if _, isMap := typ.(*ast.MapType); isMap {
		return true
	}
	_, ok := ast.ElementType(typ)
	return ok
}

func cloneableType(typ ast.Type) bool {
	switch typ.(type) {
	case *ast.StructType, *ast.PointerType, *ast.MapType:
		return true
	}
	return ast.TypeEqual(typ, ast.StringType) || isMutableCollection(typ)
}

func (c *checker) isDynamicType(typ ast.Type) bool {
	if tuple, ok := typ.(*ast.TupleType); ok {
		for _, elem := range tuple.Types {
			if c.isDynamicType(elem) {
				return true
			}
		}
		return false
	}
	if dynamicType(typ) {
		return true
	}
	if st, ok := typ.(*ast.StructType); ok {
		if sig, exists := c.info.Structs[st.TargetName()]; exists {
			for _, field := range sig.Fields {
				if c.isDynamicType(field.Type) {
					return true
				}
			}
		}
	}
	return false
}

func dynamicType(typ ast.Type) bool {
	if ast.TypeEqual(typ, ast.StringType) || ast.TypeEqual(typ, ast.ErrorType) || isMutableCollection(typ) {
		return true
	}
	if _, isPtr := typ.(*ast.PointerType); isPtr {
		return true
	}
	if tuple, ok := typ.(*ast.TupleType); ok {
		for _, t := range tuple.Types {
			if dynamicType(t) {
				return true
			}
		}
	}
	return false
}

func validateMutableParam(fn *ast.FuncDecl, param ast.Param) error {
	if !param.Mutable {
		return nil
	}
	if fn.Kernel {
		return typeError(param.Pos, "kernel parameter %q cannot be mut", param.Name)
	}
	if !isMutableCollection(param.Type) {
		return typeError(param.Pos, "mut parameter %q must be array, slice, list, or map, got %s", param.Name, param.Type)
	}
	return nil
}

func (c *checker) originForParam(param ast.Param) Origin {
	if param.Mutable {
		return OriginOwned
	}
	if _, isPtr := param.Type.(*ast.PointerType); isPtr {
		return OriginOwned
	}
	if c.isDynamicType(param.Type) {
		return OriginBorrowed
	}
	return OriginOwned
}

// opaqueSQLitePointer reports a sqlite connection or statement. Those values
// are heap identities. Cloning one copies the struct onto the caller frame
// and leaves the real handle's statement cache empty.
func opaqueSQLitePointer(typ ast.Type) bool {
	ptr, ok := typ.(*ast.PointerType)
	if !ok {
		return false
	}
	st, ok := ptr.Elem.(*ast.StructType)
	if !ok {
		return false
	}
	return st.Package == "sqlite" && (st.Name == "DB" || st.Name == "Stmt")
}

// returnedPointerOrigin is how a pointer crosses a return, whether the
// return is a single value or one element of a tuple. sqlite.DB and
// sqlite.Stmt stay the original heap identity. Every other pointer is
// copied into the caller, because new(T) allocates in the callee frame.
func returnedPointerOrigin(typ ast.Type) (Origin, bool) {
	if _, ok := typ.(*ast.PointerType); !ok {
		return OriginUnknown, false
	}
	if opaqueSQLitePointer(typ) {
		return OriginOwned, true
	}
	return OriginFrameOwned, true
}

func (c *checker) unpackedValue(value ast.Expression, index int, typ ast.Type) localInfo {
	if call, ok := value.(*ast.CallExpr); ok && index < len(c.calls[call]) {
		return c.calls[call][index]
	}
	result := localInfo{typ: typ, origin: OriginOwned}
	if _, lookup := value.(*ast.IndexExpr); lookup && index == 0 {
		result.origin = c.exprOrigin(value)
	} else if origin, ok := returnedPointerOrigin(typ); ok {
		result.origin = origin
	} else if dynamicType(typ) {
		result.origin = OriginFrameOwned
	}
	return result
}

func (c *checker) originForCallResult(typ ast.Type) Origin {
	if origin, ok := returnedPointerOrigin(typ); ok {
		return origin
	}
	if c.isDynamicType(typ) {
		return OriginUnknown
	}
	return OriginOwned
}

func binaryOrigin(operator string, typ ast.Type) Origin {
	if operator == "+" && ast.TypeEqual(typ, ast.StringType) {
		return OriginScratch
	}
	return OriginOwned
}

func (c *checker) indexOrigin(collectionType ast.Type, collectionOrigin Origin) Origin {
	if ast.TypeEqual(collectionType, ast.StringType) {
		return collectionOrigin
	}
	if mapType, ok := collectionType.(*ast.MapType); ok {
		if c.isDynamicType(mapType.Value) {
			return collectionOrigin
		}
		return OriginOwned
	}
	elemType, ok := ast.ElementType(collectionType)
	if ok && c.isDynamicType(elemType) {
		return collectionOrigin
	}
	return OriginOwned
}

func (c *checker) setExpr(expr ast.Expression, typ ast.Type, origin Origin) {
	c.info.ExprTypes[expr] = typ
	c.info.ExprOrigins[expr] = origin
}

func (c *checker) exprOrigin(expr ast.Expression) Origin {
	origin, ok := c.info.ExprOrigins[expr]
	if !ok {
		return OriginUnknown
	}
	return origin
}

// A container can have writable aliases that predate this store. Marking
// just the destination variable read-only would leave those aliases writable.
func (c *checker) checkCollectionStore(value ast.Expression) error {
	if _, isStruct := c.info.ExprTypes[value].(*ast.StructType); isStruct || isMutableCollection(c.info.ExprTypes[value]) {
		switch c.exprOrigin(value) {
		case OriginBorrowed, OriginUnknown:
			return typeError(value.Pos(), "cannot store a collection without mutable ownership; use clone to store a copy")
		}
	}
	return nil
}

func (c *checker) checkCanMutate(expr ast.Expression) error {
	switch c.exprOrigin(expr) {
	case OriginBorrowed:
		return typeError(expr.Pos(), "cannot mutate parameter-owned collection")
	case OriginUnknown:
		return typeError(expr.Pos(), "cannot mutate collection with unknown ownership")
	default:
		return nil
	}
}

func (c *checker) checkMutableArgument(param ast.Param, arg ast.Expression) error {
	switch c.exprOrigin(arg) {
	case OriginBorrowed:
		return typeError(arg.Pos(), "cannot pass borrowed collection to mut parameter %q", param.Name)
	case OriginUnknown:
		return typeError(arg.Pos(), "cannot pass collection with unknown ownership to mut parameter %q", param.Name)
	default:
		return nil
	}
}

func validMapKeyType(typ ast.Type) bool {
	if _, isEnum := typ.(*ast.EnumType); isEnum {
		return true
	}
	if ast.IsIntType(typ) || ast.TypeEqual(typ, ast.StringType) || ast.TypeEqual(typ, ast.BoolType) {
		return true
	}
	_, isPtr := typ.(*ast.PointerType)
	return isPtr
}

func (c *checker) validateType(pos token.Position, typ ast.Type) error {
	switch typ := typ.(type) {
	case *ast.FunctionType:
		return typeError(pos, "function values are supported only as parameters and locals")
	case ast.ScalarType:
		return nil
	case *ast.EnumType:
		sig, ok := c.info.Enums[typ.TargetName()]
		if !ok {
			return typeError(pos, "undefined enum %q", typ.String())
		}
		typ.ResolvedName = sig.Name
		return nil
	case *ast.ArrayType:
		if typ.Length <= 0 {
			return typeError(pos, "array length must be positive")
		}
		return c.validateType(pos, typ.Elem)
	case *ast.SliceType:
		return c.validateType(pos, typ.Elem)
	case *ast.ListType:
		return c.validateType(pos, typ.Elem)
	case *ast.StructType:
		if typ.Package == "sqlite" && (typ.Name == "DB" || typ.Name == "Stmt") {
			c.info.UsesSQLite = true
			c.registerSQLiteStructs()
			targetName := "trux_sqlite_" + strings.ToLower(typ.Name)
			typ.ResolvedName = targetName
		}
		if typ.Package == "json" && (typ.Name == "Doc" || typ.Name == "Val" || typ.Name == "MutDoc" || typ.Name == "MutVal") {
			c.info.UsesJSON = true
			c.registerJSONStructs()
			var targetName string
			switch typ.Name {
			case "Doc":
				targetName = "trux_json_doc"
			case "Val":
				targetName = "trux_json_val"
			case "MutDoc":
				targetName = "trux_json_mut_doc"
			case "MutVal":
				targetName = "trux_json_mut_val"
			}
			typ.ResolvedName = targetName
		}
		if typ.Package == "jwt" && typ.Name == "Claims" {
			c.info.UsesJWT = true
			c.registerJWTStructs()
			typ.ResolvedName = "trux_jwt_claims"
		}
		if typ.Package == "strings" && typ.Name == "Builder" {
			c.registerStringsStructs()
			typ.ResolvedName = "trux_string_builder"
		}
		if typ.Package == "rand" && typ.Name == "Rng" {
			c.registerRandStructs()
			typ.ResolvedName = "trux_rand_rng"
		}
		if typ.Package == "net" {
			switch typ.Name {
			case "Conn":
				c.info.UsesNet = true
				c.registerNetStructs()
				typ.ResolvedName = "trux_net_conn"
			case "Listener":
				c.info.UsesNet = true
				c.registerNetStructs()
				typ.ResolvedName = "trux_net_listener"
			case "UdpConn":
				c.info.UsesNet = true
				c.registerNetStructs()
				typ.ResolvedName = "trux_net_udp"
			case "Response":
				c.info.UsesNet = true
				c.registerNetStructs()
				typ.ResolvedName = "trux_net_response"
			}
		}
		sig, ok := c.info.Structs[typ.TargetName()]
		if !ok {
			return typeError(pos, "undefined struct %q", typ.String())
		}
		typ.ResolvedName = sig.Name
		return nil
	case *ast.PointerType:
		return c.validateType(pos, typ.Elem)
	case *ast.MapType:
		if err := c.validateType(pos, typ.Key); err != nil {
			return err
		}
		if !validMapKeyType(typ.Key) {
			return typeError(pos, "invalid map key type %s; map keys must be int, string, bool, or pointer", typ.Key)
		}
		return c.validateType(pos, typ.Value)
	case *ast.GPUBufferType:
		if c.firstGPUUse == nil {
			c.firstGPUUse = &pos
		}
		if !gpuScalarType(typ.Elem) {
			return typeError(pos, "gpu.Buffer element type must be int, int32, uint8, uint32, float, or float32, got %s", typ.Elem)
		}
		return nil
	case *ast.TupleType:
		return typeError(pos, "tuple types can only be used as function return types")
	default:
		return typeError(pos, "unsupported type %s", typ)
	}
}

func (c *checker) validateReturnType(pos token.Position, typ ast.Type) error {
	if typ == nil {
		return nil
	}
	if tuple, ok := typ.(*ast.TupleType); ok {
		if len(tuple.Types) < 2 {
			return typeError(pos, "tuple type must have at least 2 types")
		}
		for _, elem := range tuple.Types {
			if _, isTuple := elem.(*ast.TupleType); isTuple {
				return typeError(pos, "nested tuple types are not supported")
			}
			if err := c.validateType(pos, elem); err != nil {
				return err
			}
		}
		return nil
	}
	return c.validateType(pos, typ)
}

func gpuScalarType(typ ast.Type) bool {
	return ast.IsNumericType(typ)
}

func kernelLocalType(typ ast.Type) bool {
	if _, isEnum := typ.(*ast.EnumType); isEnum {
		return true
	}
	return ast.IsNumericType(typ) || ast.TypeEqual(typ, ast.BoolType)
}

func typeError(pos token.Position, format string, args ...any) error {
	return &Error{
		Pos: pos,
		Msg: fmt.Sprintf(format, args...),
	}
}

func findFunc(program *ast.Program, name string) *ast.FuncDecl {
	for _, fn := range program.Functions {
		if fn.Name == name {
			return fn
		}
	}

	return nil
}
