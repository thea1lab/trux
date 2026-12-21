package c

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
	semtypes "github.com/claudioscheer/trux/internal/types"
)

func emitDeviceSignature(out *bytes.Buffer, fn *ir.Func) error {
	result, err := emitKernelType(fn.ReturnType)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "static __device__ %s %s(", result, mangleFunc(fn.Name))
	for i, param := range fn.Params {
		typ, err := emitKernelType(param.Type)
		if err != nil {
			return err
		}
		if i > 0 {
			fmt.Fprint(out, ", ")
		}
		fmt.Fprintf(out, "%s %s", typ, mangleIdent(param.Name))
	}
	fmt.Fprint(out, ")")
	return nil
}

func emitKernelSignature(out *bytes.Buffer, fn *ir.Func, prototype bool) error {
	if prototype {
		fmt.Fprintln(out, "template<bool trux_track = true>")
	} else {
		fmt.Fprintln(out, "template<bool trux_track>")
	}
	fmt.Fprintf(out, "__global__ void %s(", mangleKernel(fn.Name))
	sep := false
	writeParam := func(typ string, name string) {
		if sep {
			fmt.Fprint(out, ", ")
		}
		sep = true
		fmt.Fprintf(out, "%s %s", typ, name)
	}
	if fn.Injected >= 1 {
		writeParam("int64_t", "trux_dim_x")
	}
	if fn.Injected == 2 {
		writeParam("int64_t", "trux_dim_y")
	}
	for i, param := range fn.Params {
		if i < fn.Injected {
			continue
		}
		paramType, err := emitKernelType(param.Type)
		if err != nil {
			return err
		}
		writeParam(paramType, mangleIdent(param.Name))
	}
	fmt.Fprint(out, ")")
	if prototype {
		fmt.Fprintln(out, ";")
	}
	return nil
}

func emitKernelPrototype(out *bytes.Buffer, fn *ir.Func) error {
	return emitKernelSignature(out, fn, true)
}

const (
	gpuGlobalX = "((int64_t)blockIdx.x * blockDim.x + threadIdx.x)"
	gpuGlobalY = "((int64_t)blockIdx.y * blockDim.y + threadIdx.y)"
	gpuGlobalZ = "((int64_t)blockIdx.z * blockDim.z + threadIdx.z)"
)

func emitKernelFunc(out *bytes.Buffer, fn *ir.Func, opts Options) error {
	emitLine(out, "", fn.Pos, opts.SourceRoot)
	if err := emitKernelSignature(out, fn, false); err != nil {
		return err
	}
	fmt.Fprintln(out, " {")
	bodyLevel := 1
	if fn.Injected == 1 {
		name := mangleIdent(fn.Params[0].Name)
		fmt.Fprintf(out, "    int64_t %s = %s;\n", name, gpuGlobalX)
		if !fn.Cooperative {
			fmt.Fprintf(out, "    if (%s < trux_dim_x) {\n", name)
			bodyLevel = 2
		}
	} else if fn.Injected == 2 {
		row := mangleIdent(fn.Params[0].Name)
		col := mangleIdent(fn.Params[1].Name)
		fmt.Fprintf(out, "    int64_t %s = %s;\n", row, gpuGlobalY)
		fmt.Fprintf(out, "    int64_t %s = %s;\n", col, gpuGlobalX)
		if !fn.Cooperative {
			fmt.Fprintf(out, "    if (%s < trux_dim_y && %s < trux_dim_x) {\n", row, col)
			bodyLevel = 2
		}
	}
	if err := emitKernelStmts(out, fn.Body, bodyLevel, opts, &loopStack{}); err != nil {
		return err
	}
	if bodyLevel == 2 {
		fmt.Fprintln(out, "    }")
	}
	fmt.Fprintln(out, "}")
	return nil
}

