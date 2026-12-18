// Compare two downloads with a single result download on the same worker.
// Both runs use the same kernel. Only the input's write classification varies.
#define TRUX_RUNTIME_CUDA 1
#include "trux_runtime.h"
#include <chrono>
#include <vector>

constexpr int count = 131072;
__global__ void increment(rt_gpu_view<double> src, rt_gpu_view<double> dst) {
    int i = blockIdx.x * blockDim.x + threadIdx.x;
    dst.data[i] = src.data[i] + 1;
}

int main() {
    rt_string input = {(const uint8_t*)"in", 2};
    rt_string output = {(const uint8_t*)"out", 3};
    rt_gpu_workspace_float(input, count);
    rt_gpu_workspace_float(output, count);
    rt_gpu_worker_init();
    std::vector<double> values(count, 1);
    using clock = std::chrono::steady_clock;
    int64_t nanos[2] = {};
    constexpr int repeats = 100;
    for (int i = -10; i < 2 * repeats; i++) {
        bool write = i % 2 == 0;
        auto src = rt_gpu_borrow_float(input);
        auto dst = rt_gpu_borrow_float(output);
        values[0] = i;
        rt_gpu_copy_to_device_float({values.data(), count}, src);
        increment<<<count/256, 256, 0, rt_gpu_launch_stream()>>>(rt_gpu_arg(src, write), rt_gpu_arg(dst, true));
        rt_gpu_check_launch();
        rt_gpu_sync();
        auto start = clock::now();
        rt_gpu_submit_signal();
        rt_gpu_sync();
        auto elapsed = clock::now() - start;
        if (i >= 0) nanos[write] += std::chrono::duration_cast<std::chrono::nanoseconds>(elapsed).count();
        rt_gpu_drain_eventfd();
        if (rt_gpu_ready(input).data[0] != i || rt_gpu_ready(output).data[0] != i + 1) return 1;
        rt_gpu_clear_busy();
    }
    printf("%" PRId64 " %" PRId64 "\n", nanos[1]/repeats, nanos[0]/repeats);
}
