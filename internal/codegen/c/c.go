package c

import (
	"bytes"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
	runtimec "github.com/claudioscheer/trux/internal/runtime/c"
	"github.com/claudioscheer/trux/internal/token"
	semtypes "github.com/claudioscheer/trux/internal/types"
)

const (
	durableArena = "trux_ctx->arena"
	frameArena   = "&trux_frame"
	resultArena  = "trux_result_arena"
)

var runtimeTuples = map[string]bool{
	"trux_tuple_int_error":         true,
	"trux_tuple_int32_error":       true,
	"trux_tuple_uint32_error":      true,
	"trux_tuple_float_error":       true,
	"trux_tuple_float32_error":     true,
	"trux_tuple_bool_error":        true,
	"trux_tuple_string_bool":       true,
	"trux_tuple_int_bool":          true,
	"trux_tuple_string_error":      true,
	"trux_tuple_list_string_error": true,
	"trux_tuple_list_uint8_error":  true,
	"trux_tuple_slice_int_error":   true,
}

// C parses the magnitude before applying unary minus. The magnitude of
// INT64_MIN does not fit a signed 64-bit decimal literal.
func intLiteral(value string) string {
	if value == "-9223372036854775808" {
		return "INT64_MIN"
	}
	return value
}

func int32Literal(value string) string {
	if value == "-2147483648" {
		return "INT32_MIN"
	}
	return fmt.Sprintf("((int32_t)%s)", value)
}

func uint8Literal(value string) string {
	return fmt.Sprintf("((uint8_t)%su)", value)
}

func uint32Literal(value string) string {
	return fmt.Sprintf("((uint32_t)%su)", value)
}

func float32Literal(value string) string {
	if strings.HasPrefix(value, "(") {
		return value
	}
	return value + "f"
}

type funcEmitter struct {
	gpuAllocation bool
	program       *ir.Program
	opts          Options
	fn            *ir.Func
	temp          int
	loops         []string
	loopID        int
	marks         int
	scratch       string
	memory        *ir.FuncMemoryPlan
	deferIDs      map[*ir.DeferStmt]int
}

func (e *funcEmitter) pushLoop() string {
	label := fmt.Sprintf("trux_continue_%d", e.loopID)
	e.loopID++
	e.loops = append(e.loops, label)
	return label
}

func (e *funcEmitter) popLoop() {
	e.loops = e.loops[:len(e.loops)-1]
}

func loopHasContinue(stmts []ir.Stmt) bool {
	for _, stmt := range stmts {
		switch stmt := stmt.(type) {
		case *ir.ContinueStmt:
			return true
		case *ir.IfStmt:
			if loopHasContinue(stmt.Then) || loopHasContinue(stmt.Else) {
				return true
			}
		case *ir.SwitchStmt:
			for _, sc := range stmt.Cases {
				if loopHasContinue(sc.Body) {
					return true
				}
			}
		}
	}
	return false
}

type emittedExpr struct {
	prelude []string
	value   string
}

type collectionFamily struct {
	name    string
	cType   string
	cloneFn string
}

// Partitions collects the same emitted functions as the standalone source,
// grouped by source package. The first unit owns main and process state.
type Partitions struct {
	PackageIDs map[string]int
	Header     string
	Sources    []string
}

type Options struct {
	Partitions     *Partitions
	SourceRoot     string
	BenchTarget    string
	BenchMinMillis int64
	BenchIters     int64
}

func Generate(program *ir.Program) (string, error) {
	return GenerateWithOptions(program, Options{})
}

