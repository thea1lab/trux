package c

import (
	"strings"
	"testing"
)

func TestGPUHandlerViaHelper(t *testing.T) {
	src := mustGenerateC(t, `package main
import "gpu"
import "http"

kernel func fill(i int, out gpu.Buffer[float]) {
    out[i] = 1.0
}

func done(request int) int {
    http.text(request, 200, "ok")
    return 0
}

func predict(request int) int {
    gpu.launch1d(fill, 1, gpu.borrowFloat("x"))
    gpu.finish(request, done)
    return 0
}

func direct(request int) int {
    predict(request)
    return 0
}

func nested(request int) int {
    return 0 + predict(request)
}

func aggregate(request int) int {
    let values list[int] = list[int]{nested(request)}
    return values[0]
}

func main() int {
    gpu.workspaceFloat("x", 1)
    http.post("/direct", direct)
    http.post("/nested", nested)
    http.post("/aggregate", aggregate)
    http.get("/health", done)
    http.listen(8080)
    return 0
}`)
	if strings.Count(src, "rt_http_register_route_gpu(") != 3 || strings.Count(src, "rt_http_register_route(") != 1 {
		t.Fatalf("expected three GPU routes and one CPU route:\n%s", src)
	}
}

func TestGPUKernelArgumentAccess(t *testing.T) {
	src := mustGenerateC(t, `package main
import "gpu"
kernel func copyCell(i int, src gpu.Buffer[int], dst gpu.Buffer[int]) {
    if i == 0 {
        dst[i] = src[i]
    }
}
func main() int {
    let buf gpu.Buffer[int] = gpu.alloc(1)
    gpu.launch1d(copyCell, 1, buf, buf)
    gpu.free(buf)
    return 0
}`)
	if !strings.Contains(src, "_buf, false), rt_gpu_arg(") || !strings.Contains(src, "_buf, true)") {
		t.Fatalf("expected a read and a write through aliases of buf")
	}
}

func TestGPUCleanupOnlyForAllocatingLoops(t *testing.T) {
	src := mustGenerateC(t, `package main
import "gpu"
kernel func fill(i int, out gpu.Buffer[int]) {
    out[i] = i
}
func main() int {
    for let i int = 0; i < 5; i = i + 1 {
        let data gpu.Buffer[int] = gpu.alloc(1)
        for let j int = 0; j < 5; j = j + 1 {
            gpu.launch1d(fill, 1, data)
        }
    }
    return 0
}`)
	if count := strings.Count(src, "rt_gpu_scope trux_gpu_iteration;"); count != 1 {
		t.Fatalf("got %d iteration scopes, want one for the outer allocation", count)
	}
}

func TestGPUAffineLaunchGuards(t *testing.T) {
	src := mustGenerateC(t, `package main
import "gpu"

kernel func offset(i int, dst gpu.Buffer[int], base int) {
    dst[i + base] = i
}

kernel func strided(i int, dst gpu.Buffer[int], stride int) {
    dst[i * stride] = i
}

kernel func addPair(i int, a gpu.Buffer[int], b gpu.Buffer[int], out gpu.Buffer[int]) {
    out[i] = a[i] + b[i]
}

kernel func rows2d(row int, col int, dst gpu.Buffer[int], width int) {
    dst[row * width + col] = row
}

func runOffset(dst gpu.Buffer[int], base int) int {
    gpu.launch1d(offset, 4, dst, base)
    return 0
}

func runStrided(dst gpu.Buffer[int], stride int) int {
    gpu.launch1d(strided, 4, dst, stride)
    return 0
}

func runAddPair(a gpu.Buffer[int], out gpu.Buffer[int]) int {
    gpu.launch1d(addPair, 4, a, a, out)
    return 0
}

func runRows2d(dst gpu.Buffer[int], width int) int {
    gpu.launch2d(rows2d, 2, 2, dst, width)
    return 0
}

func main() int {
    let a gpu.Buffer[int] = gpu.alloc(8)
    let out gpu.Buffer[int] = gpu.alloc(8)
    runOffset(out, 0)
    runStrided(out, 2)
    runAddPair(a, out)
    runRows2d(out, 4)
    return 0
}`)
	offsetBody := generatedFunctionBody(t, src, "runOffset")
	if !strings.Contains(offsetBody, "trux_k_6_offset<false><<<") || strings.Contains(offsetBody, "rt_gpu_watch(") {
		t.Fatalf("single-buffer offset launch should use untracked fast path directly:\n%s", offsetBody)
	}
	stridedBody := generatedFunctionBody(t, src, "runStrided")
	if !strings.Contains(stridedBody, "(trux_v_6_stride) != 0") || !strings.Contains(stridedBody, "trux_k_7_strided<false><<<") {
		t.Fatalf("strided launch should guard stride != 0:\n%s", stridedBody)
	}
	addPairBody := generatedFunctionBody(t, src, "runAddPair")
	if strings.Contains(addPairBody, "rt_gpu_disjoint(trux_v_1_a, trux_v_1_a)") {
		t.Fatalf("read-only buffer aliases should not block fast path:\n%s", addPairBody)
	}
	if !strings.Contains(addPairBody, "rt_gpu_disjoint(trux_v_3_out, trux_v_1_a)") {
		t.Fatalf("writable buffer must still guard against read-only buffer alias:\n%s", addPairBody)
	}
	rowsBody := generatedFunctionBody(t, src, "runRows2d")
	if !strings.Contains(rowsBody, "rt_gpu_2d_independent(trux_v_5_width, 1, 2, 2)") {
		t.Fatalf("2D launch should guard stride with rt_gpu_2d_independent:\n%s", rowsBody)
	}
}

