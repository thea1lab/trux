package verify

import (
	"math"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
	"github.com/claudioscheer/trux/internal/types"
)

// Native handles cannot be copied, rebound or passed to arbitrary code.
// A successful open or prepare creates a live handle tied to its adjacent
// error binding. Closing or finalizing consumes it even on an error result.
type handle struct {
	kind      string
	errorSlot int
	parent    int
}

func (c *checker) live(s scope, expr ir.Expr, kind string) int {
	id, ok := expr.(*ir.IdentExpr)
	if !ok {
		c.stop("expected a local " + kind)
	}
	slot := s.find(id.Name)
	if slot < 0 || s[slot].v.native == nil || s[slot].v.native.kind != kind {
		c.stop("invalid or released " + kind)
	}
	h := s[slot].v.native
	if h.errorSlot >= 0 && s[h.errorSlot].v.hi != 0 {
		c.stop("check the error before using " + kind)
	}
	return slot
}

func (c *checker) released(s scope, start int) {
	for _, b := range s[start:] {
		if b.v.device && b.v.deviceRoot == 0 && (b.v.grid.op != "table" || b.v.pending) {
			c.stop("unreleased device buffer")
		}
		if h := b.v.native; h != nil && (h.kind == "database" || h.kind == "statement") && s[h.errorSlot].v.lo == 0 {
			c.stop("unreleased " + h.kind)
		}
	}
}

func (c *checker) nativeBackedge(before, after scope) {
	for i, b := range before {
		if b.v.dynamic != nil && (b.v.dynamic != after[i].v.dynamic || b.v.lo != after[i].v.lo || b.v.hi != after[i].v.hi) {
			c.stop("list length changed across loop backedge")
		}
		if b.v.stores != after[i].v.stores || b.v.builder != after[i].v.builder || b.v.grid != after[i].v.grid || b.v.pending != after[i].v.pending || b.v.mem != after[i].v.mem || b.v.rows != after[i].v.rows || b.v.fields != after[i].v.fields {
			c.stop("storage changed across loop backedge")
		}
		if b.v.native != nil && b.v.hi != after[i].v.hi {
			c.stop("document size changed across loop backedge")
		}
		if b.v.native != after[i].v.native {
			c.stop("handle changed across loop backedge")
		}
	}
}

func (c *checker) sql(s scope, x *ir.SQLiteCallExpr) value {
	arg := x.Args
	sql := func(e ir.Expr) {
		c.outputPath(s, e)
		if c.eval(s, e).hi > math.MaxInt32 {
			c.stop("SQL argument too large")
		}
	}
	switch x.Kind {
	case types.SQLiteCallOpenThreadLocal:
		for _, b := range s {
			if h := b.v.native; h != nil && h.kind == "database" && s[h.errorSlot].v.lo == 0 {
				c.stop("overlapping thread-local connections")
			}
		}
		fallthrough
	case types.SQLiteCallOpen:
		sql(arg[0])
		return value{native: &handle{"database", len(s) + 1, -1}}
	case types.SQLiteCallPrepare:
		db := c.live(s, arg[0], "database")
		sql(arg[1])
		return value{native: &handle{"statement", len(s) + 1, db}}
	case types.SQLiteCallExec, types.SQLiteCallQuery:
		c.live(s, arg[0], "database")
		sql(arg[1])
		if x.Kind == types.SQLiteCallQuery {
			return c.unknownList(&ast.MapType{Key: ast.StringType, Value: ast.StringType})
		}
	case types.SQLiteCallClose:
		db := c.live(s, arg[0], "database")
		for _, b := range s {
			if h := b.v.native; h != nil && h.kind == "statement" && h.parent == db && s[h.errorSlot].v.lo == 0 {
				c.stop("finalize statements before closing database")
			}
		}
		s[db].v.native = nil
	case types.SQLiteCallColumnText:
		c.live(s, arg[0], "statement")
		index := c.eval(s, arg[1])
		if index.lo < 0 || index.hi > math.MaxInt32 {
			c.stop("invalid column index")
		}
		return value{hi: math.MaxInt32}
	case types.SQLiteCallFinalize:
		i := c.live(s, arg[0], "statement")
		s[i].v.native = nil
	case types.SQLiteCallBindInt, types.SQLiteCallBindFloat, types.SQLiteCallBindText:
		c.live(s, arg[0], "statement")
		index := c.eval(s, arg[1])
		if index.lo < 1 || index.hi > math.MaxInt32 {
			c.stop("invalid bind index")
		}
		c.eval(s, arg[2])
	case types.SQLiteCallReset, types.SQLiteCallClearBindings, types.SQLiteCallStep:
		c.live(s, arg[0], "statement")
	default:
		c.stop("unsupported SQLite call")
	}
	// An error or boolean result can go either way.
	return value{hi: 1}
}

