package stdlib

import (
	"sort"
	"strings"

	"github.com/claudioscheer/trux/internal/ast"
)

type CallKind string

const (
	CallReadLine              CallKind = "readLine"
	CallTryReadInt            CallKind = "tryReadInt"
	CallReadInt               CallKind = "readInt"
	CallReadFloat             CallKind = "readFloat"
	CallReadBool              CallKind = "readBool"
	CallReadFile              CallKind = "readFile"
	CallWriteFile             CallKind = "writeFile"
	CallCreateDir             CallKind = "createDir"
	CallRemove                CallKind = "remove"
	CallReadDir               CallKind = "readDir"
	CallExists                CallKind = "exists"
	CallIsFile                CallKind = "isFile"
	CallIsDir                 CallKind = "isDir"
	CallEnv                   CallKind = "env"
	CallReadCSV               CallKind = "readCsv"
	CallWriteCSV              CallKind = "writeCsv"
	CallImageWidth            CallKind = "imageWidth"
	CallImageHeight           CallKind = "imageHeight"
	CallReadPPMSized          CallKind = "readPpmSized"
	CallReadPPM               CallKind = "readPpm"
	CallWritePPM              CallKind = "writePpm"
	CallTimeNowUnixMillis     CallKind = "nowUnixMillis"
	CallTimeMonotonicNanos    CallKind = "monotonicNanos"
	CallTimeSleepMillis       CallKind = "sleepMillis"
	CallMathExp               CallKind = "exp"
	CallMathSqrt              CallKind = "sqrt"
	CallHTTPListen            CallKind = "listen"
	CallHTTPServe             CallKind = "serve"
	CallHTTPUse               CallKind = "use"
	CallHTTPUseAt             CallKind = "useAt"
	CallHTTPGet               CallKind = "get"
	CallHTTPPost              CallKind = "post"
	CallHTTPPut               CallKind = "put"
	CallHTTPDelete            CallKind = "delete"
	CallHTTPPatch             CallKind = "patch"
	CallHTTPRoute             CallKind = "route"
	CallHTTPNotFound          CallKind = "notFound"
	CallHTTPParam             CallKind = "param"
	CallHTTPSet               CallKind = "set"
	CallHTTPContext           CallKind = "context"
	CallHTTPSetHeader         CallKind = "setHeader"
	CallHTTPText              CallKind = "text"
	CallHTTPJSON              CallKind = "json"
	CallHTTPStatus            CallKind = "status"
	CallHTTPMethod            CallKind = "method"
	CallHTTPPath              CallKind = "path"
	CallHTTPQuery             CallKind = "query"
	CallHTTPHeader            CallKind = "header"
	CallHTTPBody              CallKind = "body"
	CallHTTPRespond           CallKind = "respond"
	CallTensorReshape         CallKind = "tensorReshape"
	CallTensorRank            CallKind = "tensorRank"
	CallTensorDim             CallKind = "tensorDim"
	CallTensorSlice           CallKind = "tensorSlice"
	CallTensorAdd             CallKind = "tensorAdd"
	CallTensorTranspose       CallKind = "tensorTranspose"
	CallTensorMatmul          CallKind = "tensorMatmul"
	CallFFIInt                CallKind = "ffiCallInt"
	CallFFIFloat              CallKind = "ffiCallFloat"
	CallGPUAlloc              CallKind = "gpuAlloc"
	CallGPUCopyToDevice       CallKind = "copyToDevice"
	CallGPUCopyToHost         CallKind = "copyToHost"
	CallGPUFree               CallKind = "gpuFree"
	CallGPUUseStream           CallKind = "gpuUseStream"
	CallGPURecord              CallKind = "gpuRecord"
	CallGPUWait                CallKind = "gpuWait"
	CallGPUElapsedMicros       CallKind = "gpuElapsedMicros"
	CallGPUUploadCount         CallKind = "gpuUploadCount"
	CallGPUDownloadCount       CallKind = "gpuDownloadCount"
	CallGPUSync               CallKind = "gpuSync"
	CallGPULaunch             CallKind = "gpuLaunch"
	CallGPULaunch1D           CallKind = "gpuLaunch1d"
	CallGPULaunch2D           CallKind = "gpuLaunch2d"
	CallGPUAtomicAdd          CallKind = "gpuAtomicAdd"
	CallGPUAtomicMin          CallKind = "gpuAtomicMin"
	CallGPUAtomicMax          CallKind = "gpuAtomicMax"
	CallGPUShared             CallKind = "gpuShared"
	CallGPUBarrier            CallKind = "gpuBarrier"
	CallGPUSum                CallKind = "gpuSum"
	CallGPUMax                CallKind = "gpuMax"
	CallGPUArgmax             CallKind = "gpuArgmax"
	CallGPUView               CallKind = "gpuView"
	CallGPUFrom               CallKind = "gpuFrom"
	CallGPUTryMount           CallKind = "gpuTryMount"
	CallGPUMount              CallKind = "gpuMount"
	CallGPUWorkspaceFloat     CallKind = "gpuWorkspaceFloat"
	CallGPUWorkspaceInt       CallKind = "gpuWorkspaceInt"
	CallGPUFloats             CallKind = "gpuFloats"
	CallGPUInts               CallKind = "gpuInts"
	CallGPUDim                CallKind = "gpuDim"
	CallGPUScalar             CallKind = "gpuScalar"
	CallGPUHostFloats         CallKind = "gpuHostFloats"
	CallGPUHostInts           CallKind = "gpuHostInts"
	CallGPUBorrowFloat        CallKind = "gpuBorrowFloat"
	CallGPUBorrowInt          CallKind = "gpuBorrowInt"
	CallGPUReady              CallKind = "gpuReady"
	CallGPUFinish             CallKind = "gpuFinish"
	CallGPUTo                 CallKind = "gpuTo"
	CallGPUCoord              CallKind = "gpuCoord"
	CallErrorsNew             CallKind = "errorsNew"
	CallErrorsMessage         CallKind = "errorsMessage"
	CallSQLiteOpen            CallKind = "sqliteOpen"
	CallSQLiteOpenThreadLocal CallKind = "sqliteOpenThreadLocal"
	CallSQLiteClose           CallKind = "sqliteClose"
	CallSQLiteExec            CallKind = "sqliteExec"
	CallSQLiteQuery           CallKind = "sqliteQuery"
	CallSQLiteLastInsertRowID CallKind = "sqliteLastInsertRowId"
	CallSQLiteChanges         CallKind = "sqliteChanges"
	CallSQLiteTotalChanges    CallKind = "sqliteTotalChanges"
	CallSQLiteBegin           CallKind = "sqliteBegin"
	CallSQLiteCommit          CallKind = "sqliteCommit"
	CallSQLiteRollback        CallKind = "sqliteRollback"
	CallSQLitePrepare         CallKind = "sqlitePrepare"
	CallSQLiteStep            CallKind = "sqliteStep"
	CallSQLiteReset           CallKind = "sqliteReset"
	CallSQLiteClearBindings   CallKind = "sqliteClearBindings"
	CallSQLiteFinalize        CallKind = "sqliteFinalize"
	CallSQLiteBindInt         CallKind = "sqliteBindInt"
	CallSQLiteBindFloat       CallKind = "sqliteBindFloat"
	CallSQLiteBindText        CallKind = "sqliteBindText"
	CallSQLiteBindNull        CallKind = "sqliteBindNull"
	CallSQLiteBindIndex       CallKind = "sqliteBindIndex"
	CallSQLiteColumnCount     CallKind = "sqliteColumnCount"
	CallSQLiteColumnName      CallKind = "sqliteColumnName"
	CallSQLiteColumnIndex     CallKind = "sqliteColumnIndex"
	CallSQLiteColumnType      CallKind = "sqliteColumnType"
	CallSQLiteColumnInt       CallKind = "sqliteColumnInt"
	CallSQLiteColumnFloat     CallKind = "sqliteColumnFloat"
	CallSQLiteColumnText      CallKind = "sqliteColumnText"
	CallSQLiteColumnIsNull    CallKind = "sqliteColumnIsNull"
	CallJSONParse             CallKind = "jsonParse"
	CallJSONRoot              CallKind = "jsonRoot"
	CallJSONGet               CallKind = "jsonGet"
	CallJSONAt                CallKind = "jsonAt"
	CallJSONLen               CallKind = "jsonLen"
	CallJSONIsObject          CallKind = "jsonIsObject"
	CallJSONIsArray           CallKind = "jsonIsArray"
	CallJSONIsString          CallKind = "jsonIsString"
	CallJSONIsInt             CallKind = "jsonIsInt"
	CallJSONIsFloat           CallKind = "jsonIsFloat"
	CallJSONIsBool            CallKind = "jsonIsBool"
	CallJSONIsNull            CallKind = "jsonIsNull"
	CallJSONGetString         CallKind = "jsonGetString"
	CallJSONGetInt            CallKind = "jsonGetInt"
	CallJSONGetFloat          CallKind = "jsonGetFloat"
	CallJSONGetBool           CallKind = "jsonGetBool"
	CallJSONFieldString       CallKind = "jsonFieldString"
	CallJSONFieldInt          CallKind = "jsonFieldInt"
	CallJSONFieldFloat        CallKind = "jsonFieldFloat"
	CallJSONFieldBool         CallKind = "jsonFieldBool"
	CallJSONDecodeMap         CallKind = "jsonDecodeMap"
	CallJSONEncodeMap         CallKind = "jsonEncodeMap"
	CallJSONStringify         CallKind = "jsonStringify"
	CallJSONValid             CallKind = "jsonValid"
	CallJSONNewDoc            CallKind = "jsonNewDoc"
	CallJSONNewObject         CallKind = "jsonNewObject"
	CallJSONNewArray          CallKind = "jsonNewArray"
	CallJSONSetRoot           CallKind = "jsonSetRoot"
	CallJSONAddString         CallKind = "jsonAddString"
	CallJSONAddInt            CallKind = "jsonAddInt"
	CallJSONAddFloat          CallKind = "jsonAddFloat"
	CallJSONAddBool           CallKind = "jsonAddBool"
	CallJSONAddNull           CallKind = "jsonAddNull"
	CallJSONAddVal            CallKind = "jsonAddVal"
	CallJSONAppendVal         CallKind = "jsonAppendVal"
	CallJSONWrite             CallKind = "jsonWrite"
	CallJWTSign               CallKind = "jwtSign"
	CallJWTVerify             CallKind = "jwtVerify"
	CallJWTGetString          CallKind = "jwtGetString"
	CallJWTGetInt             CallKind = "jwtGetInt"
	CallJWTGetBool            CallKind = "jwtGetBool"
	CallJWTGetFloat           CallKind = "jwtGetFloat"
	CallStringsBuilder        CallKind = "stringsBuilder"
	CallStringsAppend         CallKind = "stringsAppend"
	CallStringsBuild          CallKind = "stringsBuild"
	CallStringsLen            CallKind = "stringsLen"
	CallStringsReset          CallKind = "stringsReset"
	CallStringsSplit          CallKind = "stringsSplit"
	CallStringsJoin           CallKind = "stringsJoin"
	CallStringsTrim           CallKind = "stringsTrim"
	CallStringsTrimLeft       CallKind = "stringsTrimLeft"
	CallStringsTrimRight      CallKind = "stringsTrimRight"
	CallStringsTrimChars      CallKind = "stringsTrimChars"
	CallStringsTrimPrefix     CallKind = "stringsTrimPrefix"
	CallStringsTrimSuffix     CallKind = "stringsTrimSuffix"
	CallStringsReplace        CallKind = "stringsReplace"
	CallStringsReplaceAll     CallKind = "stringsReplaceAll"
	CallStringsHasPrefix      CallKind = "stringsHasPrefix"
	CallStringsHasSuffix      CallKind = "stringsHasSuffix"
	CallStringsIndex          CallKind = "stringsIndex"
	CallStringsCount          CallKind = "stringsCount"
	CallStringsToLower        CallKind = "stringsToLower"
	CallStringsToUpper        CallKind = "stringsToUpper"
	CallStringsRepeat         CallKind = "stringsRepeat"
	CallStrconvParseInt       CallKind = "strconvParseInt"
	CallStrconvParseIntBase   CallKind = "strconvParseIntBase"
	CallStrconvParseFloat     CallKind = "strconvParseFloat"
	CallStrconvParseBool      CallKind = "strconvParseBool"
	CallStrconvFormatInt      CallKind = "strconvFormatInt"
	CallStrconvFormatIntBase  CallKind = "strconvFormatIntBase"
	CallStrconvFormatFloat    CallKind = "strconvFormatFloat"
	CallStrconvFormatBool     CallKind = "strconvFormatBool"
	CallFmtSprintf            CallKind = "fmtSprintf"
	CallFmtPrintf             CallKind = "fmtPrintf"
	CallFmtPrintln            CallKind = "fmtPrintln"
	CallOSArgs                CallKind = "osArgs"
	CallOSExit                CallKind = "osExit"
	CallOSEnv                 CallKind = "osEnv"
	CallOSGetenv              CallKind = "osGetenv"
	CallOSLookupEnv           CallKind = "osLookupEnv"
	CallBytesFromString       CallKind = "bytesFromString"
	CallBytesToString         CallKind = "bytesToString"
	CallBytesAppendString     CallKind = "bytesAppendString"
	CallBytesAppendBytes      CallKind = "bytesAppendBytes"
	CallBytesEqual            CallKind = "bytesEqual"
	CallBytesAppendUint32LE   CallKind = "bytesAppendUint32LE"
	CallBytesAppendUint32BE   CallKind = "bytesAppendUint32BE"
	CallBytesAppendInt32LE    CallKind = "bytesAppendInt32LE"
	CallBytesAppendInt32BE    CallKind = "bytesAppendInt32BE"
	CallBytesAppendInt64LE    CallKind = "bytesAppendInt64LE"
	CallBytesAppendInt64BE    CallKind = "bytesAppendInt64BE"
	CallBytesAppendFloat32LE  CallKind = "bytesAppendFloat32LE"
	CallBytesAppendFloat32BE  CallKind = "bytesAppendFloat32BE"
	CallBytesAppendFloat64LE  CallKind = "bytesAppendFloat64LE"
	CallBytesAppendFloat64BE  CallKind = "bytesAppendFloat64BE"
	CallBytesReadUint32LE     CallKind = "bytesReadUint32LE"
	CallBytesReadUint32BE     CallKind = "bytesReadUint32BE"
	CallBytesReadInt32LE      CallKind = "bytesReadInt32LE"
	CallBytesReadInt32BE      CallKind = "bytesReadInt32BE"
	CallBytesReadInt64LE      CallKind = "bytesReadInt64LE"
	CallBytesReadInt64BE      CallKind = "bytesReadInt64BE"
	CallBytesReadFloat32LE    CallKind = "bytesReadFloat32LE"
	CallBytesReadFloat32BE    CallKind = "bytesReadFloat32BE"
	CallBytesReadFloat64LE    CallKind = "bytesReadFloat64LE"
	CallBytesReadFloat64BE    CallKind = "bytesReadFloat64BE"
	CallBytesHexEncode        CallKind = "bytesHexEncode"
	CallBytesHexDecode        CallKind = "bytesHexDecode"
	CallBytesBase64Encode     CallKind = "bytesBase64Encode"
	CallBytesBase64Decode     CallKind = "bytesBase64Decode"
	CallBytesBase64URLEncode  CallKind = "bytesBase64URLEncode"
	CallBytesBase64URLDecode  CallKind = "bytesBase64URLDecode"
	CallSortInts              CallKind = "sortInts"
	CallSortFloats            CallKind = "sortFloats"
	CallSortStrings           CallKind = "sortStrings"
	CallSortReverseInts       CallKind = "sortReverseInts"
	CallSortReverseFloats     CallKind = "sortReverseFloats"
	CallSortReverseStrings    CallKind = "sortReverseStrings"
	CallSortIsSortedInts      CallKind = "sortIsSortedInts"
	CallSortIsSortedFloats    CallKind = "sortIsSortedFloats"
	CallSortIsSortedStrings   CallKind = "sortIsSortedStrings"
	CallSortSearchInts        CallKind = "sortSearchInts"
	CallSortSearchFloats      CallKind = "sortSearchFloats"
	CallSortSearchStrings     CallKind = "sortSearchStrings"
	CallSortBinarySearchInts  CallKind = "sortBinarySearchInts"
	CallSortBinarySearchFloats  CallKind = "sortBinarySearchFloats"
	CallSortBinarySearchStrings CallKind = "sortBinarySearchStrings"
	CallRandNew               CallKind = "randNew"
	CallRandNextInt           CallKind = "randNextInt"
	CallRandIntn              CallKind = "randIntn"
	CallRandIntRange          CallKind = "randIntRange"
	CallRandNextFloat         CallKind = "randNextFloat"
	CallRandShuffleInts       CallKind = "randShuffleInts"
	CallRandShuffleFloats     CallKind = "randShuffleFloats"
	CallRandShuffleStrings    CallKind = "randShuffleStrings"
	CallTestingAssertEq       CallKind = "testingAssertEq"
	CallTestingAssertNe       CallKind = "testingAssertNe"
	CallTestingAssertApprox   CallKind = "testingAssertApprox"
	CallTestingAssertTrue     CallKind = "testingAssertTrue"
	CallTestingAssertFalse    CallKind = "testingAssertFalse"
	CallTestingAssertNil      CallKind = "testingAssertNil"
	CallTestingAssertErr      CallKind = "testingAssertErr"
	CallTestingAssertContains CallKind = "testingAssertContains"
	CallNetListenTCP          CallKind = "netListenTcp"
	CallNetListenerPort       CallKind = "netListenerPort"
	CallNetAccept             CallKind = "netAccept"
	CallNetCloseListener      CallKind = "netCloseListener"
	CallNetDialTCP            CallKind = "netDialTcp"
	CallNetSetTimeoutMillis   CallKind = "netSetTimeoutMillis"
	CallNetWrite              CallKind = "netWrite"
	CallNetWriteString        CallKind = "netWriteString"
	CallNetRead               CallKind = "netRead"
	CallNetReadString         CallKind = "netReadString"
	CallNetClose              CallKind = "netClose"
	CallNetBindUDP            CallKind = "netBindUdp"
	CallNetUDPPort            CallKind = "netUdpPort"
	CallNetUDPSetTimeout      CallKind = "netUdpSetTimeoutMillis"
	CallNetUDPSendTo          CallKind = "netUdpSendTo"
	CallNetUDPRecv            CallKind = "netUdpRecv"
	CallNetCloseUDP           CallKind = "netCloseUdp"
	CallNetHTTPGet            CallKind = "netHttpGet"
	CallNetHTTPPost           CallKind = "netHttpPost"
	CallNetHTTPRequest        CallKind = "netHttpRequest"
	CallNetResponseStatus     CallKind = "netResponseStatus"
	CallNetResponseBody       CallKind = "netResponseBody"
	CallNetResponseHeader     CallKind = "netResponseHeader"
	CallNetResponseHeaders    CallKind = "netResponseHeaders"
)

