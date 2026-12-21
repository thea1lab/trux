package c

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/claudioscheer/trux/internal/ir"
	"github.com/claudioscheer/trux/internal/modules"
	"github.com/claudioscheer/trux/internal/parser"
	runtimec "github.com/claudioscheer/trux/internal/runtime/c"
	semtypes "github.com/claudioscheer/trux/internal/types"
)

func TestGenerateCreatesCForIntegerProgram(t *testing.T) {
	program, err := parser.Parse(`package main
func add(a int, b int) int {
    return a + b
}

func main() int {
    let x int = add(1, 2)
    print(x)
    return 0
}`)
	if err != nil {
		t.Fatal(err)
	}
	info, err := semtypes.Check(program)
	if err != nil {
		t.Fatal(err)
	}
	typedIR, err := ir.Build(program, info)
	if err != nil {
		t.Fatal(err)
	}

	cSource, err := Generate(typedIR)
	if err != nil {
		t.Fatal(err)
	}

	wantParts := []string{
		"#include \"trux_runtime.h\"",
		"int64_t trux_f_3_add(rt_context* trux_ctx, rt_arena* trux_result_arena, int64_t trux_v_1_a, int64_t trux_v_1_b);",
		"int64_t trux_f_4_main(rt_context* trux_ctx, rt_arena* trux_result_arena);",
		"int64_t trux_f_3_add(rt_context* trux_ctx, rt_arena* trux_result_arena, int64_t trux_v_1_a, int64_t trux_v_1_b) {",
		"int64_t trux_return_value;",
		"trux_return_value = rt_add_i64(trux_v_1_a, trux_v_1_b);",
		"goto trux_return;",
		"trux_return:",
		"return trux_return_value;",
		"int64_t trux_v_1_x = trux_f_3_add(trux_ctx, trux_result_arena, 1, 2);",
		"rt_print_int(trux_v_1_x);",
		"rt_print_newline();",
		"int main(void) {",
		"rt_arena_init(&trux_arena);",
		"rt_context trux_ctx = {&trux_arena, NULL, 0, 0};",
		"int64_t trux_exit_code = trux_f_4_main(&trux_ctx, &trux_arena);",
		"rt_arena_deinit(&trux_arena);",
		"return (int)trux_exit_code;",
	}
	for _, part := range wantParts {
		if !strings.Contains(cSource, part) {
			t.Fatalf("generated C missing %q:\n%s", part, cSource)
		}
	}
}

func TestGenerateUsesCheckedIntegerArithmetic(t *testing.T) {
	cSource := mustGenerateC(t, `package main
func main() int {
    let a int = 7 + 3
    let b int = a - 2
    let c int = b * 4
    let d int = c / 5
    return d
}`)

	wantParts := []string{
		"int64_t trux_v_1_a = rt_add_i64(7, 3);",
		"int64_t trux_v_1_b = rt_sub_i64(trux_v_1_a, 2);",
		"int64_t trux_v_1_c = rt_mul_i64(trux_v_1_b, 4);",
		"int64_t trux_v_1_d = rt_div_i64(trux_v_1_c, 5);",
	}
	for _, part := range wantParts {
		if !strings.Contains(cSource, part) {
			t.Fatalf("generated C missing %q:\n%s", part, cSource)
		}
	}
}

func TestGenerateOrdersSideEffectingCallArguments(t *testing.T) {
	cSource := mustGenerateC(t, `package main
import "io"

func sub(a int, b int) int {
    return a - b
}

func main() int {
    print(sub(io.readInt(), io.readInt()))
    return 0
}`)

	wantParts := []string{
		"int64_t trux_tmp_0 = rt_read_int(&trux_frame);",
		"int64_t trux_tmp_1 = rt_read_int(&trux_frame);",
		"rt_print_int(trux_f_3_sub(trux_ctx, &trux_frame, trux_tmp_0, trux_tmp_1));",
	}
	for _, part := range wantParts {
		if !strings.Contains(cSource, part) {
			t.Fatalf("generated C missing %q:\n%s", part, cSource)
		}
	}
	if strings.Contains(cSource, "trux_f_3_sub(trux_ctx, &trux_frame, rt_read_int(&trux_frame), rt_read_int(&trux_frame))") {
		t.Fatalf("generated C still nests side-effecting call arguments:\n%s", cSource)
	}
}

func TestGenerateOrdersSideEffectingBinaryOperands(t *testing.T) {
	cSource := mustGenerateC(t, `package main
import "io"

func main() int {
    print(io.readInt() - io.readInt())
    return 0
}`)

	wantParts := []string{
		"int64_t trux_tmp_0 = rt_read_int(&trux_frame);",
		"int64_t trux_tmp_1 = rt_read_int(&trux_frame);",
		"rt_print_int(rt_sub_i64(trux_tmp_0, trux_tmp_1));",
	}
	for _, part := range wantParts {
		if !strings.Contains(cSource, part) {
			t.Fatalf("generated C missing %q:\n%s", part, cSource)
		}
	}
}

func TestGenerateOrdersSideEffectingForCondition(t *testing.T) {
	cSource := mustGenerateC(t, `package main
import "io"

func main() int {
    for io.readInt() < io.readInt() {
        print("loop")
    }
    return 0
}`)

	wantParts := []string{
		"for (;;) {",
		"int64_t trux_tmp_0 = rt_read_int(&trux_frame);",
		"int64_t trux_tmp_1 = rt_read_int(&trux_frame);",
		"if (!(trux_tmp_0 < trux_tmp_1)) {",
		"break;",
	}
	for _, part := range wantParts {
		if !strings.Contains(cSource, part) {
			t.Fatalf("generated C missing %q:\n%s", part, cSource)
		}
	}
}

func TestGenerateEmitsMissingReturnBackstop(t *testing.T) {
	cSource := mustGenerateC(t, `package main
func pick(flag bool) int {
    if flag {
        return 42
    } else {
        return 7
    }
}

func main() int {
    return pick(true)
}`)

	if !strings.Contains(cSource, "rt_runtime_fail(\"missing return\");\ntrux_return:") {
		t.Fatalf("generated C missing return backstop before return label:\n%s", cSource)
	}
}

func TestGenerateCreatesCForPrimitiveProgram(t *testing.T) {
	program, err := parser.Parse(`package main
func label() string {
    return "trux"
}

func ready() bool {
    return true
}

func main() int {
    let name string = label()
    let ok bool = false
    print(name, " ", 1)
    print(ok)
    print("quote: \"")
    return 0
}`)
	if err != nil {
		t.Fatal(err)
	}
	info, err := semtypes.Check(program)
	if err != nil {
		t.Fatal(err)
	}
	typedIR, err := ir.Build(program, info)
	if err != nil {
		t.Fatal(err)
	}

	cSource, err := Generate(typedIR)
	if err != nil {
		t.Fatal(err)
	}

	wantParts := []string{
		"#include \"trux_runtime.h\"",
		"rt_string trux_f_5_label(rt_context* trux_ctx, rt_arena* trux_result_arena);",
		"bool trux_f_5_ready(rt_context* trux_ctx, rt_arena* trux_result_arena);",
		"rt_string trux_return_value;",
		"trux_return_value = RT_LIT(rt_string, (const uint8_t*)\"trux\", 4);",
		"bool trux_return_value;",
		"trux_return_value = true;",
		"rt_string trux_v_4_name = trux_f_5_label(trux_ctx, &trux_frame);",
		"bool trux_v_2_ok = false;",
		"rt_print_string(trux_v_4_name);",
		"rt_print_string(RT_LIT(rt_string, (const uint8_t*)\" \", 1));",
		"rt_print_int(1);",
		"rt_print_newline();",
		"rt_print_bool(trux_v_2_ok);",
		"rt_print_string(RT_LIT(rt_string, (const uint8_t*)\"quote: \\\"\", 8));",
	}
	for _, part := range wantParts {
		if !strings.Contains(cSource, part) {
			t.Fatalf("generated C missing %q:\n%s", part, cSource)
		}
	}
}

func TestGenerateCreatesCForHTTPProgram(t *testing.T) {
	cSource := mustGenerateC(t, `package main
import "http"

func handle(request int) int {
    let path string = http.path(request)
    http.text(request, 200, path)
    return 0
}

func main() int {
    http.get("/users", handle)
    http.serve("127.0.0.1", 8080, 4)
    return 0
}`)

	wantParts := []string{
		"#include \"trux_runtime.h\"",
		"#include \"trux_http_runtime.h\"",
		"int64_t trux_f_6_handle(rt_context* trux_ctx, rt_arena* trux_result_arena, int64_t trux_v_7_request);",
		"rt_http_path(&trux_frame, trux_v_7_request)",
		"rt_http_text(trux_v_7_request, 200, trux_v_4_path);",
		"rt_http_register_route(RT_LIT(rt_string, (const uint8_t*)\"GET\", 3), RT_LIT(rt_string, (const uint8_t*)\"/users\", 6), trux_f_6_handle);",
		"rt_http_serve(RT_LIT(rt_string, (const uint8_t*)\"127.0.0.1\", 9), 8080, 4);",
	}
	for _, part := range wantParts {
		if !strings.Contains(cSource, part) {
			t.Fatalf("generated C missing %q:\n%s", part, cSource)
		}
	}
}

func TestGenerateUsesCheckedIntegerArithmeticInKernels(t *testing.T) {
	cSource := mustGenerateC(t, `package main
import "gpu"

kernel func fill(out gpu.Buffer[int], n int) {
    let i int = gpu.globalX()
    if i < n {
        out[i] = (i + 1) * 2
    }
}

func main() int {
    return 0
}`)

	wantParts := []string{
		"#define TRUX_RUNTIME_CUDA 1",
		"#include \"trux_runtime.h\"",
		"__global__ void trux_k_4_fill(rt_gpu_view<int64_t> trux_v_3_out, int64_t trux_v_1_n)",
		"int64_t trux_v_1_i = ((int64_t)blockIdx.x * blockDim.x + threadIdx.x);",
		"rt_gpu_at<trux_track>(trux_v_3_out, trux_v_1_i, __FILE__, 7, true) = rt_mul_i64(rt_add_i64(trux_v_1_i, 1), 2);",
	}
	for _, part := range wantParts {
		if !strings.Contains(cSource, part) {
			t.Fatalf("generated C missing %q:\n%s", part, cSource)
		}
	}
}

func TestGenerateManglesFunctionsAwayFromRuntimeLocals(t *testing.T) {
	cSource := mustGenerateC(t, `package main
func frame() int {
    return 1
}

func ctx() int {
    return 2
}

func main() int {
    return frame() + ctx()
}`)

	wantParts := []string{
		"int64_t trux_f_5_frame(rt_context* trux_ctx, rt_arena* trux_result_arena);",
		"int64_t trux_f_3_ctx(rt_context* trux_ctx, rt_arena* trux_result_arena);",
		"int64_t trux_tmp_0 = trux_f_5_frame(trux_ctx, trux_result_arena);",
		"int64_t trux_tmp_1 = trux_f_3_ctx(trux_ctx, trux_result_arena);",
		"trux_return_value = rt_add_i64(trux_tmp_0, trux_tmp_1);",
	}
	for _, part := range wantParts {
		if !strings.Contains(cSource, part) {
			t.Fatalf("generated C missing %q:\n%s", part, cSource)
		}
	}
	if strings.Contains(cSource, "trux_frame(") || strings.Contains(cSource, "trux_ctx(") {
		t.Fatalf("generated C used collision-prone function names:\n%s", cSource)
	}
}

