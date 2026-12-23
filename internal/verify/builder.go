package verify

import (
	"math"
	"strings"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
	"github.com/claudioscheer/trux/internal/types"
)

func (c *checker) builderIndex(s scope, e ir.Expr) int {
	id, ok := e.(*ir.IdentExpr)
	if !ok || s.find(id.Name) < 0 || s[s.find(id.Name)].v.builder == nil {
		c.stop("expected an unaliased local builder")
	}
	return s.find(id.Name)
}

func (c *checker) builderResult(s scope, x *ir.StringsCallExpr) value {
	switch x.Kind {
	case types.StringsCallBuild, types.StringsCallLen:
		size := *s[c.builderIndex(s, x.Args[0])].v.builder
		if x.Kind == types.StringsCallLen {
			return size
		}
		if size.knownText {
			return literalText(size.text)
		}
		return value{lo: size.lo, hi: size.hi, byteCount: &size}
	case types.StringsCallHasPrefix:
		str, pre := c.eval(s, x.Args[0]), c.eval(s, x.Args[1])
		if str.knownText && pre.knownText {
			return truth(strings.HasPrefix(str.text, pre.text))
		}
		return value{lo: 0, hi: 1}
	case types.StringsCallHasSuffix:
		str, suf := c.eval(s, x.Args[0]), c.eval(s, x.Args[1])
		if str.knownText && suf.knownText {
			return truth(strings.HasSuffix(str.text, suf.text))
		}
		return value{lo: 0, hi: 1}
	case types.StringsCallIndex:
		str, sub := c.eval(s, x.Args[0]), c.eval(s, x.Args[1])
		if str.knownText && sub.knownText {
			return point(int64(strings.Index(str.text, sub.text)))
		}
		return value{lo: -1, hi: str.hi}
	case types.StringsCallCount:
		str, sub := c.eval(s, x.Args[0]), c.eval(s, x.Args[1])
		if str.knownText && sub.knownText {
			return point(int64(strings.Count(str.text, sub.text)))
		}
		hi := str.hi
		if hi < math.MaxInt64 {
			hi++
		}
		return value{lo: 0, hi: hi}
	case types.StringsCallTrim:
		str := c.eval(s, x.Args[0])
		if str.knownText {
			return literalText(strings.Trim(str.text, " \t\n\r\v\f"))
		}
		return value{lo: 0, hi: str.hi}
	case types.StringsCallTrimLeft:
		str := c.eval(s, x.Args[0])
		if str.knownText {
			return literalText(strings.TrimLeft(str.text, " \t\n\r\v\f"))
		}
		return value{lo: 0, hi: str.hi}
	case types.StringsCallTrimRight:
		str := c.eval(s, x.Args[0])
		if str.knownText {
			return literalText(strings.TrimRight(str.text, " \t\n\r\v\f"))
		}
		return value{lo: 0, hi: str.hi}
	case types.StringsCallTrimChars:
		str, cut := c.eval(s, x.Args[0]), c.eval(s, x.Args[1])
		if str.knownText && cut.knownText {
			return literalText(trimBytes(str.text, cut.text))
		}
		return value{lo: 0, hi: str.hi}
	case types.StringsCallTrimPrefix:
		str, pre := c.eval(s, x.Args[0]), c.eval(s, x.Args[1])
		if str.knownText && pre.knownText {
			return literalText(strings.TrimPrefix(str.text, pre.text))
		}
		return value{lo: 0, hi: str.hi}
	case types.StringsCallTrimSuffix:
		str, suf := c.eval(s, x.Args[0]), c.eval(s, x.Args[1])
		if str.knownText && suf.knownText {
			return literalText(strings.TrimSuffix(str.text, suf.text))
		}
		return value{lo: 0, hi: str.hi}
	case types.StringsCallToLower:
		str := c.eval(s, x.Args[0])
		if str.knownText {
			return literalText(asciiToLower(str.text))
		}
		return value{lo: str.lo, hi: str.hi}
	case types.StringsCallToUpper:
		str := c.eval(s, x.Args[0])
		if str.knownText {
			return literalText(asciiToUpper(str.text))
		}
		return value{lo: str.lo, hi: str.hi}
	case types.StringsCallRepeat:
		str, count := c.eval(s, x.Args[0]), c.eval(s, x.Args[1])
		if count.lo < 0 {
			c.stop("strings.repeat count may be negative")
		}
		if str.knownText && count.lo == count.hi && count.hi <= 1<<20 {
			c.charge(int(count.hi) * max(1, len(str.text)))
			return literalText(strings.Repeat(str.text, int(count.hi)))
		}
		return value{lo: 0, hi: math.MaxInt64}
	case types.StringsCallReplace, types.StringsCallReplaceAll:
		str, oldStr, newStr := c.eval(s, x.Args[0]), c.eval(s, x.Args[1]), c.eval(s, x.Args[2])
		count := point(-1)
		if x.Kind == types.StringsCallReplace {
			count = c.eval(s, x.Args[3])
		}
		if str.knownText && oldStr.knownText && newStr.knownText && count.lo == count.hi {
			c.charge(len(str.text) + len(newStr.text) + 1)
			return literalText(replaceBytes(str.text, oldStr.text, newStr.text, int(count.lo)))
		}
		return value{lo: 0, hi: math.MaxInt64}
	case types.StringsCallJoin:
		sep := c.eval(s, x.Args[1])
		if dynamicSlot(s, x.Args[0]) >= 0 {
			return value{lo: 0, hi: math.MaxInt64}
		}
		m := c.collection(s, x.Args[0])
		c.charge(m.end - m.start)
		if sep.knownText {
			parts := make([]string, 0, m.end-m.start)
			allKnown := true
			for i := m.start; i < m.end; i++ {
				cell := m.cells[i]
				if !cell.knownText {
					allKnown = false
					break
				}
				parts = append(parts, cell.text)
			}
			if allKnown {
				return literalText(strings.Join(parts, sep.text))
			}
		}
		return value{lo: 0, hi: math.MaxInt64}
	case types.StringsCallSplit:
		str, sep := c.eval(s, x.Args[0]), c.eval(s, x.Args[1])
		if str.knownText && sep.knownText {
			m := c.splitView(str.text, sep.text)
			return value{mem: &m, listHandle: true}
		}
		hi := str.hi
		if hi < math.MaxInt64 {
			hi++
		}
		return value{lo: 0, hi: hi, dynamic: &dynamicList{element: ast.StringType}, listHandle: true}
	default:
		c.stop("unsupported strings operation")
		return value{}
	}
}