type ResultOrigin string

const (
	ResultOwned      ResultOrigin = "owned"
	ResultFrameOwned ResultOrigin = "frame-owned"
	ResultUnknown    ResultOrigin = "unknown"
)

type Param struct {
	Name string
	Type ast.Type
}

type Member struct {
	Package       string
	Name          string
	Kind          CallKind
	Params        []Param
	ReturnType    ast.Type
	ResultOrigin  ResultOrigin
	StatementOnly bool
	Detail        string
	SignatureText string
}

func (m Member) SourceName() string {
	return m.Package + "." + m.Name
}

func (m Member) Signature() string {
	if m.SignatureText != "" {
		return m.SignatureText
	}
	params := make([]string, 0, len(m.Params))
	for _, param := range m.Params {
		params = append(params, param.Name+" "+param.Type.String())
	}
	signature := m.SourceName() + "(" + strings.Join(params, ", ") + ")"
	if m.StatementOnly {
		return signature
	}
	return signature + " " + m.ReturnType.String()
}

type Package struct {
	Name    string
	Members []Member
}

var (
	SQLiteDBType      = &ast.PointerType{Elem: &ast.StructType{Name: "DB", Package: "sqlite", ResolvedName: "trux_sqlite_db"}}
	SQLiteStmtType    = &ast.PointerType{Elem: &ast.StructType{Name: "Stmt", Package: "sqlite", ResolvedName: "trux_sqlite_stmt"}}
	SQLiteRowMapType  = &ast.MapType{Key: ast.StringType, Value: ast.StringType}
	SQLiteRowListType = &ast.ListType{Elem: SQLiteRowMapType}

	JSONDocType    = &ast.PointerType{Elem: &ast.StructType{Name: "Doc", Package: "json", ResolvedName: "trux_json_doc"}}
	JSONValType    = &ast.PointerType{Elem: &ast.StructType{Name: "Val", Package: "json", ResolvedName: "trux_json_val"}}
	JSONMutDocType = &ast.PointerType{Elem: &ast.StructType{Name: "MutDoc", Package: "json", ResolvedName: "trux_json_mut_doc"}}
	JSONMutValType = &ast.PointerType{Elem: &ast.StructType{Name: "MutVal", Package: "json", ResolvedName: "trux_json_mut_val"}}
	JSONMapType    = &ast.MapType{Key: ast.StringType, Value: ast.StringType}

	JWTClaimsType = &ast.PointerType{Elem: &ast.StructType{Name: "Claims", Package: "jwt", ResolvedName: "trux_jwt_claims"}}

	StringsBuilderType = &ast.PointerType{Elem: &ast.StructType{Name: "Builder", Package: "strings", ResolvedName: "trux_string_builder"}}

	RandRngType = &ast.PointerType{Elem: &ast.StructType{Name: "Rng", Package: "rand", ResolvedName: "trux_rand_rng"}}

	NetConnType       = &ast.PointerType{Elem: &ast.StructType{Name: "Conn", Package: "net", ResolvedName: "trux_net_conn"}}
	NetListenerType   = &ast.PointerType{Elem: &ast.StructType{Name: "Listener", Package: "net", ResolvedName: "trux_net_listener"}}
	NetUdpConnType    = &ast.PointerType{Elem: &ast.StructType{Name: "UdpConn", Package: "net", ResolvedName: "trux_net_udp"}}
	NetResponseType   = &ast.PointerType{Elem: &ast.StructType{Name: "Response", Package: "net", ResolvedName: "trux_net_response"}}
	NetHeadersMapType = &ast.MapType{Key: ast.StringType, Value: ast.StringType}

	ByteListType = &ast.ListType{Elem: ast.Uint8Type}
)