func TestGenerateShapedLaunchInjectsCoordinates(t *testing.T) {
	cSource := mustGenerateC(t, `package main
import "gpu"

kernel func fill(i int, out gpu.Buffer[int]) {
    out[i] = i
}

kernel func paint(row int, col int, out gpu.Buffer[int], width int) {
    out[row * width + col] = row + col
}

func main() int {
    let host []int = make([]int, 4)
    let device gpu.Buffer[int] = gpu.from(host)
    gpu.launch1d(fill, 4, device)
    gpu.launch2d(paint, 2, 2, device, 2)
    gpu.to(device, host)
    gpu.free(device)
    return 0
}`)

	wantParts := []string{
		"__global__ void trux_k_4_fill(int64_t trux_dim_x, rt_gpu_view<int64_t> trux_v_3_out)",
		"int64_t trux_v_1_i = ((int64_t)blockIdx.x * blockDim.x + threadIdx.x);",
		"if (trux_v_1_i < trux_dim_x)",
		"trux_k_4_fill<false><<<dim3(rt_gpu_launch_dim(4, 256), 1u, 1u), dim3(256u, 1u, 1u), 0, rt_gpu_launch_stream()>>>(4, rt_gpu_arg(trux_v_6_device, true))",
		"__global__ void trux_k_5_paint(int64_t trux_dim_x, int64_t trux_dim_y, rt_gpu_view<int64_t> trux_v_3_out, int64_t trux_v_5_width)",
		"int64_t trux_v_3_row = ((int64_t)blockIdx.y * blockDim.y + threadIdx.y);",
		"int64_t trux_v_3_col = ((int64_t)blockIdx.x * blockDim.x + threadIdx.x);",
		"if (trux_v_3_row < trux_dim_y && trux_v_3_col < trux_dim_x)",
		"trux_k_5_paint<<<dim3(rt_gpu_launch_dim(2, 16), rt_gpu_launch_dim(2, 16), 1u), dim3(16u, 16u, 1u), 0, rt_gpu_launch_stream()>>>(2, 2, rt_gpu_arg(trux_v_6_device, true), 2)",
		"rt_gpu_copy_to_device_int(",
		"rt_gpu_copy_to_host_int(",
	}
	for _, part := range wantParts {
		if !strings.Contains(cSource, part) {
			t.Fatalf("generated C missing %q:\n%s", part, cSource)
		}
	}
}

func TestGenerateGPUFinishDoesNotSynchronize(t *testing.T) {
	cSource := mustGenerateC(t, `package main
import "gpu"
import "http"

kernel func score(sv int, support gpu.Buffer[float], input gpu.Buffer[float], out gpu.Buffer[float], gamma float) {
    out[sv] = exp(0.0 - gamma * input[0])
}

func vote(request int) int {
    let scores []float = gpu.ready("scores")
    if scores[0] > 0.0 {
        http.text(request, 200, "ok")
    } else {
        http.text(request, 200, "no")
    }
    return 0
}

func predict(request int) int {
    let pixels []float = make([]float, 1)
    gpu.copyToDevice(pixels, gpu.borrowFloat("input"))
    gpu.launch1d(score, 1, gpu.floats("support"), gpu.borrowFloat("input"), gpu.borrowFloat("scores"), gpu.scalar("gamma"))
    gpu.finish(request, vote)
    return 0
}

func main() int {
    gpu.mount("model.txm")
    gpu.workspaceFloat("input", 1)
    gpu.workspaceFloat("scores", 1)
    http.post("/predict", predict)
    http.listen(8080)
    return 0
}`)

	for _, part := range []string{
		"rt_gpu_mount(",
		"rt_gpu_workspace_float(",
		"rt_gpu_borrow_float(",
		"rt_gpu_floats(",
		"rt_gpu_scalar(",
		"rt_http_gpu_finish(",
		"rt_gpu_launch_stream()",
		"exp(",
	} {
		if !strings.Contains(cSource, part) {
			t.Fatalf("generated C missing %q:\n%s", part, cSource)
		}
	}
	for _, part := range []string{
		"cudaDeviceSynchronize",
		"rt_gpu_sync(",
		"rt_gpu_alloc_",
	} {
		if strings.Contains(cSource, part) {
			t.Fatalf("generated C contains %q:\n%s", part, cSource)
		}
	}
}

func TestShapedLaunchRejectsMixedShapes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "main.tx")
	src := `package main
import "gpu"

kernel func fill(i int, out gpu.Buffer[int]) {
    out[i] = 1
}

func main() int {
    let out gpu.Buffer[int] = gpu.alloc(1)
    gpu.launch1d(fill, 1, out)
    gpu.launch(fill, 1, 1, 1, 1, 1, 1, out)
    gpu.free(out)
    return 0
}`
	result, err := modules.LoadWithSources(path, map[string]string{path: src})
	if err != nil {
		t.Fatal(err)
	}
	_, err = semtypes.Check(result.Program)
	if err == nil || !strings.Contains(err.Error(), "different shapes") {
		t.Fatalf("error = %v, want mixed launch shapes", err)
	}
}

func TestGenerateManglesKernelsAwayFromFunctions(t *testing.T) {
	cSource := mustGenerateC(t, `package main
import "gpu"

kernel func scale(out gpu.Buffer[int], n int) {
    let i int = gpu.globalX()
    if i < n {
        out[i] = i
    }
}

func kernel_scale() int {
    return 7
}

func main() int {
    return kernel_scale()
}`)

	wantParts := []string{
		"int64_t trux_f_12_kernel_scale(rt_context* trux_ctx, rt_arena* trux_result_arena);",
		"__global__ void trux_k_5_scale(rt_gpu_view<int64_t> trux_v_3_out, int64_t trux_v_1_n);",
		"trux_return_value = trux_f_12_kernel_scale(trux_ctx, trux_result_arena);",
	}
	for _, part := range wantParts {
		if !strings.Contains(cSource, part) {
			t.Fatalf("generated C missing %q:\n%s", part, cSource)
		}
	}
	if strings.Contains(cSource, "trux_kernel_scale(") {
		t.Fatalf("generated C used collision-prone kernel/function name:\n%s", cSource)
	}
}

func TestGenerateCreatesCForControlFlowProgram(t *testing.T) {
	program, err := parser.Parse(`package main
func main() int {
    let text string = "trux"
    let x float = 1.5
    if x > 10.0 {
        x = 10.0
    } else if "ru" in text {
        x = x + 1.0
    } else {
        x = 0.0
    }
    for x > 0.0 {
        x = x - 1.0
    }
    print(x, " ", text == "trux")
    return 0
}`)
	if err != nil {
		t.Fatal(err)
	}
	info, err := semtypes.Check(program)
	if err != nil {
		t.Fatal(err)
	}
	typedIR, err := ir.Build(program, info)
	if err != nil {
		t.Fatal(err)
	}

	cSource, err := Generate(typedIR)
	if err != nil {
		t.Fatal(err)
	}

	wantParts := []string{
		"#include \"trux_runtime.h\"",
		"double trux_v_1_x = 1.5;",
		"if (trux_v_1_x > 10.0) {",
		"trux_v_1_x = 10.0;",
		"} else {",
		"if (rt_string_contains(RT_LIT(rt_string, (const uint8_t*)\"ru\", 2), trux_v_4_text)) {",
		"trux_v_1_x = (trux_v_1_x + 1.0);",
		"} else {",
		"trux_v_1_x = 0.0;",
		"for (; trux_v_1_x > 0.0;) {",
		"trux_v_1_x = (trux_v_1_x - 1.0);",
		"rt_print_float(trux_v_1_x);",
		"rt_print_bool(rt_string_equal(trux_v_4_text, RT_LIT(rt_string, (const uint8_t*)\"trux\", 4)));",
	}
	for _, part := range wantParts {
		if !strings.Contains(cSource, part) {
			t.Fatalf("generated C missing %q:\n%s", part, cSource)
		}
	}
}

func TestGenerateCreatesCForCStyleFor(t *testing.T) {
	program, err := parser.Parse(`package main
func main() int {
    let sum int = 0
    for let i int = 0; i < 3; i = i + 1 {
        sum = sum + i
    }
    print(sum)
    return 0
}`)
	if err != nil {
		t.Fatal(err)
	}
	info, err := semtypes.Check(program)
	if err != nil {
		t.Fatal(err)
	}
	typedIR, err := ir.Build(program, info)
	if err != nil {
		t.Fatal(err)
	}

	cSource, err := Generate(typedIR)
	if err != nil {
		t.Fatal(err)
	}

	wantParts := []string{
		"{",
		"int64_t trux_v_1_i = 0;",
		"for (; trux_v_1_i < 3;) {",
		"trux_v_3_sum = rt_add_i64(trux_v_3_sum, trux_v_1_i);",
		"trux_v_1_i = rt_add_i64(trux_v_1_i, 1);",
	}
	for _, part := range wantParts {
		if !strings.Contains(cSource, part) {
			t.Fatalf("generated C missing %q:\n%s", part, cSource)
		}
	}
}

func TestGenerateCreatesCForStringConcatenation(t *testing.T) {
	program, err := parser.Parse(`package main
func greet(name string) string {
    return "hello " + name
}

func main() int {
    let name string = greet("trux")
    print(name + "!")
    return 0
}`)
	if err != nil {
		t.Fatal(err)
	}
	info, err := semtypes.Check(program)
	if err != nil {
		t.Fatal(err)
	}
	typedIR, err := ir.Build(program, info)
	if err != nil {
		t.Fatal(err)
	}

	cSource, err := Generate(typedIR)
	if err != nil {
		t.Fatal(err)
	}

	wantParts := []string{
		"#include \"trux_runtime.h\"",
		"rt_string trux_f_5_greet(rt_context* trux_ctx, rt_arena* trux_result_arena, rt_string trux_v_4_name);",
		"trux_return_value = rt_string_concat(trux_result_arena, RT_LIT(rt_string, (const uint8_t*)\"hello \", 6), trux_v_4_name);",
		"rt_string trux_v_4_name = trux_f_5_greet(trux_ctx, &trux_frame, RT_LIT(rt_string, (const uint8_t*)\"trux\", 4));",
		"rt_print_string(rt_string_concat(&trux_frame, trux_v_4_name, RT_LIT(rt_string, (const uint8_t*)\"!\", 1)));",
	}
	for _, part := range wantParts {
		if !strings.Contains(cSource, part) {
			t.Fatalf("generated C missing %q:\n%s", part, cSource)
		}
	}
}

func TestGenerateAllocatesReturnedStringLocalInResultArena(t *testing.T) {
	program, err := parser.Parse(`package main
func bang(name string) string {
    let s string = name + "!"
    return s
}

func main() int {
    print(bang("a"))
    print(bang("b"))
    return 0
}`)
	if err != nil {
		t.Fatal(err)
	}
	info, err := semtypes.Check(program)
	if err != nil {
		t.Fatal(err)
	}
	typedIR, err := ir.Build(program, info)
	if err != nil {
		t.Fatal(err)
	}

	cSource, err := Generate(typedIR)
	if err != nil {
		t.Fatal(err)
	}

	wantParts := []string{
		"rt_string trux_f_4_bang(rt_context* trux_ctx, rt_arena* trux_result_arena, rt_string trux_v_4_name);",
		"rt_string trux_v_1_s = rt_string_concat(trux_result_arena, trux_v_4_name, RT_LIT(rt_string, (const uint8_t*)\"!\", 1));",
		"trux_return_value = trux_v_1_s;",
		"rt_print_string(trux_f_4_bang(trux_ctx, &trux_frame, RT_LIT(rt_string, (const uint8_t*)\"a\", 1)));",
		"rt_print_string(trux_f_4_bang(trux_ctx, &trux_frame, RT_LIT(rt_string, (const uint8_t*)\"b\", 1)));",
	}
	for _, part := range wantParts {
		if !strings.Contains(cSource, part) {
			t.Fatalf("generated C missing %q:\n%s", part, cSource)
		}
	}
}