func (c *checker) splitView(str, sep string) view {
	var parts []string
	if sep == "" {
		parts = make([]string, len(str))
		for i := 0; i < len(str); i++ {
			parts[i] = str[i : i+1]
		}
	} else {
		parts = strings.Split(str, sep)
	}
	c.charge(len(parts))
	cells := make(map[int]value, len(parts))
	for i, part := range parts {
		cells[i] = literalText(part)
	}
	return view{&storage{cells: cells}, 0, len(parts)}
}

func trimBytes(s, cutset string) string {
	var cut [256]bool
	for i := 0; i < len(cutset); i++ {
		cut[cutset[i]] = true
	}
	start, end := 0, len(s)
	for start < end && cut[s[start]] {
		start++
	}
	for end > start && cut[s[end-1]] {
		end--
	}
	return s[start:end]
}

func asciiToLower(s string) string {
	b := []byte(s)
	for i, ch := range b {
		if ch >= 'A' && ch <= 'Z' {
			b[i] = ch + ('a' - 'A')
		}
	}
	return string(b)
}

func asciiToUpper(s string) string {
	b := []byte(s)
	for i, ch := range b {
		if ch >= 'a' && ch <= 'z' {
			b[i] = ch - ('a' - 'A')
		}
	}
	return string(b)
}

func replaceBytes(s, oldStr, newStr string, count int) string {
	if count == 0 {
		return s
	}
	if oldStr != "" {
		return strings.Replace(s, oldStr, newStr, count)
	}
	maxReps := len(s) + 1
	reps := maxReps
	if count > 0 && count < maxReps {
		reps = count
	}
	var out strings.Builder
	done := 0
	for i := 0; i < len(s); i++ {
		if done < reps {
			out.WriteString(newStr)
			done++
		}
		out.WriteByte(s[i])
	}
	if done < reps {
		out.WriteString(newStr)
	}
	return out.String()
}

// A single literal append in a canonical counted loop adds exactly
// width*i bytes after i iterations. Since growth is monotone, proving
// the final length fits suffices for all intermediate lengths.
func (c *checker) appendLoop(s scope, t *ir.ForStmt) bool {
	init, ok := t.Init.(*ir.LetStmt)
	if !ok || len(t.Body) != 1 || len(t.Contracts) != 0 {
		return false
	}
	cond, ok := t.Condition.(*ir.BinaryExpr)
	if !ok || cond.Operator != "<" {
		return false
	}
	i, ok := cond.Left.(*ir.IdentExpr)
	if !ok || i.Name != init.Name || !s[len(s)-1].v.same(point(0)) {
		return false
	}
	bound, ok := cond.Right.(*ir.IdentExpr)
	if !ok || bound.Name == i.Name {
		return false
	}
	post, ok := t.Post.(*ir.AssignStmt)
	if !ok || post.Name != i.Name || len(post.Targets) > 1 || !unitStep(post, "+") {
		return false
	}
	stmt, ok := t.Body[0].(*ir.ExprStmt)
	if !ok {
		return false
	}
	call, ok := stmt.Expr.(*ir.StringsCallExpr)
	if !ok || call.Kind != types.StringsCallAppend {
		return false
	}
	text, ok := call.Args[1].(*ir.StringLiteral)
	if !ok {
		return false
	}
	slot := c.builderIndex(s, call.Args[0])
	count := c.eval(s, bound)
	if count.lo < 0 {
		c.stop("negative builder loop bound")
	}
	delta := c.math(s, "*", count, point(int64(len(text.Value))))
	old := *s[slot].v.builder
	if !old.same(point(0)) {
		delta = c.math(s, "+", old, delta)
	}
	if delta.hi > 1<<60 {
		c.stop("builder capacity limit")
	}
	s[slot].v.builder = &delta
	return true
}

func (c *checker) builderChange(s scope, x *ir.StringsCallExpr) bool {
	switch x.Kind {
	case types.StringsCallAppend, types.StringsCallReset:
		i := c.builderIndex(s, x.Args[0])
		size := point(0)
		if x.Kind == types.StringsCallAppend {
			str := c.eval(s, x.Args[1])
			old := *s[i].v.builder
			size = c.math(s, "+", point(old.lo), value{lo: str.lo, hi: str.hi})
			if old.lo != old.hi {
				size = c.math(s, "+", value{lo: old.lo, hi: old.hi}, value{lo: str.lo, hi: str.hi})
			}
			if str.knownText && (old.knownText || old.hi == 0) {
				c.charge(len(old.text) + len(str.text))
				size = literalText(old.text + str.text)
			}
			if size.hi > 1<<60 {
				c.stop("builder capacity limit")
			}
		}
		s[i].v.builder = &size
		return true
	}
	return false
}
