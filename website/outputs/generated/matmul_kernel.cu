#line 16 "gpu_matrix_multiply.tx"
template<bool trux_track>
__global__ void trux_k_12_matmulKernel(int64_t trux_dim_x, int64_t trux_dim_y, rt_gpu_view<int64_t> trux_v_1_a, rt_gpu_view<int64_t> trux_v_1_b, rt_gpu_view<int64_t> trux_v_3_out, int64_t trux_v_1_n) {
    int64_t trux_v_3_row = ((int64_t)blockIdx.y * blockDim.y + threadIdx.y);
    int64_t trux_v_3_col = ((int64_t)blockIdx.x * blockDim.x + threadIdx.x);
    if (trux_v_3_row < trux_dim_y && trux_v_3_col < trux_dim_x) {
        #line 19 "gpu_matrix_multiply.tx"
        int64_t trux_v_3_sum = 0;
        #line 21 "gpu_matrix_multiply.tx"
        {
            #line 21 "gpu_matrix_multiply.tx"
            int64_t trux_v_1_k = 0;
            for (; trux_v_1_k < trux_v_1_n;) {
                #line 22 "gpu_matrix_multiply.tx"
                trux_v_3_sum = rt_add_i64(trux_v_3_sum, rt_mul_i64(rt_gpu_at<trux_track>(trux_v_1_a, rt_add_i64(rt_mul_i64(trux_v_3_row, trux_v_1_n), trux_v_1_k), __FILE__, 22, false), rt_gpu_at<trux_track>(trux_v_1_b, rt_add_i64(rt_mul_i64(trux_v_1_k, trux_v_1_n), trux_v_3_col), __FILE__, 22, false)));
                #line 21 "gpu_matrix_multiply.tx"
                trux_v_1_k = rt_add_i64(trux_v_1_k, 1);
            }
        }
        #line 25 "gpu_matrix_multiply.tx"
        rt_gpu_at<trux_track>(trux_v_3_out, rt_add_i64(rt_mul_i64(trux_v_3_row, trux_v_1_n), trux_v_3_col), __FILE__, 25, true) = trux_v_3_sum;
    }
}