func TestGenerateReturnsStringParameterAsIs(t *testing.T) {
	program, err := parser.Parse(`package main
func id(s string) string {
    return s
}

func main() int {
    print(id("x"))
    return 0
}`)
	if err != nil {
		t.Fatal(err)
	}
	info, err := semtypes.Check(program)
	if err != nil {
		t.Fatal(err)
	}
	typedIR, err := ir.Build(program, info)
	if err != nil {
		t.Fatal(err)
	}

	cSource, err := Generate(typedIR)
	if err != nil {
		t.Fatal(err)
	}

	wantParts := []string{
		"trux_return_value = trux_v_1_s;",
		"rt_print_string(trux_f_2_id(trux_ctx, &trux_frame, RT_LIT(rt_string, (const uint8_t*)\"x\", 1)));",
	}
	for _, part := range wantParts {
		if !strings.Contains(cSource, part) {
			t.Fatalf("generated C missing %q:\n%s", part, cSource)
		}
	}
}

func TestGenerateAllocatesStringLocalUsedByReturnedCallInResultArena(t *testing.T) {
	program, err := parser.Parse(`package main
func id(s string) string {
    return s
}

func wrap(name string) string {
    let s string = name + "!"
    return id(s)
}

func main() int {
    print(wrap("x"))
    return 0
}`)
	if err != nil {
		t.Fatal(err)
	}
	info, err := semtypes.Check(program)
	if err != nil {
		t.Fatal(err)
	}
	typedIR, err := ir.Build(program, info)
	if err != nil {
		t.Fatal(err)
	}

	cSource, err := Generate(typedIR)
	if err != nil {
		t.Fatal(err)
	}

	wantParts := []string{
		"rt_string trux_v_1_s = rt_string_concat(&trux_frame, trux_v_4_name, RT_LIT(rt_string, (const uint8_t*)\"!\", 1));",
		"trux_return_value = rt_string_clone(trux_result_arena, trux_f_2_id(trux_ctx, &trux_frame, trux_v_1_s));",
	}
	for _, part := range wantParts {
		if !strings.Contains(cSource, part) {
			t.Fatalf("generated C missing %q:\n%s", part, cSource)
		}
	}
}

func TestGenerateAllocatesStringLocalStoredInScratchCollectionInFrameArena(t *testing.T) {
	program, err := parser.Parse(`package main
func stash(name string) string {
    let items list[string] = list[string]{}
    let s string = name + "!"
    append(items, s)
    return "ok"
}

func main() int {
    print(stash("x"))
    return 0
}`)
	if err != nil {
		t.Fatal(err)
	}
	info, err := semtypes.Check(program)
	if err != nil {
		t.Fatal(err)
	}
	typedIR, err := ir.Build(program, info)
	if err != nil {
		t.Fatal(err)
	}

	cSource, err := Generate(typedIR)
	if err != nil {
		t.Fatal(err)
	}

	wantParts := []string{
		"rt_list_string* trux_v_5_items = rt_list_string_from_values(&trux_frame, NULL, 0);",
		"rt_string trux_v_1_s = rt_string_concat(&trux_frame, trux_v_4_name, RT_LIT(rt_string, (const uint8_t*)\"!\", 1));",
		"rt_list_string_append(trux_v_5_items, trux_v_1_s);",
		"rt_print_string(trux_f_5_stash(trux_ctx, &trux_frame, RT_LIT(rt_string, (const uint8_t*)\"x\", 1)));",
	}
	for _, part := range wantParts {
		if !strings.Contains(cSource, part) {
			t.Fatalf("generated C missing %q:\n%s", part, cSource)
		}
	}
}

func TestGenerateAllocatesStringLocalUsedInScratchCollectionLiteralInFrameArena(t *testing.T) {
	program, err := parser.Parse(`package main
func main() int {
    let s string = "a" + "!"
    let items list[string] = list[string]{s}
    print(len(items))
    return 0
}`)
	if err != nil {
		t.Fatal(err)
	}
	info, err := semtypes.Check(program)
	if err != nil {
		t.Fatal(err)
	}
	typedIR, err := ir.Build(program, info)
	if err != nil {
		t.Fatal(err)
	}

	cSource, err := Generate(typedIR)
	if err != nil {
		t.Fatal(err)
	}

	wantParts := []string{
		"rt_string trux_v_1_s = rt_string_concat(&trux_frame, RT_LIT(rt_string, (const uint8_t*)\"a\", 1), RT_LIT(rt_string, (const uint8_t*)\"!\", 1));",
		"rt_list_string* trux_v_5_items = rt_list_string_from_values(&trux_frame, RT_ARRAY(rt_string, 1, trux_v_1_s), 1);",
	}
	for _, part := range wantParts {
		if !strings.Contains(cSource, part) {
			t.Fatalf("generated C missing %q:\n%s", part, cSource)
		}
	}
}

func TestGenerateAllocatesStringLocalPassedToCollectionReturningCallInFrameArena(t *testing.T) {
	program, err := parser.Parse(`package main
func wrap(s string) list[string] {
    return list[string]{s}
}

func main() int {
    let s string = "a" + "!"
    let items list[string] = wrap(s)
    print(len(items))
    return 0
}`)
	if err != nil {
		t.Fatal(err)
	}
	info, err := semtypes.Check(program)
	if err != nil {
		t.Fatal(err)
	}
	typedIR, err := ir.Build(program, info)
	if err != nil {
		t.Fatal(err)
	}

	cSource, err := Generate(typedIR)
	if err != nil {
		t.Fatal(err)
	}

	wantParts := []string{
		"rt_string trux_v_1_s = rt_string_concat(&trux_frame, RT_LIT(rt_string, (const uint8_t*)\"a\", 1), RT_LIT(rt_string, (const uint8_t*)\"!\", 1));",
		"rt_list_string* trux_v_5_items = trux_f_4_wrap(trux_ctx, &trux_frame, trux_v_1_s);",
	}
	for _, part := range wantParts {
		if !strings.Contains(cSource, part) {
			t.Fatalf("generated C missing %q:\n%s", part, cSource)
		}
	}
}

func TestGenerateCreatesCForCollections(t *testing.T) {
	program, err := parser.Parse(`package main
func main() int {
    let xs [3]int = [3]int{1, 2, 3}
    let view []int = xs[1:]
    view[0] = 9
    let items list[int] = list[int]{xs[1]}
    append(items, 4)
    let made []int = make([]int, len(items))
    made[0] = items[1]
	print(xs[1], " ", view[0], " ", made[0], " ", "abc"[1], " ", "abcd"[1:3])
    return 0
}`)
	if err != nil {
		t.Fatal(err)
	}
	info, err := semtypes.Check(program)
	if err != nil {
		t.Fatal(err)
	}
	typedIR, err := ir.Build(program, info)
	if err != nil {
		t.Fatal(err)
	}

	cSource, err := Generate(typedIR)
	if err != nil {
		t.Fatal(err)
	}

	wantParts := []string{
		"#include \"trux_runtime.h\"",
		"rt_array_int trux_v_2_xs = rt_array_int_from_values(&trux_frame, RT_ARRAY(int64_t, 3, 1, 2, 3), 3);",
		"rt_slice_int trux_v_4_view = rt_array_int_slice(trux_v_2_xs, true, 1, false, 0);",
		"rt_slice_int_set(trux_v_4_view, 0, 9);",
		"rt_list_int* trux_v_5_items = rt_list_int_from_values(&trux_frame, RT_ARRAY(int64_t, 1, rt_array_int_get(trux_v_2_xs, 1)), 1);",
		"rt_list_int_append(trux_v_5_items, 4);",
		"rt_slice_int trux_v_4_made = rt_make_slice_int(&trux_frame, rt_checked_len_i64(trux_v_5_items->len));",
		"rt_slice_int_set(trux_v_4_made, 0, rt_list_int_get(trux_v_5_items, 1));",
		"rt_print_int(rt_array_int_get(trux_v_2_xs, 1));",
		"rt_print_string(RT_LIT(rt_string, (const uint8_t*)\" \", 1));",
		"rt_print_string(rt_string_index(RT_LIT(rt_string, (const uint8_t*)\"abc\", 3), 1));",
		"rt_print_string(rt_string_slice(RT_LIT(rt_string, (const uint8_t*)\"abcd\", 4), true, 1, true, 3));",
	}
	for _, part := range wantParts {
		if !strings.Contains(cSource, part) {
			t.Fatalf("generated C missing %q:\n%s", part, cSource)
		}
	}
}

func TestGenerateCreatesCForNestedCollections(t *testing.T) {
	cSource := mustGenerateC(t, `package main
func build() list[list[int]] {
    let rows list[list[int]] = list[list[int]]{list[int]{1, 2}, list[int]{3}}
    append(rows, list[int]{4, 5, 6})
    return rows
}

func main() int {
    let rows list[list[int]] = build()
    let copied list[list[int]] = clone(rows)
    append(copied[0], 9)
    let fixed [2][2]int = [2][2]int{[2]int{1, 2}, [2]int{3, 4}}
    let slices [][]float = make([][]float, 2)
    slices[0] = make([]float, 2)
    slices[0][1] = 2.5
    print(copied[0][2], " ", rows[2][2], " ", fixed[1][1], " ", slices[0][1])
    return 0
}`)

	wantParts := []string{
		"#define RT_CLONE_VALUE_list_int(ARENA, VALUE) rt_list_int_clone((ARENA), (VALUE))",
		"RT_DEFINE_COLLECTIONS(list_int, rt_list_int*)",
		"#define RT_CLONE_VALUE_array_int(ARENA, VALUE) rt_array_int_clone((ARENA), (VALUE))",
		"RT_DEFINE_COLLECTIONS(array_int, rt_array_int)",
		"#define RT_CLONE_VALUE_slice_float(ARENA, VALUE) rt_slice_float_clone((ARENA), (VALUE))",
		"RT_DEFINE_COLLECTIONS(slice_float, rt_slice_float)",
		"rt_list_list_int* trux_f_5_build(rt_context* trux_ctx, rt_arena* trux_result_arena);",
		"rt_list_list_int* trux_v_4_rows = rt_list_list_int_from_values(&trux_frame, RT_ARRAY(rt_list_int*, 2, rt_list_int_from_values(&trux_frame, RT_ARRAY(int64_t, 2, 1, 2), 2), rt_list_int_from_values(&trux_frame, RT_ARRAY(int64_t, 1, 3), 1)), 2);",
		"rt_list_list_int_append(trux_v_4_rows, rt_list_int_from_values(&trux_frame, RT_ARRAY(int64_t, 3, 4, 5, 6), 3));",
		"trux_return_value = rt_list_list_int_clone(trux_result_arena, trux_v_4_rows);",
		"rt_list_list_int* trux_v_4_rows = trux_f_5_build(trux_ctx, &trux_frame);",
		"rt_list_list_int* trux_v_6_copied = rt_list_list_int_clone(&trux_frame, trux_v_4_rows);",
		"rt_list_int_append(rt_list_list_int_get(trux_v_6_copied, 0), 9);",
		"rt_array_array_int trux_v_5_fixed = rt_array_array_int_from_values(&trux_frame, RT_ARRAY(rt_array_int, 2, rt_array_int_from_values(&trux_frame, RT_ARRAY(int64_t, 2, 1, 2), 2), rt_array_int_from_values(&trux_frame, RT_ARRAY(int64_t, 2, 3, 4), 2)), 2);",
		"rt_slice_slice_float trux_v_6_slices = rt_make_slice_slice_float(&trux_frame, 2);",
		"rt_slice_slice_float_set(trux_v_6_slices, 0, rt_make_slice_float(&trux_frame, 2));",
		"rt_slice_float_set(rt_slice_slice_float_get(trux_v_6_slices, 0), 1, 2.5);",
		"rt_print_int(rt_list_int_get(rt_list_list_int_get(trux_v_6_copied, 0), 2));",
		"rt_print_int(rt_list_int_get(rt_list_list_int_get(trux_v_4_rows, 2), 2));",
		"rt_print_int(rt_array_int_get(rt_array_array_int_get(trux_v_5_fixed, 1), 1));",
		"rt_print_float(rt_slice_float_get(rt_slice_slice_float_get(trux_v_6_slices, 0), 1));",
	}
	for _, part := range wantParts {
		if !strings.Contains(cSource, part) {
			t.Fatalf("generated C missing %q:\n%s", part, cSource)
		}
	}
}

