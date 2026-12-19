package verify

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
	"github.com/claudioscheer/trux/internal/types"
)

func (c *checker) strconvParse(s scope, x *ir.StrconvCallExpr) (value, value) {
	switch x.Kind {
	case types.StrconvCallParseInt:
		str := c.eval(s, x.Args[0])
		if str.knownText {
			if v, err := strconv.ParseInt(str.text, 10, 64); err == nil {
				return point(v), point(0)
			}
			return point(0), point(1)
		}
		return c.domain(ast.IntType, 0), value{hi: 1}
	case types.StrconvCallParseIntBase:
		str, base := c.eval(s, x.Args[0]), c.eval(s, x.Args[1])
		if str.knownText && base.lo == base.hi {
			if base.lo < 2 || base.lo > 36 {
				return point(0), point(1)
			}
			if v, err := strconv.ParseInt(str.text, int(base.lo), 64); err == nil {
				return point(v), point(0)
			}
			return point(0), point(1)
		}
		return c.domain(ast.IntType, 0), value{hi: 1}
	case types.StrconvCallParseFloat:
		str := c.eval(s, x.Args[0])
		if str.knownText {
			if len(str.text) > 0 && !isASCIISpace(str.text[0]) && !isASCIISpace(str.text[len(str.text)-1]) && strings.IndexByte(str.text, 0) < 0 {
				if v, err := strconv.ParseFloat(str.text, 64); err == nil && !math.IsInf(v, 0) {
					return point(rank(v)), point(0)
				}
			}
			return point(rank(0)), point(1)
		}
		return c.domain(ast.FloatType, 0), value{hi: 1}
	case types.StrconvCallParseBool:
		str := c.eval(s, x.Args[0])
		if str.knownText {
			if str.text == "true" {
				return truth(true), point(0)
			}
			if str.text == "false" {
				return truth(false), point(0)
			}
			return truth(false), point(1)
		}
		return value{hi: 1}, value{hi: 1}
	default:
		c.stop("unsupported strconv parse call")
		return value{}, value{}
	}
}

func isASCIISpace(ch byte) bool {
	return ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' || ch == '\v' || ch == '\f'
}

func (c *checker) strconvFormat(s scope, x *ir.StrconvCallExpr) value {
	switch x.Kind {
	case types.StrconvCallFormatInt:
		v := c.eval(s, x.Args[0])
		if v.lo == v.hi {
			return literalText(strconv.FormatInt(v.lo, 10))
		}
		return value{lo: 1, hi: 20}
	case types.StrconvCallFormatIntBase:
		v, base := c.eval(s, x.Args[0]), c.eval(s, x.Args[1])
		if base.lo < 2 || base.hi > 36 {
			c.stop("strconv.formatIntBase base must be between 2 and 36")
		}
		if v.lo == v.hi && base.lo == base.hi {
			return literalText(strconv.FormatInt(v.lo, int(base.lo)))
		}
		return value{lo: 1, hi: 65}
	case types.StrconvCallFormatFloat:
		v, prec := c.eval(s, x.Args[0]), c.eval(s, x.Args[1])
		if v.lo == v.hi && prec.lo == prec.hi {
			f := unrank(v.lo)
			if prec.lo < 0 {
				return literalText(fmt.Sprintf("%g", f))
			}
			p := int(prec.lo)
			if p > 1000 {
				p = 1000
			}
			return literalText(fmt.Sprintf("%.*f", p, f))
		}
		return value{lo: 1, hi: math.MaxInt64}
	case types.StrconvCallFormatBool:
		v := c.eval(s, x.Args[0])
		if v.lo == v.hi {
			if v.lo == 1 {
				return literalText("true")
			}
			return literalText("false")
		}
		return value{lo: 4, hi: 5}
	default:
		c.stop("unsupported strconv call")
		return value{}
	}
}

func (c *checker) fmtCall(s scope, x *ir.FmtCallExpr) value {
	vals := make([]value, len(x.Args))
	for i, arg := range x.Args {
		vals[i] = c.eval(s, arg)
	}
	if x.Kind != types.FmtCallSprintf {
		return value{}
	}
	if vals[0].knownText {
		if formatted, ok := c.tryEvalFmt(vals[0].text, x.ArgTypes[1:], vals[1:]); ok {
			return literalText(formatted)
		}
	}
	return value{lo: 0, hi: math.MaxInt64}
}

func (c *checker) tryEvalFmt(format string, argTypes []ast.Type, vals []value) (string, bool) {
	var out strings.Builder
	argIdx := 0
	for i := 0; i < len(format); i++ {
		if format[i] != '%' {
			out.WriteByte(format[i])
			continue
		}
		i++
		if i >= len(format) {
			return "", false
		}
		if format[i] == '%' {
			out.WriteByte('%')
			continue
		}
		start := i - 1
		for i < len(format) && (format[i] == '-' || format[i] == '+' || format[i] == ' ' || format[i] == '0') {
			i++
		}
		for i < len(format) && format[i] >= '0' && format[i] <= '9' {
			i++
		}
		if i < len(format) && format[i] == '.' {
			i++
			for i < len(format) && format[i] >= '0' && format[i] <= '9' {
				i++
			}
		}
		if i >= len(format) || argIdx >= len(vals) {
			return "", false
		}
		verb := format[i]
		spec := format[start : i+1]
		typ := argTypes[argIdx]
		v := vals[argIdx]
		argIdx++
		if et, isEnum := typ.(*ast.EnumType); isEnum {
			if v.lo != v.hi {
				return "", false
			}
			sig, ok := c.program.input.Enums[et.TargetName()]
			if !ok || v.lo < 0 || int(v.lo) >= len(sig.Variants) {
				return "", false
			}
			goSpec := spec[:len(spec)-1] + "s"
			out.WriteString(fmt.Sprintf(goSpec, sig.Variants[v.lo]))
			continue
		}
		switch {
		case ast.IsSignedIntType(typ):
			if v.lo != v.hi {
				return "", false
			}
			if verb == 'v' {
				spec = spec[:len(spec)-1] + "d"
			}
			out.WriteString(fmt.Sprintf(spec, v.lo))
		case ast.IsUnsignedIntType(typ):
			if v.lo != v.hi {
				return "", false
			}
			if verb == 'v' {
				spec = spec[:len(spec)-1] + "d"
			}
			out.WriteString(fmt.Sprintf(spec, uint64(v.lo)))
		case ast.IsFloatType(typ):
			if v.lo != v.hi {
				return "", false
			}
			if verb == 'v' {
				spec = spec[:len(spec)-1] + "g"
			}
			out.WriteString(fmt.Sprintf(spec, unrank(v.lo)))
		case ast.TypeEqual(typ, ast.BoolType):
			if v.lo != v.hi {
				return "", false
			}
			if verb == 'v' {
				spec = spec[:len(spec)-1] + "t"
			}
			out.WriteString(fmt.Sprintf(spec, v.lo == 1))
		case ast.TypeEqual(typ, ast.StringType):
			if !v.knownText {
				return "", false
			}
			if verb == 'v' {
				spec = spec[:len(spec)-1] + "s"
			}
			out.WriteString(fmt.Sprintf(spec, v.text))
		default:
			return "", false
		}
	}
	return out.String(), true
}
