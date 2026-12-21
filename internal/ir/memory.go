package ir

import (
	"fmt"
	"maps"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/token"
	semtypes "github.com/claudioscheer/trux/internal/types"
)

type ArenaKind string

const (
	ArenaNone        ArenaKind = "none"
	ArenaFrame       ArenaKind = "frame"
	ArenaResult      ArenaKind = "result"
	ArenaDestination ArenaKind = "destination"
	ArenaDurable     ArenaKind = "durable"
)

type LoopMemoryDecision struct {
	Pos       token.Position `json:"pos"`
	Allocates bool           `json:"allocates"`
	Rewinds   bool           `json:"rewinds"`
	Reason    string         `json:"reason"`
}

type LocalMemoryDecision struct {
	Pos    token.Position `json:"pos"`
	Name   string         `json:"name"`
	Arena  ArenaKind      `json:"arena"`
	Reason string         `json:"reason"`
}

type ReturnMemoryDecision struct {
	Pos          token.Position `json:"pos"`
	Index        int            `json:"index"`
	Arena        ArenaKind      `json:"arena"`
	DirectTarget bool           `json:"direct_target,omitempty"`
	Copy         bool           `json:"copy"`
	Reason       string         `json:"reason"`
}

type StoreMemoryDecision struct {
	Pos       token.Position `json:"pos"`
	Kind      string         `json:"kind"`
	Arena     ArenaKind      `json:"arena"`
	Copy      bool           `json:"copy"`
	Reason    string         `json:"reason"`
	KeyArena  ArenaKind      `json:"key_arena,omitempty"`
	KeyCopy   bool           `json:"key_copy,omitempty"`
	KeyReason string         `json:"key_reason,omitempty"`
}

type FuncMemoryPlan struct {
	FuncName           string                                 `json:"func"`
	Pos                token.Position                         `json:"pos"`
	NeedsFrame         bool                                   `json:"needs_frame"`
	DirectResultLocals map[string]bool                        `json:"direct_result_locals,omitempty"`
	Locals             []LocalMemoryDecision                  `json:"locals,omitempty"`
	Loops              []LoopMemoryDecision                   `json:"loops,omitempty"`
	Returns            []ReturnMemoryDecision                 `json:"returns,omitempty"`
	Stores             []StoreMemoryDecision                  `json:"stores,omitempty"`
	LoopByStmt         map[Stmt]LoopMemoryDecision            `json:"-"`
	ReturnByStmt       map[*ReturnStmt][]ReturnMemoryDecision `json:"-"`
	StoreByStmt        map[Stmt]StoreMemoryDecision           `json:"-"`
}

// AnalyzeMemory computes arena allocation, escape, copy, and loop-rewind
// decisions for every host function in program and attaches them to fn.Memory.
func AnalyzeMemory(program *Program) {
	if program == nil {
		return
	}
	for _, fn := range program.Functions {
		fn.Memory = analyzeFuncMemory(program, fn)
	}
}

func analyzeFuncMemory(program *Program, fn *Func) *FuncMemoryPlan {
	plan := &FuncMemoryPlan{
		FuncName:     fn.Name,
		Pos:          fn.Pos,
		NeedsFrame:   functionNeedsFrame(fn),
		LoopByStmt:   make(map[Stmt]LoopMemoryDecision),
		ReturnByStmt: make(map[*ReturnStmt][]ReturnMemoryDecision),
		StoreByStmt:  make(map[Stmt]StoreMemoryDecision),
	}
	plan.DirectResultLocals = findDirectResultLocals(program, fn)
	scratchKind := ArenaResult
	if plan.NeedsFrame {
		scratchKind = ArenaFrame
	}

	var walk func([]Stmt)
	walk = func(stmts []Stmt) {
		for _, stmt := range stmts {
			if stmt == nil {
				continue
			}
			switch s := stmt.(type) {
			case *LetStmt:
				if len(s.Bindings) <= 1 && s.Name != "" && s.Name != "_" && plan.DirectResultLocals[s.Name] {
					plan.Locals = append(plan.Locals, LocalMemoryDecision{
						Pos:    s.Pos,
						Name:   s.Name,
						Arena:  ArenaResult,
						Reason: "constructs return local directly in result arena",
					})
				}
			case *ForStmt:
				allocates := forLoopAllocates(s)
				var rewinds bool
				var reason string
				if !allocates {
					reason = "no frame allocations in loop body"
				} else if escapeReason := iterationPublishReason(program, s, map[*BlockLocal]bool{}); escapeReason != "" {
					reason = escapeReason
				} else {
					rewinds = true
					reason = "iteration allocations do not escape; rewinds frame arena each pass"
				}
				dec := LoopMemoryDecision{
					Pos:       s.Pos,
					Allocates: allocates,
					Rewinds:   rewinds,
					Reason:    reason,
				}
				plan.Loops = append(plan.Loops, dec)
				plan.LoopByStmt[s] = dec
				if s.Init != nil {
					walk([]Stmt{s.Init})
				}
				walk(s.Body)
				if s.Post != nil {
					walk([]Stmt{s.Post})
				}
			case *ForRangeStmt:
				allocates := forRangeLoopAllocates(s)
				var rewinds bool
				var reason string
				if !allocates {
					reason = "no frame allocations in loop body"
				} else if escapeReason := iterationRangePublishReason(program, s, map[*BlockLocal]bool{}); escapeReason != "" {
					reason = escapeReason
				} else {
					rewinds = true
					reason = "iteration allocations do not escape; rewinds frame arena each pass"
				}
				dec := LoopMemoryDecision{
					Pos:       s.Pos,
					Allocates: allocates,
					Rewinds:   rewinds,
					Reason:    reason,
				}
				plan.Loops = append(plan.Loops, dec)
				plan.LoopByStmt[s] = dec
				walk(s.Body)
			case *IfStmt:
				walk(s.Then)
				walk(s.Else)
			case *SwitchStmt:
				for _, sc := range s.Cases {
					walk(sc.Body)
				}
			case *DeferStmt:
				walk([]Stmt{s.Action})
			case *ReturnStmt:
				exprs := ReturnExprs(s)
				decs := make([]ReturnMemoryDecision, 0, len(exprs))
				for idx, val := range exprs {
					dec := decideReturnExpr(val, idx, s.Pos, scratchKind, plan.DirectResultLocals, len(exprs) == 1)
					decs = append(decs, dec)
					if IsDynamicType(val.Type()) {
						plan.Returns = append(plan.Returns, dec)
					}
				}
				plan.ReturnByStmt[s] = decs
			case *AppendStmt:
				dec := decideCollectionStore(s.Pos, "append", s.List, s.Value, nil, scratchKind)
				plan.StoreByStmt[s] = dec
				if dec.Copy || dec.Arena == ArenaDestination || dec.Arena == ArenaDurable {
					plan.Stores = append(plan.Stores, dec)
				}
			case *IndexAssignStmt:
				var keyExpr Expr
				if _, isMap := s.Target.Collection.Type().(*ast.MapType); isMap {
					keyExpr = s.Target.Index
				}
				dec := decideCollectionStore(s.Pos, "index_assign", s.Target.Collection, s.Value, keyExpr, scratchKind)
				plan.StoreByStmt[s] = dec
				if dec.Copy || dec.KeyCopy || dec.Arena == ArenaDestination || dec.Arena == ArenaDurable {
					plan.Stores = append(plan.Stores, dec)
				}
			case *FieldAssignStmt:
				dec := decideFieldStore(s.Pos, s.Target, s.Value, scratchKind)
				plan.StoreByStmt[s] = dec
				if dec.Copy || dec.Arena == ArenaDurable {
					plan.Stores = append(plan.Stores, dec)
				}
			case *DerefAssignStmt:
				dec := decideDerefStore(s.Pos, s.Target, s.Value, scratchKind)
				plan.StoreByStmt[s] = dec
				if dec.Copy || dec.Arena == ArenaDurable {
					plan.Stores = append(plan.Stores, dec)
				}
			}
		}
	}
	walk(fn.Body)
	return plan
}

// CompactFreshSlice returns the exact allocation for a constant view
// of a fresh zero-filled numeric slice. No existing alias can observe
// the unused prefix or suffix. Preserve evaluation of dynamic bounds and
// the ordinary bounds error for every invalid view.
func CompactFreshSlice(view *SliceExpr) *MakeExpr {
	fresh, ok := view.Collection.(*MakeExpr)
	if !ok {
		return nil
	}
	t, ok := fresh.Type().(*ast.SliceType)
	if !ok || !ast.IsNumericType(t.Elem) {
		return nil
	}
	bound := func(e Expr, fallback int64) int64 {
		if e == nil {
			return fallback
		}
		lit, ok := e.(*IntLiteral)
		if !ok {
			return -1
		}
		n, err := strconv.ParseInt(lit.Value, 10, 64)
		if err != nil {
			return -1
		}
		return n
	}
	size := bound(fresh.Len, -1)
	start, end := bound(view.Start, 0), bound(view.End, size)
	if size < 0 || size > 1<<30 || start < 0 || end < start || end > size {
		return nil
	}
	out := *fresh
	out.Len = &IntLiteral{Value: strconv.FormatInt(end-start, 10), Typ: ast.IntType}
	return &out
}

