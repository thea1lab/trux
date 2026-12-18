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