func TestGenerateCreatesCForIO(t *testing.T) {
	cSource := mustGenerateC(t, `package main
import "io"
import "csv"

func main() int {
    let line string = io.readLine()
    let count int = io.readInt()
    let ratio float = io.readFloat()
    let ready bool = io.readBool()
    let text string, err1 error = io.readFile("input.txt")
    let err2 error = io.writeFile("out.txt", text + line)
    let err5 error = io.createDir("dir")
    let err6 error = io.remove("dir")
    let entries list[string], err7 error = io.readDir("dir")
    let ex bool = io.exists("dir")
    let isF bool = io.isFile("dir")
    let isD bool = io.isDir("dir")
    let cells list[string], err3 error = csv.read("in.csv", 2)
    let err4 error = csv.write("out.csv", cells, 2)
    print(line, " ", count, " ", ratio, " ", ready, " ", len(cells), " ", len(entries), " ", ex, " ", isF, " ", isD)
    return 0
}`)

	wantParts := []string{
		"rt_string trux_v_4_line = rt_read_line(&trux_frame);",
		"int64_t trux_v_5_count = rt_read_int(&trux_frame);",
		"double trux_v_5_ratio = rt_read_float(&trux_frame);",
		"bool trux_v_5_ready = rt_read_bool(&trux_frame);",
		"rt_read_file(&trux_frame, RT_LIT(rt_string, (const uint8_t*)\"input.txt\", 9))",
		"rt_write_file(&trux_frame, RT_LIT(rt_string, (const uint8_t*)\"out.txt\", 7), rt_string_concat(&trux_frame, trux_v_4_text, trux_v_4_line))",
		"rt_create_dir(&trux_frame, RT_LIT(rt_string, (const uint8_t*)\"dir\", 3))",
		"rt_remove(&trux_frame, RT_LIT(rt_string, (const uint8_t*)\"dir\", 3))",
		"rt_read_dir(&trux_frame, RT_LIT(rt_string, (const uint8_t*)\"dir\", 3))",
		"rt_exists(RT_LIT(rt_string, (const uint8_t*)\"dir\", 3))",
		"rt_is_file(RT_LIT(rt_string, (const uint8_t*)\"dir\", 3))",
		"rt_is_dir(RT_LIT(rt_string, (const uint8_t*)\"dir\", 3))",
		"rt_read_csv(&trux_frame, RT_LIT(rt_string, (const uint8_t*)\"in.csv\", 6), 2)",
		"rt_write_csv(&trux_frame, RT_LIT(rt_string, (const uint8_t*)\"out.csv\", 7), trux_v_5_cells, 2)",
	}
	for _, part := range wantParts {
		if !strings.Contains(cSource, part) {
			t.Fatalf("generated C missing %q:\n%s", part, cSource)
		}
	}
}

func TestGenerateLoadsEnvBeforeMain(t *testing.T) {
	cSource := mustGenerateC(t, `package main
import "io"

func main() int {
    let env map[string]string = io.env()
    print(env["PORT"])
    return 0
}`)
	load := strings.Index(cSource, "rt_env_load(&trux_arena);")
	exitCall := strings.Index(cSource, "int64_t trux_exit_code")
	if load < 0 || exitCall < 0 || load > exitCall {
		t.Fatalf("env load at %d, user main at %d", load, exitCall)
	}
	if !strings.Contains(cSource, "rt_map_string_string_clone(") {
		t.Fatal("generated C missing env clone")
	}
	if !strings.Contains(cSource, "static rt_map_string_string* trux_env_snapshot;") {
		t.Fatal("generated C missing env snapshot")
	}
	if strings.Count(cSource, "rt_env_load(") != 1 {
		t.Fatalf("rt_env_load count = %d, want 1", strings.Count(cSource, "rt_env_load("))
	}

	plain := mustGenerateC(t, `package main
func main() int {
    return 0
}`)
	if strings.Contains(plain, "rt_env_load") {
		t.Fatal("program that does not call io.env still loads .env")
	}
}

func TestGenerateCreatesCForAssert(t *testing.T) {
	cSource := mustGenerateC(t, `package main
func main() int {
    let x int = 1
    assert(x > 0, "x must be positive")
    return x
}`)

	wantParts := []string{
		"#line 2 \"main.tx\"",
		"#line 4 \"main.tx\"",
		"if (!(trux_v_1_x > 0)) {",
		"rt_assert_fail_at(RT_LIT(rt_string, (const uint8_t*)\"x must be positive\", 18), \"main.tx\", 4, 5);",
	}
	for _, part := range wantParts {
		if !strings.Contains(cSource, part) {
			t.Fatalf("generated C missing %q:\n%s", part, cSource)
		}
	}
}

func TestGenerateSplitsDeclsWhenKernelsJumpToReturn(t *testing.T) {
	cSource := mustGenerateC(t, `package main
import "gpu"

kernel func fill(i int, out gpu.Buffer[int]) {
    if i < 1 {
        out[i] = 1
    }
}

func early(n int) int {
    if n < 0 {
        return 0
    }
    let x int = n
    return x
}

func main() int {
    return early(1)
}`)
	if strings.Contains(cSource, "int64_t trux_v_1_x =") {
		t.Fatalf("initialized decl was not split for nvcc:\n%s", cSource)
	}
	if !strings.Contains(cSource, "int64_t trux_v_1_x;") || !strings.Contains(cSource, "trux_v_1_x = trux_v_1_n;") {
		t.Fatalf("split decl missing:\n%s", cSource)
	}
}

func mustGenerateC(t *testing.T, src string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "main.tx")
	result, err := modules.LoadWithSources(path, map[string]string{path: src})
	if err != nil {
		t.Fatal(err)
	}
	program := result.Program
	info, err := semtypes.Check(program)
	if err != nil {
		t.Fatal(err)
	}
	typedIR, err := ir.Build(program, info)
	if err != nil {
		t.Fatal(err)
	}
	cSource, err := GenerateWithOptions(typedIR, Options{SourceRoot: filepath.Dir(path)})
	if err != nil {
		t.Fatal(err)
	}
	return cSource
}

func generatedFunctionBody(t *testing.T, cSource string, name string) string {
	t.Helper()

	marker := mangleFunc(name) + "("
	searchStart := 0
	for {
		idx := strings.Index(cSource[searchStart:], marker)
		if idx < 0 {
			t.Fatalf("generated C missing function %s:\n%s", name, cSource)
		}
		idx += searchStart
		lineStart := strings.LastIndex(cSource[:idx], "\n") + 1
		lineEnd := strings.Index(cSource[idx:], "\n")
		if lineEnd < 0 {
			lineEnd = len(cSource)
		} else {
			lineEnd += idx
		}
		line := cSource[lineStart:lineEnd]
		if strings.HasSuffix(line, " {") {
			open := strings.Index(cSource[lineStart:], "{") + lineStart
			depth := 0
			for i := open; i < len(cSource); i++ {
				switch cSource[i] {
				case '{':
					depth++
				case '}':
					depth--
					if depth == 0 {
						return cSource[open+1 : i]
					}
				}
			}
			t.Fatalf("generated C function %s has no matching closing brace:\n%s", name, cSource)
		}
		searchStart = idx + len(marker)
	}
}

func TestGenerateAlwaysVoidCastsRuntimeParameters(t *testing.T) {
	cSource := mustGenerateC(t, `package main
func id(x int) int {
    return x
}

func borrowedMiddle(xs []int) []int {
    return xs[1:2]
}

func ownedMiddle(xs []int) []int {
    return clone(xs[1:2])
}

func callsCtx(x int) int {
    return id(x)
}

func main() int {
    let xs [3]int = [3]int{1, 2, 3}
    let borrowed []int = borrowedMiddle(xs[:])
    let owned []int = ownedMiddle(xs[:])
    print(borrowed[0], " ", owned[0], " ", callsCtx(1))
    return 0
}`)

	borrowed := generatedFunctionBody(t, cSource, "borrowedMiddle")
	if !strings.Contains(borrowed, "(void)trux_ctx;") {
		t.Fatalf("borrowedMiddle should mark unused trux_ctx:\n%s", borrowed)
	}
	if !strings.Contains(borrowed, "(void)trux_result_arena;") {
		t.Fatalf("borrowedMiddle should mark unused trux_result_arena:\n%s", borrowed)
	}

	owned := generatedFunctionBody(t, cSource, "ownedMiddle")
	if !strings.Contains(owned, "(void)trux_ctx;") || !strings.Contains(owned, "(void)trux_result_arena;") {
		t.Fatalf("ownedMiddle should void-cast both runtime parameters:\n%s", owned)
	}

	callsCtx := generatedFunctionBody(t, cSource, "callsCtx")
	if !strings.Contains(callsCtx, "(void)trux_ctx;") || !strings.Contains(callsCtx, "(void)trux_result_arena;") {
		t.Fatalf("callsCtx should void-cast both runtime parameters:\n%s", callsCtx)
	}
	if strings.Contains(cSource, "funcUsage") {
		t.Fatal("generated source should not mention a usage tracker")
	}
}

func TestKernelPrototypeMatchesDefinition(t *testing.T) {
	cSource := mustGenerateC(t, `package main
import "gpu"

kernel func fill(out gpu.Buffer[int], n int) {
    out[0] = n
}

func main() int {
    return 0
}`)

	proto := "__global__ void trux_k_4_fill(rt_gpu_view<int64_t> trux_v_3_out, int64_t trux_v_1_n);"
	def := "__global__ void trux_k_4_fill(rt_gpu_view<int64_t> trux_v_3_out, int64_t trux_v_1_n) {"
	if !strings.Contains(cSource, proto) || !strings.Contains(cSource, def) {
		t.Fatalf("kernel prototype and definition diverged:\n%s", cSource)
	}
}

