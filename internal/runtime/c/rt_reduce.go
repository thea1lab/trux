package c

const rtReduceSource = `
#ifdef TRUX_RUNTIME_CUDA
// Preserve the original index through every pass, including ties across
// blocks. Inactive lanes participate in all barriers with an invalid index.
template<typename T> struct rt_gpu_candidate { T value; int64_t index; };

__device__ static int64_t rt_gpu_plus(int64_t a, int64_t b) { return rt_add_i64_device(a, b); }
__device__ static int32_t rt_gpu_plus(int32_t a, int32_t b) { return rt_add_i32_device(a, b); }
__device__ static uint8_t rt_gpu_plus(uint8_t a, uint8_t b) { return rt_add_u8_device(a, b); }
__device__ static uint32_t rt_gpu_plus(uint32_t a, uint32_t b) { return rt_add_u32_device(a, b); }
__device__ static float rt_gpu_plus(float a, float b) { return a + b; }
__device__ static double rt_gpu_plus(double a, double b) { return a + b; }

template<typename T, bool sum> __device__ static rt_gpu_candidate<T>
rt_gpu_combine(rt_gpu_candidate<T> a, rt_gpu_candidate<T> b) {
    if (a.index < 0) return b;
    if (b.index < 0) return a;
    if (sum) {
        a.value = rt_gpu_plus(a.value, b.value);
        return a;
    }
    // NaNs outrank numbers. Both NaNs and equal numbers use the first index.
    if ((a.value != a.value) != (b.value != b.value)) return a.value != a.value ? a : b;
    if (a.value > b.value) return a;
    if (b.value > a.value) return b;
    return a.index < b.index ? a : b;
}

template<typename T, bool sum> __global__ void rt_gpu_reduce_pass(
    const T* input, const rt_gpu_candidate<T>* partial, size_t count, rt_gpu_candidate<T>* output) {
    __shared__ rt_gpu_candidate<T> lanes[256];
    unsigned lane = threadIdx.x;
    size_t i = (size_t)blockIdx.x * 256 + lane;
    rt_gpu_candidate<T> item = {T(0), -1};
    if (i < count) {
        if (partial) item = partial[i];
        else { item.value = input[i]; item.index = (int64_t)i; }
    }
    lanes[lane] = item;
    __syncthreads();
    for (unsigned step = 128; step; step >>= 1) {
        if (lane < step) lanes[lane] = rt_gpu_combine<T, sum>(lanes[lane], lanes[lane + step]);
        __syncthreads();
    }
    if (lane == 0) output[blockIdx.x] = lanes[0];
}

template<typename T, bool sum> static rt_gpu_candidate<T> rt_gpu_reduce(rt_gpu_buffer<T> buffer) {
    rt_gpu_validate(buffer);
    rt_gpu_order(buffer.id);
    if (!buffer.len) {
        if (!sum) rt_runtime_fail("GPU maximum requires a nonempty buffer");
        return {T(0), -1};
    }
    using candidate = rt_gpu_candidate<T>;
    size_t count = buffer.len;
    size_t blocks = (count + 255) / 256;
    if (blocks > INT32_MAX) rt_runtime_fail("GPU reduction exceeds grid limit");
    // Ping-pong between disjoint ranges. Only the second pass needs the
    // smaller range. All subsequent passes fit into the same two ranges.
    size_t extra = blocks > 1 ? (blocks + 255) / 256 : 0;
    candidate* scratch = NULL;
    rt_cuda_check(cudaMalloc((void**)&scratch, rt_checked_bytes(blocks + extra, sizeof(candidate))), "reduce alloc");
    cudaStream_t stream = rt_gpu_launch_stream();
    candidate* src = NULL;
    candidate* dst = scratch;
    candidate* other = scratch + blocks;
    for (;;) {
        rt_gpu_reduce_pass<T, sum><<<(unsigned)blocks, 256, 0, stream>>>(buffer.data, src, count, dst);
        rt_cuda_check(cudaGetLastError(), "reduce launch");
        if (blocks == 1) break;
        src = dst;
        dst = dst == scratch ? other : scratch;
        count = blocks;
        blocks = (count + 255) / 256;
    }
    candidate result;
    rt_cuda_check(cudaMemcpyAsync(&result, dst, sizeof(result), cudaMemcpyDeviceToHost, stream), "reduce download");
    rt_cuda_check(cudaStreamSynchronize(stream), "reduce sync");
    rt_cuda_check(cudaFree(scratch), "reduce free");
    return result;
}

template<typename T> static T rt_gpu_sum(rt_gpu_buffer<T> b) { return rt_gpu_reduce<T, true>(b).value; }
template<typename T> static T rt_gpu_max(rt_gpu_buffer<T> b) { return rt_gpu_reduce<T, false>(b).value; }
template<typename T> static int64_t rt_gpu_argmax(rt_gpu_buffer<T> b) { return rt_gpu_reduce<T, false>(b).index; }
#endif
`
