package c

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestGPUDimRejectsOversizedAxis(t *testing.T) {
	model := txmFile(txmTensor("x", 2, []uint64{1}, make([]byte, 8)))
	compileAndRunRuntimeCExpectFailure(t, Source+cByteArray("model", model)+`
int main(void) {
    if (rt_txm_parse(model, sizeof(model)) != NULL) return 1;
    g_rt_txm.loaded = 1;
    return (int)rt_gpu_dim(`+cString("x")+`, INT64_C(4294967296));
}
`, "model tensor axis is out of range")
}

func TestGPUWorkerWorkspaces(t *testing.T) {
	if runtime.GOOS != "linux" || exec.Command("nvidia-smi").Run() != nil {
		t.Skip("requires a Linux CUDA worker")
	}
	compiler := os.Getenv("NVCC")
	if compiler == "" {
		compiler = "nvcc"
	}
	if _, err := exec.LookPath(compiler); err != nil {
		t.Skipf("CUDA compiler %q not found", compiler)
	}

	source := "#define TRUX_RUNTIME_CUDA 1\n" + Source + `
__global__ void update(double* inout, double* out) {
    out[0] = inout[0] * 2;
    inout[0] += 1;
}

int main(int argc, char** argv) {
    rt_string a = {(const uint8_t*)"a", 1};
    rt_string b = {(const uint8_t*)"b", 1};
    if (argc > 1 && strcmp(argv[1], "overflow") == 0) {
        rt_gpu_workspace_int(a, INT64_C(2305843009213693953));
        return 1;
    }
    if (argc > 1 && strcmp(argv[1], "recycled") == 0) {
        rt_gpu_scope scope;
        auto first = rt_gpu_alloc_int(64);
        auto stale = rt_gpu_slice(first, 1, 2);
        rt_gpu_free(first);
        auto next = rt_gpu_alloc_int(64);
        if (first.data != next.data || first.id == next.id) return 14;
        rt_gpu_validate(stale);
        return 15;
    }
    if (argc == 1) {
        rt_gpu_scope scope;
        auto data = rt_gpu_alloc_int(64);
        rt_gpu_watch(data);
        auto tracking = rt_gpu_arg(data, true).access;
        rt_cuda_check(cudaMemset(tracking, 1, 512), "dirty tracking");
        rt_gpu_end_watches();
        rt_gpu_watch(data);
        auto reused = rt_gpu_arg(data, true).access;
        if (reused != tracking) return 16;
        rt_gpu_access word;
        rt_cuda_check(cudaMemcpy(&word, reused, sizeof(word), cudaMemcpyDeviceToHost), "inspect tracking");
        if (word) return 17;
        rt_gpu_end_watches();
        rt_gpu_buffer_int blocks[20];
        for (auto& block : blocks) block = rt_gpu_alloc_int(262144);
        for (auto& block : blocks) rt_gpu_free(block);
        if (rt_gpu_buffers.retained != rt_gpu_pool::limit || rt_gpu_buffers.count != 8) return 18;
        rt_gpu_useStream("other");
        auto fresh = rt_gpu_alloc_int(262144);
        if (rt_gpu_buffers.count != 8) return 19;
        rt_gpu_free(fresh);
    }
    if (rt_gpu_buffers.retained || rt_gpu_tracking.retained) return 20;
    // Repeated top-level calls must release streams, events, pinned
    // staging, and all allocations. No explicit wait orders these views.
    if (argc == 1) for (int round = 0; round < 4; ++round) {
        {
            rt_gpu_scope scope;
            auto data = rt_gpu_alloc_float(2);
            auto part = rt_gpu_slice(data, 1, 2);
            auto out = rt_gpu_alloc_float(1);
            rt_gpu_useStream("input");
            double input[2] = {1, 2};
            rt_gpu_copy_to_device_float({input, 2}, data);
            input[1] = 42;
            rt_gpu_useStream("compute");
            rt_gpu_record("first");
            update<<<1, 1, 0, rt_gpu_launch_stream()>>>(rt_gpu_arg(part, true).data, rt_gpu_arg(out, true).data);
            rt_gpu_record("last");
            rt_gpu_useStream("");
            rt_gpu_copy_to_host_float(data, {input, 2});
            if (input[0] != 1 || input[1] != 3) return 10;
            if (rt_gpu_elapsedMicros("first", "last") < 0) return 11;
            rt_gpu_useStream("input");
            if (rt_gpu_sum(out) != 4) return 12;
            rt_gpu_record("last");
            rt_gpu_wait("last");
        }
        if (!rt_gpu_live.empty() || !rt_gpu_streams.empty() || !rt_gpu_events.empty() ||
            rt_gpu_selected || rt_gpu_fence) return 13;
    }
    rt_gpu_workspace_float(a, 1);
    rt_gpu_workspace_float(b, 1);
    rt_gpu_worker_init();
    if (argc > 1) {
        auto alias = rt_gpu_borrow_float(a);
        rt_gpu_submit_signal();
        rt_gpu_sync();
        if (strcmp(argv[1], "stale") == 0) {
            rt_gpu_clear_busy();
            rt_gpu_ready(a);
        } else if (strcmp(argv[1], "unused") == 0) {
            rt_gpu_ready(b);
        } else if (strcmp(argv[1], "borrow") == 0) {
            rt_gpu_borrow_float(a);
        } else {
            rt_gpu_arg(alias, true);
        }
        return 1;
    }
    rt_gpu_buffer_float inout = rt_gpu_borrow_float(a);
    rt_gpu_buffer_float out = rt_gpu_borrow_float(b);
    double value = 3;
    rt_gpu_copy_to_device_float({&value, 1}, inout);
    update<<<1, 1, 0, rt_gpu_launch_stream()>>>(rt_gpu_arg(inout, true).data, rt_gpu_arg(out, true).data);
    rt_gpu_arg(inout, false); // A later read must not hide an earlier write.
    if (!rt_gpu_needs_download(rt_gpu_ws_by_device(inout.data))) return 6;
    rt_gpu_submit_signal();
    rt_gpu_sync();
    if (rt_gpu_ready(a).data[0] != 4) return 2;
    if (rt_gpu_ready(b).data[0] != 6) return 3;

    // Reuse the same pinned mirror before the first upload completes.
    rt_gpu_clear_busy();
    inout = rt_gpu_borrow_float(a);
    out = rt_gpu_borrow_float(b);
    value = 5;
    rt_gpu_copy_to_device_float({&value, 1}, inout);
    update<<<1, 1, 0, rt_gpu_launch_stream()>>>(rt_gpu_arg(inout, true).data, rt_gpu_arg(out, true).data);
    value = 7;
    rt_gpu_copy_to_device_float({&value, 1}, inout);
    rt_gpu_submit_signal();
    rt_gpu_sync();
    if (rt_gpu_ready(a).data[0] != 7) return 4;
    if (rt_gpu_ready(b).data[0] != 10) return 5;

    rt_gpu_clear_busy();
    inout = rt_gpu_borrow_float(a);
    value = 9;
    rt_gpu_copy_to_device_float({&value, 1}, inout);
    rt_gpu_arg(inout, false);
    if (rt_gpu_needs_download(rt_gpu_ws_by_device(inout.data))) return 7;
    rt_gpu_submit_signal();
    rt_gpu_sync();
    if (rt_gpu_ready(a).data[0] != 9) return 8;
    return 0;
}
`
	dir := t.TempDir()
	path, exe := filepath.Join(dir, "worker.cu"), filepath.Join(dir, "worker")
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(compiler, path, "-o", exe).CombinedOutput(); err != nil {
		t.Fatalf("compile worker: %v\n%s", err, out)
	}
	for mode, want := range map[string]string{
		"recycled": "GPU buffer already freed",
		"overflow": "allocation size overflow",
		"stale":    "gpu.ready requires a completed request",
		"unused":   "gpu.ready requires a completed request",
		"borrow":   "cannot borrow a GPU workspace after gpu.finish",
		"alias":    "cannot use a GPU buffer after gpu.finish",
	} {
		if out, err := exec.Command(exe, mode).CombinedOutput(); err == nil || !strings.Contains(string(out), want) {
			t.Errorf("%s: %v\n%s", mode, err, out)
		}
	}
	if out, err := exec.Command(exe).CombinedOutput(); err != nil {
		t.Errorf("mixed workspace outputs: %v\n%s", err, out)
	}
}

func TestGPULaunchDimensions(t *testing.T) {
	compileAndRunRuntimeC(t, Source+`
int main(void) {
    if (rt_gpu_launch_dim(256, 256) != 1) return 1;
    if (rt_gpu_launch_dim(257, 256) != 2) return 2;
    if (rt_gpu_launch_dim(INT64_C(4294967297), 16) != 268435457) return 3;
    return 0;
}
`)
	compileAndRunRuntimeCExpectFailure(t, Source+`
int main(void) {
    rt_gpu_launch_dim(INT64_MAX, 256);
    return 0;
}
`, "gpu launch dimension too large")
	compileAndRunRuntimeCExpectFailure(t, Source+`
int main(void) {
    rt_gpu_launch_dim(-1, 1);
    return 0;
}
`, "gpu launch dimension must be positive")
}
