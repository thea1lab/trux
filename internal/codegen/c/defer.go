package c

import (
	"bytes"
	"fmt"

	"github.com/claudioscheer/trux/internal/ir"
)

func collectDefers(stmts []ir.Stmt, out *[]*ir.DeferStmt, ids map[*ir.DeferStmt]int) {
	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case *ir.DeferStmt:
			id := len(*out)
			*out = append(*out, s)
			ids[s] = id
			setDeferArgIDs(s.Action, id)
		case *ir.IfStmt:
			collectDefers(s.Then, out, ids)
			collectDefers(s.Else, out, ids)
		case *ir.SwitchStmt:
			for _, sc := range s.Cases {
				collectDefers(sc.Body, out, ids)
			}
		case *ir.ForStmt:
			collectDefers(s.Body, out, ids)
		case *ir.ForRangeStmt:
			collectDefers(s.Body, out, ids)
		}
	}
}

func setDeferArgIDs(stmt ir.Stmt, id int) {
	mark := func(e ir.Expr) {
		if d, ok := e.(*ir.DeferArgExpr); ok {
			d.DeferID = id
		}
	}
	markSlice := func(items []ir.Expr) {
		for _, e := range items {
			mark(e)
		}
	}
	switch s := stmt.(type) {
	case *ir.PrintStmt:
		markSlice(s.Args)
	case *ir.AssertStmt:
		mark(s.Condition)
		mark(s.Message)
	case *ir.AppendStmt:
		mark(s.List)
		mark(s.Value)
	case *ir.ReserveStmt:
		mark(s.List)
		mark(s.Capacity)
	case *ir.DeleteStmt:
		mark(s.Map)
		mark(s.Key)
	case *ir.GPUCopyStmt:
		mark(s.First)
		mark(s.Second)
	case *ir.GPUFreeStmt:
		mark(s.Buffer)
	case *ir.GPUMountStmt:
		mark(s.Path)
	case *ir.GPUWorkspaceStmt:
		mark(s.Name)
		mark(s.Count)
	case *ir.GPULaunchStmt:
		markSlice(s.Dims)
		markSlice(s.Args)
	case *ir.TimeSleepStmt:
		mark(s.Millis)
	case *ir.HTTPSetStmt:
		mark(s.Request)
		mark(s.Key)
		mark(s.Val)
	case *ir.HTTPSetHeaderStmt:
		mark(s.Request)
		mark(s.Name)
		mark(s.Val)
	case *ir.HTTPTextStmt:
		mark(s.Request)
		mark(s.Status)
		mark(s.Body)
	case *ir.HTTPJSONStmt:
		mark(s.Request)
		mark(s.Status)
		mark(s.Body)
	case *ir.HTTPStatusStmt:
		mark(s.Request)
		mark(s.Status)
	case *ir.HTTPRespondStmt:
		mark(s.Request)
		mark(s.Status)
		mark(s.ContentType)
		mark(s.Body)
	case *ir.WriteFileStmt:
		mark(s.Path)
		mark(s.Contents)
	case *ir.WriteCSVStmt:
		mark(s.Path)
		mark(s.Cells)
		mark(s.Columns)
	case *ir.WritePPMStmt:
		mark(s.Path)
		mark(s.Width)
		mark(s.Height)
		mark(s.Pixels)
	case *ir.ExprStmt:
		switch e := s.Expr.(type) {
		case *ir.CallExpr:
			mark(e.Callback)
			markSlice(e.Args)
		case *ir.ListRemoveExpr:
			mark(e.List)
			mark(e.Index)
		case *ir.PopExpr:
			mark(e.List)
		case *ir.RemoveExpr:
			mark(e.Path)
		case *ir.CreateDirExpr:
			mark(e.Path)
		case *ir.WriteFileExpr:
			mark(e.Path)
			mark(e.Contents)
		case *ir.WriteCSVExpr:
			mark(e.Path)
			mark(e.Cells)
			mark(e.Columns)
		case *ir.WritePPMExpr:
			mark(e.Path)
			mark(e.Width)
			mark(e.Height)
			mark(e.Pixels)
		case *ir.ReadFileExpr:
			mark(e.Path)
		case *ir.ReadDirExpr:
			mark(e.Path)
		case *ir.ReadCSVExpr:
			mark(e.Path)
			mark(e.Columns)
		case *ir.ReadPPMExpr:
			mark(e.Path)
		case *ir.PathQueryExpr:
			mark(e.Path)
		case *ir.SQLiteCallExpr:
			markSlice(e.Args)
		case *ir.JSONCallExpr:
			markSlice(e.Args)
		case *ir.JWTCallExpr:
			markSlice(e.Args)
		case *ir.StringsCallExpr:
			markSlice(e.Args)
		case *ir.StrconvCallExpr:
			markSlice(e.Args)
		case *ir.FmtCallExpr:
			markSlice(e.Args)
		case *ir.OSCallExpr:
			markSlice(e.Args)
		case *ir.BytesCallExpr:
			markSlice(e.Args)
		case *ir.SortCallExpr:
			markSlice(e.Args)
		case *ir.RandCallExpr:
			markSlice(e.Args)
		case *ir.TestingCallExpr:
			markSlice(e.Args)
		case *ir.NetCallExpr:
			markSlice(e.Args)
		case *ir.MathCallExpr:
			mark(e.Arg)
		case *ir.ErrorsNewExpr:
			mark(e.Message)
		case *ir.ErrorsMessageExpr:
			mark(e.Err)
		case *ir.CloneExpr:
			mark(e.Value)
		case *ir.LenExpr:
			mark(e.Value)
		case *ir.CapExpr:
			mark(e.Value)
		case *ir.KeysExpr:
			mark(e.Map)
		case *ir.ValuesExpr:
			mark(e.Map)
		case *ir.GPUAllocExpr:
			mark(e.Len)
		case *ir.TensorExpr:
			for _, arg := range e.Args {
				mark(arg)
			}
		case *ir.GPUViewExpr:
			mark(e.Buffer)
			mark(e.Start)
			mark(e.End)
		case *ir.GPUReduceExpr:
			mark(e.Buffer)
		case *ir.GPUFromExpr:
			mark(e.Host)
		}
	}
}