func TestGenerateRewindsNonEscapingLoopTemps(t *testing.T) {
	cSource := mustGenerateC(t, `package main
func temps(n int) int {
    let i int = 0
    let count int = 0
    for ; i < n; i = i + 1 {
        let temp string = "a" + "b"
        if temp == "ab" {
            count = count + 1
        }
    }
    return count
}

func sumViews(n int) int {
    let xs [3]int = [3]int{1, 2, 3}
    let i int = 0
    let total int = 0
    for ; i < n; i = i + 1 {
        let view []int = clone(xs[:])
        total = total + view[0] + view[2]
    }
    return total
}

func mix(n int) int {
    let nums list[int] = list[int]{}
    let i int = 0
    for ; i < n; i = i + 1 {
        let temp string = "a" + "b"
        append(nums, len(temp))
    }
    return nums[0] + len(nums)
}

func kept(n int) string {
    let acc string = ""
    let i int = 0
    for ; i < n; i = i + 1 {
        acc = acc + "x"
    }
    return acc
}

func collect(n int) int {
    let words list[string] = list[string]{}
    let i int = 0
    for ; i < n; i = i + 1 {
        append(words, "a" + "b")
    }
    return len(words)
}

func pushWord(mut words list[string], word string) int {
    append(words, word)
    return len(words)
}

func fill(n int) int {
    let words list[string] = list[string]{}
    let i int = 0
    for ; i < n; i = i + 1 {
        pushWord(words, "a" + "b")
    }
    return len(words)
}

func hot(n int) int {
    let checksum int = 1
    for let i int = 0; i < n; i = i + 1 {
        checksum = checksum + i
    }
    return checksum
}

func skipped(n int) int {
    let i int = 0
    let count int = 0
    for ; i < n; i = i + 1 {
        let temp string = "a" + "b"
        if i == 1 {
            continue
        }
        if temp == "ab" {
            count = count + 1
        }
    }
    return count
}

func main() int {
    return temps(1) + sumViews(1) + mix(1) + len(kept(1)) + collect(1) + fill(1) + hot(1) + skipped(1)
}`)

	for _, name := range []string{"temps", "sumViews", "mix", "skipped"} {
		body := generatedFunctionBody(t, cSource, name)
		if !strings.Contains(body, "rt_arena_mark_current(&trux_frame)") || !strings.Contains(body, "rt_arena_rewind(&trux_frame,") {
			t.Fatalf("%s should rewind non-escaping loop memory:\n%s", name, body)
		}
	}
	skipped := generatedFunctionBody(t, cSource, "skipped")
	labelAt := strings.Index(skipped, "trux_continue_")
	rewindAt := strings.LastIndex(skipped, "rt_arena_rewind(&trux_frame,")
	if labelAt < 0 || rewindAt < 0 || labelAt > rewindAt {
		t.Fatalf("continue should reach rewind, label %d rewind %d:\n%s", labelAt, rewindAt, skipped)
	}
	for _, name := range []string{"kept", "collect", "fill"} {
		body := generatedFunctionBody(t, cSource, name)
		if strings.Contains(body, "rt_arena_rewind") {
			t.Fatalf("%s should keep memory that escapes the iteration:\n%s", name, body)
		}
	}
	hot := generatedFunctionBody(t, cSource, "hot")
	if strings.Contains(hot, "rt_arena_mark") || strings.Contains(hot, "rt_arena_init_frame") {
		t.Fatalf("integer loop should not touch a frame arena:\n%s", hot)
	}
}

func TestNonEscapingLoopReusesOneChunk(t *testing.T) {
	cSource := mustGenerateC(t, `package main
func main() int {
    let i int = 0
    let count int = 0
    for ; i < 5000; i = i + 1 {
        let temp string = "a" + "b"
        if temp == "ab" {
            count = count + 1
        }
    }
    print(count)
    return 0
}`)
	stdout, mallocs := compileAndRunGeneratedC(t, cSource)
	if stdout != "5000\n" {
		t.Fatalf("stdout = %q, want 5000", stdout)
	}
	if mallocs != 1 {
		t.Fatalf("mallocs = %d, want 1 reused frame chunk", mallocs)
	}
}

func TestMathExpAndSqrtCompileAndRun(t *testing.T) {
	cSource := mustGenerateC(t, `package main
import "math"

func main() int {
    let a float = math.exp(0.0)
    let b float = math.sqrt(4.0)
    print(a == 1.0 && b == 2.0)
    return 0
}`)
	for _, part := range []string{"exp(", "sqrt("} {
		if !strings.Contains(cSource, part) {
			t.Fatalf("generated C missing %q:\n%s", part, cSource)
		}
	}
	stdout, _ := compileAndRunGeneratedC(t, cSource)
	if stdout != "true\n" {
		t.Fatalf("stdout = %q, want true", stdout)
	}
}

func TestGenerateKernelSqrt(t *testing.T) {
	cSource := mustGenerateC(t, `package main
import "gpu"

kernel func normalize(i int, input gpu.Buffer[float], out gpu.Buffer[float]) {
    out[i] = sqrt(input[i])
}

func main() int {
    return 0
}`)
	if !strings.Contains(cSource, "sqrt(") {
		t.Fatalf("generated C missing sqrt kernel call:\n%s", cSource)
	}
}

func TestEscapingLoopKeepsGrowingString(t *testing.T) {
	cSource := mustGenerateC(t, `package main
func main() int {
    let acc string = ""
    let i int = 0
    for ; i < 200; i = i + 1 {
        acc = acc + "x"
    }
    print(len(acc))
    return 0
}`)
	if strings.Contains(generatedFunctionBody(t, cSource, "main"), "rt_arena_rewind") {
		t.Fatal("growing string loop should not rewind")
	}
	stdout, mallocs := compileAndRunGeneratedC(t, cSource)
	if stdout != "200\n" {
		t.Fatalf("stdout = %q, want 200", stdout)
	}
	if mallocs < 2 {
		t.Fatalf("mallocs = %d, want the growing string to allocate more than one chunk", mallocs)
	}
}

func compileAndRunGeneratedC(t *testing.T, source string) (string, int) {
	t.Helper()

	const stdlibInclude = "#include <stdlib.h>\n"
	const mallocHooks = `#include <stdlib.h>

static size_t rt_test_malloc_calls = 0;

static void* rt_test_malloc(size_t size) {
    rt_test_malloc_calls++;
    return malloc(size);
}

static void rt_test_free(void* ptr) {
    free(ptr);
}

static void* rt_test_realloc(void* ptr, size_t size) {
    return realloc(ptr, size);
}

#define malloc rt_test_malloc
#define free rt_test_free
#define realloc rt_test_realloc
`
	header := runtimec.Source
	if !strings.Contains(header, stdlibInclude) {
		t.Fatal("runtime header is missing stdlib include")
	}
	header = strings.Replace(header, stdlibInclude, mallocHooks, 1)
	const ret = "return (int)trux_exit_code;"
	if !strings.Contains(source, ret) {
		t.Fatal("generated C is missing main return")
	}
	source = strings.Replace(source, ret, "fflush(stdout);\n    fprintf(stderr, \"mallocs %zu\\n\", rt_test_malloc_calls);\n    "+ret, 1)

	compiler := os.Getenv("CC")
	if compiler == "" {
		compiler = "cc"
	}
	if _, err := exec.LookPath(compiler); err != nil {
		t.Skipf("C compiler %q not found", compiler)
	}
	dir := t.TempDir()
	cPath := filepath.Join(dir, "main.c")
	exePath := filepath.Join(dir, "main")
	if err := os.WriteFile(filepath.Join(dir, runtimec.HeaderName), []byte(header), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cPath, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	compile := exec.Command(compiler, "-std=c11", "-Wall", "-Wextra", "-pedantic", cPath, "-o", exePath, "-lm")
	if output, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("compile generated C: %v\n%s", err, output)
	}
	run := exec.Command(exePath)
	output, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("run generated C: %v\n%s", err, output)
	}
	text := string(output)
	const marker = "mallocs "
	idx := strings.LastIndex(text, marker)
	if idx < 0 {
		t.Fatalf("missing malloc count:\n%s", text)
	}
	stdout := text[:idx]
	rest := strings.TrimSpace(text[idx+len(marker):])
	var mallocs int
	if _, err := fmt.Sscan(rest, &mallocs); err != nil {
		t.Fatalf("malloc count %q: %v", rest, err)
	}
	return stdout, mallocs
}

func TestGenerateElidesFrameForBorrowedSliceReturn(t *testing.T) {
	cSource := mustGenerateC(t, `package main
func mid(xs []int) []int {
    return xs[1:2]
}

func owned(xs []int) []int {
    return clone(xs[1:2])
}

func main() int {
    let xs [3]int = [3]int{1, 2, 3}
    let borrowed []int = mid(xs[:])
    let copied []int = owned(xs[:])
    print(borrowed[0], copied[0])
    return 0
}`)
	mid := generatedFunctionBody(t, cSource, "mid")
	if strings.Contains(mid, "rt_arena_init_frame") {
		t.Fatalf("borrowed return should not create a frame:\n%s", mid)
	}
	owned := generatedFunctionBody(t, cSource, "owned")
	if !strings.Contains(owned, "rt_arena_init_frame") || !strings.Contains(owned, "rt_arena_deinit") {
		t.Fatalf("owned return should create a frame:\n%s", owned)
	}
}

func TestGenerateCopiesScratchSliceReturnToResultArena(t *testing.T) {
	cSource := mustGenerateC(t, `package main
func build() []int {
    let xs [3]int = [3]int{1, 2, 3}
    return xs[:]
}

func main() int {
    let xs []int = build()
    print(xs[0], " ", xs[2])
    return 0
}`)

	wantParts := []string{
		"rt_array_int trux_v_2_xs = rt_array_int_from_values(&trux_frame, RT_ARRAY(int64_t, 3, 1, 2, 3), 3);",
		"trux_return_value = rt_slice_int_clone(trux_result_arena, rt_array_int_slice(trux_v_2_xs, false, 0, false, 0));",
	}
	for _, part := range wantParts {
		if !strings.Contains(cSource, part) {
			t.Fatalf("generated C missing %q:\n%s", part, cSource)
		}
	}
}

func TestGenerateKeepsParameterSliceReturnBorrowed(t *testing.T) {
	cSource := mustGenerateC(t, `package main
func mid(xs []int) []int {
    return xs[1:2]
}

func main() int {
    let xs [3]int = [3]int{1, 2, 3}
    let ys []int = mid(xs[:])
    print(ys[0])
    return 0
}`)

	want := "trux_return_value = rt_slice_int_slice(trux_v_2_xs, true, 1, true, 2);"
	if !strings.Contains(cSource, want) {
		t.Fatalf("generated C missing borrowed return %q:\n%s", want, cSource)
	}
}

func TestGenerateClonesParameterSliceWhenRequested(t *testing.T) {
	cSource := mustGenerateC(t, `package main
func midOwned(xs []int) []int {
    return clone(xs[1:2])
}

func main() int {
    let xs [3]int = [3]int{1, 2, 3}
    let ys []int = midOwned(xs[:])
    print(ys[0])
    return 0
}`)

	want := "trux_return_value = rt_slice_int_clone(trux_result_arena, rt_slice_int_slice(trux_v_2_xs, true, 1, true, 2));"
	if !strings.Contains(cSource, want) {
		t.Fatalf("generated C missing owned return %q:\n%s", want, cSource)
	}
}

func TestGenerateLocalCloneUsesResultArenaDirectlyOnReturn(t *testing.T) {
	cSource := mustGenerateC(t, `package main
func ownedLocal() []int {
    let xs [3]int = [3]int{1, 2, 3}
    let ys []int = clone(xs[:])
    return ys
}

func main() int {
    let ys []int = ownedLocal()
    print(ys[0], " ", ys[2])
    return 0
}`)

	wantParts := []string{
		"rt_slice_int trux_v_2_ys = rt_slice_int_clone(trux_result_arena, rt_array_int_slice(trux_v_2_xs, false, 0, false, 0));",
		"trux_return_value = trux_v_2_ys;",
	}
	for _, part := range wantParts {
		if !strings.Contains(cSource, part) {
			t.Fatalf("generated C missing %q:\n%s", part, cSource)
		}
	}
}