// JSON accessors are total on a document's values including absent
// fields. Missing array entries yield a null value in the Trux runtime.
func (c *checker) json(s scope, x *ir.JSONCallExpr) value {
	switch x.Kind {
	case types.JSONCallNewDoc:
		return value{native: &handle{"mutable document", -1, -1}, hi: 2}
	case types.JSONCallNewObject:
		doc := c.live(s, x.Args[0], "mutable document")
		return value{native: &handle{"object", -1, doc}}
	case types.JSONCallWrite:
		doc := c.live(s, x.Args[0], "root document")
		return value{hi: s[doc].v.hi}
	case types.JSONCallIsObject, types.JSONCallIsArray, types.JSONCallGetFloat:
		c.live(s, x.Args[0], "JSON value")
		return c.domain(x.Type(), 0)
	case types.JSONCallRoot:
		c.live(s, x.Args[0], "document")
	case types.JSONCallEncodeMap:
		c.dictionary(s, x.Args[0])
		return c.domain(ast.StringType, 0)
	case types.JSONCallGet, types.JSONCallAt, types.JSONCallLen, types.JSONCallGetString, types.JSONCallGetInt, types.JSONCallFieldString, types.JSONCallFieldInt:
		c.live(s, x.Args[0], "JSON value")
		for _, a := range x.Args[1:] {
			c.eval(s, a)
		}
		if x.Kind == types.JSONCallLen {
			return value{hi: math.MaxInt64}
		}
		if x.Type() == ast.StringType || x.Type() == ast.IntType {
			return c.domain(x.Type(), 0)
		}
	default:
		c.stop("unsupported JSON operation")
	}
	return value{native: &handle{"JSON value", -1, -1}}
}

// A mutable document accepts one root object. For compact JSON allow
// six bytes per input byte (a Unicode escape), plus delimiters and the
// largest scalar representation. Writing may also return an empty string.
func (c *checker) editJSON(s scope, x *ir.JSONCallExpr) {
	if len(x.Args) < 2 {
		c.stop("expected JSON object update")
	}
	obj := c.live(s, x.Args[1], "object")
	kind := "root document"
	if x.Kind == types.JSONCallSetRoot {
		kind = "mutable document"
	}
	doc := c.live(s, x.Args[0], kind)
	if s[obj].v.native.parent != doc {
		c.stop("object belongs to another document")
	}
	if x.Kind == types.JSONCallSetRoot {
		s[doc].v.native = &handle{"root document", -1, obj}
		return
	}
	if s[doc].v.native.parent != obj {
		c.stop("expected root object")
	}
	switch x.Kind {
	case types.JSONCallAddString, types.JSONCallAddInt, types.JSONCallAddBool:
		key, v := c.eval(s, x.Args[2]), c.eval(s, x.Args[3])
		if key.hi > 1<<30 || x.Kind == types.JSONCallAddString && v.hi > 1<<30 {
			c.stop("unbounded JSON field")
		}
		size := int64(32) + 6*key.hi
		if x.Kind == types.JSONCallAddString {
			size += 6 * v.hi
		}
		if size+s[doc].v.hi > 1<<30 {
			c.stop("unbounded JSON document")
		}
		s[doc].v.hi += size
	default:
		c.stop("unsupported JSON object update")
	}
}
