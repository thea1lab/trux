package c

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
)

func (e *funcEmitter) emitForRangeStmt(out *bytes.Buffer, stmt *ir.ForRangeStmt, level int, opts Options) error {
	indent := strings.Repeat("    ", level)
	source, err := e.emitOrderedExpr(stmt.Iterable, e.scratch)
	if err != nil {
		return err
	}
	typ := stmt.Iterable.Type()
	col, err := e.newTemp(typ, source.value)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "%s{\n", indent)
	e.writePrelude(out, indent+"    ", source.prelude)
	fmt.Fprintf(out, "%s    %s\n", indent, col.decl)
	// Each loop introduces its own scope for the hidden cursor and bound.
	const idx = "trux_range_idx"
	limit := "rt_checked_len_i64(" + col.name + ".len)"
	values := []string{idx}
	var lookup string
	switch t := typ.(type) {
	case *ast.MapType:
		name, err := mapRuntimeName(t)
		if err != nil {
			return err
		}
		keysType := &ast.ListType{Elem: t.Key}
		keys, err := e.newTemp(keysType, fmt.Sprintf("rt_map_%s_keys(%s, %s)", name, e.scratch, col.name))
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "%s    %s\n", indent, keys.decl)
		limit = "rt_checked_len_i64(" + keys.name + "->len)"
		get, err := collectionHelper("get", keysType)
		if err != nil {
			return err
		}
		key, err := e.newTemp(t.Key, get+"("+keys.name+", "+idx+")")
		if err != nil {
			return err
		}
		val, err := e.newTemp(t.Value, fmt.Sprintf("rt_map_%s_get_ok(%s, %s, &trux_found)", name, col.name, key.name))
		if err != nil {
			return err
		}
		lookup = fmt.Sprintf("%s bool trux_found; %s if (!trux_found) continue; (void)%s;", key.decl, val.decl, val.name)
		values = []string{key.name, val.name}
	default:
		if !ast.TypeEqual(typ, ast.IntType) {
			get := "rt_string_index"
			if !ast.TypeEqual(typ, ast.StringType) {
				get, err = collectionHelper("get", typ)
				if err != nil {
					return err
				}
			}
			if _, ok := typ.(*ast.ListType); ok {
				limit = "rt_checked_len_i64(" + col.name + "->len)"
				lookup = fmt.Sprintf("if ((size_t)%s >= %s->len) break;", idx, col.name)
			}
			values = append(values, get+"("+col.name+", "+idx+")")
			if len(stmt.Bindings) == 1 {
				values = values[1:]
			}
		} else {
			limit = col.name
		}
	}
	fmt.Fprintf(out, "%s    int64_t trux_limit = %s;\n%s    for (int64_t %s = 0; %s < trux_limit; ++%s) {\n", indent, limit, indent, idx, idx, idx)
	inner := indent + "        "
	if lookup != "" {
		fmt.Fprintln(out, inner+lookup)
	}
	rewind := e.scratch == frameArena && e.memory.LoopByStmt[stmt].Rewinds
	if rewind {
		fmt.Fprintf(out, "%srt_arena_mark trux_mark = rt_arena_mark_current(%s);\n", inner, e.scratch)
	}
	if e.program.UsesCUDA() {
		fmt.Fprintf(out, "%srt_gpu_scope trux_gpu_iteration(%t);\n", inner, isolatedGPUIteration(e.program, stmt.Body, nil, nil))
	}
	for i, b := range stmt.Bindings {
		if b.Name == "_" {
			continue
		}
		ct, err := emitType(b.Type)
		if err != nil {
			return err
		}
		e.emitLocal(out, inner, ct, b.Name, values[i], b.Local)
	}
	label := e.pushLoop()
	defer e.popLoop()
	fmt.Fprintln(out, inner+"{")
	if err := e.emitStmts(out, stmt.Body, level+3, opts); err != nil {
		return err
	}
	fmt.Fprintln(out, inner+"}")
	if loopHasContinue(stmt.Body) {
		fmt.Fprintln(out, inner+label+": (void)0;")
	}
	if rewind {
		fmt.Fprintf(out, "%srt_arena_rewind(%s, trux_mark);\n", inner, e.scratch)
	}
	fmt.Fprintf(out, "%s    }\n%s}\n", indent, indent)
	return nil
}