func GenerateWithOptions(program *ir.Program, opts Options) (string, error) {
	for _, fn := range program.Functions {
		if fn.Memory == nil {
			ir.AnalyzeMemory(program)
			break
		}
	}
	var out bytes.Buffer

	if program.UsesHTTP {
		out.WriteString("#ifndef _GNU_SOURCE\n#define _GNU_SOURCE\n#endif\n")
	}
	if program.UsesCUDA() {
		out.WriteString("#define TRUX_RUNTIME_CUDA 1\n")
	}
	fmt.Fprintf(&out, "#include %s\n", cStringLiteral(runtimec.HeaderName))
	if program.UsesHTTP {
		fmt.Fprintf(&out, "#include %s\n", cStringLiteral(runtimec.HTTPHeaderName))
	}
	if program.UsesSQLite {
		fmt.Fprintf(&out, "#include %s\n", cStringLiteral(runtimec.SQLiteHeaderName))
	}
	if program.UsesJSON {
		fmt.Fprintf(&out, "#include %s\n", cStringLiteral(runtimec.JSONHeaderName))
	}
	if program.UsesJWT {
		fmt.Fprintf(&out, "#include %s\n", cStringLiteral(runtimec.JWTHeaderName))
	}
	if program.UsesNet {
		fmt.Fprintf(&out, "#include %s\n", cStringLiteral(runtimec.NetHeaderName))
	}
	fmt.Fprintln(&out)

	for i := range program.NativeHeaders {
		fmt.Fprintf(&out, "#include \"trux_native_%d.h\"\n", i)
	}
	if err := emitProgramTypes(&out, program); err != nil {
		return "", err
	}

	envMap := ""
	if program.UsesEnv {
		name, err := mapRuntimeName(&ast.MapType{Key: ast.StringType, Value: ast.StringType})
		if err != nil {
			return "", err
		}
		envMap = name
		fmt.Fprintln(&out, "#ifdef TRUX_PACKAGE_IMPORT")
		fmt.Fprintf(&out, "extern rt_map_%s* trux_env_snapshot;\n", envMap)
		fmt.Fprintln(&out, "#elif defined(TRUX_PACKAGE_ROOT)")
		fmt.Fprintf(&out, "rt_map_%s* trux_env_snapshot;\n", envMap)
		fmt.Fprintln(&out, "#else")
		fmt.Fprintf(&out, "static rt_map_%s* trux_env_snapshot;\n", envMap)
		fmt.Fprintln(&out, "#endif")
	}

	tuples, err := collectTupleTypes(program)
	if err != nil {
		return "", err
	}
	if len(tuples) > 0 {
		for _, tuple := range tuples {
			tName, err := tupleTypeName(tuple)
			if err != nil {
				return "", err
			}
			if runtimeTuples[tName] {
				continue
			}
			fmt.Fprintf(&out, "typedef struct {\n")
			for i, elem := range tuple.Types {
				cTyp, err := emitType(elem)
				if err != nil {
					return "", err
				}
				fmt.Fprintf(&out, "    %s f%d;\n", cTyp, i)
			}
			fmt.Fprintf(&out, "} %s;\n\n", tName)
		}
	}

	if program.UsesSQLite {
		fmt.Fprintf(&out, "\n%s\n", runtimec.SQLiteImplSource)
	}
	if program.UsesJSON {
		fmt.Fprintf(&out, "\n%s\n", runtimec.JSONImplSource)
	}
	if program.UsesJWT {
		fmt.Fprintf(&out, "\n%s\n", runtimec.JWTImplSource)
	}
	if program.UsesNet {
		fmt.Fprintf(&out, "\n%s\n", runtimec.NetImplSource)
	}

	for _, fn := range program.Functions {
		if err := emitPrototype(&out, fn); err != nil {
			return "", err
		}
	}
	if program.UsesCUDA() {
		for _, fn := range program.Devices {
			if err := emitDeviceSignature(&out, fn); err != nil {
				return "", err
			}
			fmt.Fprintln(&out, ";")
		}
		for _, fn := range program.Devices {
			if err := emitDeviceSignature(&out, fn); err != nil {
				return "", err
			}
			fmt.Fprintln(&out, " {")
			if err := emitKernelStmts(&out, fn.Body, 1, opts, &loopStack{}); err != nil {
				return "", err
			}
			fmt.Fprintln(&out, "}")
		}
		for _, kernel := range program.Kernels {
			if err := emitKernelPrototype(&out, kernel); err != nil {
				return "", err
			}
		}
	}
	fmt.Fprintln(&out)

	for _, kernel := range program.Kernels {
		if err := emitKernelFunc(&out, kernel, opts); err != nil {
			return "", err
		}
		fmt.Fprintln(&out)
	}

	parts := opts.Partitions
	var units []bytes.Buffer
	if parts != nil {
		count := 1
		for _, id := range parts.PackageIDs {
			count = max(count, id+1)
		}
		units = make([]bytes.Buffer, count)
		parts.Header = out.String()
	}
	for _, fn := range program.Functions {
		start := out.Len()
		if err := emitFunc(&out, program, fn, opts); err != nil {
			return "", err
		}
		fmt.Fprintln(&out)
		if parts != nil {
			units[parts.PackageIDs[fn.Pos.File]].Write(out.Bytes()[start:])
		}
	}

	mainStart := out.Len()
	if program.UsesArgs {
		fmt.Fprintln(&out, "int main(int argc, char** argv) {")
		fmt.Fprintln(&out, "    rt_os_set_args(argc, argv);")
	} else {
		fmt.Fprintln(&out, "int main(void) {")
	}
	fmt.Fprintln(&out, "    rt_stdio_binary();")
	fmt.Fprintln(&out, "    rt_arena trux_arena;")
	fmt.Fprintln(&out, "    rt_arena_init(&trux_arena);")
	fmt.Fprintln(&out, "    rt_context trux_ctx = {&trux_arena, NULL, 0, 0};")
	if program.UsesEnv {
		fmt.Fprintln(&out, "    rt_env_load(&trux_arena);")
		fmt.Fprintf(&out, "    trux_env_snapshot = rt_map_%s_new(&trux_arena, rt_env_len());\n", envMap)
		fmt.Fprintln(&out, "    for (int64_t trux_env_i = 0; trux_env_i < rt_env_len(); trux_env_i++) {")
		fmt.Fprintf(&out, "        rt_map_%s_set(trux_env_snapshot, rt_env_key(trux_env_i), rt_env_value(trux_env_i));\n", envMap)
		fmt.Fprintln(&out, "    }")
	}
	if opts.BenchTarget != "" {
		minMillis := opts.BenchMinMillis
		if minMillis <= 0 {
			minMillis = 100
		}
		benchFn := mangleFunc(opts.BenchTarget)
		fmt.Fprintln(&out, "    int64_t trux_exit_code = 0;")
		fmt.Fprintln(&out, "    {")
		fmt.Fprintln(&out, "        rt_arena trux_bench_frame;")
		fmt.Fprintln(&out, "        rt_arena_init_frame(&trux_bench_frame, &trux_ctx);")
		fmt.Fprintln(&out, "        rt_arena_mark trux_bench_mark = rt_arena_mark_current(&trux_bench_frame);")
		fmt.Fprintf(&out, "        (void)%s(&trux_ctx, &trux_bench_frame);\n", benchFn)
		fmt.Fprintln(&out, "        rt_arena_rewind(&trux_bench_frame, trux_bench_mark);")
		fmt.Fprintf(&out, "        int64_t trux_bench_iters = %d;\n", opts.BenchIters)
		fmt.Fprintf(&out, "        int64_t trux_bench_min_ns = %dLL * 1000000LL;\n", minMillis)
		fmt.Fprintln(&out, "        int64_t trux_bench_elapsed = 0;")
		fmt.Fprintln(&out, "        if (trux_bench_iters > 0) {")
		fmt.Fprintln(&out, "            int64_t trux_bench_start = rt_time_monotonic_nanos();")
		fmt.Fprintln(&out, "            for (int64_t trux_bi = 0; trux_bi < trux_bench_iters; trux_bi++) {")
		fmt.Fprintf(&out, "                (void)%s(&trux_ctx, &trux_bench_frame);\n", benchFn)
		fmt.Fprintln(&out, "                rt_arena_rewind(&trux_bench_frame, trux_bench_mark);")
		fmt.Fprintln(&out, "            }")
		fmt.Fprintln(&out, "            trux_bench_elapsed = rt_time_monotonic_nanos() - trux_bench_start;")
		fmt.Fprintln(&out, "        } else {")
		fmt.Fprintln(&out, "            trux_bench_iters = 1;")
		fmt.Fprintln(&out, "            for (;;) {")
		fmt.Fprintln(&out, "                int64_t trux_bench_start = rt_time_monotonic_nanos();")
		fmt.Fprintln(&out, "                for (int64_t trux_bi = 0; trux_bi < trux_bench_iters; trux_bi++) {")
		fmt.Fprintf(&out, "                    (void)%s(&trux_ctx, &trux_bench_frame);\n", benchFn)
		fmt.Fprintln(&out, "                    rt_arena_rewind(&trux_bench_frame, trux_bench_mark);")
		fmt.Fprintln(&out, "                }")
		fmt.Fprintln(&out, "                trux_bench_elapsed = rt_time_monotonic_nanos() - trux_bench_start;")
		fmt.Fprintln(&out, "                if (trux_bench_elapsed >= trux_bench_min_ns || trux_bench_iters >= 100000000LL) {")
		fmt.Fprintln(&out, "                    break;")
		fmt.Fprintln(&out, "                }")
		fmt.Fprintln(&out, "                if (trux_bench_elapsed > 0) {")
		fmt.Fprintln(&out, "                    int64_t trux_next = trux_bench_iters * 2;")
		fmt.Fprintln(&out, "                    int64_t trux_est = (trux_bench_iters * trux_bench_min_ns) / trux_bench_elapsed;")
		fmt.Fprintln(&out, "                    if (trux_est > trux_next) {")
		fmt.Fprintln(&out, "                        trux_next = trux_est;")
		fmt.Fprintln(&out, "                    }")
		fmt.Fprintln(&out, "                    if (trux_next > trux_bench_iters * 10) {")
		fmt.Fprintln(&out, "                        trux_next = trux_bench_iters * 10;")
		fmt.Fprintln(&out, "                    }")
		fmt.Fprintln(&out, "                    if (trux_next > 100000000LL) {")
		fmt.Fprintln(&out, "                        trux_next = 100000000LL;")
		fmt.Fprintln(&out, "                    }")
		fmt.Fprintln(&out, "                    trux_bench_iters = trux_next;")
		fmt.Fprintln(&out, "                } else {")
		fmt.Fprintln(&out, "                    trux_bench_iters *= 10;")
		fmt.Fprintln(&out, "                }")
		fmt.Fprintln(&out, "            }")
		fmt.Fprintln(&out, "        }")
		fmt.Fprintln(&out, "        rt_arena_deinit(&trux_bench_frame);")
		fmt.Fprintln(&out, `        fprintf(stdout, "TRUX_BENCH %lld %lld\n", (long long)trux_bench_iters, (long long)trux_bench_elapsed);`)
		fmt.Fprintln(&out, "    }")
	} else {
		fmt.Fprintf(&out, "    int64_t trux_exit_code = %s(&trux_ctx, &trux_arena);\n", mangleFunc("main"))
	}
	if program.UsesSQLite {
		fmt.Fprintln(&out, "    rt_sqlite_cleanup_all();")
	}
	fmt.Fprintln(&out, "    rt_context_free_chunks(&trux_ctx);")
	fmt.Fprintln(&out, "    rt_arena_deinit(&trux_arena);")
	fmt.Fprintln(&out, "    return (int)trux_exit_code;")
	fmt.Fprintln(&out, "}")

	if parts != nil {
		units[0].Write(out.Bytes()[mainStart:])
		parts.Sources = nil
		for i := range units {
			if units[i].Len() == 0 {
				continue
			}
			role := "IMPORT"
			if i == 0 {
				role = "ROOT"
			}
			source := "#define TRUX_PACKAGE_" + role + " 1\n#include \"trux_packages.h\"\n" + units[i].String()
			parts.Sources = append(parts.Sources, source)
		}
	}
	return out.String(), nil
}

// cxxInitializedDecl matches one emitted local: `T name = expr;` or `T* name = expr;`.
var cxxInitializedDecl = regexp.MustCompile(`^(\s*)([A-Za-z_][A-Za-z0-9_]*)(\s*\*\s*|\s+)(trux_[A-Za-z0-9_]+)\s*=\s*(.*);\s*$`)

func splitCXXInitializedDecls(src string) string {
	var b strings.Builder
	for _, line := range strings.SplitAfter(src, "\n") {
		m := cxxInitializedDecl.FindStringSubmatch(strings.TrimRight(line, "\n"))
		if m == nil {
			b.WriteString(line)
			continue
		}
		indent, typ, gap, name, expr := m[1], m[2], m[3], m[4], m[5]
		fmt.Fprintf(&b, "%s%s%s%s;\n", indent, typ, gap, name)
		fmt.Fprintf(&b, "%s%s = %s;\n", indent, name, expr)
	}
	return b.String()
}

func emitPrototype(out *bytes.Buffer, fn *ir.Func) error {
	return emitSignature(out, fn, true)
}