func (e *funcEmitter) emitGPULaunchStmt(out *bytes.Buffer, stmt *ir.GPULaunchStmt, indent string) error {
	dims := make([]emittedExpr, 0, len(stmt.Dims))
	for _, dim := range stmt.Dims {
		value, err := e.emitOrderedOperand(dim, e.scratch)
		if err != nil {
			return err
		}
		dims = append(dims, value)
	}
	args := make([]emittedExpr, 0, len(stmt.Args))
	var kernel *ir.Func
	for _, k := range e.program.Kernels {
		if k.Name == stmt.KernelName {
			kernel = k
			break
		}
	}
	var targets, buffers, guards []string
	bufferArgs := map[string]string{}
	var bufferWrites []bool
	for i, arg := range stmt.Args {
		writes := kernel == nil || kernel.BufferWrites == nil || kernel.BufferWrites[kernel.Params[i+stmt.Axes].Name]
		value, err := e.emitOrderedOperand(arg, e.scratch)
		if err != nil {
			return err
		}
		if _, buffer := arg.Type().(*ast.GPUBufferType); buffer {
			// Use the same handle for access tracking and launch, even
			// when the argument is a workspace lookup or function call.
			if _, ident := arg.(*ir.IdentExpr); !ident {
				tmp, err := e.newTemp(arg.Type(), value.value)
				if err != nil {
					return err
				}
				value.prelude = append(value.prelude, tmp.decl)
				value.value = tmp.name
			}
			if kernel != nil {
				bufferArgs[kernel.Params[i+stmt.Axes].Name] = value.value
			}
			if writes {
				targets = append(targets, value.value)
			}
			buffers = append(buffers, value.value)
			bufferWrites = append(bufferWrites, writes)
			value.value = fmt.Sprintf("rt_gpu_arg(%s, %t)", value.value, writes)
		}
		args = append(args, value)
	}
	dimValues := make([]string, 0, len(dims))
	for _, dim := range dims {
		e.writePrelude(out, indent, dim.prelude)
		dimValues = append(dimValues, dim.value)
	}
	argValues := make([]string, 0, len(args))
	for _, arg := range args {
		e.writePrelude(out, indent, arg.prelude)
		argValues = append(argValues, arg.value)
	}
	if kernel != nil && kernel.Independent {
		paramArgs := make(map[string]string, len(argValues))
		for i, param := range kernel.Params[stmt.Axes:] {
			paramArgs[param.Name] = argValues[i]
		}
		seenGuards := make(map[string]bool)
		addGuard := func(g string) {
			if g != "" && !seenGuards[g] {
				seenGuards[g] = true
				guards = append(guards, g)
			}
		}
		for _, proof := range kernel.AccessProofs {
			if proof.RowWidth != "" {
				addGuard(fmt.Sprintf("rt_gpu_rows_fit(%s, %s, %s)", bufferArgs[proof.Buffer], dimValues[0], paramArgs[proof.RowWidth]))
				if proof.RowDivisor != "" && proof.RowDivisor != proof.RowWidth {
					addGuard(fmt.Sprintf("(%s) > 0", paramArgs[proof.RowDivisor]))
				}
			} else if stmt.Axes == 1 {
				if _, isConst := proof.RowStride.ConstValue(); !isConst {
					strideVal, okVar := e.emitUniformGuardExpr(out, indent, proof.RowStride, paramArgs)
					addGuard(okVar)
					addGuard(fmt.Sprintf("(%s) != 0", strideVal))
				}
			} else if stmt.Axes == 2 {
				rowVal, rowOk := e.emitUniformGuardExpr(out, indent, proof.RowStride, paramArgs)
				colVal, colOk := e.emitUniformGuardExpr(out, indent, proof.ColStride, paramArgs)
				addGuard(rowOk)
				addGuard(colOk)
				addGuard(fmt.Sprintf("rt_gpu_2d_independent(%s, %s, %s, %s)", rowVal, colVal, dimValues[1], dimValues[0]))
			}
		}
		// Two view pointers can differ while their ranges overlap.
		for i, a := range buffers {
			for j, b := range buffers[:i] {
				if bufferWrites[i] || bufferWrites[j] {
					addGuard(fmt.Sprintf("rt_gpu_disjoint(%s, %s)", a, b))
				}
			}
		}
	}
	var launch string
	switch stmt.Axes {
	case 1:
		launch = fmt.Sprintf("%s<<<dim3(rt_gpu_launch_dim(%s, 256), 1u, 1u), dim3(256u, 1u, 1u), 0, rt_gpu_launch_stream()>>>(%s)", mangleKernel(stmt.KernelName), dimValues[0], strings.Join(append([]string{dimValues[0]}, argValues...), ", "))
	case 2:
		launch = fmt.Sprintf("%s<<<dim3(rt_gpu_launch_dim(%s, 16), rt_gpu_launch_dim(%s, 16), 1u), dim3(16u, 16u, 1u), 0, rt_gpu_launch_stream()>>>(%s)", mangleKernel(stmt.KernelName), dimValues[0], dimValues[1], strings.Join(append([]string{dimValues[0], dimValues[1]}, argValues...), ", "))
	default:
		launch = fmt.Sprintf("%s<<<dim3(rt_gpu_launch_dim(%s, 1), rt_gpu_launch_dim(%s, 1), rt_gpu_launch_dim(%s, 1)), dim3(rt_gpu_launch_dim(%s, 1), rt_gpu_launch_dim(%s, 1), rt_gpu_launch_dim(%s, 1)), 0, rt_gpu_launch_stream()>>>(%s)", mangleKernel(stmt.KernelName), dimValues[0], dimValues[1], dimValues[2], dimValues[3], dimValues[4], dimValues[5], strings.Join(argValues, ", "))
	}
	fast := kernel != nil && kernel.Independent
	if fast {
		untracked := strings.Replace(launch, "<<<", "<false><<<", 1)
		if len(guards) == 0 {
			fmt.Fprintf(out, "%s%s;\n", indent, untracked)
		} else {
			fmt.Fprintf(out, "%sif (%s) {\n%s    %s;\n%s} else {\n", indent, strings.Join(guards, " && "), indent, untracked, indent)
		}
	}
	if !fast || len(guards) > 0 {
		prefix := indent
		if fast {
			prefix += "    "
		}
		for _, target := range targets {
			fmt.Fprintf(out, "%srt_gpu_watch(%s);\n", prefix, target)
		}
		fmt.Fprintf(out, "%s%s;\n", prefix, launch)
		if fast {
			fmt.Fprintf(out, "%s}\n", indent)
		}
	}
	fmt.Fprintf(out, "%srt_gpu_check_launch();\n", indent)
	return nil
}