func emitDeferPrologue(out *bytes.Buffer, defers []*ir.DeferStmt) error {
	if len(defers) == 0 {
		return nil
	}
	fmt.Fprintln(out, "    typedef struct trux_defer_entry {")
	fmt.Fprintln(out, "        struct trux_defer_entry* prev;")
	fmt.Fprintln(out, "        int32_t id;")
	fmt.Fprintln(out, "        union {")
	fmt.Fprintln(out, "            uint8_t _empty;")
	for id, d := range defers {
		if len(d.Args) == 0 {
			continue
		}
		fmt.Fprintln(out, "            struct {")
		for idx, arg := range d.Args {
			cType, err := emitType(arg.Type())
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "                %s a%d;\n", cType, idx)
		}
		fmt.Fprintf(out, "            } d%d;\n", id)
	}
	fmt.Fprintln(out, "        } args;")
	fmt.Fprintln(out, "    } trux_defer_entry;")
	fmt.Fprintln(out, "    trux_defer_entry* trux_defer_head = NULL;")
	return nil
}

func (e *funcEmitter) emitDeferPush(out *bytes.Buffer, stmt *ir.DeferStmt, indent string) error {
	id, ok := e.deferIDs[stmt]
	if !ok {
		return fmt.Errorf("missing defer id")
	}
	fmt.Fprintf(out, "%s{\n", indent)
	argVals := make([]string, len(stmt.Args))
	for i, arg := range stmt.Args {
		emitted, err := e.emitOrderedExpr(arg, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent+"    ", emitted.prelude)
		tmp, err := e.newTemp(arg.Type(), emitted.value)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "%s    %s\n", indent, tmp.decl)
		argVals[i] = tmp.name
	}
	fmt.Fprintf(out, "%s    trux_defer_entry* trux_dn = (trux_defer_entry*)rt_arena_alloc(%s, sizeof(trux_defer_entry));\n", indent, e.scratch)
	fmt.Fprintf(out, "%s    trux_dn->id = %d;\n", indent, id)
	for i, val := range argVals {
		fmt.Fprintf(out, "%s    trux_dn->args.d%d.a%d = %s;\n", indent, id, i, val)
	}
	fmt.Fprintf(out, "%s    trux_dn->prev = trux_defer_head;\n", indent)
	fmt.Fprintf(out, "%s    trux_defer_head = trux_dn;\n", indent)
	fmt.Fprintf(out, "%s}\n", indent)
	return nil
}

func (e *funcEmitter) emitDeferCleanup(out *bytes.Buffer, defers []*ir.DeferStmt, opts Options) error {
	if len(defers) == 0 {
		return nil
	}
	fmt.Fprintln(out, "    for (trux_defer_entry* trux_dn = trux_defer_head; trux_dn != NULL; trux_dn = trux_dn->prev) {")
	fmt.Fprintln(out, "        switch (trux_dn->id) {")
	for id, d := range defers {
		fmt.Fprintf(out, "        case %d:\n", id)
		fmt.Fprintln(out, "            {")
		if err := e.emitStmt(out, d.Action, 4, opts); err != nil {
			return err
		}
		fmt.Fprintln(out, "            }")
		fmt.Fprintln(out, "            break;")
	}
	fmt.Fprintln(out, "        }")
	fmt.Fprintln(out, "    }")
	return nil
}