func emitFunc(out *bytes.Buffer, program *ir.Program, fn *ir.Func, opts Options) error {
	emitLine(out, "", fn.Pos, opts.SourceRoot)
	if err := emitSignature(out, fn, false); err != nil {
		return err
	}
	returnType, err := emitType(fn.ReturnType)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, " {")
	fmt.Fprintln(out, "    (void)trux_ctx;")
	fmt.Fprintln(out, "    (void)trux_result_arena;")

	if program.UsesCUDA() {
		fmt.Fprintf(out, "    rt_gpu_scope trux_gpu_function(%t);\n", isolatesGPUStorage(program, fn))
	}
	plan := fn.Memory
	needsFrame := plan.NeedsFrame
	scratch := resultArena
	if needsFrame {
		fmt.Fprintln(out, "    rt_arena trux_frame;")
		fmt.Fprintln(out, "    rt_arena_init_frame(&trux_frame, trux_ctx);")
		scratch = frameArena
	}
	fmt.Fprintf(out, "    %s trux_return_value;\n", returnType)
	var defers []*ir.DeferStmt
	deferIDs := map[*ir.DeferStmt]int{}
	collectDefers(fn.Body, &defers, deferIDs)
	if err := emitDeferPrologue(out, defers); err != nil {
		return err
	}
	emitter := &funcEmitter{
		program:  program,
		opts:     opts,
		fn:       fn,
		scratch:  scratch,
		memory:   plan,
		deferIDs: deferIDs,
	}
	var body bytes.Buffer
	for _, stmt := range fn.Body {
		if err := emitter.emitStmt(&body, stmt, 1, opts); err != nil {
			return err
		}
	}
	// nvcc compiles host code as C++. A goto to trux_return cannot jump over
	// an initialized declaration. Split `T name = expr;` into a declaration
	// and an assignment when this program also has kernels.
	emitted := body.String()
	if program.UsesCUDA() {
		emitted = splitCXXInitializedDecls(emitted)
	}
	fmt.Fprint(out, emitted)
	fmt.Fprintln(out, "    rt_runtime_fail(\"missing return\");")
	fmt.Fprintln(out, "trux_return:")
	if err := emitter.emitDeferCleanup(out, defers, opts); err != nil {
		return err
	}
	if needsFrame {
		fmt.Fprintln(out, "    rt_arena_deinit(&trux_frame);")
	}
	fmt.Fprintln(out, "    return trux_return_value;")
	fmt.Fprintln(out, "}")
	return nil
}

func emitSignature(out *bytes.Buffer, fn *ir.Func, prototype bool) error {
	cType, err := emitType(fn.ReturnType)
	if err != nil {
		return err
	}

	fmt.Fprintf(out, "%s %s(", cType, mangleFunc(fn.Name))
	fmt.Fprint(out, "rt_context* trux_ctx, rt_arena* trux_result_arena")
	for _, param := range fn.Params {
		fmt.Fprint(out, ", ")
		paramType, err := emitType(param.Type)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "%s %s", paramType, mangleIdent(param.Name))
	}
	fmt.Fprint(out, ")")
	if prototype {
		fmt.Fprintln(out, ";")
	}

	return nil
}

func localValue(name string, local *ir.BlockLocal) string {
	if local != nil && local.AddressTaken {
		return fmt.Sprintf("(*trux_slot_%d)", local.Offset)
	}
	return mangleIdent(name)
}

func (e *funcEmitter) emitLocal(out *bytes.Buffer, indent, typ, name, value string, local *ir.BlockLocal) {
	if local == nil || !local.AddressTaken {
		fmt.Fprintf(out, "%s%s %s = %s;\n", indent, typ, mangleIdent(name), value)
		return
	}
	// Allocate at the declaration so successive iterations get distinct
	// pointees and every alias, including the local itself, sees writes.
	slot := fmt.Sprintf("trux_slot_%d", local.Offset)
	fmt.Fprintf(out, "%s%s* %s;\n", indent, typ, slot)
	fmt.Fprintf(out, "%s%s = (%s*)rt_arena_alloc(%s, sizeof(%s));\n", indent, slot, typ, e.scratch, typ)
	fmt.Fprintf(out, "%s*%s = %s;\n", indent, slot, value)
}