func emitKernelType(typ ast.Type) (string, error) {
	switch typ := typ.(type) {
	case ast.ScalarType:
		return emitType(typ)
	case *ast.EnumType:
		return "int64_t", nil
	case *ast.GPUBufferType:
		elem, err := emitType(typ.Elem)
		if err != nil {
			return "", err
		}
		return "rt_gpu_view<" + elem + ">", nil
	default:
		return "", fmt.Errorf("unsupported kernel type %s", typ)
	}
}

type loopStack struct {
	labels []string
	next   int
}

func (s *loopStack) push() string {
	label := fmt.Sprintf("trux_continue_%d", s.next)
	s.next++
	s.labels = append(s.labels, label)
	return label
}

func (s *loopStack) pop() {
	s.labels = s.labels[:len(s.labels)-1]
}

func emitKernelStmts(out *bytes.Buffer, stmts []ir.Stmt, level int, opts Options, loops *loopStack) error {
	for _, stmt := range stmts {
		if err := emitKernelStmt(out, stmt, level, opts, loops); err != nil {
			return err
		}
	}
	return nil
}

func emitKernelStmt(out *bytes.Buffer, stmt ir.Stmt, level int, opts Options, loops *loopStack) error {
	indent := strings.Repeat("    ", level)
	emitLine(out, indent, stmtPos(stmt), opts.SourceRoot)
	switch stmt := stmt.(type) {
	case *ir.GPUAtomicStmt:
		buffer, err := emitKernelExpr(stmt.Buffer)
		if err != nil {
			return err
		}
		index, err := emitKernelExpr(stmt.Index)
		if err != nil {
			return err
		}
		value, err := emitKernelExpr(stmt.Value)
		if err != nil {
			return err
		}
		elem, err := emitKernelType(stmt.Value.Type())
		if err != nil {
			return err
		}
		op := map[semtypes.GPUCallKind]int{semtypes.GPUCallAtomicAdd: 0, semtypes.GPUCallAtomicMin: 1, semtypes.GPUCallAtomicMax: 2}
		fmt.Fprintf(out, "%srt_gpu_atomic<%d, %s>(%s, %s, %s, __FILE__, %d);\n", indent, op[stmt.Kind], elem, buffer, index, value, stmt.Pos.Line)
	case *ir.GPUBarrierStmt:
		fmt.Fprintf(out, "%s__syncthreads();\n", indent)
	case *ir.GPUSharedStmt:
		elem, err := emitKernelType(stmt.Type.Elem)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "%s__shared__ %s %s[%d];\n", indent, elem, mangleIdent(stmt.Name), stmt.Type.Length)
	case *ir.ExprStmt:
		value, err := emitKernelExpr(stmt.Expr)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "%s(void)(%s);\n", indent, value)
	case *ir.ReturnStmt:
		value, err := emitKernelExpr(stmt.Value)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "%sreturn %s;\n", indent, value)
	case *ir.LetStmt:
		typ, err := emitKernelType(stmt.Type)
		if err != nil {
			return err
		}
		value, err := emitKernelExpr(stmt.Value)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "%s%s %s = %s;\n", indent, typ, mangleIdent(stmt.Name), value)
	case *ir.AssignStmt:
		value, err := emitKernelExpr(stmt.Value)
		if err != nil {
			return err
		}
		if stmt.Operator != "" {
			combined, err := emitCompoundBinaryValue(stmt.Value.Type(), stmt.Operator, "", mangleIdent(stmt.Name), value)
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "%s%s = %s;\n", indent, mangleIdent(stmt.Name), combined)
			break
		}
		fmt.Fprintf(out, "%s%s = %s;\n", indent, mangleIdent(stmt.Name), value)
	case *ir.IndexAssignStmt:
		if stmt.Operator != "" {
			idxVal, err := emitKernelExpr(stmt.Target.Index)
			if err != nil {
				return err
			}
			bufVal, err := emitKernelExpr(stmt.Target.Collection)
			if err != nil {
				return err
			}
			value, err := emitKernelExpr(stmt.Value)
			if err != nil {
				return err
			}
			idxName := fmt.Sprintf("trux_kidx_%d", loops.next)
			loops.next++
			readAccess := kernelAccess(stmt.Target, bufVal, idxName, false)
			writeAccess := kernelAccess(stmt.Target, bufVal, idxName, true)
			combined, err := emitCompoundBinaryValue(stmt.Value.Type(), stmt.Operator, "", readAccess, value)
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "%s{\n", indent)
			fmt.Fprintf(out, "%s    int64_t %s = %s;\n", indent, idxName, idxVal)
			fmt.Fprintf(out, "%s    %s = %s;\n", indent, writeAccess, combined)
			fmt.Fprintf(out, "%s}\n", indent)
			break
		}
		target, err := emitKernelIndex(stmt.Target, true)
		if err != nil {
			return err
		}
		value, err := emitKernelExpr(stmt.Value)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "%s%s = %s;\n", indent, target, value)
	case *ir.IfStmt:
		condition, err := emitKernelExpr(stmt.Condition)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "%sif (%s) {\n", indent, trimParens(condition))
		if err := emitKernelStmts(out, stmt.Then, level+1, opts, loops); err != nil {
			return err
		}
		if len(stmt.Else) == 0 {
			fmt.Fprintf(out, "%s}\n", indent)
			break
		}
		fmt.Fprintf(out, "%s} else {\n", indent)
		if err := emitKernelStmts(out, stmt.Else, level+1, opts, loops); err != nil {
			return err
		}
		fmt.Fprintf(out, "%s}\n", indent)
	case *ir.SwitchStmt:
		valType, err := emitType(stmt.Value.Type())
		if err != nil {
			return err
		}
		scrutinee, err := emitKernelExpr(stmt.Value)
		if err != nil {
			return err
		}
		id := loops.next
		loops.next++
		swVar := fmt.Sprintf("trux_kswitch_%d", id)
		fmt.Fprintf(out, "%s{\n", indent)
		fmt.Fprintf(out, "%s    %s %s = %s;\n", indent, valType, swVar, scrutinee)
		var defaultCase *ir.SwitchCase
		first := true
		for idx := range stmt.Cases {
			sc := &stmt.Cases[idx]
			if sc.IsDefault {
				defaultCase = sc
				continue
			}
			conds := make([]string, 0, len(sc.Values))
			for _, v := range sc.Values {
				ev, err := emitKernelExpr(v)
				if err != nil {
					return err
				}
				conds = append(conds, fmt.Sprintf("(%s == %s)", swVar, ev))
			}
			if first {
				fmt.Fprintf(out, "%s    if (%s) {\n", indent, strings.Join(conds, " || "))
				first = false
			} else {
				fmt.Fprintf(out, "%s    } else if (%s) {\n", indent, strings.Join(conds, " || "))
			}
			if err := emitKernelStmts(out, sc.Body, level+2, opts, loops); err != nil {
				return err
			}
		}
		if defaultCase != nil {
			if first {
				fmt.Fprintf(out, "%s    {\n", indent)
			} else {
				fmt.Fprintf(out, "%s    } else {\n", indent)
			}
			if err := emitKernelStmts(out, defaultCase.Body, level+2, opts, loops); err != nil {
				return err
			}
			fmt.Fprintf(out, "%s    }\n", indent)
		} else if !first {
			fmt.Fprintf(out, "%s    }\n", indent)
		}
		fmt.Fprintf(out, "%s}\n", indent)
	case *ir.ForStmt:
		fmt.Fprintf(out, "%s{\n", indent)
		if stmt.Init != nil {
			if err := emitKernelStmt(out, stmt.Init, level+1, opts, loops); err != nil {
				return err
			}
		}
		if stmt.Condition == nil {
			fmt.Fprintf(out, "%s    for (;;) {\n", indent)
		} else {
			condition, err := emitKernelExpr(stmt.Condition)
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "%s    for (; %s;) {\n", indent, trimParens(condition))
		}
		label := loops.push()
		if err := emitKernelStmts(out, stmt.Body, level+2, opts, loops); err != nil {
			return err
		}
		if loopHasContinue(stmt.Body) {
			fmt.Fprintf(out, "%s%s:\n", indent+"        ", label)
			if stmt.Post == nil {
				fmt.Fprintf(out, "%s(void)0;\n", indent+"        ")
			}
		}
		if stmt.Post != nil {
			if err := emitKernelStmt(out, stmt.Post, level+2, opts, loops); err != nil {
				return err
			}
		}
		loops.pop()
		fmt.Fprintf(out, "%s    }\n", indent)
		fmt.Fprintf(out, "%s}\n", indent)
	case *ir.ForRangeStmt:
		iterVal, err := emitKernelExpr(stmt.Iterable)
		if err != nil {
			return err
		}
		id := loops.next
		loops.next++
		limitName := fmt.Sprintf("trux_range_limit_%d", id)
		idxName := fmt.Sprintf("trux_range_idx_%d", id)
		fmt.Fprintf(out, "%s{\n", indent)
		fmt.Fprintf(out, "%s    int64_t %s = %s;\n", indent, limitName, iterVal)
		fmt.Fprintf(out, "%s    for (int64_t %s = 0; %s < %s; %s++) {\n", indent, idxName, idxName, limitName, idxName)
		if len(stmt.Bindings) == 1 && stmt.Bindings[0].Name != "_" {
			fmt.Fprintf(out, "%s        int64_t %s = %s;\n", indent, mangleIdent(stmt.Bindings[0].Name), idxName)
		}
		label := loops.push()
		fmt.Fprintf(out, "%s        {\n", indent)
		if err := emitKernelStmts(out, stmt.Body, level+3, opts, loops); err != nil {
			return err
		}
		fmt.Fprintf(out, "%s        }\n", indent)
		if loopHasContinue(stmt.Body) {
			fmt.Fprintf(out, "%s%s:\n", indent+"        ", label)
			fmt.Fprintf(out, "%s(void)0;\n", indent+"        ")
		}
		loops.pop()
		fmt.Fprintf(out, "%s    }\n", indent)
		fmt.Fprintf(out, "%s}\n", indent)
	case *ir.BreakStmt:
		fmt.Fprintf(out, "%sbreak;\n", indent)
	case *ir.ContinueStmt:
		fmt.Fprintf(out, "%sgoto %s;\n", indent, loops.labels[len(loops.labels)-1])
	default:
		return fmt.Errorf("unsupported kernel statement %T", stmt)
	}
	return nil
}