// CheckedFreshSlice permits pure bounds on a fixed-size allocation.
// The emitter must check the original range before allocating its length.
func CheckedFreshSlice(view *SliceExpr) bool {
	fresh, ok := view.Collection.(*MakeExpr)
	if !ok {
		return false
	}
	dynamic := false
	for _, bound := range []Expr{view.Start, view.End} {
		switch bound.(type) {
		case *IdentExpr:
			dynamic = true
		case nil, *IntLiteral:
		default:
			return false
		}
	}
	return dynamic && CompactFreshSlice(&SliceExpr{Collection: fresh}) != nil
}

func isZeroBound(e Expr) bool {
	n, ok := e.(*IntLiteral)
	return ok && n.Value == "0"
}

// A full slice view has exactly the backing storage of its source.
// Partial views can keep a much larger allocation live, so still copy those.
func directResultName(val Expr) string {
	if view, ok := val.(*SliceExpr); ok {
		id, named := view.Collection.(*IdentExpr)
		_, slice := view.Collection.Type().(*ast.SliceType)
		if !named || !slice || view.Start != nil && !isZeroBound(view.Start) {
			return ""
		}
		if view.End != nil {
			length, ok := view.End.(*LenExpr)
			if !ok {
				return ""
			}
			base, ok := length.Value.(*IdentExpr)
			if !ok || base.Name != id.Name || base.Local != id.Local {
				return ""
			}
		}
		return id.Name
	}
	if id, ok := val.(*IdentExpr); ok {
		return id.Name
	}
	return ""
}

func decideReturnExpr(val Expr, idx int, pos token.Position, scratchKind ArenaKind, directLocals map[string]bool, singleReturn bool) ReturnMemoryDecision {
	if !IsDynamicType(val.Type()) {
		return ReturnMemoryDecision{
			Pos:    pos,
			Index:  idx,
			Arena:  ArenaNone,
			Reason: "scalar return value",
		}
	}
	if AllocatesDirectlyInTargetArena(val) {
		return ReturnMemoryDecision{
			Pos:          pos,
			Index:        idx,
			Arena:        ArenaResult,
			DirectTarget: true,
			Copy:         false,
			Reason:       "constructs directly in result arena",
		}
	}
	if name := directResultName(val); directLocals[name] {
		return ReturnMemoryDecision{
			Pos:          pos,
			Index:        idx,
			Arena:        ArenaResult,
			DirectTarget: true,
			Copy:         false,
			Reason:       fmt.Sprintf("returns local %q constructed directly in result arena", name),
		}
	}
	if !NeedsReturnCopyOut(val) {
		return ReturnMemoryDecision{
			Pos:    pos,
			Index:  idx,
			Arena:  ArenaResult,
			Copy:   false,
			Reason: "returns borrowed or owned value without copying",
		}
	}
	if singleReturn {
		if _, isTuple := val.Type().(*ast.TupleType); isTuple {
			return ReturnMemoryDecision{
				Pos:    pos,
				Index:  idx,
				Arena:  ArenaResult,
				Copy:   false,
				Reason: "forwards tuple directly in result arena (element copies handled separately)",
			}
		}
	}
	return ReturnMemoryDecision{
		Pos:    pos,
		Index:  idx,
		Arena:  ArenaResult,
		Copy:   true,
		Reason: fmt.Sprintf("copies %s value from %s arena into result arena", val.Ownership(), scratchKind),
	}
}

func decideCollectionStore(pos token.Position, kind string, collection Expr, value Expr, mapKey Expr, scratchKind ArenaKind) StoreMemoryDecision {
	dec := StoreMemoryDecision{
		Pos:  pos,
		Kind: kind,
	}
	needsOut := collection.Ownership() == semtypes.OriginOwned || collection.Ownership() == semtypes.OriginShared
	_, isList := collection.Type().(*ast.ListType)
	_, isMap := collection.Type().(*ast.MapType)

	targetArena := scratchKind
	targetLabel := "frame arena"
	if needsOut {
		if isList {
			targetArena = ArenaDestination
			targetLabel = "destination list arena"
		} else if isMap {
			targetArena = ArenaDestination
			targetLabel = "destination map arena"
		} else {
			targetArena = ArenaDurable
			targetLabel = "durable arena"
		}
	}

	dec.Arena = targetArena
	if targetArena == scratchKind || !NeedsDurableCopy(value) {
		dec.Copy = false
		if !NeedsDurableCopy(value) {
			dec.Reason = "stores non-dynamic or static value without copying"
		} else {
			dec.Reason = fmt.Sprintf("stores value in %s", targetLabel)
		}
	} else if AllocatesDirectlyInTargetArena(value) {
		dec.Copy = false
		dec.Reason = fmt.Sprintf("constructs value directly in %s", targetLabel)
	} else {
		dec.Copy = true
		dec.Reason = fmt.Sprintf("copies value into %s to outlive current frame", targetLabel)
	}

	if mapKey != nil {
		dec.KeyArena = targetArena
		if targetArena == scratchKind || !NeedsDurableCopy(mapKey) {
			dec.KeyCopy = false
			dec.KeyReason = "stores map key without copying"
		} else if AllocatesDirectlyInTargetArena(mapKey) {
			dec.KeyCopy = false
			dec.KeyReason = fmt.Sprintf("constructs map key directly in %s", targetLabel)
		} else {
			dec.KeyCopy = true
			dec.KeyReason = fmt.Sprintf("copies map key into %s to outlive current frame", targetLabel)
		}
	}
	return dec
}

func decideFieldStore(pos token.Position, target Expr, value Expr, scratchKind ArenaKind) StoreMemoryDecision {
	arena := lvalueStoreArena(target, scratchKind)
	return finalizePointerStore(pos, "field_assign", arena, value, scratchKind)
}

func decideDerefStore(pos token.Position, target Expr, value Expr, scratchKind ArenaKind) StoreMemoryDecision {
	arena := scratchKind
	if target.Ownership() == semtypes.OriginOwned || target.Ownership() == semtypes.OriginShared {
		arena = ArenaDurable
	}
	return finalizePointerStore(pos, "deref_assign", arena, value, scratchKind)
}

func finalizePointerStore(pos token.Position, kind string, arena ArenaKind, value Expr, scratchKind ArenaKind) StoreMemoryDecision {
	dec := StoreMemoryDecision{
		Pos:   pos,
		Kind:  kind,
		Arena: arena,
	}
	if arena == scratchKind || !NeedsDurableCopy(value) {
		dec.Copy = false
		if !NeedsDurableCopy(value) {
			dec.Reason = "stores non-dynamic or static value without copying"
		} else {
			dec.Reason = fmt.Sprintf("stores value in %s arena", arena)
		}
		return dec
	}
	if AllocatesDirectlyInTargetArena(value) {
		dec.Copy = false
		dec.Reason = "constructs value directly in durable arena for caller pointer"
		return dec
	}
	dec.Copy = true
	dec.Reason = "copies value into durable arena for caller pointer"
	return dec
}

func lvalueStoreArena(expr Expr, scratchKind ArenaKind) ArenaKind {
	for {
		switch target := expr.(type) {
		case *FieldExpr:
			if _, ok := target.Object.Type().(*ast.PointerType); ok {
				if target.Object.Ownership() == semtypes.OriginOwned || target.Object.Ownership() == semtypes.OriginShared {
					return ArenaDurable
				}
				return scratchKind
			}
			expr = target.Object
		case *IndexExpr:
			if target.Collection.Ownership() == semtypes.OriginOwned || target.Collection.Ownership() == semtypes.OriginShared {
				return ArenaDurable
			}
			return scratchKind
		case *UnaryExpr:
			if target.Operator == "*" {
				if target.Operand.Ownership() == semtypes.OriginOwned || target.Operand.Ownership() == semtypes.OriginShared {
					return ArenaDurable
				}
				return scratchKind
			}
			if target.Ownership() == semtypes.OriginOwned || target.Ownership() == semtypes.OriginShared {
				return ArenaDurable
			}
			return scratchKind
		case *IdentExpr:
			// A by-value local or parameter struct lives in this call frame;
			// any return or durable store of it copies out at that boundary.
			return scratchKind
		default:
			if expr.Ownership() == semtypes.OriginOwned || expr.Ownership() == semtypes.OriginShared {
				return ArenaDurable
			}
			return scratchKind
		}
	}
}