func (e *funcEmitter) emitStmt(out *bytes.Buffer, stmt ir.Stmt, level int, opts Options) error {
	indent := strings.Repeat("    ", level)
	emitLine(out, indent, stmtPos(stmt), opts.SourceRoot)
	switch stmt := stmt.(type) {
	case *ir.LetStmt:
		if len(stmt.Bindings) > 1 {
			val, err := e.emitOrderedExpr(stmt.Value, e.scratch)
			if err != nil {
				return err
			}
			e.writePrelude(out, indent, val.prelude)
			hasNonBlank := false
			for _, target := range stmt.Bindings {
				if target.Name != "_" {
					hasNonBlank = true
					break
				}
			}
			if !hasNonBlank {
				fmt.Fprintf(out, "%s(void)(%s);\n", indent, val.value)
				return nil
			}
			tupleType, err := emitType(stmt.Value.Type())
			if err != nil {
				return err
			}
			tmpName := fmt.Sprintf("trux_tmp_%d", e.temp)
			e.temp++
			fmt.Fprintf(out, "%s%s %s = %s;\n", indent, tupleType, tmpName, val.value)
			for i, binding := range stmt.Bindings {
				if binding.Name == "_" {
					continue
				}
				typ, err := emitType(binding.Type)
				if err != nil {
					return err
				}
				e.emitLocal(out, indent, typ, binding.Name, fmt.Sprintf("%s.f%d", tmpName, i), binding.Local)
			}
			return nil
		}
		if stmt.Name == "_" {
			val, err := e.emitOrderedExpr(stmt.Value, e.scratch)
			if err != nil {
				return err
			}
			e.writePrelude(out, indent, val.prelude)
			fmt.Fprintf(out, "%s(void)(%s);\n", indent, val.value)
			return nil
		}
		typ, err := emitType(stmt.Type)
		if err != nil {
			return err
		}
		letArena := e.scratch
		if e.memory.DirectResultLocals[stmt.Name] {
			letArena = resultArena
		}
		value, err := e.emitOrderedExpr(stmt.Value, letArena)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, value.prelude)
		e.emitLocal(out, indent, typ, stmt.Name, value.value, stmt.Local)
	case *ir.ReturnStmt:
		// Transfer before goto destroys any nested iteration scopes.
		keep := func() {
			switch typ := e.fn.ReturnType.(type) {
			case *ast.GPUBufferType:
				fmt.Fprintf(out, "%strux_gpu_function.keep(trux_return_value);\n", indent)
			case *ast.TupleType:
				for i, field := range typ.Types {
					if _, ok := field.(*ast.GPUBufferType); ok {
						fmt.Fprintf(out, "%strux_gpu_function.keep(trux_return_value.f%d);\n", indent, i)
					}
				}
			}
		}
		if len(stmt.Values) == 0 {
			fmt.Fprintf(out, "%sgoto trux_return;\n", indent)
			return nil
		}
		retDecs := e.memory.ReturnByStmt[stmt]
		if len(stmt.Values) == 1 {
			targetArena := e.scratch
			var copyOut bool
			if len(retDecs) > 0 {
				if !retDecs[0].Copy && retDecs[0].Arena == ir.ArenaResult {
					targetArena = resultArena
				}
				copyOut = retDecs[0].Copy
			}
			value, err := e.emitOrderedExpr(stmt.Values[0], targetArena)
			if err != nil {
				return err
			}
			e.writePrelude(out, indent, value.prelude)
			result := value.value
			if copyOut {
				result, err = emitClone(stmt.Values[0].Type(), resultArena, result)
				if err != nil {
					return err
				}
			}
			fmt.Fprintf(out, "%strux_return_value = %s;\n", indent, result)
			for i, copyOut := range stmt.TupleCopies {
				if !copyOut {
					continue
				}
				field := fmt.Sprintf("trux_return_value.f%d", i)
				cloned, err := emitClone(stmt.Values[0].Type().(*ast.TupleType).Types[i], resultArena, field)
				if err != nil {
					return err
				}
				fmt.Fprintf(out, "%s%s = %s;\n", indent, field, cloned)
			}
			keep()
			fmt.Fprintf(out, "%sgoto trux_return;\n", indent)
			return nil
		}
		var fieldInits []string
		for idx, valExpr := range stmt.Values {
			targetArena := e.scratch
			var copyOut bool
			if idx < len(retDecs) {
				if !retDecs[idx].Copy && retDecs[idx].Arena == ir.ArenaResult {
					targetArena = resultArena
				}
				copyOut = retDecs[idx].Copy
			}
			val, err := e.emitOrderedExpr(valExpr, targetArena)
			if err != nil {
				return err
			}
			e.writePrelude(out, indent, val.prelude)
			res := val.value
			if copyOut {
				res, err = emitClone(valExpr.Type(), resultArena, res)
				if err != nil {
					return err
				}
			}
			fieldInits = append(fieldInits, res)
		}
		tupleType, err := emitType(e.fn.ReturnType)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "%strux_return_value = RT_LIT(%s, %s);\n", indent, tupleType, strings.Join(fieldInits, ", "))
		keep()
		fmt.Fprintf(out, "%sgoto trux_return;\n", indent)
	case *ir.AssignStmt:
		// A loop can assign to a buffer declared outside the iteration.
		retain := func(value string, typ ast.Type) {
			if _, ok := typ.(*ast.GPUBufferType); ok && len(e.loops) > 0 {
				fmt.Fprintf(out, "%strux_gpu_function.retain(%s);\n", indent, value)
			}
		}
		if len(stmt.Targets) > 1 {
			val, err := e.emitOrderedExpr(stmt.Value, e.scratch)
			if err != nil {
				return err
			}
			e.writePrelude(out, indent, val.prelude)
			hasNonBlank := false
			for _, target := range stmt.Targets {
				if target.Name != "_" {
					hasNonBlank = true
					break
				}
			}
			if !hasNonBlank {
				fmt.Fprintf(out, "%s(void)(%s);\n", indent, val.value)
				return nil
			}
			tupleType, err := emitType(stmt.Value.Type())
			if err != nil {
				return err
			}
			tmpName := fmt.Sprintf("trux_tmp_%d", e.temp)
			e.temp++
			fmt.Fprintf(out, "%s%s %s = %s;\n", indent, tupleType, tmpName, val.value)
			for i, target := range stmt.Targets {
				if target.Name == "_" {
					continue
				}
				dest := localValue(target.Name, target.Local)
				fmt.Fprintf(out, "%s%s = %s.f%d;\n", indent, dest, tmpName, i)
				retain(dest, stmt.Value.Type().(*ast.TupleType).Types[i])
			}
			return nil
		}
		if stmt.Name == "_" {
			val, err := e.emitOrderedExpr(stmt.Value, e.scratch)
			if err != nil {
				return err
			}
			e.writePrelude(out, indent, val.prelude)
			fmt.Fprintf(out, "%s(void)(%s);\n", indent, val.value)
			return nil
		}
		dest := localValue(stmt.Name, stmt.Local)
		if stmt.Operator != "" {
			oldTmp, err := e.newTemp(stmt.Value.Type(), dest)
			if err != nil {
				return err
			}
			value, err := e.emitOrderedExpr(stmt.Value, e.scratch)
			if err != nil {
				return err
			}
			combined, err := emitCompoundBinaryValue(stmt.Value.Type(), stmt.Operator, e.scratch, oldTmp.name, value.value)
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "%s%s\n", indent, oldTmp.decl)
			e.writePrelude(out, indent, value.prelude)
			fmt.Fprintf(out, "%s%s = %s;\n", indent, dest, combined)
			return nil
		}
		value, err := e.emitOrderedExpr(stmt.Value, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, value.prelude)
		fmt.Fprintf(out, "%s%s = %s;\n", indent, dest, value.value)
		retain(dest, stmt.Value.Type())
	case *ir.IndexAssignStmt:
		collection, err := e.emitOrderedOperand(stmt.Target.Collection, e.scratch)
		if err != nil {
			return err
		}
		if stmt.Operator != "" {
			tmp, err := e.newTemp(stmt.Target.Collection.Type(), collection.value)
			if err != nil {
				return err
			}
			collection.prelude = append(collection.prelude, tmp.decl)
			collection.value = tmp.name
		}
		storeDec := e.memory.StoreByStmt[stmt]
		_, isMap := stmt.Target.Collection.Type().(*ast.MapType)
		isStringConcat := stmt.Operator == "+" && ast.TypeEqual(stmt.Value.Type(), ast.StringType)
		valueArena := e.scratch
		var dstArenaPrelude []string
		if storeDec.Arena == ir.ArenaDestination && (ir.NeedsDurableCopy(stmt.Value) || isStringConcat || (isMap && ir.NeedsDurableCopy(stmt.Target.Index))) {
			var arenaFn string
			switch colTyp := stmt.Target.Collection.Type().(type) {
			case *ast.ListType:
				arenaFn, err = listHelper("arena", colTyp)
				if err != nil {
					return err
				}
			case *ast.MapType:
				mapName, err := mapRuntimeName(colTyp)
				if err != nil {
					return err
				}
				arenaFn = "rt_map_" + mapName + "_arena"
			}
			if arenaFn != "" {
				if _, isIdent := stmt.Target.Collection.(*ir.IdentExpr); !isIdent && stmt.Operator == "" {
					tmp, err := e.newTemp(stmt.Target.Collection.Type(), collection.value)
					if err != nil {
						return err
					}
					collection.prelude = append(collection.prelude, tmp.decl)
					collection.value = tmp.name
				}
				arenaTmp := fmt.Sprintf("trux_dst_arena_%d", e.temp)
				e.temp++
				dstArenaPrelude = append(dstArenaPrelude, fmt.Sprintf("rt_arena* %s = %s(%s, %s);", arenaTmp, arenaFn, collection.value, durableArena))
				valueArena = arenaTmp
			}
		} else if storeDec.Arena == ir.ArenaDurable {
			valueArena = durableArena
		}
		if stmt.Operator != "" {
			indexArena := e.scratch
			if isMap {
				indexArena = valueArena
			}
			index, err := e.emitStoredOperand(stmt.Target.Index, indexArena)
			if err != nil {
				return err
			}
			idxTmp, err := e.newTemp(stmt.Target.Index.Type(), index.value)
			if err != nil {
				return err
			}
			getter, err := collectionHelper("get", stmt.Target.Collection.Type())
			if err != nil {
				return err
			}
			oldTmp, err := e.newTemp(stmt.Value.Type(), fmt.Sprintf("%s(%s, %s)", getter, collection.value, idxTmp.name))
			if err != nil {
				return err
			}
			rhsArena := e.scratch
			if !isStringConcat {
				rhsArena = valueArena
			}
			value, err := e.emitOrderedOperand(stmt.Value, rhsArena)
			if err != nil {
				return err
			}
			combined, err := emitCompoundBinaryValue(stmt.Value.Type(), stmt.Operator, valueArena, oldTmp.name, value.value)
			if err != nil {
				return err
			}
			setter, err := collectionHelper("set", stmt.Target.Collection.Type())
			if err != nil {
				return err
			}
			e.writePrelude(out, indent, collection.prelude)
			e.writePrelude(out, indent, dstArenaPrelude)
			e.writePrelude(out, indent, index.prelude)
			fmt.Fprintf(out, "%s%s\n", indent, idxTmp.decl)
			fmt.Fprintf(out, "%s%s\n", indent, oldTmp.decl)
			e.writePrelude(out, indent, value.prelude)
			fmt.Fprintf(out, "%s%s(%s, %s, %s);\n", indent, setter, collection.value, idxTmp.name, combined)
			return nil
		}
		indexArena := e.scratch
		if isMap {
			indexArena = valueArena
		}
		index, err := e.emitStoredOperand(stmt.Target.Index, indexArena)
		if err != nil {
			return err
		}
		value, err := e.emitStoredOperand(stmt.Value, valueArena)
		if err != nil {
			return err
		}
		setter, err := collectionHelper("set", stmt.Target.Collection.Type())
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, collection.prelude)
		e.writePrelude(out, indent, dstArenaPrelude)
		e.writePrelude(out, indent, index.prelude)
		e.writePrelude(out, indent, value.prelude)
		fmt.Fprintf(out, "%s%s(%s, %s, %s);\n", indent, setter, collection.value, index.value, value.value)
	case *ir.FieldAssignStmt:
		valueArena := e.scratch
		if e.memory.StoreByStmt[stmt].Arena == ir.ArenaDurable {
			valueArena = durableArena
		}
		if stmt.Operator != "" {
			// A call on the right can grow the list and move its storage.
			// Save the list and index, then resolve the field again for the store.
			var root ir.Expr = stmt.Target
			path := ""
			for {
				field, ok := root.(*ir.FieldExpr)
				if !ok {
					break
				}
				if _, pointer := field.Object.Type().(*ast.PointerType); pointer {
					break
				}
				path = "." + mangleIdent(field.Field) + path
				root = field.Object
			}
			if idxObj, isIdx := root.(*ir.IndexExpr); isIdx {
				if _, isList := idxObj.Collection.Type().(*ast.ListType); isList {
					col, err := e.emitOrderedOperand(idxObj.Collection, e.scratch)
					if err != nil {
						return err
					}
					colTmp, err := e.newTemp(idxObj.Collection.Type(), col.value)
					if err != nil {
						return err
					}
					idx, err := e.emitOrderedOperand(idxObj.Index, e.scratch)
					if err != nil {
						return err
					}
					idxTmp, err := e.newTemp(idxObj.Index.Type(), idx.value)
					if err != nil {
						return err
					}
					addrFn, err := collectionHelper("addr", idxObj.Collection.Type())
					if err != nil {
						return err
					}
					dest := fmt.Sprintf("((*%s(%s, %s))%s)", addrFn, colTmp.name, idxTmp.name, path)
					oldTmp, err := e.newTemp(stmt.Value.Type(), dest)
					if err != nil {
						return err
					}
					value, err := e.emitOrderedOperand(stmt.Value, e.scratch)
					if err != nil {
						return err
					}
					combined, err := emitCompoundBinaryValue(stmt.Value.Type(), stmt.Operator, valueArena, oldTmp.name, value.value)
					if err != nil {
						return err
					}
					e.writePrelude(out, indent, col.prelude)
					fmt.Fprintf(out, "%s%s\n", indent, colTmp.decl)
					e.writePrelude(out, indent, idx.prelude)
					fmt.Fprintf(out, "%s%s\n", indent, idxTmp.decl)
					fmt.Fprintf(out, "%s%s\n", indent, oldTmp.decl)
					e.writePrelude(out, indent, value.prelude)
					fmt.Fprintf(out, "%s%s = %s;\n", indent, dest, combined)
					return nil
				}
			}
			target, err := e.emitLValue(stmt.Target, e.scratch)
			if err != nil {
				return err
			}
			elemCType, err := emitType(stmt.Value.Type())
			if err != nil {
				return err
			}
			ptrName := fmt.Sprintf("trux_tmp_%d", e.temp)
			e.temp++
			oldTmp, err := e.newTemp(stmt.Value.Type(), "*"+ptrName)
			if err != nil {
				return err
			}
			value, err := e.emitOrderedOperand(stmt.Value, e.scratch)
			if err != nil {
				return err
			}
			combined, err := emitCompoundBinaryValue(stmt.Value.Type(), stmt.Operator, valueArena, oldTmp.name, value.value)
			if err != nil {
				return err
			}
			e.writePrelude(out, indent, target.prelude)
			fmt.Fprintf(out, "%s%s* %s = &(%s);\n", indent, elemCType, ptrName, target.value)
			fmt.Fprintf(out, "%s%s\n", indent, oldTmp.decl)
			e.writePrelude(out, indent, value.prelude)
			fmt.Fprintf(out, "%s*%s = %s;\n", indent, ptrName, combined)
			return nil
		}
		target, err := e.emitLValue(stmt.Target, e.scratch)
		if err != nil {
			return err
		}
		value, err := e.emitStoredOperand(stmt.Value, valueArena)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, target.prelude)
		e.writePrelude(out, indent, value.prelude)
		fmt.Fprintf(out, "%s%s = %s;\n", indent, target.value, value.value)
	case *ir.DerefAssignStmt:
		target, err := e.emitOrderedOperand(stmt.Target, e.scratch)
		if err != nil {
			return err
		}
		valueArena := e.scratch
		if e.memory.StoreByStmt[stmt].Arena == ir.ArenaDurable {
			valueArena = durableArena
		}
		elemCType, err := emitType(stmt.Value.Type())
		if err != nil {
			return err
		}
		if stmt.Operator != "" {
			ptrName := fmt.Sprintf("trux_tmp_%d", e.temp)
			e.temp++
			oldTmp, err := e.newTemp(stmt.Value.Type(), "*"+ptrName)
			if err != nil {
				return err
			}
			value, err := e.emitOrderedOperand(stmt.Value, e.scratch)
			if err != nil {
				return err
			}
			combined, err := emitCompoundBinaryValue(stmt.Value.Type(), stmt.Operator, valueArena, oldTmp.name, value.value)
			if err != nil {
				return err
			}
			e.writePrelude(out, indent, target.prelude)
			fmt.Fprintf(out, "%s%s* %s = (%s*)rt_check_not_null_at(%s, %s, %d, %d);\n",
				indent,
				elemCType,
				ptrName,
				elemCType,
				target.value,
				cStringLiteral(sourcePath(stmt.Pos.File, opts.SourceRoot)),
				stmt.Pos.Line,
				stmt.Pos.Column,
			)
			fmt.Fprintf(out, "%s%s\n", indent, oldTmp.decl)
			e.writePrelude(out, indent, value.prelude)
			fmt.Fprintf(out, "%s*%s = %s;\n", indent, ptrName, combined)
			return nil
		}
		value, err := e.emitStoredOperand(stmt.Value, valueArena)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, target.prelude)
		e.writePrelude(out, indent, value.prelude)
		fmt.Fprintf(out, "%s(*((%s*)rt_check_not_null_at(%s, %s, %d, %d))) = %s;\n",
			indent,
			elemCType,
			target.value,
			cStringLiteral(sourcePath(stmt.Pos.File, opts.SourceRoot)),
			stmt.Pos.Line,
			stmt.Pos.Column,
			value.value,
		)
	case *ir.DeleteStmt:
		mapVal, err := e.emitOrderedOperand(stmt.Map, e.scratch)
		if err != nil {
			return err
		}
		keyVal, err := e.emitOrderedOperand(stmt.Key, e.scratch)
		if err != nil {
			return err
		}
		mapName, err := mapRuntimeName(stmt.MapType.(*ast.MapType))
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, mapVal.prelude)
		e.writePrelude(out, indent, keyVal.prelude)
		fmt.Fprintf(out, "%srt_map_%s_delete(%s, %s);\n", indent, mapName, mapVal.value, keyVal.value)
	case *ir.IfStmt:
		condition, err := e.emitCondition(stmt.Condition)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, condition.prelude)
		fmt.Fprintf(out, "%sif (%s) {\n", indent, condition.value)
		if err := e.emitStmts(out, stmt.Then, level+1, opts); err != nil {
			return err
		}
		if len(stmt.Else) == 0 {
			fmt.Fprintf(out, "%s}\n", indent)
			break
		}
		fmt.Fprintf(out, "%s} else {\n", indent)
		if err := e.emitStmts(out, stmt.Else, level+1, opts); err != nil {
			return err
		}
		fmt.Fprintf(out, "%s}\n", indent)
	case *ir.SwitchStmt:
		valType, err := emitType(stmt.Value.Type())
		if err != nil {
			return err
		}
		scrutinee, err := e.emitOrderedExpr(stmt.Value, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, scrutinee.prelude)
		swID := e.temp
		e.temp++
		swVar := fmt.Sprintf("trux_switch_%d", swID)
		matchedVar := fmt.Sprintf("trux_switch_matched_%d", swID)
		isString := ast.TypeEqual(stmt.Value.Type(), ast.StringType)
		fmt.Fprintf(out, "%s{\n", indent)
		fmt.Fprintf(out, "%s    %s %s = %s;\n", indent, valType, swVar, scrutinee.value)
		fmt.Fprintf(out, "%s    bool %s = false;\n", indent, matchedVar)
		var defaultCase *ir.SwitchCase
		for idx := range stmt.Cases {
			sc := &stmt.Cases[idx]
			if sc.IsDefault {
				defaultCase = sc
				continue
			}
			caseVar := fmt.Sprintf("trux_switch_case_%d_%d", swID, idx)
			fmt.Fprintf(out, "%s    if (!%s) {\n", indent, matchedVar)
			fmt.Fprintf(out, "%s        bool %s = false;\n", indent, caseVar)
			for _, v := range sc.Values {
				emitted, err := e.emitOrderedExpr(v, e.scratch)
				if err != nil {
					return err
				}
				fmt.Fprintf(out, "%s        if (!%s) {\n", indent, caseVar)
				e.writePrelude(out, indent+"            ", emitted.prelude)
				if isString {
					fmt.Fprintf(out, "%s            if (rt_string_equal(%s, %s)) { %s = true; }\n", indent, swVar, emitted.value, caseVar)
				} else {
					fmt.Fprintf(out, "%s            if (%s == %s) { %s = true; }\n", indent, swVar, emitted.value, caseVar)
				}
				fmt.Fprintf(out, "%s        }\n", indent)
			}
			fmt.Fprintf(out, "%s        if (%s) {\n", indent, caseVar)
			fmt.Fprintf(out, "%s            %s = true;\n", indent, matchedVar)
			if err := e.emitStmts(out, sc.Body, level+3, opts); err != nil {
				return err
			}
			fmt.Fprintf(out, "%s        }\n", indent)
			fmt.Fprintf(out, "%s    }\n", indent)
		}
		if defaultCase != nil {
			fmt.Fprintf(out, "%s    if (!%s) {\n", indent, matchedVar)
			if err := e.emitStmts(out, defaultCase.Body, level+2, opts); err != nil {
				return err
			}
			fmt.Fprintf(out, "%s    }\n", indent)
		}
		fmt.Fprintf(out, "%s}\n", indent)
	case *ir.ForStmt:
		fmt.Fprintf(out, "%s{\n", indent)
		if stmt.Init != nil {
			if err := e.emitStmt(out, stmt.Init, level+1, opts); err != nil {
				return err
			}
		}
		// A CUDA program can also have tight CPU loops. Emit an iteration
		// guard only where an allocation or a returned handle needs one.
		var iteration *bytes.Buffer
		if e.program.UsesCUDA() {
			outer := e.gpuAllocation
			e.gpuAllocation = false
			parent := out
			defer func() {
				if iteration != nil {
					if isolatedGPUIteration(e.program, stmt.Body, stmt.Condition, stmt.Post) {
						fmt.Fprintf(parent, "%s        rt_gpu_scope trux_gpu_iteration(true);\n", indent)
					} else if e.gpuAllocation {
						fmt.Fprintf(parent, "%s        rt_gpu_scope trux_gpu_iteration;\n", indent)
					}
					parent.Write(iteration.Bytes())
				}
				e.gpuAllocation = outer
			}()
		}
		beginIteration := func() {
			fmt.Fprintf(out, "%s    for (;;) {\n", indent)
			if e.program.UsesCUDA() {
				iteration = new(bytes.Buffer)
				out = iteration
			}
		}
		// Only the function frame can be rewound. trux_result_arena belongs to the caller.
		loopDec := e.memory.LoopByStmt[stmt]
		if e.scratch == frameArena && loopDec.Allocates && loopDec.Rewinds {
			mark := fmt.Sprintf("trux_loop_mark_%d", e.marks)
			e.marks++
			beginIteration()
			fmt.Fprintf(out, "%s        rt_arena_mark %s = rt_arena_mark_current(%s);\n", indent, mark, e.scratch)
			if stmt.Condition != nil {
				condition, err := e.emitCondition(stmt.Condition)
				if err != nil {
					return err
				}
				e.writePrelude(out, indent+"        ", condition.prelude)
				fmt.Fprintf(out, "%s        if (!(%s)) {\n", indent, condition.value)
				fmt.Fprintf(out, "%s            rt_arena_rewind(%s, %s);\n", indent, e.scratch, mark)
				fmt.Fprintf(out, "%s            break;\n", indent)
				fmt.Fprintf(out, "%s        }\n", indent)
			}
			label := e.pushLoop()
			if err := e.emitStmts(out, stmt.Body, level+2, opts); err != nil {
				return err
			}
			if loopHasContinue(stmt.Body) {
				fmt.Fprintf(out, "%s%s:\n", indent+"        ", label)
				if stmt.Post == nil {
					fmt.Fprintf(out, "%s(void)0;\n", indent+"        ")
				}
			}
			if stmt.Post != nil {
				if err := e.emitStmt(out, stmt.Post, level+2, opts); err != nil {
					return err
				}
			}
			fmt.Fprintf(out, "%s        rt_arena_rewind(%s, %s);\n", indent, e.scratch, mark)
			e.popLoop()
			fmt.Fprintf(out, "%s    }\n", indent)
			fmt.Fprintf(out, "%s}\n", indent)
			break
		}
		if stmt.Condition == nil {
			beginIteration()
		} else {
			condition, err := e.emitCondition(stmt.Condition)
			if err != nil {
				return err
			}
			if len(condition.prelude) == 0 && !e.program.UsesCUDA() {
				fmt.Fprintf(out, "%s    for (; %s;) {\n", indent, condition.value)
			} else {
				beginIteration()
				e.writePrelude(out, indent+"        ", condition.prelude)
				fmt.Fprintf(out, "%s        if (!(%s)) {\n", indent, condition.value)
				fmt.Fprintf(out, "%s            break;\n", indent)
				fmt.Fprintf(out, "%s        }\n", indent)
			}
		}
		label := e.pushLoop()
		if err := e.emitStmts(out, stmt.Body, level+2, opts); err != nil {
			return err
		}
		if loopHasContinue(stmt.Body) {
			fmt.Fprintf(out, "%s%s:\n", indent+"        ", label)
			if stmt.Post == nil {
				fmt.Fprintf(out, "%s(void)0;\n", indent+"        ")
			}
		}
		if stmt.Post != nil {
			if err := e.emitStmt(out, stmt.Post, level+2, opts); err != nil {
				return err
			}
		}
		e.popLoop()
		fmt.Fprintf(out, "%s    }\n", indent)
		fmt.Fprintf(out, "%s}\n", indent)
	case *ir.ForRangeStmt:
		if err := e.emitForRangeStmt(out, stmt, level, opts); err != nil {
			return err
		}
	case *ir.BreakStmt:
		fmt.Fprintf(out, "%sbreak;\n", indent)
	case *ir.ContinueStmt:
		fmt.Fprintf(out, "%sgoto %s;\n", indent, e.loops[len(e.loops)-1])
	case *ir.DeferStmt:
		if err := e.emitDeferPush(out, stmt, indent); err != nil {
			return err
		}
	case *ir.PrintStmt:
		if len(stmt.Args) != len(stmt.Types) {
			return fmt.Errorf("print arg/type count mismatch")
		}
		for i, argExpr := range stmt.Args {
			arg, err := e.emitOrderedExpr(argExpr, e.scratch)
			if err != nil {
				return err
			}
			e.writePrelude(out, indent, arg.prelude)
			switch {
			case ast.TypeEqual(stmt.Types[i], ast.IntType):
				fmt.Fprintf(out, "%srt_print_int(%s);\n", indent, arg.value)
			case ast.TypeEqual(stmt.Types[i], ast.Int32Type):
				fmt.Fprintf(out, "%srt_print_int32(%s);\n", indent, arg.value)
			case ast.TypeEqual(stmt.Types[i], ast.Uint8Type):
				fmt.Fprintf(out, "%srt_print_uint8(%s);\n", indent, arg.value)
			case ast.TypeEqual(stmt.Types[i], ast.Uint32Type):
				fmt.Fprintf(out, "%srt_print_uint32(%s);\n", indent, arg.value)
			case ast.TypeEqual(stmt.Types[i], ast.FloatType):
				fmt.Fprintf(out, "%srt_print_float(%s);\n", indent, arg.value)
			case ast.TypeEqual(stmt.Types[i], ast.Float32Type):
				fmt.Fprintf(out, "%srt_print_float32(%s);\n", indent, arg.value)
			case ast.TypeEqual(stmt.Types[i], ast.StringType):
				fmt.Fprintf(out, "%srt_print_string(%s);\n", indent, arg.value)
			case ast.TypeEqual(stmt.Types[i], ast.BoolType):
				fmt.Fprintf(out, "%srt_print_bool(%s);\n", indent, arg.value)
			case ast.TypeEqual(stmt.Types[i], ast.ErrorType):
				fmt.Fprintf(out, "%srt_print_error(%s);\n", indent, arg.value)
			default:
				if et, isEnum := stmt.Types[i].(*ast.EnumType); isEnum {
					fmt.Fprintf(out, "%srt_print_string(%s(%s));\n", indent, mangleEnumNameHelper(et.TargetName()), arg.value)
				} else {
					return fmt.Errorf("unsupported print type %s", stmt.Types[i])
				}
			}
		}
		fmt.Fprintf(out, "%srt_print_newline();\n", indent)
	case *ir.AssertStmt:
		condition, err := e.emitCondition(stmt.Condition)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, condition.prelude)
		fmt.Fprintf(out, "%sif (!(%s)) {\n", indent, condition.value)
		message, err := e.emitOrderedExpr(stmt.Message, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent+"    ", message.prelude)
		fmt.Fprintf(out, "%s    rt_assert_fail_at(%s, %s, %d, %d);\n",
			indent,
			message.value,
			cStringLiteral(sourcePath(stmt.Pos.File, opts.SourceRoot)),
			stmt.Pos.Line,
			stmt.Pos.Column,
		)
		fmt.Fprintf(out, "%s}\n", indent)
	case *ir.AppendStmt:
		list, err := e.emitOrderedOperand(stmt.List, e.scratch)
		if err != nil {
			return err
		}
		storeDec := e.memory.StoreByStmt[stmt]
		valueArena := e.scratch
		var dstArenaPrelude []string
		if storeDec.Arena == ir.ArenaDestination && ir.NeedsDurableCopy(stmt.Value) {
			arenaFn, err := listHelper("arena", stmt.ListType)
			if err != nil {
				return err
			}
			if _, isIdent := stmt.List.(*ir.IdentExpr); !isIdent {
				tmp, err := e.newTemp(stmt.List.Type(), list.value)
				if err != nil {
					return err
				}
				list.prelude = append(list.prelude, tmp.decl)
				list.value = tmp.name
			}
			arenaTmp := fmt.Sprintf("trux_dst_arena_%d", e.temp)
			e.temp++
			dstArenaPrelude = append(dstArenaPrelude, fmt.Sprintf("rt_arena* %s = %s(%s, %s);", arenaTmp, arenaFn, list.value, durableArena))
			valueArena = arenaTmp
		} else if storeDec.Arena == ir.ArenaDurable {
			valueArena = durableArena
		}
		value, err := e.emitStoredOperand(stmt.Value, valueArena)
		if err != nil {
			return err
		}
		appendFn, err := listHelper("append", stmt.ListType)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, list.prelude)
		e.writePrelude(out, indent, dstArenaPrelude)
		e.writePrelude(out, indent, value.prelude)
		fmt.Fprintf(out, "%s%s(%s, %s);\n", indent, appendFn, list.value, value.value)
	case *ir.ReserveStmt:
		list, err := e.emitOrderedOperand(stmt.List, e.scratch)
		if err != nil {
			return err
		}
		capVal, err := e.emitOrderedOperand(stmt.Capacity, e.scratch)
		if err != nil {
			return err
		}
		reserveFn, err := listHelper("reserve", stmt.ListType)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, list.prelude)
		e.writePrelude(out, indent, capVal.prelude)
		fmt.Fprintf(out, "%s%s(%s, %s);\n", indent, reserveFn, list.value, capVal.value)
	case *ir.WriteFileStmt:
		path, err := e.emitOrderedOperand(stmt.Path, e.scratch)
		if err != nil {
			return err
		}
		contents, err := e.emitOrderedOperand(stmt.Contents, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, path.prelude)
		e.writePrelude(out, indent, contents.prelude)
		fmt.Fprintf(out, "%srt_write_file(%s, %s, %s);\n", indent, e.scratch, path.value, contents.value)
	case *ir.WriteCSVStmt:
		path, err := e.emitOrderedOperand(stmt.Path, e.scratch)
		if err != nil {
			return err
		}
		cells, err := e.emitOrderedOperand(stmt.Cells, e.scratch)
		if err != nil {
			return err
		}
		columns, err := e.emitOrderedOperand(stmt.Columns, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, path.prelude)
		e.writePrelude(out, indent, cells.prelude)
		e.writePrelude(out, indent, columns.prelude)
		fmt.Fprintf(out, "%srt_write_csv(%s, %s, %s, %s);\n", indent, e.scratch, path.value, cells.value, columns.value)
	case *ir.WritePPMStmt:
		path, err := e.emitOrderedOperand(stmt.Path, e.scratch)
		if err != nil {
			return err
		}
		pixels, err := e.emitOrderedOperand(stmt.Pixels, e.scratch)
		if err != nil {
			return err
		}
		width, err := e.emitOrderedOperand(stmt.Width, e.scratch)
		if err != nil {
			return err
		}
		height, err := e.emitOrderedOperand(stmt.Height, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, path.prelude)
		e.writePrelude(out, indent, pixels.prelude)
		e.writePrelude(out, indent, width.prelude)
		e.writePrelude(out, indent, height.prelude)
		fmt.Fprintf(out, "%srt_write_ppm(%s, %s, %s, %s, %s);\n", indent, e.scratch, path.value, pixels.value, width.value, height.value)
	case *ir.GPUCopyStmt:
		first, err := e.emitOrderedOperand(stmt.First, e.scratch)
		if err != nil {
			return err
		}
		second, err := e.emitOrderedOperand(stmt.Second, e.scratch)
		if err != nil {
			return err
		}
		var elem ast.Type
		if stmt.Kind == semtypes.GPUCallCopyToDevice {
			elem = stmt.Second.Type().(*ast.GPUBufferType).Elem
		} else {
			elem = stmt.First.Type().(*ast.GPUBufferType).Elem
		}
		name, err := gpuElemName(elem)
		if err != nil {
			return err
		}
		if stmt.Kind == semtypes.GPUCallCopyToDevice {
			e.writePrelude(out, indent, first.prelude)
			e.writePrelude(out, indent, second.prelude)
			fmt.Fprintf(out, "%srt_gpu_copy_to_device_%s(%s, %s);\n", indent, name, first.value, second.value)
		} else {
			e.writePrelude(out, indent, first.prelude)
			e.writePrelude(out, indent, second.prelude)
			fmt.Fprintf(out, "%srt_gpu_copy_to_host_%s(%s, %s);\n", indent, name, first.value, second.value)
		}
	case *ir.GPUFreeStmt:
		buffer, err := e.emitOrderedOperand(stmt.Buffer, e.scratch)
		if err != nil {
			return err
		}
		name, err := gpuElemName(stmt.Buffer.Type().(*ast.GPUBufferType).Elem)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, buffer.prelude)
		fmt.Fprintf(out, "%srt_gpu_free_%s(%s);\n", indent, name, buffer.value)
	case *ir.GPUStreamStmt:
		fmt.Fprintf(out, "%srt_gpu_%s(%q);\n", indent, stmt.Kind, stmt.Name)
	case *ir.GPUSyncStmt:
		fmt.Fprintf(out, "%srt_gpu_sync();\n", indent)
	case *ir.GPUMountStmt:
		path, err := e.emitOrderedOperand(stmt.Path, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, path.prelude)
		fmt.Fprintf(out, "%srt_gpu_mount(%s);\n", indent, path.value)
	case *ir.GPUWorkspaceStmt:
		name, err := e.emitOrderedOperand(stmt.Name, e.scratch)
		if err != nil {
			return err
		}
		count, err := e.emitOrderedOperand(stmt.Count, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, name.prelude)
		e.writePrelude(out, indent, count.prelude)
		fn := "rt_gpu_workspace_float"
		if stmt.Kind == semtypes.GPUCallWorkspaceInt {
			fn = "rt_gpu_workspace_int"
		}
		fmt.Fprintf(out, "%s%s(%s, %s);\n", indent, fn, name.value, count.value)
	case *ir.GPUFinishStmt:
		request, err := e.emitOrderedOperand(stmt.Request, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, request.prelude)
		fmt.Fprintf(out, "%srt_http_gpu_finish(%s, %s);\n", indent, request.value, mangleFunc(stmt.HandlerName))
	case *ir.GPULaunchStmt:
		if err := e.emitGPULaunchStmt(out, stmt, indent); err != nil {
			return err
		}
	case *ir.TimeSleepStmt:
		millis, err := e.emitOrderedOperand(stmt.Millis, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, millis.prelude)
		fmt.Fprintf(out, "%srt_time_sleep_millis(%s);\n", indent, millis.value)
	case *ir.HTTPListenStmt:
		port, err := e.emitOrderedOperand(stmt.Port, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, port.prelude)
		fmt.Fprintf(out, "%srt_http_listen(%s);\n", indent, port.value)
	case *ir.HTTPServeStmt:
		host, err := e.emitOrderedOperand(stmt.Host, e.scratch)
		if err != nil {
			return err
		}
		port, err := e.emitOrderedOperand(stmt.Port, e.scratch)
		if err != nil {
			return err
		}
		workers, err := e.emitOrderedOperand(stmt.Workers, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, host.prelude)
		e.writePrelude(out, indent, port.prelude)
		e.writePrelude(out, indent, workers.prelude)
		fmt.Fprintf(out, "%srt_http_serve(%s, %s, %s);\n", indent, host.value, port.value, workers.value)
	case *ir.HTTPUseStmt:
		if stmt.Prefix != nil {
			prefix, err := e.emitOrderedOperand(stmt.Prefix, e.scratch)
			if err != nil {
				return err
			}
			e.writePrelude(out, indent, prefix.prelude)
			fmt.Fprintf(out, "%srt_http_register_middleware(%s, %s);\n", indent, prefix.value, mangleFunc(stmt.HandlerName))
		} else {
			fmt.Fprintf(out, "%srt_http_register_middleware(RT_LIT(rt_string, NULL, 0), %s);\n", indent, mangleFunc(stmt.HandlerName))
		}
	case *ir.HTTPRouteStmt:
		method, err := e.emitOrderedOperand(stmt.Method, e.scratch)
		if err != nil {
			return err
		}
		path, err := e.emitOrderedOperand(stmt.Path, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, method.prelude)
		e.writePrelude(out, indent, path.prelude)
		if e.program.GPUFunctions[stmt.HandlerName] {
			fmt.Fprintf(out, "%srt_http_register_route_gpu(%s, %s, %s);\n", indent, method.value, path.value, mangleFunc(stmt.HandlerName))
		} else {
			fmt.Fprintf(out, "%srt_http_register_route(%s, %s, %s);\n", indent, method.value, path.value, mangleFunc(stmt.HandlerName))
		}
	case *ir.HTTPNotFoundStmt:
		fmt.Fprintf(out, "%srt_http_register_not_found(%s);\n", indent, mangleFunc(stmt.HandlerName))
	case *ir.HTTPSetStmt:
		request, err := e.emitOrderedOperand(stmt.Request, e.scratch)
		if err != nil {
			return err
		}
		key, err := e.emitOrderedOperand(stmt.Key, e.scratch)
		if err != nil {
			return err
		}
		val, err := e.emitOrderedOperand(stmt.Val, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, request.prelude)
		e.writePrelude(out, indent, key.prelude)
		e.writePrelude(out, indent, val.prelude)
		fmt.Fprintf(out, "%srt_http_set_context(%s, %s, %s);\n", indent, request.value, key.value, val.value)
	case *ir.HTTPSetHeaderStmt:
		request, err := e.emitOrderedOperand(stmt.Request, e.scratch)
		if err != nil {
			return err
		}
		name, err := e.emitOrderedOperand(stmt.Name, e.scratch)
		if err != nil {
			return err
		}
		val, err := e.emitOrderedOperand(stmt.Val, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, request.prelude)
		e.writePrelude(out, indent, name.prelude)
		e.writePrelude(out, indent, val.prelude)
		fmt.Fprintf(out, "%srt_http_set_header(%s, %s, %s);\n", indent, request.value, name.value, val.value)
	case *ir.HTTPTextStmt:
		request, err := e.emitOrderedOperand(stmt.Request, e.scratch)
		if err != nil {
			return err
		}
		status, err := e.emitOrderedOperand(stmt.Status, e.scratch)
		if err != nil {
			return err
		}
		body, err := e.emitOrderedOperand(stmt.Body, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, request.prelude)
		e.writePrelude(out, indent, status.prelude)
		e.writePrelude(out, indent, body.prelude)
		fmt.Fprintf(out, "%srt_http_text(%s, %s, %s);\n", indent, request.value, status.value, body.value)
	case *ir.HTTPJSONStmt:
		request, err := e.emitOrderedOperand(stmt.Request, e.scratch)
		if err != nil {
			return err
		}
		status, err := e.emitOrderedOperand(stmt.Status, e.scratch)
		if err != nil {
			return err
		}
		body, err := e.emitOrderedOperand(stmt.Body, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, request.prelude)
		e.writePrelude(out, indent, status.prelude)
		e.writePrelude(out, indent, body.prelude)
		fmt.Fprintf(out, "%srt_http_json(%s, %s, %s);\n", indent, request.value, status.value, body.value)
	case *ir.HTTPStatusStmt:
		request, err := e.emitOrderedOperand(stmt.Request, e.scratch)
		if err != nil {
			return err
		}
		status, err := e.emitOrderedOperand(stmt.Status, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, request.prelude)
		e.writePrelude(out, indent, status.prelude)
		fmt.Fprintf(out, "%srt_http_status(%s, %s);\n", indent, request.value, status.value)
	case *ir.HTTPRespondStmt:
		request, err := e.emitOrderedOperand(stmt.Request, e.scratch)
		if err != nil {
			return err
		}
		status, err := e.emitOrderedOperand(stmt.Status, e.scratch)
		if err != nil {
			return err
		}
		contentType, err := e.emitOrderedOperand(stmt.ContentType, e.scratch)
		if err != nil {
			return err
		}
		body, err := e.emitOrderedOperand(stmt.Body, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, request.prelude)
		e.writePrelude(out, indent, status.prelude)
		e.writePrelude(out, indent, contentType.prelude)
		e.writePrelude(out, indent, body.prelude)
		fmt.Fprintf(out, "%srt_http_respond(%s, %s, %s, %s);\n", indent, request.value, status.value, contentType.value, body.value)
	case *ir.ExprStmt:
		expr, err := e.emitOrderedExpr(stmt.Expr, e.scratch)
		if err != nil {
			return err
		}
		e.writePrelude(out, indent, expr.prelude)
		fmt.Fprintf(out, "%s%s;\n", indent, expr.value)
	default:
		return fmt.Errorf("unsupported IR statement %T", stmt)
	}

	return nil
}