func emitKernelExpr(expr ir.Expr) (string, error) {
	switch expr := expr.(type) {
	case *ir.CallExpr:
		args := make([]string, len(expr.Args))
		for i, arg := range expr.Args {
			value, err := emitKernelExpr(arg)
			if err != nil {
				return "", err
			}
			args[i] = value
		}
		return mangleFunc(expr.Callee) + "(" + strings.Join(args, ", ") + ")", nil
	case *ir.IdentExpr:
		return mangleIdent(expr.Name), nil
	case *ir.IntLiteral:
		return emitTypedIntLiteral(expr.Type(), expr.Value), nil
	case *ir.FloatLiteral:
		if ast.TypeEqual(expr.Type(), ast.Float32Type) {
			return float32Literal(expr.Value), nil
		}
		return expr.Value, nil
	case *ir.BoolLiteral:
		if expr.Value {
			return "true", nil
		}
		return "false", nil
	case *ir.EnumLiteral:
		return fmt.Sprintf("((int64_t)%d)", expr.Ordinal), nil
	case *ir.ConvertExpr:
		val, err := emitKernelExpr(expr.Value)
		if err != nil {
			return "", err
		}
		return emitConvertValue(expr.TargetType, expr.Value.Type(), val)
	case *ir.UnaryExpr:
		operand, err := emitKernelExpr(expr.Operand)
		if err != nil {
			return "", err
		}
		return emitUnaryValue(expr.Operator, expr.Type(), operand), nil
	case *ir.BinaryExpr:
		left, err := emitKernelExpr(expr.Left)
		if err != nil {
			return "", err
		}
		right, err := emitKernelExpr(expr.Right)
		if err != nil {
			return "", err
		}
		if emitted, ok := emitIntegerBinaryValue(expr.Type(), expr.Operator, left, right); ok {
			return emitted, nil
		}
		return fmt.Sprintf("(%s %s %s)", left, expr.Operator, right), nil
	case *ir.IndexExpr:
		return emitKernelIndex(expr, false)
	case *ir.GPUCoordExpr:
		return emitGPUCoord(expr.Kind)
	case *ir.GPUExpExpr:
		arg, err := emitKernelExpr(expr.Arg)
		if err != nil {
			return "", err
		}
		if ast.TypeEqual(expr.Type(), ast.Float32Type) {
			return fmt.Sprintf("expf(%s)", arg), nil
		}
		return fmt.Sprintf("exp(%s)", arg), nil
	case *ir.GPUSqrtExpr:
		arg, err := emitKernelExpr(expr.Arg)
		if err != nil {
			return "", err
		}
		if ast.TypeEqual(expr.Type(), ast.Float32Type) {
			return fmt.Sprintf("sqrtf(%s)", arg), nil
		}
		return fmt.Sprintf("sqrt(%s)", arg), nil
	default:
		return "", fmt.Errorf("unsupported kernel expression %T", expr)
	}
}