var packages = []Package{
	{
		Name: "io",
		Members: []Member{
			{
				Package:      "io",
				Name:         "readLine",
				Kind:         CallReadLine,
				ReturnType:   ast.StringType,
				ResultOrigin: ResultFrameOwned,
				Detail:       "read one line from stdin",
			},
			{
				Package:      "io",
				Name:         "tryReadInt",
				Kind:         CallTryReadInt,
				ReturnType:   &ast.TupleType{Types: []ast.Type{ast.IntType, ast.ErrorType}},
				ResultOrigin: ResultFrameOwned,
				Detail:       "read an integer, returning an error for invalid input",
			},
			{Package: "io", Name: "readInt",
				Kind:         CallReadInt,
				ReturnType:   ast.IntType,
				ResultOrigin: ResultOwned,
				Detail:       "read an integer from stdin",
			},
			{
				Package:      "io",
				Name:         "readFloat",
				Kind:         CallReadFloat,
				ReturnType:   ast.FloatType,
				ResultOrigin: ResultOwned,
				Detail:       "read a float from stdin",
			},
			{
				Package:      "io",
				Name:         "readBool",
				Kind:         CallReadBool,
				ReturnType:   ast.BoolType,
				ResultOrigin: ResultOwned,
				Detail:       "read a boolean from stdin",
			},
			{
				Package: "io",
				Name:    "readFile",
				Kind:    CallReadFile,
				Params: []Param{
					{Name: "path", Type: ast.StringType},
				},
				ReturnType:   &ast.TupleType{Types: []ast.Type{ast.StringType, ast.ErrorType}},
				ResultOrigin: ResultFrameOwned,
				Detail:       "read a file into a string",
			},
			{
				Package: "io",
				Name:    "writeFile",
				Kind:    CallWriteFile,
				Params: []Param{
					{Name: "path", Type: ast.StringType},
					{Name: "contents", Type: ast.StringType},
				},
				ReturnType:    ast.ErrorType,
				ResultOrigin:  ResultFrameOwned,
				StatementOnly: false,
				Detail:        "write a string to a file",
			},
			{
				Package: "io",
				Name:    "createDir",
				Kind:    CallCreateDir,
				Params: []Param{
					{Name: "path", Type: ast.StringType},
				},
				ReturnType:   ast.ErrorType,
				ResultOrigin: ResultFrameOwned,
				Detail:       "create a directory",
			},
			{
				Package: "io",
				Name:    "remove",
				Kind:    CallRemove,
				Params: []Param{
					{Name: "path", Type: ast.StringType},
				},
				ReturnType:   ast.ErrorType,
				ResultOrigin: ResultFrameOwned,
				Detail:       "remove a file or empty directory",
			},
			{
				Package: "io",
				Name:    "readDir",
				Kind:    CallReadDir,
				Params: []Param{
					{Name: "path", Type: ast.StringType},
				},
				ReturnType:   &ast.TupleType{Types: []ast.Type{&ast.ListType{Elem: ast.StringType}, ast.ErrorType}},
				ResultOrigin: ResultFrameOwned,
				Detail:       "read directory entries sorted lexicographically",
			},
			{
				Package: "io",
				Name:    "exists",
				Kind:    CallExists,
				Params: []Param{
					{Name: "path", Type: ast.StringType},
				},
				ReturnType:   ast.BoolType,
				ResultOrigin: ResultOwned,
				Detail:       "check if a file or directory exists",
			},
			{
				Package: "io",
				Name:    "isFile",
				Kind:    CallIsFile,
				Params: []Param{
					{Name: "path", Type: ast.StringType},
				},
				ReturnType:   ast.BoolType,
				ResultOrigin: ResultOwned,
				Detail:       "check if path is a regular file",
			},
			{
				Package: "io",
				Name:    "isDir",
				Kind:    CallIsDir,
				Params: []Param{
					{Name: "path", Type: ast.StringType},
				},
				ReturnType:   ast.BoolType,
				ResultOrigin: ResultOwned,
				Detail:       "check if path is a directory",
			},
			{
				Package:      "io",
				Name:         "env",
				Kind:         CallEnv,
				ReturnType:   &ast.MapType{Key: ast.StringType, Value: ast.StringType},
				ResultOrigin: ResultFrameOwned,
				Detail:       "copy of the process environment with .env overlaid",
			},
		},
	},
	{
		Name: "csv",
		Members: []Member{
			{
				Package: "csv",
				Name:    "read",
				Kind:    CallReadCSV,
				Params: []Param{
					{Name: "path", Type: ast.StringType},
					{Name: "columns", Type: ast.IntType},
				},
				ReturnType:   &ast.TupleType{Types: []ast.Type{&ast.ListType{Elem: ast.StringType}, ast.ErrorType}},
				ResultOrigin: ResultFrameOwned,
				Detail:       "read a CSV file into row-major cells",
			},
			{
				Package: "csv",
				Name:    "write",
				Kind:    CallWriteCSV,
				Params: []Param{
					{Name: "path", Type: ast.StringType},
					{Name: "cells", Type: &ast.ListType{Elem: ast.StringType}},
					{Name: "columns", Type: ast.IntType},
				},
				ReturnType:    ast.ErrorType,
				ResultOrigin:  ResultFrameOwned,
				StatementOnly: false,
				Detail:        "write row-major cells to a CSV file",
			},
		},
	},
	{
		Name: "errors",
		Members: []Member{
			{
				Package: "errors",
				Name:    "new",
				Kind:    CallErrorsNew,
				Params: []Param{
					{Name: "msg", Type: ast.StringType},
				},
				ReturnType:   ast.ErrorType,
				ResultOrigin: ResultFrameOwned,
				Detail:       "create a new error with a message",
			},
			{
				Package: "errors",
				Name:    "message",
				Kind:    CallErrorsMessage,
				Params: []Param{
					{Name: "err", Type: ast.ErrorType},
				},
				ReturnType:   ast.StringType,
				ResultOrigin: ResultFrameOwned,
				Detail:       "get the message string of an error",
			},
		},
	},
	{
		Name: "time",
		Members: []Member{
			{Package: "time", Name: "nowUnixMillis", Kind: CallTimeNowUnixMillis, ReturnType: ast.IntType, ResultOrigin: ResultOwned, Detail: "current Unix wall-clock time in milliseconds"},
			{Package: "time", Name: "monotonicNanos", Kind: CallTimeMonotonicNanos, ReturnType: ast.IntType, ResultOrigin: ResultOwned, Detail: "monotonic timestamp in nanoseconds for elapsed-time measurement"},
			{Package: "time", Name: "sleepMillis", Kind: CallTimeSleepMillis, Params: []Param{{Name: "ms", Type: ast.IntType}}, ReturnType: ast.StringType, ResultOrigin: ResultUnknown, StatementOnly: true, Detail: "sleep for a number of milliseconds"},
		},
	},
	{
		Name: "math",
		Members: []Member{
			{
				Package:       "math",
				Name:          "exp",
				Kind:          CallMathExp,
				Params:        []Param{{Name: "x", Type: ast.FloatType}},
				ReturnType:    ast.FloatType,
				ResultOrigin:  ResultOwned,
				SignatureText: "math.exp(x float) float",
				Detail:        "e raised to the power x",
			},
			{
				Package:       "math",
				Name:          "sqrt",
				Kind:          CallMathSqrt,
				Params:        []Param{{Name: "x", Type: ast.FloatType}},
				ReturnType:    ast.FloatType,
				ResultOrigin:  ResultOwned,
				SignatureText: "math.sqrt(x float) float",
				Detail:        "square root of x",
			},
		},
	},
	{
		Name: "http",
		Members: []Member{
			{Package: "http", Name: "listen", Kind: CallHTTPListen, StatementOnly: true, Detail: "listen for HTTP requests on 0.0.0.0 with auto-detected cores", SignatureText: "http.listen(port int)"},
			{Package: "http", Name: "serve", Kind: CallHTTPServe, StatementOnly: true, Detail: "serve HTTP requests with explicit host, port, and worker threads", SignatureText: "http.serve(host string, port int, workers int)"},
			{Package: "http", Name: "use", Kind: CallHTTPUse, StatementOnly: true, Detail: "register global middleware", SignatureText: "http.use(middleware)"},
			{Package: "http", Name: "useAt", Kind: CallHTTPUseAt, StatementOnly: true, Detail: "register prefix-scoped middleware", SignatureText: "http.useAt(prefix string, middleware)"},
			{Package: "http", Name: "get", Kind: CallHTTPGet, StatementOnly: true, Detail: "register GET route handler", SignatureText: "http.get(path string, handler)"},
			{Package: "http", Name: "post", Kind: CallHTTPPost, StatementOnly: true, Detail: "register POST route handler", SignatureText: "http.post(path string, handler)"},
			{Package: "http", Name: "put", Kind: CallHTTPPut, StatementOnly: true, Detail: "register PUT route handler", SignatureText: "http.put(path string, handler)"},
			{Package: "http", Name: "delete", Kind: CallHTTPDelete, StatementOnly: true, Detail: "register DELETE route handler", SignatureText: "http.delete(path string, handler)"},
			{Package: "http", Name: "patch", Kind: CallHTTPPatch, StatementOnly: true, Detail: "register PATCH route handler", SignatureText: "http.patch(path string, handler)"},
			{Package: "http", Name: "route", Kind: CallHTTPRoute, StatementOnly: true, Detail: "register custom method route handler", SignatureText: "http.route(method string, path string, handler)"},
			{Package: "http", Name: "notFound", Kind: CallHTTPNotFound, StatementOnly: true, Detail: "register custom 404 handler", SignatureText: "http.notFound(handler)"},
			{Package: "http", Name: "param", Kind: CallHTTPParam, Params: []Param{{Name: "request", Type: ast.IntType}, {Name: "name", Type: ast.StringType}}, ReturnType: ast.StringType, ResultOrigin: ResultFrameOwned, Detail: "HTTP route path parameter"},
			{Package: "http", Name: "set", Kind: CallHTTPSet, Params: []Param{{Name: "request", Type: ast.IntType}, {Name: "key", Type: ast.StringType}, {Name: "value", Type: ast.StringType}}, StatementOnly: true, Detail: "set request-scoped context value"},
			{Package: "http", Name: "context", Kind: CallHTTPContext, Params: []Param{{Name: "request", Type: ast.IntType}, {Name: "key", Type: ast.StringType}}, ReturnType: ast.StringType, ResultOrigin: ResultFrameOwned, Detail: "get request-scoped context value"},
			{Package: "http", Name: "setHeader", Kind: CallHTTPSetHeader, Params: []Param{{Name: "request", Type: ast.IntType}, {Name: "name", Type: ast.StringType}, {Name: "value", Type: ast.StringType}}, StatementOnly: true, Detail: "set custom HTTP response header"},
			{Package: "http", Name: "text", Kind: CallHTTPText, Params: []Param{{Name: "request", Type: ast.IntType}, {Name: "status", Type: ast.IntType}, {Name: "body", Type: ast.StringType}}, StatementOnly: true, Detail: "respond with text/plain body"},
			{Package: "http", Name: "json", Kind: CallHTTPJSON, Params: []Param{{Name: "request", Type: ast.IntType}, {Name: "status", Type: ast.IntType}, {Name: "body", Type: ast.StringType}}, StatementOnly: true, Detail: "respond with application/json body"},
			{Package: "http", Name: "status", Kind: CallHTTPStatus, Params: []Param{{Name: "request", Type: ast.IntType}, {Name: "status", Type: ast.IntType}}, StatementOnly: true, Detail: "respond with HTTP status code only"},
			{Package: "http", Name: "method", Kind: CallHTTPMethod, Params: []Param{{Name: "request", Type: ast.IntType}}, ReturnType: ast.StringType, ResultOrigin: ResultFrameOwned, Detail: "HTTP request method"},
			{Package: "http", Name: "path", Kind: CallHTTPPath, Params: []Param{{Name: "request", Type: ast.IntType}}, ReturnType: ast.StringType, ResultOrigin: ResultFrameOwned, Detail: "HTTP request path without query string"},
			{Package: "http", Name: "query", Kind: CallHTTPQuery, Params: []Param{{Name: "request", Type: ast.IntType}}, ReturnType: ast.StringType, ResultOrigin: ResultFrameOwned, Detail: "HTTP request raw query string without question mark"},
			{Package: "http", Name: "header", Kind: CallHTTPHeader, Params: []Param{{Name: "request", Type: ast.IntType}, {Name: "name", Type: ast.StringType}}, ReturnType: ast.StringType, ResultOrigin: ResultFrameOwned, Detail: "HTTP request header value by case-insensitive name"},
			{Package: "http", Name: "body", Kind: CallHTTPBody, Params: []Param{{Name: "request", Type: ast.IntType}}, ReturnType: ast.StringType, ResultOrigin: ResultFrameOwned, Detail: "HTTP request body"},
			{Package: "http", Name: "respond", Kind: CallHTTPRespond, Params: []Param{{Name: "request", Type: ast.IntType}, {Name: "status", Type: ast.IntType}, {Name: "contentType", Type: ast.StringType}, {Name: "body", Type: ast.StringType}}, ReturnType: ast.StringType, ResultOrigin: ResultUnknown, StatementOnly: true, Detail: "write an HTTP response"},
		},
	},
	{
		Name: "image",
		Members: []Member{
			{
				Package: "image",
				Name:    "width",
				Kind:    CallImageWidth,
				Params: []Param{
					{Name: "path", Type: ast.StringType},
				},
				ReturnType:   ast.IntType,
				ResultOrigin: ResultOwned,
				Detail:       "read the width from a P3 PPM image",
			},
			{
				Package: "image",
				Name:    "height",
				Kind:    CallImageHeight,
				Params: []Param{
					{Name: "path", Type: ast.StringType},
				},
				ReturnType:   ast.IntType,
				ResultOrigin: ResultOwned,
				Detail:       "read the height from a P3 PPM image",
			},
			{
				Package: "image",
				Name:    "readPpm",
				Kind:    CallReadPPM,
				Params: []Param{
					{Name: "path", Type: ast.StringType},
				},
				ReturnType:   &ast.TupleType{Types: []ast.Type{&ast.SliceType{Elem: ast.IntType}, ast.ErrorType}},
				ResultOrigin: ResultFrameOwned,
				Detail:       "read P3 PPM RGB pixels into a flat slice",
			},
			{
				Package:      "image",
				Name:         "readPpmSized",
				Kind:         CallReadPPMSized,
				Params:       []Param{{Name: "path", Type: ast.StringType}, {Name: "width", Type: ast.IntType}, {Name: "height", Type: ast.IntType}},
				ReturnType:   &ast.TupleType{Types: []ast.Type{&ast.SliceType{Elem: ast.IntType}, ast.ErrorType}},
				ResultOrigin: ResultFrameOwned,
				Detail:       "read RGB pixels from a P3 PPM file with the specified dimensions",
			},
			{
				Package: "image",
				Name:    "writePpm",
				Kind:    CallWritePPM,
				Params: []Param{
					{Name: "path", Type: ast.StringType},
					{Name: "pixels", Type: &ast.SliceType{Elem: ast.IntType}},
					{Name: "width", Type: ast.IntType},
					{Name: "height", Type: ast.IntType},
				},
				ReturnType:    ast.ErrorType,
				ResultOrigin:  ResultFrameOwned,
				StatementOnly: false,
				Detail:        "write flat RGB pixels as a P3 PPM image",
			},
		},
	},
	{
		Name: "ffi",
		Members: []Member{
			{Package: "ffi", Name: "callInt", Kind: CallFFIInt, Detail: "call a native C adapter with a signed 64-bit result", SignatureText: "ffi.callInt(header string, symbol string, args...) (int, error)"},
			{Package: "ffi", Name: "callFloat", Kind: CallFFIFloat, Detail: "call a native C adapter with a finite double result", SignatureText: "ffi.callFloat(header string, symbol string, args...) (float, error)"},
		},
	},
	{
		Name: "tensor",
		Members: []Member{
			{Package: "tensor", Name: "reshape", Kind: CallTensorReshape, Detail: "borrow a contiguous shape of rank one through four", SignatureText: "tensor.reshape(data gpu.Buffer[T], dims ...int) gpu.Buffer[T]"},
			{Package: "tensor", Name: "rank", Kind: CallTensorRank, Detail: "number of axes", SignatureText: "tensor.rank(data gpu.Buffer[T]) int"},
			{Package: "tensor", Name: "dim", Kind: CallTensorDim, Detail: "extent of a zero-based axis", SignatureText: "tensor.dim(data gpu.Buffer[T], axis int) int"},
			{Package: "tensor", Name: "slice", Kind: CallTensorSlice, Detail: "borrow a half-open range of the leading axis", SignatureText: "tensor.slice(data gpu.Buffer[T], start int, end int) gpu.Buffer[T]"},
			{Package: "tensor", Name: "add", Kind: CallTensorAdd, Detail: "add equal shapes element by element", SignatureText: "tensor.add(a gpu.Buffer[T], b gpu.Buffer[T]) gpu.Buffer[T]"},
			{Package: "tensor", Name: "transpose", Kind: CallTensorTranspose, Detail: "transpose a row-major matrix", SignatureText: "tensor.transpose(data gpu.Buffer[T]) gpu.Buffer[T]"},
			{Package: "tensor", Name: "matmul", Kind: CallTensorMatmul, Detail: "multiply two row-major matrices", SignatureText: "tensor.matmul(a gpu.Buffer[T], b gpu.Buffer[T]) gpu.Buffer[T]"},
		},
	},
	{
		Name: "gpu",
		Members: []Member{
			{Package: "gpu", Name: "alloc", Kind: CallGPUAlloc, Detail: "allocate a device buffer", SignatureText: "gpu.alloc(n int) gpu.Buffer[T]"},
			{Package: "gpu", Name: "copyToDevice", Kind: CallGPUCopyToDevice, Detail: "copy a host slice to a device buffer", StatementOnly: true, SignatureText: "gpu.copyToDevice(host []T, device gpu.Buffer[T])"},
			{Package: "gpu", Name: "copyToHost", Kind: CallGPUCopyToHost, Detail: "copy a device buffer to a host slice", StatementOnly: true, SignatureText: "gpu.copyToHost(device gpu.Buffer[T], host []T)"},
			{Package: "gpu", Name: "free", Kind: CallGPUFree, Detail: "free a device buffer", StatementOnly: true, SignatureText: "gpu.free(device gpu.Buffer[T])"},
			{Package: "gpu", Name: "useStream", Kind: CallGPUUseStream, Detail: "select a named CUDA stream or the default stream with an empty name", StatementOnly: true, SignatureText: "gpu.useStream(name string)"},
			{Package: "gpu", Name: "record", Kind: CallGPURecord, Detail: "record an event on the selected stream", StatementOnly: true, SignatureText: "gpu.record(name string)"},
			{Package: "gpu", Name: "wait", Kind: CallGPUWait, Detail: "queue a wait for an event on the selected stream", StatementOnly: true, SignatureText: "gpu.wait(name string)"},
			{Package: "gpu", Name: "elapsedMicros", Kind: CallGPUElapsedMicros, Detail: "wait for two events and return elapsed GPU time in microseconds", SignatureText: "gpu.elapsedMicros(start string, end string) int"},
			{Package: "gpu", Name: "uploadCount", Kind: CallGPUUploadCount, Detail: "number of nonempty explicit GPU uploads on this thread", ReturnType: ast.IntType},
			{Package: "gpu", Name: "downloadCount", Kind: CallGPUDownloadCount, Detail: "number of nonempty explicit GPU downloads on this thread", ReturnType: ast.IntType},
			{Package: "gpu", Name: "sync", Kind: CallGPUSync, Detail: "synchronize the CUDA device", StatementOnly: true},
			{Package: "gpu", Name: "atomicAdd", Kind: CallGPUAtomicAdd, StatementOnly: true, Detail: "atomic add on an integer GPU buffer from a kernel", SignatureText: "gpu.atomicAdd(data gpu.Buffer[T], index int, value T)"},
			{Package: "gpu", Name: "atomicMin", Kind: CallGPUAtomicMin, StatementOnly: true, Detail: "atomic min on an integer GPU buffer from a kernel", SignatureText: "gpu.atomicMin(data gpu.Buffer[T], index int, value T)"},
			{Package: "gpu", Name: "atomicMax", Kind: CallGPUAtomicMax, StatementOnly: true, Detail: "atomic max on an integer GPU buffer from a kernel", SignatureText: "gpu.atomicMax(data gpu.Buffer[T], index int, value T)"},
			{Package: "gpu", Name: "shared", Kind: CallGPUShared, Detail: "declare a fixed numeric array shared by the thread block", SignatureText: "gpu.shared() [N]T"},
			{Package: "gpu", Name: "barrier", Kind: CallGPUBarrier, StatementOnly: true, Detail: "wait for every lane in the block and publish prior writes", SignatureText: "gpu.barrier()"},
			{Package: "gpu", Name: "sum", Kind: CallGPUSum, Detail: "sum buffer elements on the GPU, returning zero for an empty buffer", SignatureText: "gpu.sum(data gpu.Buffer[T]) T"},
			{Package: "gpu", Name: "max", Kind: CallGPUMax, Detail: "maximum element of a nonempty GPU buffer", SignatureText: "gpu.max(data gpu.Buffer[T]) T"},
			{Package: "gpu", Name: "argmax", Kind: CallGPUArgmax, Detail: "first index of the maximum in a nonempty GPU buffer", SignatureText: "gpu.argmax(data gpu.Buffer[T]) int"},
			{Package: "gpu", Name: "view", Kind: CallGPUView, Detail: "borrow the half-open range [start, end) of a device buffer", SignatureText: "gpu.view(data gpu.Buffer[T], start int, end int) gpu.Buffer[T]"},
			{Package: "gpu", Name: "from", Kind: CallGPUFrom, Detail: "allocate a device buffer and copy a host slice into it", SignatureText: "gpu.from(host []T) gpu.Buffer[T]"},
			{Package: "gpu", Name: "tryMount", Kind: CallGPUTryMount, ReturnType: ast.BoolType, ResultOrigin: ResultOwned, Detail: "check a TXM1 model layout before uploading", SignatureText: "gpu.tryMount(path string, layout string) bool"},
			{Package: "gpu", Name: "mount", Kind: CallGPUMount, Detail: "load a TXM1 model once and keep it on the device", StatementOnly: true, SignatureText: "gpu.mount(path string)"},
			{Package: "gpu", Name: "workspaceFloat", Kind: CallGPUWorkspaceFloat, Detail: "declare a reused float workspace", StatementOnly: true, SignatureText: "gpu.workspaceFloat(name string, n int)"},
			{Package: "gpu", Name: "workspaceInt", Kind: CallGPUWorkspaceInt, Detail: "declare a reused int workspace", StatementOnly: true, SignatureText: "gpu.workspaceInt(name string, n int)"},
			{Package: "gpu", Name: "floats", Kind: CallGPUFloats, Detail: "return a mounted float tensor", SignatureText: "gpu.floats(name string) gpu.Buffer[float]"},
			{Package: "gpu", Name: "ints", Kind: CallGPUInts, Detail: "return a mounted int tensor", SignatureText: "gpu.ints(name string) gpu.Buffer[int]"},
			{Package: "gpu", Name: "dim", Kind: CallGPUDim, ReturnType: ast.IntType, ResultOrigin: ResultOwned, Detail: "return one dimension of a mounted tensor", SignatureText: "gpu.dim(name string, axis int) int"},
			{Package: "gpu", Name: "scalar", Kind: CallGPUScalar, ReturnType: ast.FloatType, ResultOrigin: ResultOwned, Detail: "return a one-element float tensor", SignatureText: "gpu.scalar(name string) float"},
			{Package: "gpu", Name: "hostFloats", Kind: CallGPUHostFloats, Detail: "return the host copy of a mounted float tensor", SignatureText: "gpu.hostFloats(name string) []float"},
			{Package: "gpu", Name: "hostInts", Kind: CallGPUHostInts, Detail: "return the host copy of a mounted int tensor", SignatureText: "gpu.hostInts(name string) []int"},
			{Package: "gpu", Name: "borrowFloat", Kind: CallGPUBorrowFloat, Detail: "return this worker's float workspace", SignatureText: "gpu.borrowFloat(name string) gpu.Buffer[float]"},
			{Package: "gpu", Name: "borrowInt", Kind: CallGPUBorrowInt, Detail: "return this worker's int workspace", SignatureText: "gpu.borrowInt(name string) gpu.Buffer[int]"},
			{Package: "gpu", Name: "ready", Kind: CallGPUReady, Detail: "return the pinned host mirror of a float workspace after the GPU finishes", SignatureText: "gpu.ready(name string) []float"},
			{Package: "gpu", Name: "finish", Kind: CallGPUFinish, Detail: "submit the GPU work and continue on the io_uring loop", StatementOnly: true, SignatureText: "gpu.finish(request int, continuation)"},
			{Package: "gpu", Name: "to", Kind: CallGPUTo, Detail: "copy a device buffer into a host slice", StatementOnly: true, SignatureText: "gpu.to(device gpu.Buffer[T], host []T)"},
			{Package: "gpu", Name: "launch", Kind: CallGPULaunch, Detail: "launch a GPU kernel", StatementOnly: true, SignatureText: "gpu.launch(kernel, gridX int, gridY int, gridZ int, blockX int, blockY int, blockZ int, args...)"},
			{Package: "gpu", Name: "launch1d", Kind: CallGPULaunch1D, Detail: "launch a kernel over n elements", StatementOnly: true, SignatureText: "gpu.launch1d(kernel, n int, args...)"},
			{Package: "gpu", Name: "launch2d", Kind: CallGPULaunch2D, Detail: "launch a kernel over a width by height grid", StatementOnly: true, SignatureText: "gpu.launch2d(kernel, width int, height int, args...)"},
			{Package: "gpu", Name: "globalX", Kind: CallGPUCoord, ReturnType: ast.IntType, ResultOrigin: ResultOwned, Detail: "global GPU x coordinate"},
			{Package: "gpu", Name: "globalY", Kind: CallGPUCoord, ReturnType: ast.IntType, ResultOrigin: ResultOwned, Detail: "global GPU y coordinate"},
			{Package: "gpu", Name: "globalZ", Kind: CallGPUCoord, ReturnType: ast.IntType, ResultOrigin: ResultOwned, Detail: "global GPU z coordinate"},
			{Package: "gpu", Name: "threadX", Kind: CallGPUCoord, ReturnType: ast.IntType, ResultOrigin: ResultOwned, Detail: "thread x coordinate"},
			{Package: "gpu", Name: "threadY", Kind: CallGPUCoord, ReturnType: ast.IntType, ResultOrigin: ResultOwned, Detail: "thread y coordinate"},
			{Package: "gpu", Name: "threadZ", Kind: CallGPUCoord, ReturnType: ast.IntType, ResultOrigin: ResultOwned, Detail: "thread z coordinate"},
			{Package: "gpu", Name: "blockX", Kind: CallGPUCoord, ReturnType: ast.IntType, ResultOrigin: ResultOwned, Detail: "block x coordinate"},
			{Package: "gpu", Name: "blockY", Kind: CallGPUCoord, ReturnType: ast.IntType, ResultOrigin: ResultOwned, Detail: "block y coordinate"},
			{Package: "gpu", Name: "blockZ", Kind: CallGPUCoord, ReturnType: ast.IntType, ResultOrigin: ResultOwned, Detail: "block z coordinate"},
			{Package: "gpu", Name: "blockDimX", Kind: CallGPUCoord, ReturnType: ast.IntType, ResultOrigin: ResultOwned, Detail: "block x dimension"},
			{Package: "gpu", Name: "blockDimY", Kind: CallGPUCoord, ReturnType: ast.IntType, ResultOrigin: ResultOwned, Detail: "block y dimension"},
			{Package: "gpu", Name: "blockDimZ", Kind: CallGPUCoord, ReturnType: ast.IntType, ResultOrigin: ResultOwned, Detail: "block z dimension"},
		},
	},
	{
		Name: "sqlite",
		Members: []Member{
			{
				Package: "sqlite",
				Name:    "open",
				Kind:    CallSQLiteOpen,
				Params: []Param{
					{Name: "path", Type: ast.StringType},
				},
				ReturnType:   &ast.TupleType{Types: []ast.Type{SQLiteDBType, ast.ErrorType}},
				ResultOrigin: ResultOwned,
				Detail:       "open a database connection",
			},
			{
				Package: "sqlite",
				Name:    "openThreadLocal",
				Kind:    CallSQLiteOpenThreadLocal,
				Params: []Param{
					{Name: "path", Type: ast.StringType},
				},
				ReturnType:   &ast.TupleType{Types: []ast.Type{SQLiteDBType, ast.ErrorType}},
				ResultOrigin: ResultOwned,
				Detail:       "open or retrieve a thread-local database connection",
			},
			{
				Package: "sqlite",
				Name:    "open_thread_local",
				Kind:    CallSQLiteOpenThreadLocal,
				Params: []Param{
					{Name: "path", Type: ast.StringType},
				},
				ReturnType:   &ast.TupleType{Types: []ast.Type{SQLiteDBType, ast.ErrorType}},
				ResultOrigin: ResultOwned,
				Detail:       "open or retrieve a thread-local database connection",
			},
			{
				Package: "sqlite",
				Name:    "close",
				Kind:    CallSQLiteClose,
				Params: []Param{
					{Name: "db", Type: SQLiteDBType},
				},
				ReturnType:   ast.ErrorType,
				ResultOrigin: ResultOwned,
				Detail:       "close a database connection",
			},
			{
				Package: "sqlite",
				Name:    "exec",
				Kind:    CallSQLiteExec,
				Params: []Param{
					{Name: "db", Type: SQLiteDBType},
					{Name: "sql", Type: ast.StringType},
				},
				ReturnType:   ast.ErrorType,
				ResultOrigin: ResultOwned,
				Detail:       "execute a DDL/DML statement",
			},
			{
				Package: "sqlite",
				Name:    "query",
				Kind:    CallSQLiteQuery,
				Params: []Param{
					{Name: "db", Type: SQLiteDBType},
					{Name: "sql", Type: ast.StringType},
				},
				ReturnType:   &ast.TupleType{Types: []ast.Type{SQLiteRowListType, ast.ErrorType}},
				ResultOrigin: ResultOwned,
				Detail:       "execute a query returning rows as string maps",
			},
			{
				Package: "sqlite",
				Name:    "lastInsertRowId",
				Kind:    CallSQLiteLastInsertRowID,
				Params: []Param{
					{Name: "db", Type: SQLiteDBType},
				},
				ReturnType:   ast.IntType,
				ResultOrigin: ResultOwned,
				Detail:       "return rowid of most recent successful INSERT",
			},
			{
				Package: "sqlite",
				Name:    "changes",
				Kind:    CallSQLiteChanges,
				Params: []Param{
					{Name: "db", Type: SQLiteDBType},
				},
				ReturnType:   ast.IntType,
				ResultOrigin: ResultOwned,
				Detail:       "return count of rows modified by most recent statement",
			},
			{
				Package: "sqlite",
				Name:    "totalChanges",
				Kind:    CallSQLiteTotalChanges,
				Params: []Param{
					{Name: "db", Type: SQLiteDBType},
				},
				ReturnType:   ast.IntType,
				ResultOrigin: ResultOwned,
				Detail:       "return total count of rows modified since database opened",
			},
			{
				Package: "sqlite",
				Name:    "begin",
				Kind:    CallSQLiteBegin,
				Params: []Param{
					{Name: "db", Type: SQLiteDBType},
				},
				ReturnType:   ast.ErrorType,
				ResultOrigin: ResultOwned,
				Detail:       "begin a transaction",
			},
			{
				Package: "sqlite",
				Name:    "commit",
				Kind:    CallSQLiteCommit,
				Params: []Param{
					{Name: "db", Type: SQLiteDBType},
				},
				ReturnType:   ast.ErrorType,
				ResultOrigin: ResultOwned,
				Detail:       "commit the active transaction",
			},
			{
				Package: "sqlite",
				Name:    "rollback",
				Kind:    CallSQLiteRollback,
				Params: []Param{
					{Name: "db", Type: SQLiteDBType},
				},
				ReturnType:   ast.ErrorType,
				ResultOrigin: ResultOwned,
				Detail:       "rollback the active transaction",
			},
			{
				Package: "sqlite",
				Name:    "prepare",
				Kind:    CallSQLitePrepare,
				Params: []Param{
					{Name: "db", Type: SQLiteDBType},
					{Name: "sql", Type: ast.StringType},
				},
				ReturnType:   &ast.TupleType{Types: []ast.Type{SQLiteStmtType, ast.ErrorType}},
				ResultOrigin: ResultOwned,
				Detail:       "compile SQL into a prepared statement",
			},
			{
				Package: "sqlite",
				Name:    "step",
				Kind:    CallSQLiteStep,
				Params: []Param{
					{Name: "stmt", Type: SQLiteStmtType},
				},
				ReturnType:   &ast.TupleType{Types: []ast.Type{ast.BoolType, ast.ErrorType}},
				ResultOrigin: ResultOwned,
				Detail:       "step a prepared statement to the next row",
			},
			{
				Package: "sqlite",
				Name:    "reset",
				Kind:    CallSQLiteReset,
				Params: []Param{
					{Name: "stmt", Type: SQLiteStmtType},
				},
				ReturnType:   ast.ErrorType,
				ResultOrigin: ResultOwned,
				Detail:       "reset a prepared statement back to its initial state",
			},
			{
				Package: "sqlite",
				Name:    "clearBindings",
				Kind:    CallSQLiteClearBindings,
				Params: []Param{
					{Name: "stmt", Type: SQLiteStmtType},
				},
				ReturnType:   ast.ErrorType,
				ResultOrigin: ResultOwned,
				Detail:       "clear all bound parameters to NULL",
			},
			{
				Package: "sqlite",
				Name:    "finalize",
				Kind:    CallSQLiteFinalize,
				Params: []Param{
					{Name: "stmt", Type: SQLiteStmtType},
				},
				ReturnType:   ast.ErrorType,
				ResultOrigin: ResultOwned,
				Detail:       "destroy a prepared statement object",
			},
			{
				Package: "sqlite",
				Name:    "bindInt",
				Kind:    CallSQLiteBindInt,
				Params: []Param{
					{Name: "stmt", Type: SQLiteStmtType},
					{Name: "index", Type: ast.IntType},
					{Name: "val", Type: ast.IntType},
				},
				ReturnType:   ast.ErrorType,
				ResultOrigin: ResultOwned,
				Detail:       "bind an integer to a 1-based parameter index",
			},
			{
				Package: "sqlite",
				Name:    "bindFloat",
				Kind:    CallSQLiteBindFloat,
				Params: []Param{
					{Name: "stmt", Type: SQLiteStmtType},
					{Name: "index", Type: ast.IntType},
					{Name: "val", Type: ast.FloatType},
				},
				ReturnType:   ast.ErrorType,
				ResultOrigin: ResultOwned,
				Detail:       "bind a float to a 1-based parameter index",
			},
			{
				Package: "sqlite",
				Name:    "bindText",
				Kind:    CallSQLiteBindText,
				Params: []Param{
					{Name: "stmt", Type: SQLiteStmtType},
					{Name: "index", Type: ast.IntType},
					{Name: "val", Type: ast.StringType},
				},
				ReturnType:   ast.ErrorType,
				ResultOrigin: ResultOwned,
				Detail:       "bind text to a 1-based parameter index",
			},
			{
				Package: "sqlite",
				Name:    "bindNull",
				Kind:    CallSQLiteBindNull,
				Params: []Param{
					{Name: "stmt", Type: SQLiteStmtType},
					{Name: "index", Type: ast.IntType},
				},
				ReturnType:   ast.ErrorType,
				ResultOrigin: ResultOwned,
				Detail:       "bind NULL to a 1-based parameter index",
			},
			{
				Package: "sqlite",
				Name:    "bindIndex",
				Kind:    CallSQLiteBindIndex,
				Params: []Param{
					{Name: "stmt", Type: SQLiteStmtType},
					{Name: "name", Type: ast.StringType},
				},
				ReturnType:   ast.IntType,
				ResultOrigin: ResultOwned,
				Detail:       "find parameter index by name placeholder",
			},
			{
				Package: "sqlite",
				Name:    "columnCount",
				Kind:    CallSQLiteColumnCount,
				Params: []Param{
					{Name: "stmt", Type: SQLiteStmtType},
				},
				ReturnType:   ast.IntType,
				ResultOrigin: ResultOwned,
				Detail:       "return number of columns in the result set",
			},
			{
				Package: "sqlite",
				Name:    "columnName",
				Kind:    CallSQLiteColumnName,
				Params: []Param{
					{Name: "stmt", Type: SQLiteStmtType},
					{Name: "col", Type: ast.IntType},
				},
				ReturnType:   ast.StringType,
				ResultOrigin: ResultOwned,
				Detail:       "return column name by 0-based index",
			},
			{
				Package: "sqlite",
				Name:    "columnIndex",
				Kind:    CallSQLiteColumnIndex,
				Params: []Param{
					{Name: "stmt", Type: SQLiteStmtType},
					{Name: "name", Type: ast.StringType},
				},
				ReturnType:   ast.IntType,
				ResultOrigin: ResultOwned,
				Detail:       "find 0-based column index by column name",
			},
			{
				Package: "sqlite",
				Name:    "columnType",
				Kind:    CallSQLiteColumnType,
				Params: []Param{
					{Name: "stmt", Type: SQLiteStmtType},
					{Name: "col", Type: ast.IntType},
				},
				ReturnType:   ast.StringType,
				ResultOrigin: ResultOwned,
				Detail:       "return data type of column value",
			},
			{
				Package: "sqlite",
				Name:    "columnInt",
				Kind:    CallSQLiteColumnInt,
				Params: []Param{
					{Name: "stmt", Type: SQLiteStmtType},
					{Name: "col", Type: ast.IntType},
				},
				ReturnType:   ast.IntType,
				ResultOrigin: ResultOwned,
				Detail:       "return integer value at 0-based column index",
			},
			{
				Package: "sqlite",
				Name:    "columnFloat",
				Kind:    CallSQLiteColumnFloat,
				Params: []Param{
					{Name: "stmt", Type: SQLiteStmtType},
					{Name: "col", Type: ast.IntType},
				},
				ReturnType:   ast.FloatType,
				ResultOrigin: ResultOwned,
				Detail:       "return float value at 0-based column index",
			},
			{
				Package: "sqlite",
				Name:    "columnText",
				Kind:    CallSQLiteColumnText,
				Params: []Param{
					{Name: "stmt", Type: SQLiteStmtType},
					{Name: "col", Type: ast.IntType},
				},
				ReturnType:   ast.StringType,
				ResultOrigin: ResultOwned,
				Detail:       "return text value at 0-based column index",
			},
			{
				Package: "sqlite",
				Name:    "columnIsNull",
				Kind:    CallSQLiteColumnIsNull,
				Params: []Param{
					{Name: "stmt", Type: SQLiteStmtType},
					{Name: "col", Type: ast.IntType},
				},
				ReturnType:   ast.BoolType,
				ResultOrigin: ResultOwned,
				Detail:       "check if column value is NULL at 0-based column index",
			},
		},
	},
	{
		Name: "json",
		Members: []Member{
			{Package: "json", Name: "parse", Kind: CallJSONParse, Params: []Param{{Name: "input", Type: ast.StringType}}, ReturnType: &ast.TupleType{Types: []ast.Type{JSONDocType, ast.ErrorType}}, ResultOrigin: ResultOwned, Detail: "parse a JSON string into a document"},
			{Package: "json", Name: "root", Kind: CallJSONRoot, Params: []Param{{Name: "doc", Type: JSONDocType}}, ReturnType: JSONValType, ResultOrigin: ResultFrameOwned, Detail: "get the root value of a JSON document"},
			{Package: "json", Name: "get", Kind: CallJSONGet, Params: []Param{{Name: "val", Type: JSONValType}, {Name: "key", Type: ast.StringType}}, ReturnType: JSONValType, ResultOrigin: ResultFrameOwned, Detail: "get an object member by key"},
			{Package: "json", Name: "at", Kind: CallJSONAt, Params: []Param{{Name: "val", Type: JSONValType}, {Name: "index", Type: ast.IntType}}, ReturnType: JSONValType, ResultOrigin: ResultFrameOwned, Detail: "get an array element by index"},
			{Package: "json", Name: "len", Kind: CallJSONLen, Params: []Param{{Name: "val", Type: JSONValType}}, ReturnType: ast.IntType, ResultOrigin: ResultOwned, Detail: "get the number of elements or key-value pairs"},
			{Package: "json", Name: "isObject", Kind: CallJSONIsObject, Params: []Param{{Name: "val", Type: JSONValType}}, ReturnType: ast.BoolType, ResultOrigin: ResultOwned, Detail: "check if value is a JSON object"},
			{Package: "json", Name: "isArray", Kind: CallJSONIsArray, Params: []Param{{Name: "val", Type: JSONValType}}, ReturnType: ast.BoolType, ResultOrigin: ResultOwned, Detail: "check if value is a JSON array"},
			{Package: "json", Name: "isString", Kind: CallJSONIsString, Params: []Param{{Name: "val", Type: JSONValType}}, ReturnType: ast.BoolType, ResultOrigin: ResultOwned, Detail: "check if value is a JSON string"},
			{Package: "json", Name: "isInt", Kind: CallJSONIsInt, Params: []Param{{Name: "val", Type: JSONValType}}, ReturnType: ast.BoolType, ResultOrigin: ResultOwned, Detail: "check if value is a JSON integer"},
			{Package: "json", Name: "isFloat", Kind: CallJSONIsFloat, Params: []Param{{Name: "val", Type: JSONValType}}, ReturnType: ast.BoolType, ResultOrigin: ResultOwned, Detail: "check if value is a JSON float/number"},
			{Package: "json", Name: "isBool", Kind: CallJSONIsBool, Params: []Param{{Name: "val", Type: JSONValType}}, ReturnType: ast.BoolType, ResultOrigin: ResultOwned, Detail: "check if value is a JSON boolean"},
			{Package: "json", Name: "isNull", Kind: CallJSONIsNull, Params: []Param{{Name: "val", Type: JSONValType}}, ReturnType: ast.BoolType, ResultOrigin: ResultOwned, Detail: "check if value is JSON null"},
			{Package: "json", Name: "getString", Kind: CallJSONGetString, Params: []Param{{Name: "val", Type: JSONValType}}, ReturnType: ast.StringType, ResultOrigin: ResultFrameOwned, Detail: "get value as string"},
			{Package: "json", Name: "getInt", Kind: CallJSONGetInt, Params: []Param{{Name: "val", Type: JSONValType}}, ReturnType: ast.IntType, ResultOrigin: ResultOwned, Detail: "get value as int"},
			{Package: "json", Name: "getFloat", Kind: CallJSONGetFloat, Params: []Param{{Name: "val", Type: JSONValType}}, ReturnType: ast.FloatType, ResultOrigin: ResultOwned, Detail: "get value as float"},
			{Package: "json", Name: "getBool", Kind: CallJSONGetBool, Params: []Param{{Name: "val", Type: JSONValType}}, ReturnType: ast.BoolType, ResultOrigin: ResultOwned, Detail: "get value as bool"},
			{Package: "json", Name: "fieldString", Kind: CallJSONFieldString, Params: []Param{{Name: "val", Type: JSONValType}, {Name: "key", Type: ast.StringType}}, ReturnType: ast.StringType, ResultOrigin: ResultFrameOwned, Detail: "get string field from object by key"},
			{Package: "json", Name: "fieldInt", Kind: CallJSONFieldInt, Params: []Param{{Name: "val", Type: JSONValType}, {Name: "key", Type: ast.StringType}}, ReturnType: ast.IntType, ResultOrigin: ResultOwned, Detail: "get int field from object by key"},
			{Package: "json", Name: "fieldFloat", Kind: CallJSONFieldFloat, Params: []Param{{Name: "val", Type: JSONValType}, {Name: "key", Type: ast.StringType}}, ReturnType: ast.FloatType, ResultOrigin: ResultOwned, Detail: "get float field from object by key"},
			{Package: "json", Name: "fieldBool", Kind: CallJSONFieldBool, Params: []Param{{Name: "val", Type: JSONValType}, {Name: "key", Type: ast.StringType}}, ReturnType: ast.BoolType, ResultOrigin: ResultOwned, Detail: "get bool field from object by key"},
			{Package: "json", Name: "decodeMap", Kind: CallJSONDecodeMap, Params: []Param{{Name: "input", Type: ast.StringType}}, ReturnType: &ast.TupleType{Types: []ast.Type{JSONMapType, ast.ErrorType}}, ResultOrigin: ResultOwned, Detail: "decode a JSON object string into a map[string]string"},
			{Package: "json", Name: "encodeMap", Kind: CallJSONEncodeMap, Params: []Param{{Name: "m", Type: JSONMapType}}, ReturnType: ast.StringType, ResultOrigin: ResultOwned, Detail: "encode a map[string]string into a JSON string"},
			{Package: "json", Name: "stringify", Kind: CallJSONStringify, Params: []Param{{Name: "doc", Type: JSONDocType}}, ReturnType: ast.StringType, ResultOrigin: ResultOwned, Detail: "serialize a JSON document to a string"},
			{Package: "json", Name: "valid", Kind: CallJSONValid, Params: []Param{{Name: "input", Type: ast.StringType}}, ReturnType: ast.BoolType, ResultOrigin: ResultOwned, Detail: "validate JSON syntax without creating a document"},
			{Package: "json", Name: "newDoc", Kind: CallJSONNewDoc, Params: []Param{}, ReturnType: JSONMutDocType, ResultOrigin: ResultOwned, Detail: "create a new mutable JSON document"},
			{Package: "json", Name: "newObject", Kind: CallJSONNewObject, Params: []Param{{Name: "doc", Type: JSONMutDocType}}, ReturnType: JSONMutValType, ResultOrigin: ResultFrameOwned, Detail: "create a new mutable JSON object"},
			{Package: "json", Name: "newArray", Kind: CallJSONNewArray, Params: []Param{{Name: "doc", Type: JSONMutDocType}}, ReturnType: JSONMutValType, ResultOrigin: ResultFrameOwned, Detail: "create a new mutable JSON array"},
			{Package: "json", Name: "setRoot", Kind: CallJSONSetRoot, Params: []Param{{Name: "doc", Type: JSONMutDocType}, {Name: "root", Type: JSONMutValType}}, StatementOnly: true, Detail: "set root value of mutable JSON document"},
			{Package: "json", Name: "addString", Kind: CallJSONAddString, Params: []Param{{Name: "doc", Type: JSONMutDocType}, {Name: "obj", Type: JSONMutValType}, {Name: "key", Type: ast.StringType}, {Name: "val", Type: ast.StringType}}, StatementOnly: true, Detail: "add string key-value to mutable object"},
			{Package: "json", Name: "addInt", Kind: CallJSONAddInt, Params: []Param{{Name: "doc", Type: JSONMutDocType}, {Name: "obj", Type: JSONMutValType}, {Name: "key", Type: ast.StringType}, {Name: "val", Type: ast.IntType}}, StatementOnly: true, Detail: "add int key-value to mutable object"},
			{Package: "json", Name: "addFloat", Kind: CallJSONAddFloat, Params: []Param{{Name: "doc", Type: JSONMutDocType}, {Name: "obj", Type: JSONMutValType}, {Name: "key", Type: ast.StringType}, {Name: "val", Type: ast.FloatType}}, StatementOnly: true, Detail: "add float key-value to mutable object"},
			{Package: "json", Name: "addBool", Kind: CallJSONAddBool, Params: []Param{{Name: "doc", Type: JSONMutDocType}, {Name: "obj", Type: JSONMutValType}, {Name: "key", Type: ast.StringType}, {Name: "val", Type: ast.BoolType}}, StatementOnly: true, Detail: "add bool key-value to mutable object"},
			{Package: "json", Name: "addNull", Kind: CallJSONAddNull, Params: []Param{{Name: "doc", Type: JSONMutDocType}, {Name: "obj", Type: JSONMutValType}, {Name: "key", Type: ast.StringType}}, StatementOnly: true, Detail: "add null key-value to mutable object"},
			{Package: "json", Name: "addVal", Kind: CallJSONAddVal, Params: []Param{{Name: "doc", Type: JSONMutDocType}, {Name: "obj", Type: JSONMutValType}, {Name: "key", Type: ast.StringType}, {Name: "val", Type: JSONMutValType}}, StatementOnly: true, Detail: "add value key-value to mutable object"},
			{Package: "json", Name: "appendVal", Kind: CallJSONAppendVal, Params: []Param{{Name: "arr", Type: JSONMutValType}, {Name: "val", Type: JSONMutValType}}, StatementOnly: true, Detail: "append value to mutable array"},
			{Package: "json", Name: "write", Kind: CallJSONWrite, Params: []Param{{Name: "doc", Type: JSONMutDocType}}, ReturnType: ast.StringType, ResultOrigin: ResultOwned, Detail: "serialize a mutable JSON document to a string"},
		},
	},
	{
		Name: "jwt",
		Members: []Member{
			{Package: "jwt", Name: "sign", Kind: CallJWTSign, Params: []Param{{Name: "claims", Type: ast.StringType}, {Name: "secret", Type: ast.StringType}}, ReturnType: &ast.TupleType{Types: []ast.Type{ast.StringType, ast.ErrorType}}, ResultOrigin: ResultOwned, Detail: "sign a JSON object as an HS256 JWT"},
			{Package: "jwt", Name: "verify", Kind: CallJWTVerify, Params: []Param{{Name: "token", Type: ast.StringType}, {Name: "secret", Type: ast.StringType}}, ReturnType: &ast.TupleType{Types: []ast.Type{JWTClaimsType, ast.ErrorType}}, ResultOrigin: ResultOwned, Detail: "verify an HS256 JWT and return its claims"},
			{Package: "jwt", Name: "getString", Kind: CallJWTGetString, Params: []Param{{Name: "claims", Type: JWTClaimsType}, {Name: "key", Type: ast.StringType}}, ReturnType: ast.StringType, ResultOrigin: ResultFrameOwned, Detail: "read a string claim"},
			{Package: "jwt", Name: "getInt", Kind: CallJWTGetInt, Params: []Param{{Name: "claims", Type: JWTClaimsType}, {Name: "key", Type: ast.StringType}}, ReturnType: ast.IntType, ResultOrigin: ResultOwned, Detail: "read an integer claim"},
			{Package: "jwt", Name: "getBool", Kind: CallJWTGetBool, Params: []Param{{Name: "claims", Type: JWTClaimsType}, {Name: "key", Type: ast.StringType}}, ReturnType: ast.BoolType, ResultOrigin: ResultOwned, Detail: "read a boolean claim"},
			{Package: "jwt", Name: "getFloat", Kind: CallJWTGetFloat, Params: []Param{{Name: "claims", Type: JWTClaimsType}, {Name: "key", Type: ast.StringType}}, ReturnType: ast.FloatType, ResultOrigin: ResultOwned, Detail: "read a float claim"},
		},
	},
	{
		Name: "strings",
		Members: []Member{
			{Package: "strings", Name: "builder", Kind: CallStringsBuilder, Params: []Param{}, ReturnType: StringsBuilderType, ResultOrigin: ResultFrameOwned, Detail: "create a new growable string builder"},
			{Package: "strings", Name: "append", Kind: CallStringsAppend, Params: []Param{{Name: "b", Type: StringsBuilderType}, {Name: "value", Type: ast.StringType}}, StatementOnly: true, Detail: "append a string to a builder"},
			{Package: "strings", Name: "build", Kind: CallStringsBuild, Params: []Param{{Name: "b", Type: StringsBuilderType}}, ReturnType: ast.StringType, ResultOrigin: ResultFrameOwned, Detail: "return the accumulated string from a builder"},
			{Package: "strings", Name: "len", Kind: CallStringsLen, Params: []Param{{Name: "b", Type: StringsBuilderType}}, ReturnType: ast.IntType, ResultOrigin: ResultOwned, Detail: "return the current byte length of a builder"},
			{Package: "strings", Name: "reset", Kind: CallStringsReset, Params: []Param{{Name: "b", Type: StringsBuilderType}}, StatementOnly: true, Detail: "clear a builder while keeping its capacity"},
			{Package: "strings", Name: "split", Kind: CallStringsSplit, Params: []Param{{Name: "s", Type: ast.StringType}, {Name: "sep", Type: ast.StringType}}, ReturnType: &ast.ListType{Elem: ast.StringType}, ResultOrigin: ResultFrameOwned, Detail: "split a string by a separator into a list of strings"},
			{Package: "strings", Name: "join", Kind: CallStringsJoin, Params: []Param{{Name: "parts", Type: &ast.ListType{Elem: ast.StringType}}, {Name: "sep", Type: ast.StringType}}, ReturnType: ast.StringType, ResultOrigin: ResultFrameOwned, Detail: "join a list of strings with a separator"},
			{Package: "strings", Name: "trim", Kind: CallStringsTrim, Params: []Param{{Name: "s", Type: ast.StringType}}, ReturnType: ast.StringType, ResultOrigin: ResultFrameOwned, Detail: "trim leading and trailing ASCII whitespace"},
			{Package: "strings", Name: "trimLeft", Kind: CallStringsTrimLeft, Params: []Param{{Name: "s", Type: ast.StringType}}, ReturnType: ast.StringType, ResultOrigin: ResultFrameOwned, Detail: "trim leading ASCII whitespace"},
			{Package: "strings", Name: "trimRight", Kind: CallStringsTrimRight, Params: []Param{{Name: "s", Type: ast.StringType}}, ReturnType: ast.StringType, ResultOrigin: ResultFrameOwned, Detail: "trim trailing ASCII whitespace"},
			{Package: "strings", Name: "trimChars", Kind: CallStringsTrimChars, Params: []Param{{Name: "s", Type: ast.StringType}, {Name: "cutset", Type: ast.StringType}}, ReturnType: ast.StringType, ResultOrigin: ResultFrameOwned, Detail: "trim leading and trailing bytes found in cutset"},
			{Package: "strings", Name: "trimPrefix", Kind: CallStringsTrimPrefix, Params: []Param{{Name: "s", Type: ast.StringType}, {Name: "prefix", Type: ast.StringType}}, ReturnType: ast.StringType, ResultOrigin: ResultFrameOwned, Detail: "remove a leading prefix if present"},
			{Package: "strings", Name: "trimSuffix", Kind: CallStringsTrimSuffix, Params: []Param{{Name: "s", Type: ast.StringType}, {Name: "suffix", Type: ast.StringType}}, ReturnType: ast.StringType, ResultOrigin: ResultFrameOwned, Detail: "remove a trailing suffix if present"},
			{Package: "strings", Name: "replace", Kind: CallStringsReplace, Params: []Param{{Name: "s", Type: ast.StringType}, {Name: "old", Type: ast.StringType}, {Name: "new", Type: ast.StringType}, {Name: "count", Type: ast.IntType}}, ReturnType: ast.StringType, ResultOrigin: ResultFrameOwned, Detail: "replace up to count non-overlapping occurrences (negative count replaces all)"},
			{Package: "strings", Name: "replaceAll", Kind: CallStringsReplaceAll, Params: []Param{{Name: "s", Type: ast.StringType}, {Name: "old", Type: ast.StringType}, {Name: "new", Type: ast.StringType}}, ReturnType: ast.StringType, ResultOrigin: ResultFrameOwned, Detail: "replace all non-overlapping occurrences of old with new"},
			{Package: "strings", Name: "hasPrefix", Kind: CallStringsHasPrefix, Params: []Param{{Name: "s", Type: ast.StringType}, {Name: "prefix", Type: ast.StringType}}, ReturnType: ast.BoolType, ResultOrigin: ResultOwned, Detail: "report whether s begins with prefix"},
			{Package: "strings", Name: "hasSuffix", Kind: CallStringsHasSuffix, Params: []Param{{Name: "s", Type: ast.StringType}, {Name: "suffix", Type: ast.StringType}}, ReturnType: ast.BoolType, ResultOrigin: ResultOwned, Detail: "report whether s ends with suffix"},
			{Package: "strings", Name: "index", Kind: CallStringsIndex, Params: []Param{{Name: "s", Type: ast.StringType}, {Name: "sub", Type: ast.StringType}}, ReturnType: ast.IntType, ResultOrigin: ResultOwned, Detail: "return byte index of first occurrence of sub in s, or -1"},
			{Package: "strings", Name: "count", Kind: CallStringsCount, Params: []Param{{Name: "s", Type: ast.StringType}, {Name: "sub", Type: ast.StringType}}, ReturnType: ast.IntType, ResultOrigin: ResultOwned, Detail: "count non-overlapping occurrences of sub in s"},
			{Package: "strings", Name: "toLower", Kind: CallStringsToLower, Params: []Param{{Name: "s", Type: ast.StringType}}, ReturnType: ast.StringType, ResultOrigin: ResultFrameOwned, Detail: "return an ASCII lowercase copy of s"},
			{Package: "strings", Name: "toUpper", Kind: CallStringsToUpper, Params: []Param{{Name: "s", Type: ast.StringType}}, ReturnType: ast.StringType, ResultOrigin: ResultFrameOwned, Detail: "return an ASCII uppercase copy of s"},
			{Package: "strings", Name: "repeat", Kind: CallStringsRepeat, Params: []Param{{Name: "s", Type: ast.StringType}, {Name: "count", Type: ast.IntType}}, ReturnType: ast.StringType, ResultOrigin: ResultFrameOwned, Detail: "repeat s count times"},
		},
	},
	{
		Name: "strconv",
		Members: []Member{
			{Package: "strconv", Name: "parseInt", Kind: CallStrconvParseInt, Params: []Param{{Name: "s", Type: ast.StringType}}, ReturnType: &ast.TupleType{Types: []ast.Type{ast.IntType, ast.ErrorType}}, ResultOrigin: ResultFrameOwned, Detail: "parse a base-10 integer string into (int, error)"},
			{Package: "strconv", Name: "parseIntBase", Kind: CallStrconvParseIntBase, Params: []Param{{Name: "s", Type: ast.StringType}, {Name: "base", Type: ast.IntType}}, ReturnType: &ast.TupleType{Types: []ast.Type{ast.IntType, ast.ErrorType}}, ResultOrigin: ResultFrameOwned, Detail: "parse an integer string in base 2..36 into (int, error)"},
			{Package: "strconv", Name: "parseFloat", Kind: CallStrconvParseFloat, Params: []Param{{Name: "s", Type: ast.StringType}}, ReturnType: &ast.TupleType{Types: []ast.Type{ast.FloatType, ast.ErrorType}}, ResultOrigin: ResultFrameOwned, Detail: "parse a floating-point string into (float, error)"},
			{Package: "strconv", Name: "parseBool", Kind: CallStrconvParseBool, Params: []Param{{Name: "s", Type: ast.StringType}}, ReturnType: &ast.TupleType{Types: []ast.Type{ast.BoolType, ast.ErrorType}}, ResultOrigin: ResultFrameOwned, Detail: "parse \"true\" or \"false\" into (bool, error)"},
			{Package: "strconv", Name: "formatInt", Kind: CallStrconvFormatInt, Params: []Param{{Name: "value", Type: ast.IntType}}, ReturnType: ast.StringType, ResultOrigin: ResultFrameOwned, Detail: "format an int in base 10"},
			{Package: "strconv", Name: "formatIntBase", Kind: CallStrconvFormatIntBase, Params: []Param{{Name: "value", Type: ast.IntType}, {Name: "base", Type: ast.IntType}}, ReturnType: ast.StringType, ResultOrigin: ResultFrameOwned, Detail: "format an int in base 2..36"},
			{Package: "strconv", Name: "formatFloat", Kind: CallStrconvFormatFloat, Params: []Param{{Name: "value", Type: ast.FloatType}, {Name: "precision", Type: ast.IntType}}, ReturnType: ast.StringType, ResultOrigin: ResultFrameOwned, Detail: "format a float with fixed precision (or compact when precision < 0)"},
			{Package: "strconv", Name: "formatBool", Kind: CallStrconvFormatBool, Params: []Param{{Name: "value", Type: ast.BoolType}}, ReturnType: ast.StringType, ResultOrigin: ResultFrameOwned, Detail: "format a bool as \"true\" or \"false\""},
		},
	},
	{
		Name: "fmt",
		Members: []Member{
			{Package: "fmt", Name: "sprintf", Kind: CallFmtSprintf, Params: []Param{{Name: "format", Type: ast.StringType}}, ReturnType: ast.StringType, ResultOrigin: ResultFrameOwned, Detail: "format values according to a format string"},
			{Package: "fmt", Name: "printf", Kind: CallFmtPrintf, Params: []Param{{Name: "format", Type: ast.StringType}}, StatementOnly: true, Detail: "write formatted output to stdout"},
			{Package: "fmt", Name: "println", Kind: CallFmtPrintln, Params: []Param{}, StatementOnly: true, Detail: "write space-separated values followed by a newline to stdout"},
		},
	},
	{
		Name: "os",
		Members: []Member{
			{Package: "os", Name: "args", Kind: CallOSArgs, Params: []Param{}, ReturnType: &ast.ListType{Elem: ast.StringType}, ResultOrigin: ResultFrameOwned, Detail: "return command-line arguments including program path"},
			{Package: "os", Name: "exit", Kind: CallOSExit, Params: []Param{{Name: "code", Type: ast.IntType}}, StatementOnly: true, Detail: "exit the process immediately with the given status code"},
			{Package: "os", Name: "env", Kind: CallOSEnv, Params: []Param{}, ReturnType: &ast.MapType{Key: ast.StringType, Value: ast.StringType}, ResultOrigin: ResultFrameOwned, Detail: "return a copy of the process environment merged with .env"},
			{Package: "os", Name: "getenv", Kind: CallOSGetenv, Params: []Param{{Name: "key", Type: ast.StringType}}, ReturnType: ast.StringType, ResultOrigin: ResultFrameOwned, Detail: "return the environment value for key or empty string if unset"},
			{Package: "os", Name: "lookupEnv", Kind: CallOSLookupEnv, Params: []Param{{Name: "key", Type: ast.StringType}}, ReturnType: &ast.TupleType{Types: []ast.Type{ast.StringType, ast.BoolType}}, ResultOrigin: ResultFrameOwned, Detail: "look up an environment key, returning (value, found)"},
		},
	},
	{
		Name: "bytes",
		Members: []Member{
			{Package: "bytes", Name: "fromString", Kind: CallBytesFromString, Params: []Param{{Name: "s", Type: ast.StringType}}, ReturnType: ByteListType, ResultOrigin: ResultFrameOwned, Detail: "copy the raw bytes of a string into a list[uint8] buffer"},
			{Package: "bytes", Name: "toString", Kind: CallBytesToString, Params: []Param{{Name: "buf", Type: ByteListType}}, ReturnType: ast.StringType, ResultOrigin: ResultFrameOwned, Detail: "copy the bytes of a buffer into a string"},
			{Package: "bytes", Name: "appendString", Kind: CallBytesAppendString, Params: []Param{{Name: "buf", Type: ByteListType}, {Name: "s", Type: ast.StringType}}, StatementOnly: true, ResultOrigin: ResultOwned, Detail: "append all raw bytes of a string to a byte buffer"},
			{Package: "bytes", Name: "appendBytes", Kind: CallBytesAppendBytes, Params: []Param{{Name: "buf", Type: ByteListType}, {Name: "other", Type: ByteListType}}, StatementOnly: true, ResultOrigin: ResultOwned, Detail: "append all bytes of another buffer to a byte buffer"},
			{Package: "bytes", Name: "equal", Kind: CallBytesEqual, Params: []Param{{Name: "a", Type: ByteListType}, {Name: "b", Type: ByteListType}}, ReturnType: ast.BoolType, ResultOrigin: ResultOwned, Detail: "return true if two byte buffers have identical length and bytes"},
			{Package: "bytes", Name: "appendUint32LE", Kind: CallBytesAppendUint32LE, Params: []Param{{Name: "buf", Type: ByteListType}, {Name: "value", Type: ast.Uint32Type}}, StatementOnly: true, ResultOrigin: ResultOwned, Detail: "append a little-endian uint32 to a byte buffer"},
			{Package: "bytes", Name: "appendUint32BE", Kind: CallBytesAppendUint32BE, Params: []Param{{Name: "buf", Type: ByteListType}, {Name: "value", Type: ast.Uint32Type}}, StatementOnly: true, ResultOrigin: ResultOwned, Detail: "append a big-endian uint32 to a byte buffer"},
			{Package: "bytes", Name: "appendInt32LE", Kind: CallBytesAppendInt32LE, Params: []Param{{Name: "buf", Type: ByteListType}, {Name: "value", Type: ast.Int32Type}}, StatementOnly: true, ResultOrigin: ResultOwned, Detail: "append a little-endian int32 to a byte buffer"},
			{Package: "bytes", Name: "appendInt32BE", Kind: CallBytesAppendInt32BE, Params: []Param{{Name: "buf", Type: ByteListType}, {Name: "value", Type: ast.Int32Type}}, StatementOnly: true, ResultOrigin: ResultOwned, Detail: "append a big-endian int32 to a byte buffer"},
			{Package: "bytes", Name: "appendInt64LE", Kind: CallBytesAppendInt64LE, Params: []Param{{Name: "buf", Type: ByteListType}, {Name: "value", Type: ast.IntType}}, StatementOnly: true, ResultOrigin: ResultOwned, Detail: "append a little-endian int64 to a byte buffer"},
			{Package: "bytes", Name: "appendInt64BE", Kind: CallBytesAppendInt64BE, Params: []Param{{Name: "buf", Type: ByteListType}, {Name: "value", Type: ast.IntType}}, StatementOnly: true, ResultOrigin: ResultOwned, Detail: "append a big-endian int64 to a byte buffer"},
			{Package: "bytes", Name: "appendFloat32LE", Kind: CallBytesAppendFloat32LE, Params: []Param{{Name: "buf", Type: ByteListType}, {Name: "value", Type: ast.Float32Type}}, StatementOnly: true, ResultOrigin: ResultOwned, Detail: "append a little-endian IEEE 754 float32 to a byte buffer"},
			{Package: "bytes", Name: "appendFloat32BE", Kind: CallBytesAppendFloat32BE, Params: []Param{{Name: "buf", Type: ByteListType}, {Name: "value", Type: ast.Float32Type}}, StatementOnly: true, ResultOrigin: ResultOwned, Detail: "append a big-endian IEEE 754 float32 to a byte buffer"},
			{Package: "bytes", Name: "appendFloat64LE", Kind: CallBytesAppendFloat64LE, Params: []Param{{Name: "buf", Type: ByteListType}, {Name: "value", Type: ast.FloatType}}, StatementOnly: true, ResultOrigin: ResultOwned, Detail: "append a little-endian IEEE 754 float64 to a byte buffer"},
			{Package: "bytes", Name: "appendFloat64BE", Kind: CallBytesAppendFloat64BE, Params: []Param{{Name: "buf", Type: ByteListType}, {Name: "value", Type: ast.FloatType}}, StatementOnly: true, ResultOrigin: ResultOwned, Detail: "append a big-endian IEEE 754 float64 to a byte buffer"},
			{Package: "bytes", Name: "readUint32LE", Kind: CallBytesReadUint32LE, Params: []Param{{Name: "buf", Type: ByteListType}, {Name: "offset", Type: ast.IntType}}, ReturnType: &ast.TupleType{Types: []ast.Type{ast.Uint32Type, ast.ErrorType}}, ResultOrigin: ResultFrameOwned, Detail: "read a little-endian uint32 at offset"},
			{Package: "bytes", Name: "readUint32BE", Kind: CallBytesReadUint32BE, Params: []Param{{Name: "buf", Type: ByteListType}, {Name: "offset", Type: ast.IntType}}, ReturnType: &ast.TupleType{Types: []ast.Type{ast.Uint32Type, ast.ErrorType}}, ResultOrigin: ResultFrameOwned, Detail: "read a big-endian uint32 at offset"},
			{Package: "bytes", Name: "readInt32LE", Kind: CallBytesReadInt32LE, Params: []Param{{Name: "buf", Type: ByteListType}, {Name: "offset", Type: ast.IntType}}, ReturnType: &ast.TupleType{Types: []ast.Type{ast.Int32Type, ast.ErrorType}}, ResultOrigin: ResultFrameOwned, Detail: "read a little-endian int32 at offset"},
			{Package: "bytes", Name: "readInt32BE", Kind: CallBytesReadInt32BE, Params: []Param{{Name: "buf", Type: ByteListType}, {Name: "offset", Type: ast.IntType}}, ReturnType: &ast.TupleType{Types: []ast.Type{ast.Int32Type, ast.ErrorType}}, ResultOrigin: ResultFrameOwned, Detail: "read a big-endian int32 at offset"},
			{Package: "bytes", Name: "readInt64LE", Kind: CallBytesReadInt64LE, Params: []Param{{Name: "buf", Type: ByteListType}, {Name: "offset", Type: ast.IntType}}, ReturnType: &ast.TupleType{Types: []ast.Type{ast.IntType, ast.ErrorType}}, ResultOrigin: ResultFrameOwned, Detail: "read a little-endian int64 at offset"},
			{Package: "bytes", Name: "readInt64BE", Kind: CallBytesReadInt64BE, Params: []Param{{Name: "buf", Type: ByteListType}, {Name: "offset", Type: ast.IntType}}, ReturnType: &ast.TupleType{Types: []ast.Type{ast.IntType, ast.ErrorType}}, ResultOrigin: ResultFrameOwned, Detail: "read a big-endian int64 at offset"},
			{Package: "bytes", Name: "readFloat32LE", Kind: CallBytesReadFloat32LE, Params: []Param{{Name: "buf", Type: ByteListType}, {Name: "offset", Type: ast.IntType}}, ReturnType: &ast.TupleType{Types: []ast.Type{ast.Float32Type, ast.ErrorType}}, ResultOrigin: ResultFrameOwned, Detail: "read a little-endian IEEE 754 float32 at offset"},
			{Package: "bytes", Name: "readFloat32BE", Kind: CallBytesReadFloat32BE, Params: []Param{{Name: "buf", Type: ByteListType}, {Name: "offset", Type: ast.IntType}}, ReturnType: &ast.TupleType{Types: []ast.Type{ast.Float32Type, ast.ErrorType}}, ResultOrigin: ResultFrameOwned, Detail: "read a big-endian IEEE 754 float32 at offset"},
			{Package: "bytes", Name: "readFloat64LE", Kind: CallBytesReadFloat64LE, Params: []Param{{Name: "buf", Type: ByteListType}, {Name: "offset", Type: ast.IntType}}, ReturnType: &ast.TupleType{Types: []ast.Type{ast.FloatType, ast.ErrorType}}, ResultOrigin: ResultFrameOwned, Detail: "read a little-endian IEEE 754 float64 at offset"},
			{Package: "bytes", Name: "readFloat64BE", Kind: CallBytesReadFloat64BE, Params: []Param{{Name: "buf", Type: ByteListType}, {Name: "offset", Type: ast.IntType}}, ReturnType: &ast.TupleType{Types: []ast.Type{ast.FloatType, ast.ErrorType}}, ResultOrigin: ResultFrameOwned, Detail: "read a big-endian IEEE 754 float64 at offset"},
			{Package: "bytes", Name: "hexEncode", Kind: CallBytesHexEncode, Params: []Param{{Name: "buf", Type: ByteListType}}, ReturnType: ast.StringType, ResultOrigin: ResultFrameOwned, Detail: "encode bytes as lowercase hexadecimal"},
			{Package: "bytes", Name: "hexDecode", Kind: CallBytesHexDecode, Params: []Param{{Name: "s", Type: ast.StringType}}, ReturnType: &ast.TupleType{Types: []ast.Type{ByteListType, ast.ErrorType}}, ResultOrigin: ResultFrameOwned, Detail: "decode hexadecimal string into bytes"},
			{Package: "bytes", Name: "base64Encode", Kind: CallBytesBase64Encode, Params: []Param{{Name: "buf", Type: ByteListType}}, ReturnType: ast.StringType, ResultOrigin: ResultFrameOwned, Detail: "encode bytes as standard RFC 4648 Base64 with padding"},
			{Package: "bytes", Name: "base64Decode", Kind: CallBytesBase64Decode, Params: []Param{{Name: "s", Type: ast.StringType}}, ReturnType: &ast.TupleType{Types: []ast.Type{ByteListType, ast.ErrorType}}, ResultOrigin: ResultFrameOwned, Detail: "decode standard RFC 4648 Base64 string into bytes"},
			{Package: "bytes", Name: "base64URLEncode", Kind: CallBytesBase64URLEncode, Params: []Param{{Name: "buf", Type: ByteListType}}, ReturnType: ast.StringType, ResultOrigin: ResultFrameOwned, Detail: "encode bytes as unpadded RFC 4648 URL-safe Base64"},
			{Package: "bytes", Name: "base64URLDecode", Kind: CallBytesBase64URLDecode, Params: []Param{{Name: "s", Type: ast.StringType}}, ReturnType: &ast.TupleType{Types: []ast.Type{ByteListType, ast.ErrorType}}, ResultOrigin: ResultFrameOwned, Detail: "decode unpadded RFC 4648 URL-safe Base64 string into bytes"},
		},
	},
	{
		Name: "sort",
		Members: []Member{
			{Package: "sort", Name: "ints", Kind: CallSortInts, StatementOnly: true, ResultOrigin: ResultOwned, Detail: "sort a list, slice, or array of int values in ascending order", SignatureText: "sort.ints(xs list[int] | []int | [N]int)"},
			{Package: "sort", Name: "floats", Kind: CallSortFloats, StatementOnly: true, ResultOrigin: ResultOwned, Detail: "sort a list, slice, or array of float values in ascending order", SignatureText: "sort.floats(xs list[float] | []float | [N]float)"},
			{Package: "sort", Name: "strings", Kind: CallSortStrings, StatementOnly: true, ResultOrigin: ResultOwned, Detail: "sort a list, slice, or array of strings in lexicographical ascending order", SignatureText: "sort.strings(xs list[string] | []string | [N]string)"},
			{Package: "sort", Name: "reverseInts", Kind: CallSortReverseInts, StatementOnly: true, ResultOrigin: ResultOwned, Detail: "reverse a list, slice, or array of int values in place", SignatureText: "sort.reverseInts(xs list[int] | []int | [N]int)"},
			{Package: "sort", Name: "reverseFloats", Kind: CallSortReverseFloats, StatementOnly: true, ResultOrigin: ResultOwned, Detail: "reverse a list, slice, or array of float values in place", SignatureText: "sort.reverseFloats(xs list[float] | []float | [N]float)"},
			{Package: "sort", Name: "reverseStrings", Kind: CallSortReverseStrings, StatementOnly: true, ResultOrigin: ResultOwned, Detail: "reverse a list, slice, or array of strings in place", SignatureText: "sort.reverseStrings(xs list[string] | []string | [N]string)"},
			{Package: "sort", Name: "isSortedInts", Kind: CallSortIsSortedInts, ReturnType: ast.BoolType, ResultOrigin: ResultOwned, Detail: "return true if int sequence is sorted in non-decreasing order", SignatureText: "sort.isSortedInts(xs list[int] | []int | [N]int) bool"},
			{Package: "sort", Name: "isSortedFloats", Kind: CallSortIsSortedFloats, ReturnType: ast.BoolType, ResultOrigin: ResultOwned, Detail: "return true if float sequence is sorted in non-decreasing order", SignatureText: "sort.isSortedFloats(xs list[float] | []float | [N]float) bool"},
			{Package: "sort", Name: "isSortedStrings", Kind: CallSortIsSortedStrings, ReturnType: ast.BoolType, ResultOrigin: ResultOwned, Detail: "return true if string sequence is sorted in non-decreasing order", SignatureText: "sort.isSortedStrings(xs list[string] | []string | [N]string) bool"},
			{Package: "sort", Name: "searchInts", Kind: CallSortSearchInts, ReturnType: ast.IntType, ResultOrigin: ResultOwned, Detail: "binary search a sorted int sequence for the first index >= target", SignatureText: "sort.searchInts(xs list[int] | []int | [N]int, target int) int"},
			{Package: "sort", Name: "searchFloats", Kind: CallSortSearchFloats, ReturnType: ast.IntType, ResultOrigin: ResultOwned, Detail: "binary search a sorted float sequence for the first index >= target", SignatureText: "sort.searchFloats(xs list[float] | []float | [N]float, target float) int"},
			{Package: "sort", Name: "searchStrings", Kind: CallSortSearchStrings, ReturnType: ast.IntType, ResultOrigin: ResultOwned, Detail: "binary search a sorted string sequence for the first index >= target", SignatureText: "sort.searchStrings(xs list[string] | []string | [N]string, target string) int"},
			{Package: "sort", Name: "binarySearchInts", Kind: CallSortBinarySearchInts, ReturnType: &ast.TupleType{Types: []ast.Type{ast.IntType, ast.BoolType}}, ResultOrigin: ResultOwned, Detail: "binary search a sorted int sequence, returning (index, found)", SignatureText: "sort.binarySearchInts(xs list[int] | []int | [N]int, target int) (int, bool)"},
			{Package: "sort", Name: "binarySearchFloats", Kind: CallSortBinarySearchFloats, ReturnType: &ast.TupleType{Types: []ast.Type{ast.IntType, ast.BoolType}}, ResultOrigin: ResultOwned, Detail: "binary search a sorted float sequence, returning (index, found)", SignatureText: "sort.binarySearchFloats(xs list[float] | []float | [N]float, target float) (int, bool)"},
			{Package: "sort", Name: "binarySearchStrings", Kind: CallSortBinarySearchStrings, ReturnType: &ast.TupleType{Types: []ast.Type{ast.IntType, ast.BoolType}}, ResultOrigin: ResultOwned, Detail: "binary search a sorted string sequence, returning (index, found)", SignatureText: "sort.binarySearchStrings(xs list[string] | []string | [N]string, target string) (int, bool)"},
		},
	},
	{
		Name: "rand",
		Members: []Member{
			{Package: "rand", Name: "new", Kind: CallRandNew, Params: []Param{{Name: "seed", Type: ast.IntType}}, ReturnType: RandRngType, ResultOrigin: ResultFrameOwned, Detail: "create a deterministic PRNG seeded with seed"},
			{Package: "rand", Name: "nextInt", Kind: CallRandNextInt, Params: []Param{{Name: "rng", Type: RandRngType}}, ReturnType: ast.IntType, ResultOrigin: ResultOwned, Detail: "return a non-negative 63-bit pseudo-random int"},
			{Package: "rand", Name: "intn", Kind: CallRandIntn, Params: []Param{{Name: "rng", Type: RandRngType}, {Name: "n", Type: ast.IntType}}, ReturnType: ast.IntType, ResultOrigin: ResultOwned, Detail: "return an unbiased pseudo-random int in [0, n)"},
			{Package: "rand", Name: "intRange", Kind: CallRandIntRange, Params: []Param{{Name: "rng", Type: RandRngType}, {Name: "lo", Type: ast.IntType}, {Name: "hi", Type: ast.IntType}}, ReturnType: ast.IntType, ResultOrigin: ResultOwned, Detail: "return an unbiased pseudo-random int in [lo, hi)"},
			{Package: "rand", Name: "nextFloat", Kind: CallRandNextFloat, Params: []Param{{Name: "rng", Type: RandRngType}}, ReturnType: ast.FloatType, ResultOrigin: ResultOwned, Detail: "return a uniform pseudo-random float in [0.0, 1.0)"},
			{Package: "rand", Name: "shuffleInts", Kind: CallRandShuffleInts, StatementOnly: true, ResultOrigin: ResultOwned, Detail: "shuffle an int sequence in place using Fisher-Yates", SignatureText: "rand.shuffleInts(rng *rand.Rng, xs list[int] | []int | [N]int)"},
			{Package: "rand", Name: "shuffleFloats", Kind: CallRandShuffleFloats, StatementOnly: true, ResultOrigin: ResultOwned, Detail: "shuffle a float sequence in place using Fisher-Yates", SignatureText: "rand.shuffleFloats(rng *rand.Rng, xs list[float] | []float | [N]float)"},
			{Package: "rand", Name: "shuffleStrings", Kind: CallRandShuffleStrings, StatementOnly: true, ResultOrigin: ResultOwned, Detail: "shuffle a string sequence in place using Fisher-Yates", SignatureText: "rand.shuffleStrings(rng *rand.Rng, xs list[string] | []string | [N]string)"},
		},
	},
	{
		Name: "testing",
		Members: []Member{
			{Package: "testing", Name: "assertEq", Kind: CallTestingAssertEq, StatementOnly: true, ResultOrigin: ResultOwned, Detail: "assert that got == want, printing both values on failure", SignatureText: "testing.assertEq(got T, want T, msg string)"},
			{Package: "testing", Name: "assertNe", Kind: CallTestingAssertNe, StatementOnly: true, ResultOrigin: ResultOwned, Detail: "assert that got != unexpected, printing the value on failure", SignatureText: "testing.assertNe(got T, unexpected T, msg string)"},
			{Package: "testing", Name: "assertApprox", Kind: CallTestingAssertApprox, Params: []Param{{Name: "got", Type: ast.FloatType}, {Name: "want", Type: ast.FloatType}, {Name: "tol", Type: ast.FloatType}, {Name: "msg", Type: ast.StringType}}, StatementOnly: true, ResultOrigin: ResultOwned, Detail: "assert that |got - want| <= tol for finite floats"},
			{Package: "testing", Name: "assertTrue", Kind: CallTestingAssertTrue, Params: []Param{{Name: "cond", Type: ast.BoolType}, {Name: "msg", Type: ast.StringType}}, StatementOnly: true, ResultOrigin: ResultOwned, Detail: "assert that cond is true"},
			{Package: "testing", Name: "assertFalse", Kind: CallTestingAssertFalse, Params: []Param{{Name: "cond", Type: ast.BoolType}, {Name: "msg", Type: ast.StringType}}, StatementOnly: true, ResultOrigin: ResultOwned, Detail: "assert that cond is false"},
			{Package: "testing", Name: "assertNil", Kind: CallTestingAssertNil, Params: []Param{{Name: "err", Type: ast.ErrorType}, {Name: "msg", Type: ast.StringType}}, StatementOnly: true, ResultOrigin: ResultOwned, Detail: "assert that an error value is nil"},
			{Package: "testing", Name: "assertErr", Kind: CallTestingAssertErr, Params: []Param{{Name: "err", Type: ast.ErrorType}, {Name: "msg", Type: ast.StringType}}, StatementOnly: true, ResultOrigin: ResultOwned, Detail: "assert that an error value is non-nil"},
			{Package: "testing", Name: "assertContains", Kind: CallTestingAssertContains, Params: []Param{{Name: "haystack", Type: ast.StringType}, {Name: "needle", Type: ast.StringType}, {Name: "msg", Type: ast.StringType}}, StatementOnly: true, ResultOrigin: ResultOwned, Detail: "assert that haystack contains needle"},
		},
	},
	{
		Name: "net",
		Members: []Member{
			{Package: "net", Name: "listenTcp", Kind: CallNetListenTCP, Params: []Param{{Name: "host", Type: ast.StringType}, {Name: "port", Type: ast.IntType}}, ReturnType: &ast.TupleType{Types: []ast.Type{NetListenerType, ast.ErrorType}}, ResultOrigin: ResultFrameOwned, Detail: "bind and listen on a TCP address (port 0 chooses an ephemeral port)"},
			{Package: "net", Name: "listenerPort", Kind: CallNetListenerPort, Params: []Param{{Name: "ln", Type: NetListenerType}}, ReturnType: ast.IntType, ResultOrigin: ResultOwned, Detail: "return the bound TCP listener port"},
			{Package: "net", Name: "accept", Kind: CallNetAccept, Params: []Param{{Name: "ln", Type: NetListenerType}}, ReturnType: &ast.TupleType{Types: []ast.Type{NetConnType, ast.ErrorType}}, ResultOrigin: ResultFrameOwned, Detail: "accept an incoming TCP connection"},
			{Package: "net", Name: "closeListener", Kind: CallNetCloseListener, Params: []Param{{Name: "ln", Type: NetListenerType}}, StatementOnly: true, ResultOrigin: ResultOwned, Detail: "close a TCP listener"},
			{Package: "net", Name: "dialTcp", Kind: CallNetDialTCP, Params: []Param{{Name: "host", Type: ast.StringType}, {Name: "port", Type: ast.IntType}}, ReturnType: &ast.TupleType{Types: []ast.Type{NetConnType, ast.ErrorType}}, ResultOrigin: ResultFrameOwned, Detail: "connect to a remote TCP host and port"},
			{Package: "net", Name: "setTimeoutMillis", Kind: CallNetSetTimeoutMillis, Params: []Param{{Name: "conn", Type: NetConnType}, {Name: "millis", Type: ast.IntType}}, ReturnType: ast.ErrorType, ResultOrigin: ResultFrameOwned, Detail: "set read/write socket timeout in milliseconds on a TCP connection"},
			{Package: "net", Name: "write", Kind: CallNetWrite, Params: []Param{{Name: "conn", Type: NetConnType}, {Name: "data", Type: ByteListType}}, ReturnType: &ast.TupleType{Types: []ast.Type{ast.IntType, ast.ErrorType}}, ResultOrigin: ResultFrameOwned, Detail: "write all bytes in data to a TCP connection"},
			{Package: "net", Name: "writeString", Kind: CallNetWriteString, Params: []Param{{Name: "conn", Type: NetConnType}, {Name: "s", Type: ast.StringType}}, ReturnType: &ast.TupleType{Types: []ast.Type{ast.IntType, ast.ErrorType}}, ResultOrigin: ResultFrameOwned, Detail: "write a string to a TCP connection"},
			{Package: "net", Name: "read", Kind: CallNetRead, Params: []Param{{Name: "conn", Type: NetConnType}, {Name: "maxBytes", Type: ast.IntType}}, ReturnType: &ast.TupleType{Types: []ast.Type{ByteListType, ast.ErrorType}}, ResultOrigin: ResultFrameOwned, Detail: "read up to maxBytes bytes from a TCP connection"},
			{Package: "net", Name: "readString", Kind: CallNetReadString, Params: []Param{{Name: "conn", Type: NetConnType}, {Name: "maxBytes", Type: ast.IntType}}, ReturnType: &ast.TupleType{Types: []ast.Type{ast.StringType, ast.ErrorType}}, ResultOrigin: ResultFrameOwned, Detail: "read up to maxBytes bytes as a string from a TCP connection"},
			{Package: "net", Name: "close", Kind: CallNetClose, Params: []Param{{Name: "conn", Type: NetConnType}}, StatementOnly: true, ResultOrigin: ResultOwned, Detail: "close a TCP connection"},
			{Package: "net", Name: "bindUdp", Kind: CallNetBindUDP, Params: []Param{{Name: "host", Type: ast.StringType}, {Name: "port", Type: ast.IntType}}, ReturnType: &ast.TupleType{Types: []ast.Type{NetUdpConnType, ast.ErrorType}}, ResultOrigin: ResultFrameOwned, Detail: "bind a UDP socket (port 0 chooses an ephemeral port)"},
			{Package: "net", Name: "udpPort", Kind: CallNetUDPPort, Params: []Param{{Name: "sock", Type: NetUdpConnType}}, ReturnType: ast.IntType, ResultOrigin: ResultOwned, Detail: "return the bound local UDP port"},
			{Package: "net", Name: "udpSetTimeoutMillis", Kind: CallNetUDPSetTimeout, Params: []Param{{Name: "sock", Type: NetUdpConnType}, {Name: "millis", Type: ast.IntType}}, ReturnType: ast.ErrorType, ResultOrigin: ResultFrameOwned, Detail: "set read/write timeout in milliseconds on a UDP socket"},
			{Package: "net", Name: "udpSendTo", Kind: CallNetUDPSendTo, Params: []Param{{Name: "sock", Type: NetUdpConnType}, {Name: "host", Type: ast.StringType}, {Name: "port", Type: ast.IntType}, {Name: "data", Type: ByteListType}}, ReturnType: &ast.TupleType{Types: []ast.Type{ast.IntType, ast.ErrorType}}, ResultOrigin: ResultFrameOwned, Detail: "send a UDP datagram to host and port"},
			{Package: "net", Name: "udpRecv", Kind: CallNetUDPRecv, Params: []Param{{Name: "sock", Type: NetUdpConnType}, {Name: "maxBytes", Type: ast.IntType}}, ReturnType: &ast.TupleType{Types: []ast.Type{ByteListType, ast.ErrorType}}, ResultOrigin: ResultFrameOwned, Detail: "receive one UDP datagram up to maxBytes bytes"},
			{Package: "net", Name: "closeUdp", Kind: CallNetCloseUDP, Params: []Param{{Name: "sock", Type: NetUdpConnType}}, StatementOnly: true, ResultOrigin: ResultOwned, Detail: "close a UDP socket"},
			{Package: "net", Name: "httpGet", Kind: CallNetHTTPGet, Params: []Param{{Name: "url", Type: ast.StringType}}, ReturnType: &ast.TupleType{Types: []ast.Type{NetResponseType, ast.ErrorType}}, ResultOrigin: ResultFrameOwned, Detail: "perform an HTTP/1.1 GET request"},
			{Package: "net", Name: "httpPost", Kind: CallNetHTTPPost, Params: []Param{{Name: "url", Type: ast.StringType}, {Name: "contentType", Type: ast.StringType}, {Name: "body", Type: ast.StringType}}, ReturnType: &ast.TupleType{Types: []ast.Type{NetResponseType, ast.ErrorType}}, ResultOrigin: ResultFrameOwned, Detail: "perform an HTTP/1.1 POST request"},
			{Package: "net", Name: "httpRequest", Kind: CallNetHTTPRequest, Params: []Param{{Name: "method", Type: ast.StringType}, {Name: "url", Type: ast.StringType}, {Name: "headers", Type: NetHeadersMapType}, {Name: "body", Type: ast.StringType}}, ReturnType: &ast.TupleType{Types: []ast.Type{NetResponseType, ast.ErrorType}}, ResultOrigin: ResultFrameOwned, Detail: "perform an HTTP/1.1 request with custom method, headers, and body"},
			{Package: "net", Name: "responseStatus", Kind: CallNetResponseStatus, Params: []Param{{Name: "res", Type: NetResponseType}}, ReturnType: ast.IntType, ResultOrigin: ResultOwned, Detail: "return the HTTP status code of a response"},
			{Package: "net", Name: "responseBody", Kind: CallNetResponseBody, Params: []Param{{Name: "res", Type: NetResponseType}}, ReturnType: ast.StringType, ResultOrigin: ResultFrameOwned, Detail: "return the HTTP response body"},
			{Package: "net", Name: "responseHeader", Kind: CallNetResponseHeader, Params: []Param{{Name: "res", Type: NetResponseType}, {Name: "name", Type: ast.StringType}}, ReturnType: ast.StringType, ResultOrigin: ResultFrameOwned, Detail: "return an HTTP response header value by case-insensitive name"},
			{Package: "net", Name: "responseHeaders", Kind: CallNetResponseHeaders, Params: []Param{{Name: "res", Type: NetResponseType}}, ReturnType: NetHeadersMapType, ResultOrigin: ResultFrameOwned, Detail: "return a copy of all HTTP response headers keyed by lowercase name"},
		},
	},
}

