package verify

import (
	"math"
	"strconv"
)

// Finite binary64 values ordered by their numerical value. Both zero
// encodings have rank zero. The supported operations cannot observe the
// sign of zero (division by a possibly zero denominator is rejected).
func rank(x float64) int64 {
	n := int64(math.Float64bits(math.Abs(x)))
	if x < 0 {
		return -n
	}
	return n
}

func unrank(n int64) float64 {
	if n < 0 {
		return -math.Float64frombits(uint64(-n))
	}
	return math.Float64frombits(uint64(n))
}

func (c *checker) floatLiteral(s string) value {
	x, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsInf(x, 0) || math.IsNaN(x) {
		c.stop("nonfinite float literal")
	}
	return point(rank(x))
}

// Basic arithmetic is monotone on each operand's sign regions. Round
// each corner to binary64, keeping the entire interval between extrema.
func (c *checker) floatOp(op string, a, b value) value {
	if inverse[op] != "" {
		return compare(op, a, b)
	}
	if op == "/" && b.lo <= 0 && b.hi >= 0 {
		c.stop("possible float zero divisor")
	}
	out := value{lo: math.MaxInt64, hi: math.MinInt64}
	for _, x := range []float64{unrank(a.lo), unrank(a.hi)} {
		for _, y := range []float64{unrank(b.lo), unrank(b.hi)} {
			var n float64
			switch op {
			case "+":
				n = x + y
			case "-":
				n = x - y
			case "*":
				n = x * y
			case "/":
				n = x / y
			default:
				c.stop("unsupported floating-point operator")
			}
			if math.IsInf(n, 0) || math.IsNaN(n) {
				c.stop("possible nonfinite floating-point result")
			}
			out.lo = min(out.lo, rank(n))
			out.hi = max(out.hi, rank(n))
		}
	}
	return c.identify(out, "float"+op, a, b)
}
