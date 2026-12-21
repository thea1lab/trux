package c

import (
	"fmt"
	"strings"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
	semtypes "github.com/claudioscheer/trux/internal/types"
)

func (e *funcEmitter) emitLValue(expr ir.Expr, targetArena string) (emittedExpr, error) {
	switch expr := expr.(type) {
	case *ir.IdentExpr:
		return emittedExpr{value: localValue(expr.Name, expr.Local)}, nil
	case *ir.UnaryExpr:
		if expr.Operator == "*" {
			op, err := e.emitOrderedOperand(expr.Operand, targetArena)
			if err != nil {
				return emittedExpr{}, err
			}
			elemCType, err := emitType(expr.Type())
			if err != nil {
				return emittedExpr{}, err
			}
			val := fmt.Sprintf("(*((%s*)rt_check_not_null_at(%s, %s, %d, %d)))",
				elemCType,
				op.value,
				cStringLiteral(sourcePath(expr.Pos.File, e.opts.SourceRoot)),
				expr.Pos.Line,
				expr.Pos.Column,
			)
			return emittedExpr{prelude: op.prelude, value: val}, nil
		}
	case *ir.FieldExpr:
		if ptrType, ok := expr.Object.Type().(*ast.PointerType); ok {
			obj, err := e.emitOrderedOperand(expr.Object, targetArena)
			if err != nil {
				return emittedExpr{}, err
			}
			structCType, err := emitType(ptrType.Elem)
			if err != nil {
				return emittedExpr{}, err
			}
			val := fmt.Sprintf("(((%s*)rt_check_not_null_at(%s, %s, %d, %d))->%s)",
				structCType,
				obj.value,
				cStringLiteral(sourcePath(expr.Pos.File, e.opts.SourceRoot)),
				expr.Pos.Line,
				expr.Pos.Column,
				mangleIdent(expr.Field),
			)
			return emittedExpr{prelude: obj.prelude, value: val}, nil
		}
		obj, err := e.emitLValue(expr.Object, targetArena)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: obj.prelude, value: fmt.Sprintf("(%s.%s)", obj.value, mangleIdent(expr.Field))}, nil
	case *ir.IndexExpr:
		collection, err := e.emitOrderedOperand(expr.Collection, targetArena)
		if err != nil {
			return emittedExpr{}, err
		}
		index, err := e.emitOrderedOperand(expr.Index, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		addrFn, err := collectionHelper("addr", expr.Collection.Type())
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: joinPreludes(collection, index), value: fmt.Sprintf("(*%s(%s, %s))", addrFn, collection.value, index.value)}, nil
	}
	return e.emitOrderedOperand(expr, targetArena)
}

func (e *funcEmitter) emitDefaultValue(typ ast.Type, targetArena string) (string, error) {
	return emitDefaultValueForProgram(e.program, typ, targetArena)
}

func emitCondition(expr ir.Expr) (string, error) {
	condition, err := emitExpr(expr, frameArena)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(condition, "(") && strings.HasSuffix(condition, ")") {
		return condition[1 : len(condition)-1], nil
	}
	return condition, nil
}

func (e *funcEmitter) emitCondition(expr ir.Expr) (emittedExpr, error) {
	condition, err := e.emitOrderedExpr(expr, e.scratch)
	if err != nil {
		return emittedExpr{}, err
	}
	condition.value = trimParens(condition.value)
	return condition, nil
}

func (e *funcEmitter) emitAggregateOperand(expr ir.Expr, arena string) (emittedExpr, error) {
	value, err := e.emitOrderedOperand(expr, arena)
	if _, ok := expr.Type().(*ast.GPUBufferType); ok {
		value.value = "rt_gpu_store(" + value.value + ")"
	}
	return value, err
}

// Selecting a durable allocator only affects new allocations. An existing
// local (or a literal containing one) can still point into the callee frame.
// Copy it before publishing it through a pointer or a mutable parameter.
func (e *funcEmitter) emitStoredOperand(expr ir.Expr, arena string) (emittedExpr, error) {
	if _, ok := expr.Type().(*ast.GPUBufferType); ok {
		return e.emitAggregateOperand(expr, arena)
	}
	if arena == e.scratch || !ir.NeedsDurableCopy(expr) {
		return e.emitOrderedOperand(expr, arena)
	}
	if ir.AllocatesDirectlyInTargetArena(expr) {
		return e.emitOrderedOperand(expr, arena)
	}
	value, err := e.emitOrderedOperand(expr, e.scratch)
	if err != nil {
		return emittedExpr{}, err
	}
	value.value, err = emitClone(expr.Type(), arena, value.value)
	return value, err
}

func (e *funcEmitter) emitOrderedOperand(expr ir.Expr, targetArena string) (emittedExpr, error) {
	value, err := e.emitOrderedExpr(expr, targetArena)
	if err != nil {
		return emittedExpr{}, err
	}
	if !exprHasSideEffect(expr) {
		return value, nil
	}

	tmp, err := e.newTemp(expr.Type(), value.value)
	if err != nil {
		return emittedExpr{}, err
	}
	value.prelude = append(value.prelude, tmp.decl)
	value.value = tmp.name
	return value, nil
}

