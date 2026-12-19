package c

const rtAtomicSource = `
#ifdef TRUX_RUNTIME_CUDA
// CAS is used for the load as well as the update. A failed CAS returns
// the next value to check, including the language's checked-add semantics.
template<typename T> struct rt_gpu_word;
template<> struct rt_gpu_word<int64_t> { using type = unsigned long long; };
template<> struct rt_gpu_word<int32_t> { using type = unsigned int; };
template<> struct rt_gpu_word<uint32_t> { using type = unsigned int; };

template<int op, typename T> __device__ static void rt_gpu_atomic(
    rt_gpu_view<T> buffer, int64_t index, T value, const char* file, int line) {
    T& cell = rt_gpu_at<true>(buffer, index, file, line, true, true);
    using word = typename rt_gpu_word<T>::type;
    word* address = reinterpret_cast<word*>(&cell);
    word bits = atomicCAS(address, word(0), word(0));
    for (;;) {
        T old = (T)bits;
        T next = op == 0 ? rt_gpu_plus(old, value)
               : op == 1 ? (value < old ? value : old)
                         : (value > old ? value : old);
        word seen = atomicCAS(address, bits, (word)next);
        if (seen == bits) return;
        bits = seen;
    }
}
#endif
`