func TestGPURowGuards(t *testing.T) {
	src := mustGenerateC(t, `package main
import "gpu"
kernel func rows(i int, dst gpu.Buffer[int], src gpu.Buffer[int], width int) {
    for let j int = 0; j < width; j += 1 {
        dst[i * width + j] += src[i]
    }
}
func main() int {
    let a gpu.Buffer[int] = gpu.alloc(8)
    let b gpu.Buffer[int] = gpu.alloc(2)
    gpu.launch1d(rows, 2, a, b, 4)
    return 0
}`)
	body := generatedFunctionBody(t, src, "main")
	for _, guard := range []string{"rt_gpu_rows_fit(", "rt_gpu_disjoint(", "trux_k_4_rows<false><<<", "rt_gpu_watch(", "trux_k_4_rows<<<"} {
		if !strings.Contains(body, guard) {
			t.Fatalf("missing %s in %s", guard, body)
		}
	}
	if strings.Count(src, "rt_gpu_row_at<trux_track>(") != 2 || !strings.Contains(src, "rt_gpu_at<trux_track>(") {
		t.Fatal("expected two guarded row accesses and a separately checked input")
	}
}

func TestGPUAggregateEscape(t *testing.T) {
	src := mustGenerateC(t, `package main
import "gpu"
type Box struct { handle gpu.Buffer[int] }
type Envelope struct { box Box }
kernel func initData(i int,a gpu.Buffer[int]) { a[i]=i }
func wrap() Envelope {
	let data gpu.Buffer[int]=gpu.alloc(4)
	gpu.launch1d(initData,4,data)
	return Envelope{box: Box{handle: data}}
}
func keep(out *Envelope) int {
	for let i=0;i<2;i+=1 {
		let local=wrap()
		*out=local
	}
	return 0
}
func conditional(mut host []int) int {
	for let i=0;i<2;i+=1 {
		let local=wrap()
		if i==1 {gpu.to(local.box.handle,host)} else {gpu.free(local.box.handle)}
	}
	return 0
}
func publish(out *Envelope) int {
	for let i=0;i<2;i+=1 {
		let local=wrap()
		if i==1 {*out=local}
	}
	return 0
}
func copyOnly(box Envelope,mut host []int) int {
	for let i=0;i<2;i+=1 {
		let local=box
		gpu.to(local.box.handle,host)
	}
	return 0
}
func consume(mut host []int) int {
	for let i=0;i<2;i+=1 {
		let local=wrap()
		gpu.to(local.box.handle,host)
	}
	return 0
}
func main() int {
	let host=make([]int,4)
	let out=wrap()
	keep(&out)
	consume(host)
	return 0
}`)
	for _, name := range []string{"wrap", "keep", "consume", "copyOnly", "conditional", "publish"} {
		body := generatedFunctionBody(t, src, name)
		want := name == "consume" || name == "conditional"
		if strings.Contains(body, "trux_gpu_function(true)") != want || strings.Contains(body, "trux_gpu_iteration(true)") != want {
			t.Fatalf("wrong escape decision in %s: %s", name, body)
		}
	}
}