func ReturnExprs(stmt *ReturnStmt) []Expr {
	if len(stmt.Values) > 0 {
		return stmt.Values
	}
	if stmt.Value != nil {
		return []Expr{stmt.Value}
	}
	return nil
}

func IsOpaqueRuntimeStructName(name string) bool {
	return name == "trux_sqlite_db" || name == "trux_sqlite_stmt" ||
		name == "trux_json_doc" || name == "trux_json_val" ||
		name == "trux_json_mut_doc" || name == "trux_json_mut_val" ||
		name == "trux_jwt_claims" ||
		name == "trux_net_conn" || name == "trux_net_listener" ||
		name == "trux_net_udp" || name == "trux_net_response"
}

func IsOpaqueRuntimePointer(typ ast.Type) bool {
	ptr, ok := typ.(*ast.PointerType)
	if !ok {
		return false
	}
	st, ok := ptr.Elem.(*ast.StructType)
	return ok && IsOpaqueRuntimeStructName(st.TargetName())
}

func IsStringBuilderPointer(typ ast.Type) bool {
	ptr, ok := typ.(*ast.PointerType)
	if !ok {
		return false
	}
	st, ok := ptr.Elem.(*ast.StructType)
	return ok && st.TargetName() == "trux_string_builder"
}

func IsRandRngPointer(typ ast.Type) bool {
	ptr, ok := typ.(*ast.PointerType)
	if !ok {
		return false
	}
	st, ok := ptr.Elem.(*ast.StructType)
	return ok && st.TargetName() == "trux_rand_rng"
}

func IsCollectionType(typ ast.Type) bool {
	switch typ.(type) {
	case *ast.ArrayType, *ast.SliceType, *ast.ListType:
		return true
	default:
		return false
	}
}

func IsDynamicType(typ ast.Type) bool {
	if tuple, ok := typ.(*ast.TupleType); ok {
		for _, elem := range tuple.Types {
			if IsDynamicType(elem) {
				return true
			}
		}
		return false
	}
	switch typ.(type) {
	case *ast.StructType, *ast.PointerType, *ast.MapType:
		return true
	}
	return ast.TypeEqual(typ, ast.StringType) || ast.TypeEqual(typ, ast.ErrorType) || IsCollectionType(typ)
}

func ExprSafeForDirectTarget(expr Expr) bool {
	if expr == nil {
		return true
	}
	if !IsDynamicType(expr.Type()) {
		return true
	}
	switch expr.(type) {
	case *StringLiteral, *NilLiteral:
		return true
	}
	return AllocatesDirectlyInTargetArena(expr)
}

func AllocatesDirectlyInTargetArena(expr Expr) bool {
	switch expr := expr.(type) {
	case *SliceExpr:
		// The emitter uses the selected arena for the backing allocation.
		// An alias of an existing local still needs the normal copy.
		_, fresh := expr.Collection.(*MakeExpr)
		_, slice := expr.Collection.Type().(*ast.SliceType)
		return fresh && slice && ((expr.Start == nil || isZeroBound(expr.Start)) && expr.End == nil || CompactFreshSlice(expr) != nil || CheckedFreshSlice(expr))
	case *CloneExpr, *MakeExpr, *NewExpr, *ReadLineExpr, *EnvExpr,
		*CreateDirExpr, *RemoveExpr, *WriteFileExpr, *WriteCSVExpr, *WritePPMExpr,
		*ReadFileExpr, *ReadDirExpr, *ReadCSVExpr, *ReadPPMExpr:
		return true
	case *StringsCallExpr:
		switch expr.Kind {
		case semtypes.StringsCallBuilder, semtypes.StringsCallBuild,
			semtypes.StringsCallSplit, semtypes.StringsCallJoin,
			semtypes.StringsCallTrim, semtypes.StringsCallTrimLeft, semtypes.StringsCallTrimRight,
			semtypes.StringsCallTrimChars, semtypes.StringsCallTrimPrefix, semtypes.StringsCallTrimSuffix,
			semtypes.StringsCallReplace, semtypes.StringsCallReplaceAll,
			semtypes.StringsCallToLower, semtypes.StringsCallToUpper, semtypes.StringsCallRepeat:
			return true
		}
		return false
	case *FFICallExpr, *StrconvCallExpr:
		return true
	case *FmtCallExpr:
		return expr.Kind == semtypes.FmtCallSprintf
	case *OSCallExpr:
		return expr.Kind != semtypes.OSCallExit
	case *BytesCallExpr:
		return bytesAllocatesInTarget(expr.Kind)
	case *SortCallExpr:
		return false
	case *RandCallExpr:
		return expr.Kind == semtypes.RandCallNew
	case *TestingCallExpr:
		return false
	case *NetCallExpr:
		return netAllocatesInTarget(expr.Kind)
	case *BinaryExpr:
		return expr.Operator == "+" && ast.TypeEqual(expr.Type(), ast.StringType)
	case *ErrorsNewExpr:
		return ExprSafeForDirectTarget(expr.Message)
	case *ArrayLiteral:
		for _, elem := range expr.Elements {
			if !ExprSafeForDirectTarget(elem) {
				return false
			}
		}
		return true
	case *ListLiteral:
		for _, elem := range expr.Elements {
			if !ExprSafeForDirectTarget(elem) {
				return false
			}
		}
		return true
	case *MapLiteral:
		for _, entry := range expr.Entries {
			if !ExprSafeForDirectTarget(entry.Key) || !ExprSafeForDirectTarget(entry.Value) {
				return false
			}
		}
		return true
	case *StructLiteral:
		for _, f := range expr.Fields {
			if !ExprSafeForDirectTarget(f.Value) {
				return false
			}
		}
		return true
	case *ConvertExpr:
		return exprNeedsFrame(expr.Value)
	case *UnaryExpr:
		if expr.Operator == "&" {
			if lit, ok := expr.Operand.(*StructLiteral); ok {
				return AllocatesDirectlyInTargetArena(lit)
			}
		}
		return false
	case *KeysExpr:
		return !IsDynamicType(expr.MapType.Key)
	case *ValuesExpr:
		return !IsDynamicType(expr.MapType.Value)
	default:
		return false
	}
}

func NeedsReturnCopyOut(expr Expr) bool {
	if !IsDynamicType(expr.Type()) {
		return false
	}
	switch expr.Ownership() {
	case semtypes.OriginFrameOwned, semtypes.OriginScratch, semtypes.OriginShared, semtypes.OriginUnknown:
		return true
	default:
		return false
	}
}

func NeedsDurableCopy(expr Expr) bool {
	if !IsDynamicType(expr.Type()) || IsOpaqueRuntimePointer(expr.Type()) {
		return false
	}
	switch expr.(type) {
	case *StringLiteral, *NilLiteral:
		return false
	default:
		return true
	}
}

