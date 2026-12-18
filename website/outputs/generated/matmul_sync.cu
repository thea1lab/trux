if ((trux_v_1_n) == (trux_v_1_n) && (void*)trux_v_2_dB.data != (void*)trux_v_2_dA.data && (void*)trux_v_4_dOut.data != (void*)trux_v_2_dA.data && (void*)trux_v_4_dOut.data != (void*)trux_v_2_dB.data) {
    trux_k_12_matmulKernel<false><<<dim3(rt_gpu_launch_dim(trux_v_1_n, 16), rt_gpu_launch_dim(trux_v_1_n, 16), 1u), dim3(16u, 16u, 1u), 0, rt_gpu_launch_stream()>>>(trux_v_1_n, trux_v_1_n, rt_gpu_arg(trux_v_2_dA, false), rt_gpu_arg(trux_v_2_dB, false), rt_gpu_arg(trux_v_4_dOut, true), trux_v_1_n);
} else {
    rt_gpu_watch(trux_v_4_dOut);
    trux_k_12_matmulKernel<<<dim3(rt_gpu_launch_dim(trux_v_1_n, 16), rt_gpu_launch_dim(trux_v_1_n, 16), 1u), dim3(16u, 16u, 1u), 0, rt_gpu_launch_stream()>>>(trux_v_1_n, trux_v_1_n, rt_gpu_arg(trux_v_2_dA, false), rt_gpu_arg(trux_v_2_dB, false), rt_gpu_arg(trux_v_4_dOut, true), trux_v_1_n);
}
rt_gpu_check_launch();
#line 112 "gpu_matrix_multiply.tx"
rt_gpu_sync();
#line 113 "gpu_matrix_multiply.tx"
rt_gpu_copy_to_host_int(trux_v_4_dOut, trux_v_6_gpuOut);
