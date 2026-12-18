static RT_UNUSED void rt_gpu_sync(void) {
    if (g_rt_gpu_stream_ready) {
        rt_cuda_check(cudaStreamSynchronize(g_rt_gpu_stream), "sync");
        return;
    }
    rt_cuda_check(cudaDeviceSynchronize(), "sync");
}
