template<typename T, typename Slice> static void rt_gpu_copy_to_host(rt_gpu_buffer<T> device, Slice host) {
    rt_gpu_validate(device);
    if (host.len > device.len) rt_runtime_fail("gpu copyToHost host slice is larger than device buffer");
    if (!host.len) return;
    size_t bytes = host.len * sizeof(T);
    if (g_rt_gpu_stream_ready) {
        rt_gpu_ws_slot* slot = rt_gpu_ws_by_device(device.base());
        T* target = slot && slot->pinned ? (T*)slot->pinned + device.offset : host.data;
        rt_cuda_check(cudaMemcpyAsync(target, device.data, bytes, cudaMemcpyDeviceToHost, g_rt_gpu_stream), "copyToHost");
        rt_cuda_check(cudaStreamSynchronize(g_rt_gpu_stream), "copyToHost");
        if (target != host.data) memmove(host.data, target, bytes);
        return;
    }
    rt_cuda_check(cudaMemcpy(host.data, device.data, bytes, cudaMemcpyDeviceToHost), "copyToHost");
}