func TestGenerateMutatedLocalCloneUsesResultArenaDirectlyOnReturn(t *testing.T) {
	cSource := mustGenerateC(t, `package main
func edit(xs []int) []int {
    let ys []int = clone(xs[:])
    ys[0] = 42
    return ys
}

func main() int {
    let xs [2]int = [2]int{1, 2}
    let ys []int = edit(xs[:])
    print(ys[0])
    return 0
}`)

	wantParts := []string{
		"rt_slice_int trux_v_2_ys = rt_slice_int_clone(trux_result_arena, rt_slice_int_slice(trux_v_2_xs, false, 0, false, 0));",
		"rt_slice_int_set(trux_v_2_ys, 0, 42);",
		"trux_return_value = trux_v_2_ys;",
	}
	for _, part := range wantParts {
		if !strings.Contains(cSource, part) {
			t.Fatalf("generated C missing %q:\n%s", part, cSource)
		}
	}
}

func TestGenerateCopiesScratchStringListReturnToResultArena(t *testing.T) {
	cSource := mustGenerateC(t, `package main
func build() list[string] {
    let xs list[string] = list[string]{}
    append(xs, "a" + "b")
    return xs
}

func main() int {
    let xs list[string] = build()
    print(xs[0])
    return 0
}`)

	wantParts := []string{
		"rt_list_string* trux_v_2_xs = rt_list_string_from_values(&trux_frame, NULL, 0);",
		"rt_list_string_append(trux_v_2_xs, rt_string_concat(&trux_frame, RT_LIT(rt_string, (const uint8_t*)\"a\", 1), RT_LIT(rt_string, (const uint8_t*)\"b\", 1)));",
		"trux_return_value = rt_list_string_clone(trux_result_arena, trux_v_2_xs);",
	}
	for _, part := range wantParts {
		if !strings.Contains(cSource, part) {
			t.Fatalf("generated C missing %q:\n%s", part, cSource)
		}
	}
}

func TestGenerateUsesExistingHandlesForMutableParameters(t *testing.T) {
	cSource := mustGenerateC(t, `package main
func push(mut xs list[int], value int) int {
    append(xs, value)
    return len(xs)
}

func setFirst(mut xs []int) int {
    xs[0] = 42
    return xs[0]
}

func main() int {
    let xs list[int] = list[int]{}
    let fixed [2]int = [2]int{0, 0}
    print(push(xs, 1), " ", setFirst(fixed[:]))
    return 0
}`)

	wantParts := []string{
		"int64_t trux_f_4_push(rt_context* trux_ctx, rt_arena* trux_result_arena, rt_list_int* trux_v_2_xs, int64_t trux_v_5_value);",
		"int64_t trux_f_8_setFirst(rt_context* trux_ctx, rt_arena* trux_result_arena, rt_slice_int trux_v_2_xs);",
		"rt_list_int_append(trux_v_2_xs, trux_v_5_value);",
		"trux_return_value = rt_checked_len_i64(trux_v_2_xs->len);",
		"rt_slice_int_set(trux_v_2_xs, 0, 42);",
	}
	for _, part := range wantParts {
		if !strings.Contains(cSource, part) {
			t.Fatalf("generated C missing %q:\n%s", part, cSource)
		}
	}
}

func TestGenerateAppendsMutableParameterStringValuesToDurableArena(t *testing.T) {
	cSource := mustGenerateC(t, `package main
func addGreeting(mut words list[string], name string) int {
    append(words, "hello " + name)
    return len(words)
}

func main() int {
    let words list[string] = list[string]{}
    return addGreeting(words, "trux")
}`)

	addGreeting := generatedFunctionBody(t, cSource, "addGreeting")
	wantParts := []string{
		`rt_arena* trux_dst_arena_0 = rt_list_string_arena(trux_v_5_words, trux_ctx->arena);`,
		`rt_list_string_append(trux_v_5_words, rt_string_concat(trux_dst_arena_0, RT_LIT(rt_string, (const uint8_t*)"hello ", 6), trux_v_4_name));`,
	}
	for _, want := range wantParts {
		if !strings.Contains(addGreeting, want) {
			t.Fatalf("generated C missing destination-arena append %q:\n%s", want, addGreeting)
		}
	}
	if strings.Contains(addGreeting, "rt_string_concat(&trux_frame") {
		t.Fatalf("addGreeting should not append frame-owned string data:\n%s", addGreeting)
	}
}

func TestGenerateMultiReturnAndErrorHandling(t *testing.T) {
	src := `package main

import "errors"

func divide(a int, b int) (int, error) {
    if b == 0 {
        return 0, errors.new("division by zero")
    }
    return a / b, nil
}

func main() int {
    let result int, err error = divide(10, 2)
    if err != nil {
        print(errors.message(err))
        return 1
    }
    print(err)
    let _, err2 error = divide(10, 0)
    result, err = divide(30, 3)
    _, err = divide(40, 4)
    return 0
}
`
	path := filepath.Join(t.TempDir(), "main.tx")
	result, err := modules.LoadWithSources(path, map[string]string{path: src})
	if err != nil {
		t.Fatal(err)
	}
	info, err := semtypes.Check(result.Program)
	if err != nil {
		t.Fatal(err)
	}
	typedIR, err := ir.Build(result.Program, info)
	if err != nil {
		t.Fatal(err)
	}
	cSource, err := Generate(typedIR)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(cSource, "trux_tuple_") {
		t.Fatalf("generated C missing tuple struct definition:\n%s", cSource)
	}
	if !strings.Contains(cSource, "rt_error") {
		t.Fatalf("generated C missing rt_error:\n%s", cSource)
	}
}

func TestGenerateCompilesAndRunsStructsPointersAndMaps(t *testing.T) {
	cSource := mustGenerateC(t, `package main

type Point struct {
    x int
    y int
}

type Node struct {
    val int
    next *Node
}

func move(p Point, dx int) Point {
    let copy Point = p
    copy.x = copy.x + dx
    return copy
}

func scalePtr(p *Point, factor int) int {
    p.x = p.x * factor
    p.y = p.y * factor
    return p.x + p.y
}

func makeHeapPoint(x int, y int) *Point {
    let p *Point = new(Point)
    p.x = x
    p.y = y
    return p
}

func putScore(mut scores map[string]int, name string, score int) int {
    scores[name] = score
    return len(scores)
}

func main() int {
    let p1 Point = Point{x: 3}
    let p2 Point = move(p1, 4)
    print(p1.x, " ", p1.y, " ", p2.x)

    let sum int = scalePtr(&p2, 2)
    print(p2.x, " ", sum)

    let hp *Point = makeHeapPoint(5, 6)
    let hp2 *Point = &Point{x: 7, y: 8}
    *hp = *hp2
    print(hp.x, " ", hp.y)

    let head *Node = &Node{val: 10, next: &Node{val: 20, next: nil}}
    let total int = 0
    for let cur *Node = head; cur != nil; cur = cur.next {
        total = total + cur.val
    }
    print(total)

    let scores map[string]int = map[string]int{"alice": 10, "bob": 20}
    putScore(scores, "carol", 30)
    scores["bob"] = 25
    delete(scores, "alice")

    let bobScore int, hasBob bool = scores["bob"]
    let aliceScore int, hasAlice bool = scores["alice"]
    print(len(scores), " ", bobScore, " ", hasBob, " ", aliceScore, " ", hasAlice)

    let ks list[string] = keys(scores)
    let vs list[int] = values(scores)
    print(ks[0], ":", vs[0], ",", ks[1], ":", vs[1])

    let cloned map[string]int = clone(scores)
    cloned["bob"] = 99
    print(scores["bob"], " ", cloned["bob"])

    let byPtr map[*Point]string = make(map[*Point]string, 4)
    byPtr[hp] = "found"
    print(byPtr[hp])

    return 0
}`)

	stdout, _ := compileAndRunGeneratedC(t, cSource)
	want := strings.Join([]string{
		"3 0 7",
		"14 14",
		"7 8",
		"30",
		"2 25 true 0 false",
		"bob:25,carol:30",
		"25 99",
		"found",
	}, "\n") + "\n"
	if stdout != want {
		t.Fatalf("stdout =\n%s\nwant:\n%s", stdout, want)
	}
}

func TestBlockPointerLifetimes(t *testing.T) {
	cSource := mustGenerateC(t, `package main

type Point struct { x int }
type Box struct { point Point }

func number() *int {
    let n int = 42
    return &n
}

func pair(n int) (int, int) {
    return n, n + 1
}

func main() int {
    let p *int = nil
    let q *int = nil
    let x int = 40
    if true {
        let x int = x + 1
        if true {
            p = &x
        }
        q = &x
        x = x + 1
    }
    print(*p)
    *p = 43
    print(*q, " ", x)

    let b *Box = nil
    if true {
        let box Box = Box{point: Point{x: 7}}
        p = &box.point.x
        b = &box
    }
    *p = 8
    print(b.point.x)

    let first *int = nil
    let second *int = nil
    let counter *int = nil
    for let i int = 0; i < 2; i = i + 1 {
        counter = &i
        let a int, other int = pair(i)
        let alias *int = &a
        a, other = pair(other)
        if i == 0 {
            first = alias
            continue
        }
        second = alias
    }
    print(*first, " ", *second, " ", *counter)
    print(*number())
    return 0
}`)
	body := generatedFunctionBody(t, cSource, "main")
	if !strings.Contains(body, "rt_arena_alloc(&trux_frame, sizeof(int64_t))") || strings.Contains(body, "rt_arena_rewind") {
		t.Fatalf("escaped locals need live frame storage:\n%s", body)
	}
	if !strings.Contains(generatedFunctionBody(t, cSource, "number"), "(trux_result_arena,") {
		t.Fatal("returned pointee must be copied into the result arena")
	}
	if got, _ := compileAndRunGeneratedC(t, cSource); got != "42\n43 40\n8\n1 2 2\n42\n" {
		t.Fatalf("unexpected pointer values: %q", got)
	}
}

func TestShadowedAliasDoesNotRewindLivePointer(t *testing.T) {
	cSource := mustGenerateC(t, `package main
func main() int {
    let saved *int = nil
    for let i int = 0; i < 2; i = i + 1 {
        let x int = 42 + i
        let alias *int = &x
        if i == 0 {
            let alias *int = nil
            alias = nil
        } else {
            alias = nil
        }
        if i == 0 {
            saved = alias
        }
    }
    print(*saved)
    return 0
}`)
	if strings.Contains(generatedFunctionBody(t, cSource, "main"), "rt_arena_rewind") {
		t.Fatal("the first iteration's pointee is still live")
	}
	if got, _ := compileAndRunGeneratedC(t, cSource); got != "42\n" {
		t.Fatalf("saved pointer read %q", got)
	}
}

func TestNestedLoopCarriesFieldAddress(t *testing.T) {
	cSource := mustGenerateC(t, `package main
type Point struct { x int }
func main() int {
    let saved *int = nil
    for let i int = 0; i < 2; i = i + 1 {
        let point Point = Point{x: 42 + i}
        let alias *int = nil
        for let j int = 0; j < 2; j = j + 1 {
            if i == 0 && j == 1 {
                saved = alias
            }
            alias = &point.x
        }
    }
    print(*saved)
    return 0
}`)
	body := generatedFunctionBody(t, cSource, "main")
	if strings.Contains(body, "rt_arena_rewind") || !strings.Contains(body, "rt_arena_alloc(&trux_frame, sizeof(trux_s_5_Point))") {
		t.Fatalf("the first point must survive both loops:\n%s", body)
	}
	if got, _ := compileAndRunGeneratedC(t, cSource); got != "42\n" {
		t.Fatalf("saved field read %q", got)
	}
}

