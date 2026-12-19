// Measure the runtime operations used by a batch of repeated launches.
// Include the final sync in each sample so queued work counts.
#define TRUX_RUNTIME_CUDA 1
#include "trux_runtime.h"
#include <chrono>

int main() {
    rt_gpu_scope scope;
    constexpr size_t elements = 8192;
    constexpr int runs = 2000;
    auto data = rt_gpu_alloc_int(elements);
    for (int track = 0; track < 2; ++track) {
        using clock = std::chrono::steady_clock;
        auto start = clock::now();
        for (int i = -100; i < runs; ++i) {
            if (!i) {
                rt_gpu_sync();
                start = clock::now();
            }
            if (track) {
                rt_gpu_watch(data);
                rt_gpu_end_watches();
            } else {
                auto tmp = rt_gpu_alloc_int(elements);
                rt_gpu_free(tmp);
            }
        }
        rt_gpu_sync();
        auto elapsed = std::chrono::duration_cast<std::chrono::nanoseconds>(clock::now() - start);
        printf("%" PRId64 "%c", (int64_t)elapsed.count() / runs, track ? '\n' : ' ');
    }
}