func (e *funcEmitter) emitStmts(out *bytes.Buffer, stmts []ir.Stmt, level int, opts Options) error {
	for _, stmt := range stmts {
		if err := e.emitStmt(out, stmt, level, opts); err != nil {
			return err
		}
	}

	return nil
}

func (e *funcEmitter) writePrelude(out *bytes.Buffer, indent string, lines []string) {
	for _, line := range lines {
		fmt.Fprintf(out, "%s%s\n", indent, line)
	}
}

func stmtPos(stmt ir.Stmt) token.Position {
	switch stmt := stmt.(type) {
	case *ir.LetStmt:
		return stmt.Pos
	case *ir.ReturnStmt:
		return stmt.Pos
	case *ir.AssignStmt:
		return stmt.Pos
	case *ir.IndexAssignStmt:
		return stmt.Pos
	case *ir.FieldAssignStmt:
		return stmt.Pos
	case *ir.DerefAssignStmt:
		return stmt.Pos
	case *ir.DeleteStmt:
		return stmt.Pos
	case *ir.IfStmt:
		return stmt.Pos
	case *ir.SwitchStmt:
		return stmt.Pos
	case *ir.ForStmt:
		return stmt.Pos
	case *ir.ForRangeStmt:
		return stmt.Pos
	case *ir.BreakStmt:
		return stmt.Pos
	case *ir.ContinueStmt:
		return stmt.Pos
	case *ir.DeferStmt:
		return stmt.Pos
	case *ir.PrintStmt:
		return stmt.Pos
	case *ir.AssertStmt:
		return stmt.Pos
	case *ir.AppendStmt:
		return stmt.Pos
	case *ir.ReserveStmt:
		return stmt.Pos
	case *ir.WriteFileStmt:
		return stmt.Pos
	case *ir.WriteCSVStmt:
		return stmt.Pos
	case *ir.WritePPMStmt:
		return stmt.Pos
	case *ir.GPUCopyStmt:
		return stmt.Pos
	case *ir.GPUFreeStmt:
		return stmt.Pos
	case *ir.GPUAtomicStmt:
		return stmt.Pos
	case *ir.GPUSharedStmt:
		return stmt.Pos
	case *ir.GPUBarrierStmt:
		return stmt.Pos
	case *ir.GPUSyncStmt:
		return stmt.Pos
	case *ir.GPUStreamStmt:
		return stmt.Pos
	case *ir.GPUMountStmt:
		return stmt.Pos
	case *ir.GPUWorkspaceStmt:
		return stmt.Pos
	case *ir.GPUFinishStmt:
		return stmt.Pos
	case *ir.GPULaunchStmt:
		return stmt.Pos
	case *ir.TimeSleepStmt:
		return stmt.Pos
	case *ir.HTTPServeStmt:
		return stmt.Pos
	case *ir.HTTPListenStmt:
		return stmt.Pos
	case *ir.HTTPUseStmt:
		return stmt.Pos
	case *ir.HTTPRouteStmt:
		return stmt.Pos
	case *ir.HTTPNotFoundStmt:
		return stmt.Pos
	case *ir.HTTPSetStmt:
		return stmt.Pos
	case *ir.HTTPSetHeaderStmt:
		return stmt.Pos
	case *ir.HTTPTextStmt:
		return stmt.Pos
	case *ir.HTTPJSONStmt:
		return stmt.Pos
	case *ir.HTTPStatusStmt:
		return stmt.Pos
	case *ir.HTTPRespondStmt:
		return stmt.Pos
	case *ir.ExprStmt:
		return stmt.Pos
	default:
		return token.Position{}
	}
}

