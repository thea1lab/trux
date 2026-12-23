package verify

import (
	"github.com/claudioscheer/trux/internal/types"
	"math"
	"slices"
	"strings"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
)

// External calls can fail. Keep the result unconstrained on both paths.
// Error values are abstracted to nil (0) or non-nil (1). Only comparisons
// against nil are admissible. As with print, streams must make progress.
func (c *checker) readInput(s scope, e ir.Expr) (value, value, bool) {
	var result value
	switch x := e.(type) {
	case *ir.JSONCallExpr:
		if x.Kind != types.JSONCallParse {
			c.stop("unsupported JSON input")
		}
		c.eval(s, x.Args[0])
		result = value{native: &handle{"document", len(s) + 1, -1}}
	case *ir.SQLiteCallExpr:
		result = c.sql(s, x)
	case *ir.ReadIntExpr:
		if !x.Checked {
			c.stop("use io.tryReadInt to handle invalid input")
		}
		// A checked input can be used as an index repeatedly. Each read
		// introduces a distinct integer, even across calls and iterations.
		c.fieldID++
		result = c.domain(ast.IntType, len(c.fn.Params)+c.fieldID)
	case *ir.ReadPPMExpr:
		if x.Width == nil {
			c.stop("use image.readPpmSized with known dimensions")
		}
		c.outputPath(s, x.Path)
		w, h := c.dimension(s, x.Width), c.dimension(s, x.Height)
		if w*h*3 > 1<<30 {
			c.stop("image too large")
		}
		result = value{imageError: len(s) + 2, grid: &grid{op: "RGB", w: w * 3, h: h, elem: value{hi: 255}}}
	case *ir.ReadDirExpr:
		c.outputPath(s, x.Path)
		return c.unknownList(ast.StringType), value{hi: 1}, true
	case *ir.ReadFileExpr:
		c.eval(s, x.Path)
		result = c.domain(ast.StringType, 0)
	case *ir.ReadCSVExpr:
		c.eval(s, x.Path)
		if c.eval(s, x.Columns).lo < 1 {
			c.stop("expected positive CSV column count")
		}
		result = c.unknownList(ast.StringType)
	case *ir.FFICallExpr:
		for _, arg := range x.Args {
			if _, ok := arg.Type().(*ast.SliceType); ok {
				c.collection(s, arg)
			} else {
				c.eval(s, arg)
			}
		}
		result = c.domain(x.Typ.(*ast.TupleType).Types[0], 0)
	case *ir.StrconvCallExpr:
		v, errVal := c.strconvParse(s, x)
		return v, errVal, true
	case *ir.OSCallExpr:
		if x.Kind == types.OSCallLookupEnv {
			c.eval(s, x.Args[0])
			return c.domain(ast.StringType, 0), value{hi: 1}, true
		}
		return value{}, value{}, false
	case *ir.BytesCallExpr:
		return c.bytesRead(s, x)
	case *ir.SortCallExpr:
		return c.sortBinarySearch(s, x)
	case *ir.NetCallExpr:
		return c.netRead(s, x)
	default:
		return value{}, value{}, false
	}
	return result, value{hi: 1}, true
}

func (c *checker) outputPath(s scope, e ir.Expr) {
	path := c.eval(s, e)
	if !path.knownText || strings.IndexByte(path.text, 0) >= 0 {
		c.stop("unproved file path")
	}
}

// Each version of a dynamic list has its own identity. Length guards and
// repeated reads refer to that version only. Dynamic lists have no aliases.
type dynamicList struct {
	element    ast.Type
	appendedTo *value // old length is the new last index
}

func (c *checker) changeDynamic(s scope, slot int) {
	if slot < len(c.fn.Params) && !c.fn.Params[slot].Mutable {
		c.stop("cannot mutate borrowed collection")
	}
	v := &s[slot].v
	if v.shape != nil {
		c.stop("unsupported jagged resize")
	}
	v.dynamic = &dynamicList{element: v.dynamic.element}
	v.stores = nil
	v.source = 0
	v.netValue = nil
}

func (c *checker) unknownList(elem ast.Type) value {
	return value{dynamic: &dynamicList{element: elem}, hi: math.MaxInt64}
}

func dynamicSlot(s scope, e ir.Expr) int {
	if id, ok := e.(*ir.IdentExpr); ok {
		if i := s.find(id.Name); i >= 0 && s[i].v.dynamic != nil {
			return i
		}
	}
	return -1
}

func (list value) containsIndex(index value) bool {
	if index.lo < 0 {
		return false
	}
	if index.hi < list.lo || index.rangeOf == list.dynamic {
		return true
	}
	prior := list.dynamic.appendedTo
	return prior != nil && index.rangeOf == prior.dynamic
}

func (c *checker) dynamicRead(s scope, slot int, e ir.Expr) value {
	list := s[slot].v
	index := c.dynamicIndex(s, list, c.eval(s, e))
	if index.lo < 0 {
		c.stop("negative index possible")
	}
	if !list.containsIndex(index) {
		c.stop("cannot prove input collection bounds (need index < len(collection))")
	}
	return c.dynamicElement(list, index)
}

func (c *checker) dynamicRange(s scope, slot int, t *ir.ForRangeStmt) bool {
	list := s[slot].v
	if list.hi == 0 {
		return true
	}
	// Prove the body once at an arbitrary valid index. The only allowed
	// loop-carried mutation is one insertion into an initially empty map.
	// Its size before iteration i is at most i, regardless of collisions.
	body := slices.Clone(s)
	written := -1
	var examine func([]ir.Stmt)
	examine = func(stmts []ir.Stmt) {
		for _, stmt := range stmts {
			switch x := stmt.(type) {
			case *ir.IfStmt:
				examine(x.Then)
				examine(x.Else)
			case *ir.IndexAssignStmt:
				id, ok := x.Target.Collection.(*ir.IdentExpr)
				if !ok || written != -1 || list.hi > 1<<30 {
					c.stop("unbounded range writes")
				}
				written = s.find(id.Name)
				if written < 0 || s[written].v.dict == nil || s[written].v.dict.size.hi != 0 {
					c.stop("range requires an empty map")
				}
				mt, ok := id.Type().(*ast.MapType)
				if !ok || mt.Value != ast.StringType {
					c.stop("unsupported range map")
				}
				body[written].v.dict = &dictionary{size: value{hi: list.hi - 1}, element: c.domain(ast.StringType, 0)}
			case *ir.ReturnStmt, *ir.AssertStmt, *ir.PrintStmt, *ir.LetStmt:
			default:
				c.stop("unsupported effect in input range")
			}
		}
	}
	examine(t.Body)
	c.fieldID++
	index := value{hi: list.hi - 1, rangeOf: list.dynamic, source: len(c.fn.Params) + c.fieldID}
	for j, b := range t.Bindings {
		v := index
		if j == len(t.Bindings)-1 {
			if _, ok := list.dynamic.element.(*ast.MapType); ok {
				v = value{dict: &dictionary{size: value{hi: math.MaxInt64}, element: c.domain(ast.StringType, 0)}}
			} else {
				v = c.dynamicElement(list, index)
			}
		}
		body = append(body, binding{b.Name, v})
	}
	c.block(body, t.Body)
	c.nativeBackedge(s, body)
	for i, b := range s {
		if i != written && b.v.dict != body[i].v.dict {
			c.stop("unexpected map update in input range")
		}
	}
	if written >= 0 {
		s[written].v.dict = &dictionary{size: value{hi: list.hi}, element: c.domain(ast.StringType, 0)}
	}
	return true
}