var packageByName = func() map[string]Package {
	out := map[string]Package{}
	for _, pkg := range packages {
		out[pkg.Name] = pkg
	}
	return out
}()

var membersByPackage = func() map[string]map[string]Member {
	out := map[string]map[string]Member{}
	for _, pkg := range packages {
		members := map[string]Member{}
		for _, member := range pkg.Members {
			members[member.Name] = member
		}
		out[pkg.Name] = members
	}
	return out
}()

var legacyReplacements = map[string]Member{
	"readLine":  mustMember("io", "readLine"),
	"readInt":   mustMember("io", "readInt"),
	"readFloat": mustMember("io", "readFloat"),
	"readBool":  mustMember("io", "readBool"),
	"readFile":  mustMember("io", "readFile"),
	"writeFile": mustMember("io", "writeFile"),
	"readCsv":   mustMember("csv", "read"),
	"writeCsv":  mustMember("csv", "write"),
}

func Packages() []Package {
	out := append([]Package(nil), packages...)
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})
	return out
}

func LookupPackage(name string) (Package, bool) {
	pkg, ok := packageByName[name]
	return pkg, ok
}

func LookupMember(packageName string, memberName string) (Member, bool) {
	members, ok := membersByPackage[packageName]
	if !ok {
		return Member{}, false
	}
	member, ok := members[memberName]
	return member, ok
}

func LookupLegacy(name string) (Member, bool) {
	member, ok := legacyReplacements[name]
	return member, ok
}

func IsPackage(name string) bool {
	_, ok := packageByName[name]
	return ok
}

func mustMember(packageName string, memberName string) Member {
	member, ok := LookupMember(packageName, memberName)
	if !ok {
		panic("missing stdlib member " + packageName + "." + memberName)
	}
	return member
}
