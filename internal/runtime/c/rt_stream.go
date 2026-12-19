package c

const rtStreamSource = `
struct rt_gpu_queue {
    cudaStream_t stream;
    void* staging;
    size_t capacity;
};

struct rt_gpu_stamp {
    cudaEvent_t event;
    cudaStream_t stream;
    uint64_t sequence;
};

static thread_local std::unordered_map<std::string, rt_gpu_queue> rt_gpu_streams;
static thread_local std::unordered_map<std::string, rt_gpu_stamp> rt_gpu_events;
static thread_local rt_gpu_queue* rt_gpu_selected;
static thread_local uint64_t rt_gpu_sequence;

static RT_UNUSED cudaStream_t rt_gpu_launch_stream(void) {
    if (g_rt_gpu_stream_ready) return g_rt_gpu_stream;
    return rt_gpu_selected ? rt_gpu_selected->stream : 0;
}

static void rt_gpu_user_stream(void) {
    if (g_rt_gpu_stream_ready) rt_runtime_fail("named CUDA streams and events are unavailable on HTTP workers");
}

static RT_UNUSED void rt_gpu_useStream(const char* name) {
    rt_gpu_user_stream();
    if (!*name) { rt_gpu_selected = NULL; return; }
    rt_gpu_queue& q = rt_gpu_streams[name];
    if (!q.stream) rt_cuda_check(cudaStreamCreateWithFlags(&q.stream, cudaStreamNonBlocking), "create stream");
    rt_gpu_selected = &q;
}

static RT_UNUSED void rt_gpu_record(const char* name) {
    rt_gpu_user_stream();
    rt_gpu_stamp& stamp = rt_gpu_events[name];
    if (!stamp.event) rt_cuda_check(cudaEventCreate(&stamp.event), "create event");
    stamp.stream = rt_gpu_launch_stream();
    if (++rt_gpu_sequence == 0) rt_runtime_fail("GPU event sequence overflow");
    stamp.sequence = rt_gpu_sequence;
    rt_cuda_check(cudaEventRecord(stamp.event, stamp.stream), "record event");
}

static rt_gpu_stamp rt_gpu_find_event(const char* name) {
    rt_gpu_user_stream();
    auto it = rt_gpu_events.find(name);
    if (it == rt_gpu_events.end()) rt_runtime_fail("GPU event has not been recorded");
    return it->second;
}

static RT_UNUSED void rt_gpu_wait(const char* name) {
    rt_cuda_check(cudaStreamWaitEvent(rt_gpu_launch_stream(), rt_gpu_find_event(name).event, 0), "wait for event");
}

static RT_UNUSED int64_t rt_gpu_elapsedMicros(const char* first, const char* second) {
    auto start = rt_gpu_find_event(first);
    auto end = rt_gpu_find_event(second);
    if (start.stream != end.stream || start.sequence > end.sequence)
        rt_runtime_fail("GPU timing requires ordered events on the same stream");
    rt_cuda_check(cudaEventSynchronize(end.event), "synchronize timer");
    float ms;
    rt_cuda_check(cudaEventElapsedTime(&ms, start.event, end.event), "elapsed time");
    double us = (double)ms * 1000;
    if (!(us >= 0 && us < (double)INT64_MAX)) rt_runtime_fail("GPU elapsed time out of range");
    return (int64_t)us;
}

// Independent allocations may run concurrently. Order all uses of the
// same allocation across stream switches, including aliases and views.
// A wait captures the record at enqueue time, so one fence is enough.
static thread_local cudaEvent_t rt_gpu_fence;
static void rt_gpu_order(uint64_t id) {
    if (!id || rt_gpu_streams.empty() || g_rt_gpu_stream_ready) return;
    auto& previous = rt_gpu_live.at(id).last;
    cudaStream_t current = rt_gpu_launch_stream();
    if (previous == current) return;
    if (!rt_gpu_fence) rt_cuda_check(cudaEventCreateWithFlags(&rt_gpu_fence, cudaEventDisableTiming), "dependency event");
    rt_cuda_check(cudaEventRecord(rt_gpu_fence, previous), "record dependency");
    rt_cuda_check(cudaStreamWaitEvent(current, rt_gpu_fence, 0), "wait for dependency");
    previous = current;
}

static void rt_gpu_stage_upload(void* device, const void* source, size_t bytes) {
    auto& q = *rt_gpu_selected;
    // The caller may overwrite the slice as soon as this call returns.
    // Keep at most one pinned copy per stream and bound its capacity.
    if (bytes > 16u * 1024 * 1024) {
        rt_cuda_check(cudaMemcpyAsync(device, source, bytes, cudaMemcpyHostToDevice, q.stream), "large upload");
        rt_cuda_check(cudaStreamSynchronize(q.stream), "large upload sync");
        return;
    }
    if (q.staging) rt_cuda_check(cudaStreamSynchronize(q.stream), "reuse upload storage");
    if (bytes > q.capacity) {
        if (q.staging) rt_cuda_check(cudaFreeHost(q.staging), "release upload storage");
        rt_cuda_check(cudaMallocHost(&q.staging, bytes), "upload storage");
        q.capacity = bytes;
    }
    memcpy(q.staging, source, bytes);
    rt_cuda_check(cudaMemcpyAsync(device, q.staging, bytes, cudaMemcpyHostToDevice, q.stream), "upload");
}

static void rt_gpu_close_streams(void) {
    rt_gpu_selected = NULL;
    for (auto& entry : rt_gpu_streams) {
        auto& q = entry.second;
        rt_cuda_check(cudaStreamSynchronize(q.stream), "stream cleanup");
        if (q.staging) rt_cuda_check(cudaFreeHost(q.staging), "release upload storage");
        rt_cuda_check(cudaStreamDestroy(q.stream), "destroy stream");
    }
    for (auto& entry : rt_gpu_events)
        rt_cuda_check(cudaEventDestroy(entry.second.event), "destroy event");
    if (rt_gpu_fence) rt_cuda_check(cudaEventDestroy(rt_gpu_fence), "destroy dependency");
    rt_gpu_fence = NULL;
    rt_gpu_events.clear();
    rt_gpu_streams.clear();
}
`
