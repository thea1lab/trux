package c

const HeaderName = "trux_runtime.h"

const Source = rtCoreSource + rtArenaSource + rtIOBaseSource + rtStringsSource + rtFmtSource + rtCollectionsSource + rtStringsExtraSource + rtBytesSource + rtSortRandSource + rtGPUSource + rtTensorSource + rtReduceSource + rtAtomicSource + rtIOExtraSource

const rtCoreSource = `#ifndef TRUX_RUNTIME_H
#define TRUX_RUNTIME_H

#define _POSIX_C_SOURCE 200809L
#include <ctype.h>
#include <errno.h>
#include <math.h>
#include <stdbool.h>
#include <stdint.h>
#include <stddef.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <inttypes.h>
#include <time.h>

#include <sys/types.h>
#include <sys/stat.h>
#include <dirent.h>
#include <unistd.h>

#ifdef TRUX_RUNTIME_CUDA
#include <cuda_runtime.h>
#include <string>
#include <unordered_map>
#include <unordered_set>
#endif

#if defined(__GNUC__) || defined(__clang__)
#define RT_UNUSED __attribute__((unused))
#else
#define RT_UNUSED
#endif

#if defined(__cplusplus)
#define RT_THREAD_LOCAL thread_local
#elif defined(__STDC_VERSION__) && __STDC_VERSION__ >= 201112L && !defined(__STDC_NO_THREADS__)
#define RT_THREAD_LOCAL _Thread_local
#elif defined(__GNUC__) || defined(__clang__)
#define RT_THREAD_LOCAL __thread
#else
#define RT_THREAD_LOCAL
#endif

#define RT_ASAN_ENABLED 0
#if !defined(__CUDA_ARCH__)
#if defined(__SANITIZE_ADDRESS__)
#undef RT_ASAN_ENABLED
#define RT_ASAN_ENABLED 1
#elif defined(__has_feature)
#if __has_feature(address_sanitizer)
#undef RT_ASAN_ENABLED
#define RT_ASAN_ENABLED 1
#endif
#endif
#endif

#if RT_ASAN_ENABLED
#if defined(__cplusplus)
extern "C" {
#endif
void __asan_poison_memory_region(void const volatile* addr, size_t size);
void __asan_unpoison_memory_region(void const volatile* addr, size_t size);
#if defined(__cplusplus)
}
#endif
#define RT_ASAN_POISON(ADDR, SIZE) __asan_poison_memory_region((ADDR), (SIZE))
#define RT_ASAN_UNPOISON(ADDR, SIZE) __asan_unpoison_memory_region((ADDR), (SIZE))
#else
#define RT_ASAN_POISON(ADDR, SIZE) ((void)(ADDR), (void)(SIZE))
#define RT_ASAN_UNPOISON(ADDR, SIZE) ((void)(ADDR), (void)(SIZE))
#endif

#if defined(__cplusplus)
#define RT_ALIGNOF(T) alignof(T)
#define RT_LIT(TYPE, ...) TYPE{__VA_ARGS__}
template <typename T, size_t N>
struct rt_c_array {
    T values[N];
#if defined(__CUDACC__)
    __host__ __device__
#endif
    operator T*() { return values; }
};
#define RT_ARRAY(T, N, ...) (rt_c_array<T, N>{{__VA_ARGS__}})
#else
#define RT_ALIGNOF(T) _Alignof(T)
#define RT_LIT(TYPE, ...) ((TYPE){__VA_ARGS__})
#define RT_ARRAY(T, N, ...) ((T[]){__VA_ARGS__})
#endif

#define RT_ARENA_DEFAULT_CHUNK_SIZE ((size_t)4096)
#define RT_ARENA_POOL_MAX_BYTES ((size_t)4 * 1024 * 1024)
#define RT_ARENA_POOL_MAX_CHUNK_BYTES ((size_t)2 * 1024 * 1024)
#define RT_ARENA_POOL_MAX_CHUNKS ((size_t)64)

static RT_UNUSED void rt_stdio_binary(void) {
}

typedef struct {
    const uint8_t* data;
    size_t len;
} rt_string;

typedef struct rt_error_data {
    rt_string message;
} rt_error_data;

typedef rt_error_data* rt_error;

typedef struct {
    rt_string f0;
    rt_error f1;
} trux_tuple_string_error;

typedef struct {
    int64_t f0;
    rt_error f1;
} trux_tuple_int_error;

typedef struct {
    double f0;
    rt_error f1;
} trux_tuple_float_error;

typedef struct {
    bool f0;
    rt_error f1;
} trux_tuple_bool_error;

typedef struct {
    rt_string f0;
    bool f1;
} trux_tuple_string_bool;

typedef struct {
    int64_t f0;
    bool f1;
} trux_tuple_int_bool;

typedef struct rt_arena_chunk {
    struct rt_arena_chunk* next;
    size_t cap;
    size_t used;
    max_align_t data[];
} rt_arena_chunk;

typedef struct rt_list_allocation {
    void* list;
    void (*free_list)(void*);
    struct rt_list_allocation* next;
} rt_list_allocation;

typedef struct rt_context rt_context;

typedef struct rt_arena {
    rt_arena_chunk* chunks;
    rt_list_allocation* lists;
    rt_context* owner;
#ifdef TRUX_MEMORY_STATS
    struct rt_arena* prev_frame;
#endif
} rt_arena;

typedef struct {
    rt_arena_chunk* chunk;
    size_t used;
    rt_list_allocation* lists;
} rt_arena_mark;

static RT_UNUSED rt_error rt_error_new(rt_arena* arena, rt_string message);
static RT_UNUSED rt_string rt_error_message(rt_error err);
static RT_UNUSED rt_error rt_error_clone(rt_arena* arena, rt_error err);
static RT_UNUSED void rt_print_error(rt_error err);

struct rt_context {
    rt_arena* arena;
    rt_arena_chunk* chunk_pool;
    size_t chunk_pool_bytes;
    size_t chunk_pool_count;
};

typedef struct {
    size_t start;
    size_t end;
} rt_range;

typedef struct {
    uint8_t* data;
    size_t len;
    size_t cap;
} rt_byte_buffer;

static RT_UNUSED void rt_runtime_fail(const char* message) {
    fprintf(stderr, "trux runtime error: %s\n", message);
    exit(1);
}

static RT_UNUSED void rt_arithmetic_fail(const char* operation, const char* file, int line) {
    fprintf(stderr, "trux runtime error: integer %s\n  at %s:%d\n", operation, file, line);
    exit(1);
}

static RT_UNUSED int64_t rt_add_i64_at(int64_t left, int64_t right, const char* file, int line) {
#if defined(__GNUC__) || defined(__clang__)
    int64_t res;
    if (__builtin_expect(__builtin_add_overflow(left, right, &res), 0)) {
        rt_arithmetic_fail("overflow in +", file, line);
    }
    return res;
#else
    if ((right > 0 && left > INT64_MAX - right) || (right < 0 && left < INT64_MIN - right)) {
        rt_arithmetic_fail("overflow in +", file, line);
    }
    return left + right;
#endif
}

static RT_UNUSED int64_t rt_sub_i64_at(int64_t left, int64_t right, const char* file, int line) {
#if defined(__GNUC__) || defined(__clang__)
    int64_t res;
    if (__builtin_expect(__builtin_sub_overflow(left, right, &res), 0)) {
        rt_arithmetic_fail("overflow in -", file, line);
    }
    return res;
#else
    if ((right < 0 && left > INT64_MAX + right) || (right > 0 && left < INT64_MIN + right)) {
        rt_arithmetic_fail("overflow in -", file, line);
    }
    return left - right;
#endif
}

static RT_UNUSED int64_t rt_mul_i64_at(int64_t left, int64_t right, const char* file, int line) {
#if defined(__GNUC__) || defined(__clang__)
    int64_t res;
    if (__builtin_expect(__builtin_mul_overflow(left, right, &res), 0)) {
        rt_arithmetic_fail("overflow in *", file, line);
    }
    return res;
#else
    if (left != 0 && right != 0) {
        if (left == INT64_MIN && right == -1) {
            rt_arithmetic_fail("overflow in *", file, line);
        }
        if (right == INT64_MIN && left == -1) {
            rt_arithmetic_fail("overflow in *", file, line);
        }
        if (left > 0) {
            if ((right > 0 && left > INT64_MAX / right) || (right < 0 && right < INT64_MIN / left)) {
                rt_arithmetic_fail("overflow in *", file, line);
            }
        } else {
            if ((right > 0 && left < INT64_MIN / right) || (right < 0 && left < INT64_MAX / right)) {
                rt_arithmetic_fail("overflow in *", file, line);
            }
        }
    }
    return left * right;
#endif
}

static RT_UNUSED int64_t rt_div_i64_at(int64_t left, int64_t right, const char* file, int line) {
    if (__builtin_expect(right == 0, 0)) {
        rt_arithmetic_fail("division by zero", file, line);
    }
    if (__builtin_expect(left == INT64_MIN && right == -1, 0)) {
        rt_arithmetic_fail("overflow in /", file, line);
    }
    return left / right;
}

static RT_UNUSED int64_t rt_rem_i64_at(int64_t left, int64_t right, const char* file, int line) {
    if (__builtin_expect(right == 0, 0)) {
        rt_arithmetic_fail("remainder by zero", file, line);
    }
    if (__builtin_expect(left == INT64_MIN && right == -1, 0)) {
        rt_arithmetic_fail("overflow in %", file, line);
    }
    return left % right;
}

static RT_UNUSED int32_t rt_add_i32_at(int32_t left, int32_t right, const char* file, int line) {
    int64_t result = (int64_t)left + (int64_t)right;
    if (__builtin_expect(result < INT32_MIN || result > INT32_MAX, 0)) {
        rt_arithmetic_fail("overflow in +", file, line);
    }
    return (int32_t)result;
}

static RT_UNUSED int32_t rt_sub_i32_at(int32_t left, int32_t right, const char* file, int line) {
    int64_t result = (int64_t)left - (int64_t)right;
    if (__builtin_expect(result < INT32_MIN || result > INT32_MAX, 0)) {
        rt_arithmetic_fail("overflow in -", file, line);
    }
    return (int32_t)result;
}

static RT_UNUSED int32_t rt_mul_i32_at(int32_t left, int32_t right, const char* file, int line) {
    int64_t result = (int64_t)left * (int64_t)right;
    if (__builtin_expect(result < INT32_MIN || result > INT32_MAX, 0)) {
        rt_arithmetic_fail("overflow in *", file, line);
    }
    return (int32_t)result;
}

static RT_UNUSED int32_t rt_div_i32_at(int32_t left, int32_t right, const char* file, int line) {
    if (__builtin_expect(right == 0, 0)) {
        rt_arithmetic_fail("division by zero", file, line);
    }
    if (__builtin_expect(left == INT32_MIN && right == -1, 0)) {
        rt_arithmetic_fail("overflow in /", file, line);
    }
    return left / right;
}

static RT_UNUSED int32_t rt_rem_i32_at(int32_t left, int32_t right, const char* file, int line) {
    if (__builtin_expect(right == 0, 0)) {
        rt_arithmetic_fail("remainder by zero", file, line);
    }
    if (__builtin_expect(left == INT32_MIN && right == -1, 0)) {
        rt_arithmetic_fail("overflow in %", file, line);
    }
    return left % right;
}

static RT_UNUSED uint8_t rt_add_u8_at(uint8_t left, uint8_t right, const char* file, int line) {
    uint32_t result = (uint32_t)left + (uint32_t)right;
    if (__builtin_expect(result > UINT8_MAX, 0)) {
        rt_arithmetic_fail("overflow in +", file, line);
    }
    return (uint8_t)result;
}

static RT_UNUSED uint8_t rt_sub_u8_at(uint8_t left, uint8_t right, const char* file, int line) {
    if (__builtin_expect(left < right, 0)) {
        rt_arithmetic_fail("underflow in -", file, line);
    }
    return (uint8_t)(left - right);
}

static RT_UNUSED uint8_t rt_mul_u8_at(uint8_t left, uint8_t right, const char* file, int line) {
    uint32_t result = (uint32_t)left * (uint32_t)right;
    if (__builtin_expect(result > UINT8_MAX, 0)) {
        rt_arithmetic_fail("overflow in *", file, line);
    }
    return (uint8_t)result;
}

static RT_UNUSED uint8_t rt_div_u8_at(uint8_t left, uint8_t right, const char* file, int line) {
    if (__builtin_expect(right == 0, 0)) {
        rt_arithmetic_fail("division by zero", file, line);
    }
    return (uint8_t)(left / right);
}

static RT_UNUSED uint8_t rt_rem_u8_at(uint8_t left, uint8_t right, const char* file, int line) {
    if (__builtin_expect(right == 0, 0)) {
        rt_arithmetic_fail("remainder by zero", file, line);
    }
    return (uint8_t)(left % right);
}

static RT_UNUSED uint32_t rt_add_u32_at(uint32_t left, uint32_t right, const char* file, int line) {
    uint64_t result = (uint64_t)left + (uint64_t)right;
    if (__builtin_expect(result > UINT32_MAX, 0)) {
        rt_arithmetic_fail("overflow in +", file, line);
    }
    return (uint32_t)result;
}

static RT_UNUSED uint32_t rt_sub_u32_at(uint32_t left, uint32_t right, const char* file, int line) {
    if (__builtin_expect(left < right, 0)) {
        rt_arithmetic_fail("underflow in -", file, line);
    }
    return left - right;
}

static RT_UNUSED uint32_t rt_mul_u32_at(uint32_t left, uint32_t right, const char* file, int line) {
    uint64_t result = (uint64_t)left * (uint64_t)right;
    if (__builtin_expect(result > UINT32_MAX, 0)) {
        rt_arithmetic_fail("overflow in *", file, line);
    }
    return (uint32_t)result;
}

static RT_UNUSED uint32_t rt_div_u32_at(uint32_t left, uint32_t right, const char* file, int line) {
    if (__builtin_expect(right == 0, 0)) {
        rt_arithmetic_fail("division by zero", file, line);
    }
    return left / right;
}

static RT_UNUSED uint32_t rt_rem_u32_at(uint32_t left, uint32_t right, const char* file, int line) {
    if (__builtin_expect(right == 0, 0)) {
        rt_arithmetic_fail("remainder by zero", file, line);
    }
    return left % right;
}

static RT_UNUSED int64_t rt_shl_i64_at(int64_t left, int64_t right, const char* file, int line) {
    if (__builtin_expect(right < 0 || right >= 64, 0)) {
        rt_arithmetic_fail("shift count out of range", file, line);
    }
    return (int64_t)((uint64_t)left << (uint32_t)right);
}

static RT_UNUSED int64_t rt_shr_i64_at(int64_t left, int64_t right, const char* file, int line) {
    if (__builtin_expect(right < 0 || right >= 64, 0)) {
        rt_arithmetic_fail("shift count out of range", file, line);
    }
    if (left >= 0) {
        return (int64_t)((uint64_t)left >> (uint32_t)right);
    }
    if (right == 0) {
        return left;
    }
    return (int64_t)(~((~(uint64_t)left) >> (uint32_t)right));
}

static RT_UNUSED int32_t rt_shl_i32_at(int32_t left, int32_t right, const char* file, int line) {
    if (__builtin_expect(right < 0 || right >= 32, 0)) {
        rt_arithmetic_fail("shift count out of range", file, line);
    }
    return (int32_t)((uint32_t)left << (uint32_t)right);
}

static RT_UNUSED int32_t rt_shr_i32_at(int32_t left, int32_t right, const char* file, int line) {
    if (__builtin_expect(right < 0 || right >= 32, 0)) {
        rt_arithmetic_fail("shift count out of range", file, line);
    }
    if (left >= 0) {
        return (int32_t)((uint32_t)left >> (uint32_t)right);
    }
    if (right == 0) {
        return left;
    }
    return (int32_t)(~((~(uint32_t)left) >> (uint32_t)right));
}

static RT_UNUSED uint8_t rt_shl_u8_at(uint8_t left, uint8_t right, const char* file, int line) {
    if (__builtin_expect(right >= 8, 0)) {
        rt_arithmetic_fail("shift count out of range", file, line);
    }
    return (uint8_t)(((uint32_t)left << right) & 0xFFu);
}

static RT_UNUSED uint8_t rt_shr_u8_at(uint8_t left, uint8_t right, const char* file, int line) {
    if (__builtin_expect(right >= 8, 0)) {
        rt_arithmetic_fail("shift count out of range", file, line);
    }
    return (uint8_t)(left >> right);
}

static RT_UNUSED uint32_t rt_shl_u32_at(uint32_t left, uint32_t right, const char* file, int line) {
    if (__builtin_expect(right >= 32, 0)) {
        rt_arithmetic_fail("shift count out of range", file, line);
    }
    return left << right;
}

static RT_UNUSED uint32_t rt_shr_u32_at(uint32_t left, uint32_t right, const char* file, int line) {
    if (__builtin_expect(right >= 32, 0)) {
        rt_arithmetic_fail("shift count out of range", file, line);
    }
    return left >> right;
}

static RT_UNUSED int32_t rt_int_to_int32_at(int64_t value, const char* file, int line) {
    if (__builtin_expect(value < INT32_MIN || value > INT32_MAX, 0)) {
        fprintf(stderr, "trux runtime error: int-to-int32 conversion out of range\n  at %s:%d\n", file, line);
        exit(1);
    }
    return (int32_t)value;
}

static RT_UNUSED int32_t rt_uint32_to_int32_at(uint32_t value, const char* file, int line) {
    if (__builtin_expect(value > (uint32_t)INT32_MAX, 0)) {
        fprintf(stderr, "trux runtime error: uint32-to-int32 conversion out of range\n  at %s:%d\n", file, line);
        exit(1);
    }
    return (int32_t)value;
}

static RT_UNUSED uint8_t rt_int_to_uint8_at(int64_t value, const char* file, int line) {
    if (__builtin_expect(value < 0 || value > UINT8_MAX, 0)) {
        fprintf(stderr, "trux runtime error: int-to-uint8 conversion out of range\n  at %s:%d\n", file, line);
        exit(1);
    }
    return (uint8_t)value;
}

static RT_UNUSED uint8_t rt_int32_to_uint8_at(int32_t value, const char* file, int line) {
    if (__builtin_expect(value < 0 || value > UINT8_MAX, 0)) {
        fprintf(stderr, "trux runtime error: int32-to-uint8 conversion out of range\n  at %s:%d\n", file, line);
        exit(1);
    }
    return (uint8_t)value;
}

static RT_UNUSED uint8_t rt_uint32_to_uint8_at(uint32_t value, const char* file, int line) {
    if (__builtin_expect(value > UINT8_MAX, 0)) {
        fprintf(stderr, "trux runtime error: uint32-to-uint8 conversion out of range\n  at %s:%d\n", file, line);
        exit(1);
    }
    return (uint8_t)value;
}

static RT_UNUSED uint8_t rt_float_to_uint8_at(double value, const char* file, int line) {
    if (__builtin_expect(isnan(value), 0)) {
        fprintf(stderr, "trux runtime error: float-to-uint8 conversion of NaN\n  at %s:%d\n", file, line);
        exit(1);
    }
    if (__builtin_expect(!(value >= 0.0 && value < 256.0), 0)) {
        fprintf(stderr, "trux runtime error: float-to-uint8 conversion out of range\n  at %s:%d\n", file, line);
        exit(1);
    }
    return (uint8_t)value;
}

static RT_UNUSED uint8_t rt_float32_to_uint8_at(float value, const char* file, int line) {
    if (__builtin_expect(isnan(value), 0)) {
        fprintf(stderr, "trux runtime error: float32-to-uint8 conversion of NaN\n  at %s:%d\n", file, line);
        exit(1);
    }
    if (__builtin_expect(!(value >= 0.0f && value < 256.0f), 0)) {
        fprintf(stderr, "trux runtime error: float32-to-uint8 conversion out of range\n  at %s:%d\n", file, line);
        exit(1);
    }
    return (uint8_t)value;
}

static RT_UNUSED uint32_t rt_int_to_uint32_at(int64_t value, const char* file, int line) {
    if (__builtin_expect(value < 0 || value > (int64_t)UINT32_MAX, 0)) {
        fprintf(stderr, "trux runtime error: int-to-uint32 conversion out of range\n  at %s:%d\n", file, line);
        exit(1);
    }
    return (uint32_t)value;
}

static RT_UNUSED uint32_t rt_int32_to_uint32_at(int32_t value, const char* file, int line) {
    if (__builtin_expect(value < 0, 0)) {
        fprintf(stderr, "trux runtime error: int32-to-uint32 conversion out of range\n  at %s:%d\n", file, line);
        exit(1);
    }
    return (uint32_t)value;
}

static RT_UNUSED uint32_t rt_float_to_uint32_at(double value, const char* file, int line) {
    if (__builtin_expect(isnan(value), 0)) {
        fprintf(stderr, "trux runtime error: float-to-uint32 conversion of NaN\n  at %s:%d\n", file, line);
        exit(1);
    }
    if (__builtin_expect(!(value >= 0.0 && value < 4294967296.0), 0)) {
        fprintf(stderr, "trux runtime error: float-to-uint32 conversion out of range\n  at %s:%d\n", file, line);
        exit(1);
    }
    return (uint32_t)value;
}

static RT_UNUSED uint32_t rt_float32_to_uint32_at(float value, const char* file, int line) {
    if (__builtin_expect(isnan(value), 0)) {
        fprintf(stderr, "trux runtime error: float32-to-uint32 conversion of NaN\n  at %s:%d\n", file, line);
        exit(1);
    }
    if (__builtin_expect(!(value >= 0.0f && value < 4294967296.0f), 0)) {
        fprintf(stderr, "trux runtime error: float32-to-uint32 conversion out of range\n  at %s:%d\n", file, line);
        exit(1);
    }
    return (uint32_t)value;
}

static RT_UNUSED int64_t rt_float_to_int_at(double value, const char* file, int line) {
    if (__builtin_expect(isnan(value), 0)) {
        fprintf(stderr, "trux runtime error: float-to-int conversion of NaN\n  at %s:%d\n", file, line);
        exit(1);
    }
    if (__builtin_expect(!(value >= -9223372036854775808.0 && value < 9223372036854775808.0), 0)) {
        fprintf(stderr, "trux runtime error: float-to-int conversion out of range\n  at %s:%d\n", file, line);
        exit(1);
    }
    return (int64_t)value;
}

static RT_UNUSED int64_t rt_float32_to_int_at(float value, const char* file, int line) {
    if (__builtin_expect(isnan(value), 0)) {
        fprintf(stderr, "trux runtime error: float32-to-int conversion of NaN\n  at %s:%d\n", file, line);
        exit(1);
    }
    if (__builtin_expect(!(value >= -9223372036854775808.0f && value < 9223372036854775808.0f), 0)) {
        fprintf(stderr, "trux runtime error: float32-to-int conversion out of range\n  at %s:%d\n", file, line);
        exit(1);
    }
    return (int64_t)value;
}

static RT_UNUSED int32_t rt_float_to_int32_at(double value, const char* file, int line) {
    if (__builtin_expect(isnan(value), 0)) {
        fprintf(stderr, "trux runtime error: float-to-int32 conversion of NaN\n  at %s:%d\n", file, line);
        exit(1);
    }
    if (__builtin_expect(!(value > -2147483649.0 && value < 2147483648.0), 0)) {
        fprintf(stderr, "trux runtime error: float-to-int32 conversion out of range\n  at %s:%d\n", file, line);
        exit(1);
    }
    return (int32_t)value;
}

static RT_UNUSED int32_t rt_float32_to_int32_at(float value, const char* file, int line) {
    if (__builtin_expect(isnan(value), 0)) {
        fprintf(stderr, "trux runtime error: float32-to-int32 conversion of NaN\n  at %s:%d\n", file, line);
        exit(1);
    }
    if (__builtin_expect(!(value >= -2147483648.0f && value < 2147483648.0f), 0)) {
        fprintf(stderr, "trux runtime error: float32-to-int32 conversion out of range\n  at %s:%d\n", file, line);
        exit(1);
    }
    return (int32_t)value;
}

#ifdef TRUX_RUNTIME_CUDA
__device__ static int64_t rt_add_i64_device(int64_t left, int64_t right) {
    int64_t res = (int64_t)((uint64_t)left + (uint64_t)right);
    if (((left ^ ~right) & (left ^ res)) < 0) {
        asm("trap;");
    }
    return res;
}

__device__ static int64_t rt_sub_i64_device(int64_t left, int64_t right) {
    int64_t res = (int64_t)((uint64_t)left - (uint64_t)right);
    if (((left ^ right) & (left ^ res)) < 0) {
        asm("trap;");
    }
    return res;
}

__device__ static int64_t rt_mul_i64_device(int64_t left, int64_t right) {
    int64_t res = (int64_t)((uint64_t)left * (uint64_t)right);
    int64_t hi = __mul64hi(left, right);
    if (hi != (res >> 63)) {
        asm("trap;");
    }
    return res;
}

__device__ static int64_t rt_div_i64_device(int64_t left, int64_t right) {
    if (right == 0 || (left == INT64_MIN && right == -1)) {
        asm("trap;");
    }
    return left / right;
}

__device__ static int64_t rt_rem_i64_device(int64_t left, int64_t right) {
    if (right == 0 || (left == INT64_MIN && right == -1)) {
        asm("trap;");
    }
    return left % right;
}

__device__ static int32_t rt_add_i32_device(int32_t left, int32_t right) {
    int64_t res = (int64_t)left + (int64_t)right;
    if (res < INT32_MIN || res > INT32_MAX) {
        asm("trap;");
    }
    return (int32_t)res;
}

__device__ static int32_t rt_sub_i32_device(int32_t left, int32_t right) {
    int64_t res = (int64_t)left - (int64_t)right;
    if (res < INT32_MIN || res > INT32_MAX) {
        asm("trap;");
    }
    return (int32_t)res;
}

__device__ static int32_t rt_mul_i32_device(int32_t left, int32_t right) {
    int64_t res = (int64_t)left * (int64_t)right;
    if (res < INT32_MIN || res > INT32_MAX) {
        asm("trap;");
    }
    return (int32_t)res;
}

__device__ static int32_t rt_div_i32_device(int32_t left, int32_t right) {
    if (right == 0 || (left == INT32_MIN && right == -1)) {
        asm("trap;");
    }
    return left / right;
}

__device__ static int32_t rt_rem_i32_device(int32_t left, int32_t right) {
    if (right == 0 || (left == INT32_MIN && right == -1)) {
        asm("trap;");
    }
    return left % right;
}

__device__ static uint8_t rt_add_u8_device(uint8_t left, uint8_t right) {
    uint32_t res = (uint32_t)left + (uint32_t)right;
    if (res > UINT8_MAX) {
        asm("trap;");
    }
    return (uint8_t)res;
}

__device__ static uint8_t rt_sub_u8_device(uint8_t left, uint8_t right) {
    if (left < right) {
        asm("trap;");
    }
    return (uint8_t)(left - right);
}

__device__ static uint8_t rt_mul_u8_device(uint8_t left, uint8_t right) {
    uint32_t res = (uint32_t)left * (uint32_t)right;
    if (res > UINT8_MAX) {
        asm("trap;");
    }
    return (uint8_t)res;
}

__device__ static uint8_t rt_div_u8_device(uint8_t left, uint8_t right) {
    if (right == 0) {
        asm("trap;");
    }
    return (uint8_t)(left / right);
}

__device__ static uint8_t rt_rem_u8_device(uint8_t left, uint8_t right) {
    if (right == 0) {
        asm("trap;");
    }
    return (uint8_t)(left % right);
}

__device__ static uint32_t rt_add_u32_device(uint32_t left, uint32_t right) {
    uint64_t res = (uint64_t)left + (uint64_t)right;
    if (res > UINT32_MAX) {
        asm("trap;");
    }
    return (uint32_t)res;
}

__device__ static uint32_t rt_sub_u32_device(uint32_t left, uint32_t right) {
    if (left < right) {
        asm("trap;");
    }
    return left - right;
}

__device__ static uint32_t rt_mul_u32_device(uint32_t left, uint32_t right) {
    uint64_t res = (uint64_t)left * (uint64_t)right;
    if (res > UINT32_MAX) {
        asm("trap;");
    }
    return (uint32_t)res;
}

__device__ static uint32_t rt_div_u32_device(uint32_t left, uint32_t right) {
    if (right == 0) {
        asm("trap;");
    }
    return left / right;
}

__device__ static uint32_t rt_rem_u32_device(uint32_t left, uint32_t right) {
    if (right == 0) {
        asm("trap;");
    }
    return left % right;
}

__device__ static int64_t rt_shl_i64_device(int64_t left, int64_t right) {
    if (right < 0 || right >= 64) {
        asm("trap;");
    }
    return (int64_t)((uint64_t)left << (uint32_t)right);
}

__device__ static int64_t rt_shr_i64_device(int64_t left, int64_t right) {
    if (right < 0 || right >= 64) {
        asm("trap;");
    }
    if (left >= 0) {
        return (int64_t)((uint64_t)left >> (uint32_t)right);
    }
    if (right == 0) {
        return left;
    }
    return (int64_t)(~((~(uint64_t)left) >> (uint32_t)right));
}

__device__ static int32_t rt_shl_i32_device(int32_t left, int32_t right) {
    if (right < 0 || right >= 32) {
        asm("trap;");
    }
    return (int32_t)((uint32_t)left << (uint32_t)right);
}

__device__ static int32_t rt_shr_i32_device(int32_t left, int32_t right) {
    if (right < 0 || right >= 32) {
        asm("trap;");
    }
    if (left >= 0) {
        return (int32_t)((uint32_t)left >> (uint32_t)right);
    }
    if (right == 0) {
        return left;
    }
    return (int32_t)(~((~(uint32_t)left) >> (uint32_t)right));
}

__device__ static uint8_t rt_shl_u8_device(uint8_t left, uint8_t right) {
    if (right >= 8) {
        asm("trap;");
    }
    return (uint8_t)(((uint32_t)left << right) & 0xFFu);
}

__device__ static uint8_t rt_shr_u8_device(uint8_t left, uint8_t right) {
    if (right >= 8) {
        asm("trap;");
    }
    return (uint8_t)(left >> right);
}

__device__ static uint32_t rt_shl_u32_device(uint32_t left, uint32_t right) {
    if (right >= 32) {
        asm("trap;");
    }
    return left << right;
}

__device__ static uint32_t rt_shr_u32_device(uint32_t left, uint32_t right) {
    if (right >= 32) {
        asm("trap;");
    }
    return left >> right;
}

__device__ static int32_t rt_int_to_int32_device(int64_t value) {
    if (value < INT32_MIN || value > INT32_MAX) {
        asm("trap;");
    }
    return (int32_t)value;
}

__device__ static int32_t rt_uint32_to_int32_device(uint32_t value) {
    if (value > (uint32_t)INT32_MAX) {
        asm("trap;");
    }
    return (int32_t)value;
}

__device__ static uint8_t rt_int_to_uint8_device(int64_t value) {
    if (value < 0 || value > UINT8_MAX) {
        asm("trap;");
    }
    return (uint8_t)value;
}

__device__ static uint8_t rt_int32_to_uint8_device(int32_t value) {
    if (value < 0 || value > UINT8_MAX) {
        asm("trap;");
    }
    return (uint8_t)value;
}

__device__ static uint8_t rt_uint32_to_uint8_device(uint32_t value) {
    if (value > UINT8_MAX) {
        asm("trap;");
    }
    return (uint8_t)value;
}

__device__ static uint8_t rt_float_to_uint8_device(double value) {
    if (isnan(value) || !(value >= 0.0 && value < 256.0)) {
        asm("trap;");
    }
    return (uint8_t)value;
}

__device__ static uint8_t rt_float32_to_uint8_device(float value) {
    if (isnan(value) || !(value >= 0.0f && value < 256.0f)) {
        asm("trap;");
    }
    return (uint8_t)value;
}

__device__ static uint32_t rt_int_to_uint32_device(int64_t value) {
    if (value < 0 || value > (int64_t)UINT32_MAX) {
        asm("trap;");
    }
    return (uint32_t)value;
}

__device__ static uint32_t rt_int32_to_uint32_device(int32_t value) {
    if (value < 0) {
        asm("trap;");
    }
    return (uint32_t)value;
}

__device__ static uint32_t rt_float_to_uint32_device(double value) {
    if (isnan(value) || !(value >= 0.0 && value < 4294967296.0)) {
        asm("trap;");
    }
    return (uint32_t)value;
}

__device__ static uint32_t rt_float32_to_uint32_device(float value) {
    if (isnan(value) || !(value >= 0.0f && value < 4294967296.0f)) {
        asm("trap;");
    }
    return (uint32_t)value;
}

__device__ static int64_t rt_float_to_int_device(double value) {
    if (isnan(value) || !(value >= -9223372036854775808.0 && value < 9223372036854775808.0)) {
        asm("trap;");
    }
    return (int64_t)value;
}

__device__ static int64_t rt_float32_to_int_device(float value) {
    if (isnan(value) || !(value >= -9223372036854775808.0f && value < 9223372036854775808.0f)) {
        asm("trap;");
    }
    return (int64_t)value;
}

__device__ static int32_t rt_float_to_int32_device(double value) {
    if (isnan(value) || !(value > -2147483649.0 && value < 2147483648.0)) {
        asm("trap;");
    }
    return (int32_t)value;
}

__device__ static int32_t rt_float32_to_int32_device(float value) {
    if (isnan(value) || !(value >= -2147483648.0f && value < 2147483648.0f)) {
        asm("trap;");
    }
    return (int32_t)value;
}
#endif

#if defined(TRUX_RUNTIME_CUDA) && defined(__CUDA_ARCH__)
#define rt_add_i64(LEFT, RIGHT) rt_add_i64_device((LEFT), (RIGHT))
#define rt_sub_i64(LEFT, RIGHT) rt_sub_i64_device((LEFT), (RIGHT))
#define rt_mul_i64(LEFT, RIGHT) rt_mul_i64_device((LEFT), (RIGHT))
#define rt_div_i64(LEFT, RIGHT) rt_div_i64_device((LEFT), (RIGHT))
#define rt_rem_i64(LEFT, RIGHT) rt_rem_i64_device((LEFT), (RIGHT))
#define rt_add_i32(LEFT, RIGHT) rt_add_i32_device((LEFT), (RIGHT))
#define rt_sub_i32(LEFT, RIGHT) rt_sub_i32_device((LEFT), (RIGHT))
#define rt_mul_i32(LEFT, RIGHT) rt_mul_i32_device((LEFT), (RIGHT))
#define rt_div_i32(LEFT, RIGHT) rt_div_i32_device((LEFT), (RIGHT))
#define rt_rem_i32(LEFT, RIGHT) rt_rem_i32_device((LEFT), (RIGHT))
#define rt_add_u8(LEFT, RIGHT) rt_add_u8_device((LEFT), (RIGHT))
#define rt_sub_u8(LEFT, RIGHT) rt_sub_u8_device((LEFT), (RIGHT))
#define rt_mul_u8(LEFT, RIGHT) rt_mul_u8_device((LEFT), (RIGHT))
#define rt_div_u8(LEFT, RIGHT) rt_div_u8_device((LEFT), (RIGHT))
#define rt_rem_u8(LEFT, RIGHT) rt_rem_u8_device((LEFT), (RIGHT))
#define rt_add_u32(LEFT, RIGHT) rt_add_u32_device((LEFT), (RIGHT))
#define rt_sub_u32(LEFT, RIGHT) rt_sub_u32_device((LEFT), (RIGHT))
#define rt_mul_u32(LEFT, RIGHT) rt_mul_u32_device((LEFT), (RIGHT))
#define rt_div_u32(LEFT, RIGHT) rt_div_u32_device((LEFT), (RIGHT))
#define rt_rem_u32(LEFT, RIGHT) rt_rem_u32_device((LEFT), (RIGHT))
#define rt_shl_i64(LEFT, RIGHT) rt_shl_i64_device((LEFT), (RIGHT))
#define rt_shr_i64(LEFT, RIGHT) rt_shr_i64_device((LEFT), (RIGHT))
#define rt_shl_i32(LEFT, RIGHT) rt_shl_i32_device((LEFT), (RIGHT))
#define rt_shr_i32(LEFT, RIGHT) rt_shr_i32_device((LEFT), (RIGHT))
#define rt_shl_u8(LEFT, RIGHT) rt_shl_u8_device((LEFT), (RIGHT))
#define rt_shr_u8(LEFT, RIGHT) rt_shr_u8_device((LEFT), (RIGHT))
#define rt_shl_u32(LEFT, RIGHT) rt_shl_u32_device((LEFT), (RIGHT))
#define rt_shr_u32(LEFT, RIGHT) rt_shr_u32_device((LEFT), (RIGHT))
#define rt_int_to_int32(VALUE) rt_int_to_int32_device((VALUE))
#define rt_uint32_to_int32(VALUE) rt_uint32_to_int32_device((VALUE))
#define rt_int_to_uint8(VALUE) rt_int_to_uint8_device((VALUE))
#define rt_int32_to_uint8(VALUE) rt_int32_to_uint8_device((VALUE))
#define rt_uint32_to_uint8(VALUE) rt_uint32_to_uint8_device((VALUE))
#define rt_float_to_uint8(VALUE) rt_float_to_uint8_device((VALUE))
#define rt_float32_to_uint8(VALUE) rt_float32_to_uint8_device((VALUE))
#define rt_int_to_uint32(VALUE) rt_int_to_uint32_device((VALUE))
#define rt_int32_to_uint32(VALUE) rt_int32_to_uint32_device((VALUE))
#define rt_float_to_uint32(VALUE) rt_float_to_uint32_device((VALUE))
#define rt_float32_to_uint32(VALUE) rt_float32_to_uint32_device((VALUE))
#define rt_float_to_int(VALUE) rt_float_to_int_device((VALUE))
#define rt_float32_to_int(VALUE) rt_float32_to_int_device((VALUE))
#define rt_float_to_int32(VALUE) rt_float_to_int32_device((VALUE))
#define rt_float32_to_int32(VALUE) rt_float32_to_int32_device((VALUE))
#else
#define rt_add_i64(LEFT, RIGHT) rt_add_i64_at((LEFT), (RIGHT), __FILE__, __LINE__)
#define rt_sub_i64(LEFT, RIGHT) rt_sub_i64_at((LEFT), (RIGHT), __FILE__, __LINE__)
#define rt_mul_i64(LEFT, RIGHT) rt_mul_i64_at((LEFT), (RIGHT), __FILE__, __LINE__)
#define rt_div_i64(LEFT, RIGHT) rt_div_i64_at((LEFT), (RIGHT), __FILE__, __LINE__)
#define rt_rem_i64(LEFT, RIGHT) rt_rem_i64_at((LEFT), (RIGHT), __FILE__, __LINE__)
#define rt_add_i32(LEFT, RIGHT) rt_add_i32_at((LEFT), (RIGHT), __FILE__, __LINE__)
#define rt_sub_i32(LEFT, RIGHT) rt_sub_i32_at((LEFT), (RIGHT), __FILE__, __LINE__)
#define rt_mul_i32(LEFT, RIGHT) rt_mul_i32_at((LEFT), (RIGHT), __FILE__, __LINE__)
#define rt_div_i32(LEFT, RIGHT) rt_div_i32_at((LEFT), (RIGHT), __FILE__, __LINE__)
#define rt_rem_i32(LEFT, RIGHT) rt_rem_i32_at((LEFT), (RIGHT), __FILE__, __LINE__)
#define rt_add_u8(LEFT, RIGHT) rt_add_u8_at((LEFT), (RIGHT), __FILE__, __LINE__)
#define rt_sub_u8(LEFT, RIGHT) rt_sub_u8_at((LEFT), (RIGHT), __FILE__, __LINE__)
#define rt_mul_u8(LEFT, RIGHT) rt_mul_u8_at((LEFT), (RIGHT), __FILE__, __LINE__)
#define rt_div_u8(LEFT, RIGHT) rt_div_u8_at((LEFT), (RIGHT), __FILE__, __LINE__)
#define rt_rem_u8(LEFT, RIGHT) rt_rem_u8_at((LEFT), (RIGHT), __FILE__, __LINE__)
#define rt_add_u32(LEFT, RIGHT) rt_add_u32_at((LEFT), (RIGHT), __FILE__, __LINE__)
#define rt_sub_u32(LEFT, RIGHT) rt_sub_u32_at((LEFT), (RIGHT), __FILE__, __LINE__)
#define rt_mul_u32(LEFT, RIGHT) rt_mul_u32_at((LEFT), (RIGHT), __FILE__, __LINE__)
#define rt_div_u32(LEFT, RIGHT) rt_div_u32_at((LEFT), (RIGHT), __FILE__, __LINE__)
#define rt_rem_u32(LEFT, RIGHT) rt_rem_u32_at((LEFT), (RIGHT), __FILE__, __LINE__)
#define rt_shl_i64(LEFT, RIGHT) rt_shl_i64_at((LEFT), (RIGHT), __FILE__, __LINE__)
#define rt_shr_i64(LEFT, RIGHT) rt_shr_i64_at((LEFT), (RIGHT), __FILE__, __LINE__)
#define rt_shl_i32(LEFT, RIGHT) rt_shl_i32_at((LEFT), (RIGHT), __FILE__, __LINE__)
#define rt_shr_i32(LEFT, RIGHT) rt_shr_i32_at((LEFT), (RIGHT), __FILE__, __LINE__)
#define rt_shl_u8(LEFT, RIGHT) rt_shl_u8_at((LEFT), (RIGHT), __FILE__, __LINE__)
#define rt_shr_u8(LEFT, RIGHT) rt_shr_u8_at((LEFT), (RIGHT), __FILE__, __LINE__)
#define rt_shl_u32(LEFT, RIGHT) rt_shl_u32_at((LEFT), (RIGHT), __FILE__, __LINE__)
#define rt_shr_u32(LEFT, RIGHT) rt_shr_u32_at((LEFT), (RIGHT), __FILE__, __LINE__)
#define rt_int_to_int32(VALUE) rt_int_to_int32_at((VALUE), __FILE__, __LINE__)
#define rt_uint32_to_int32(VALUE) rt_uint32_to_int32_at((VALUE), __FILE__, __LINE__)
#define rt_int_to_uint8(VALUE) rt_int_to_uint8_at((VALUE), __FILE__, __LINE__)
#define rt_int32_to_uint8(VALUE) rt_int32_to_uint8_at((VALUE), __FILE__, __LINE__)
#define rt_uint32_to_uint8(VALUE) rt_uint32_to_uint8_at((VALUE), __FILE__, __LINE__)
#define rt_float_to_uint8(VALUE) rt_float_to_uint8_at((VALUE), __FILE__, __LINE__)
#define rt_float32_to_uint8(VALUE) rt_float32_to_uint8_at((VALUE), __FILE__, __LINE__)
#define rt_int_to_uint32(VALUE) rt_int_to_uint32_at((VALUE), __FILE__, __LINE__)
#define rt_int32_to_uint32(VALUE) rt_int32_to_uint32_at((VALUE), __FILE__, __LINE__)
#define rt_float_to_uint32(VALUE) rt_float_to_uint32_at((VALUE), __FILE__, __LINE__)
#define rt_float32_to_uint32(VALUE) rt_float32_to_uint32_at((VALUE), __FILE__, __LINE__)
#define rt_float_to_int(VALUE) rt_float_to_int_at((VALUE), __FILE__, __LINE__)
#define rt_float32_to_int(VALUE) rt_float32_to_int_at((VALUE), __FILE__, __LINE__)
#define rt_float_to_int32(VALUE) rt_float_to_int32_at((VALUE), __FILE__, __LINE__)
#define rt_float32_to_int32(VALUE) rt_float32_to_int32_at((VALUE), __FILE__, __LINE__)
#endif

static RT_UNUSED size_t rt_arena_align_up(size_t size) {
    size_t align = RT_ALIGNOF(max_align_t);
    size_t remainder = size % align;
    if (remainder == 0) {
        return size;
    }
    size_t padding = align - remainder;
    if (size > SIZE_MAX - padding) {
        rt_runtime_fail("allocation size overflow");
    }
    return size + padding;
}

static RT_UNUSED void rt_arena_free_lists_until(rt_arena* arena, rt_list_allocation* stop) {
    rt_list_allocation* list = arena->lists;
    while (list != stop) {
        rt_list_allocation* next = list->next;
        list->free_list(list->list);
        free(list);
        list = next;
    }
    arena->lists = stop;
}

static RT_UNUSED void rt_arena_free_lists(rt_arena* arena) {
    rt_arena_free_lists_until(arena, NULL);
}

static RT_UNUSED size_t rt_arena_next_chunk_cap(const rt_arena* arena, size_t min_cap) {
    size_t cap = RT_ARENA_DEFAULT_CHUNK_SIZE;
    if (arena->chunks != NULL && arena->chunks->cap <= SIZE_MAX / 2) {
        size_t doubled = arena->chunks->cap * 2;
        if (doubled > cap) {
            cap = doubled;
        }
    }
    if (min_cap > cap) {
        cap = min_cap;
    }
    return cap;
}

#ifdef TRUX_MEMORY_STATS
enum {
    RT_MEM_BUCKET_DURABLE = 0,
    RT_MEM_BUCKET_FRAME = 1,
    RT_MEM_BUCKET_RESULT = 2
};

typedef struct {
    size_t alloc_bytes[3];
    size_t live_bytes[2];
    size_t peak_bytes[2];
    size_t total_live_bytes;
    size_t total_peak_bytes;
    size_t copy_calls[3];
    size_t copy_bytes[3];
    size_t chunk_mallocs;
    size_t chunk_reuses;
    size_t chunk_frees;
    size_t pool_peak_bytes;
    size_t pool_retained_bytes;
    bool atexit_registered;
} rt_mem_stats_state;

static rt_mem_stats_state g_rt_mem_stats;
static RT_THREAD_LOCAL rt_arena* g_rt_stat_current_frame = NULL;
static RT_THREAD_LOCAL size_t g_rt_stat_copy_depth = 0;
static RT_THREAD_LOCAL int g_rt_stat_copy_bucket = RT_MEM_BUCKET_FRAME;

static RT_UNUSED int rt_mem_stat_bucket(const rt_arena* arena) {
    if (arena == NULL || arena->owner == NULL) {
        return RT_MEM_BUCKET_DURABLE;
    }
    if (arena == g_rt_stat_current_frame) {
        return RT_MEM_BUCKET_FRAME;
    }
    return RT_MEM_BUCKET_RESULT;
}

static RT_UNUSED void rt_mem_stat_copy_begin(const rt_arena* arena) {
    if (g_rt_stat_copy_depth == 0) {
        g_rt_stat_copy_bucket = rt_mem_stat_bucket(arena);
        g_rt_mem_stats.copy_calls[g_rt_stat_copy_bucket]++;
    }
    g_rt_stat_copy_depth++;
}

static RT_UNUSED void rt_mem_stat_copy_end(void) {
    if (g_rt_stat_copy_depth > 0) {
        g_rt_stat_copy_depth--;
    }
}

static RT_UNUSED void rt_mem_stat_release(const rt_arena* arena, size_t bytes) {
    int own = (arena == NULL || arena->owner == NULL) ? RT_MEM_BUCKET_DURABLE : RT_MEM_BUCKET_FRAME;
    if (g_rt_mem_stats.live_bytes[own] >= bytes) {
        g_rt_mem_stats.live_bytes[own] -= bytes;
    } else {
        g_rt_mem_stats.live_bytes[own] = 0;
    }
    if (g_rt_mem_stats.total_live_bytes >= bytes) {
        g_rt_mem_stats.total_live_bytes -= bytes;
    } else {
        g_rt_mem_stats.total_live_bytes = 0;
    }
}

static void rt_mem_stats_report(void) {
    size_t total_alloc = g_rt_mem_stats.alloc_bytes[0] + g_rt_mem_stats.alloc_bytes[1] + g_rt_mem_stats.alloc_bytes[2];
    fprintf(stderr,
        "trux memory stats:\n"
        "  allocated_bytes: total=%zu durable=%zu frame=%zu result=%zu\n"
        "  peak_bytes: total=%zu durable=%zu frame=%zu\n"
        "  pool: retained_bytes=%zu peak_bytes=%zu chunk_mallocs=%zu chunk_reuses=%zu chunk_frees=%zu\n"
        "  copies: durable=%zu (%zu bytes) frame=%zu (%zu bytes) result=%zu (%zu bytes)\n",
        total_alloc,
        g_rt_mem_stats.alloc_bytes[RT_MEM_BUCKET_DURABLE],
        g_rt_mem_stats.alloc_bytes[RT_MEM_BUCKET_FRAME],
        g_rt_mem_stats.alloc_bytes[RT_MEM_BUCKET_RESULT],
        g_rt_mem_stats.total_peak_bytes,
        g_rt_mem_stats.peak_bytes[RT_MEM_BUCKET_DURABLE],
        g_rt_mem_stats.peak_bytes[RT_MEM_BUCKET_FRAME],
        g_rt_mem_stats.pool_retained_bytes,
        g_rt_mem_stats.pool_peak_bytes,
        g_rt_mem_stats.chunk_mallocs,
        g_rt_mem_stats.chunk_reuses,
        g_rt_mem_stats.chunk_frees,
        g_rt_mem_stats.copy_calls[RT_MEM_BUCKET_DURABLE],
        g_rt_mem_stats.copy_bytes[RT_MEM_BUCKET_DURABLE],
        g_rt_mem_stats.copy_calls[RT_MEM_BUCKET_FRAME],
        g_rt_mem_stats.copy_bytes[RT_MEM_BUCKET_FRAME],
        g_rt_mem_stats.copy_calls[RT_MEM_BUCKET_RESULT],
        g_rt_mem_stats.copy_bytes[RT_MEM_BUCKET_RESULT]);
}

#define RT_STAT_COPY_BEGIN(ARENA) rt_mem_stat_copy_begin((ARENA))
#define RT_STAT_COPY_END() rt_mem_stat_copy_end()
#else
#define RT_STAT_COPY_BEGIN(ARENA) ((void)(ARENA))
#define RT_STAT_COPY_END() ((void)0)
#endif

static RT_UNUSED rt_arena_chunk* rt_arena_new_chunk(rt_arena* arena, size_t min_cap) {
    size_t cap = rt_arena_next_chunk_cap(arena, min_cap);
    if (cap > SIZE_MAX - sizeof(rt_arena_chunk)) {
        rt_runtime_fail("allocation size overflow");
    }

    rt_arena_chunk* chunk = (rt_arena_chunk*)malloc(sizeof(rt_arena_chunk) + cap);
    if (chunk == NULL) {
        rt_runtime_fail("allocation failed");
    }
    chunk->next = NULL;
    chunk->cap = cap;
    chunk->used = 0;
#ifdef TRUX_MEMORY_STATS
    g_rt_mem_stats.chunk_mallocs++;
#endif
    RT_ASAN_POISON(chunk->data, cap);
    return chunk;
}

static RT_UNUSED void rt_arena_free_chunk(rt_arena_chunk* chunk) {
    if (chunk == NULL) {
        return;
    }
#ifdef TRUX_MEMORY_STATS
    g_rt_mem_stats.chunk_frees++;
#endif
    RT_ASAN_UNPOISON(chunk->data, chunk->cap);
    free(chunk);
}

`
