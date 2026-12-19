package c

const rtTensorSource = `
#ifdef TRUX_RUNTIME_CUDA
template<typename T> static int64_t rt_tensor_rank(rt_gpu_buffer<T> b) {
    rt_gpu_validate(b);
    return b.rank ? b.rank : 1;
}

template<typename T> static int64_t rt_tensor_dim(rt_gpu_buffer<T> b, int64_t axis) {
    if (axis < 0 || axis >= rt_tensor_rank(b)) rt_runtime_fail("tensor axis out of range");
    return b.rank ? b.dims[axis] : (int64_t)b.len;
}

template<typename T, typename... D> static rt_gpu_buffer<T> rt_tensor_reshape(rt_gpu_buffer<T> b, D... dims) {
    b = rt_gpu_slice(b, 0, b.len);
    int64_t shape[] = {dims...};
    b.rank = sizeof...(dims);
    size_t length = 1;
    for (int i = 0; i < b.rank; i++) {
        if (shape[i] <= 0 || (uint64_t)shape[i] > b.len / length)
            rt_runtime_fail("invalid tensor shape");
        b.dims[i] = shape[i];
        length *= shape[i];
    }
    if (length != b.len) rt_runtime_fail("tensor shape does not match buffer length");
    return b;
}

template<typename T> static rt_gpu_buffer<T> rt_tensor_slice(rt_gpu_buffer<T> b, int64_t start, int64_t end) {
    int64_t rows = rt_tensor_dim(b, 0);
    if (start < 0 || start >= end || end > rows) rt_runtime_fail("tensor slice out of range");
    size_t stride = b.len / rows;
    auto out = rt_gpu_slice(b, start * stride, end * stride);
    out.rank = b.rank;
    out.dims[0] = end - start;
    return out;
}

template<typename T> __global__ void rt_tensor_sum_kernel(const T* a, const T* b, T* out, size_t n) {
    size_t i = (size_t)blockIdx.x * blockDim.x + threadIdx.x;
    if (i < n) out[i] = a[i] + b[i];
}

template<typename T> __global__ void rt_tensor_transpose_kernel(const T* a, T* out, size_t rows, size_t cols) {
    size_t i = (size_t)blockIdx.x * blockDim.x + threadIdx.x;
    if (i < rows * cols) out[(i % cols) * rows + i / cols] = a[i];
}

// Separate rounding of each product and addition matches the proof model.
__device__ static float rt_tensor_step(float a, float b, float c) {
    return __fadd_rn(__fmul_rn(a, b), c);
}
__device__ static double rt_tensor_step(double a, double b, double c) {
    return __dadd_rn(__dmul_rn(a, b), c);
}
template<typename T> __global__ void rt_tensor_product_kernel(
    const T* a, const T* b, T* out, size_t rows, size_t inner, size_t cols) {
    size_t i = (size_t)blockIdx.x * blockDim.x + threadIdx.x;
    if (i >= rows * cols) return;
    T sum = 0;
    for (size_t k = 0; k < inner; ++k)
        sum = rt_tensor_step(a[(i / cols) * inner + k], b[k * cols + i % cols], sum);
    out[i] = sum;
}

template<typename T> static rt_gpu_buffer<T> rt_tensor_add(rt_gpu_buffer<T> a, rt_gpu_buffer<T> b) {
    int rank = (int)rt_tensor_rank(a);
    if (rank != rt_tensor_rank(b)) rt_runtime_fail("tensor addition requires equal shapes");
    for (int i = 0; i < rank; ++i)
        if (rt_tensor_dim(a, i) != rt_tensor_dim(b, i)) rt_runtime_fail("tensor addition requires equal shapes");
    rt_gpu_order(a.id);
    rt_gpu_order(b.id);
    auto out = rt_gpu_alloc<T>(a.len);
    out.rank = rank;
    for (int i = 0; i < rank; ++i) out.dims[i] = rt_tensor_dim(a, i);
    if (out.len) {
        rt_tensor_sum_kernel<<<rt_gpu_launch_dim(out.len, 256), 256, 0, rt_gpu_launch_stream()>>>(a.data, b.data, out.data, out.len);
        rt_gpu_check_launch();
    }
    return out;
}

template<typename T> static rt_gpu_buffer<T> rt_tensor_transpose(rt_gpu_buffer<T> a) {
    if (rt_tensor_rank(a) != 2) rt_runtime_fail("transpose requires a matrix");
    rt_gpu_order(a.id);
    auto out = rt_gpu_alloc<T>(a.len);
    out.rank = 2;
    out.dims[0] = a.dims[1];
    out.dims[1] = a.dims[0];
    rt_tensor_transpose_kernel<<<rt_gpu_launch_dim(out.len, 256), 256, 0, rt_gpu_launch_stream()>>>(
        a.data, out.data, a.dims[0], a.dims[1]);
    rt_gpu_check_launch();
    return out;
}

template<typename T> static rt_gpu_buffer<T> rt_tensor_matmul(rt_gpu_buffer<T> a, rt_gpu_buffer<T> b) {
    if (rt_tensor_rank(a) != 2 || rt_tensor_rank(b) != 2 || a.dims[1] != b.dims[0])
        rt_runtime_fail("matrix product requires compatible shapes");
    if (a.dims[0] > INT64_MAX / b.dims[1]) rt_runtime_fail("matrix output length overflow");
    rt_gpu_order(a.id);
    rt_gpu_order(b.id);
    auto out = rt_gpu_alloc<T>(a.dims[0] * b.dims[1]);
    out.rank = 2;
    out.dims[0] = a.dims[0];
    out.dims[1] = b.dims[1];
    rt_tensor_product_kernel<<<rt_gpu_launch_dim(out.len, 256), 256, 0, rt_gpu_launch_stream()>>>(
        a.data, b.data, out.data, a.dims[0], a.dims[1], b.dims[1]);
    rt_gpu_check_launch();
    return out;
}
#endif
`
