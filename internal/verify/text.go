package verify

import (
	"github.com/claudioscheer/trux/internal/ir"
	"strings"
)

// String bounds are byte lengths. Equal lengths do not imply equal
// contents. Compare exact literals or identical symbolic concatenations.
func literalText(text string) value {
	n := int64(len(text))
	return value{lo: n, hi: n, knownText: true, text: text}
}
func (c *checker) textOp(op string, a, b value) value {
	switch op {
	case "+":
		length, problem := arithmetic("+", a, b)
		if problem != "" {
			c.stop("cannot prove string length fits int")
		}
		if a.knownText && b.knownText {
			c.charge(len(a.text) + len(b.text))
			return literalText(a.text + b.text)
		}
		return c.identify(length, "concat", a, b)
	case "in":
		if a.knownText && b.knownText {
			return truth(strings.Contains(b.text, a.text))
		}
	case "==", "!=":
		if a.knownText && b.knownText {
			return truth((a.text == b.text) == (op == "=="))
		}
		if a.source != 0 && a.source == b.source {
			return truth(op == "==")
		}
		if a.hi < b.lo || b.hi < a.lo {
			return truth(op == "!=")
		}
	default:
		c.stop("unsupported string operation")
	}
	return value{hi: 1}
}

func (c *checker) substring(s scope, base, start, end ir.Expr, index bool) value {
	text := c.eval(s, base)
	lo, hi := point(0), point(text.lo)
	if start != nil {
		lo = c.eval(s, start)
	}
	if index {
		if id, ok := start.(*ir.IdentExpr); ok && c.indices[id.Name] != "" && named(base, c.indices[id.Name]) {
			return point(1)
		}
		if lo.lo >= 0 && lo.hi < text.lo && lo.lo != lo.hi {
			return point(1)
		}
		hi = c.math(s, "+", lo, point(1))
	} else if end != nil {
		hi = c.eval(s, end)
	} else if text.lo != text.hi {
		c.stop("unknown string length")
	}
	if lo.lo != lo.hi || hi.lo != hi.hi || lo.lo < 0 || hi.hi > text.lo || lo.lo > hi.hi {
		c.stop("unproved string bounds")
	}
	if text.knownText {
		return literalText(text.text[lo.lo:hi.hi])
	}
	return point(hi.lo - lo.lo)
}