func TestPointerAndBorrowedParameterStoresCopyToDurableArena(t *testing.T) {
	cSource := mustGenerateC(t, `package main

type Point struct { x int }
type Box struct { point Point }
type Holder struct { p *int }

func savePtr(out **int, v *int) int {
    *out = v
    return 0
}

func helperPtr(out **int) int {
    let x int = 42
    savePtr(out, &x)
    return 0
}

func addWord(mut out list[string], s string) int {
    append(out, s)
    return 0
}

func helperWord(mut out list[string], suffix string) int {
    let built string = "hello " + suffix
    addWord(out, built)
    return 0
}

func overwriteFrame(tag string) (int, int) {
    return 0, len("OVERWRITTEN_" + tag)
}

func nestedX(b *Box) *int {
    return &b.point.x
}

func nestedXFromLocal() (int, *int) {
    let box Box = Box{point: Point{x: 77}}
    return 1, nestedX(&box)
}

func main() int {
    let p *int = nil
    helperPtr(&p)
    let words list[string] = list[string]{}
    helperWord(words, "world")
    let a int, n int = overwriteFrame("1234567890")
    print(*p, " ", words[0], " ", a, " ", n)

    let h Holder = Holder{p: nil}
    let hp *Holder = &h
    if true {
        let x int = 41
        h.p = &x
        x = 42
    }
    print(*hp.p)

    let box Box = Box{point: Point{x: 10}}
    let px *int = nestedX(&box)
    box.point.x = 19
    let tag int, escaped *int = nestedXFromLocal()
    let _, _ = overwriteFrame("abcdefghij")
    print(*px, " ", tag, " ", *escaped)
    return 0
}`)
	if !strings.Contains(generatedFunctionBody(t, cSource, "overwriteFrame"), "rt_arena trux_frame") {
		t.Fatal("second multi-return expression needs a function frame")
	}
	if got, _ := compileAndRunGeneratedC(t, cSource); got != "42 hello world 0 22\n42\n19 1 77\n" {
		t.Fatalf("unexpected stdout: %q", got)
	}
}

func TestScalarFieldAndPointerLoopsReuseOneChunk(t *testing.T) {
	cSource := mustGenerateC(t, `package main

type State struct { total int }
type Scratch struct { temp []int }

func main() int {
    let s State = State{total: 0}
    for let i int = 0; i < 128; i = i + 1 {
        let x []int = make([]int, 131072)
        x[i] = i
        s.total = s.total + x[i]
    }
    let acc int = 0
    let accPtr *int = &acc
    let rebuilt State = State{total: 0}
    for let i int = 0; i < 16; i = i + 1 {
        let x []int = make([]int, 1024)
        x[0] = i + 1
        let local Scratch = Scratch{temp: make([]int, 0)}
        local.temp = x
        *accPtr = *accPtr + local.temp[0]
        rebuilt = State{total: rebuilt.total + x[0]}
    }
    print(s.total, " ", acc, " ", rebuilt.total)
    return 0
}`)
	body := generatedFunctionBody(t, cSource, "main")
	if strings.Count(body, "rt_arena_mark_current") != 2 {
		t.Fatalf("expected both loops to rewind per iteration:\n%s", body)
	}
	stdout, mallocs := compileAndRunGeneratedC(t, cSource)
	if stdout != "8128 136 136\n" {
		t.Fatalf("stdout = %q, want \"8128 136 136\\n\"", stdout)
	}
	if mallocs != 1 {
		t.Fatalf("mallocs = %d, want 1 reused 1 MiB frame chunk", mallocs)
	}
}

func TestLoopDoesNotRewindWhenSliceEscapesThroughFieldOrPointer(t *testing.T) {
	cSource := mustGenerateC(t, `package main

type Holder struct {
    saved []int
    total int
}

func viaDirectField() int {
    let h Holder = Holder{saved: make([]int, 0), total: 0}
    for let i int = 0; i < 8; i = i + 1 {
        let x []int = make([]int, 256)
        x[0] = 100 + i
        if i == 2 {
            h.saved = x
        }
    }
    return h.saved[0]
}

func viaPointerField() int {
    let h Holder = Holder{saved: make([]int, 0), total: 0}
    let hp *Holder = &h
    for let i int = 0; i < 8; i = i + 1 {
        let x []int = make([]int, 256)
        x[0] = 200 + i
        if i == 3 {
            hp.saved = x
        }
    }
    return h.saved[0]
}

func viaPointerDeref() int {
    let saved []int = make([]int, 0)
    let sp *[]int = &saved
    for let i int = 0; i < 8; i = i + 1 {
        let x []int = make([]int, 256)
        x[0] = 300 + i
        if i == 4 {
            *sp = x
        }
    }
    return saved[0]
}

func viaLocalStructCopiedOut() int {
    let outer Holder = Holder{saved: make([]int, 0), total: 0}
    for let i int = 0; i < 8; i = i + 1 {
        let local Holder = Holder{saved: make([]int, 0), total: i}
        let x []int = make([]int, 256)
        x[0] = 400 + i
        local.saved = x
        if i == 5 {
            outer = local
        }
    }
    return outer.saved[0]
}

func captureTarget(h *Holder, mut x []int, save bool) *Holder {
    if save {
        h.saved = x
    }
    return h
}

func viaTargetSideEffect() int {
    let h Holder = Holder{saved: make([]int, 0), total: 0}
    for let i int = 0; i < 8; i = i + 1 {
        let x []int = make([]int, 256)
        x[0] = 500 + i
        captureTarget(&h, x, i == 1).total = i
    }
    return h.saved[0]
}

func main() int {
    print(viaDirectField(), " ", viaPointerField(), " ", viaPointerDeref(), " ", viaLocalStructCopiedOut(), " ", viaTargetSideEffect())
    return 0
}`)
	for _, fn := range []string{"viaDirectField", "viaPointerField", "viaPointerDeref", "viaLocalStructCopiedOut", "viaTargetSideEffect"} {
		if strings.Contains(generatedFunctionBody(t, cSource, fn), "rt_arena_rewind") {
			t.Fatalf("%s rewinds an iteration whose slice escaped", fn)
		}
	}
	stdout, _ := compileAndRunGeneratedC(t, cSource)
	if stdout != "102 203 304 405 501\n" {
		t.Fatalf("stdout = %q, want \"102 203 304 405 501\\n\"", stdout)
	}
}

func TestGenerateNilPointerDereferenceFailsAtRuntime(t *testing.T) {
	cSource := mustGenerateC(t, `package main

type Box struct {
    v int
}

func main() int {
    let p *Box = nil
    return p.v
}`)

	compiler := os.Getenv("CC")
	if compiler == "" {
		compiler = "cc"
	}
	if _, err := exec.LookPath(compiler); err != nil {
		t.Skipf("C compiler %q not found", compiler)
	}
	dir := t.TempDir()
	cPath := filepath.Join(dir, "main.c")
	exePath := filepath.Join(dir, "main")
	if err := os.WriteFile(filepath.Join(dir, runtimec.HeaderName), []byte(runtimec.Source), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cPath, []byte(cSource), 0o644); err != nil {
		t.Fatal(err)
	}
	compile := exec.Command(compiler, "-std=c11", "-Wall", "-Wextra", "-pedantic", cPath, "-o", exePath, "-lm")
	if output, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("compile generated C: %v\n%s", err, output)
	}
	run := exec.Command(exePath)
	output, err := run.CombinedOutput()
	if err == nil {
		t.Fatalf("expected nil pointer dereference to fail, got output: %s", output)
	}
	if !strings.Contains(string(output), "trux runtime error: nil pointer dereference") {
		t.Fatalf("output = %q, want nil pointer dereference error", output)
	}
}

func TestGenerateCrossModuleStructsAndNestedCollections(t *testing.T) {
	dir := t.TempDir()
	mainPath := filepath.Join(dir, "main.tx")
	geomPath := filepath.Join(dir, "geom", "geom.tx")
	sources := map[string]string{
		mainPath: `package main
import "./geom/geom.tx"

func main() int {
    let items list[geom.Vec2] = list[geom.Vec2]{geom.Vec2{x: 1, y: 2}}
    append(items, geom.makeVec(3, 4))
    items[0].x = 10

    let registry map[int]geom.Vec2 = make(map[int]geom.Vec2)
    registry[1] = items[0]
    registry[2] = items[1]

    let v geom.Vec2 = geom.Vec2{}
    let ok bool = false
    v, ok = registry[2]
    if ok {
        print(items[0].x, " ", v.x, " ", v.y)
    }
    return 0
}`,
		geomPath: `package geom

pub type Vec2 struct {
    x int
    y int
}

pub func makeVec(x int, y int) Vec2 {
    return Vec2{x: x, y: y}
}`,
	}
	loaded, err := modules.LoadWithSources(mainPath, sources)
	if err != nil {
		t.Fatal(err)
	}
	info, err := semtypes.Check(loaded.Program)
	if err != nil {
		t.Fatal(err)
	}
	typedIR, err := ir.Build(loaded.Program, info)
	if err != nil {
		t.Fatal(err)
	}
	cSource, err := Generate(typedIR)
	if err != nil {
		t.Fatal(err)
	}
	stdout, _ := compileAndRunGeneratedC(t, cSource)
	if stdout != "10 3 4\n" {
		t.Fatalf("stdout = %q, want \"10 3 4\\n\"", stdout)
	}
}

func TestGeneratePreservesCTrigraphsInStrings(t *testing.T) {
	src := mustGenerateC(t, `package main
func main() int {
    print("??= ??/ ??! ??-")
    return 0
}`)
	if got, status := compileAndRunGeneratedC(t, src); status != 0 || got != "??= ??/ ??! ??-\n" {
		t.Fatalf("program printed %q with status %d", got, status)
	}
}

func TestStringsBuilderLinearGrowthAndLifetimes(t *testing.T) {
	cSource := mustGenerateC(t, `package main
import "strings"

func buildDirect(n int) string {
    let b *strings.Builder = strings.builder()
    for let i int = 0; i < n; i = i + 1 {
        let part string = "a" + "b"
        strings.append(b, part)
    }
    return strings.build(b)
}

func cloneBuilder(prefix string) *strings.Builder {
    let b *strings.Builder = strings.builder()
    strings.append(b, prefix)
    return b
}

func main() int {
    let built string = buildDirect(200)
    let concat string = ""
    for let i int = 0; i < 200; i = i + 1 {
        concat = concat + "ab"
    }
    assert(built == concat, "builder must match concatenation")

    let b *strings.Builder = cloneBuilder("hello")
    let snap string = strings.build(b)
    strings.append(b, " world")
    let full string = strings.build(b)
    let beforeReset int = strings.len(b)
    strings.reset(b)
    strings.append(b, "next")
    let afterReset string = strings.build(b)
    print(len(built), " ", snap, " ", full, " ", beforeReset, " ", afterReset)
    return 0
}`)
	body := generatedFunctionBody(t, cSource, "buildDirect")
	if !strings.Contains(body, "rt_arena_rewind") {
		t.Fatalf("strings.append of frame temporary should allow loop rewind:\n%s", body)
	}
	if !strings.Contains(body, "rt_string_builder_build(trux_result_arena,") {
		t.Fatalf("direct return of strings.build should allocate in trux_result_arena:\n%s", body)
	}
	stdout, _ := compileAndRunGeneratedC(t, cSource)
	if stdout != "400 hello hello world 11 next\n" {
		t.Fatalf("stdout = %q, want %q", stdout, "400 hello hello world 11 next\n")
	}
}

