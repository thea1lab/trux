package c

const rtGPUSource = `#ifdef TRUX_RUNTIME_CUDA
// Buffer copies retain the allocation ID. Reuse of a CUDA address must
// never revive an alias after free. ID zero denotes a runtime-owned buffer.
template<typename T> struct rt_gpu_buffer {
    T* data;
    size_t len;
    uint64_t id;
};
typedef rt_gpu_buffer<int64_t> rt_gpu_buffer_int;
typedef rt_gpu_buffer<int32_t> rt_gpu_buffer_int32;
typedef rt_gpu_buffer<uint8_t> rt_gpu_buffer_uint8;
typedef rt_gpu_buffer<uint32_t> rt_gpu_buffer_uint32;
typedef rt_gpu_buffer<double> rt_gpu_buffer_float;
typedef rt_gpu_buffer<float> rt_gpu_buffer_float32;
struct rt_gpu_scope;
struct rt_gpu_allocation {
    void* data;
    rt_gpu_scope* owner;
};
static thread_local rt_gpu_scope* rt_gpu_current;
static thread_local std::unordered_map<uint64_t, rt_gpu_allocation> rt_gpu_live;
static thread_local uint64_t rt_gpu_id;
static thread_local int g_rt_gpu_job_busy;

template<typename T> static void rt_gpu_validate(rt_gpu_buffer<T> buffer) {
    if (buffer.id == 0) {
        if (buffer.data == NULL) rt_runtime_fail("uninitialized GPU buffer");
        if (g_rt_gpu_job_busy) rt_runtime_fail("cannot use a GPU buffer after gpu.finish");
        return;
    }
    auto it = rt_gpu_live.find(buffer.id);
    if (it == rt_gpu_live.end() || it->second.data != buffer.data)
        rt_runtime_fail("GPU buffer already freed");
}

static RT_UNUSED void rt_cuda_check(cudaError_t err, const char* operation) {
    if (err != cudaSuccess) {
        fprintf(stderr, "trux runtime error: CUDA %s failed: %s\n", operation, cudaGetErrorString(err));
        exit(1);
    }
}

typedef struct {
    char name[RT_TXM_MAX_NAME];
    uint32_t name_len;
    int is_float;
    uint64_t count;
    void* device;
    void* pinned;
    int borrowed;
    int copied_h2d;
    bool full_upload;
    bool read_input;
    bool written;
} rt_gpu_ws_slot;

static __thread rt_gpu_ws_slot g_rt_gpu_ws[RT_GPU_MAX_WORKSPACES];
static __thread int g_rt_gpu_ws_ready;
static __thread cudaStream_t g_rt_gpu_stream;
static __thread int g_rt_gpu_stream_ready;
static __thread cudaEvent_t g_rt_gpu_event;
static __thread int g_rt_gpu_event_ready;
static __thread int g_rt_gpu_fd;
static __thread int g_rt_gpu_fd_ready;
static rt_gpu_ws_decl g_rt_gpu_ws_decl[RT_GPU_MAX_WORKSPACES];
static int g_rt_gpu_ws_decl_count;

static RT_UNUSED rt_gpu_ws_slot* rt_gpu_ws_by_device(void* pointer) {
    if (!g_rt_gpu_ws_ready || pointer == NULL) return NULL;
    for (int i = 0; i < g_rt_gpu_ws_decl_count; i++) {
        if (g_rt_gpu_ws[i].device == pointer) return &g_rt_gpu_ws[i];
    }
    return NULL;
}

static RT_UNUSED cudaStream_t rt_gpu_launch_stream(void) {
    if (g_rt_gpu_stream_ready) return g_rt_gpu_stream;
    return 0;
}

// Handles stay trivially copyable in arena storage. Only the owner releases
// the allocation, even when a different alias was explicitly freed.
struct rt_gpu_scope {
    rt_gpu_scope* parent = rt_gpu_current;
    rt_gpu_scope* root = parent ? parent->root : this;
    std::unordered_set<uint64_t> ids;

    rt_gpu_scope() { rt_gpu_current = this; }
    ~rt_gpu_scope();

    // Move only from a nested scope. A borrowed argument stays with its caller.
    template<typename T> void retain(rt_gpu_buffer<T> buffer) {
        auto it = rt_gpu_live.find(buffer.id);
        if (it == rt_gpu_live.end() || it->second.owner == this) return;
        for (auto scope = rt_gpu_current; scope != this; scope = scope->parent) {
            if (it->second.owner == scope) {
                scope->ids.erase(buffer.id);
                ids.insert(buffer.id);
                it->second.owner = this;
                return;
            }
        }
    }

    template<typename T> void keep(rt_gpu_buffer<T> buffer) {
        if (parent) parent->retain(buffer);
    }
};

static void rt_gpu_release(uint64_t id) {
    auto it = rt_gpu_live.find(id);
    if (it->second.data) rt_cuda_check(cudaFree(it->second.data), "free");
    if (it->second.owner) it->second.owner->ids.erase(id);
    rt_gpu_live.erase(it);
}

rt_gpu_scope::~rt_gpu_scope() {
    while (!ids.empty()) rt_gpu_release(*ids.begin());
    rt_gpu_current = parent;
}

// Aggregate storage can outlive its writer through pointers or collections.
// Keep such buffers until the outermost host call returns.
template<typename T> static rt_gpu_buffer<T> rt_gpu_store(rt_gpu_buffer<T> buffer) {
    rt_gpu_current->root->retain(buffer);
    return buffer;
}

template<typename T> static rt_gpu_buffer<T> rt_gpu_alloc(int64_t count) {
    size_t len = rt_checked_count(count, "gpu buffer length");
    T* data = NULL;
    if (len) rt_cuda_check(cudaMalloc((void**)&data, rt_checked_bytes(len, sizeof(T))), "alloc");
    if (++rt_gpu_id == 0) rt_runtime_fail("GPU allocation ID overflow");
    rt_gpu_live.emplace(rt_gpu_id, rt_gpu_allocation{data, rt_gpu_current});
    if (rt_gpu_current) rt_gpu_current->ids.insert(rt_gpu_id);
    return {data, len, rt_gpu_id};
}

static RT_UNUSED rt_gpu_buffer_int rt_gpu_alloc_int(int64_t count) {
    return rt_gpu_alloc<int64_t>(count);
}

static RT_UNUSED rt_gpu_buffer_int32 rt_gpu_alloc_int32(int64_t count) {
    return rt_gpu_alloc<int32_t>(count);
}

static RT_UNUSED rt_gpu_buffer_uint8 rt_gpu_alloc_uint8(int64_t count) {
    return rt_gpu_alloc<uint8_t>(count);
}

static RT_UNUSED rt_gpu_buffer_uint32 rt_gpu_alloc_uint32(int64_t count) {
    return rt_gpu_alloc<uint32_t>(count);
}

static RT_UNUSED rt_gpu_buffer_float rt_gpu_alloc_float(int64_t count) {
    return rt_gpu_alloc<double>(count);
}

static RT_UNUSED rt_gpu_buffer_float32 rt_gpu_alloc_float32(int64_t count) {
    return rt_gpu_alloc<float>(count);
}

// Optimized kernels trap on a bad access. Debug launches also collect the
// first failing thread's source position and wait for its stream at launch.
#ifdef TRUX_GPU_DEBUG
struct rt_gpu_fault {
    int failed;
    int line;
    int64_t index;
    size_t len;
    char file[256];
};
static thread_local rt_gpu_fault* rt_gpu_debug_fault;
#endif

// One word per writable element, shared by all views of the same allocation.
// Prepare every writer before constructing any kernel argument: a read-only
// parameter may alias an output, regardless of argument evaluation order.
typedef unsigned long long rt_gpu_access;
static thread_local std::unordered_map<void*, rt_gpu_access*> rt_gpu_watches;

static RT_UNUSED bool rt_gpu_i64_try_add(int64_t a, int64_t b, int64_t* out) {
    if ((b > 0 && a > INT64_MAX - b) || (b < 0 && a < INT64_MIN - b)) {
        return false;
    }
    *out = a + b;
    return true;
}

static RT_UNUSED bool rt_gpu_i64_try_mul(int64_t a, int64_t b, int64_t* out) {
    if (a == 0 || b == 0) {
        *out = 0;
        return true;
    }
    if ((a == -1 && b == INT64_MIN) || (b == -1 && a == INT64_MIN)) {
        return false;
    }
    if (a > 0) {
        if (b > 0) {
            if (a > INT64_MAX / b) return false;
        } else if (b < INT64_MIN / a) {
            return false;
        }
    } else {
        if (b > 0) {
            if (a < INT64_MIN / b) return false;
        } else if (a < INT64_MAX / b) {
            return false;
        }
    }
    *out = a * b;
    return true;
}

static RT_UNUSED bool rt_gpu_stride_fits(int64_t major, int64_t minor, int64_t minor_dim) {
    if (minor_dim <= 1) {
        return major != 0;
    }
    if (minor == 0 || major == 0) {
        return false;
    }
    uint64_t abs_major = major < 0 ? (uint64_t)(-(major + 1)) + 1u : (uint64_t)major;
    uint64_t abs_minor = minor < 0 ? (uint64_t)(-(minor + 1)) + 1u : (uint64_t)minor;
    return abs_major / abs_minor >= (uint64_t)minor_dim;
}

static RT_UNUSED bool rt_gpu_2d_independent(int64_t row_stride, int64_t col_stride, int64_t dim_y, int64_t dim_x) {
    if (dim_y <= 0 || dim_x <= 0) {
        return true;
    }
    if (dim_y == 1) {
        return dim_x == 1 || col_stride != 0;
    }
    if (dim_x == 1) {
        return row_stride != 0;
    }
    return rt_gpu_stride_fits(row_stride, col_stride, dim_x) ||
           rt_gpu_stride_fits(col_stride, row_stride, dim_y);
}

#if CUDART_VERSION >= 11020
static bool rt_gpu_async_alloc_supported(void) {
    static thread_local int supported = -1;
    if (supported < 0) {
        int device;
        rt_cuda_check(cudaGetDevice(&device), "device");
        rt_cuda_check(cudaDeviceGetAttribute(&supported, cudaDevAttrMemoryPoolsSupported, device), "memory pools");
    }
    return supported != 0;
}
#endif

template<typename T> static void rt_gpu_watch(rt_gpu_buffer<T> buffer) {
    rt_gpu_validate(buffer);
    if (!buffer.id && !rt_gpu_ws_by_device(buffer.data)) rt_runtime_fail("cannot write a mounted GPU tensor");
    if (!buffer.len || rt_gpu_watches.count(buffer.data)) return;
    size_t bytes = rt_checked_bytes(buffer.len, sizeof(rt_gpu_access));
    rt_gpu_access* access = NULL;
#if CUDART_VERSION >= 11020
    if (rt_gpu_async_alloc_supported())
        rt_cuda_check(cudaMallocAsync((void**)&access, bytes, rt_gpu_launch_stream()), "race tracking allocation");
    else
#endif
        rt_cuda_check(cudaMalloc((void**)&access, bytes), "race tracking allocation");
    rt_cuda_check(cudaMemsetAsync(access, 0, bytes, rt_gpu_launch_stream()), "race tracking init");
    rt_gpu_watches.emplace(buffer.data, access);
}

static void rt_gpu_end_watches(void) {
    for (auto& entry : rt_gpu_watches) {
#if CUDART_VERSION >= 11020
        if (rt_gpu_async_alloc_supported())
            rt_cuda_check(cudaFreeAsync(entry.second, rt_gpu_launch_stream()), "race tracking release");
        else
#endif
            rt_cuda_check(cudaFree(entry.second), "race tracking release");
    }
    rt_gpu_watches.clear();
}

// Zero means untouched. A single reader may upgrade to a writer. Once
// multiple threads have read an element, no thread can write it this launch.
static __device__ __forceinline__ bool rt_gpu_claim(rt_gpu_access* cell, bool write, bool atomic) {
    // No ordinary lane can claim all bits. An atomic claim is compatible
    // only with other atomic operations, including through aliases.
    if (atomic) {
        rt_gpu_access old = atomicCAS(cell, 0ULL, ~0ULL);
        return old == 0 || old == ~0ULL;
    }
    const rt_gpu_access writer = 1ULL << 63;
    const rt_gpu_access shared = writer - 1;
    rt_gpu_access block = ((rt_gpu_access)blockIdx.z * gridDim.y + blockIdx.y) * gridDim.x + blockIdx.x;
    unsigned size = blockDim.x * blockDim.y * blockDim.z;
    unsigned lane = (threadIdx.z * blockDim.y + threadIdx.y) * blockDim.x + threadIdx.x;
    if (block > (shared - size - 1) / size) asm volatile("trap;");
    rt_gpu_access me = block * size + lane + 1;
    rt_gpu_access claim = me | (write ? writer : 0);
    rt_gpu_access old = atomicCAS(cell, 0ULL, claim);
    if (old == 0 || old == claim || old == (me | writer)) return true;
    if (write) return old == me && atomicCAS(cell, me, claim) == me;
    if (old & writer) return false;
    if (old == shared) return true;
    // Another reader may already have shared the word, or its original
    // reader may have upgraded to a writer while we were checking.
    return !(atomicCAS(cell, old, shared) & writer);
}

template<typename T, size_t N> __device__ static T& rt_gpu_shared_at(T (&data)[N], int64_t index) {
    if ((uint64_t)index >= N) asm("trap;");
    return data[index];
}

template<typename T> struct rt_gpu_view {
    T* data;
    size_t len;
    rt_gpu_access* access;
#ifdef TRUX_GPU_DEBUG
    rt_gpu_fault* fault;
#endif
};

template<typename T> static rt_gpu_view<T> rt_gpu_arg(rt_gpu_buffer<T> buffer, bool writes) {
    rt_gpu_validate(buffer);
    if (!buffer.id) {
        rt_gpu_ws_slot* slot = rt_gpu_ws_by_device(buffer.data);
        if (slot) {
            if (writes) slot->written = true;
            else slot->read_input = true;
        } else if (writes) {
            rt_runtime_fail("cannot write a mounted GPU tensor");
        }
    }
    auto watch = rt_gpu_watches.find(buffer.data);
    rt_gpu_access* access = watch == rt_gpu_watches.end() ? NULL : watch->second;
#ifdef TRUX_GPU_DEBUG
    if (!rt_gpu_debug_fault) {
        rt_cuda_check(cudaMalloc((void**)&rt_gpu_debug_fault, sizeof(rt_gpu_fault)), "debug allocation");
        rt_cuda_check(cudaMemsetAsync(rt_gpu_debug_fault, 0, sizeof(rt_gpu_fault), rt_gpu_launch_stream()), "debug init");
    }
    return {buffer.data, buffer.len, access, rt_gpu_debug_fault};
#else
    return {buffer.data, buffer.len, access};
#endif
}

template<bool track, typename T> static __device__ __forceinline__ T& rt_gpu_at(
    rt_gpu_view<T> buffer, int64_t index, const char* file, int line, bool write, bool atomic = false) {
    bool outside = (uint64_t)index >= buffer.len;
    if (outside || (track && buffer.access && !rt_gpu_claim(buffer.access + index, write, atomic))) {
#ifdef TRUX_GPU_DEBUG
        rt_gpu_fault* fault = buffer.fault;
        if (atomicCAS(&fault->failed, 0, outside ? 1 : 2) == 0) {
            fault->index = index;
            fault->len = buffer.len;
            fault->line = line;
            for (int i = 0; i < 255 && file[i]; i++) fault->file[i] = file[i];
        }
        asm volatile("exit;");
#else
        asm volatile("trap;");
#endif
    }
    return buffer.data[index];
}

static RT_UNUSED void rt_gpu_check_launch(void) {
    rt_cuda_check(cudaGetLastError(), "launch");
    rt_gpu_end_watches();
#ifdef TRUX_GPU_DEBUG
    rt_gpu_fault fault = {};
    if (rt_gpu_debug_fault)
        rt_cuda_check(cudaMemcpyAsync(&fault, rt_gpu_debug_fault, sizeof(fault), cudaMemcpyDeviceToHost, rt_gpu_launch_stream()), "debug read");
    rt_cuda_check(cudaStreamSynchronize(rt_gpu_launch_stream()), "debug sync");
    if (fault.failed == 2) {
        fprintf(stderr, "trux runtime error: GPU data race at index %" PRId64 " at %s:%d\n",
                fault.index, fault.file, fault.line);
        exit(1);
    }
    if (fault.failed) {
        fprintf(stderr, "trux runtime error: GPU index %" PRId64 " out of bounds for length %zu at %s:%d\n",
                fault.index, fault.len, fault.file, fault.line);
        exit(1);
    }
#endif
}

static RT_UNUSED void rt_gpu_upload(const void* host, void* device, size_t bytes) {
    if (bytes == 0) return;
    if (!g_rt_gpu_stream_ready) {
        rt_cuda_check(cudaMemcpy(device, host, bytes, cudaMemcpyHostToDevice), "copyToDevice");
        return;
    }
    rt_gpu_ws_slot* slot = rt_gpu_ws_by_device(device);
    if (slot != NULL) {
        // The previous upload may still be reading this worker's pinned mirror.
        if (slot->copied_h2d) rt_cuda_check(cudaStreamSynchronize(g_rt_gpu_stream), "copyToDevice");
        slot->copied_h2d = 1;
        slot->full_upload = bytes == slot->count * sizeof(double);
        memmove(slot->pinned, host, bytes);
        rt_cuda_check(cudaMemcpyAsync(device, slot->pinned, bytes, cudaMemcpyHostToDevice, g_rt_gpu_stream), "copyToDevice");
        return;
    }
    // Worker streams are nonblocking and do not wait for default-stream copies.
    rt_cuda_check(cudaMemcpyAsync(device, host, bytes, cudaMemcpyHostToDevice, g_rt_gpu_stream), "copyToDevice");
    rt_cuda_check(cudaStreamSynchronize(g_rt_gpu_stream), "copyToDevice");
}

static RT_UNUSED void rt_gpu_copy_to_device_int(rt_slice_int host, rt_gpu_buffer_int device) {
    rt_gpu_validate(device);
    if (host.len > device.len) rt_runtime_fail("gpu copyToDevice host slice is larger than device buffer");
    if (!device.id && !rt_gpu_ws_by_device(device.data)) rt_runtime_fail("cannot write a mounted GPU tensor");
    rt_gpu_upload(host.data, device.data, host.len * sizeof(int64_t));
}

static RT_UNUSED void rt_gpu_copy_to_device_int32(rt_slice_int32 host, rt_gpu_buffer_int32 device) {
    rt_gpu_validate(device);
    if (host.len > device.len) rt_runtime_fail("gpu copyToDevice host slice is larger than device buffer");
    if (!device.id && !rt_gpu_ws_by_device(device.data)) rt_runtime_fail("cannot write a mounted GPU tensor");
    rt_gpu_upload(host.data, device.data, host.len * sizeof(int32_t));
}

static RT_UNUSED void rt_gpu_copy_to_device_uint8(rt_slice_uint8 host, rt_gpu_buffer_uint8 device) {
    rt_gpu_validate(device);
    if (host.len > device.len) rt_runtime_fail("gpu copyToDevice host slice is larger than device buffer");
    if (!device.id && !rt_gpu_ws_by_device(device.data)) rt_runtime_fail("cannot write a mounted GPU tensor");
    rt_gpu_upload(host.data, device.data, host.len * sizeof(uint8_t));
}

static RT_UNUSED void rt_gpu_copy_to_device_uint32(rt_slice_uint32 host, rt_gpu_buffer_uint32 device) {
    rt_gpu_validate(device);
    if (host.len > device.len) rt_runtime_fail("gpu copyToDevice host slice is larger than device buffer");
    if (!device.id && !rt_gpu_ws_by_device(device.data)) rt_runtime_fail("cannot write a mounted GPU tensor");
    rt_gpu_upload(host.data, device.data, host.len * sizeof(uint32_t));
}

static RT_UNUSED void rt_gpu_copy_to_device_float(rt_slice_float host, rt_gpu_buffer_float device) {
    rt_gpu_validate(device);
    if (host.len > device.len) rt_runtime_fail("gpu copyToDevice host slice is larger than device buffer");
    if (!device.id && !rt_gpu_ws_by_device(device.data)) rt_runtime_fail("cannot write a mounted GPU tensor");
    rt_gpu_upload(host.data, device.data, host.len * sizeof(double));
}

static RT_UNUSED void rt_gpu_copy_to_device_float32(rt_slice_float32 host, rt_gpu_buffer_float32 device) {
    rt_gpu_validate(device);
    if (host.len > device.len) rt_runtime_fail("gpu copyToDevice host slice is larger than device buffer");
    if (!device.id && !rt_gpu_ws_by_device(device.data)) rt_runtime_fail("cannot write a mounted GPU tensor");
    rt_gpu_upload(host.data, device.data, host.len * sizeof(float));
}

static RT_UNUSED void rt_gpu_copy_to_host_int(rt_gpu_buffer_int device, rt_slice_int host) {
    rt_gpu_validate(device);
    if (host.len > device.len) rt_runtime_fail("gpu copyToHost host slice is larger than device buffer");
    if (!host.len) return;
    if (g_rt_gpu_stream_ready) {
        size_t bytes = host.len * sizeof(int64_t);
        rt_gpu_ws_slot* slot = rt_gpu_ws_by_device(device.data);
        if (slot != NULL && slot->pinned != NULL) {
            rt_cuda_check(cudaMemcpyAsync(slot->pinned, device.data, bytes, cudaMemcpyDeviceToHost, g_rt_gpu_stream), "copyToHost");
            rt_cuda_check(cudaStreamSynchronize(g_rt_gpu_stream), "copyToHost");
            memcpy(host.data, slot->pinned, bytes);
            return;
        }
        rt_cuda_check(cudaMemcpyAsync(host.data, device.data, bytes, cudaMemcpyDeviceToHost, g_rt_gpu_stream), "copyToHost");
        rt_cuda_check(cudaStreamSynchronize(g_rt_gpu_stream), "copyToHost");
        return;
    }
    rt_cuda_check(cudaMemcpy(host.data, device.data, host.len * sizeof(int64_t), cudaMemcpyDeviceToHost), "copyToHost");
}

static RT_UNUSED void rt_gpu_copy_to_host_int32(rt_gpu_buffer_int32 device, rt_slice_int32 host) {
    rt_gpu_validate(device);
    if (host.len > device.len) rt_runtime_fail("gpu copyToHost host slice is larger than device buffer");
    if (!host.len) return;
    if (g_rt_gpu_stream_ready) {
        size_t bytes = host.len * sizeof(int32_t);
        rt_gpu_ws_slot* slot = rt_gpu_ws_by_device(device.data);
        if (slot != NULL && slot->pinned != NULL) {
            rt_cuda_check(cudaMemcpyAsync(slot->pinned, device.data, bytes, cudaMemcpyDeviceToHost, g_rt_gpu_stream), "copyToHost");
            rt_cuda_check(cudaStreamSynchronize(g_rt_gpu_stream), "copyToHost");
            memcpy(host.data, slot->pinned, bytes);
            return;
        }
        rt_cuda_check(cudaMemcpyAsync(host.data, device.data, bytes, cudaMemcpyDeviceToHost, g_rt_gpu_stream), "copyToHost");
        rt_cuda_check(cudaStreamSynchronize(g_rt_gpu_stream), "copyToHost");
        return;
    }
    rt_cuda_check(cudaMemcpy(host.data, device.data, host.len * sizeof(int32_t), cudaMemcpyDeviceToHost), "copyToHost");
}

static RT_UNUSED void rt_gpu_copy_to_host_uint8(rt_gpu_buffer_uint8 device, rt_slice_uint8 host) {
    rt_gpu_validate(device);
    if (host.len > device.len) rt_runtime_fail("gpu copyToHost host slice is larger than device buffer");
    if (!host.len) return;
    if (g_rt_gpu_stream_ready) {
        size_t bytes = host.len * sizeof(uint8_t);
        rt_gpu_ws_slot* slot = rt_gpu_ws_by_device(device.data);
        if (slot != NULL && slot->pinned != NULL) {
            rt_cuda_check(cudaMemcpyAsync(slot->pinned, device.data, bytes, cudaMemcpyDeviceToHost, g_rt_gpu_stream), "copyToHost");
            rt_cuda_check(cudaStreamSynchronize(g_rt_gpu_stream), "copyToHost");
            memcpy(host.data, slot->pinned, bytes);
            return;
        }
        rt_cuda_check(cudaMemcpyAsync(host.data, device.data, bytes, cudaMemcpyDeviceToHost, g_rt_gpu_stream), "copyToHost");
        rt_cuda_check(cudaStreamSynchronize(g_rt_gpu_stream), "copyToHost");
        return;
    }
    rt_cuda_check(cudaMemcpy(host.data, device.data, host.len * sizeof(uint8_t), cudaMemcpyDeviceToHost), "copyToHost");
}

static RT_UNUSED void rt_gpu_copy_to_host_uint32(rt_gpu_buffer_uint32 device, rt_slice_uint32 host) {
    rt_gpu_validate(device);
    if (host.len > device.len) rt_runtime_fail("gpu copyToHost host slice is larger than device buffer");
    if (!host.len) return;
    if (g_rt_gpu_stream_ready) {
        size_t bytes = host.len * sizeof(uint32_t);
        rt_gpu_ws_slot* slot = rt_gpu_ws_by_device(device.data);
        if (slot != NULL && slot->pinned != NULL) {
            rt_cuda_check(cudaMemcpyAsync(slot->pinned, device.data, bytes, cudaMemcpyDeviceToHost, g_rt_gpu_stream), "copyToHost");
            rt_cuda_check(cudaStreamSynchronize(g_rt_gpu_stream), "copyToHost");
            memcpy(host.data, slot->pinned, bytes);
            return;
        }
        rt_cuda_check(cudaMemcpyAsync(host.data, device.data, bytes, cudaMemcpyDeviceToHost, g_rt_gpu_stream), "copyToHost");
        rt_cuda_check(cudaStreamSynchronize(g_rt_gpu_stream), "copyToHost");
        return;
    }
    rt_cuda_check(cudaMemcpy(host.data, device.data, host.len * sizeof(uint32_t), cudaMemcpyDeviceToHost), "copyToHost");
}

static RT_UNUSED void rt_gpu_copy_to_host_float(rt_gpu_buffer_float device, rt_slice_float host) {
    rt_gpu_validate(device);
    if (host.len > device.len) rt_runtime_fail("gpu copyToHost host slice is larger than device buffer");
    if (!host.len) return;
    if (g_rt_gpu_stream_ready) {
        size_t bytes = host.len * sizeof(double);
        rt_gpu_ws_slot* slot = rt_gpu_ws_by_device(device.data);
        if (slot != NULL && slot->pinned != NULL) {
            rt_cuda_check(cudaMemcpyAsync(slot->pinned, device.data, bytes, cudaMemcpyDeviceToHost, g_rt_gpu_stream), "copyToHost");
            rt_cuda_check(cudaStreamSynchronize(g_rt_gpu_stream), "copyToHost");
            memcpy(host.data, slot->pinned, bytes);
            return;
        }
        rt_cuda_check(cudaMemcpyAsync(host.data, device.data, bytes, cudaMemcpyDeviceToHost, g_rt_gpu_stream), "copyToHost");
        rt_cuda_check(cudaStreamSynchronize(g_rt_gpu_stream), "copyToHost");
        return;
    }
    rt_cuda_check(cudaMemcpy(host.data, device.data, host.len * sizeof(double), cudaMemcpyDeviceToHost), "copyToHost");
}

static RT_UNUSED void rt_gpu_copy_to_host_float32(rt_gpu_buffer_float32 device, rt_slice_float32 host) {
    rt_gpu_validate(device);
    if (host.len > device.len) rt_runtime_fail("gpu copyToHost host slice is larger than device buffer");
    if (!host.len) return;
    if (g_rt_gpu_stream_ready) {
        size_t bytes = host.len * sizeof(float);
        rt_gpu_ws_slot* slot = rt_gpu_ws_by_device(device.data);
        if (slot != NULL && slot->pinned != NULL) {
            rt_cuda_check(cudaMemcpyAsync(slot->pinned, device.data, bytes, cudaMemcpyDeviceToHost, g_rt_gpu_stream), "copyToHost");
            rt_cuda_check(cudaStreamSynchronize(g_rt_gpu_stream), "copyToHost");
            memcpy(host.data, slot->pinned, bytes);
            return;
        }
        rt_cuda_check(cudaMemcpyAsync(host.data, device.data, bytes, cudaMemcpyDeviceToHost, g_rt_gpu_stream), "copyToHost");
        rt_cuda_check(cudaStreamSynchronize(g_rt_gpu_stream), "copyToHost");
        return;
    }
    rt_cuda_check(cudaMemcpy(host.data, device.data, host.len * sizeof(float), cudaMemcpyDeviceToHost), "copyToHost");
}

template<typename T> static void rt_gpu_free(rt_gpu_buffer<T> buffer) {
    rt_gpu_validate(buffer);
    if (!buffer.id) rt_runtime_fail("gpu.free cannot free a mounted tensor or workspace");
    rt_gpu_release(buffer.id);
}

static RT_UNUSED void rt_gpu_free_int(rt_gpu_buffer_int buffer) { rt_gpu_free(buffer); }
static RT_UNUSED void rt_gpu_free_int32(rt_gpu_buffer_int32 buffer) { rt_gpu_free(buffer); }
static RT_UNUSED void rt_gpu_free_uint8(rt_gpu_buffer_uint8 buffer) { rt_gpu_free(buffer); }
static RT_UNUSED void rt_gpu_free_uint32(rt_gpu_buffer_uint32 buffer) { rt_gpu_free(buffer); }
static RT_UNUSED void rt_gpu_free_float(rt_gpu_buffer_float buffer) { rt_gpu_free(buffer); }
static RT_UNUSED void rt_gpu_free_float32(rt_gpu_buffer_float32 buffer) { rt_gpu_free(buffer); }

static RT_UNUSED void rt_gpu_sync(void) {
    if (g_rt_gpu_stream_ready) {
        rt_cuda_check(cudaStreamSynchronize(g_rt_gpu_stream), "sync");
        return;
    }
    rt_cuda_check(cudaDeviceSynchronize(), "sync");
}

static RT_UNUSED void rt_gpu_upload_all(void) {
    rt_cuda_check(cudaSetDevice(0), "setDevice");
    for (uint32_t i = 0; i < g_rt_txm.count; i++) {
        rt_txm_tensor* tensor = &g_rt_txm.tensors[i];
        size_t elem = tensor->dtype == RT_TXM_DTYPE_FLOAT ? sizeof(double) : sizeof(int64_t);
        size_t bytes = (size_t)tensor->count * elem;
        void* device = NULL;
        rt_cuda_check(cudaMalloc(&device, bytes), "alloc");
        rt_cuda_check(cudaMemcpy(device, tensor->host, bytes, cudaMemcpyHostToDevice), "copyToDevice");
        tensor->device = device;
    }
    g_rt_txm.loaded = 1;
}

static RT_UNUSED bool rt_gpu_stage_model(rt_string path) {
    if (g_rt_txm.loaded) return false;
    rt_arena arena;
    rt_arena_init(&arena);
    trux_tuple_string_error file = rt_read_file(&arena, path);
    bool ok = file.f1 == NULL && rt_txm_parse(file.f0.data, file.f0.len) == NULL;
    rt_arena_deinit(&arena);
    if (!ok) rt_txm_reset();
    return ok;
}

static RT_UNUSED bool rt_gpu_publish_model(bool valid) {
    if (!valid) {
        rt_txm_reset();
        return false;
    }
    rt_gpu_upload_all();
    return true;
}

static RT_UNUSED void rt_gpu_mount(rt_string path) {
    if (g_rt_txm.loaded) rt_runtime_fail("gpu.mount can only be called once");
    rt_arena arena;
    rt_arena_init(&arena);
    trux_tuple_string_error file = rt_read_file(&arena, path);
    if (file.f1 != NULL) {
        rt_arena_deinit(&arena);
        rt_runtime_fail("failed to read model file");
    }
    const char* err = rt_txm_parse(file.f0.data, file.f0.len);
    rt_arena_deinit(&arena);
    if (err != NULL) rt_runtime_fail(err);
    rt_gpu_upload_all();
}

static RT_UNUSED rt_gpu_buffer_float rt_gpu_floats(rt_string name) {
    if (!g_rt_txm.loaded) rt_runtime_fail("gpu.mount has not been called");
    rt_txm_tensor* tensor = rt_txm_find(name);
    if (tensor == NULL || tensor->dtype != RT_TXM_DTYPE_FLOAT || tensor->device == NULL) {
        rt_runtime_fail("gpu.floats expects a mounted float tensor");
    }
    return RT_LIT(rt_gpu_buffer_float, (double*)tensor->device, (size_t)tensor->count, 0);
}

static RT_UNUSED rt_gpu_buffer_int rt_gpu_ints(rt_string name) {
    if (!g_rt_txm.loaded) rt_runtime_fail("gpu.mount has not been called");
    rt_txm_tensor* tensor = rt_txm_find(name);
    if (tensor == NULL || tensor->dtype != RT_TXM_DTYPE_INT || tensor->device == NULL) {
        rt_runtime_fail("gpu.ints expects a mounted int tensor");
    }
    return RT_LIT(rt_gpu_buffer_int, (int64_t*)tensor->device, (size_t)tensor->count, 0);
}

static RT_UNUSED void rt_gpu_alloc_workspace_slot(int index) {
    rt_gpu_ws_decl* decl = &g_rt_gpu_ws_decl[index];
    size_t elem = decl->is_float ? sizeof(double) : sizeof(int64_t);
    size_t bytes = rt_checked_bytes((size_t)decl->count, elem);
    void* device = NULL;
    void* pinned = NULL;
    rt_cuda_check(cudaMalloc(&device, bytes), "workspace");
    rt_cuda_check(cudaHostAlloc(&pinned, bytes, cudaHostAllocPortable), "workspace");
    memset(pinned, 0, bytes);
    g_rt_gpu_ws[index].name_len = decl->name_len;
    memcpy(g_rt_gpu_ws[index].name, decl->name, decl->name_len);
    g_rt_gpu_ws[index].is_float = decl->is_float;
    g_rt_gpu_ws[index].count = decl->count;
    g_rt_gpu_ws[index].device = device;
    g_rt_gpu_ws[index].pinned = pinned;
}

static RT_UNUSED void rt_gpu_workspace_declare(rt_string name, int64_t count, int is_float) {
    if (g_rt_gpu_workers_started) rt_runtime_fail("gpu.workspace must run before http.listen");
    if (name.len == 0 || name.len > RT_TXM_MAX_NAME) rt_runtime_fail("gpu.workspace name has a bad length");
    if (count <= 0) rt_runtime_fail("gpu.workspace length must be positive");
    for (int i = 0; i < g_rt_gpu_ws_decl_count; i++) {
        if (g_rt_gpu_ws_decl[i].name_len == name.len && memcmp(g_rt_gpu_ws_decl[i].name, name.data, name.len) == 0) {
            rt_runtime_fail("gpu.workspace name is already declared");
        }
    }
    if (g_rt_gpu_ws_decl_count >= RT_GPU_MAX_WORKSPACES) rt_runtime_fail("too many GPU workspaces");
    int index = g_rt_gpu_ws_decl_count++;
    g_rt_gpu_ws_decl[index].name_len = (uint32_t)name.len;
    memcpy(g_rt_gpu_ws_decl[index].name, name.data, name.len);
    g_rt_gpu_ws_decl[index].is_float = is_float;
    g_rt_gpu_ws_decl[index].count = (uint64_t)count;
    rt_cuda_check(cudaSetDevice(0), "setDevice");
    rt_gpu_alloc_workspace_slot(index);
    g_rt_gpu_ws_ready = 1;
}

static RT_UNUSED void rt_gpu_workspace_float(rt_string name, int64_t count) {
    rt_gpu_workspace_declare(name, count, 1);
}

static RT_UNUSED void rt_gpu_workspace_int(rt_string name, int64_t count) {
    rt_gpu_workspace_declare(name, count, 0);
}

static RT_UNUSED rt_gpu_ws_slot* rt_gpu_ws_by_name(rt_string name, int is_float) {
    if (!g_rt_gpu_ws_ready) rt_runtime_fail("gpu.workspace has not been called on this thread");
    for (int i = 0; i < g_rt_gpu_ws_decl_count; i++) {
        rt_gpu_ws_slot* slot = &g_rt_gpu_ws[i];
        if (slot->name_len == name.len && name.len > 0 && memcmp(slot->name, name.data, name.len) == 0) {
            if (slot->is_float != is_float) rt_runtime_fail("GPU workspace has a different element type");
            return slot;
        }
    }
    rt_runtime_fail("unknown GPU workspace");
    return NULL;
}

static RT_UNUSED rt_gpu_buffer_float rt_gpu_borrow_float(rt_string name) {
    rt_gpu_ws_slot* slot = rt_gpu_ws_by_name(name, 1);
    if (g_rt_gpu_job_busy) rt_runtime_fail("cannot borrow a GPU workspace after gpu.finish");
    slot->borrowed = 1;
    return RT_LIT(rt_gpu_buffer_float, (double*)slot->device, (size_t)slot->count, 0);
}

static RT_UNUSED rt_gpu_buffer_int rt_gpu_borrow_int(rt_string name) {
    rt_gpu_ws_slot* slot = rt_gpu_ws_by_name(name, 0);
    if (g_rt_gpu_job_busy) rt_runtime_fail("cannot borrow a GPU workspace after gpu.finish");
    slot->borrowed = 1;
    return RT_LIT(rt_gpu_buffer_int, (int64_t*)slot->device, (size_t)slot->count, 0);
}

static RT_UNUSED rt_slice_float rt_gpu_ready(rt_string name) {
    rt_gpu_ws_slot* slot = rt_gpu_ws_by_name(name, 1);
    if (!g_rt_gpu_job_busy || !slot->borrowed || cudaEventQuery(g_rt_gpu_event) != cudaSuccess)
        rt_runtime_fail("gpu.ready requires a completed request that borrowed this workspace");
    return RT_LIT(rt_slice_float, (double*)slot->pinned, (size_t)slot->count);
}

#if defined(__linux__)
#include <sys/eventfd.h>
#if defined(__cplusplus)
extern "C"
#endif
void trux_rt_gpu_host_signal(void* user) {
    int fd = (int)(intptr_t)user;
    if (fd < 0) return;
    uint64_t one = 1;
    ssize_t wrote = write(fd, &one, sizeof(one));
    (void)wrote;
}
#else
static void trux_rt_gpu_host_signal(void* user) { (void)user; }
#endif

static RT_UNUSED void rt_gpu_worker_init(void) {
#if defined(__linux__)
    rt_cuda_check(cudaSetDevice(0), "setDevice");
    if (!g_rt_gpu_stream_ready) {
        rt_cuda_check(cudaStreamCreateWithFlags(&g_rt_gpu_stream, cudaStreamNonBlocking), "stream");
        g_rt_gpu_stream_ready = 1;
    }
    if (!g_rt_gpu_event_ready) {
        rt_cuda_check(cudaEventCreateWithFlags(&g_rt_gpu_event, cudaEventDisableTiming), "event");
        g_rt_gpu_event_ready = 1;
    }
    if (!g_rt_gpu_fd_ready) {
        g_rt_gpu_fd = eventfd(0, EFD_NONBLOCK | EFD_CLOEXEC);
        if (g_rt_gpu_fd < 0) rt_runtime_fail("eventfd failed");
        g_rt_gpu_fd_ready = 1;
    }
    for (int i = 0; i < g_rt_gpu_ws_decl_count; i++) {
        if (g_rt_gpu_ws[i].device == NULL) rt_gpu_alloc_workspace_slot(i);
    }
    g_rt_gpu_ws_ready = g_rt_gpu_ws_decl_count > 0;
#else
    rt_runtime_fail("the HTTP GPU worker requires Linux");
#endif
}

static RT_UNUSED int rt_gpu_event_fd(void) { return g_rt_gpu_fd_ready ? g_rt_gpu_fd : -1; }

static RT_UNUSED int rt_gpu_busy(void) { return g_rt_gpu_job_busy; }

static RT_UNUSED void rt_gpu_clear_busy(void) {
    g_rt_gpu_job_busy = 0;
    for (int i = 0; i < g_rt_gpu_ws_decl_count; i++) {
        g_rt_gpu_ws[i].borrowed = 0;
        g_rt_gpu_ws[i].copied_h2d = 0;
        g_rt_gpu_ws[i].full_upload = false;
        g_rt_gpu_ws[i].written = false;
        g_rt_gpu_ws[i].read_input = false;
    }
}

static RT_UNUSED void rt_gpu_drain_eventfd(void) {
#if defined(__linux__)
    if (!g_rt_gpu_fd_ready) return;
    uint64_t value = 0;
    while (read(g_rt_gpu_fd, &value, sizeof(value)) > 0) {
    }
#else
    return;
#endif
}

static bool rt_gpu_needs_download(const rt_gpu_ws_slot* slot) {
    // All aliases share this slot. Even one writer invalidates the mirror.
    return slot->is_float && slot->borrowed &&
           !(slot->full_upload && slot->read_input && !slot->written);
}

static RT_UNUSED void rt_gpu_submit_signal(void) {
    if (!g_rt_gpu_stream_ready || rt_gpu_event_fd() < 0) rt_runtime_fail("gpu.finish requires an HTTP worker");
    if (g_rt_gpu_job_busy) rt_runtime_fail("a GPU request is already in flight on this worker");
    // A kernel may modify an uploaded workspace in place alongside other outputs.
    for (int i = 0; i < g_rt_gpu_ws_decl_count; i++) {
        rt_gpu_ws_slot* slot = &g_rt_gpu_ws[i];
        if (slot->device == NULL || slot->pinned == NULL) continue;
        if (!rt_gpu_needs_download(slot)) continue;
        size_t bytes = (size_t)slot->count * sizeof(double);
        rt_cuda_check(cudaMemcpyAsync(slot->pinned, slot->device, bytes, cudaMemcpyDeviceToHost, g_rt_gpu_stream), "ready");
    }
    int fd = rt_gpu_event_fd();
    if (fd < 0) rt_runtime_fail("gpu.finish requires an HTTP worker");
    if (g_rt_gpu_event_ready) {
        rt_cuda_check(cudaEventRecord(g_rt_gpu_event, g_rt_gpu_stream), "event");
    }
    rt_cuda_check(cudaLaunchHostFunc(g_rt_gpu_stream, trux_rt_gpu_host_signal, (void*)(intptr_t)fd), "finish");
    g_rt_gpu_job_busy = 1;
}

static RT_UNUSED int rt_gpu_query_job(void) {
    if (!g_rt_gpu_stream_ready) return 0;
    cudaError_t err = g_rt_gpu_event_ready ? cudaEventQuery(g_rt_gpu_event) : cudaStreamQuery(g_rt_gpu_stream);
    if (err == cudaErrorNotReady) return 0;
    if (err != cudaSuccess) {
        cudaGetLastError();
        return 1;
    }
    return 2;
}

static RT_UNUSED void rt_gpu_reset_stream(void) {
    if (g_rt_gpu_stream_ready) {
        cudaStreamDestroy(g_rt_gpu_stream);
        cudaGetLastError();
        rt_cuda_check(cudaStreamCreateWithFlags(&g_rt_gpu_stream, cudaStreamNonBlocking), "stream");
    }
    if (g_rt_gpu_event_ready) {
        cudaEventDestroy(g_rt_gpu_event);
        cudaGetLastError();
        rt_cuda_check(cudaEventCreateWithFlags(&g_rt_gpu_event, cudaEventDisableTiming), "event");
    }
    rt_gpu_clear_busy();
}
#else
static RT_UNUSED void rt_gpu_worker_init(void) {}
static RT_UNUSED int rt_gpu_event_fd(void) { return -1; }
static RT_UNUSED int rt_gpu_busy(void) { return 0; }
static RT_UNUSED void rt_gpu_clear_busy(void) {}
static RT_UNUSED void rt_gpu_drain_eventfd(void) {}
static RT_UNUSED void rt_gpu_submit_signal(void) { rt_runtime_fail("gpu.finish requires a CUDA build"); }
static RT_UNUSED int rt_gpu_query_job(void) { return 0; }
static RT_UNUSED void rt_gpu_reset_stream(void) {}
#endif

`
