package c

const rtPoolSource = `
// An address is reusable only on its last stream. Stream order protects
// work still in flight. Pool entries never carry language allocation IDs.
struct rt_gpu_block {
    void* data;
    size_t bytes;
    cudaStream_t stream;
};

struct rt_gpu_pool {
    static constexpr size_t limit = 16 * 1024 * 1024;
    static constexpr int slots = 16;
    rt_gpu_block blocks[slots];
    size_t retained;
    int count;

    void* take(size_t bytes, cudaStream_t stream) {
        if (g_rt_gpu_stream_ready || !rt_gpu_current) return NULL;
        for (int i = count - 1; i >= 0; --i) {
            if (blocks[i].bytes == bytes && blocks[i].stream == stream) {
                void* p = blocks[i].data;
                blocks[i] = blocks[--count];
                retained -= bytes;
                return p;
            }
        }
        return NULL;
    }

    bool put(rt_gpu_block block) {
        if (g_rt_gpu_stream_ready || !rt_gpu_current || count == slots ||
            !block.data || block.bytes > limit - retained) return false;
        blocks[count++] = block;
        retained += block.bytes;
        return true;
    }

    void clear() {
        while (count) {
            auto block = blocks[--count];
            rt_cuda_check(cudaFree(block.data), "release cached allocation");
        }
        retained = 0;
    }
};
static thread_local rt_gpu_pool rt_gpu_buffers;
static thread_local rt_gpu_pool rt_gpu_tracking;

static void rt_gpu_trim(void) {
    rt_gpu_buffers.clear();
    rt_gpu_tracking.clear();
}

static void* rt_gpu_acquire(rt_gpu_pool& pool, size_t bytes) {
    void* data = pool.take(bytes, rt_gpu_launch_stream());
    if (data) return data;
    cudaError_t err = cudaMalloc(&data, bytes);
    if (err == cudaErrorMemoryAllocation && (rt_gpu_buffers.count || rt_gpu_tracking.count)) {
        cudaGetLastError();
        rt_gpu_trim();
        err = cudaMalloc(&data, bytes);
    }
    rt_cuda_check(err, "alloc");
    return data;
}
`
