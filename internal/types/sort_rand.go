package types

import (
	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/stdlib"
)

type SortCallKind string

const (
	SortCallInts                SortCallKind = SortCallKind(stdlib.CallSortInts)
	SortCallFloats              SortCallKind = SortCallKind(stdlib.CallSortFloats)
	SortCallStrings             SortCallKind = SortCallKind(stdlib.CallSortStrings)
	SortCallReverseInts         SortCallKind = SortCallKind(stdlib.CallSortReverseInts)
	SortCallReverseFloats       SortCallKind = SortCallKind(stdlib.CallSortReverseFloats)
	SortCallReverseStrings      SortCallKind = SortCallKind(stdlib.CallSortReverseStrings)
	SortCallIsSortedInts        SortCallKind = SortCallKind(stdlib.CallSortIsSortedInts)
	SortCallIsSortedFloats      SortCallKind = SortCallKind(stdlib.CallSortIsSortedFloats)
	SortCallIsSortedStrings     SortCallKind = SortCallKind(stdlib.CallSortIsSortedStrings)
	SortCallSearchInts          SortCallKind = SortCallKind(stdlib.CallSortSearchInts)
	SortCallSearchFloats        SortCallKind = SortCallKind(stdlib.CallSortSearchFloats)
	SortCallSearchStrings       SortCallKind = SortCallKind(stdlib.CallSortSearchStrings)
	SortCallBinarySearchInts    SortCallKind = SortCallKind(stdlib.CallSortBinarySearchInts)
	SortCallBinarySearchFloats  SortCallKind = SortCallKind(stdlib.CallSortBinarySearchFloats)
	SortCallBinarySearchStrings SortCallKind = SortCallKind(stdlib.CallSortBinarySearchStrings)
)

type SortCallSig struct {
	Kind SortCallKind
}

type RandCallKind string

const (
	RandCallNew            RandCallKind = RandCallKind(stdlib.CallRandNew)
	RandCallNextInt        RandCallKind = RandCallKind(stdlib.CallRandNextInt)
	RandCallIntn           RandCallKind = RandCallKind(stdlib.CallRandIntn)
	RandCallIntRange       RandCallKind = RandCallKind(stdlib.CallRandIntRange)
	RandCallNextFloat      RandCallKind = RandCallKind(stdlib.CallRandNextFloat)
	RandCallShuffleInts    RandCallKind = RandCallKind(stdlib.CallRandShuffleInts)
	RandCallShuffleFloats  RandCallKind = RandCallKind(stdlib.CallRandShuffleFloats)
	RandCallShuffleStrings RandCallKind = RandCallKind(stdlib.CallRandShuffleStrings)
)

type RandCallSig struct {
	Kind RandCallKind
}

func (c *checker) registerRandStructs() {
	if _, ok := c.info.Structs["trux_rand_rng"]; !ok {
		c.info.Structs["trux_rand_rng"] = StructSig{
			Name:        "trux_rand_rng",
			DisplayName: "rand.Rng",
			Fields:      nil,
			FieldMap:    map[string]ast.Type{},
		}
	}
}

func sortElemType(kind SortCallKind) (elem ast.Type, wantArgs int, mutates bool) {
	switch kind {
	case SortCallInts, SortCallReverseInts:
		return ast.IntType, 1, true
	case SortCallFloats, SortCallReverseFloats:
		return ast.FloatType, 1, true
	case SortCallStrings, SortCallReverseStrings:
		return ast.StringType, 1, true
	case SortCallIsSortedInts:
		return ast.IntType, 1, false
	case SortCallIsSortedFloats:
		return ast.FloatType, 1, false
	case SortCallIsSortedStrings:
		return ast.StringType, 1, false
	case SortCallSearchInts, SortCallBinarySearchInts:
		return ast.IntType, 2, false
	case SortCallSearchFloats, SortCallBinarySearchFloats:
		return ast.FloatType, 2, false
	case SortCallSearchStrings, SortCallBinarySearchStrings:
		return ast.StringType, 2, false
	default:
		return nil, 0, false
	}
}

func (c *checker) checkSortCall(expr *ast.CallExpr, member stdlib.Member, argTypes []ast.Type, allowStatementOnly bool) (ast.Type, Origin, error) {
	displayName := member.SourceName()
	if member.StatementOnly && !allowStatementOnly {
		return nil, "", typeError(expr.Start, "%s can only be used as a statement", displayName)
	}
	kind := SortCallKind(member.Kind)
	wantElem, wantArgs, mutates := sortElemType(kind)
	if len(argTypes) != wantArgs {
		return nil, "", typeError(expr.Start, "%s expects %d argument(s), got %d", displayName, wantArgs, len(argTypes))
	}
	gotElem, ok := ast.ElementType(argTypes[0])
	if !ok || !ast.TypeEqual(gotElem, wantElem) {
		return nil, "", typeError(expr.Args[0].Pos(), "%s expects list[%s], []%s, or [N]%s, got %s", displayName, wantElem, wantElem, wantElem, argTypes[0])
	}
	if mutates {
		if err := c.checkCanMutate(expr.Args[0]); err != nil {
			return nil, "", err
		}
	}
	if wantArgs == 2 {
		targetType := c.coerceNil(expr.Args[1], argTypes[1], wantElem)
		if !ast.TypeEqual(targetType, wantElem) {
			return nil, "", typeError(expr.Args[1].Pos(), "%s target has type %s, want %s", displayName, targetType, wantElem)
		}
	}
	c.info.SortCalls[expr] = SortCallSig{Kind: kind}
	return member.ReturnType, originForStdlibResult(member.ResultOrigin), nil
}

func (c *checker) checkRandCall(expr *ast.CallExpr, member stdlib.Member, argTypes []ast.Type, allowStatementOnly bool) (ast.Type, Origin, error) {
	c.registerRandStructs()
	displayName := member.SourceName()
	if member.StatementOnly && !allowStatementOnly {
		return nil, "", typeError(expr.Start, "%s can only be used as a statement", displayName)
	}
	kind := RandCallKind(member.Kind)
	switch kind {
	case RandCallShuffleInts, RandCallShuffleFloats, RandCallShuffleStrings:
		if len(argTypes) != 2 {
			return nil, "", typeError(expr.Start, "%s expects 2 arguments, got %d", displayName, len(argTypes))
		}
		if !ast.TypeEqual(argTypes[0], stdlib.RandRngType) {
			return nil, "", typeError(expr.Args[0].Pos(), "%s rng has type %s, want *rand.Rng", displayName, argTypes[0])
		}
		var wantElem ast.Type = ast.IntType
		if kind == RandCallShuffleFloats {
			wantElem = ast.FloatType
		} else if kind == RandCallShuffleStrings {
			wantElem = ast.StringType
		}
		gotElem, ok := ast.ElementType(argTypes[1])
		if !ok || !ast.TypeEqual(gotElem, wantElem) {
			return nil, "", typeError(expr.Args[1].Pos(), "%s expects list[%s], []%s, or [N]%s, got %s", displayName, wantElem, wantElem, wantElem, argTypes[1])
		}
		if err := c.checkCanMutate(expr.Args[1]); err != nil {
			return nil, "", err
		}
		c.info.RandCalls[expr] = RandCallSig{Kind: kind}
		return member.ReturnType, originForStdlibResult(member.ResultOrigin), nil
	default:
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
		c.info.RandCalls[expr] = RandCallSig{Kind: kind}
		return member.ReturnType, originForStdlibResult(member.ResultOrigin), nil
	}
}