func TestDirectReturnConstructionEliminatesRedundantClones(t *testing.T) {
	cSource := mustGenerateC(t, `package main

import "errors"

type Box struct {
    label string
    xs list[int]
}

func directSlice(n int) []int {
    if n <= 0 {
        return make([]int, 0)
    }
    let out []int = make([]int, n)
    out[0] = 7
    out[n-1] = 11
    return out
}

func directList(n int) list[int] {
    let out list[int] = list[int]{}
    for let i int = 0; i < n; i = i + 1 {
        append(out, i)
    }
    return out
}

func directBox() Box {
    return Box{label: "ok", xs: list[int]{1, 2, 3}}
}

func directBoxPtr() *Box {
    return &Box{label: "ptr", xs: list[int]{4, 5}}
}

func directErr(name string) error {
    return errors.new("bad: " + name)
}

func localBoxWithFrameField(name string) Box {
    let local string = "frame " + name
    return Box{label: local, xs: list[int]{9}}
}

func duplicateReturn() ([]int, []int) {
    let out []int = make([]int, 2)
    out[0] = 5
    return out, out
}

func main() int {
    let s []int = directSlice(8)
    let l list[int] = directList(4)
    let b Box = directBox()
    let bp *Box = directBoxPtr()
    let e error = directErr("x")
    let lf Box = localBoxWithFrameField("ok")
    let a []int, c []int = duplicateReturn()
    a[0] = 99
    print(s[0], " ", s[7], " ", len(l), " ", b.label, " ", bp.xs[1], " ", errors.message(e), " ", lf.label, " ", a[0], " ", c[0])
    return 0
}`)

	for _, fnName := range []string{"directSlice", "directList", "directBox", "directBoxPtr", "directErr"} {
		body := generatedFunctionBody(t, cSource, fnName)
		if strings.Contains(body, "_clone(") {
			t.Fatalf("%s should construct directly into trux_result_arena without cloning:\n%s", fnName, body)
		}
	}
	if body := generatedFunctionBody(t, cSource, "localBoxWithFrameField"); !strings.Contains(body, "_clone(trux_result_arena,") {
		t.Fatalf("localBoxWithFrameField must still clone frame-local field on return:\n%s", body)
	}
	if body := generatedFunctionBody(t, cSource, "duplicateReturn"); !strings.Contains(body, "rt_slice_int_clone(trux_result_arena,") {
		t.Fatalf("duplicateReturn must clone duplicate local return values so they do not alias:\n%s", body)
	}

	stdout, _ := compileAndRunGeneratedC(t, cSource)
	want := "7 11 4 ok 5 bad: x frame ok 99 5\n"
	if stdout != want {
		t.Fatalf("stdout = %q, want %q", stdout, want)
	}
}

func TestClonePreservesSharedPointersAndCycles(t *testing.T) {
	cSource := mustGenerateC(t, `package main

type Pair struct {
    first *int
    second *int
}

type Node struct {
    value int
    label string
    next *Node
}

type GraphNode struct {
    id int
    children list[*GraphNode]
}

func makeCycle() *Node {
    let a *Node = &Node{value: 10, label: "a", next: nil}
    let b *Node = &Node{value: 20, label: "b", next: a}
    a.next = b
    return a
}

func makeSharedPair() Pair {
    let x int = 7
    let p *int = &x
    return Pair{first: p, second: p}
}

func makeRing(n int) *Node {
    let head *Node = &Node{value: 0, label: "n", next: nil}
    let cur *Node = head
    for let i int = 1; i < n; i = i + 1 {
        let next *Node = &Node{value: i, label: "n", next: nil}
        cur.next = next
        cur = next
    }
    cur.next = head
    return head
}

func main() int {
    // 1. Shared pointer inside a struct preserves aliasing across clone and return.
    let orig Pair = makeSharedPair()
    let copied Pair = clone(orig)
    *copied.first = 99
    assert(*copied.second == 99, "shared pointer alias preserved in cloned struct")
    assert(*orig.first == 7 && *orig.second == 7, "original unaffected by clone mutation")

    // 2. Self-referential cycle clones without infinite recursion.
    let selfNode *Node = &Node{value: 5, label: "self", next: nil}
    selfNode.next = selfNode
    let selfCopy *Node = clone(selfNode)
    selfNode.value = 500
    selfCopy.value = 55
    assert(selfCopy.next.value == 55, "self cycle points to cloned node")
    assert(selfNode.next.value == 500, "original self cycle independent")

    // 3. Two-node cycle returned from function and cloned again.
    let cyc *Node = makeCycle()
    let cycCopy *Node = clone(cyc)
    cyc.value = 100
    cyc.next.value = 200
    assert(cycCopy.value == 10 && cycCopy.next.value == 20, "two-node cycle values copied")
    assert(cycCopy.next.next.value == 10, "two-node cycle closes back to cloned head")
    cycCopy.value = 11
    assert(cycCopy.next.next.value == 11, "two-node cycle alias preserved")

    // 4. Shared pointers inside list and map preserve aliasing.
    let shared *Node = &Node{value: 3, label: "s", next: nil}
    let items list[*Node] = list[*Node]{shared, shared}
    let itemsCopy list[*Node] = clone(items)
    itemsCopy[0].value = 33
    assert(itemsCopy[1].value == 33, "list clone preserves shared pointer alias")
    assert(shared.value == 3, "original shared node unchanged")

    let lookup map[string]*Node = map[string]*Node{"a": shared, "b": shared}
    let lookupCopy map[string]*Node = clone(lookup)
    lookupCopy["a"].value = 44
    assert(lookupCopy["b"].value == 44, "map clone preserves shared pointer alias")

    // 5. Cyclic list-of-pointers clones cleanly.
    let g *GraphNode = &GraphNode{id: 1, children: list[*GraphNode]{}}
    append(g.children, g)
    let gCopy *GraphNode = clone(g)
    gCopy.id = 2
    assert(gCopy.children[0].id == 2 && g.id == 1, "cyclic list of pointers preserved")

    // 6. Ring larger than inline clone table (64 nodes) exercises heap growth/rehash cleanly.
    let ring *Node = makeRing(64)
    let ringCopy *Node = clone(ring)
    let cur *Node = ringCopy
    let sum int = 0
    for let i int = 0; i < 64; i = i + 1 {
        sum = sum + cur.value
        cur = cur.next
    }
    ringCopy.value = 999
    assert(cur.value == 999, "64-node ring closes back to cloned head")
    print(sum, " ", *copied.second, " ", cycCopy.next.next.value)
    return 0
}`)

	stdout, _ := compileAndRunGeneratedC(t, cSource)
	want := "2016 99 11\n"
	if stdout != want {
		t.Fatalf("stdout = %q, want %q", stdout, want)
	}
}

func TestMutableCollectionDestinationArenaAndAliasPreservation(t *testing.T) {
	cSource := mustGenerateC(t, `package main

type Box struct {
    data []int
}

func replaceList(mut xs list[[]int], val int) int {
    let buf []int = make([]int, 16384)
    buf[0] = val
    xs[0] = buf
    return 0
}

func replaceMap(mut m map[string][]int, val int) int {
    let buf []int = make([]int, 16384)
    buf[0] = val
    m["k"] = buf
    return 0
}

func addWord(mut words list[string], suffix string) int {
    let word string = "word-" + suffix
    append(words, word)
    return 0
}

func forwardAddWord(mut words list[string], suffix string) int {
    let _ int = addWord(words, suffix)
    return 0
}

func replaceBox(b *Box, val int) int {
    let buf []int = make([]int, 64)
    buf[0] = val
    b.data = buf
    return 0
}

func replaceSlice(mut rows [][]int, val int) int {
    let buf []int = make([]int, 64)
    buf[0] = val
    rows[0] = buf
    return 0
}

func worker(round int) int {
    let xs list[[]int] = list[[]int]{make([]int, 4)}
    xs[0][0] = 99
    let oldListElem []int = xs[0]
    let m map[string][]int = make(map[string][]int)
    let initMap []int = make([]int, 4)
    initMap[0] = 88
    m["k"] = initMap
    let oldMapVal []int = m["k"]
    let words list[string] = list[string]{}
    for let i int = 0; i < 4; i = i + 1 {
        let scratch []int = make([]int, 1024)
        scratch[0] = i
        let _ int = replaceList(xs, round + i)
        let _ int = replaceMap(m, round + i + 10)
        let _ int = forwardAddWord(words, "ok")
    }
    assert(oldListElem[0] == 99, "alias to replaced list element stays valid")
    assert(oldMapVal[0] == 88, "alias to replaced map value stays valid")
    assert(words[0] == "word-ok" && words[3] == "word-ok", "multi-hop mut append survives loop and callee exit")
    return xs[0][0] + m["k"][0]
}

func main() int {
    let total int = 0
    for let r int = 0; r < 16; r = r + 1 {
        total = total + worker(r)
    }
    let b Box = Box{data: make([]int, 4)}
    b.data[0] = 77
    let oldBoxVal []int = b.data
    let _ int = replaceBox(&b, 300)
    assert(oldBoxVal[0] == 77 && b.data[0] == 300, "alias to replaced pointer field stays valid")

    let rows [][]int = make([][]int, 1)
    let initRow []int = make([]int, 4)
    initRow[0] = 66
    rows[0] = initRow
    let oldRowVal []int = rows[0]
    let _ int = replaceSlice(rows, 400)
    assert(oldRowVal[0] == 66 && rows[0][0] == 400, "alias to replaced slice element stays valid")

    print(total, " ", b.data[0], " ", rows[0][0])
    return 0
}`)

	// Verify replaceList and replaceMap allocate in the destination collection's arena, not trux_ctx->arena directly.
	if body := generatedFunctionBody(t, cSource, "replaceList"); !strings.Contains(body, "rt_list_slice_int_arena(") {
		t.Fatalf("replaceList should use destination list arena:\n%s", body)
	}
	if body := generatedFunctionBody(t, cSource, "replaceMap"); !strings.Contains(body, "rt_map_string_slice_int_arena(") {
		t.Fatalf("replaceMap should use destination map arena:\n%s", body)
	}

	// Verify durable trux_arena stays tiny (only the two 64-int pointer/slice replacements, NOT the 16*4*2*128 KiB list/map replacements!).
	marker := "    rt_context_free_chunks(&trux_ctx);"
	probe := `    {
        size_t durable_bytes = 0;
        for (rt_arena_chunk* c = trux_arena.chunks; c != NULL; c = c->next) {
            durable_bytes += c->cap;
        }
        if (durable_bytes > 16384) {
            fprintf(stderr, "durable arena grew to %zu bytes\n", durable_bytes);
            return 99;
        }
    }
` + marker
	if !strings.Contains(cSource, marker) {
		t.Fatalf("generated C missing %q", marker)
	}
	probed := strings.Replace(cSource, marker, probe, 1)
	stdout, _ := compileAndRunGeneratedC(t, probed)
	want := "496 300 400\n"
	if stdout != want {
		t.Fatalf("stdout = %q, want %q", stdout, want)
	}
}

func TestCompactFreshSlice(t *testing.T) {
	src := mustGenerateC(t, `package main
func part() []int {return make([]int,100)[10:13]}
func checked(n int) []int {return make([]int,100)[10:n]}
func main() int {
	let a=part()
	let b=checked(11)
	print(len(a),len(b),b[0])
	return 0
}`)
	if got, _ := compileAndRunGeneratedC(t, src); got != "310\n" {
		t.Fatalf("got %q", got)
	}
	part := generatedFunctionBody(t, src, "part")
	checked := generatedFunctionBody(t, src, "checked")
	if !strings.Contains(part, "rt_make_slice_int(trux_result_arena, 3)") || strings.Contains(part, "_slice_int_slice(") || strings.Contains(checked, "_slice_int_slice(") || !strings.Contains(checked, "rt_make_slice_int(trux_result_arena, rt_slice_length(100, true, 10, true,") {
		t.Fatalf("unexpected slice lowering:\n%s\n%s", part, checked)
	}
}