func emitLine(out *bytes.Buffer, indent string, pos token.Position, sourceRoot string) {
	if pos.Line <= 0 || pos.File == "" {
		return
	}
	fmt.Fprintf(out, "%s#line %d %s\n", indent, pos.Line, cStringLiteral(sourcePath(pos.File, sourceRoot)))
}

func sourcePath(path string, sourceRoot string) string {
	if path == "" || sourceRoot == "" {
		return path
	}
	rel, err := filepath.Rel(sourceRoot, path)
	if err != nil || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || rel == ".." {
		return path
	}
	return filepath.ToSlash(rel)
}

func cStringLiteral(value string) string {
	var out strings.Builder
	out.WriteByte('"')
	for i := 0; i < len(value); i++ {
		ch := value[i]
		switch ch {
		case '"':
			out.WriteString("\\\"")
		case '\\':
			out.WriteString("\\\\")
		case '?':
			// C11 expands trigraphs before parsing string literals.
			out.WriteString("\\?")
		case '\n':
			out.WriteString("\\n")
		case '\t':
			out.WriteString("\\t")
		default:
			if ch >= 32 && ch <= 126 {
				out.WriteByte(ch)
			} else {
				fmt.Fprintf(&out, "\\%03o", ch)
			}
		}
	}
	out.WriteByte('"')
	return out.String()
}