func (e *funcEmitter) emitOrderedExpr(expr ir.Expr, targetArena string) (emittedExpr, error) {
	switch expr := expr.(type) {
	case *ir.ArrayLiteral:
		values, err := e.emitOrderedValueArray(expr.Elements, targetArena)
		if err != nil {
			return emittedExpr{}, err
		}
		ctor, err := collectionHelper("from_values", expr.Type())
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: values.prelude, value: fmt.Sprintf("%s(%s, %s, %d)", ctor, targetArena, values.value, len(expr.Elements))}, nil
	case *ir.ListLiteral:
		values, err := e.emitOrderedValueArray(expr.Elements, targetArena)
		if err != nil {
			return emittedExpr{}, err
		}
		ctor, err := listHelper("from_values", expr.Type())
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: values.prelude, value: fmt.Sprintf("%s(%s, %s, %d)", ctor, targetArena, values.value, len(expr.Elements))}, nil
	case *ir.StructLiteral:
		st := expr.Type().(*ast.StructType)
		cType, err := emitType(st)
		if err != nil {
			return emittedExpr{}, err
		}
		sig, ok := e.program.Structs[st.TargetName()]
		if !ok {
			return emittedExpr{}, fmt.Errorf("unknown struct %s", st.TargetName())
		}
		provided := make(map[string]string, len(expr.Fields))
		var prelude []string
		for _, f := range expr.Fields {
			val, err := e.emitAggregateOperand(f.Value, targetArena)
			if err != nil {
				return emittedExpr{}, err
			}
			prelude = append(prelude, val.prelude...)
			provided[f.Name] = val.value
		}
		if len(sig.Fields) == 0 {
			return emittedExpr{prelude: prelude, value: fmt.Sprintf("RT_LIT(%s, 0)", cType)}, nil
		}
		fieldVals := make([]string, 0, len(sig.Fields))
		for _, declField := range sig.Fields {
			if val, ok := provided[declField.Name]; ok {
				fieldVals = append(fieldVals, val)
			} else {
				defVal, err := e.emitDefaultValue(declField.Type, targetArena)
				if err != nil {
					return emittedExpr{}, err
				}
				fieldVals = append(fieldVals, defVal)
			}
		}
		return emittedExpr{prelude: prelude, value: fmt.Sprintf("RT_LIT(%s, %s)", cType, strings.Join(fieldVals, ", "))}, nil
	case *ir.MapLiteral:
		mt := expr.Type().(*ast.MapType)
		mapName, err := mapRuntimeName(mt)
		if err != nil {
			return emittedExpr{}, err
		}
		tmp, err := e.newTemp(expr.Type(), fmt.Sprintf("rt_map_%s_new(%s, %d)", mapName, targetArena, len(expr.Entries)))
		if err != nil {
			return emittedExpr{}, err
		}
		prelude := []string{tmp.decl}
		for _, entry := range expr.Entries {
			k, err := e.emitOrderedOperand(entry.Key, targetArena)
			if err != nil {
				return emittedExpr{}, err
			}
			v, err := e.emitAggregateOperand(entry.Value, targetArena)
			if err != nil {
				return emittedExpr{}, err
			}
			prelude = append(prelude, k.prelude...)
			prelude = append(prelude, v.prelude...)
			prelude = append(prelude, fmt.Sprintf("rt_map_%s_set(%s, %s, %s);", mapName, tmp.name, k.value, v.value))
		}
		return emittedExpr{prelude: prelude, value: tmp.name}, nil
	case *ir.NewExpr:
		elemCType, err := emitType(expr.ElemType)
		if err != nil {
			return emittedExpr{}, err
		}
		defVal, err := e.emitDefaultValue(expr.ElemType, targetArena)
		if err != nil {
			return emittedExpr{}, err
		}
		ptrName := fmt.Sprintf("trux_tmp_%d", e.temp)
		e.temp++
		prelude := []string{
			fmt.Sprintf("%s* %s = (%s*)rt_arena_alloc(%s, sizeof(%s));", elemCType, ptrName, elemCType, targetArena, elemCType),
			fmt.Sprintf("*%s = %s;", ptrName, defVal),
		}
		return emittedExpr{prelude: prelude, value: ptrName}, nil
	case *ir.MakeExpr:
		if mt, ok := expr.Type().(*ast.MapType); ok {
			mapName, err := mapRuntimeName(mt)
			if err != nil {
				return emittedExpr{}, err
			}
			if expr.Len == nil {
				return emittedExpr{value: fmt.Sprintf("rt_map_%s_new(%s, 0)", mapName, targetArena)}, nil
			}
			length, err := e.emitOrderedOperand(expr.Len, e.scratch)
			if err != nil {
				return emittedExpr{}, err
			}
			return emittedExpr{prelude: length.prelude, value: fmt.Sprintf("rt_map_%s_new(%s, %s)", mapName, targetArena, length.value)}, nil
		}
		length, err := e.emitOrderedOperand(expr.Len, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		makeFn, err := sliceMakeHelper(expr.Type())
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: length.prelude, value: fmt.Sprintf("%s(%s, %s)", makeFn, targetArena, length.value)}, nil
	case *ir.CloneExpr:
		value, err := e.emitOrderedOperand(expr.Value, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		cloned, err := emitClone(expr.Value.Type(), targetArena, value.value)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: value.prelude, value: cloned}, nil
	case *ir.ReadFileExpr:
		path, err := e.emitOrderedOperand(expr.Path, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: path.prelude, value: fmt.Sprintf("rt_read_file(%s, %s)", targetArena, path.value)}, nil
	case *ir.CreateDirExpr:
		path, err := e.emitOrderedOperand(expr.Path, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: path.prelude, value: fmt.Sprintf("rt_create_dir(%s, %s)", targetArena, path.value)}, nil
	case *ir.RemoveExpr:
		path, err := e.emitOrderedOperand(expr.Path, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: path.prelude, value: fmt.Sprintf("rt_remove(%s, %s)", targetArena, path.value)}, nil
	case *ir.ReadDirExpr:
		path, err := e.emitOrderedOperand(expr.Path, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: path.prelude, value: fmt.Sprintf("rt_read_dir(%s, %s)", targetArena, path.value)}, nil
	case *ir.PathQueryExpr:
		path, err := e.emitOrderedOperand(expr.Path, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		switch expr.Kind {
		case semtypes.IOCallExists:
			return emittedExpr{prelude: path.prelude, value: fmt.Sprintf("rt_exists(%s)", path.value)}, nil
		case semtypes.IOCallIsFile:
			return emittedExpr{prelude: path.prelude, value: fmt.Sprintf("rt_is_file(%s)", path.value)}, nil
		case semtypes.IOCallIsDir:
			return emittedExpr{prelude: path.prelude, value: fmt.Sprintf("rt_is_dir(%s)", path.value)}, nil
		default:
			return emittedExpr{}, fmt.Errorf("unsupported path query expression %s", expr.Kind)
		}
	case *ir.ErrorsNewExpr:
		msgArena := e.scratch
		if ir.ExprSafeForDirectTarget(expr.Message) {
			msgArena = targetArena
		}
		msg, err := e.emitOrderedOperand(expr.Message, msgArena)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: msg.prelude, value: fmt.Sprintf("rt_error_new(%s, %s)", targetArena, msg.value)}, nil
	case *ir.ErrorsMessageExpr:
		errVal, err := e.emitOrderedOperand(expr.Err, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: errVal.prelude, value: fmt.Sprintf("rt_error_message(%s)", errVal.value)}, nil
	case *ir.ReadCSVExpr:
		path, err := e.emitOrderedOperand(expr.Path, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		columns, err := e.emitOrderedOperand(expr.Columns, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: joinPreludes(path, columns), value: fmt.Sprintf("rt_read_csv(%s, %s, %s)", targetArena, path.value, columns.value)}, nil
	case *ir.WriteFileExpr:
		path, err := e.emitOrderedOperand(expr.Path, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		contents, err := e.emitOrderedOperand(expr.Contents, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: joinPreludes(path, contents), value: fmt.Sprintf("rt_write_file(%s, %s, %s)", targetArena, path.value, contents.value)}, nil
	case *ir.WriteCSVExpr:
		path, err := e.emitOrderedOperand(expr.Path, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		cells, err := e.emitOrderedOperand(expr.Cells, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		columns, err := e.emitOrderedOperand(expr.Columns, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: joinPreludes(path, cells, columns), value: fmt.Sprintf("rt_write_csv(%s, %s, %s, %s)", targetArena, path.value, cells.value, columns.value)}, nil
	case *ir.WritePPMExpr:
		path, err := e.emitOrderedOperand(expr.Path, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		pixels, err := e.emitOrderedOperand(expr.Pixels, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		width, err := e.emitOrderedOperand(expr.Width, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		height, err := e.emitOrderedOperand(expr.Height, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: joinPreludes(path, pixels, width, height), value: fmt.Sprintf("rt_write_ppm(%s, %s, %s, %s, %s)", targetArena, path.value, pixels.value, width.value, height.value)}, nil
	case *ir.ImageDimensionExpr:
		path, err := e.emitOrderedOperand(expr.Path, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		switch expr.Kind {
		case semtypes.IOCallImageWidth:
			return emittedExpr{prelude: path.prelude, value: fmt.Sprintf("rt_image_width(%s)", path.value)}, nil
		case semtypes.IOCallImageHeight:
			return emittedExpr{prelude: path.prelude, value: fmt.Sprintf("rt_image_height(%s)", path.value)}, nil
		default:
			return emittedExpr{}, fmt.Errorf("unsupported image dimension expression %s", expr.Kind)
		}
	case *ir.ReadPPMExpr:
		path, err := e.emitOrderedOperand(expr.Path, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		if expr.Width != nil {
			w, err := e.emitOrderedOperand(expr.Width, e.scratch)
			if err != nil {
				return emittedExpr{}, err
			}
			h, err := e.emitOrderedOperand(expr.Height, e.scratch)
			if err != nil {
				return emittedExpr{}, err
			}
			return emittedExpr{prelude: joinPreludes(path, w, h), value: fmt.Sprintf("rt_read_ppm_sized(%s, %s, %s, %s)", targetArena, path.value, w.value, h.value)}, nil
		}
		return emittedExpr{prelude: path.prelude, value: fmt.Sprintf("rt_read_ppm(%s, %s)", targetArena, path.value)}, nil
	case *ir.HTTPRequestStringExpr:
		request, err := e.emitOrderedOperand(expr.Request, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		switch expr.Kind {
		case semtypes.HTTPCallMethod:
			return emittedExpr{prelude: request.prelude, value: fmt.Sprintf("rt_http_method(%s, %s)", targetArena, request.value)}, nil
		case semtypes.HTTPCallPath:
			return emittedExpr{prelude: request.prelude, value: fmt.Sprintf("rt_http_path(%s, %s)", targetArena, request.value)}, nil
		case semtypes.HTTPCallQuery:
			return emittedExpr{prelude: request.prelude, value: fmt.Sprintf("rt_http_query(%s, %s)", targetArena, request.value)}, nil
		case semtypes.HTTPCallBody:
			return emittedExpr{prelude: request.prelude, value: fmt.Sprintf("rt_http_body(%s, %s)", targetArena, request.value)}, nil
		case semtypes.HTTPCallHeader:
			name, err := e.emitOrderedOperand(expr.Name, e.scratch)
			if err != nil {
				return emittedExpr{}, err
			}
			return emittedExpr{prelude: joinPreludes(request, name), value: fmt.Sprintf("rt_http_header(%s, %s, %s)", targetArena, request.value, name.value)}, nil
		case semtypes.HTTPCallParam:
			name, err := e.emitOrderedOperand(expr.Name, e.scratch)
			if err != nil {
				return emittedExpr{}, err
			}
			return emittedExpr{prelude: joinPreludes(request, name), value: fmt.Sprintf("rt_http_param(%s, %s, %s)", targetArena, request.value, name.value)}, nil
		case semtypes.HTTPCallContext:
			name, err := e.emitOrderedOperand(expr.Name, e.scratch)
			if err != nil {
				return emittedExpr{}, err
			}
			return emittedExpr{prelude: joinPreludes(request, name), value: fmt.Sprintf("rt_http_context(%s, %s, %s)", targetArena, request.value, name.value)}, nil
		default:
			return emittedExpr{}, fmt.Errorf("unsupported HTTP request string expression %s", expr.Kind)
		}
	case *ir.GPUAllocExpr:
		e.gpuAllocation = true
		length, err := e.emitOrderedOperand(expr.Len, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		buf := expr.Type().(*ast.GPUBufferType)
		name, err := gpuElemName(buf.Elem)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: length.prelude, value: fmt.Sprintf("rt_gpu_alloc_%s(%s)", name, length.value)}, nil
	case *ir.GPUNameExpr:
		return e.emitGPUName(expr)
	case *ir.GPUCopyCountExpr:
		return emittedExpr{value: fmt.Sprintf("rt_gpu_%s()", expr.Kind)}, nil
	case *ir.GPUElapsedExpr:
		return emittedExpr{value: fmt.Sprintf("rt_gpu_elapsedMicros(%q, %q)", expr.Start, expr.End)}, nil
	case *ir.TensorExpr:
		if expr.Op == "matmul" || expr.Op == "transpose" || expr.Op == "add" {
			e.gpuAllocation = true
		}
		var prelude, args []string
		for _, arg := range expr.Args {
			val, err := e.emitOrderedOperand(arg, e.scratch)
			if err != nil {
				return emittedExpr{}, err
			}
			prelude = append(prelude, val.prelude...)
			args = append(args, val.value)
		}
		return emittedExpr{prelude: prelude, value: "rt_tensor_" + expr.Op + "(" + strings.Join(args, ", ") + ")"}, nil
	case *ir.GPUViewExpr:
		var prelude, args []string
		for _, arg := range []ir.Expr{expr.Buffer, expr.Start, expr.End} {
			value, err := e.emitOrderedOperand(arg, e.scratch)
			if err != nil {
				return emittedExpr{}, err
			}
			prelude = append(prelude, value.prelude...)
			args = append(args, value.value)
		}
		return emittedExpr{prelude: prelude, value: "rt_gpu_slice(" + strings.Join(args, ", ") + ")"}, nil
	case *ir.GPUReduceExpr:
		buffer, err := e.emitOrderedOperand(expr.Buffer, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: buffer.prelude, value: fmt.Sprintf("rt_gpu_%s(%s)", expr.Kind, buffer.value)}, nil
	case *ir.GPUFromExpr:
		e.gpuAllocation = true
		host, err := e.emitOrderedOperand(expr.Host, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		buf := expr.Type().(*ast.GPUBufferType)
		elem, err := gpuElemName(buf.Elem)
		if err != nil {
			return emittedExpr{}, err
		}
		tmp, err := e.newTemp(expr.Type(), fmt.Sprintf("rt_gpu_alloc_%s((int64_t)%s.len)", elem, host.value))
		if err != nil {
			return emittedExpr{}, err
		}
		prelude := append(append([]string{}, host.prelude...), tmp.decl)
		prelude = append(prelude, fmt.Sprintf("rt_gpu_copy_to_device_%s(%s, %s);", elem, host.value, tmp.name))
		return emittedExpr{prelude: prelude, value: tmp.name}, nil
	case *ir.CallExpr:
		switch typ := expr.Type().(type) {
		case *ast.GPUBufferType:
			e.gpuAllocation = true
		case *ast.TupleType:
			for _, field := range typ.Types {
				if _, ok := field.(*ast.GPUBufferType); ok {
					e.gpuAllocation = true
				}
			}
		}
		args := make([]emittedExpr, 0, len(expr.Args)+1)
		callResultArena := e.scratch
		if isDynamicType(expr.Type()) {
			callResultArena = targetArena
		}
		for _, arg := range expr.Args {
			argArena := e.scratch
			if isDynamicType(expr.Type()) && isDynamicType(arg.Type()) {
				argArena = callResultArena
			}
			emitArg, err := e.emitOrderedOperand(arg, argArena)
			if err != nil {
				return emittedExpr{}, err
			}
			args = append(args, emitArg)
		}
		values := []string{"trux_ctx", callResultArena}
		var prelude []string
		for _, arg := range args {
			prelude = append(prelude, arg.prelude...)
			values = append(values, arg.value)
		}
		target := mangleFunc(expr.Callee)
		if expr.Callback != nil {
			var err error
			target, err = emitExpr(expr.Callback, callResultArena)
			if err != nil {
				return emittedExpr{}, err
			}
		}
		return emittedExpr{prelude: prelude, value: fmt.Sprintf("%s(%s)", target, strings.Join(values, ", "))}, nil
	case *ir.SQLiteCallExpr:
		args := make([]emittedExpr, 0, len(expr.Args))
		callResultArena := e.scratch
		if isDynamicType(expr.Type()) {
			callResultArena = targetArena
		}
		for _, arg := range expr.Args {
			argArena := e.scratch
			if isDynamicType(expr.Type()) && isDynamicType(arg.Type()) {
				argArena = callResultArena
			}
			emitArg, err := e.emitOrderedOperand(arg, argArena)
			if err != nil {
				return emittedExpr{}, err
			}
			args = append(args, emitArg)
		}
		values := []string{callResultArena}
		var prelude []string
		for _, arg := range args {
			prelude = append(prelude, arg.prelude...)
			values = append(values, arg.value)
		}
		fnName := sqliteRuntimeFnName(expr.Kind)
		return emittedExpr{prelude: prelude, value: fmt.Sprintf("%s(%s)", fnName, strings.Join(values, ", "))}, nil
	case *ir.JSONCallExpr:
		callResultArena := e.scratch
		if isDynamicType(expr.Type()) {
			callResultArena = targetArena
		}
		var args []emittedExpr
		for _, arg := range expr.Args {
			argArena := e.scratch
			if isDynamicType(expr.Type()) && isDynamicType(arg.Type()) {
				argArena = callResultArena
			}
			emitArg, err := e.emitOrderedOperand(arg, argArena)
			if err != nil {
				return emittedExpr{}, err
			}
			args = append(args, emitArg)
		}
		values := []string{callResultArena}
		var prelude []string
		for _, arg := range args {
			prelude = append(prelude, arg.prelude...)
			values = append(values, arg.value)
		}
		fnName := jsonRuntimeFnName(expr.Kind)
		return emittedExpr{prelude: prelude, value: fmt.Sprintf("%s(%s)", fnName, strings.Join(values, ", "))}, nil
	case *ir.JWTCallExpr:
		callResultArena := e.scratch
		if isDynamicType(expr.Type()) {
			callResultArena = targetArena
		}
		var jwtArgs []emittedExpr
		for _, arg := range expr.Args {
			argArena := e.scratch
			if isDynamicType(expr.Type()) && isDynamicType(arg.Type()) {
				argArena = callResultArena
			}
			emitArg, err := e.emitOrderedOperand(arg, argArena)
			if err != nil {
				return emittedExpr{}, err
			}
			jwtArgs = append(jwtArgs, emitArg)
		}
		jwtValues := []string{callResultArena}
		var jwtPrelude []string
		for _, arg := range jwtArgs {
			jwtPrelude = append(jwtPrelude, arg.prelude...)
			jwtValues = append(jwtValues, arg.value)
		}
		return emittedExpr{prelude: jwtPrelude, value: fmt.Sprintf("%s(%s)", jwtRuntimeFnName(expr.Kind), strings.Join(jwtValues, ", "))}, nil
	case *ir.StringsCallExpr:
		callResultArena := e.scratch
		if stringsAllocatesInTarget(expr.Kind) {
			callResultArena = targetArena
		}
		values := []string{callResultArena}
		var prelude []string
		for _, arg := range expr.Args {
			emitArg, err := e.emitOrderedOperand(arg, e.scratch)
			if err != nil {
				return emittedExpr{}, err
			}
			prelude = append(prelude, emitArg.prelude...)
			values = append(values, emitArg.value)
		}
		return emittedExpr{prelude: prelude, value: fmt.Sprintf("%s(%s)", stringsRuntimeFnName(expr.Kind), strings.Join(values, ", "))}, nil
	case *ir.FFICallExpr:
		return e.emitFFI(expr, targetArena)
	case *ir.StrconvCallExpr:
		values := []string{targetArena}
		var prelude []string
		for _, arg := range expr.Args {
			emitArg, err := e.emitOrderedOperand(arg, e.scratch)
			if err != nil {
				return emittedExpr{}, err
			}
			prelude = append(prelude, emitArg.prelude...)
			values = append(values, emitArg.value)
		}
		return emittedExpr{prelude: prelude, value: fmt.Sprintf("%s(%s)", strconvRuntimeFnName(expr.Kind), strings.Join(values, ", "))}, nil
	case *ir.FmtCallExpr:
		var prelude []string
		if expr.Kind == semtypes.FmtCallPrintln {
			arrExpr, count := "NULL", 0
			if len(expr.Args) > 0 {
				var wrapped []string
				for i, arg := range expr.Args {
					emitArg, err := e.emitOrderedOperand(arg, e.scratch)
					if err != nil {
						return emittedExpr{}, err
					}
					prelude = append(prelude, emitArg.prelude...)
					wrapped = append(wrapped, emitFmtArgWrap(expr.ArgTypes[i], emitArg.value))
				}
				arrName := fmt.Sprintf("trux_fmt_args_%d", e.temp)
				e.temp++
				prelude = append(prelude, fmt.Sprintf("rt_fmt_arg %s[%d];", arrName, len(wrapped)))
				for idx, w := range wrapped {
					prelude = append(prelude, fmt.Sprintf("%s[%d] = %s;", arrName, idx, w))
				}
				arrExpr = arrName
				count = len(wrapped)
			}
			return emittedExpr{prelude: prelude, value: fmt.Sprintf("rt_fmt_println(%s, %s, %d)", e.scratch, arrExpr, count)}, nil
		}
		fmtArg, err := e.emitOrderedOperand(expr.Args[0], e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		prelude = append(prelude, fmtArg.prelude...)
		arrExpr, count := "NULL", 0
		if len(expr.Args) > 1 {
			var wrapped []string
			for i := 1; i < len(expr.Args); i++ {
				emitArg, err := e.emitOrderedOperand(expr.Args[i], e.scratch)
				if err != nil {
					return emittedExpr{}, err
				}
				prelude = append(prelude, emitArg.prelude...)
				wrapped = append(wrapped, emitFmtArgWrap(expr.ArgTypes[i], emitArg.value))
			}
			arrName := fmt.Sprintf("trux_fmt_args_%d", e.temp)
			e.temp++
			prelude = append(prelude, fmt.Sprintf("rt_fmt_arg %s[%d];", arrName, len(wrapped)))
			for idx, w := range wrapped {
				prelude = append(prelude, fmt.Sprintf("%s[%d] = %s;", arrName, idx, w))
			}
			arrExpr = arrName
			count = len(wrapped)
		}
		if expr.Kind == semtypes.FmtCallSprintf {
			return emittedExpr{prelude: prelude, value: fmt.Sprintf("rt_fmt_sprintf(%s, %s, %s, %d)", targetArena, fmtArg.value, arrExpr, count)}, nil
		}
		return emittedExpr{prelude: prelude, value: fmt.Sprintf("rt_fmt_printf(%s, %s, %s, %d)", e.scratch, fmtArg.value, arrExpr, count)}, nil
	case *ir.OSCallExpr:
		if expr.Kind == semtypes.OSCallExit {
			codeArg, err := e.emitOrderedOperand(expr.Args[0], e.scratch)
			if err != nil {
				return emittedExpr{}, err
			}
			return emittedExpr{prelude: codeArg.prelude, value: fmt.Sprintf("rt_os_exit(%s)", codeArg.value)}, nil
		}
		values := []string{targetArena}
		var prelude []string
		for _, arg := range expr.Args {
			emitArg, err := e.emitOrderedOperand(arg, e.scratch)
			if err != nil {
				return emittedExpr{}, err
			}
			prelude = append(prelude, emitArg.prelude...)
			values = append(values, emitArg.value)
		}
		return emittedExpr{prelude: prelude, value: fmt.Sprintf("%s(%s)", osRuntimeFnName(expr.Kind), strings.Join(values, ", "))}, nil
	case *ir.BytesCallExpr:
		var values []string
		if bytesAllocatesInTarget(expr.Kind) {
			values = append(values, targetArena)
		}
		var prelude []string
		for _, arg := range expr.Args {
			emitArg, err := e.emitOrderedOperand(arg, e.scratch)
			if err != nil {
				return emittedExpr{}, err
			}
			prelude = append(prelude, emitArg.prelude...)
			values = append(values, emitArg.value)
		}
		return emittedExpr{prelude: prelude, value: fmt.Sprintf("%s(%s)", bytesRuntimeFnName(expr.Kind), strings.Join(values, ", "))}, nil
	case *ir.SortCallExpr:
		colArg, err := e.emitOrderedOperand(expr.Args[0], e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		cType, err := emitType(expr.Args[0].Type())
		if err != nil {
			return emittedExpr{}, err
		}
		tmp := fmt.Sprintf("trux_sort_seq_%d", e.temp)
		e.temp++
		prelude := append([]string(nil), colArg.prelude...)
		prelude = append(prelude, fmt.Sprintf("%s %s;", cType, tmp))
		prelude = append(prelude, fmt.Sprintf("%s = %s;", tmp, colArg.value))
		dataExpr, lenExpr := collectionDataLenExpr(expr.Args[0].Type(), tmp)
		values := []string{dataExpr, lenExpr}
		for _, arg := range expr.Args[1:] {
			emitArg, err := e.emitOrderedOperand(arg, e.scratch)
			if err != nil {
				return emittedExpr{}, err
			}
			prelude = append(prelude, emitArg.prelude...)
			values = append(values, emitArg.value)
		}
		return emittedExpr{prelude: prelude, value: fmt.Sprintf("%s(%s)", sortRuntimeFnName(expr.Kind), strings.Join(values, ", "))}, nil
	case *ir.RandCallExpr:
		var prelude []string
		switch expr.Kind {
		case semtypes.RandCallNew:
			seedArg, err := e.emitOrderedOperand(expr.Args[0], e.scratch)
			if err != nil {
				return emittedExpr{}, err
			}
			return emittedExpr{prelude: seedArg.prelude, value: fmt.Sprintf("rt_rand_new(%s, %s)", targetArena, seedArg.value)}, nil
		case semtypes.RandCallShuffleInts, semtypes.RandCallShuffleFloats, semtypes.RandCallShuffleStrings:
			rngArg, err := e.emitOrderedOperand(expr.Args[0], e.scratch)
			if err != nil {
				return emittedExpr{}, err
			}
			colArg, err := e.emitOrderedOperand(expr.Args[1], e.scratch)
			if err != nil {
				return emittedExpr{}, err
			}
			cType, err := emitType(expr.Args[1].Type())
			if err != nil {
				return emittedExpr{}, err
			}
			tmp := fmt.Sprintf("trux_sort_seq_%d", e.temp)
			e.temp++
			prelude = append(prelude, rngArg.prelude...)
			prelude = append(prelude, colArg.prelude...)
			prelude = append(prelude, fmt.Sprintf("%s %s;", cType, tmp))
			prelude = append(prelude, fmt.Sprintf("%s = %s;", tmp, colArg.value))
			dataExpr, lenExpr := collectionDataLenExpr(expr.Args[1].Type(), tmp)
			return emittedExpr{prelude: prelude, value: fmt.Sprintf("%s(%s, %s, %s)", randRuntimeFnName(expr.Kind), rngArg.value, dataExpr, lenExpr)}, nil
		default:
			var values []string
			for _, arg := range expr.Args {
				emitArg, err := e.emitOrderedOperand(arg, e.scratch)
				if err != nil {
					return emittedExpr{}, err
				}
				prelude = append(prelude, emitArg.prelude...)
				values = append(values, emitArg.value)
			}
			return emittedExpr{prelude: prelude, value: fmt.Sprintf("%s(%s)", randRuntimeFnName(expr.Kind), strings.Join(values, ", "))}, nil
		}
	case *ir.TestingCallExpr:
		fileLit := cStringLiteral(sourcePath(expr.Pos.File, e.opts.SourceRoot))
		line := expr.Pos.Line
		col := expr.Pos.Column
		var prelude []string
		switch expr.Kind {
		case semtypes.TestingCallAssertEq, semtypes.TestingCallAssertNe:
			gotArg, err := e.emitOrderedOperand(expr.Args[0], e.scratch)
			if err != nil {
				return emittedExpr{}, err
			}
			wantArg, err := e.emitOrderedOperand(expr.Args[1], e.scratch)
			if err != nil {
				return emittedExpr{}, err
			}
			msgArg, err := e.emitOrderedOperand(expr.Args[2], e.scratch)
			if err != nil {
				return emittedExpr{}, err
			}
			cType, err := emitType(expr.ValueType)
			if err != nil {
				return emittedExpr{}, err
			}
			gotTmp := fmt.Sprintf("trux_tgot_%d", e.temp)
			e.temp++
			wantTmp := fmt.Sprintf("trux_twant_%d", e.temp)
			e.temp++
			prelude = append(prelude, gotArg.prelude...)
			prelude = append(prelude, fmt.Sprintf("%s %s;", cType, gotTmp))
			prelude = append(prelude, fmt.Sprintf("%s = %s;", gotTmp, gotArg.value))
			prelude = append(prelude, wantArg.prelude...)
			prelude = append(prelude, fmt.Sprintf("%s %s;", cType, wantTmp))
			prelude = append(prelude, fmt.Sprintf("%s = %s;", wantTmp, wantArg.value))
			prelude = append(prelude, msgArg.prelude...)
			var eqExpr string
			if ast.TypeEqual(expr.ValueType, ast.StringType) {
				eqExpr = fmt.Sprintf("rt_string_equal(%s, %s)", gotTmp, wantTmp)
			} else {
				eqExpr = fmt.Sprintf("(%s == %s)", gotTmp, wantTmp)
			}
			gotWrap := emitFmtArgWrap(expr.ValueType, gotTmp)
			if expr.Kind == semtypes.TestingCallAssertEq {
				wantWrap := emitFmtArgWrap(expr.ValueType, wantTmp)
				return emittedExpr{prelude: prelude, value: fmt.Sprintf("rt_testing_assert_eq_at(%s, %s, %s, %s, %s, %d, %d)", eqExpr, gotWrap, wantWrap, msgArg.value, fileLit, line, col)}, nil
			}
			return emittedExpr{prelude: prelude, value: fmt.Sprintf("rt_testing_assert_ne_at(%s, %s, %s, %s, %d, %d)", eqExpr, gotWrap, msgArg.value, fileLit, line, col)}, nil
		case semtypes.TestingCallAssertApprox:
			gotArg, err := e.emitOrderedOperand(expr.Args[0], e.scratch)
			if err != nil {
				return emittedExpr{}, err
			}
			wantArg, err := e.emitOrderedOperand(expr.Args[1], e.scratch)
			if err != nil {
				return emittedExpr{}, err
			}
			tolArg, err := e.emitOrderedOperand(expr.Args[2], e.scratch)
			if err != nil {
				return emittedExpr{}, err
			}
			msgArg, err := e.emitOrderedOperand(expr.Args[3], e.scratch)
			if err != nil {
				return emittedExpr{}, err
			}
			prelude = append(prelude, gotArg.prelude...)
			prelude = append(prelude, wantArg.prelude...)
			prelude = append(prelude, tolArg.prelude...)
			prelude = append(prelude, msgArg.prelude...)
			return emittedExpr{prelude: prelude, value: fmt.Sprintf("rt_testing_assert_approx_at(%s, %s, %s, %s, %s, %d, %d)", gotArg.value, wantArg.value, tolArg.value, msgArg.value, fileLit, line, col)}, nil
		case semtypes.TestingCallAssertTrue, semtypes.TestingCallAssertFalse:
			condArg, err := e.emitOrderedOperand(expr.Args[0], e.scratch)
			if err != nil {
				return emittedExpr{}, err
			}
			msgArg, err := e.emitOrderedOperand(expr.Args[1], e.scratch)
			if err != nil {
				return emittedExpr{}, err
			}
			prelude = append(prelude, condArg.prelude...)
			prelude = append(prelude, msgArg.prelude...)
			wantStr := "true"
			if expr.Kind == semtypes.TestingCallAssertFalse {
				wantStr = "false"
			}
			return emittedExpr{prelude: prelude, value: fmt.Sprintf("rt_testing_assert_bool_at(%s, %s, %s, %s, %d, %d)", condArg.value, wantStr, msgArg.value, fileLit, line, col)}, nil
		case semtypes.TestingCallAssertNil, semtypes.TestingCallAssertErr:
			errArg, err := e.emitOrderedOperand(expr.Args[0], e.scratch)
			if err != nil {
				return emittedExpr{}, err
			}
			msgArg, err := e.emitOrderedOperand(expr.Args[1], e.scratch)
			if err != nil {
				return emittedExpr{}, err
			}
			prelude = append(prelude, errArg.prelude...)
			prelude = append(prelude, msgArg.prelude...)
			fnName := "rt_testing_assert_nil_at"
			if expr.Kind == semtypes.TestingCallAssertErr {
				fnName = "rt_testing_assert_err_at"
			}
			return emittedExpr{prelude: prelude, value: fmt.Sprintf("%s(%s, %s, %s, %d, %d)", fnName, errArg.value, msgArg.value, fileLit, line, col)}, nil
		case semtypes.TestingCallAssertContains:
			hayArg, err := e.emitOrderedOperand(expr.Args[0], e.scratch)
			if err != nil {
				return emittedExpr{}, err
			}
			needleArg, err := e.emitOrderedOperand(expr.Args[1], e.scratch)
			if err != nil {
				return emittedExpr{}, err
			}
			msgArg, err := e.emitOrderedOperand(expr.Args[2], e.scratch)
			if err != nil {
				return emittedExpr{}, err
			}
			prelude = append(prelude, hayArg.prelude...)
			prelude = append(prelude, needleArg.prelude...)
			prelude = append(prelude, msgArg.prelude...)
			return emittedExpr{prelude: prelude, value: fmt.Sprintf("rt_testing_assert_contains_at(%s, %s, %s, %s, %d, %d)", hayArg.value, needleArg.value, msgArg.value, fileLit, line, col)}, nil
		default:
			return emittedExpr{}, fmt.Errorf("unknown testing call kind %q", expr.Kind)
		}
	case *ir.NetCallExpr:
		var values []string
		if netAllocatesInTarget(expr.Kind) {
			values = append(values, targetArena)
		}
		var prelude []string
		for _, arg := range expr.Args {
			emitArg, err := e.emitOrderedOperand(arg, e.scratch)
			if err != nil {
				return emittedExpr{}, err
			}
			prelude = append(prelude, emitArg.prelude...)
			values = append(values, emitArg.value)
		}
		return emittedExpr{prelude: prelude, value: fmt.Sprintf("%s(%s)", netRuntimeFnName(expr.Kind), strings.Join(values, ", "))}, nil
	case *ir.MathCallExpr:
		arg, err := e.emitOrderedOperand(expr.Arg, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: arg.prelude, value: fmt.Sprintf("%s(%s)", mathFuncName(expr.Kind), arg.value)}, nil
	case *ir.ConvertExpr:
		val, err := e.emitOrderedOperand(expr.Value, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		converted, err := emitConvertValue(expr.TargetType, expr.Value.Type(), val.value)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: val.prelude, value: converted}, nil
	case *ir.UnaryExpr:
		if expr.Operator == "&" {
			if _, ok := expr.Operand.(*ir.StructLiteral); ok {
				lit, err := e.emitOrderedExpr(expr.Operand, targetArena)
				if err != nil {
					return emittedExpr{}, err
				}
				elemCType, err := emitType(expr.Operand.Type())
				if err != nil {
					return emittedExpr{}, err
				}
				ptrName := fmt.Sprintf("trux_tmp_%d", e.temp)
				e.temp++
				prelude := append([]string{}, lit.prelude...)
				prelude = append(prelude,
					fmt.Sprintf("%s* %s = (%s*)rt_arena_alloc(%s, sizeof(%s));", elemCType, ptrName, elemCType, targetArena, elemCType),
					fmt.Sprintf("*%s = %s;", ptrName, lit.value),
				)
				return emittedExpr{prelude: prelude, value: ptrName}, nil
			}
			lval, err := e.emitLValue(expr.Operand, targetArena)
			if err != nil {
				return emittedExpr{}, err
			}
			return emittedExpr{prelude: lval.prelude, value: fmt.Sprintf("(&(%s))", lval.value)}, nil
		}
		if expr.Operator == "*" {
			operand, err := e.emitOrderedOperand(expr.Operand, targetArena)
			if err != nil {
				return emittedExpr{}, err
			}
			elemCType, err := emitType(expr.Type())
			if err != nil {
				return emittedExpr{}, err
			}
			val := fmt.Sprintf("(*((%s*)rt_check_not_null_at(%s, %s, %d, %d)))",
				elemCType,
				operand.value,
				cStringLiteral(sourcePath(expr.Pos.File, e.opts.SourceRoot)),
				expr.Pos.Line,
				expr.Pos.Column,
			)
			return emittedExpr{prelude: operand.prelude, value: val}, nil
		}
		operand, err := e.emitOrderedOperand(expr.Operand, targetArena)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: operand.prelude, value: emitUnaryValue(expr.Operator, expr.Type(), operand.value)}, nil
	case *ir.FieldExpr:
		obj, err := e.emitOrderedOperand(expr.Object, targetArena)
		if err != nil {
			return emittedExpr{}, err
		}
		if ptrType, ok := expr.Object.Type().(*ast.PointerType); ok {
			structCType, err := emitType(ptrType.Elem)
			if err != nil {
				return emittedExpr{}, err
			}
			val := fmt.Sprintf("(((%s*)rt_check_not_null_at(%s, %s, %d, %d))->%s)",
				structCType,
				obj.value,
				cStringLiteral(sourcePath(expr.Pos.File, e.opts.SourceRoot)),
				expr.Pos.Line,
				expr.Pos.Column,
				mangleIdent(expr.Field),
			)
			return emittedExpr{prelude: obj.prelude, value: val}, nil
		}
		return emittedExpr{prelude: obj.prelude, value: fmt.Sprintf("(%s.%s)", obj.value, mangleIdent(expr.Field))}, nil
	case *ir.MapLookupExpr:
		mVal, err := e.emitOrderedOperand(expr.Map, targetArena)
		if err != nil {
			return emittedExpr{}, err
		}
		kVal, err := e.emitOrderedOperand(expr.Key, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		mapName, err := mapRuntimeName(expr.MapType)
		if err != nil {
			return emittedExpr{}, err
		}
		valCType, err := emitType(expr.MapType.Value)
		if err != nil {
			return emittedExpr{}, err
		}
		tupleCType, err := emitType(expr.Type())
		if err != nil {
			return emittedExpr{}, err
		}
		okName := fmt.Sprintf("trux_ok_%d", e.temp)
		valName := fmt.Sprintf("trux_val_%d", e.temp)
		tmpName := fmt.Sprintf("trux_tmp_%d", e.temp)
		e.temp++
		prelude := joinPreludes(mVal, kVal)
		prelude = append(prelude,
			fmt.Sprintf("bool %s = false;", okName),
			fmt.Sprintf("%s %s = rt_map_%s_get_ok(%s, %s, &%s);", valCType, valName, mapName, mVal.value, kVal.value, okName),
			fmt.Sprintf("%s %s = RT_LIT(%s, %s, %s);", tupleCType, tmpName, tupleCType, valName, okName),
		)
		return emittedExpr{prelude: prelude, value: tmpName}, nil
	case *ir.KeysExpr:
		mVal, err := e.emitOrderedOperand(expr.Map, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		mapName, err := mapRuntimeName(expr.MapType)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: mVal.prelude, value: fmt.Sprintf("rt_map_%s_keys(%s, %s)", mapName, targetArena, mVal.value)}, nil
	case *ir.ValuesExpr:
		mVal, err := e.emitOrderedOperand(expr.Map, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		mapName, err := mapRuntimeName(expr.MapType)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: mVal.prelude, value: fmt.Sprintf("rt_map_%s_values(%s, %s)", mapName, targetArena, mVal.value)}, nil
	case *ir.BinaryExpr:
		if expr.Operator == "&&" || expr.Operator == "||" {
			return e.emitShortCircuit(expr, targetArena)
		}
		left, err := e.emitOrderedOperand(expr.Left, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		right, err := e.emitOrderedOperand(expr.Right, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		value, err := emitBinaryExprValue(expr, targetArena, left.value, right.value)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: joinPreludes(left, right), value: value}, nil
	case *ir.LenExpr:
		value, err := e.emitOrderedOperand(expr.Value, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		if ast.TypeEqual(expr.Value.Type(), ast.StringType) {
			return emittedExpr{prelude: value.prelude, value: fmt.Sprintf("rt_checked_len_i64(%s.len)", value.value)}, nil
		}
		if _, ok := expr.Value.Type().(*ast.ListType); ok {
			return emittedExpr{prelude: value.prelude, value: fmt.Sprintf("rt_checked_len_i64(%s->len)", value.value)}, nil
		}
		if mt, ok := expr.Value.Type().(*ast.MapType); ok {
			mapName, err := mapRuntimeName(mt)
			if err != nil {
				return emittedExpr{}, err
			}
			return emittedExpr{prelude: value.prelude, value: fmt.Sprintf("rt_map_%s_len(%s)", mapName, value.value)}, nil
		}
		return emittedExpr{prelude: value.prelude, value: fmt.Sprintf("rt_checked_len_i64(%s.len)", value.value)}, nil
	case *ir.CapExpr:
		value, err := e.emitOrderedOperand(expr.Value, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: value.prelude, value: fmt.Sprintf("rt_checked_len_i64(%s->cap)", value.value)}, nil
	case *ir.ListRemoveExpr:
		list, err := e.emitOrderedOperand(expr.List, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		index, err := e.emitOrderedOperand(expr.Index, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		removeFn, err := listHelper("remove", expr.ListType)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: joinPreludes(list, index), value: fmt.Sprintf("%s(%s, %s)", removeFn, list.value, index.value)}, nil
	case *ir.PopExpr:
		list, err := e.emitOrderedOperand(expr.List, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		popFn, err := listHelper("pop", expr.ListType)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: list.prelude, value: fmt.Sprintf("%s(%s)", popFn, list.value)}, nil
	case *ir.IndexExpr:
		collection, err := e.emitOrderedOperand(expr.Collection, targetArena)
		if err != nil {
			return emittedExpr{}, err
		}
		index, err := e.emitOrderedOperand(expr.Index, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		if ast.TypeEqual(expr.Collection.Type(), ast.StringType) {
			return emittedExpr{prelude: joinPreludes(collection, index), value: fmt.Sprintf("rt_string_index(%s, %s)", collection.value, index.value)}, nil
		}
		getter, err := collectionHelper("get", expr.Collection.Type())
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: joinPreludes(collection, index), value: fmt.Sprintf("%s(%s, %s)", getter, collection.value, index.value)}, nil
	case *ir.SliceExpr:
		if compact := ir.CompactFreshSlice(expr); compact != nil {
			return e.emitOrderedExpr(compact, targetArena)
		}
		if ir.CheckedFreshSlice(expr) {
			size := intLiteral(expr.Collection.(*ir.MakeExpr).Len.(*ir.IntLiteral).Value)
			hasStart, start, err := e.emitOrderedOptionalBound(expr.Start)
			if err != nil {
				return emittedExpr{}, err
			}
			hasEnd, end, err := e.emitOrderedOptionalBound(expr.End)
			if err != nil {
				return emittedExpr{}, err
			}
			makeFn, err := sliceMakeHelper(expr.Type())
			if err != nil {
				return emittedExpr{}, err
			}
			length := fmt.Sprintf("rt_slice_length(%s, %s, %s, %s, %s)", size, hasStart, start.value, hasEnd, end.value)
			return emittedExpr{prelude: joinPreludes(start, end), value: fmt.Sprintf("%s(%s, %s)", makeFn, targetArena, length)}, nil
		}
		collection, err := e.emitOrderedOperand(expr.Collection, targetArena)
		if err != nil {
			return emittedExpr{}, err
		}
		hasStart, start, err := e.emitOrderedOptionalBound(expr.Start)
		if err != nil {
			return emittedExpr{}, err
		}
		hasEnd, end, err := e.emitOrderedOptionalBound(expr.End)
		if err != nil {
			return emittedExpr{}, err
		}
		prelude := append([]string{}, collection.prelude...)
		prelude = append(prelude, start.prelude...)
		prelude = append(prelude, end.prelude...)
		if ast.TypeEqual(expr.Collection.Type(), ast.StringType) {
			return emittedExpr{prelude: prelude, value: fmt.Sprintf("rt_string_slice(%s, %s, %s, %s, %s)", collection.value, hasStart, start.value, hasEnd, end.value)}, nil
		}
		sliceFn, err := collectionHelper("slice", expr.Collection.Type())
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{prelude: prelude, value: fmt.Sprintf("%s(%s, %s, %s, %s, %s)", sliceFn, collection.value, hasStart, start.value, hasEnd, end.value)}, nil
	default:
		value, err := emitExpr(expr, targetArena)
		if err != nil {
			return emittedExpr{}, err
		}
		return emittedExpr{value: value}, nil
	}
}

type tempExpr struct {
	name string
	decl string
}

func (e *funcEmitter) emitShortCircuit(expr *ir.BinaryExpr, targetArena string) (emittedExpr, error) {
	left, err := e.emitOrderedOperand(expr.Left, targetArena)
	if err != nil {
		return emittedExpr{}, err
	}
	right, err := e.emitOrderedOperand(expr.Right, targetArena)
	if err != nil {
		return emittedExpr{}, err
	}
	tmp, err := e.newTemp(ast.BoolType, left.value)
	if err != nil {
		return emittedExpr{}, err
	}
	cond := tmp.name
	if expr.Operator == "||" {
		cond = "!(" + tmp.name + ")"
	}
	prelude := append([]string{}, left.prelude...)
	prelude = append(prelude, tmp.decl)
	prelude = append(prelude, "if ("+cond+") {")
	for _, line := range right.prelude {
		prelude = append(prelude, "    "+line)
	}
	prelude = append(prelude, "    "+tmp.name+" = "+right.value+";")
	prelude = append(prelude, "}")
	return emittedExpr{prelude: prelude, value: tmp.name}, nil
}

func (e *funcEmitter) newTemp(typ ast.Type, value string) (tempExpr, error) {
	cType, err := emitType(typ)
	if err != nil {
		return tempExpr{}, err
	}
	name := fmt.Sprintf("trux_tmp_%d", e.temp)
	e.temp++
	return tempExpr{
		name: name,
		decl: fmt.Sprintf("%s %s = %s;", cType, name, value),
	}, nil
}

func joinPreludes(values ...emittedExpr) []string {
	var prelude []string
	for _, value := range values {
		prelude = append(prelude, value.prelude...)
	}
	return prelude
}

func (e *funcEmitter) emitOrderedValueArray(elements []ir.Expr, targetArena string) (emittedExpr, error) {
	if len(elements) == 0 {
		return emittedExpr{value: "NULL"}, nil
	}
	elemType := elements[0].Type()
	cType, err := emitType(elemType)
	if err != nil {
		return emittedExpr{}, err
	}
	values := make([]string, 0, len(elements))
	var prelude []string
	for _, elem := range elements {
		value, err := e.emitAggregateOperand(elem, targetArena)
		if err != nil {
			return emittedExpr{}, err
		}
		prelude = append(prelude, value.prelude...)
		values = append(values, value.value)
	}
	return emittedExpr{prelude: prelude, value: fmt.Sprintf("RT_ARRAY(%s, %d, %s)", cType, len(values), strings.Join(values, ", "))}, nil
}

func (e *funcEmitter) emitOrderedOptionalBound(expr ir.Expr) (string, emittedExpr, error) {
	if expr == nil {
		return "false", emittedExpr{value: "0"}, nil
	}
	value, err := e.emitOrderedOperand(expr, e.scratch)
	if err != nil {
		return "", emittedExpr{}, err
	}
	return "true", value, nil
}

func exprHasSideEffect(expr ir.Expr) bool {
	switch expr := expr.(type) {
	case *ir.ReadLineExpr, *ir.ReadIntExpr, *ir.ReadFloatExpr, *ir.ReadBoolExpr,
		*ir.ReadFileExpr, *ir.ReadCSVExpr, *ir.ImageDimensionExpr, *ir.ReadPPMExpr,
		*ir.TimeNowExpr, *ir.GPUCopyCountExpr, *ir.GPUElapsedExpr, *ir.HTTPRequestStringExpr, *ir.GPUAllocExpr, *ir.GPUFromExpr, *ir.TensorExpr, *ir.GPUViewExpr, *ir.GPUReduceExpr, *ir.CallExpr, *ir.SQLiteCallExpr, *ir.JSONCallExpr, *ir.JWTCallExpr, *ir.StringsCallExpr, *ir.FFICallExpr, *ir.StrconvCallExpr, *ir.FmtCallExpr, *ir.OSCallExpr, *ir.BytesCallExpr, *ir.SortCallExpr, *ir.RandCallExpr, *ir.TestingCallExpr, *ir.NetCallExpr,
		*ir.ErrorsNewExpr, *ir.WriteFileExpr, *ir.WriteCSVExpr, *ir.WritePPMExpr,
		*ir.CreateDirExpr, *ir.RemoveExpr, *ir.ReadDirExpr, *ir.PathQueryExpr, *ir.EnvExpr,
		*ir.StructLiteral, *ir.MapLiteral, *ir.NewExpr, *ir.MapLookupExpr, *ir.KeysExpr, *ir.ValuesExpr:
		return true
	case *ir.MathCallExpr:
		return exprHasSideEffect(expr.Arg)
	case *ir.FieldExpr:
		if _, isPtr := expr.Object.Type().(*ast.PointerType); isPtr {
			return true
		}
		return exprHasSideEffect(expr.Object)
	case *ir.ArrayLiteral:
		for _, elem := range expr.Elements {
			if exprHasSideEffect(elem) {
				return true
			}
		}
	case *ir.ListLiteral:
		for _, elem := range expr.Elements {
			if exprHasSideEffect(elem) {
				return true
			}
		}
	case *ir.MakeExpr:
		return exprHasSideEffect(expr.Len)
	case *ir.CloneExpr:
		return exprHasSideEffect(expr.Value)
	case *ir.ConvertExpr:
		if conversionMayTrap(expr.TargetType, expr.Value.Type()) {
			return true
		}
		return exprHasSideEffect(expr.Value)
	case *ir.UnaryExpr:
		if expr.Operator == "*" || expr.Operator == "&" {
			return true
		}
		return exprHasSideEffect(expr.Operand)
	case *ir.BinaryExpr:
		return exprHasSideEffect(expr.Left) || exprHasSideEffect(expr.Right)
	case *ir.LenExpr:
		return exprHasSideEffect(expr.Value)
	case *ir.CapExpr:
		return exprHasSideEffect(expr.Value)
	case *ir.ListRemoveExpr, *ir.PopExpr:
		return true
	case *ir.IndexExpr:
		return exprHasSideEffect(expr.Collection) || exprHasSideEffect(expr.Index)
	case *ir.SliceExpr:
		return exprHasSideEffect(expr.Collection) || exprHasSideEffect(expr.Start) || exprHasSideEffect(expr.End)
	}
	return false
}

func emitExpr(expr ir.Expr, targetArena string) (string, error) {
	switch expr := expr.(type) {
	case *ir.FunctionRef:
		return mangleFunc(expr.Name), nil
	case *ir.IdentExpr:
		return localValue(expr.Name, expr.Local), nil
	case *ir.DeferArgExpr:
		return fmt.Sprintf("trux_dn->args.d%d.a%d", expr.DeferID, expr.Index), nil
	case *ir.IntLiteral:
		return emitTypedIntLiteral(expr.Type(), expr.Value), nil
	case *ir.FloatLiteral:
		if ast.TypeEqual(expr.Type(), ast.Float32Type) {
			return float32Literal(expr.Value), nil
		}
		return expr.Value, nil
	case *ir.StringLiteral:
		return fmt.Sprintf("RT_LIT(rt_string, (const uint8_t*)%s, %d)", cStringLiteral(expr.Value), len(expr.Value)), nil
	case *ir.BoolLiteral:
		if expr.Value {
			return "true", nil
		}
		return "false", nil
	case *ir.EnumLiteral:
		return fmt.Sprintf("INT64_C(%d)", expr.Ordinal), nil
	case *ir.NilLiteral:
		return "NULL", nil
	case *ir.ArrayLiteral:
		arrayType, ok := expr.Type().(*ast.ArrayType)
		if !ok {
			return "", fmt.Errorf("array literal has non-array type %s", expr.Type())
		}
		values, err := emitValueArray(arrayType.Elem, expr.Elements, targetArena)
		if err != nil {
			return "", err
		}
		ctor, err := collectionHelper("from_values", expr.Type())
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%s(%s, %s, %d)", ctor, targetArena, values, len(expr.Elements)), nil
	case *ir.ListLiteral:
		listType, ok := expr.Type().(*ast.ListType)
		if !ok {
			return "", fmt.Errorf("list literal has non-list type %s", expr.Type())
		}
		values, err := emitValueArray(listType.Elem, expr.Elements, targetArena)
		if err != nil {
			return "", err
		}
		ctor, err := listHelper("from_values", expr.Type())
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%s(%s, %s, %d)", ctor, targetArena, values, len(expr.Elements)), nil
	case *ir.MakeExpr:
		length, err := emitExpr(expr.Len, frameArena)
		if err != nil {
			return "", err
		}
		makeFn, err := sliceMakeHelper(expr.Type())
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%s(%s, %s)", makeFn, targetArena, length), nil
	case *ir.CloneExpr:
		value, err := emitExpr(expr.Value, frameArena)
		if err != nil {
			return "", err
		}
		return emitClone(expr.Value.Type(), targetArena, value)
	case *ir.ReadLineExpr:
		return fmt.Sprintf("rt_read_line(%s)", targetArena), nil
	case *ir.ReadIntExpr:
		if expr.Checked {
			return fmt.Sprintf("rt_try_read_int(%s)", targetArena), nil
		}
		return fmt.Sprintf("rt_read_int(%s)", targetArena), nil
	case *ir.ReadFloatExpr:
		return fmt.Sprintf("rt_read_float(%s)", targetArena), nil
	case *ir.ReadBoolExpr:
		return fmt.Sprintf("rt_read_bool(%s)", targetArena), nil
	case *ir.ReadFileExpr:
		path, err := emitExpr(expr.Path, frameArena)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("rt_read_file(%s, %s)", targetArena, path), nil
	case *ir.CreateDirExpr:
		path, err := emitExpr(expr.Path, frameArena)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("rt_create_dir(%s, %s)", targetArena, path), nil
	case *ir.RemoveExpr:
		path, err := emitExpr(expr.Path, frameArena)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("rt_remove(%s, %s)", targetArena, path), nil
	case *ir.ReadDirExpr:
		path, err := emitExpr(expr.Path, frameArena)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("rt_read_dir(%s, %s)", targetArena, path), nil
	case *ir.EnvExpr:
		mapName, err := mapRuntimeName(&ast.MapType{Key: ast.StringType, Value: ast.StringType})
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("rt_map_%s_clone(%s, trux_env_snapshot)", mapName, targetArena), nil
	case *ir.PathQueryExpr:
		path, err := emitExpr(expr.Path, frameArena)
		if err != nil {
			return "", err
		}
		switch expr.Kind {
		case semtypes.IOCallExists:
			return fmt.Sprintf("rt_exists(%s)", path), nil
		case semtypes.IOCallIsFile:
			return fmt.Sprintf("rt_is_file(%s)", path), nil
		case semtypes.IOCallIsDir:
			return fmt.Sprintf("rt_is_dir(%s)", path), nil
		default:
			return "", fmt.Errorf("unsupported path query expression %s", expr.Kind)
		}
	case *ir.ErrorsNewExpr:
		msg, err := emitExpr(expr.Message, targetArena)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("rt_error_new(%s, %s)", targetArena, msg), nil
	case *ir.ErrorsMessageExpr:
		errVal, err := emitExpr(expr.Err, targetArena)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("rt_error_message(%s)", errVal), nil
	case *ir.ReadCSVExpr:
		path, err := emitExpr(expr.Path, frameArena)
		if err != nil {
			return "", err
		}
		columns, err := emitExpr(expr.Columns, frameArena)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("rt_read_csv(%s, %s, %s)", targetArena, path, columns), nil
	case *ir.WriteFileExpr:
		path, err := emitExpr(expr.Path, frameArena)
		if err != nil {
			return "", err
		}
		contents, err := emitExpr(expr.Contents, frameArena)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("rt_write_file(%s, %s, %s)", targetArena, path, contents), nil
	case *ir.WriteCSVExpr:
		path, err := emitExpr(expr.Path, frameArena)
		if err != nil {
			return "", err
		}
		cells, err := emitExpr(expr.Cells, frameArena)
		if err != nil {
			return "", err
		}
		columns, err := emitExpr(expr.Columns, frameArena)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("rt_write_csv(%s, %s, %s, %s)", targetArena, path, cells, columns), nil
	case *ir.WritePPMExpr:
		path, err := emitExpr(expr.Path, frameArena)
		if err != nil {
			return "", err
		}
		pixels, err := emitExpr(expr.Pixels, frameArena)
		if err != nil {
			return "", err
		}
		width, err := emitExpr(expr.Width, frameArena)
		if err != nil {
			return "", err
		}
		height, err := emitExpr(expr.Height, frameArena)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("rt_write_ppm(%s, %s, %s, %s, %s)", targetArena, path, pixels, width, height), nil
	case *ir.ImageDimensionExpr:
		path, err := emitExpr(expr.Path, frameArena)
		if err != nil {
			return "", err
		}
		switch expr.Kind {
		case semtypes.IOCallImageWidth:
			return fmt.Sprintf("rt_image_width(%s)", path), nil
		case semtypes.IOCallImageHeight:
			return fmt.Sprintf("rt_image_height(%s)", path), nil
		default:
			return "", fmt.Errorf("unsupported image dimension expression %s", expr.Kind)
		}
	case *ir.ReadPPMExpr:
		path, err := emitExpr(expr.Path, frameArena)
		if err != nil {
			return "", err
		}
		if expr.Width != nil {
			w, err := emitExpr(expr.Width, frameArena)
			if err != nil {
				return "", err
			}
			h, err := emitExpr(expr.Height, frameArena)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("rt_read_ppm_sized(%s, %s, %s, %s)", targetArena, path, w, h), nil
		}
		return fmt.Sprintf("rt_read_ppm(%s, %s)", targetArena, path), nil
	case *ir.TimeNowExpr:
		switch expr.Kind {
		case semtypes.IOCallTimeNowUnixMillis:
			return "rt_time_now_unix_millis()", nil
		case semtypes.IOCallTimeMonotonicNanos:
			return "rt_time_monotonic_nanos()", nil
		default:
			return "", fmt.Errorf("unsupported time expression %s", expr.Kind)
		}
	case *ir.HTTPRequestStringExpr:
		request, err := emitExpr(expr.Request, frameArena)
		if err != nil {
			return "", err
		}
		switch expr.Kind {
		case semtypes.HTTPCallMethod:
			return fmt.Sprintf("rt_http_method(%s, %s)", targetArena, request), nil
		case semtypes.HTTPCallPath:
			return fmt.Sprintf("rt_http_path(%s, %s)", targetArena, request), nil
		case semtypes.HTTPCallQuery:
			return fmt.Sprintf("rt_http_query(%s, %s)", targetArena, request), nil
		case semtypes.HTTPCallBody:
			return fmt.Sprintf("rt_http_body(%s, %s)", targetArena, request), nil
		case semtypes.HTTPCallHeader:
			name, err := emitExpr(expr.Name, frameArena)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("rt_http_header(%s, %s, %s)", targetArena, request, name), nil
		case semtypes.HTTPCallParam:
			name, err := emitExpr(expr.Name, frameArena)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("rt_http_param(%s, %s, %s)", targetArena, request, name), nil
		case semtypes.HTTPCallContext:
			name, err := emitExpr(expr.Name, frameArena)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("rt_http_context(%s, %s, %s)", targetArena, request, name), nil
		default:
			return "", fmt.Errorf("unsupported HTTP request string expression %s", expr.Kind)
		}
	case *ir.GPUAllocExpr:
		length, err := emitExpr(expr.Len, frameArena)
		if err != nil {
			return "", err
		}
		buf := expr.Type().(*ast.GPUBufferType)
		name, err := gpuElemName(buf.Elem)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("rt_gpu_alloc_%s(%s)", name, length), nil
	case *ir.GPUNameExpr:
		name, err := emitExpr(expr.Name, frameArena)
		if err != nil {
			return "", err
		}
		axis := ""
		if expr.Axis != nil {
			axis, err = emitExpr(expr.Axis, frameArena)
			if err != nil {
				return "", err
			}
		}
		if expr.Kind == semtypes.GPUCallTryMount {
			return mountCheck(name, expr.Layouts), nil
		}
		return gpuNameCall(expr.Kind, name, axis)
	case *ir.GPUCopyCountExpr, *ir.GPUElapsedExpr, *ir.TensorExpr, *ir.GPUViewExpr, *ir.GPUReduceExpr:
		return "", fmt.Errorf("GPU operation must be emitted in statement order")
	case *ir.GPUFromExpr:
		return "", fmt.Errorf("gpu.from must be emitted in statement order")
	case *ir.GPUCoordExpr:
		return emitGPUCoord(expr.Kind)
	case *ir.CallExpr:
		args := make([]string, 0, len(expr.Args)+1)
		callResultArena := frameArena
		if isDynamicType(expr.Type()) {
			callResultArena = targetArena
		}
		args = append(args, "trux_ctx", callResultArena)
		for _, arg := range expr.Args {
			argArena := frameArena
			if isDynamicType(expr.Type()) && ast.TypeEqual(arg.Type(), ast.StringType) {
				argArena = callResultArena
			}
			emitArg, err := emitExpr(arg, argArena)
			if err != nil {
				return "", err
			}
			args = append(args, emitArg)
		}
		target := mangleFunc(expr.Callee)
		if expr.Callback != nil {
			var err error
			target, err = emitExpr(expr.Callback, callResultArena)
			if err != nil {
				return "", err
			}
		}
		return fmt.Sprintf("%s(%s)", target, strings.Join(args, ", ")), nil
	case *ir.SQLiteCallExpr:
		callResultArena := frameArena
		if isDynamicType(expr.Type()) {
			callResultArena = targetArena
		}
		args := []string{callResultArena}
		for _, arg := range expr.Args {
			argArena := frameArena
			if isDynamicType(expr.Type()) && ast.TypeEqual(arg.Type(), ast.StringType) {
				argArena = callResultArena
			}
			emitArg, err := emitExpr(arg, argArena)
			if err != nil {
				return "", err
			}
			args = append(args, emitArg)
		}
		fnName := sqliteRuntimeFnName(expr.Kind)
		return fmt.Sprintf("%s(%s)", fnName, strings.Join(args, ", ")), nil
	case *ir.JSONCallExpr:
		callResultArena := frameArena
		if isDynamicType(expr.Type()) {
			callResultArena = targetArena
		}
		args := []string{callResultArena}
		for _, arg := range expr.Args {
			argArena := frameArena
			if isDynamicType(expr.Type()) && isDynamicType(arg.Type()) {
				argArena = callResultArena
			}
			emitArg, err := emitExpr(arg, argArena)
			if err != nil {
				return "", err
			}
			args = append(args, emitArg)
		}
		fnName := jsonRuntimeFnName(expr.Kind)
		return fmt.Sprintf("%s(%s)", fnName, strings.Join(args, ", ")), nil
	case *ir.JWTCallExpr:
		callResultArena := frameArena
		if isDynamicType(expr.Type()) {
			callResultArena = targetArena
		}
		jwtArgs := []string{callResultArena}
		for _, arg := range expr.Args {
			argArena := frameArena
			if isDynamicType(expr.Type()) && isDynamicType(arg.Type()) {
				argArena = callResultArena
			}
			emitArg, err := emitExpr(arg, argArena)
			if err != nil {
				return "", err
			}
			jwtArgs = append(jwtArgs, emitArg)
		}
		return fmt.Sprintf("%s(%s)", jwtRuntimeFnName(expr.Kind), strings.Join(jwtArgs, ", ")), nil
	case *ir.StringsCallExpr:
		callResultArena := frameArena
		if stringsAllocatesInTarget(expr.Kind) {
			callResultArena = targetArena
		}
		strArgs := []string{callResultArena}
		for _, arg := range expr.Args {
			emitArg, err := emitExpr(arg, frameArena)
			if err != nil {
				return "", err
			}
			strArgs = append(strArgs, emitArg)
		}
		return fmt.Sprintf("%s(%s)", stringsRuntimeFnName(expr.Kind), strings.Join(strArgs, ", ")), nil
	case *ir.StrconvCallExpr:
		scArgs := []string{targetArena}
		for _, arg := range expr.Args {
			emitArg, err := emitExpr(arg, frameArena)
			if err != nil {
				return "", err
			}
			scArgs = append(scArgs, emitArg)
		}
		return fmt.Sprintf("%s(%s)", strconvRuntimeFnName(expr.Kind), strings.Join(scArgs, ", ")), nil
	case *ir.OSCallExpr:
		if expr.Kind == semtypes.OSCallExit {
			arg, err := emitExpr(expr.Args[0], frameArena)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("rt_os_exit(%s)", arg), nil
		}
		osArgs := []string{targetArena}
		for _, arg := range expr.Args {
			emitArg, err := emitExpr(arg, frameArena)
			if err != nil {
				return "", err
			}
			osArgs = append(osArgs, emitArg)
		}
		return fmt.Sprintf("%s(%s)", osRuntimeFnName(expr.Kind), strings.Join(osArgs, ", ")), nil
	case *ir.BytesCallExpr:
		var bArgs []string
		if bytesAllocatesInTarget(expr.Kind) {
			bArgs = append(bArgs, targetArena)
		}
		for _, arg := range expr.Args {
			emitArg, err := emitExpr(arg, frameArena)
			if err != nil {
				return "", err
			}
			bArgs = append(bArgs, emitArg)
		}
		return fmt.Sprintf("%s(%s)", bytesRuntimeFnName(expr.Kind), strings.Join(bArgs, ", ")), nil
	case *ir.SortCallExpr:
		col, err := emitExpr(expr.Args[0], frameArena)
		if err != nil {
			return "", err
		}
		dataExpr, lenExpr := collectionDataLenExpr(expr.Args[0].Type(), col)
		sArgs := []string{dataExpr, lenExpr}
		for _, arg := range expr.Args[1:] {
			emitArg, err := emitExpr(arg, frameArena)
			if err != nil {
				return "", err
			}
			sArgs = append(sArgs, emitArg)
		}
		return fmt.Sprintf("%s(%s)", sortRuntimeFnName(expr.Kind), strings.Join(sArgs, ", ")), nil
	case *ir.RandCallExpr:
		if expr.Kind == semtypes.RandCallNew {
			seed, err := emitExpr(expr.Args[0], frameArena)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("rt_rand_new(%s, %s)", targetArena, seed), nil
		}
		if expr.Kind == semtypes.RandCallShuffleInts || expr.Kind == semtypes.RandCallShuffleFloats || expr.Kind == semtypes.RandCallShuffleStrings {
			rng, err := emitExpr(expr.Args[0], frameArena)
			if err != nil {
				return "", err
			}
			col, err := emitExpr(expr.Args[1], frameArena)
			if err != nil {
				return "", err
			}
			dataExpr, lenExpr := collectionDataLenExpr(expr.Args[1].Type(), col)
			return fmt.Sprintf("%s(%s, %s, %s)", randRuntimeFnName(expr.Kind), rng, dataExpr, lenExpr), nil
		}
		var rArgs []string
		for _, arg := range expr.Args {
			emitArg, err := emitExpr(arg, frameArena)
			if err != nil {
				return "", err
			}
			rArgs = append(rArgs, emitArg)
		}
		return fmt.Sprintf("%s(%s)", randRuntimeFnName(expr.Kind), strings.Join(rArgs, ", ")), nil
	case *ir.NetCallExpr:
		var nArgs []string
		if netAllocatesInTarget(expr.Kind) {
			nArgs = append(nArgs, targetArena)
		}
		for _, arg := range expr.Args {
			emitArg, err := emitExpr(arg, frameArena)
			if err != nil {
				return "", err
			}
			nArgs = append(nArgs, emitArg)
		}
		return fmt.Sprintf("%s(%s)", netRuntimeFnName(expr.Kind), strings.Join(nArgs, ", ")), nil
	case *ir.MathCallExpr:
		arg, err := emitExpr(expr.Arg, targetArena)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%s(%s)", mathFuncName(expr.Kind), arg), nil
	case *ir.ConvertExpr:
		val, err := emitExpr(expr.Value, targetArena)
		if err != nil {
			return "", err
		}
		return emitConvertValue(expr.TargetType, expr.Value.Type(), val)
	case *ir.UnaryExpr:
		operand, err := emitExpr(expr.Operand, targetArena)
		if err != nil {
			return "", err
		}
		return emitUnaryValue(expr.Operator, expr.Type(), operand), nil
	case *ir.BinaryExpr:
		left, err := emitExpr(expr.Left, targetArena)
		if err != nil {
			return "", err
		}
		right, err := emitExpr(expr.Right, targetArena)
		if err != nil {
			return "", err
		}
		return emitBinaryExprValue(expr, targetArena, left, right)
	case *ir.LenExpr:
		value, err := emitExpr(expr.Value, frameArena)
		if err != nil {
			return "", err
		}
		if ast.TypeEqual(expr.Value.Type(), ast.StringType) {
			return fmt.Sprintf("rt_checked_len_i64(%s.len)", value), nil
		}
		if _, ok := expr.Value.Type().(*ast.ListType); ok {
			return fmt.Sprintf("rt_checked_len_i64(%s->len)", value), nil
		}
		return fmt.Sprintf("rt_checked_len_i64(%s.len)", value), nil
	case *ir.CapExpr:
		value, err := emitExpr(expr.Value, frameArena)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("rt_checked_len_i64(%s->cap)", value), nil
	case *ir.ListRemoveExpr:
		list, err := emitExpr(expr.List, frameArena)
		if err != nil {
			return "", err
		}
		index, err := emitExpr(expr.Index, frameArena)
		if err != nil {
			return "", err
		}
		removeFn, err := listHelper("remove", expr.ListType)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%s(%s, %s)", removeFn, list, index), nil
	case *ir.PopExpr:
		list, err := emitExpr(expr.List, frameArena)
		if err != nil {
			return "", err
		}
		popFn, err := listHelper("pop", expr.ListType)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%s(%s)", popFn, list), nil
	case *ir.IndexExpr:
		collection, err := emitExpr(expr.Collection, targetArena)
		if err != nil {
			return "", err
		}
		index, err := emitExpr(expr.Index, frameArena)
		if err != nil {
			return "", err
		}
		if ast.TypeEqual(expr.Collection.Type(), ast.StringType) {
			return fmt.Sprintf("rt_string_index(%s, %s)", collection, index), nil
		}
		getter, err := collectionHelper("get", expr.Collection.Type())
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%s(%s, %s)", getter, collection, index), nil
	case *ir.SliceExpr:
		collection, err := emitExpr(expr.Collection, targetArena)
		if err != nil {
			return "", err
		}
		hasStart, start, err := emitOptionalBound(expr.Start)
		if err != nil {
			return "", err
		}
		hasEnd, end, err := emitOptionalBound(expr.End)
		if err != nil {
			return "", err
		}
		if ast.TypeEqual(expr.Collection.Type(), ast.StringType) {
			return fmt.Sprintf("rt_string_slice(%s, %s, %s, %s, %s)", collection, hasStart, start, hasEnd, end), nil
		}
		sliceFn, err := collectionHelper("slice", expr.Collection.Type())
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%s(%s, %s, %s, %s, %s)", sliceFn, collection, hasStart, start, hasEnd, end), nil
	default:
		return "", fmt.Errorf("unsupported IR expression %T", expr)
	}
}

func emitTypedIntLiteral(typ ast.Type, value string) string {
	switch {
	case ast.TypeEqual(typ, ast.Int32Type):
		return int32Literal(value)
	case ast.TypeEqual(typ, ast.Uint8Type):
		return uint8Literal(value)
	case ast.TypeEqual(typ, ast.Uint32Type):
		return uint32Literal(value)
	default:
		return intLiteral(value)
	}
}

func conversionMayTrap(targetType ast.Type, sourceType ast.Type) bool {
	if ast.TypeEqual(targetType, sourceType) || ast.IsFloatType(targetType) {
		return false
	}
	if ast.IsFloatType(sourceType) {
		return true
	}
	switch {
	case ast.TypeEqual(targetType, ast.IntType):
		return false
	case ast.TypeEqual(targetType, ast.Int32Type):
		return ast.TypeEqual(sourceType, ast.IntType) || ast.TypeEqual(sourceType, ast.Uint32Type)
	case ast.TypeEqual(targetType, ast.Uint8Type):
		return true
	case ast.TypeEqual(targetType, ast.Uint32Type):
		return !ast.TypeEqual(sourceType, ast.Uint8Type)
	default:
		return false
	}
}

func emitConvertValue(targetType ast.Type, sourceType ast.Type, value string) (string, error) {
	if ast.TypeEqual(targetType, sourceType) {
		return value, nil
	}
	switch {
	case ast.TypeEqual(targetType, ast.FloatType):
		return fmt.Sprintf("((double)(%s))", value), nil
	case ast.TypeEqual(targetType, ast.Float32Type):
		return fmt.Sprintf("((float)(%s))", value), nil
	case ast.TypeEqual(targetType, ast.IntType):
		switch {
		case ast.TypeEqual(sourceType, ast.Int32Type), ast.TypeEqual(sourceType, ast.Uint8Type), ast.TypeEqual(sourceType, ast.Uint32Type):
			return fmt.Sprintf("((int64_t)(%s))", value), nil
		case ast.TypeEqual(sourceType, ast.FloatType):
			return fmt.Sprintf("rt_float_to_int(%s)", value), nil
		case ast.TypeEqual(sourceType, ast.Float32Type):
			return fmt.Sprintf("rt_float32_to_int(%s)", value), nil
		}
	case ast.TypeEqual(targetType, ast.Int32Type):
		switch {
		case ast.TypeEqual(sourceType, ast.Uint8Type):
			return fmt.Sprintf("((int32_t)(%s))", value), nil
		case ast.TypeEqual(sourceType, ast.IntType):
			return fmt.Sprintf("rt_int_to_int32(%s)", value), nil
		case ast.TypeEqual(sourceType, ast.Uint32Type):
			return fmt.Sprintf("rt_uint32_to_int32(%s)", value), nil
		case ast.TypeEqual(sourceType, ast.FloatType):
			return fmt.Sprintf("rt_float_to_int32(%s)", value), nil
		case ast.TypeEqual(sourceType, ast.Float32Type):
			return fmt.Sprintf("rt_float32_to_int32(%s)", value), nil
		}
	case ast.TypeEqual(targetType, ast.Uint8Type):
		switch {
		case ast.TypeEqual(sourceType, ast.IntType):
			return fmt.Sprintf("rt_int_to_uint8(%s)", value), nil
		case ast.TypeEqual(sourceType, ast.Int32Type):
			return fmt.Sprintf("rt_int32_to_uint8(%s)", value), nil
		case ast.TypeEqual(sourceType, ast.Uint32Type):
			return fmt.Sprintf("rt_uint32_to_uint8(%s)", value), nil
		case ast.TypeEqual(sourceType, ast.FloatType):
			return fmt.Sprintf("rt_float_to_uint8(%s)", value), nil
		case ast.TypeEqual(sourceType, ast.Float32Type):
			return fmt.Sprintf("rt_float32_to_uint8(%s)", value), nil
		}
	case ast.TypeEqual(targetType, ast.Uint32Type):
		switch {
		case ast.TypeEqual(sourceType, ast.Uint8Type):
			return fmt.Sprintf("((uint32_t)(%s))", value), nil
		case ast.TypeEqual(sourceType, ast.IntType):
			return fmt.Sprintf("rt_int_to_uint32(%s)", value), nil
		case ast.TypeEqual(sourceType, ast.Int32Type):
			return fmt.Sprintf("rt_int32_to_uint32(%s)", value), nil
		case ast.TypeEqual(sourceType, ast.FloatType):
			return fmt.Sprintf("rt_float_to_uint32(%s)", value), nil
		case ast.TypeEqual(sourceType, ast.Float32Type):
			return fmt.Sprintf("rt_float32_to_uint32(%s)", value), nil
		}
	}
	return "", fmt.Errorf("unsupported conversion from %s to %s", sourceType, targetType)
}

func emitUnaryValue(operator string, typ ast.Type, operand string) string {
	switch operator {
	case "!":
		return fmt.Sprintf("!(%s)", operand)
	case "-":
		if ast.TypeEqual(typ, ast.IntType) {
			return fmt.Sprintf("rt_sub_i64(0, %s)", operand)
		}
		if ast.TypeEqual(typ, ast.Int32Type) {
			return fmt.Sprintf("rt_sub_i32(0, %s)", operand)
		}
		return fmt.Sprintf("-(%s)", operand)
	case "~":
		switch {
		case ast.TypeEqual(typ, ast.IntType):
			return fmt.Sprintf("((int64_t)(~(uint64_t)(%s)))", operand)
		case ast.TypeEqual(typ, ast.Int32Type):
			return fmt.Sprintf("((int32_t)(~(uint32_t)(%s)))", operand)
		case ast.TypeEqual(typ, ast.Uint8Type):
			return fmt.Sprintf("((uint8_t)(~(uint32_t)(%s)))", operand)
		case ast.TypeEqual(typ, ast.Uint32Type):
			return fmt.Sprintf("(~(%s))", operand)
		}
		return fmt.Sprintf("(~(%s))", operand)
	default:
		return fmt.Sprintf("(%s%s)", operator, operand)
	}
}

func emitIntegerBinaryValue(typ ast.Type, operator string, left string, right string) (string, bool) {
	if helper, ok := checkedIntBinaryHelper(typ, operator); ok {
		return fmt.Sprintf("%s(%s, %s)", helper, left, right), true
	}
	switch operator {
	case "&", "|", "^":
		switch {
		case ast.TypeEqual(typ, ast.IntType):
			return fmt.Sprintf("((int64_t)((uint64_t)(%s) %s (uint64_t)(%s)))", left, operator, right), true
		case ast.TypeEqual(typ, ast.Int32Type):
			return fmt.Sprintf("((int32_t)((uint32_t)(%s) %s (uint32_t)(%s)))", left, operator, right), true
		case ast.TypeEqual(typ, ast.Uint8Type):
			return fmt.Sprintf("((uint8_t)((uint32_t)(%s) %s (uint32_t)(%s)))", left, operator, right), true
		case ast.TypeEqual(typ, ast.Uint32Type):
			return fmt.Sprintf("((%s) %s (%s))", left, operator, right), true
		}
	}
	return "", false
}

func checkedIntBinaryHelper(typ ast.Type, operator string) (string, bool) {
	var suffix string
	switch {
	case ast.TypeEqual(typ, ast.IntType):
		suffix = "i64"
	case ast.TypeEqual(typ, ast.Int32Type):
		suffix = "i32"
	case ast.TypeEqual(typ, ast.Uint8Type):
		suffix = "u8"
	case ast.TypeEqual(typ, ast.Uint32Type):
		suffix = "u32"
	default:
		return "", false
	}
	switch operator {
	case "+":
		return "rt_add_" + suffix, true
	case "-":
		return "rt_sub_" + suffix, true
	case "*":
		return "rt_mul_" + suffix, true
	case "/":
		return "rt_div_" + suffix, true
	case "%":
		return "rt_rem_" + suffix, true
	case "<<":
		return "rt_shl_" + suffix, true
	case ">>":
		return "rt_shr_" + suffix, true
	default:
		return "", false
	}
}

func emitBinaryExprValue(expr *ir.BinaryExpr, targetArena string, left string, right string) (string, error) {
	if expr.Operator == "in" {
		return fmt.Sprintf("rt_string_contains(%s, %s)", left, right), nil
	}
	if ast.TypeEqual(expr.Left.Type(), ast.StringType) && (expr.Operator == "==" || expr.Operator == "!=") {
		equal := fmt.Sprintf("rt_string_equal(%s, %s)", left, right)
		if expr.Operator == "!=" {
			return fmt.Sprintf("!%s", equal), nil
		}
		return equal, nil
	}
	return emitCompoundBinaryValue(expr.Type(), expr.Operator, targetArena, left, right)
}

func emitCompoundBinaryValue(typ ast.Type, operator string, targetArena string, left string, right string) (string, error) {
	if operator == "+" && ast.TypeEqual(typ, ast.StringType) {
		return fmt.Sprintf("rt_string_concat(%s, %s, %s)", targetArena, left, right), nil
	}
	if emitted, ok := emitIntegerBinaryValue(typ, operator, left, right); ok {
		return emitted, nil
	}
	return fmt.Sprintf("(%s %s %s)", left, operator, right), nil
}

func emitValueArray(elemType ast.Type, elements []ir.Expr, targetArena string) (string, error) {
	if len(elements) == 0 {
		return "NULL", nil
	}
	cType, err := emitType(elemType)
	if err != nil {
		return "", err
	}
	values := make([]string, 0, len(elements))
	for _, elem := range elements {
		value, err := emitExpr(elem, targetArena)
		if err != nil {
			return "", err
		}
		values = append(values, value)
	}
	return fmt.Sprintf("RT_ARRAY(%s, %d, %s)", cType, len(values), strings.Join(values, ", ")), nil
}

func emitOptionalBound(expr ir.Expr) (string, string, error) {
	if expr == nil {
		return "false", "0", nil
	}
	value, err := emitExpr(expr, frameArena)
	if err != nil {
		return "", "", err
	}
	return "true", value, nil
}

func mathFuncName(kind semtypes.MathCallKind) string {
	switch kind {
	case semtypes.MathCallExp:
		return "exp"
	case semtypes.MathCallSqrt:
		return "sqrt"
	default:
		return ""
	}
}

func trimParens(value string) string {
	if strings.HasPrefix(value, "(") && strings.HasSuffix(value, ")") {
		return value[1 : len(value)-1]
	}
	return value
}

func sqliteRuntimeFnName(kind semtypes.SQLiteCallKind) string {
	switch kind {
	case semtypes.SQLiteCallOpen:
		return "rt_sqlite_open"
	case semtypes.SQLiteCallOpenThreadLocal:
		return "rt_sqlite_open_thread_local"
	case semtypes.SQLiteCallClose:
		return "rt_sqlite_close"
	case semtypes.SQLiteCallExec:
		return "rt_sqlite_exec"
	case semtypes.SQLiteCallQuery:
		return "rt_sqlite_query"
	case semtypes.SQLiteCallLastInsertRowID:
		return "rt_sqlite_last_insert_rowid"
	case semtypes.SQLiteCallChanges:
		return "rt_sqlite_changes"
	case semtypes.SQLiteCallTotalChanges:
		return "rt_sqlite_total_changes"
	case semtypes.SQLiteCallBegin:
		return "rt_sqlite_begin"
	case semtypes.SQLiteCallCommit:
		return "rt_sqlite_commit"
	case semtypes.SQLiteCallRollback:
		return "rt_sqlite_rollback"
	case semtypes.SQLiteCallPrepare:
		return "rt_sqlite_prepare"
	case semtypes.SQLiteCallStep:
		return "rt_sqlite_step"
	case semtypes.SQLiteCallReset:
		return "rt_sqlite_reset"
	case semtypes.SQLiteCallClearBindings:
		return "rt_sqlite_clear_bindings"
	case semtypes.SQLiteCallFinalize:
		return "rt_sqlite_finalize"
	case semtypes.SQLiteCallBindInt:
		return "rt_sqlite_bind_int"
	case semtypes.SQLiteCallBindFloat:
		return "rt_sqlite_bind_float"
	case semtypes.SQLiteCallBindText:
		return "rt_sqlite_bind_text"
	case semtypes.SQLiteCallBindNull:
		return "rt_sqlite_bind_null"
	case semtypes.SQLiteCallBindIndex:
		return "rt_sqlite_bind_index"
	case semtypes.SQLiteCallColumnCount:
		return "rt_sqlite_column_count"
	case semtypes.SQLiteCallColumnName:
		return "rt_sqlite_column_name"
	case semtypes.SQLiteCallColumnIndex:
		return "rt_sqlite_column_index"
	case semtypes.SQLiteCallColumnType:
		return "rt_sqlite_column_type"
	case semtypes.SQLiteCallColumnInt:
		return "rt_sqlite_column_int"
	case semtypes.SQLiteCallColumnFloat:
		return "rt_sqlite_column_float"
	case semtypes.SQLiteCallColumnText:
		return "rt_sqlite_column_text"
	case semtypes.SQLiteCallColumnIsNull:
		return "rt_sqlite_column_is_null"
	default:
		panic("unknown sqlite call kind: " + string(kind))
	}
}

func isOpaqueRuntimeStruct(name string) bool {
	return name == "trux_json_doc" || name == "trux_json_val" || name == "trux_json_mut_doc" || name == "trux_json_mut_val" || name == "trux_jwt_claims" ||
		name == "trux_net_conn" || name == "trux_net_listener" || name == "trux_net_udp" || name == "trux_net_response"
}

func netAllocatesInTarget(kind semtypes.NetCallKind) bool {
	switch kind {
	case semtypes.NetCallListenerPort, semtypes.NetCallCloseListener,
		semtypes.NetCallClose, semtypes.NetCallUDPPort,
		semtypes.NetCallCloseUDP, semtypes.NetCallResponseStatus:
		return false
	default:
		return true
	}
}

func netRuntimeFnName(kind semtypes.NetCallKind) string {
	switch kind {
	case semtypes.NetCallListenTCP:
		return "rt_net_listen_tcp"
	case semtypes.NetCallListenerPort:
		return "rt_net_listener_port"
	case semtypes.NetCallAccept:
		return "rt_net_accept"
	case semtypes.NetCallCloseListener:
		return "rt_net_close_listener"
	case semtypes.NetCallDialTCP:
		return "rt_net_dial_tcp"
	case semtypes.NetCallSetTimeoutMillis:
		return "rt_net_set_timeout_millis"
	case semtypes.NetCallWrite:
		return "rt_net_write"
	case semtypes.NetCallWriteString:
		return "rt_net_write_string"
	case semtypes.NetCallRead:
		return "rt_net_read"
	case semtypes.NetCallReadString:
		return "rt_net_read_string"
	case semtypes.NetCallClose:
		return "rt_net_close"
	case semtypes.NetCallBindUDP:
		return "rt_net_bind_udp"
	case semtypes.NetCallUDPPort:
		return "rt_net_udp_port"
	case semtypes.NetCallUDPSetTimeout:
		return "rt_net_udp_set_timeout_millis"
	case semtypes.NetCallUDPSendTo:
		return "rt_net_udp_send_to"
	case semtypes.NetCallUDPRecv:
		return "rt_net_udp_recv"
	case semtypes.NetCallCloseUDP:
		return "rt_net_close_udp"
	case semtypes.NetCallHTTPGet:
		return "rt_net_http_get"
	case semtypes.NetCallHTTPPost:
		return "rt_net_http_post"
	case semtypes.NetCallHTTPRequest:
		return "rt_net_http_request"
	case semtypes.NetCallResponseStatus:
		return "rt_net_response_status"
	case semtypes.NetCallResponseBody:
		return "rt_net_response_body"
	case semtypes.NetCallResponseHeader:
		return "rt_net_response_header"
	case semtypes.NetCallResponseHeaders:
		return "rt_net_response_headers"
	default:
		panic("unknown net call kind: " + string(kind))
	}
}

func jwtRuntimeFnName(kind semtypes.JWTCallKind) string {
	switch kind {
	case semtypes.JWTCallSign:
		return "rt_jwt_sign"
	case semtypes.JWTCallVerify:
		return "rt_jwt_verify"
	case semtypes.JWTCallGetString:
		return "rt_jwt_get_string"
	case semtypes.JWTCallGetInt:
		return "rt_jwt_get_int"
	case semtypes.JWTCallGetBool:
		return "rt_jwt_get_bool"
	case semtypes.JWTCallGetFloat:
		return "rt_jwt_get_float"
	default:
		panic("unknown jwt call kind: " + string(kind))
	}
}

func jsonRuntimeFnName(kind semtypes.JSONCallKind) string {
	switch kind {
	case semtypes.JSONCallParse:
		return "rt_json_parse"
	case semtypes.JSONCallRoot:
		return "rt_json_root"
	case semtypes.JSONCallGet:
		return "rt_json_get"
	case semtypes.JSONCallAt:
		return "rt_json_at"
	case semtypes.JSONCallLen:
		return "rt_json_len"
	case semtypes.JSONCallIsObject:
		return "rt_json_is_object"
	case semtypes.JSONCallIsArray:
		return "rt_json_is_array"
	case semtypes.JSONCallIsString:
		return "rt_json_is_string"
	case semtypes.JSONCallIsInt:
		return "rt_json_is_int"
	case semtypes.JSONCallIsFloat:
		return "rt_json_is_float"
	case semtypes.JSONCallIsBool:
		return "rt_json_is_bool"
	case semtypes.JSONCallIsNull:
		return "rt_json_is_null"
	case semtypes.JSONCallGetString:
		return "rt_json_get_string"
	case semtypes.JSONCallGetInt:
		return "rt_json_get_int"
	case semtypes.JSONCallGetFloat:
		return "rt_json_get_float"
	case semtypes.JSONCallGetBool:
		return "rt_json_get_bool"
	case semtypes.JSONCallFieldString:
		return "rt_json_field_string"
	case semtypes.JSONCallFieldInt:
		return "rt_json_field_int"
	case semtypes.JSONCallFieldFloat:
		return "rt_json_field_float"
	case semtypes.JSONCallFieldBool:
		return "rt_json_field_bool"
	case semtypes.JSONCallDecodeMap:
		return "rt_json_decode_map"
	case semtypes.JSONCallEncodeMap:
		return "rt_json_encode_map"
	case semtypes.JSONCallStringify:
		return "rt_json_stringify"
	case semtypes.JSONCallValid:
		return "rt_json_valid"
	case semtypes.JSONCallNewDoc:
		return "rt_json_new_doc"
	case semtypes.JSONCallNewObject:
		return "rt_json_new_object"
	case semtypes.JSONCallNewArray:
		return "rt_json_new_array"
	case semtypes.JSONCallSetRoot:
		return "rt_json_set_root"
	case semtypes.JSONCallAddString:
		return "rt_json_add_string"
	case semtypes.JSONCallAddInt:
		return "rt_json_add_int"
	case semtypes.JSONCallAddFloat:
		return "rt_json_add_float"
	case semtypes.JSONCallAddBool:
		return "rt_json_add_bool"
	case semtypes.JSONCallAddNull:
		return "rt_json_add_null"
	case semtypes.JSONCallAddVal:
		return "rt_json_add_val"
	case semtypes.JSONCallAppendVal:
		return "rt_json_append_val"
	case semtypes.JSONCallWrite:
		return "rt_json_write"
	default:
		panic("unknown json call kind: " + string(kind))
	}
}

func stringsAllocatesInTarget(kind semtypes.StringsCallKind) bool {
	switch kind {
	case semtypes.StringsCallBuilder, semtypes.StringsCallBuild,
		semtypes.StringsCallSplit, semtypes.StringsCallJoin,
		semtypes.StringsCallTrim, semtypes.StringsCallTrimLeft, semtypes.StringsCallTrimRight,
		semtypes.StringsCallTrimChars, semtypes.StringsCallTrimPrefix, semtypes.StringsCallTrimSuffix,
		semtypes.StringsCallReplace, semtypes.StringsCallReplaceAll,
		semtypes.StringsCallToLower, semtypes.StringsCallToUpper, semtypes.StringsCallRepeat:
		return true
	default:
		return false
	}
}

func stringsRuntimeFnName(kind semtypes.StringsCallKind) string {
	switch kind {
	case semtypes.StringsCallBuilder:
		return "rt_string_builder_new"
	case semtypes.StringsCallAppend:
		return "rt_string_builder_append"
	case semtypes.StringsCallBuild:
		return "rt_string_builder_build"
	case semtypes.StringsCallLen:
		return "rt_string_builder_len"
	case semtypes.StringsCallReset:
		return "rt_string_builder_reset"
	case semtypes.StringsCallSplit:
		return "rt_strings_split"
	case semtypes.StringsCallJoin:
		return "rt_strings_join"
	case semtypes.StringsCallTrim:
		return "rt_strings_trim"
	case semtypes.StringsCallTrimLeft:
		return "rt_strings_trim_left"
	case semtypes.StringsCallTrimRight:
		return "rt_strings_trim_right"
	case semtypes.StringsCallTrimChars:
		return "rt_strings_trim_chars"
	case semtypes.StringsCallTrimPrefix:
		return "rt_strings_trim_prefix"
	case semtypes.StringsCallTrimSuffix:
		return "rt_strings_trim_suffix"
	case semtypes.StringsCallReplace:
		return "rt_strings_replace"
	case semtypes.StringsCallReplaceAll:
		return "rt_strings_replace_all"
	case semtypes.StringsCallHasPrefix:
		return "rt_strings_has_prefix"
	case semtypes.StringsCallHasSuffix:
		return "rt_strings_has_suffix"
	case semtypes.StringsCallIndex:
		return "rt_strings_index"
	case semtypes.StringsCallCount:
		return "rt_strings_count"
	case semtypes.StringsCallToLower:
		return "rt_strings_to_lower"
	case semtypes.StringsCallToUpper:
		return "rt_strings_to_upper"
	case semtypes.StringsCallRepeat:
		return "rt_strings_repeat"
	default:
		panic("unknown strings call kind: " + string(kind))
	}
}

func strconvRuntimeFnName(kind semtypes.StrconvCallKind) string {
	switch kind {
	case semtypes.StrconvCallParseInt:
		return "rt_strconv_parse_int"
	case semtypes.StrconvCallParseIntBase:
		return "rt_strconv_parse_int_base"
	case semtypes.StrconvCallParseFloat:
		return "rt_strconv_parse_float"
	case semtypes.StrconvCallParseBool:
		return "rt_strconv_parse_bool"
	case semtypes.StrconvCallFormatInt:
		return "rt_strconv_format_int"
	case semtypes.StrconvCallFormatIntBase:
		return "rt_strconv_format_int_base"
	case semtypes.StrconvCallFormatFloat:
		return "rt_strconv_format_float"
	case semtypes.StrconvCallFormatBool:
		return "rt_strconv_format_bool"
	default:
		panic("unknown strconv call kind: " + string(kind))
	}
}

func osRuntimeFnName(kind semtypes.OSCallKind) string {
	switch kind {
	case semtypes.OSCallArgs:
		return "rt_os_args"
	case semtypes.OSCallGetenv:
		return "rt_os_getenv"
	case semtypes.OSCallLookupEnv:
		return "rt_os_lookup_env"
	default:
		panic("unknown os call kind: " + string(kind))
	}
}

func bytesAllocatesInTarget(kind semtypes.BytesCallKind) bool {
	switch kind {
	case semtypes.BytesCallFromString,
		semtypes.BytesCallToString,
		semtypes.BytesCallReadUint32LE,
		semtypes.BytesCallReadUint32BE,
		semtypes.BytesCallReadInt32LE,
		semtypes.BytesCallReadInt32BE,
		semtypes.BytesCallReadInt64LE,
		semtypes.BytesCallReadInt64BE,
		semtypes.BytesCallReadFloat32LE,
		semtypes.BytesCallReadFloat32BE,
		semtypes.BytesCallReadFloat64LE,
		semtypes.BytesCallReadFloat64BE,
		semtypes.BytesCallHexEncode,
		semtypes.BytesCallHexDecode,
		semtypes.BytesCallBase64Encode,
		semtypes.BytesCallBase64Decode,
		semtypes.BytesCallBase64URLEncode,
		semtypes.BytesCallBase64URLDecode:
		return true
	default:
		return false
	}
}

func bytesRuntimeFnName(kind semtypes.BytesCallKind) string {
	switch kind {
	case semtypes.BytesCallFromString:
		return "rt_bytes_from_string"
	case semtypes.BytesCallToString:
		return "rt_bytes_to_string"
	case semtypes.BytesCallAppendString:
		return "rt_bytes_append_string"
	case semtypes.BytesCallAppendBytes:
		return "rt_bytes_append_bytes"
	case semtypes.BytesCallEqual:
		return "rt_bytes_equal"
	case semtypes.BytesCallAppendUint32LE:
		return "rt_bytes_append_u32_le"
	case semtypes.BytesCallAppendUint32BE:
		return "rt_bytes_append_u32_be"
	case semtypes.BytesCallAppendInt32LE:
		return "rt_bytes_append_i32_le"
	case semtypes.BytesCallAppendInt32BE:
		return "rt_bytes_append_i32_be"
	case semtypes.BytesCallAppendInt64LE:
		return "rt_bytes_append_i64_le"
	case semtypes.BytesCallAppendInt64BE:
		return "rt_bytes_append_i64_be"
	case semtypes.BytesCallAppendFloat32LE:
		return "rt_bytes_append_f32_le"
	case semtypes.BytesCallAppendFloat32BE:
		return "rt_bytes_append_f32_be"
	case semtypes.BytesCallAppendFloat64LE:
		return "rt_bytes_append_f64_le"
	case semtypes.BytesCallAppendFloat64BE:
		return "rt_bytes_append_f64_be"
	case semtypes.BytesCallReadUint32LE:
		return "rt_bytes_read_u32_le"
	case semtypes.BytesCallReadUint32BE:
		return "rt_bytes_read_u32_be"
	case semtypes.BytesCallReadInt32LE:
		return "rt_bytes_read_i32_le"
	case semtypes.BytesCallReadInt32BE:
		return "rt_bytes_read_i32_be"
	case semtypes.BytesCallReadInt64LE:
		return "rt_bytes_read_i64_le"
	case semtypes.BytesCallReadInt64BE:
		return "rt_bytes_read_i64_be"
	case semtypes.BytesCallReadFloat32LE:
		return "rt_bytes_read_f32_le"
	case semtypes.BytesCallReadFloat32BE:
		return "rt_bytes_read_f32_be"
	case semtypes.BytesCallReadFloat64LE:
		return "rt_bytes_read_f64_le"
	case semtypes.BytesCallReadFloat64BE:
		return "rt_bytes_read_f64_be"
	case semtypes.BytesCallHexEncode:
		return "rt_bytes_hex_encode"
	case semtypes.BytesCallHexDecode:
		return "rt_bytes_hex_decode"
	case semtypes.BytesCallBase64Encode:
		return "rt_bytes_base64_encode"
	case semtypes.BytesCallBase64Decode:
		return "rt_bytes_base64_decode"
	case semtypes.BytesCallBase64URLEncode:
		return "rt_bytes_base64url_encode"
	case semtypes.BytesCallBase64URLDecode:
		return "rt_bytes_base64url_decode"
	default:
		panic("unknown bytes call kind: " + string(kind))
	}
}

func collectionDataLenExpr(typ ast.Type, value string) (string, string) {
	if _, isList := typ.(*ast.ListType); isList {
		return fmt.Sprintf("(%s)->data", value), fmt.Sprintf("(%s)->len", value)
	}
	return fmt.Sprintf("(%s).data", value), fmt.Sprintf("(%s).len", value)
}

func sortRuntimeFnName(kind semtypes.SortCallKind) string {
	switch kind {
	case semtypes.SortCallInts:
		return "rt_sort_ints"
	case semtypes.SortCallFloats:
		return "rt_sort_floats"
	case semtypes.SortCallStrings:
		return "rt_sort_strings"
	case semtypes.SortCallReverseInts:
		return "rt_reverse_ints"
	case semtypes.SortCallReverseFloats:
		return "rt_reverse_floats"
	case semtypes.SortCallReverseStrings:
		return "rt_reverse_strings"
	case semtypes.SortCallIsSortedInts:
		return "rt_is_sorted_ints"
	case semtypes.SortCallIsSortedFloats:
		return "rt_is_sorted_floats"
	case semtypes.SortCallIsSortedStrings:
		return "rt_is_sorted_strings"
	case semtypes.SortCallSearchInts:
		return "rt_search_ints"
	case semtypes.SortCallSearchFloats:
		return "rt_search_floats"
	case semtypes.SortCallSearchStrings:
		return "rt_search_strings"
	case semtypes.SortCallBinarySearchInts:
		return "rt_binary_search_ints"
	case semtypes.SortCallBinarySearchFloats:
		return "rt_binary_search_floats"
	case semtypes.SortCallBinarySearchStrings:
		return "rt_binary_search_strings"
	default:
		panic("unknown sort call kind: " + string(kind))
	}
}

func randRuntimeFnName(kind semtypes.RandCallKind) string {
	switch kind {
	case semtypes.RandCallNew:
		return "rt_rand_new"
	case semtypes.RandCallNextInt:
		return "rt_rand_next_int"
	case semtypes.RandCallIntn:
		return "rt_rand_intn"
	case semtypes.RandCallIntRange:
		return "rt_rand_int_range"
	case semtypes.RandCallNextFloat:
		return "rt_rand_next_float"
	case semtypes.RandCallShuffleInts:
		return "rt_rand_shuffle_ints"
	case semtypes.RandCallShuffleFloats:
		return "rt_rand_shuffle_floats"
	case semtypes.RandCallShuffleStrings:
		return "rt_rand_shuffle_strings"
	default:
		panic("unknown rand call kind: " + string(kind))
	}
}

func emitFmtArgWrap(typ ast.Type, value string) string {
	if et, isEnum := typ.(*ast.EnumType); isEnum {
		return fmt.Sprintf("rt_fmt_arg_str(%s(%s))", mangleEnumNameHelper(et.TargetName()), value)
	}
	switch {
	case ast.IsSignedIntType(typ):
		return fmt.Sprintf("rt_fmt_arg_i64((int64_t)(%s))", value)
	case ast.IsUnsignedIntType(typ):
		return fmt.Sprintf("rt_fmt_arg_u64((uint64_t)(%s))", value)
	case ast.IsFloatType(typ):
		return fmt.Sprintf("rt_fmt_arg_f64((double)(%s))", value)
	case ast.TypeEqual(typ, ast.BoolType):
		return fmt.Sprintf("rt_fmt_arg_bool(%s)", value)
	case ast.TypeEqual(typ, ast.StringType):
		return fmt.Sprintf("rt_fmt_arg_str(%s)", value)
	case ast.TypeEqual(typ, ast.ErrorType):
		return fmt.Sprintf("rt_fmt_arg_err(%s)", value)
	default:
		panic("unsupported fmt arg type: " + typ.String())
	}
}