func findProgramFunc(program *Program, name string) *Func {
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

func typeContainsPointer(program *Program, typ ast.Type, visited map[string]bool) bool {
	switch t := typ.(type) {
	case *ast.PointerType:
		return !IsStringBuilderPointer(t) && !IsOpaqueRuntimePointer(t)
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

func typeCanStoreDynamicInCollectionArena(program *Program, typ ast.Type, visited map[string]bool) bool {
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
		if IsStringBuilderPointer(t) || IsOpaqueRuntimePointer(t) {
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

func typeHasDynamicData(program *Program, typ ast.Type) bool {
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
	return IsDynamicType(typ)
}

func hasMutableDynamicInterior(program *Program, typ ast.Type) bool {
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
		if IsStringBuilderPointer(t) {
			return false
		}
		if IsOpaqueRuntimePointer(t) {
			return true
		}
		return typeHasDynamicData(program, t.Elem)
	case *ast.StructType:
		return typeHasDynamicData(program, t)
	default:
		return true
	}
}

func findDirectResultLocals(program *Program, fn *Func) map[string]bool {
	if fn == nil || !IsDynamicType(fn.ReturnType) {
		return nil
	}
	params := make(map[string]bool, len(fn.Params))
	for _, p := range fn.Params {
		params[p.Name] = true
	}
	declCounts := make(map[string]int)
	var countDecls func([]Stmt)
	countDecls = func(stmts []Stmt) {
		for _, stmt := range stmts {
			switch s := stmt.(type) {
			case *LetStmt:
				if len(s.Bindings) > 1 {
					for _, b := range s.Bindings {
						if b.Name != "_" {
							declCounts[b.Name]++
						}
					}
				} else if s.Name != "_" {
					declCounts[s.Name]++
				}
			case *IfStmt:
				countDecls(s.Then)
				countDecls(s.Else)
			case *SwitchStmt:
				for _, sc := range s.Cases {
					countDecls(sc.Body)
				}
			case *ForStmt:
				if s.Init != nil {
					countDecls([]Stmt{s.Init})
				}
				countDecls(s.Body)
				if s.Post != nil {
					countDecls([]Stmt{s.Post})
				}
			case *ForRangeStmt:
				for _, b := range s.Bindings {
					if b.Name != "_" {
						declCounts[b.Name]++
					}
				}
				countDecls(s.Body)
			}
		}
	}
	countDecls(fn.Body)

	var result map[string]bool
	for i, stmt := range fn.Body {
		letStmt, ok := stmt.(*LetStmt)
		if !ok || len(letStmt.Bindings) > 1 || letStmt.Name == "" || letStmt.Name == "_" {
			continue
		}
		if params[letStmt.Name] || declCounts[letStmt.Name] != 1 {
			continue
		}
		if letStmt.Local != nil && letStmt.Local.AddressTaken {
			continue
		}
		if !IsDynamicType(letStmt.Type) || hasMutableDynamicInterior(program, letStmt.Type) {
			continue
		}
		if !AllocatesDirectlyInTargetArena(letStmt.Value) {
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

func localEligibleForResultArena(name string, rest []Stmt) bool {
	returnsSeen := 0
	ok := true
	var walk func([]Stmt)
	walk = func(stmts []Stmt) {
		for _, stmt := range stmts {
			if !ok || stmt == nil {
				return
			}
			switch s := stmt.(type) {
			case *AssignStmt:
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
			case *ReturnStmt:
				returnsSeen++
				matches := 0
				for _, val := range ReturnExprs(s) {
					if directResultName(val) == name {
						matches++
					}
				}
				if matches != 1 {
					ok = false
					return
				}
			case *IfStmt:
				walk(s.Then)
				walk(s.Else)
			case *SwitchStmt:
				for _, sc := range s.Cases {
					walk(sc.Body)
				}
			case *ForStmt:
				if s.Init != nil {
					walk([]Stmt{s.Init})
				}
				walk(s.Body)
				if s.Post != nil {
					walk([]Stmt{s.Post})
				}
			case *ForRangeStmt:
				walk(s.Body)
			case *DeferStmt:
				// Conservative: if a function uses defer, keep direct-result
				// locals in the frame so defers cannot observe released data.
				ok = false
				return
			}
		}
	}
	walk(rest)
	return ok && returnsSeen > 0
}

func functionNeedsFrame(fn *Func) bool {
	return stmtsNeedFrame(fn.Body)
}

func stmtsNeedFrame(stmts []Stmt) bool {
	for _, stmt := range stmts {
		if stmt != nil && stmtNeedsFrame(stmt) {
			return true
		}
	}
	return false
}

func stmtNeedsFrame(stmt Stmt) bool {
	switch stmt := stmt.(type) {
	case *LetStmt:
		for _, binding := range stmt.Bindings {
			if binding.Local != nil && binding.Local.AddressTaken {
				return true
			}
		}
		return exprNeedsFrame(stmt.Value)
	case *ReturnStmt:
		for _, val := range ReturnExprs(stmt) {
			if exprNeedsFrame(val) {
				return true
			}
		}
		return false
	case *AssignStmt:
		if stmt.Operator == "+" && ast.TypeEqual(stmt.Value.Type(), ast.StringType) {
			return true
		}
		return exprNeedsFrame(stmt.Value)
	case *IndexAssignStmt, *AppendStmt:
		return true
	case *FieldAssignStmt:
		if stmt.Operator == "+" && ast.TypeEqual(stmt.Value.Type(), ast.StringType) {
			return true
		}
		return exprNeedsFrame(stmt.Target) || exprNeedsFrame(stmt.Value)
	case *DerefAssignStmt:
		if stmt.Operator == "+" && ast.TypeEqual(stmt.Value.Type(), ast.StringType) {
			return true
		}
		return exprNeedsFrame(stmt.Target) || exprNeedsFrame(stmt.Value)
	case *DeleteStmt:
		return exprNeedsFrame(stmt.Map) || exprNeedsFrame(stmt.Key)
	case *ReserveStmt:
		return exprNeedsFrame(stmt.List) || exprNeedsFrame(stmt.Capacity)
	case *IfStmt:
		return exprNeedsFrame(stmt.Condition) || stmtsNeedFrame(stmt.Then) || stmtsNeedFrame(stmt.Else)
	case *SwitchStmt:
		if exprNeedsFrame(stmt.Value) {
			return true
		}
		for _, sc := range stmt.Cases {
			for _, v := range sc.Values {
				if exprNeedsFrame(v) {
					return true
				}
			}
			if stmtsNeedFrame(sc.Body) {
				return true
			}
		}
		return false
	case *ForStmt:
		return stmtNeedsFrame(stmt.Init) || exprNeedsFrame(stmt.Condition) || stmtsNeedFrame(stmt.Body) || stmtNeedsFrame(stmt.Post)
	case *ForRangeStmt:
		if _, isMap := stmt.Iterable.Type().(*ast.MapType); isMap {
			return true
		}
		for _, b := range stmt.Bindings {
			if b.Local != nil && b.Local.AddressTaken {
				return true
			}
		}
		return exprNeedsFrame(stmt.Iterable) || stmtsNeedFrame(stmt.Body)
	case *BreakStmt, *ContinueStmt, *GPUSyncStmt, *GPUStreamStmt:
		return false
	case *DeferStmt:
		return true
	case *PrintStmt:
		for _, arg := range stmt.Args {
			if exprNeedsFrame(arg) {
				return true
			}
		}
		return false
	case *AssertStmt:
		return exprNeedsFrame(stmt.Condition) || exprNeedsFrame(stmt.Message)
	case *WriteFileStmt:
		return exprNeedsFrame(stmt.Path) || exprNeedsFrame(stmt.Contents)
	case *WriteCSVStmt:
		return exprNeedsFrame(stmt.Path) || exprNeedsFrame(stmt.Cells) || exprNeedsFrame(stmt.Columns)
	case *WritePPMStmt:
		return exprNeedsFrame(stmt.Path) || exprNeedsFrame(stmt.Pixels) || exprNeedsFrame(stmt.Width) || exprNeedsFrame(stmt.Height)
	case *GPUCopyStmt:
		return exprNeedsFrame(stmt.First) || exprNeedsFrame(stmt.Second)
	case *GPUFreeStmt:
		return exprNeedsFrame(stmt.Buffer)
	case *GPULaunchStmt:
		return true
	case *TimeSleepStmt:
		return exprNeedsFrame(stmt.Millis)
	case *HTTPServeStmt, *HTTPListenStmt, *HTTPRouteStmt, *HTTPUseStmt, *HTTPNotFoundStmt:
		return true
	case *HTTPRespondStmt:
		return exprNeedsFrame(stmt.Request) || exprNeedsFrame(stmt.Status) || exprNeedsFrame(stmt.ContentType) || exprNeedsFrame(stmt.Body)
	case *HTTPTextStmt:
		return exprNeedsFrame(stmt.Request) || exprNeedsFrame(stmt.Status) || exprNeedsFrame(stmt.Body)
	case *HTTPJSONStmt:
		return exprNeedsFrame(stmt.Request) || exprNeedsFrame(stmt.Status) || exprNeedsFrame(stmt.Body)
	case *HTTPStatusStmt:
		return exprNeedsFrame(stmt.Request) || exprNeedsFrame(stmt.Status)
	case *HTTPSetStmt:
		return exprNeedsFrame(stmt.Request) || exprNeedsFrame(stmt.Key) || exprNeedsFrame(stmt.Val)
	case *HTTPSetHeaderStmt:
		return exprNeedsFrame(stmt.Request) || exprNeedsFrame(stmt.Name) || exprNeedsFrame(stmt.Val)
	case *ExprStmt:
		return exprNeedsFrame(stmt.Expr)
	default:
		return true
	}
}

func exprNeedsFrame(expr Expr) bool {
	if expr == nil {
		return false
	}
	switch expr := expr.(type) {
	case *IdentExpr, *IntLiteral, *FloatLiteral, *StringLiteral, *BoolLiteral, *NilLiteral, *GPUCoordExpr, *GPUElapsedExpr, *GPUCopyCountExpr, *FunctionRef, *TimeNowExpr:
		return false
	case *ReadIntExpr, *ReadFloatExpr, *ReadBoolExpr:
		return true
	case *TensorExpr:
		for _, arg := range expr.Args {
			if exprNeedsFrame(arg) {
				return true
			}
		}
		return false
	case *GPUViewExpr:
		return exprNeedsFrame(expr.Buffer) || exprNeedsFrame(expr.Start) || exprNeedsFrame(expr.End)
	case *GPUReduceExpr:
		return exprNeedsFrame(expr.Buffer)
	case *ImageDimensionExpr:
		return exprNeedsFrame(expr.Path)
	case *PathQueryExpr:
		return exprNeedsFrame(expr.Path)
	case *ArrayLiteral, *ListLiteral, *StructLiteral, *MapLiteral, *NewExpr, *KeysExpr, *ValuesExpr, *MakeExpr, *CloneExpr, *ReadLineExpr, *ReadFileExpr, *ReadCSVExpr, *ReadPPMExpr, *HTTPRequestStringExpr, *GPUAllocExpr, *GPUFromExpr, *CreateDirExpr, *RemoveExpr, *ReadDirExpr, *EnvExpr:
		return true
	case *FieldExpr:
		return exprNeedsFrame(expr.Object)
	case *MapLookupExpr:
		return exprNeedsFrame(expr.Map) || exprNeedsFrame(expr.Key)
	case *CallExpr:
		if IsDynamicType(expr.Type()) {
			return true
		}
		for _, arg := range expr.Args {
			if exprNeedsFrame(arg) {
				return true
			}
		}
		return false
	case *MathCallExpr:
		return exprNeedsFrame(expr.Arg)
	case *SQLiteCallExpr:
		if IsDynamicType(expr.Type()) {
			return true
		}
		for _, arg := range expr.Args {
			if exprNeedsFrame(arg) {
				return true
			}
		}
		return false
	case *JSONCallExpr:
		if IsDynamicType(expr.Type()) {
			return true
		}
		for _, arg := range expr.Args {
			if exprNeedsFrame(arg) {
				return true
			}
		}
		return false
	case *JWTCallExpr:
		if IsDynamicType(expr.Type()) {
			return true
		}
		for _, arg := range expr.Args {
			if exprNeedsFrame(arg) {
				return true
			}
		}
		return false
	case *StringsCallExpr:
		if IsDynamicType(expr.Type()) {
			return true
		}
		for _, arg := range expr.Args {
			if exprNeedsFrame(arg) {
				return true
			}
		}
		return false
	case *FFICallExpr, *StrconvCallExpr:
		return true
	case *FmtCallExpr:
		return true
	case *OSCallExpr:
		return expr.Kind != semtypes.OSCallExit
	case *BytesCallExpr:
		if bytesAllocatesInTarget(expr.Kind) {
			return true
		}
		for _, arg := range expr.Args {
			if exprNeedsFrame(arg) {
				return true
			}
		}
		return false
	case *SortCallExpr:
		for _, arg := range expr.Args {
			if exprNeedsFrame(arg) {
				return true
			}
		}
		return false
	case *RandCallExpr:
		if expr.Kind == semtypes.RandCallNew {
			return true
		}
		for _, arg := range expr.Args {
			if exprNeedsFrame(arg) {
				return true
			}
		}
		return false
	case *TestingCallExpr:
		return true
	case *NetCallExpr:
		if netAllocatesInTarget(expr.Kind) {
			return true
		}
		for _, arg := range expr.Args {
			if exprNeedsFrame(arg) {
				return true
			}
		}
		return false
	case *BinaryExpr:
		if expr.Operator == "+" && ast.TypeEqual(expr.Type(), ast.StringType) {
			return true
		}
		return exprNeedsFrame(expr.Left) || exprNeedsFrame(expr.Right)
	case *ConvertExpr:
		return exprNeedsFrame(expr.Value)
	case *UnaryExpr:
		if expr.Operator == "&" {
			return true
		}
		return exprNeedsFrame(expr.Operand)
	case *LenExpr:
		return exprNeedsFrame(expr.Value)
	case *CapExpr:
		return exprNeedsFrame(expr.Value)
	case *ListRemoveExpr:
		return exprNeedsFrame(expr.List) || exprNeedsFrame(expr.Index)
	case *PopExpr:
		return exprNeedsFrame(expr.List)
	case *IndexExpr:
		return exprNeedsFrame(expr.Collection) || exprNeedsFrame(expr.Index)
	case *SliceExpr:
		return exprNeedsFrame(expr.Collection) || exprNeedsFrame(expr.Start) || exprNeedsFrame(expr.End)
	default:
		return true
	}
}

func forLoopAllocates(stmt *ForStmt) bool {
	return exprNeedsFrame(stmt.Condition) || stmtsAllocateInLoop(stmt.Body) || stmtAllocatesInLoop(stmt.Post)
}

func forRangeLoopAllocates(stmt *ForRangeStmt) bool {
	for _, b := range stmt.Bindings {
		if b.Local != nil && b.Local.AddressTaken {
			return true
		}
	}
	return stmtsAllocateInLoop(stmt.Body)
}

func stmtsAllocateInLoop(stmts []Stmt) bool {
	for _, stmt := range stmts {
		if stmt != nil && stmtAllocatesInLoop(stmt) {
			return true
		}
	}
	return false
}

func stmtAllocatesInLoop(stmt Stmt) bool {
	if stmt == nil {
		return false
	}
	switch stmt := stmt.(type) {
	case *AppendStmt:
		return exprNeedsFrame(stmt.Value) || exprNeedsFrame(stmt.List)
	case *IndexAssignStmt:
		if stmt.Operator == "+" && ast.TypeEqual(stmt.Value.Type(), ast.StringType) {
			return true
		}
		return exprNeedsFrame(stmt.Value) || exprNeedsFrame(stmt.Target.Collection) || exprNeedsFrame(stmt.Target.Index)
	case *ForStmt:
		return stmtAllocatesInLoop(stmt.Init) || forLoopAllocates(stmt)
	case *ForRangeStmt:
		if _, isMap := stmt.Iterable.Type().(*ast.MapType); isMap {
			return true
		}
		return exprNeedsFrame(stmt.Iterable) || forRangeLoopAllocates(stmt)
	default:
		return stmtNeedsFrame(stmt)
	}
}

func iterationPublishReason(program *Program, stmt *ForStmt, tainted map[*BlockLocal]bool) string {
	declared := map[*BlockLocal]bool{}
	if reason := exprPublishReason(program, stmt.Condition, declared, tainted); reason != "" {
		return reason
	}
	if reason := stmtsPublishReason(program, stmt.Body, declared, tainted); reason != "" {
		return reason
	}
	if stmt.Post != nil {
		if reason := stmtPublishReason(program, stmt.Post, declared, tainted); reason != "" {
			return reason
		}
	}
	return ""
}

func iterationRangePublishReason(program *Program, stmt *ForRangeStmt, tainted map[*BlockLocal]bool) string {
	declared := map[*BlockLocal]bool{}
	iterRefs := valueReferencesFrame(program, stmt.Iterable, tainted)
	for _, b := range stmt.Bindings {
		if b.Local != nil {
			declared[b.Local] = true
			if iterRefs && (b.Type == nil || IsDynamicType(b.Type)) {
				tainted[b.Local] = true
			}
		}
	}
	return stmtsPublishReason(program, stmt.Body, declared, tainted)
}

func stmtsPublishReason(program *Program, stmts []Stmt, declared map[*BlockLocal]bool, tainted map[*BlockLocal]bool) string {
	for _, stmt := range stmts {
		if stmt == nil {
			continue
		}
		if reason := stmtPublishReason(program, stmt, declared, tainted); reason != "" {
			return reason
		}
	}
	return ""
}

func localStructFieldRoot(expr Expr) (*BlockLocal, bool) {
	for {
		switch target := expr.(type) {
		case *FieldExpr:
			if _, isPtr := target.Object.Type().(*ast.PointerType); isPtr {
				return nil, false
			}
			expr = target.Object
		case *IdentExpr:
			return target.Local, target.Local != nil && !target.Local.AddressTaken
		default:
			return nil, false
		}
	}
}

func stmtPublishReason(program *Program, stmt Stmt, declared map[*BlockLocal]bool, tainted map[*BlockLocal]bool) string {
	switch stmt := stmt.(type) {
	case *LetStmt:
		if reason := exprPublishReason(program, stmt.Value, declared, tainted); reason != "" {
			return reason
		}
		refs := valueReferencesFrame(program, stmt.Value, tainted)
		for _, binding := range stmt.Bindings {
			if binding.Local != nil {
				declared[binding.Local] = true
				if refs && (binding.Type == nil || IsDynamicType(binding.Type)) {
					tainted[binding.Local] = true
				}
			}
		}
		return ""
	case *AssignStmt:
		if reason := exprPublishReason(program, stmt.Value, declared, tainted); reason != "" {
			return reason
		}
		refs := valueReferencesFrame(program, stmt.Value, tainted) || (stmt.Operator == "+" && ast.TypeEqual(stmt.Value.Type(), ast.StringType))
		tuple, isTuple := stmt.Value.Type().(*ast.TupleType)
		for i, target := range stmt.Targets {
			if target.Name == "_" {
				continue
			}
			targetRefs := refs
			if isTuple && i < len(tuple.Types) && !IsDynamicType(tuple.Types[i]) {
				targetRefs = false
			}
			if !declared[target.Local] {
				if targetRefs {
					return fmt.Sprintf("assigns frame-backed value to outer variable %q", target.Name)
				}
				continue
			}
			if targetRefs {
				tainted[target.Local] = true
			} else {
				delete(tainted, target.Local)
			}
		}
		return ""
	case *AppendStmt:
		if reason := exprPublishReason(program, stmt.List, declared, tainted); reason != "" {
			return reason
		}
		if reason := exprPublishReason(program, stmt.Value, declared, tainted); reason != "" {
			return reason
		}
		if valueReferencesFrame(program, stmt.Value, tainted) {
			return "appends frame-backed value to list"
		}
		return ""
	case *IndexAssignStmt:
		if reason := exprPublishReason(program, stmt.Target.Collection, declared, tainted); reason != "" {
			return reason
		}
		if reason := exprPublishReason(program, stmt.Target.Index, declared, tainted); reason != "" {
			return reason
		}
		if reason := exprPublishReason(program, stmt.Value, declared, tainted); reason != "" {
			return reason
		}
		if _, isMap := stmt.Target.Collection.Type().(*ast.MapType); isMap && valueReferencesFrame(program, stmt.Target.Index, tainted) {
			return "stores frame-backed map key"
		}
		if valueReferencesFrame(program, stmt.Value, tainted) || (stmt.Operator == "+" && ast.TypeEqual(stmt.Value.Type(), ast.StringType)) {
			return "stores frame-backed value into collection element"
		}
		return ""
	case *FieldAssignStmt:
		if reason := exprPublishReason(program, stmt.Target, declared, tainted); reason != "" {
			return reason
		}
		if reason := exprPublishReason(program, stmt.Value, declared, tainted); reason != "" {
			return reason
		}
		if !valueReferencesFrame(program, stmt.Value, tainted) && !(stmt.Operator == "+" && ast.TypeEqual(stmt.Value.Type(), ast.StringType)) {
			return ""
		}
		if local, ok := localStructFieldRoot(stmt.Target); ok && declared[local] {
			tainted[local] = true
			return ""
		}
		return "stores frame-backed value into outer struct field"
	case *DerefAssignStmt:
		if reason := exprPublishReason(program, stmt.Target, declared, tainted); reason != "" {
			return reason
		}
		if reason := exprPublishReason(program, stmt.Value, declared, tainted); reason != "" {
			return reason
		}
		if valueReferencesFrame(program, stmt.Value, tainted) || (stmt.Operator == "+" && ast.TypeEqual(stmt.Value.Type(), ast.StringType)) {
			return "stores frame-backed value through pointer"
		}
		return ""
	case *DeleteStmt:
		if reason := exprPublishReason(program, stmt.Map, declared, tainted); reason != "" {
			return reason
		}
		return exprPublishReason(program, stmt.Key, declared, tainted)
	case *ReserveStmt:
		if reason := exprPublishReason(program, stmt.List, declared, tainted); reason != "" {
			return reason
		}
		return exprPublishReason(program, stmt.Capacity, declared, tainted)
	case *DeferStmt:
		return "loop registers deferred cleanup in the function frame"
	case *IfStmt:
		if reason := exprPublishReason(program, stmt.Condition, declared, tainted); reason != "" {
			return reason
		}
		thenDeclared := maps.Clone(declared)
		thenTainted := maps.Clone(tainted)
		if reason := stmtsPublishReason(program, stmt.Then, thenDeclared, thenTainted); reason != "" {
			return reason
		}
		elseDeclared := maps.Clone(declared)
		elseTainted := maps.Clone(tainted)
		if reason := stmtsPublishReason(program, stmt.Else, elseDeclared, elseTainted); reason != "" {
			return reason
		}
		for local := range declared {
			if thenTainted[local] || elseTainted[local] {
				tainted[local] = true
			} else {
				delete(tainted, local)
			}
		}
		return ""
	case *SwitchStmt:
		if reason := exprPublishReason(program, stmt.Value, declared, tainted); reason != "" {
			return reason
		}
		merged := map[*BlockLocal]bool{}
		for _, sc := range stmt.Cases {
			for _, v := range sc.Values {
				if reason := exprPublishReason(program, v, declared, tainted); reason != "" {
					return reason
				}
			}
			branchDeclared := maps.Clone(declared)
			branchTainted := maps.Clone(tainted)
			if reason := stmtsPublishReason(program, sc.Body, branchDeclared, branchTainted); reason != "" {
				return reason
			}
			for local := range declared {
				if branchTainted[local] {
					merged[local] = true
				}
			}
		}
		for local := range declared {
			if merged[local] {
				tainted[local] = true
			} else {
				delete(tainted, local)
			}
		}
		return ""
	case *ForStmt:
		if stmt.Init != nil {
			if reason := stmtPublishReason(program, stmt.Init, declared, tainted); reason != "" {
				return reason
			}
		}
		return iterationPublishReason(program, stmt, maps.Clone(tainted))
	case *ForRangeStmt:
		if reason := exprPublishReason(program, stmt.Iterable, declared, tainted); reason != "" {
			return reason
		}
		return iterationRangePublishReason(program, stmt, maps.Clone(tainted))
	case *ReturnStmt:
		for _, val := range ReturnExprs(stmt) {
			if reason := exprPublishReason(program, val, declared, tainted); reason != "" {
				return reason
			}
		}
		return ""
	case *PrintStmt:
		for _, arg := range stmt.Args {
			if reason := exprPublishReason(program, arg, declared, tainted); reason != "" {
				return reason
			}
		}
		return ""
	case *AssertStmt:
		if reason := exprPublishReason(program, stmt.Condition, declared, tainted); reason != "" {
			return reason
		}
		return exprPublishReason(program, stmt.Message, declared, tainted)
	case *ExprStmt:
		return exprPublishReason(program, stmt.Expr, declared, tainted)
	case *WriteFileStmt:
		if reason := exprPublishReason(program, stmt.Path, declared, tainted); reason != "" {
			return reason
		}
		return exprPublishReason(program, stmt.Contents, declared, tainted)
	case *WriteCSVStmt:
		if reason := exprPublishReason(program, stmt.Path, declared, tainted); reason != "" {
			return reason
		}
		if reason := exprPublishReason(program, stmt.Cells, declared, tainted); reason != "" {
			return reason
		}
		return exprPublishReason(program, stmt.Columns, declared, tainted)
	case *WritePPMStmt:
		if reason := exprPublishReason(program, stmt.Path, declared, tainted); reason != "" {
			return reason
		}
		if reason := exprPublishReason(program, stmt.Pixels, declared, tainted); reason != "" {
			return reason
		}
		if reason := exprPublishReason(program, stmt.Width, declared, tainted); reason != "" {
			return reason
		}
		return exprPublishReason(program, stmt.Height, declared, tainted)
	case *TimeSleepStmt:
		return exprPublishReason(program, stmt.Millis, declared, tainted)
	case *BreakStmt, *ContinueStmt, *GPUSyncStmt, *GPUStreamStmt:
		return ""
	case *GPUCopyStmt, *GPUFreeStmt, *GPULaunchStmt, *HTTPServeStmt, *HTTPListenStmt, *HTTPRouteStmt, *HTTPUseStmt, *HTTPNotFoundStmt, *HTTPSetStmt, *HTTPSetHeaderStmt, *HTTPTextStmt, *HTTPJSONStmt, *HTTPStatusStmt, *HTTPRespondStmt:
		return "loop performs GPU or HTTP operations"
	default:
		return "loop contains statement with conservative escape barrier"
	}
}

func exprPublishReason(program *Program, expr Expr, declared map[*BlockLocal]bool, tainted map[*BlockLocal]bool) string {
	if expr == nil {
		return ""
	}
	switch expr := expr.(type) {
	case *IdentExpr, *IntLiteral, *FloatLiteral, *StringLiteral, *BoolLiteral, *NilLiteral, *NewExpr, *GPUCoordExpr, *GPUElapsedExpr, *GPUCopyCountExpr, *FunctionRef, *TimeNowExpr, *ReadLineExpr, *ReadIntExpr, *ReadFloatExpr, *ReadBoolExpr, *EnvExpr:
		return ""
	case *FieldExpr:
		return exprPublishReason(program, expr.Object, declared, tainted)
	case *MapLookupExpr:
		if reason := exprPublishReason(program, expr.Map, declared, tainted); reason != "" {
			return reason
		}
		return exprPublishReason(program, expr.Key, declared, tainted)
	case *KeysExpr:
		return exprPublishReason(program, expr.Map, declared, tainted)
	case *ValuesExpr:
		return exprPublishReason(program, expr.Map, declared, tainted)
	case *StructLiteral:
		for _, f := range expr.Fields {
			if reason := exprPublishReason(program, f.Value, declared, tainted); reason != "" {
				return reason
			}
		}
		return ""
	case *MapLiteral:
		for _, entry := range expr.Entries {
			if reason := exprPublishReason(program, entry.Key, declared, tainted); reason != "" {
				return reason
			}
			if reason := exprPublishReason(program, entry.Value, declared, tainted); reason != "" {
				return reason
			}
		}
		return ""
	case *CallExpr:
		callee := findProgramFunc(program, expr.Callee)
		for i, arg := range expr.Args {
			if valueReferencesFrame(program, arg, tainted) {
				return fmt.Sprintf("passes frame-backed argument to %s", expr.Callee)
			}
			if reason := exprPublishReason(program, arg, declared, tainted); reason != "" {
				return reason
			}
			if callee != nil && i < len(callee.Params) {
				p := callee.Params[i]
				if (p.Mutable || typeContainsPointer(program, p.Type, nil)) && typeCanStoreDynamicInCollectionArena(program, p.Type, nil) {
					return fmt.Sprintf("calls %s with mutable dynamic collection parameter %q", expr.Callee, p.Name)
				}
			}
		}
		return ""
	case *MathCallExpr:
		return exprPublishReason(program, expr.Arg, declared, tainted)
	case *SQLiteCallExpr:
		for _, arg := range expr.Args {
			if valueReferencesFrame(program, arg, tainted) {
				return "passes frame-backed argument to sqlite call"
			}
			if reason := exprPublishReason(program, arg, declared, tainted); reason != "" {
				return reason
			}
		}
		return ""
	case *JSONCallExpr:
		for _, arg := range expr.Args {
			if valueReferencesFrame(program, arg, tainted) {
				return "passes frame-backed argument to json call"
			}
			if reason := exprPublishReason(program, arg, declared, tainted); reason != "" {
				return reason
			}
		}
		return ""
	case *JWTCallExpr:
		for _, arg := range expr.Args {
			if valueReferencesFrame(program, arg, tainted) {
				return "passes frame-backed argument to jwt call"
			}
			if reason := exprPublishReason(program, arg, declared, tainted); reason != "" {
				return reason
			}
		}
		return ""
	case *StringsCallExpr:
		for _, arg := range expr.Args {
			if reason := exprPublishReason(program, arg, declared, tainted); reason != "" {
				return reason
			}
		}
		return ""
	case *FFICallExpr:
		for _, arg := range expr.Args {
			if reason := exprPublishReason(program, arg, declared, tainted); reason != "" {
				return reason
			}
		}
		return ""
	case *StrconvCallExpr:
		for _, arg := range expr.Args {
			if reason := exprPublishReason(program, arg, declared, tainted); reason != "" {
				return reason
			}
		}
		return ""
	case *FmtCallExpr:
		for _, arg := range expr.Args {
			if reason := exprPublishReason(program, arg, declared, tainted); reason != "" {
				return reason
			}
		}
		return ""
	case *OSCallExpr:
		for _, arg := range expr.Args {
			if reason := exprPublishReason(program, arg, declared, tainted); reason != "" {
				return reason
			}
		}
		return ""
	case *BytesCallExpr:
		for _, arg := range expr.Args {
			if reason := exprPublishReason(program, arg, declared, tainted); reason != "" {
				return reason
			}
		}
		return ""
	case *SortCallExpr:
		for _, arg := range expr.Args {
			if reason := exprPublishReason(program, arg, declared, tainted); reason != "" {
				return reason
			}
		}
		return ""
	case *RandCallExpr:
		for _, arg := range expr.Args {
			if reason := exprPublishReason(program, arg, declared, tainted); reason != "" {
				return reason
			}
		}
		return ""
	case *TestingCallExpr:
		for _, arg := range expr.Args {
			if reason := exprPublishReason(program, arg, declared, tainted); reason != "" {
				return reason
			}
		}
		return ""
	case *NetCallExpr:
		for _, arg := range expr.Args {
			if reason := exprPublishReason(program, arg, declared, tainted); reason != "" {
				return reason
			}
		}
		return ""
	case *BinaryExpr:
		if reason := exprPublishReason(program, expr.Left, declared, tainted); reason != "" {
			return reason
		}
		return exprPublishReason(program, expr.Right, declared, tainted)
	case *ConvertExpr:
		return exprPublishReason(program, expr.Value, declared, tainted)
	case *UnaryExpr:
		return exprPublishReason(program, expr.Operand, declared, tainted)
	case *LenExpr:
		return exprPublishReason(program, expr.Value, declared, tainted)
	case *CapExpr:
		return exprPublishReason(program, expr.Value, declared, tainted)
	case *ListRemoveExpr:
		if reason := exprPublishReason(program, expr.List, declared, tainted); reason != "" {
			return reason
		}
		return exprPublishReason(program, expr.Index, declared, tainted)
	case *PopExpr:
		return exprPublishReason(program, expr.List, declared, tainted)
	case *IndexExpr:
		if reason := exprPublishReason(program, expr.Collection, declared, tainted); reason != "" {
			return reason
		}
		return exprPublishReason(program, expr.Index, declared, tainted)
	case *SliceExpr:
		if reason := exprPublishReason(program, expr.Collection, declared, tainted); reason != "" {
			return reason
		}
		if reason := exprPublishReason(program, expr.Start, declared, tainted); reason != "" {
			return reason
		}
		return exprPublishReason(program, expr.End, declared, tainted)
	case *CloneExpr:
		return exprPublishReason(program, expr.Value, declared, tainted)
	case *MakeExpr:
		return exprPublishReason(program, expr.Len, declared, tainted)
	case *ArrayLiteral:
		for _, elem := range expr.Elements {
			if reason := exprPublishReason(program, elem, declared, tainted); reason != "" {
				return reason
			}
		}
		return ""
	case *ListLiteral:
		for _, elem := range expr.Elements {
			if reason := exprPublishReason(program, elem, declared, tainted); reason != "" {
				return reason
			}
		}
		return ""
	case *ReadFileExpr, *ImageDimensionExpr, *CreateDirExpr, *RemoveExpr, *ReadDirExpr, *PathQueryExpr:
		return exprPublishReason(program, exprPath(expr), declared, tainted)
	case *ReadCSVExpr:
		if reason := exprPublishReason(program, expr.Path, declared, tainted); reason != "" {
			return reason
		}
		return exprPublishReason(program, expr.Columns, declared, tainted)
	case *ReadPPMExpr:
		for _, arg := range []Expr{expr.Path, expr.Width, expr.Height} {
			if reason := exprPublishReason(program, arg, declared, tainted); reason != "" {
				return reason
			}
		}
		return ""
	case *HTTPRequestStringExpr:
		if reason := exprPublishReason(program, expr.Request, declared, tainted); reason != "" {
			return reason
		}
		return exprPublishReason(program, expr.Name, declared, tainted)
	case *GPUAllocExpr:
		return exprPublishReason(program, expr.Len, declared, tainted)
	case *TensorExpr:
		for _, arg := range expr.Args {
			if reason := exprPublishReason(program, arg, declared, tainted); reason != "" {
				return reason
			}
		}
		return ""
	case *GPUViewExpr:
		for _, arg := range []Expr{expr.Buffer, expr.Start, expr.End} {
			if reason := exprPublishReason(program, arg, declared, tainted); reason != "" {
				return reason
			}
		}
		return ""
	case *GPUReduceExpr:
		return exprPublishReason(program, expr.Buffer, declared, tainted)
	case *GPUFromExpr:
		return exprPublishReason(program, expr.Host, declared, tainted)
	default:
		return "expression has conservative escape barrier"
	}
}

func exprPath(expr Expr) Expr {
	switch expr := expr.(type) {
	case *ReadFileExpr:
		return expr.Path
	case *CreateDirExpr:
		return expr.Path
	case *RemoveExpr:
		return expr.Path
	case *ReadDirExpr:
		return expr.Path
	case *PathQueryExpr:
		return expr.Path
	case *ImageDimensionExpr:
		return expr.Path
	default:
		return nil
	}
}

func defaultValueAllocatesInFrame(program *Program, typ ast.Type) bool {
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

func valueReferencesFrame(program *Program, expr Expr, tainted map[*BlockLocal]bool) bool {
	if expr == nil || !IsDynamicType(expr.Type()) {
		return false
	}
	switch expr := expr.(type) {
	case *IdentExpr:
		return tainted[expr.Local]
	case *IntLiteral, *FloatLiteral, *StringLiteral, *BoolLiteral, *NilLiteral, *GPUCoordExpr, *GPUElapsedExpr, *GPUCopyCountExpr, *FunctionRef, *TimeNowExpr, *ReadIntExpr, *ReadFloatExpr, *ReadBoolExpr, *ImageDimensionExpr, *GPUAllocExpr, *GPUFromExpr, *TensorExpr, *GPUViewExpr, *GPUReduceExpr:
		return false
	case *BinaryExpr:
		if expr.Operator == "+" && ast.TypeEqual(expr.Type(), ast.StringType) {
			return true
		}
		return false
	case *ConvertExpr:
		return false
	case *UnaryExpr:
		return expr.Operator == "&" || IsDynamicType(expr.Type())
	case *LenExpr, *CapExpr, *PathQueryExpr:
		return false
	case *ListRemoveExpr:
		return IsDynamicType(expr.Type()) && valueReferencesFrame(program, expr.List, tainted)
	case *PopExpr:
		return IsDynamicType(expr.Type()) && valueReferencesFrame(program, expr.List, tainted)
	case *StructLiteral:
		provided := make(map[string]Expr, len(expr.Fields))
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
	case *ArrayLiteral, *ListLiteral, *MapLiteral, *NewExpr, *KeysExpr, *ValuesExpr, *MakeExpr, *CloneExpr, *ReadLineExpr, *ReadFileExpr, *ReadCSVExpr, *ReadPPMExpr, *HTTPRequestStringExpr, *CreateDirExpr, *RemoveExpr, *ReadDirExpr, *EnvExpr:
		return true
	case *FieldExpr:
		if !IsDynamicType(expr.Type()) && !ast.TypeEqual(expr.Type(), ast.StringType) {
			return false
		}
		return valueReferencesFrame(program, expr.Object, tainted)
	case *MapLookupExpr:
		return valueReferencesFrame(program, expr.Map, tainted)
	case *CallExpr, *SQLiteCallExpr, *JSONCallExpr, *JWTCallExpr, *StringsCallExpr, *FFICallExpr, *StrconvCallExpr, *FmtCallExpr, *OSCallExpr, *BytesCallExpr, *SortCallExpr, *RandCallExpr, *TestingCallExpr, *NetCallExpr:
		return IsDynamicType(expr.Type())
	case *MathCallExpr:
		return false
	case *IndexExpr, *SliceExpr:
		return dynamicValueReferencesCollection(program, expr, tainted)
	default:
		return true
	}
}

func dynamicValueReferencesCollection(program *Program, expr Expr, tainted map[*BlockLocal]bool) bool {
	switch expr := expr.(type) {
	case *IndexExpr:
		if !IsDynamicType(expr.Type()) && !ast.TypeEqual(expr.Type(), ast.StringType) {
			return false
		}
		return valueReferencesFrame(program, expr.Collection, tainted)
	case *SliceExpr:
		return valueReferencesFrame(program, expr.Collection, tainted)
	default:
		return true
	}
}

func formatPos(pos token.Position, sourceRoot string) string {
	file := pos.File
	if file != "" && sourceRoot != "" {
		if rel, err := filepath.Rel(sourceRoot, file); err == nil && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != ".." {
			file = filepath.ToSlash(rel)
		}
	}
	if file == "" {
		if pos.Line > 0 {
			return fmt.Sprintf("line %d", pos.Line)
		}
		return "<unknown>"
	}
	if pos.Line > 0 {
		return fmt.Sprintf("%s:%d", file, pos.Line)
	}
	return file
}

// FormatMemoryReport formats the IR memory analysis decisions for --explain-memory.
func FormatMemoryReport(program *Program, sourceRoot string) string {
	if program == nil {
		return ""
	}
	var out strings.Builder
	for _, fn := range program.Functions {
		plan := fn.Memory
		if plan == nil {
			plan = analyzeFuncMemory(program, fn)
		}
		frameLabel := "no-frame"
		if plan.NeedsFrame {
			frameLabel = "frame-arena"
		}
		fmt.Fprintf(&out, "func %s (%s) [%s]\n", fn.Name, formatPos(fn.Pos, sourceRoot), frameLabel)
		for _, loc := range plan.Locals {
			fmt.Fprintf(&out, "  %s: let %s -> arena=%s (%s)\n", formatPos(loc.Pos, sourceRoot), loc.Name, loc.Arena, loc.Reason)
		}
		for _, loop := range plan.Loops {
			status := "no-alloc"
			if loop.Allocates {
				if loop.Rewinds {
					status = "rewind"
				} else {
					status = "no-rewind"
				}
			}
			fmt.Fprintf(&out, "  %s: loop [%s] (%s)\n", formatPos(loop.Pos, sourceRoot), status, loop.Reason)
		}
		for _, store := range plan.Stores {
			copyTag := "direct"
			if store.Copy {
				copyTag = "copy"
			}
			fmt.Fprintf(&out, "  %s: %s -> arena=%s [%s] (%s)\n", formatPos(store.Pos, sourceRoot), store.Kind, store.Arena, copyTag, store.Reason)
			if store.KeyCopy {
				fmt.Fprintf(&out, "  %s: %s key -> arena=%s [copy] (%s)\n", formatPos(store.Pos, sourceRoot), store.Kind, store.KeyArena, store.KeyReason)
			}
		}
		for _, ret := range plan.Returns {
			copyTag := "direct"
			if ret.Copy {
				copyTag = "copy"
			} else if !ret.DirectTarget {
				copyTag = "borrowed"
			}
			fmt.Fprintf(&out, "  %s: return[%d] -> arena=%s [%s] (%s)\n", formatPos(ret.Pos, sourceRoot), ret.Index, ret.Arena, copyTag, ret.Reason)
		}
	}
	return out.String()
}

// FormatGPUReport formats kernel independence proofs and runtime guard
// conditions for --explain-gpu.
func FormatGPUReport(program *Program, sourceRoot string) string {
	if program == nil {
		return ""
	}
	if len(program.Kernels) == 0 {
		return "no GPU kernels in program\n"
	}
	var out strings.Builder
	for _, k := range program.Kernels {
		fmt.Fprintf(&out, "kernel %s (%s)\n", k.Name, formatPos(k.Pos, sourceRoot))
		fmt.Fprintf(&out, "  %s\n", k.ExplainSafety())
		for _, p := range k.AccessProofs {
			if k.Injected == 2 {
				fmt.Fprintf(&out, "  buffer %s: row_stride=%s col_stride=%s offset=%s\n",
					p.Buffer, p.RowStride.String(), p.ColStride.String(), p.Offset.String())
			} else {
				fmt.Fprintf(&out, "  buffer %s: stride=%s offset=%s\n",
					p.Buffer, p.RowStride.String(), p.Offset.String())
			}
		}
	}
	var walkLaunches func(fnName string, stmts []Stmt)
	walkLaunches = func(fnName string, stmts []Stmt) {
		for _, stmt := range stmts {
			switch s := stmt.(type) {
			case *GPULaunchStmt:
				var k *Func
				for _, cand := range program.Kernels {
					if cand.Name == s.KernelName {
						k = cand
						break
					}
				}
				summary := "unknown kernel"
				if k != nil {
					summary = k.ExplainSafety()
				}
				fmt.Fprintf(&out, "launch %s in %s (%s): %s\n", s.KernelName, fnName, formatPos(s.Pos, sourceRoot), summary)
			case *IfStmt:
				walkLaunches(fnName, s.Then)
				walkLaunches(fnName, s.Else)
			case *SwitchStmt:
				for _, sc := range s.Cases {
					walkLaunches(fnName, sc.Body)
				}
			case *ForStmt:
				walkLaunches(fnName, s.Body)
			case *ForRangeStmt:
				walkLaunches(fnName, s.Body)
			}
		}
	}
	for _, fn := range program.Functions {
		walkLaunches(fn.Name, fn.Body)
	}
	return out.String()
}

func netAllocatesInTarget(kind semtypes.NetCallKind) bool {
	switch kind {
	case semtypes.NetCallListenerPort, semtypes.NetCallCloseListener,
		semtypes.NetCallClose, semtypes.NetCallUDPPort,
		semtypes.NetCallCloseUDP, semtypes.NetCallResponseStatus:
		return false
	default:
		return true
	}
}

func bytesAllocatesInTarget(kind semtypes.BytesCallKind) bool {
	switch kind {
	case semtypes.BytesCallFromString,
		semtypes.BytesCallToString,
		semtypes.BytesCallReadUint32LE,
		semtypes.BytesCallReadUint32BE,
		semtypes.BytesCallReadInt32LE,
		semtypes.BytesCallReadInt32BE,
		semtypes.BytesCallReadInt64LE,
		semtypes.BytesCallReadInt64BE,
		semtypes.BytesCallReadFloat32LE,
		semtypes.BytesCallReadFloat32BE,
		semtypes.BytesCallReadFloat64LE,
		semtypes.BytesCallReadFloat64BE,
		semtypes.BytesCallHexEncode,
		semtypes.BytesCallHexDecode,
		semtypes.BytesCallBase64Encode,
		semtypes.BytesCallBase64Decode,
		semtypes.BytesCallBase64URLEncode,
		semtypes.BytesCallBase64URLDecode:
		return true
	default:
		return false
	}
}
