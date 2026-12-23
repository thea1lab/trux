package verify

import "math"

// A nonzero source means the value is exactly that parameter or expression
// clamped to [lo,hi]. Equal bounds alone do not imply equal values.
type value struct {
	netValue, netError  *netOutcome
	pair                *[2]value
	box                 *node
	written             *value
	ref                 *node
	message             *value
	imageError          int
	grid                *grid
	deviceRoot          int // one-based owner slot for GPU views
	native              *handle
	builder, byteCount  *value
	netKind             string
	dynamic, rangeOf    *dynamicList
	stores              *indexedStore
	symbolicList        bool         // generic mutable list, rechecked at each actual call
	lengthOf            *dynamicList // exact length of this sequence version
	atOrPast            *dynamicList // integer >= this version's length
	shape               *rowShape
	rows                *[]view
	mem                 *view
	dict                *dictionary
	fields              *record
	pointer             int
	text                string
	lo, hi              int64
	source              int
	indirect, published bool
	device, pending     bool
	rng                 bool
	heap, listHandle    bool
	knownText           bool
	excludesZero        bool
}

func point(x int64) value { return value{lo: x, hi: x} }

func truth(b bool) value {
	if b {
		return point(1)
	}
	return point(0)
}

func (a value) contains(x int64) bool { return a.lo <= x && x <= a.hi && (x != 0 || !a.excludesZero) }

func (a value) same(b value) bool {
	return a.lo == b.lo && a.hi == b.hi && (a.lo == a.hi || a.source != 0 && a.source == b.source)
}

func compare(op string, a, b value) value {
	switch op {
	case "==":
		if a.same(b) {
			return truth(true)
		}
		if a.hi < b.lo || b.hi < a.lo || a.same(point(0)) && b.excludesZero || b.same(point(0)) && a.excludesZero {
			return truth(false)
		}
	case "!=":
		return negate(compare("==", a, b))
	case ">":
		return compare("<", b, a)
	case ">=":
		return compare("<=", b, a)
	case "<":
		if a.rangeOf != nil && a.rangeOf == b.lengthOf {
			return truth(true)
		}
		if b.lengthOf != nil && b.lengthOf == a.atOrPast || a.lengthOf != nil && a.lengthOf == b.rangeOf {
			return truth(false)
		}
		if a.same(b) || a.lo >= b.hi {
			return truth(false)
		}
		if a.hi < b.lo {
			return truth(true)
		}
	case "<=":
		return negate(compare("<", b, a))
	}
	return value{hi: 1}
}

func negate(a value) value { return value{lo: 1 - a.hi, hi: 1 - a.lo} }

func extrema(op string, a, b value) value {
	// Clipping can change both the index and the length it was compared to.
	a.rangeOf, a.lengthOf, a.atOrPast = nil, nil, nil
	b.rangeOf, b.lengthOf, b.atOrPast = nil, nil, nil
	// Clipping a nonzero value to a zero bound can introduce zero.
	a.excludesZero = false
	b.excludesZero = false
	if op == "min" {
		if a.hi <= b.lo {
			return a
		}
		if b.hi <= a.lo {
			return b
		}
		if a.lo == a.hi {
			b.hi = a.hi
			return b
		}
		if b.lo == b.hi {
			a.hi = b.hi
			return a
		}
		return value{lo: min(a.lo, b.lo), hi: min(a.hi, b.hi)}
	}
	if a.lo >= b.hi {
		return a
	}
	if b.lo >= a.hi {
		return b
	}
	if a.lo == a.hi {
		b.lo = a.lo
		return b
	}
	if b.lo == b.hi {
		a.lo = b.lo
		return a
	}
	return value{lo: max(a.lo, b.lo), hi: max(a.hi, b.hi)}
}

// With zero excluded, division is monotone in each argument on each
// sign region. Remainder needs its own bound because it wraps.
func arithmetic(op string, a, b value) (value, string) {
	if op == "/" || op == "%" {
		if b.excludesZero && b.lo < 0 && b.hi > 0 {
			// Division has extrema next to the hole as well as at the endpoints.
			neg, err := arithmetic(op, a, value{lo: b.lo, hi: -1})
			if err != "" {
				return value{}, err
			}
			pos, err := arithmetic(op, a, value{lo: 1, hi: b.hi})
			return value{lo: min(neg.lo, pos.lo), hi: max(neg.hi, pos.hi)}, err
		}
		if b.contains(0) {
			return value{}, "possible zero divisor in " + op
		}
		if a.contains(math.MinInt64) && b.contains(-1) {
			return value{}, "possible overflow in " + op
		}
	}
	if op == "%" {
		if a.lo == a.hi && b.lo == b.hi {
			return point(a.lo % b.lo), ""
		}
		bound := b.hi - 1
		if b.hi < 0 {
			bound = -(b.lo + 1)
		}
		return value{lo: max(min(a.lo, 0), -bound), hi: min(max(a.hi, 0), bound)}, ""
	}
	r := value{lo: math.MaxInt64, hi: math.MinInt64}
	for _, x := range []int64{a.lo, a.hi} {
		for _, y := range []int64{b.lo, b.hi} {
			var n int64
			var overflow bool
			switch op {
			case "+":
				n = x + y
				overflow = y > 0 && n < x || y < 0 && n > x
			case "-":
				n = x - y
				overflow = y < 0 && n < x || y > 0 && n > x
			case "*":
				n = x * y
				overflow = x != 0 && (n/x != y || x == -1 && y == math.MinInt64)
			case "/":
				n = x / y
			default:
				return value{}, "unsupported operator " + op
			}
			if overflow {
				return value{}, "possible overflow in " + op
			}
			r.lo = min(r.lo, n)
			r.hi = max(r.hi, n)
		}
	}
	return r, ""
}