func emitKernelIndex(expr *ir.IndexExpr, write bool) (string, error) {
	collection, err := emitKernelExpr(expr.Collection)
	if err != nil {
		return "", err
	}
	index, err := emitKernelExpr(expr.Index)
	if err != nil {
		return "", err
	}
	return kernelAccess(expr, collection, index, write), nil
}

// Compound stores use the same proof for both accesses and evaluate the
// index just once, before either access.
func kernelAccess(expr *ir.IndexExpr, collection, index string, write bool) string {
	if _, shared := expr.Collection.Type().(*ast.ArrayType); shared {
		return fmt.Sprintf("rt_gpu_shared_at(%s, %s)", collection, index)
	}
	access := "rt_gpu_at"
	if expr.RowCovered {
		access = "rt_gpu_row_at"
	}
	return fmt.Sprintf("%s<trux_track>(%s, %s, __FILE__, %d, %t)", access, collection, index, expr.Pos.Line, write)
}

func gpuNameCall(kind semtypes.GPUCallKind, name string, axis string) (string, error) {
	switch kind {
	case semtypes.GPUCallFloats:
		return fmt.Sprintf("rt_gpu_floats(%s)", name), nil
	case semtypes.GPUCallInts:
		return fmt.Sprintf("rt_gpu_ints(%s)", name), nil
	case semtypes.GPUCallBorrowFloat:
		return fmt.Sprintf("rt_gpu_borrow_float(%s)", name), nil
	case semtypes.GPUCallBorrowInt:
		return fmt.Sprintf("rt_gpu_borrow_int(%s)", name), nil
	case semtypes.GPUCallHostFloats:
		return fmt.Sprintf("rt_gpu_host_floats(%s)", name), nil
	case semtypes.GPUCallHostInts:
		return fmt.Sprintf("rt_gpu_host_ints(%s)", name), nil
	case semtypes.GPUCallScalar:
		return fmt.Sprintf("rt_gpu_scalar(%s)", name), nil
	case semtypes.GPUCallReady:
		return fmt.Sprintf("rt_gpu_ready(%s)", name), nil
	case semtypes.GPUCallDim:
		return fmt.Sprintf("rt_gpu_dim(%s, %s)", name, axis), nil
	default:
		return "", fmt.Errorf("unsupported GPU name expression %s", kind)
	}
}

