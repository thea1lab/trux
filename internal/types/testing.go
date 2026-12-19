package types

import (
	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/stdlib"
)

type TestingCallKind string

const (
	TestingCallAssertEq       TestingCallKind = TestingCallKind(stdlib.CallTestingAssertEq)
	TestingCallAssertNe       TestingCallKind = TestingCallKind(stdlib.CallTestingAssertNe)
	TestingCallAssertApprox   TestingCallKind = TestingCallKind(stdlib.CallTestingAssertApprox)
	TestingCallAssertTrue     TestingCallKind = TestingCallKind(stdlib.CallTestingAssertTrue)
	TestingCallAssertFalse    TestingCallKind = TestingCallKind(stdlib.CallTestingAssertFalse)
	TestingCallAssertNil      TestingCallKind = TestingCallKind(stdlib.CallTestingAssertNil)
	TestingCallAssertErr      TestingCallKind = TestingCallKind(stdlib.CallTestingAssertErr)
	TestingCallAssertContains TestingCallKind = TestingCallKind(stdlib.CallTestingAssertContains)
)

type TestingCallSig struct {
	Kind      TestingCallKind
	ValueType ast.Type
}

func (c *checker) checkTestingCall(expr *ast.CallExpr, member stdlib.Member, argTypes []ast.Type, allowStatementOnly bool) (ast.Type, Origin, error) {
	displayName := member.SourceName()
	if member.StatementOnly && !allowStatementOnly {
		return nil, "", typeError(expr.Start, "%s can only be used as a statement", displayName)
	}
	kind := TestingCallKind(member.Kind)
	switch kind {
	case TestingCallAssertEq, TestingCallAssertNe:
		if len(argTypes) != 3 {
			return nil, "", typeError(expr.Start, "%s expects 3 arguments, got %d", displayName, len(argTypes))
		}
		leftType := c.coerceNil(expr.Args[0], argTypes[0], argTypes[1])
		rightType := c.coerceNil(expr.Args[1], argTypes[1], leftType)
		if !printableType(leftType) {
			return nil, "", typeError(expr.Args[0].Pos(), "%s does not support type %s", displayName, leftType)
		}
		if !ast.TypeEqual(leftType, rightType) {
			return nil, "", typeError(expr.Args[1].Pos(), "%s expected matching types, got %s and %s", displayName, leftType, rightType)
		}
		if !ast.TypeEqual(argTypes[2], ast.StringType) {
			return nil, "", typeError(expr.Args[2].Pos(), "%s msg has type %s, want string", displayName, argTypes[2])
		}
		c.info.TestingCalls[expr] = TestingCallSig{Kind: kind, ValueType: leftType}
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
		c.info.TestingCalls[expr] = TestingCallSig{Kind: kind}
		return member.ReturnType, originForStdlibResult(member.ResultOrigin), nil
	}
}
