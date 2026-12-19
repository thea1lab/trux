package types

import (
	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/stdlib"
	"github.com/claudioscheer/trux/internal/token"
)

type StrconvCallKind string

const (
	StrconvCallParseInt      StrconvCallKind = StrconvCallKind(stdlib.CallStrconvParseInt)
	StrconvCallParseIntBase  StrconvCallKind = StrconvCallKind(stdlib.CallStrconvParseIntBase)
	StrconvCallParseFloat    StrconvCallKind = StrconvCallKind(stdlib.CallStrconvParseFloat)
	StrconvCallParseBool     StrconvCallKind = StrconvCallKind(stdlib.CallStrconvParseBool)
	StrconvCallFormatInt     StrconvCallKind = StrconvCallKind(stdlib.CallStrconvFormatInt)
	StrconvCallFormatIntBase StrconvCallKind = StrconvCallKind(stdlib.CallStrconvFormatIntBase)
	StrconvCallFormatFloat   StrconvCallKind = StrconvCallKind(stdlib.CallStrconvFormatFloat)
	StrconvCallFormatBool    StrconvCallKind = StrconvCallKind(stdlib.CallStrconvFormatBool)
)

type StrconvCallSig struct {
	Kind StrconvCallKind
}

type FmtCallKind string

const (
	FmtCallSprintf FmtCallKind = FmtCallKind(stdlib.CallFmtSprintf)
	FmtCallPrintf  FmtCallKind = FmtCallKind(stdlib.CallFmtPrintf)
	FmtCallPrintln FmtCallKind = FmtCallKind(stdlib.CallFmtPrintln)
)

type FmtCallSig struct {
	Kind     FmtCallKind
	ArgTypes []ast.Type
}

type OSCallKind string

const (
	OSCallArgs      OSCallKind = OSCallKind(stdlib.CallOSArgs)
	OSCallExit      OSCallKind = OSCallKind(stdlib.CallOSExit)
	OSCallEnv       OSCallKind = OSCallKind(stdlib.CallOSEnv)
	OSCallGetenv    OSCallKind = OSCallKind(stdlib.CallOSGetenv)
	OSCallLookupEnv OSCallKind = OSCallKind(stdlib.CallOSLookupEnv)
)

type OSCallSig struct {
	Kind OSCallKind
}

func (c *checker) checkFmtCall(expr *ast.CallExpr, member stdlib.Member, argTypes []ast.Type, allowStatementOnly bool) (ast.Type, Origin, error) {
	displayName := member.SourceName()
	if member.StatementOnly && !allowStatementOnly {
		return nil, "", typeError(expr.Start, "%s can only be used as a statement", displayName)
	}
	kind := FmtCallKind(member.Kind)
	if kind == FmtCallPrintln {
		for i, argType := range argTypes {
			if !printableType(argType) {
				return nil, "", typeError(expr.Args[i].Pos(), "%s does not support type %s", displayName, argType)
			}
		}
		c.info.FmtCalls[expr] = FmtCallSig{Kind: kind, ArgTypes: argTypes}
		return member.ReturnType, originForStdlibResult(member.ResultOrigin), nil
	}

	if len(argTypes) < 1 {
		return nil, "", typeError(expr.Start, "%s expects at least 1 argument, got 0", displayName)
	}
	if !ast.TypeEqual(argTypes[0], ast.StringType) {
		return nil, "", typeError(expr.Args[0].Pos(), "%s format has type %s, want string", displayName, argTypes[0])
	}
	for i := 1; i < len(argTypes); i++ {
		if !printableType(argTypes[i]) {
			return nil, "", typeError(expr.Args[i].Pos(), "%s argument %d has unsupported type %s", displayName, i+1, argTypes[i])
		}
	}

	if fmtStr, ok := c.constStringValue(expr.Args[0]); ok {
		if err := validateFormatString(expr.Args[0].Pos(), displayName, fmtStr, argTypes[1:]); err != nil {
			return nil, "", err
		}
	}

	c.info.FmtCalls[expr] = FmtCallSig{Kind: kind, ArgTypes: argTypes}
	return member.ReturnType, originForStdlibResult(member.ResultOrigin), nil
}

func (c *checker) constStringValue(expr ast.Expression) (string, bool) {
	if lit, ok := expr.(*ast.StringLiteral); ok {
		return lit.Value, true
	}
	if cv, ok := c.info.ConstExprs[expr]; ok && ast.TypeEqual(cv.Type, ast.StringType) {
		return cv.String, true
	}
	return "", false
}

func validateFormatString(pos token.Position, fnName string, format string, argTypes []ast.Type) error {
	argIdx := 0
	for i := 0; i < len(format); i++ {
		if format[i] != '%' {
			continue
		}
		if i+1 >= len(format) {
			return typeError(pos, "%s format string ends with trailing %%", fnName)
		}
		i++
		if format[i] == '%' {
			continue
		}
		// Optional flags: '-', '+', ' ', '0'
		for i < len(format) && (format[i] == '-' || format[i] == '+' || format[i] == ' ' || format[i] == '0') {
			i++
		}
		// Optional width
		for i < len(format) && format[i] >= '0' && format[i] <= '9' {
			i++
		}
		// Optional precision
		if i < len(format) && format[i] == '.' {
			i++
			for i < len(format) && format[i] >= '0' && format[i] <= '9' {
				i++
			}
		}
		if i >= len(format) {
			return typeError(pos, "%s format string has incomplete verb", fnName)
		}
		verb := format[i]
		if argIdx >= len(argTypes) {
			return typeError(pos, "%s format expects more arguments than provided (%d)", fnName, len(argTypes))
		}
		got := argTypes[argIdx]
		argIdx++
		switch verb {
		case 'v':
			// Any printable type.
		case 'd', 'x', 'X':
			if !ast.IsIntType(got) {
				return typeError(pos, "%s verb %%%c expects an integer argument, got %s", fnName, verb, got)
			}
		case 'f', 'g':
			if !ast.IsFloatType(got) {
				return typeError(pos, "%s verb %%%c expects a floating-point argument, got %s", fnName, verb, got)
			}
		case 't':
			if !ast.TypeEqual(got, ast.BoolType) {
				return typeError(pos, "%s verb %%t expects bool, got %s", fnName, got)
			}
		case 's':
			_, isEnum := got.(*ast.EnumType)
			if !ast.TypeEqual(got, ast.StringType) && !ast.TypeEqual(got, ast.ErrorType) && !isEnum {
				return typeError(pos, "%s verb %%s expects string, error, or enum, got %s", fnName, got)
			}
		default:
			return typeError(pos, "%s unknown format verb %%%c", fnName, verb)
		}
	}
	if argIdx != len(argTypes) {
		return typeError(pos, "%s format expects %d arguments, got %d", fnName, argIdx, len(argTypes))
	}
	return nil
}