func (e *funcEmitter) emitGPUName(expr *ir.GPUNameExpr) (emittedExpr, error) {
	name, err := e.emitOrderedOperand(expr.Name, e.scratch)
	if err != nil {
		return emittedExpr{}, err
	}
	axis := emittedExpr{}
	if expr.Axis != nil {
		axis, err = e.emitOrderedOperand(expr.Axis, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
	}
	if expr.Kind == semtypes.GPUCallTryMount {
		return emittedExpr{prelude: name.prelude, value: mountCheck(name.value, expr.Layouts)}, nil
	}
	call, err := gpuNameCall(expr.Kind, name.value, axis.value)
	if err != nil {
		return emittedExpr{}, err
	}
	return emittedExpr{prelude: joinPreludes(name, axis), value: call}, nil
}

func emitGPUCoord(kind semtypes.GPUCallKind) (string, error) {
	switch kind {
	case semtypes.GPUCallGlobalX:
		return gpuGlobalX, nil
	case semtypes.GPUCallGlobalY:
		return gpuGlobalY, nil
	case semtypes.GPUCallGlobalZ:
		return gpuGlobalZ, nil
	case semtypes.GPUCallThreadX:
		return "((int64_t)threadIdx.x)", nil
	case semtypes.GPUCallThreadY:
		return "((int64_t)threadIdx.y)", nil
	case semtypes.GPUCallThreadZ:
		return "((int64_t)threadIdx.z)", nil
	case semtypes.GPUCallBlockX:
		return "((int64_t)blockIdx.x)", nil
	case semtypes.GPUCallBlockY:
		return "((int64_t)blockIdx.y)", nil
	case semtypes.GPUCallBlockZ:
		return "((int64_t)blockIdx.z)", nil
	case semtypes.GPUCallBlockDimX:
		return "((int64_t)blockDim.x)", nil
	case semtypes.GPUCallBlockDimY:
		return "((int64_t)blockDim.y)", nil
	case semtypes.GPUCallBlockDimZ:
		return "((int64_t)blockDim.z)", nil
	default:
		return "", fmt.Errorf("unsupported GPU coordinate %s", kind)
	}
}

func gpuElemName(typ ast.Type) (string, error) {
	switch {
	case ast.TypeEqual(typ, ast.IntType):
		return "int", nil
	case ast.TypeEqual(typ, ast.Int32Type):
		return "int32", nil
	case ast.TypeEqual(typ, ast.Uint8Type):
		return "uint8", nil
	case ast.TypeEqual(typ, ast.Uint32Type):
		return "uint32", nil
	case ast.TypeEqual(typ, ast.FloatType):
		return "float", nil
	case ast.TypeEqual(typ, ast.Float32Type):
		return "float32", nil
	default:
		return "", fmt.Errorf("unsupported gpu buffer element type %s", typ)
	}
}

func (e *funcEmitter) emitUniformGuardExpr(out *bytes.Buffer, indent string, expr ir.UniformExpr, paramArgs map[string]string) (string, string) {
	if c, isConst := expr.ConstValue(); isConst {
		return intLiteral(fmt.Sprintf("%d", c)), ""
	}
	if name, isParam := expr.SingleParam(); isParam {
		return paramArgs[name], ""
	}
	valName := fmt.Sprintf("trux_guard_val_%d", e.temp)
	okName := fmt.Sprintf("trux_guard_ok_%d", e.temp)
	e.temp++
	fmt.Fprintf(out, "%sint64_t %s = 0;\n", indent, valName)
	fmt.Fprintf(out, "%sbool %s = true;\n", indent, okName)
	for _, term := range expr.Terms {
		termName := fmt.Sprintf("trux_guard_term_%d", e.temp)
		e.temp++
		fmt.Fprintf(out, "%sint64_t %s = %s;\n", indent, termName, intLiteral(fmt.Sprintf("%d", term.Coeff)))
		for _, v := range term.Vars {
			fmt.Fprintf(out, "%s%s = %s && rt_gpu_i64_try_mul(%s, %s, &%s);\n", indent, okName, okName, termName, paramArgs[v], termName)
		}
		fmt.Fprintf(out, "%s%s = %s && rt_gpu_i64_try_add(%s, %s, &%s);\n", indent, okName, okName, valName, termName, valName)
	}
	return valName, okName
}

// Layout names use a restricted identifier grammar in ir.parseModel.
func mountCheck(path string, layouts [][]ir.TensorSpec) string {
	var cases []string
	for _, specs := range layouts {
		cases = append(cases, "("+layoutCheck(specs)+")")
	}
	return fmt.Sprintf("(rt_gpu_stage_model(%s) && rt_gpu_publish_model(%s))", path, strings.Join(cases, " || "))
}
func layoutCheck(specs []ir.TensorSpec) string {
	var checks []string
	for _, spec := range specs {
		dtype := "RT_TXM_DTYPE_FLOAT"
		if spec.Kind == "int" || spec.Kind == "counts" {
			dtype = "RT_TXM_DTYPE_INT"
		}
		var d [4]int64
		copy(d[:], spec.Dims)
		lo, hi := spec.FloatBounds()
		checks = append(checks, fmt.Sprintf("rt_txm_matches(%q, %s, %.17g, %.17g, %d, %d, %d, %d, %d)", spec.Name, dtype, lo, hi, len(spec.Dims), d[0], d[1], d[2], d[3]))
		for i, n := range spec.Values {
			checks = append(checks, fmt.Sprintf("rt_txm_count_at(%q, %d, %d)", spec.Name, i, n))
		}
	}
	return strings.Join(checks, " && ")
}
