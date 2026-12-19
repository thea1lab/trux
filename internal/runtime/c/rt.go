package c

const HeaderName = "trux_runtime.h"

const Source = `#ifndef TRUX_RUNTIME_H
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

typedef struct {
    rt_arena_chunk* chunks;
    rt_list_allocation* lists;
    rt_context* owner;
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
#endif

#if defined(TRUX_RUNTIME_CUDA) && defined(__CUDA_ARCH__)
#define rt_add_i64(LEFT, RIGHT) rt_add_i64_device((LEFT), (RIGHT))
#define rt_sub_i64(LEFT, RIGHT) rt_sub_i64_device((LEFT), (RIGHT))
#define rt_mul_i64(LEFT, RIGHT) rt_mul_i64_device((LEFT), (RIGHT))
#define rt_div_i64(LEFT, RIGHT) rt_div_i64_device((LEFT), (RIGHT))
#define rt_rem_i64(LEFT, RIGHT) rt_rem_i64_device((LEFT), (RIGHT))
#else
#define rt_add_i64(LEFT, RIGHT) rt_add_i64_at((LEFT), (RIGHT), __FILE__, __LINE__)
#define rt_sub_i64(LEFT, RIGHT) rt_sub_i64_at((LEFT), (RIGHT), __FILE__, __LINE__)
#define rt_mul_i64(LEFT, RIGHT) rt_mul_i64_at((LEFT), (RIGHT), __FILE__, __LINE__)
#define rt_div_i64(LEFT, RIGHT) rt_div_i64_at((LEFT), (RIGHT), __FILE__, __LINE__)
#define rt_rem_i64(LEFT, RIGHT) rt_rem_i64_at((LEFT), (RIGHT), __FILE__, __LINE__)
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
    RT_ASAN_POISON(chunk->data, cap);
    return chunk;
}

static RT_UNUSED void rt_arena_free_chunk(rt_arena_chunk* chunk) {
    if (chunk == NULL) {
        return;
    }
    RT_ASAN_UNPOISON(chunk->data, chunk->cap);
    free(chunk);
}

static RT_UNUSED void rt_arena_init(rt_arena* arena) {
    arena->chunks = NULL;
    arena->lists = NULL;
    arena->owner = NULL;
}

static RT_UNUSED void rt_arena_init_frame(rt_arena* arena, rt_context* ctx) {
    rt_arena_init(arena);
    arena->owner = ctx;
}

static RT_UNUSED void rt_context_free_chunks(rt_context* ctx) {
    if (ctx == NULL) {
        return;
    }
    rt_arena_chunk* chunk = ctx->chunk_pool;
    while (chunk != NULL) {
        rt_arena_chunk* next = chunk->next;
        rt_arena_free_chunk(chunk);
        chunk = next;
    }
    ctx->chunk_pool = NULL;
    ctx->chunk_pool_bytes = 0;
    ctx->chunk_pool_count = 0;
}

static RT_UNUSED void rt_context_pool_put(rt_context* ctx, rt_arena_chunk* chunk) {
    if (ctx != NULL &&
        chunk->cap <= RT_ARENA_POOL_MAX_CHUNK_BYTES &&
        ctx->chunk_pool_count < RT_ARENA_POOL_MAX_CHUNKS &&
        ctx->chunk_pool_bytes <= RT_ARENA_POOL_MAX_BYTES &&
        chunk->cap <= RT_ARENA_POOL_MAX_BYTES - ctx->chunk_pool_bytes) {
        chunk->used = 0;
        RT_ASAN_POISON(chunk->data, chunk->cap);
        chunk->next = ctx->chunk_pool;
        ctx->chunk_pool = chunk;
        ctx->chunk_pool_bytes += chunk->cap;
        ctx->chunk_pool_count++;
        return;
    }
    rt_arena_free_chunk(chunk);
}

static RT_UNUSED rt_arena_chunk* rt_arena_take_chunk(rt_arena* arena, size_t min_cap) {
    if (arena->owner != NULL) {
        rt_arena_chunk** best_link = NULL;
        rt_arena_chunk* best = NULL;
        rt_arena_chunk** link = &arena->owner->chunk_pool;
        rt_arena_chunk* chunk = arena->owner->chunk_pool;
        while (chunk != NULL) {
            if (chunk->cap >= min_cap && (best == NULL || chunk->cap < best->cap)) {
                best_link = link;
                best = chunk;
                if (chunk->cap == min_cap) {
                    break;
                }
            }
            link = &chunk->next;
            chunk = chunk->next;
        }
        if (best != NULL) {
            *best_link = best->next;
            best->next = NULL;
            best->used = 0;
            if (arena->owner->chunk_pool_bytes >= best->cap) {
                arena->owner->chunk_pool_bytes -= best->cap;
            } else {
                arena->owner->chunk_pool_bytes = 0;
            }
            if (arena->owner->chunk_pool_count > 0) {
                arena->owner->chunk_pool_count--;
            }
            RT_ASAN_POISON(best->data, best->cap);
            return best;
        }
    }
    return rt_arena_new_chunk(arena, min_cap);
}

static RT_UNUSED void rt_arena_reset(rt_arena* arena) {
    rt_arena_free_lists(arena);

    rt_arena_chunk* chunk = arena->chunks;
    while (chunk != NULL) {
        chunk->used = 0;
        RT_ASAN_POISON(chunk->data, chunk->cap);
        chunk = chunk->next;
    }
}

static RT_UNUSED void rt_arena_deinit(rt_arena* arena) {
    rt_arena_free_lists(arena);

    rt_arena_chunk* chunk = arena->chunks;
    while (chunk != NULL) {
        rt_arena_chunk* next = chunk->next;
        chunk->used = 0;
        rt_context_pool_put(arena->owner, chunk);
        chunk = next;
    }
    arena->chunks = NULL;
}

typedef struct {
    rt_arena* arena;
    rt_context* ctx;
    rt_arena arena_storage;
    rt_context ctx_storage;
    int live;
    int completions;
    int sends;
} rt_http_park_slot;

static RT_UNUSED int rt_http_park_begin(rt_http_park_slot* slot, rt_arena* stack_arena, rt_context* stack_ctx) {
    if (slot == NULL || stack_arena == NULL || stack_ctx == NULL || slot->live) return 0;
    slot->arena_storage = *stack_arena;
    stack_arena->chunks = NULL;
    stack_arena->lists = NULL;
    stack_arena->owner = NULL;
    slot->ctx_storage = *stack_ctx;
    slot->ctx_storage.arena = &slot->arena_storage;
    if (slot->arena_storage.owner == stack_ctx) {
        slot->arena_storage.owner = &slot->ctx_storage;
    }
    stack_ctx->chunk_pool = NULL;
    stack_ctx->chunk_pool_bytes = 0;
    stack_ctx->chunk_pool_count = 0;
    slot->arena = &slot->arena_storage;
    slot->ctx = &slot->ctx_storage;
    slot->live = 1;
    return 1;
}

static RT_UNUSED int rt_http_park_complete(rt_http_park_slot* slot, int responded) {
    (void)responded;
    if (slot == NULL || !slot->live) return 0;
    slot->live = 0;
    slot->completions++;
    slot->sends++;
    rt_arena_deinit(slot->arena);
    rt_context_free_chunks(slot->ctx);
    slot->arena = NULL;
    slot->ctx = NULL;
    return 1;
}

static RT_UNUSED rt_arena_mark rt_arena_mark_current(rt_arena* arena) {
    return RT_LIT(rt_arena_mark, 
        arena->chunks,
        arena->chunks == NULL ? 0 : arena->chunks->used,
        arena->lists,
    );
}

static RT_UNUSED void rt_arena_rewind(rt_arena* arena, rt_arena_mark mark) {
    rt_arena_free_lists_until(arena, mark.lists);

    rt_arena_chunk* chunk = arena->chunks;
    if (arena->owner != NULL) {
        while (chunk != NULL && chunk != mark.chunk) {
            rt_arena_chunk* next = chunk->next;
            chunk->used = 0;
            rt_context_pool_put(arena->owner, chunk);
            chunk = next;
        }
        arena->chunks = mark.chunk;
    } else {
        while (chunk != NULL && chunk != mark.chunk) {
            chunk->used = 0;
            RT_ASAN_POISON(chunk->data, chunk->cap);
            chunk = chunk->next;
        }
    }
    if (mark.chunk != NULL) {
        mark.chunk->used = mark.used;
        RT_ASAN_POISON((uint8_t*)mark.chunk->data + mark.used, mark.chunk->cap - mark.used);
    }
}

static RT_UNUSED void rt_arena_track_list(rt_arena* arena, rt_list_allocation* node, void* list, void (*free_list)(void*)) {
    node->list = list;
    node->free_list = free_list;
    node->next = arena->lists;
    arena->lists = node;
}

typedef struct {
    const void* src;
    const void* tag;
    void* dst;
} rt_clone_entry;

typedef struct {
    rt_clone_entry inline_entries[32];
    rt_clone_entry* entries;
    size_t cap;
    size_t len;
} rt_clone_table;

typedef struct {
    rt_clone_table storage;
    bool owns_table;
} rt_clone_guard;

static RT_THREAD_LOCAL rt_clone_table* g_rt_clone_table = NULL;
static RT_THREAD_LOCAL size_t g_rt_clone_depth = 0;

static RT_UNUSED void rt_clone_enter(rt_clone_guard* guard) {
    if (g_rt_clone_depth == 0) {
        guard->storage.entries = NULL;
        guard->storage.cap = 0;
        guard->storage.len = 0;
        guard->owns_table = true;
        g_rt_clone_table = &guard->storage;
    } else {
        guard->owns_table = false;
    }
    g_rt_clone_depth++;
}

static RT_UNUSED void rt_clone_leave(rt_clone_guard* guard) {
    if (g_rt_clone_depth > 0) {
        g_rt_clone_depth--;
    }
    if (guard->owns_table) {
        if (guard->storage.entries != NULL && guard->storage.entries != guard->storage.inline_entries) {
            free(guard->storage.entries);
        }
        guard->storage.entries = NULL;
        guard->storage.cap = 0;
        guard->storage.len = 0;
        g_rt_clone_table = NULL;
    }
}

static RT_UNUSED size_t rt_clone_hash(const void* src, const void* tag) {
    uint64_t a = (uint64_t)(uintptr_t)src;
    uint64_t b = (uint64_t)(uintptr_t)tag;
    uint64_t h = (a * UINT64_C(11400714819323198485)) ^ (b * UINT64_C(14029467366897019727));
    h ^= h >> 33;
    h *= UINT64_C(0xff51afd7ed558ccd);
    h ^= h >> 33;
    return (size_t)h;
}

static RT_UNUSED void* rt_clone_lookup(const void* src, const void* tag) {
    rt_clone_table* t = g_rt_clone_table;
    if (t == NULL || t->len == 0 || src == NULL) {
        return NULL;
    }
    size_t mask = t->cap - 1;
    size_t idx = rt_clone_hash(src, tag) & mask;
    while (t->entries[idx].src != NULL) {
        if (t->entries[idx].src == src && t->entries[idx].tag == tag) {
            return t->entries[idx].dst;
        }
        idx = (idx + 1) & mask;
    }
    return NULL;
}

static RT_UNUSED void rt_clone_insert(const void* src, const void* tag, void* dst) {
    rt_clone_table* t = g_rt_clone_table;
    if (t == NULL || src == NULL) {
        return;
    }
    if (t->entries == NULL) {
        memset(t->inline_entries, 0, sizeof(t->inline_entries));
        t->entries = t->inline_entries;
        t->cap = 32;
        t->len = 0;
    } else if (t->len * 2 >= t->cap) {
        size_t new_cap = t->cap * 2;
        if (new_cap < t->cap || new_cap > SIZE_MAX / sizeof(rt_clone_entry)) {
            rt_runtime_fail("clone table overflow");
        }
        rt_clone_entry* next = (rt_clone_entry*)calloc(new_cap, sizeof(rt_clone_entry));
        if (next == NULL) {
            rt_runtime_fail("allocation failed");
        }
        size_t new_mask = new_cap - 1;
        for (size_t i = 0; i < t->cap; i++) {
            if (t->entries[i].src != NULL) {
                size_t idx = rt_clone_hash(t->entries[i].src, t->entries[i].tag) & new_mask;
                while (next[idx].src != NULL) {
                    idx = (idx + 1) & new_mask;
                }
                next[idx] = t->entries[i];
            }
        }
        if (t->entries != t->inline_entries) {
            free(t->entries);
        }
        t->entries = next;
        t->cap = new_cap;
    }
    size_t mask = t->cap - 1;
    size_t idx = rt_clone_hash(src, tag) & mask;
    while (t->entries[idx].src != NULL) {
        if (t->entries[idx].src == src && t->entries[idx].tag == tag) {
            t->entries[idx].dst = dst;
            return;
        }
        idx = (idx + 1) & mask;
    }
    t->entries[idx].src = src;
    t->entries[idx].tag = tag;
    t->entries[idx].dst = dst;
    t->len++;
}

static RT_UNUSED void* rt_arena_alloc(rt_arena* arena, size_t size) {
    if (size == 0) {
        return NULL;
    }
    size_t aligned_size = rt_arena_align_up(size);

    rt_arena_chunk* chunk = arena->chunks;
    if (chunk == NULL || aligned_size > chunk->cap - chunk->used) {
        chunk = rt_arena_take_chunk(arena, aligned_size);
        chunk->next = arena->chunks;
        arena->chunks = chunk;
    }

    void* data = (uint8_t*)chunk->data + chunk->used;
    chunk->used += aligned_size;
    RT_ASAN_UNPOISON(data, size);
    return data;
}

static RT_UNUSED size_t rt_checked_count(int64_t count, const char* what) {
    if (count < 0) {
        fprintf(stderr, "trux runtime error: %s must be non-negative, got %" PRId64 "\n", what, count);
        exit(1);
    }
    return (size_t)count;
}

static RT_UNUSED size_t rt_checked_positive_count(int64_t count, const char* what) {
    if (count <= 0) {
        fprintf(stderr, "trux runtime error: %s must be positive, got %" PRId64 "\n", what, count);
        exit(1);
    }
    return (size_t)count;
}

static RT_UNUSED int64_t rt_checked_len_i64(size_t len) {
    if (len > (size_t)INT64_MAX) {
        rt_runtime_fail("length too large");
    }
    return (int64_t)len;
}

static RT_UNUSED size_t rt_checked_bytes(size_t count, size_t elem_size) {
    if (elem_size != 0 && count > SIZE_MAX / elem_size) {
        rt_runtime_fail("allocation size overflow");
    }
    return count * elem_size;
}

static RT_UNUSED void* rt_arena_alloc_count(rt_arena* arena, size_t count, size_t elem_size, bool zeroed) {
    size_t bytes = rt_checked_bytes(count, elem_size);
    void* data = rt_arena_alloc(arena, bytes);
    if (zeroed && data != NULL) {
        memset(data, 0, bytes);
    }
    return data;
}

static RT_UNUSED size_t rt_check_index(size_t len, int64_t index) {
    if (index < 0 || (uint64_t)index >= len) {
        fprintf(stderr, "trux runtime error: index %" PRId64 " out of bounds for length %zu\n", index, len);
        exit(1);
    }
    return (size_t)index;
}

static RT_UNUSED rt_range rt_check_slice(size_t len, bool has_start, int64_t start_value, bool has_end, int64_t end_value) {
    int64_t start = has_start ? start_value : 0;
    int64_t end = has_end ? end_value : rt_checked_len_i64(len);
    if (start < 0 || end < 0 || start > end || (uint64_t)end > len) {
        fprintf(stderr, "trux runtime error: slice %" PRId64 ":%" PRId64 " out of bounds for length %zu\n", start, end, len);
        exit(1);
    }
    return RT_LIT(rt_range, (size_t)start, (size_t)end);
}

static RT_UNUSED void rt_check_string(rt_string value) {
    if (value.len > 0 && value.data == NULL) {
        rt_runtime_fail("invalid string: non-zero length with NULL data");
    }
}

static RT_UNUSED void rt_assert_fail(rt_string message) {
    rt_check_string(message);
    fprintf(stderr, "trux runtime error: assertion failed: ");
    if (message.len > 0 && fwrite(message.data, 1, message.len, stderr) != message.len) {
        rt_runtime_fail("write failed");
    }
    fputc('\n', stderr);
    exit(1);
}

static RT_UNUSED void rt_assert_fail_at(rt_string message, const char* file, int line, int column) {
    rt_check_string(message);
    fprintf(stderr, "trux runtime error: assertion failed: ");
    if (message.len > 0 && fwrite(message.data, 1, message.len, stderr) != message.len) {
        rt_runtime_fail("write failed");
    }
    fprintf(stderr, "\n  at %s:%d:%d\n", file, line, column);
    exit(1);
}

static RT_UNUSED void* rt_check_not_null_at(const void* ptr, const char* file, int line, int column) {
    if (ptr == NULL) {
        if (file != NULL && file[0] != '\0' && line > 0) {
            fprintf(stderr, "trux runtime error: nil pointer dereference\n  at %s:%d:%d\n", file, line, column);
        } else {
            fprintf(stderr, "trux runtime error: nil pointer dereference\n");
        }
        exit(1);
    }
    return (void*)ptr;
}

static RT_UNUSED void rt_check_array_like(const void* data, size_t len, const char* what) {
    if (len > 0 && data == NULL) {
        fprintf(stderr, "trux runtime error: invalid %s: non-zero length with NULL data\n", what);
        exit(1);
    }
}

static RT_UNUSED void rt_byte_buffer_init(rt_byte_buffer* buffer) {
    buffer->data = NULL;
    buffer->len = 0;
    buffer->cap = 0;
}

static RT_UNUSED void rt_byte_buffer_free(rt_byte_buffer* buffer) {
    free(buffer->data);
    buffer->data = NULL;
    buffer->len = 0;
    buffer->cap = 0;
}

static RT_UNUSED void rt_byte_buffer_reserve(rt_byte_buffer* buffer, size_t needed) {
    if (needed <= buffer->cap) {
        return;
    }

    size_t cap = buffer->cap == 0 ? (size_t)128 : buffer->cap;
    while (cap < needed) {
        if (cap > SIZE_MAX / 2) {
            rt_runtime_fail("buffer size overflow");
        }
        cap *= 2;
    }

    uint8_t* data = (uint8_t*)realloc(buffer->data, cap);
    if (data == NULL) {
        rt_runtime_fail("allocation failed");
    }
    buffer->data = data;
    buffer->cap = cap;
}

static RT_UNUSED void rt_byte_buffer_append_byte(rt_byte_buffer* buffer, uint8_t value) {
    if (buffer->len == SIZE_MAX) {
        rt_runtime_fail("buffer size overflow");
    }
    rt_byte_buffer_reserve(buffer, buffer->len + 1);
    buffer->data[buffer->len] = value;
    buffer->len++;
}

static RT_UNUSED void rt_byte_buffer_append_bytes(rt_byte_buffer* buffer, const uint8_t* data, size_t len) {
    if (len == 0) {
        return;
    }
    if (data == NULL) {
        rt_runtime_fail("invalid bytes: non-zero length with NULL data");
    }
    if (buffer->len > SIZE_MAX - len) {
        rt_runtime_fail("buffer size overflow");
    }
    rt_byte_buffer_reserve(buffer, buffer->len + len);
    memcpy(buffer->data + buffer->len, data, len);
    buffer->len += len;
}

static RT_UNUSED rt_string rt_byte_buffer_to_string(rt_arena* arena, const rt_byte_buffer* buffer) {
    if (buffer->len == 0) {
        return RT_LIT(rt_string, NULL, 0);
    }
    uint8_t* data = (uint8_t*)rt_arena_alloc(arena, buffer->len);
    memcpy(data, buffer->data, buffer->len);
    return RT_LIT(rt_string, data, buffer->len);
}

static RT_UNUSED rt_string rt_string_trim_ascii(rt_string value) {
    rt_check_string(value);
    size_t start = 0;
    size_t end = value.len;
    while (start < end && isspace((unsigned char)value.data[start])) {
        start++;
    }
    while (end > start && isspace((unsigned char)value.data[end - 1])) {
        end--;
    }
    return RT_LIT(rt_string, value.data == NULL ? NULL : value.data + start, end - start);
}

static RT_UNUSED bool rt_string_equal_c(rt_string value, const char* text) {
    size_t len = strlen(text);
    rt_check_string(value);
    return value.len == len && (len == 0 || memcmp(value.data, text, len) == 0);
}

static RT_UNUSED char* rt_string_to_c_string(rt_string value, const char* what) {
    rt_check_string(value);
    if (value.len == SIZE_MAX) {
        rt_runtime_fail("string length overflow");
    }
    for (size_t i = 0; i < value.len; i++) {
        if (value.data[i] == 0) {
            fprintf(stderr, "trux runtime error: %s contains NUL byte\n", what);
            exit(1);
        }
    }
    char* out = (char*)malloc(value.len + 1);
    if (out == NULL) {
        rt_runtime_fail("allocation failed");
    }
    if (value.len > 0) {
        memcpy(out, value.data, value.len);
    }
    out[value.len] = 0;
    return out;
}

static RT_UNUSED void rt_file_fail(const char* operation, const char* path) {
    fprintf(stderr, "trux runtime error: cannot %s %s: %s\n", operation, path, strerror(errno));
    exit(1);
}

static RT_UNUSED rt_string rt_read_line(rt_arena* arena) {
    rt_byte_buffer buffer;
    rt_byte_buffer_init(&buffer);

    for (;;) {
        int ch = fgetc(stdin);
        if (ch == EOF) {
            if (ferror(stdin)) {
                rt_runtime_fail("read failed");
            }
            break;
        }
        if (ch == '\n') {
            break;
        }
        rt_byte_buffer_append_byte(&buffer, (uint8_t)ch);
    }

    if (buffer.len > 0 && buffer.data[buffer.len - 1] == '\r') {
        buffer.len--;
    }

    rt_string line = rt_byte_buffer_to_string(arena, &buffer);
    rt_byte_buffer_free(&buffer);
    return line;
}

static RT_UNUSED int64_t rt_read_int(rt_arena* arena) {
    rt_string line = rt_string_trim_ascii(rt_read_line(arena));
    char* text = rt_string_to_c_string(line, "integer input");
    errno = 0;
    char* end = NULL;
    long long value = strtoll(text, &end, 10);
    if (errno == ERANGE || end == text || *end != 0) {
        free(text);
        rt_runtime_fail("invalid int input");
    }
    free(text);
    return (int64_t)value;
}

static RT_UNUSED double rt_read_float(rt_arena* arena) {
    rt_string line = rt_string_trim_ascii(rt_read_line(arena));
    char* text = rt_string_to_c_string(line, "float input");
    errno = 0;
    char* end = NULL;
    double value = strtod(text, &end);
    if (errno == ERANGE || end == text || *end != 0) {
        free(text);
        rt_runtime_fail("invalid float input");
    }
    free(text);
    return value;
}

static RT_UNUSED bool rt_read_bool(rt_arena* arena) {
    rt_string line = rt_string_trim_ascii(rt_read_line(arena));
    if (rt_string_equal_c(line, "true")) {
        return true;
    }
    if (rt_string_equal_c(line, "false")) {
        return false;
    }
    rt_runtime_fail("invalid bool input");
    return false;
}

static RT_UNUSED int64_t rt_time_from_timespec_millis(struct timespec ts) {
    return (int64_t)ts.tv_sec * 1000 + (int64_t)(ts.tv_nsec / 1000000);
}

static RT_UNUSED int64_t rt_time_from_timespec_nanos(struct timespec ts) {
    return (int64_t)ts.tv_sec * 1000000000 + (int64_t)ts.tv_nsec;
}

static RT_UNUSED int rt_clock_realtime(struct timespec* ts) {
#if defined(__CUDA_ARCH__)
    (void)ts;
    return -1;
#else
    return clock_gettime(CLOCK_REALTIME, ts);
#endif
}

static RT_UNUSED int rt_clock_monotonic(struct timespec* ts) {
#if defined(__CUDA_ARCH__)
    (void)ts;
    return -1;
#else
    return clock_gettime(CLOCK_MONOTONIC, ts);
#endif
}

static RT_UNUSED int64_t rt_time_now_unix_millis(void) {
    struct timespec ts;
    if (rt_clock_realtime(&ts) != 0) {
        rt_runtime_fail("clock_gettime failed");
    }
    return rt_time_from_timespec_millis(ts);
}

static RT_UNUSED int64_t rt_time_monotonic_nanos(void) {
    struct timespec ts;
    if (rt_clock_monotonic(&ts) != 0) {
        rt_runtime_fail("clock_gettime failed");
    }
    return rt_time_from_timespec_nanos(ts);
}

static RT_UNUSED void rt_time_sleep_millis(int64_t millis) {
    size_t checked = rt_checked_count(millis, "sleep milliseconds");
#if defined(__CUDA_ARCH__)
    (void)checked;
#else
    struct timespec remaining;
    remaining.tv_sec = (time_t)(checked / 1000);
    remaining.tv_nsec = (long)((checked % 1000) * 1000000);
    while (nanosleep(&remaining, &remaining) != 0) {
        if (errno != EINTR) {
            rt_runtime_fail("sleep failed");
        }
    }
#endif
}

static RT_UNUSED trux_tuple_string_error rt_read_file(rt_arena* arena, rt_string path) {
    char* c_path = rt_string_to_c_string(path, "file path");
    FILE* file = fopen(c_path, "rb");
    if (file == NULL) {
        free(c_path);
        return RT_LIT(trux_tuple_string_error, RT_LIT(rt_string, NULL, 0), rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"failed to open file for reading", 31)));
    }
    if (fseek(file, 0, SEEK_END) != 0) {
        fclose(file);
        free(c_path);
        return RT_LIT(trux_tuple_string_error, RT_LIT(rt_string, NULL, 0), rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"failed to seek file", 19)));
    }
    long file_size = ftell(file);
    if (file_size < 0) {
        fclose(file);
        free(c_path);
        return RT_LIT(trux_tuple_string_error, RT_LIT(rt_string, NULL, 0), rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"failed to tell file size", 24)));
    }
    if (fseek(file, 0, SEEK_SET) != 0) {
        fclose(file);
        free(c_path);
        return RT_LIT(trux_tuple_string_error, RT_LIT(rt_string, NULL, 0), rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"failed to rewind file", 21)));
    }

    size_t size = (size_t)file_size;
    uint8_t* data = NULL;
    if (size > 0) {
        data = (uint8_t*)rt_arena_alloc(arena, size);
        if (fread(data, 1, size, file) != size) {
            fclose(file);
            free(c_path);
            return RT_LIT(trux_tuple_string_error, RT_LIT(rt_string, NULL, 0), rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"read failed", 11)));
        }
    }
    if (fclose(file) != 0) {
        free(c_path);
        return RT_LIT(trux_tuple_string_error, RT_LIT(rt_string, NULL, 0), rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"failed to close file", 20)));
    }
    free(c_path);
    return RT_LIT(trux_tuple_string_error, RT_LIT(rt_string, data, size), NULL);
}

static RT_UNUSED rt_error rt_write_file(rt_arena* arena, rt_string path, rt_string contents) {
    char* c_path = rt_string_to_c_string(path, "file path");
    FILE* file = fopen(c_path, "wb");
    if (file == NULL) {
        free(c_path);
        return rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"failed to open file for writing", 31));
    }

    if (contents.len > 0) {
        if (fwrite(contents.data, 1, contents.len, file) != contents.len) {
            fclose(file);
            free(c_path);
            return rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"failed to write file contents", 29));
        }
    }
    if (fclose(file) != 0) {
        free(c_path);
        return rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"failed to close file after writing", 34));
    }
    free(c_path);
    return NULL;
}

static RT_UNUSED void rt_print_int(int64_t value) {
    printf("%" PRId64, value);
}

static RT_UNUSED void rt_print_float(double value) {
    printf("%.15g", value);
}

static RT_UNUSED void rt_print_string(rt_string value) {
    if (value.len == 0) {
        return;
    }
    rt_check_string(value);
    if (fwrite(value.data, 1, value.len, stdout) != value.len) {
        rt_runtime_fail("write failed");
    }
}

static RT_UNUSED void rt_print_bool(bool value) {
    printf("%s", value ? "true" : "false");
}

static RT_UNUSED void rt_print_newline(void) {
    putchar('\n');
}

static RT_UNUSED bool rt_string_equal(rt_string left, rt_string right) {
    rt_check_string(left);
    rt_check_string(right);
    if (left.len != right.len) {
        return false;
    }
    if (left.len == 0) {
        return true;
    }
    return memcmp(left.data, right.data, left.len) == 0;
}

static RT_UNUSED rt_string rt_string_concat(rt_arena* arena, rt_string left, rt_string right) {
    if (left.len > SIZE_MAX - right.len) {
        rt_runtime_fail("string length overflow");
    }

    size_t len = left.len + right.len;
    if (len == 0) {
        return RT_LIT(rt_string, NULL, 0);
    }

    uint8_t* data = (uint8_t*)rt_arena_alloc(arena, len);
    if (left.len > 0) {
        rt_check_string(left);
        memcpy(data, left.data, left.len);
    }
    if (right.len > 0) {
        rt_check_string(right);
        memcpy(data + left.len, right.data, right.len);
    }
    return RT_LIT(rt_string, data, len);
}

static RT_UNUSED rt_string rt_string_clone(rt_arena* arena, rt_string value) {
    if (value.len == 0) {
        return RT_LIT(rt_string, NULL, 0);
    }
    rt_check_string(value);
    uint8_t* data = (uint8_t*)rt_arena_alloc(arena, value.len);
    memcpy(data, value.data, value.len);
    return RT_LIT(rt_string, data, value.len);
}

typedef struct trux_string_builder {
    uint8_t* data;
    size_t len;
    size_t cap;
} trux_string_builder;

static RT_UNUSED void rt_string_builder_free(void* raw) {
    trux_string_builder* b = (trux_string_builder*)raw;
    if (b != NULL) {
        free(b->data);
        b->data = NULL;
        b->len = 0;
        b->cap = 0;
    }
}

static RT_UNUSED trux_string_builder* rt_string_builder_new(rt_arena* arena) {
    trux_string_builder* b = (trux_string_builder*)rt_arena_alloc(arena, sizeof(trux_string_builder));
    b->data = NULL;
    b->len = 0;
    b->cap = 0;
    rt_list_allocation* node = (rt_list_allocation*)malloc(sizeof(rt_list_allocation));
    if (node == NULL) {
        rt_runtime_fail("allocation failed");
    }
    rt_arena_track_list(arena, node, b, rt_string_builder_free);
    return b;
}

static RT_UNUSED void rt_string_builder_reserve(trux_string_builder* b, size_t needed) {
    if (needed <= b->cap) {
        return;
    }
    size_t next_cap = b->cap == 0 ? 64 : b->cap;
    while (next_cap < needed) {
        if (next_cap > SIZE_MAX / 2) {
            next_cap = needed;
            break;
        }
        next_cap *= 2;
    }
    uint8_t* next = (uint8_t*)realloc(b->data, next_cap);
    if (next == NULL) {
        rt_runtime_fail("allocation failed");
    }
    b->data = next;
    b->cap = next_cap;
}

static RT_UNUSED void rt_string_builder_append(rt_arena* arena, trux_string_builder* b, rt_string value) {
    (void)arena;
    if (b == NULL) {
        rt_runtime_fail("nil string builder");
    }
    if (value.len == 0) {
        return;
    }
    rt_check_string(value);
    if (b->len > SIZE_MAX - value.len) {
        rt_runtime_fail("string builder size overflow");
    }
    size_t next_len = b->len + value.len;
    rt_string_builder_reserve(b, next_len);
    memcpy(b->data + b->len, value.data, value.len);
    b->len = next_len;
}

static RT_UNUSED rt_string rt_string_builder_build(rt_arena* arena, trux_string_builder* b) {
    if (b == NULL) {
        rt_runtime_fail("nil string builder");
    }
    if (b->len == 0) {
        return RT_LIT(rt_string, NULL, 0);
    }
    uint8_t* data = (uint8_t*)rt_arena_alloc(arena, b->len);
    memcpy(data, b->data, b->len);
    return RT_LIT(rt_string, data, b->len);
}

static RT_UNUSED int64_t rt_string_builder_len(rt_arena* arena, trux_string_builder* b) {
    (void)arena;
    if (b == NULL) {
        rt_runtime_fail("nil string builder");
    }
    return rt_checked_len_i64(b->len);
}

static RT_UNUSED void rt_string_builder_reset(rt_arena* arena, trux_string_builder* b) {
    (void)arena;
    if (b == NULL) {
        rt_runtime_fail("nil string builder");
    }
    b->len = 0;
}

static RT_UNUSED trux_string_builder* rt_string_builder_clone(rt_arena* arena, trux_string_builder* b) {
    if (b == NULL) {
        return NULL;
    }
    static const uint8_t trux_clone_tag = 0;
    rt_clone_guard _cg;
    rt_clone_enter(&_cg);
    trux_string_builder* existing = (trux_string_builder*)rt_clone_lookup(b, &trux_clone_tag);
    if (existing != NULL) {
        rt_clone_leave(&_cg);
        return existing;
    }
    trux_string_builder* copy = rt_string_builder_new(arena);
    rt_clone_insert(b, &trux_clone_tag, copy);
    if (b->len > 0) {
        rt_string_builder_reserve(copy, b->len);
        memcpy(copy->data, b->data, b->len);
        copy->len = b->len;
    }
    rt_clone_leave(&_cg);
    return copy;
}

static RT_UNUSED rt_string rt_string_index(rt_string value, int64_t index) {
    rt_check_string(value);
    size_t checked = rt_check_index(value.len, index);
    return RT_LIT(rt_string, value.data + checked, 1);
}

static RT_UNUSED rt_string rt_string_slice(rt_string value, bool has_start, int64_t start, bool has_end, int64_t end) {
    rt_check_string(value);
    rt_range range = rt_check_slice(value.len, has_start, start, has_end, end);
    const uint8_t* data = value.data == NULL ? NULL : value.data + range.start;
    return RT_LIT(rt_string, data, range.end - range.start);
}

static RT_UNUSED bool rt_string_contains(rt_string needle, rt_string haystack) {
    rt_check_string(needle);
    rt_check_string(haystack);
    if (needle.len == 0) {
        return true;
    }
    if (needle.len > haystack.len) {
        return false;
    }

    const uint8_t* cursor = haystack.data;
    size_t remaining = haystack.len;
    while (remaining >= needle.len) {
        const void* found = memchr(cursor, needle.data[0], remaining - needle.len + 1);
        if (found == NULL) {
            return false;
        }
        cursor = (const uint8_t*)found;
        if (memcmp(cursor, needle.data, needle.len) == 0) {
            return true;
        }
        cursor++;
        remaining = haystack.len - (size_t)(cursor - haystack.data);
    }

    return false;
}

static RT_UNUSED rt_error rt_error_new(rt_arena* arena, rt_string message) {
    rt_error err = (rt_error)rt_arena_alloc(arena, sizeof(rt_error_data));
    err->message = message;
    return err;
}

static RT_UNUSED rt_string rt_error_message(rt_error err) {
    if (err == NULL) {
        return RT_LIT(rt_string, (const uint8_t*)"", 0);
    }
    return err->message;
}

static RT_UNUSED rt_error rt_error_clone(rt_arena* arena, rt_error err) {
    if (err == NULL) {
        return NULL;
    }
    rt_error copied = (rt_error)rt_arena_alloc(arena, sizeof(rt_error_data));
    copied->message = rt_string_clone(arena, err->message);
    return copied;
}

#define rt_clone_error(ARENA, VALUE) rt_error_clone((ARENA), (VALUE))

static RT_UNUSED void rt_print_error(rt_error err) {
    if (err == NULL) {
        printf("<nil>");
    } else {
        rt_print_string(err->message);
    }
}

#define RT_CLONE_VALUE_int(ARENA, VALUE) (VALUE)
#define RT_CLONE_VALUE_float(ARENA, VALUE) (VALUE)
#define RT_CLONE_VALUE_bool(ARENA, VALUE) (VALUE)
#define RT_CLONE_VALUE_string(ARENA, VALUE) rt_string_clone((ARENA), (VALUE))
#define RT_CLONE_VALUE_error(ARENA, VALUE) rt_error_clone((ARENA), (VALUE))

#define RT_DEFINE_COLLECTIONS(NAME, CTYPE) \
typedef struct { \
    CTYPE* data; \
    size_t len; \
} rt_array_##NAME; \
typedef struct { \
    CTYPE* data; \
    size_t len; \
} rt_slice_##NAME; \
typedef struct rt_list_##NAME { \
    CTYPE* data; \
    size_t len; \
    size_t cap; \
    rt_arena* arena; \
} rt_list_##NAME; \
static RT_UNUSED rt_array_##NAME rt_array_##NAME##_from_values(rt_arena* arena, CTYPE const* values, size_t len) { \
    rt_check_array_like(values, len, "array values"); \
    CTYPE* data = (CTYPE*)rt_arena_alloc_count(arena, len, sizeof(CTYPE), false); \
    if (len > 0) { \
        memcpy(data, values, len * sizeof(CTYPE)); \
    } \
    return RT_LIT(rt_array_##NAME, data, len); \
} \
static RT_UNUSED rt_array_##NAME rt_array_##NAME##_clone(rt_arena* arena, rt_array_##NAME value) { \
    rt_check_array_like(value.data, value.len, "array"); \
    rt_clone_guard _cg; \
    rt_clone_enter(&_cg); \
    CTYPE* data = (CTYPE*)rt_arena_alloc_count(arena, value.len, sizeof(CTYPE), false); \
    for (size_t i = 0; i < value.len; i++) { \
        data[i] = RT_CLONE_VALUE_##NAME(arena, value.data[i]); \
    } \
    rt_clone_leave(&_cg); \
    return RT_LIT(rt_array_##NAME, data, value.len); \
} \
static RT_UNUSED rt_slice_##NAME rt_make_slice_##NAME(rt_arena* arena, int64_t count) { \
    size_t len = rt_checked_count(count, "slice length"); \
    CTYPE* data = (CTYPE*)rt_arena_alloc_count(arena, len, sizeof(CTYPE), true); \
    return RT_LIT(rt_slice_##NAME, data, len); \
} \
static RT_UNUSED rt_slice_##NAME rt_slice_##NAME##_clone(rt_arena* arena, rt_slice_##NAME value) { \
    rt_check_array_like(value.data, value.len, "slice"); \
    rt_clone_guard _cg; \
    rt_clone_enter(&_cg); \
    CTYPE* data = (CTYPE*)rt_arena_alloc_count(arena, value.len, sizeof(CTYPE), false); \
    for (size_t i = 0; i < value.len; i++) { \
        data[i] = RT_CLONE_VALUE_##NAME(arena, value.data[i]); \
    } \
    rt_clone_leave(&_cg); \
    return RT_LIT(rt_slice_##NAME, data, value.len); \
} \
static RT_UNUSED CTYPE rt_array_##NAME##_get(rt_array_##NAME value, int64_t index) { \
    rt_check_array_like(value.data, value.len, "array"); \
    return value.data[rt_check_index(value.len, index)]; \
} \
static RT_UNUSED CTYPE rt_slice_##NAME##_get(rt_slice_##NAME value, int64_t index) { \
    rt_check_array_like(value.data, value.len, "slice"); \
    return value.data[rt_check_index(value.len, index)]; \
} \
static RT_UNUSED CTYPE rt_list_##NAME##_get(rt_list_##NAME* value, int64_t index) { \
    rt_check_array_like(value->data, value->len, "list"); \
    return value->data[rt_check_index(value->len, index)]; \
} \
static RT_UNUSED CTYPE* rt_array_##NAME##_addr(rt_array_##NAME value, int64_t index) { \
    rt_check_array_like(value.data, value.len, "array"); \
    return &value.data[rt_check_index(value.len, index)]; \
} \
static RT_UNUSED CTYPE* rt_slice_##NAME##_addr(rt_slice_##NAME value, int64_t index) { \
    rt_check_array_like(value.data, value.len, "slice"); \
    return &value.data[rt_check_index(value.len, index)]; \
} \
static RT_UNUSED CTYPE* rt_list_##NAME##_addr(rt_list_##NAME* value, int64_t index) { \
    rt_check_array_like(value->data, value->len, "list"); \
    return &value->data[rt_check_index(value->len, index)]; \
} \
static RT_UNUSED void rt_array_##NAME##_set(rt_array_##NAME value, int64_t index, CTYPE elem) { \
    rt_check_array_like(value.data, value.len, "array"); \
    value.data[rt_check_index(value.len, index)] = elem; \
} \
static RT_UNUSED void rt_slice_##NAME##_set(rt_slice_##NAME value, int64_t index, CTYPE elem) { \
    rt_check_array_like(value.data, value.len, "slice"); \
    value.data[rt_check_index(value.len, index)] = elem; \
} \
static RT_UNUSED void rt_list_##NAME##_set(rt_list_##NAME* value, int64_t index, CTYPE elem) { \
    rt_check_array_like(value->data, value->len, "list"); \
    value->data[rt_check_index(value->len, index)] = elem; \
} \
static RT_UNUSED rt_slice_##NAME rt_array_##NAME##_slice(rt_array_##NAME value, bool has_start, int64_t start, bool has_end, int64_t end) { \
    rt_check_array_like(value.data, value.len, "array"); \
    rt_range range = rt_check_slice(value.len, has_start, start, has_end, end); \
    CTYPE* data = value.data == NULL ? NULL : value.data + range.start; \
    return RT_LIT(rt_slice_##NAME, data, range.end - range.start); \
} \
static RT_UNUSED rt_slice_##NAME rt_slice_##NAME##_slice(rt_slice_##NAME value, bool has_start, int64_t start, bool has_end, int64_t end) { \
    rt_check_array_like(value.data, value.len, "slice"); \
    rt_range range = rt_check_slice(value.len, has_start, start, has_end, end); \
    CTYPE* data = value.data == NULL ? NULL : value.data + range.start; \
    return RT_LIT(rt_slice_##NAME, data, range.end - range.start); \
} \
static RT_UNUSED rt_slice_##NAME rt_list_##NAME##_slice(rt_list_##NAME* value, bool has_start, int64_t start, bool has_end, int64_t end) { \
    rt_check_array_like(value->data, value->len, "list"); \
    rt_range range = rt_check_slice(value->len, has_start, start, has_end, end); \
    CTYPE* data = value->data == NULL ? NULL : value->data + range.start; \
    return RT_LIT(rt_slice_##NAME, data, range.end - range.start); \
} \
static RT_UNUSED void rt_list_##NAME##_free(void* ptr) { \
    rt_list_##NAME* list = (rt_list_##NAME*)ptr; \
    if (list->data != NULL) { \
        free(list->data); \
    } \
} \
static RT_UNUSED rt_list_##NAME* rt_list_##NAME##_new(rt_arena* arena, size_t cap) { \
    size_t offset = sizeof(rt_list_allocation); \
    size_t align = RT_ALIGNOF(rt_list_##NAME); \
    if (align > 1 && offset % align != 0) { \
        size_t padding = align - (offset % align); \
        if (offset > SIZE_MAX - padding) { \
            rt_runtime_fail("allocation size overflow"); \
        } \
        offset += padding; \
    } \
    if (offset > SIZE_MAX - sizeof(rt_list_##NAME)) { \
        rt_runtime_fail("allocation size overflow"); \
    } \
    uint8_t* block = (uint8_t*)malloc(offset + sizeof(rt_list_##NAME)); \
    if (block == NULL) { \
        rt_runtime_fail("allocation failed"); \
    } \
    rt_list_allocation* node = (rt_list_allocation*)block; \
    rt_list_##NAME* list = (rt_list_##NAME*)(block + offset); \
    list->data = NULL; \
    list->len = 0; \
    list->cap = cap; \
    list->arena = arena; \
    if (cap > 0) { \
        list->data = (CTYPE*)malloc(rt_checked_bytes(cap, sizeof(CTYPE))); \
        if (list->data == NULL) { \
            free(block); \
            rt_runtime_fail("allocation failed"); \
        } \
    } \
    rt_arena_track_list(arena, node, list, rt_list_##NAME##_free); \
    return list; \
} \
static RT_UNUSED rt_arena* rt_list_##NAME##_arena(rt_list_##NAME* list, rt_arena* fallback) { \
    return (list != NULL && list->arena != NULL) ? list->arena : fallback; \
} \
static RT_UNUSED rt_list_##NAME* rt_list_##NAME##_from_values(rt_arena* arena, CTYPE const* values, size_t len) { \
    rt_check_array_like(values, len, "list values"); \
    rt_list_##NAME* list = rt_list_##NAME##_new(arena, len); \
    if (len > 0) { \
        memcpy(list->data, values, len * sizeof(CTYPE)); \
    } \
    list->len = len; \
    return list; \
} \
static RT_UNUSED rt_list_##NAME* rt_list_##NAME##_clone(rt_arena* arena, rt_list_##NAME* value) { \
    rt_check_array_like(value->data, value->len, "list"); \
    static const uint8_t trux_clone_tag = 0; \
    rt_clone_guard _cg; \
    rt_clone_enter(&_cg); \
    rt_list_##NAME* existing = (rt_list_##NAME*)rt_clone_lookup(value, &trux_clone_tag); \
    if (existing != NULL) { \
        rt_clone_leave(&_cg); \
        return existing; \
    } \
    rt_list_##NAME* list = rt_list_##NAME##_new(arena, value->len); \
    rt_clone_insert(value, &trux_clone_tag, list); \
    for (size_t i = 0; i < value->len; i++) { \
        list->data[i] = RT_CLONE_VALUE_##NAME(arena, value->data[i]); \
    } \
    list->len = value->len; \
    rt_clone_leave(&_cg); \
    return list; \
} \
static RT_UNUSED void rt_list_##NAME##_append(rt_list_##NAME* list, CTYPE elem) { \
    rt_check_array_like(list->data, list->len, "list"); \
    if (list->len == list->cap) { \
        size_t new_cap = list->cap == 0 ? 4 : list->cap * 2; \
        if (new_cap < list->cap || new_cap > SIZE_MAX / sizeof(CTYPE)) { \
            rt_runtime_fail("list capacity overflow"); \
        } \
        CTYPE* data = (CTYPE*)realloc(list->data, new_cap * sizeof(CTYPE)); \
        if (data == NULL) { \
            rt_runtime_fail("allocation failed"); \
        } \
        list->data = data; \
        list->cap = new_cap; \
    } \
    list->data[list->len] = elem; \
    list->len++; \
}

RT_DEFINE_COLLECTIONS(int, int64_t)
RT_DEFINE_COLLECTIONS(float, double)
RT_DEFINE_COLLECTIONS(bool, bool)
RT_DEFINE_COLLECTIONS(string, rt_string)

static RT_UNUSED uint64_t rt_hash_int(int64_t key) {
    uint64_t x = (uint64_t)key;
    x = (x ^ (x >> 30)) * UINT64_C(0xbf58476d1ce4e5b9);
    x = (x ^ (x >> 27)) * UINT64_C(0x94d049bb133111eb);
    return x ^ (x >> 31);
}

static RT_UNUSED bool rt_eq_int(int64_t a, int64_t b) {
    return a == b;
}

static RT_UNUSED uint64_t rt_hash_bool(bool key) {
    return key ? UINT64_C(0x9e3779b97f4a7c15) : UINT64_C(0xcbf29ce484222325);
}

static RT_UNUSED bool rt_eq_bool(bool a, bool b) {
    return a == b;
}

static RT_UNUSED uint64_t rt_hash_string(rt_string key) {
    rt_check_string(key);
    uint64_t hash = UINT64_C(14695981039346656037);
    for (size_t i = 0; i < key.len; i++) {
        hash ^= (uint64_t)key.data[i];
        hash *= UINT64_C(1099511628211);
    }
    return hash;
}

static RT_UNUSED bool rt_eq_string(rt_string a, rt_string b) {
    return rt_string_equal(a, b);
}

static RT_UNUSED uint64_t rt_hash_ptr(const void* key) {
    uint64_t x = (uint64_t)(uintptr_t)key;
    x = (x ^ (x >> 30)) * UINT64_C(0xbf58476d1ce4e5b9);
    x = (x ^ (x >> 27)) * UINT64_C(0x94d049bb133111eb);
    return x ^ (x >> 31);
}

static RT_UNUSED bool rt_eq_ptr(const void* a, const void* b) {
    return a == b;
}

#define RT_DEFINE_MAP(NAME, KEY_NAME, KEY_CTYPE, VAL_NAME, VAL_CTYPE, KEY_EQ_FN, KEY_HASH_FN, ZERO_VAL) \
typedef struct { \
    uint64_t hash; \
    KEY_CTYPE key; \
    VAL_CTYPE value; \
    bool deleted; \
} rt_map_entry_##NAME; \
typedef struct rt_map_##NAME { \
    rt_map_entry_##NAME* entries; \
    size_t* buckets; \
    size_t len; \
    size_t entries_len; \
    size_t entries_cap; \
    size_t bucket_cap; \
    rt_arena* arena; \
} rt_map_##NAME; \
static RT_UNUSED void rt_map_##NAME##_free(void* ptr) { \
    rt_map_##NAME* m = (rt_map_##NAME*)ptr; \
    if (m->entries != NULL) { \
        free(m->entries); \
    } \
    if (m->buckets != NULL) { \
        free(m->buckets); \
    } \
} \
static RT_UNUSED void rt_map_##NAME##_rehash(rt_map_##NAME* m, size_t min_bucket_cap) { \
    size_t new_bucket_cap = m->bucket_cap == 0 ? 8 : m->bucket_cap; \
    while (new_bucket_cap < min_bucket_cap) { \
        if (new_bucket_cap > SIZE_MAX / 2) { \
            rt_runtime_fail("map capacity overflow"); \
        } \
        new_bucket_cap *= 2; \
    } \
    size_t* new_buckets = m->buckets; \
    if (new_bucket_cap != m->bucket_cap) { \
        new_buckets = (size_t*)malloc(rt_checked_bytes(new_bucket_cap, sizeof(size_t))); \
        if (new_buckets == NULL) { \
            rt_runtime_fail("allocation failed"); \
        } \
        if (m->buckets != NULL) free(m->buckets); \
    } \
    memset(new_buckets, 0, new_bucket_cap * sizeof(size_t)); \
    size_t write_idx = 0; \
    size_t mask = new_bucket_cap - 1; \
    for (size_t i = 0; i < m->entries_len; i++) { \
        if (m->entries[i].deleted) { \
            continue; \
        } \
        if (write_idx != i) { \
            m->entries[write_idx] = m->entries[i]; \
        } \
        size_t b = (size_t)m->entries[write_idx].hash & mask; \
        while (new_buckets[b] != 0) { \
            b = (b + 1) & mask; \
        } \
        new_buckets[b] = write_idx + 1; \
        write_idx++; \
    } \
    m->entries_len = write_idx; \
    m->buckets = new_buckets; \
    m->bucket_cap = new_bucket_cap; \
} \
static RT_UNUSED rt_map_##NAME* rt_map_##NAME##_new(rt_arena* arena, int64_t initial_cap) { \
    size_t cap = rt_checked_count(initial_cap, "map capacity"); \
    size_t offset = sizeof(rt_list_allocation); \
    size_t align = RT_ALIGNOF(rt_map_##NAME); \
    if (align > 1 && offset % align != 0) { \
        size_t padding = align - (offset % align); \
        if (offset > SIZE_MAX - padding) { \
            rt_runtime_fail("allocation size overflow"); \
        } \
        offset += padding; \
    } \
    if (offset > SIZE_MAX - sizeof(rt_map_##NAME)) { \
        rt_runtime_fail("allocation size overflow"); \
    } \
    uint8_t* block = (uint8_t*)malloc(offset + sizeof(rt_map_##NAME)); \
    if (block == NULL) { \
        rt_runtime_fail("allocation failed"); \
    } \
    rt_list_allocation* node = (rt_list_allocation*)block; \
    rt_map_##NAME* m = (rt_map_##NAME*)(block + offset); \
    m->entries = NULL; \
    m->buckets = NULL; \
    m->len = 0; \
    m->entries_len = 0; \
    m->entries_cap = 0; \
    m->bucket_cap = 0; \
    m->arena = arena; \
    rt_arena_track_list(arena, node, m, rt_map_##NAME##_free); \
    if (cap > 0) { \
        m->entries = (rt_map_entry_##NAME*)malloc(rt_checked_bytes(cap, sizeof(rt_map_entry_##NAME))); \
        if (m->entries == NULL) { \
            rt_runtime_fail("allocation failed"); \
        } \
        m->entries_cap = cap; \
        if (cap > SIZE_MAX / 2) { \
            rt_runtime_fail("map capacity overflow"); \
        } \
        rt_map_##NAME##_rehash(m, cap * 2); \
    } \
    return m; \
} \
static RT_UNUSED rt_arena* rt_map_##NAME##_arena(rt_map_##NAME* m, rt_arena* fallback) { \
    return (m != NULL && m->arena != NULL) ? m->arena : fallback; \
} \
static RT_UNUSED bool rt_map_##NAME##_find_bucket(rt_map_##NAME* m, KEY_CTYPE key, uint64_t hash, size_t* out_bucket) { \
    if (m == NULL || m->bucket_cap == 0) { \
        return false; \
    } \
    size_t mask = m->bucket_cap - 1; \
    size_t b = (size_t)hash & mask; \
    size_t first_tombstone = SIZE_MAX; \
    for (;;) { \
        size_t slot = m->buckets[b]; \
        if (slot == 0) { \
            if (out_bucket != NULL) { \
                *out_bucket = (first_tombstone != SIZE_MAX) ? first_tombstone : b; \
            } \
            return false; \
        } \
        if (slot == SIZE_MAX) { \
            if (first_tombstone == SIZE_MAX) { \
                first_tombstone = b; \
            } \
        } else { \
            rt_map_entry_##NAME* e = &m->entries[slot - 1]; \
            if (!e->deleted && e->hash == hash && KEY_EQ_FN(e->key, key)) { \
                if (out_bucket != NULL) { \
                    *out_bucket = b; \
                } \
                return true; \
            } \
        } \
        b = (b + 1) & mask; \
    } \
} \
static RT_UNUSED int64_t rt_map_##NAME##_len(rt_map_##NAME* m) { \
    if (m == NULL) { \
        return 0; \
    } \
    return rt_checked_len_i64(m->len); \
} \
static RT_UNUSED VAL_CTYPE rt_map_##NAME##_get(rt_map_##NAME* m, KEY_CTYPE key) { \
    uint64_t hash = KEY_HASH_FN(key); \
    size_t b = 0; \
    if (rt_map_##NAME##_find_bucket(m, key, hash, &b)) { \
        return m->entries[m->buckets[b] - 1].value; \
    } \
    return ZERO_VAL; \
} \
static RT_UNUSED VAL_CTYPE rt_map_##NAME##_get_ok(rt_map_##NAME* m, KEY_CTYPE key, bool* out_ok) { \
    uint64_t hash = KEY_HASH_FN(key); \
    size_t b = 0; \
    if (rt_map_##NAME##_find_bucket(m, key, hash, &b)) { \
        if (out_ok != NULL) { \
            *out_ok = true; \
        } \
        return m->entries[m->buckets[b] - 1].value; \
    } \
    if (out_ok != NULL) { \
        *out_ok = false; \
    } \
    return ZERO_VAL; \
} \
static RT_UNUSED void rt_map_##NAME##_set(rt_map_##NAME* m, KEY_CTYPE key, VAL_CTYPE value) { \
    if (m == NULL) { \
        rt_runtime_fail("assignment to entry in nil map"); \
    } \
    uint64_t hash = KEY_HASH_FN(key); \
    size_t b = 0; \
    if (rt_map_##NAME##_find_bucket(m, key, hash, &b)) { \
        m->entries[m->buckets[b] - 1].value = value; \
        return; \
    } \
    if (m->entries_len >= m->bucket_cap / 2) { \
        /* Compact in place when at least half the entries are tombstones. */ \
        size_t cap = m->len <= m->bucket_cap / 4 ? m->bucket_cap : m->bucket_cap * 2; \
        rt_map_##NAME##_rehash(m, cap); \
        rt_map_##NAME##_find_bucket(m, key, hash, &b); \
    } \
    if (m->entries_len == m->entries_cap) { \
        size_t new_cap = m->entries_cap == 0 ? 4 : m->entries_cap * 2; \
        if (new_cap < m->entries_cap || new_cap > SIZE_MAX / sizeof(rt_map_entry_##NAME)) { \
            rt_runtime_fail("map capacity overflow"); \
        } \
        rt_map_entry_##NAME* data = (rt_map_entry_##NAME*)realloc(m->entries, new_cap * sizeof(rt_map_entry_##NAME)); \
        if (data == NULL) { \
            rt_runtime_fail("allocation failed"); \
        } \
        m->entries = data; \
        m->entries_cap = new_cap; \
    } \
    size_t idx = m->entries_len++; \
    m->entries[idx] = RT_LIT(rt_map_entry_##NAME, hash, key, value, false); \
    m->buckets[b] = idx + 1; \
    m->len++; \
} \
static RT_UNUSED void rt_map_##NAME##_delete(rt_map_##NAME* m, KEY_CTYPE key) { \
    if (m == NULL || m->len == 0) { \
        return; \
    } \
    uint64_t hash = KEY_HASH_FN(key); \
    size_t b = 0; \
    if (rt_map_##NAME##_find_bucket(m, key, hash, &b)) { \
        size_t idx = m->buckets[b] - 1; \
        m->entries[idx].deleted = true; \
        m->buckets[b] = SIZE_MAX; \
        m->len--; \
    } \
} \
static RT_UNUSED rt_map_##NAME* rt_map_##NAME##_clone(rt_arena* arena, rt_map_##NAME* value) { \
    if (value == NULL) { \
        return rt_map_##NAME##_new(arena, 0); \
    } \
    static const uint8_t trux_clone_tag = 0; \
    rt_clone_guard _cg; \
    rt_clone_enter(&_cg); \
    rt_map_##NAME* existing = (rt_map_##NAME*)rt_clone_lookup(value, &trux_clone_tag); \
    if (existing != NULL) { \
        rt_clone_leave(&_cg); \
        return existing; \
    } \
    rt_map_##NAME* copy = rt_map_##NAME##_new(arena, rt_checked_len_i64(value->len)); \
    rt_clone_insert(value, &trux_clone_tag, copy); \
    for (size_t i = 0; i < value->entries_len; i++) { \
        if (!value->entries[i].deleted) { \
            KEY_CTYPE k = RT_CLONE_VALUE_##KEY_NAME(arena, value->entries[i].key); \
            VAL_CTYPE v = RT_CLONE_VALUE_##VAL_NAME(arena, value->entries[i].value); \
            rt_map_##NAME##_set(copy, k, v); \
        } \
    } \
    rt_clone_leave(&_cg); \
    return copy; \
}

#define RT_DEFINE_MAP_LISTS(NAME, KEY_NAME, KEY_CTYPE, VAL_NAME, VAL_CTYPE) \
static RT_UNUSED rt_list_##KEY_NAME* rt_map_##NAME##_keys(rt_arena* arena, rt_map_##NAME* m) { \
    rt_list_##KEY_NAME* out = rt_list_##KEY_NAME##_new(arena, m == NULL ? 0 : m->len); \
    if (m != NULL) { \
        for (size_t i = 0; i < m->entries_len; i++) { \
            if (!m->entries[i].deleted) { \
                rt_list_##KEY_NAME##_append(out, m->entries[i].key); \
            } \
        } \
    } \
    return out; \
} \
static RT_UNUSED rt_list_##VAL_NAME* rt_map_##NAME##_values(rt_arena* arena, rt_map_##NAME* m) { \
    rt_list_##VAL_NAME* out = rt_list_##VAL_NAME##_new(arena, m == NULL ? 0 : m->len); \
    if (m != NULL) { \
        for (size_t i = 0; i < m->entries_len; i++) { \
            if (!m->entries[i].deleted) { \
                rt_list_##VAL_NAME##_append(out, m->entries[i].value); \
            } \
        } \
    } \
    return out; \
}

typedef struct {
    rt_list_string* f0;
    rt_error f1;
} trux_tuple_list_string_error;

typedef struct {
    rt_slice_int f0;
    rt_error f1;
} trux_tuple_slice_int_error;

#define RT_TXM_MAX_TENSORS 256
#define RT_TXM_MAX_NAME 64
#define RT_GPU_MAX_WORKSPACES 16
#define RT_TXM_DTYPE_INT 1u
#define RT_TXM_DTYPE_FLOAT 2u

typedef struct {
    char name[RT_TXM_MAX_NAME];
    uint32_t name_len;
    uint32_t dtype;
    uint32_t rank;
    uint64_t dims[4];
    uint64_t count;
    void* host;
    double scalar;
    void* device;
} rt_txm_tensor;

typedef struct {
    int loaded;
    uint32_t count;
    rt_txm_tensor tensors[RT_TXM_MAX_TENSORS];
} rt_txm_model;

static rt_txm_model g_rt_txm;

typedef struct {
    char name[RT_TXM_MAX_NAME];
    uint32_t name_len;
    int is_float;
    uint64_t count;
} rt_gpu_ws_decl;

static int g_rt_gpu_workers_started;

static RT_UNUSED void rt_gpu_publish_workers(void) {
    g_rt_gpu_workers_started = 1;
}


static RT_UNUSED int rt_txm_read_u32(const uint8_t* data, size_t len, size_t* index, uint32_t* out) {
    if (*index + 4 > len) return 0;
    const uint8_t* p = data + *index;
    *out = (uint32_t)p[0] | ((uint32_t)p[1] << 8) | ((uint32_t)p[2] << 16) | ((uint32_t)p[3] << 24);
    *index += 4;
    return 1;
}

static RT_UNUSED int rt_txm_read_u64(const uint8_t* data, size_t len, size_t* index, uint64_t* out) {
    if (*index + 8 > len) return 0;
    const uint8_t* p = data + *index;
    uint64_t value = 0;
    for (int i = 0; i < 8; i++) {
        value |= ((uint64_t)p[i]) << (8 * i);
    }
    *out = value;
    *index += 8;
    return 1;
}

static RT_UNUSED void rt_txm_reset(void) {
    for (uint32_t i = 0; i < g_rt_txm.count; i++) {
        free(g_rt_txm.tensors[i].host);
        g_rt_txm.tensors[i].host = NULL;
    }
    memset(&g_rt_txm, 0, sizeof(g_rt_txm));
}

static RT_UNUSED const char* rt_txm_parse(const uint8_t* data, size_t len) {
    rt_txm_reset();
    if (data == NULL || len < 12) return "model file is truncated";
    if (memcmp(data, "TXM1", 4) != 0) return "model file has a bad magic";
    size_t index = 4;
    uint32_t version = 0;
    uint32_t count = 0;
    if (!rt_txm_read_u32(data, len, &index, &version)) return "model file is truncated";
    if (version != 1) return "model file has a bad version";
    if (!rt_txm_read_u32(data, len, &index, &count)) return "model file is truncated";
    if (count == 0 || count > RT_TXM_MAX_TENSORS) return "model file has a bad tensor count";
    for (uint32_t n = 0; n < count; n++) {
        uint32_t name_len = 0;
        uint32_t dtype = 0;
        uint32_t rank = 0;
        if (!rt_txm_read_u32(data, len, &index, &name_len)) return "model file is truncated";
        if (name_len == 0 || name_len > RT_TXM_MAX_NAME) return "model tensor name has a bad length";
        if (index + name_len > len) return "model file is truncated";
        rt_txm_tensor* tensor = &g_rt_txm.tensors[n];
        memcpy(tensor->name, data + index, name_len);
        tensor->name_len = name_len;
        index += name_len;
        for (uint32_t prev = 0; prev < n; prev++) {
            rt_txm_tensor* other = &g_rt_txm.tensors[prev];
            if (other->name_len == name_len && memcmp(other->name, tensor->name, name_len) == 0) {
                return "model file has a duplicate tensor name";
            }
        }
        if (!rt_txm_read_u32(data, len, &index, &dtype)) return "model file is truncated";
        if (dtype != RT_TXM_DTYPE_INT && dtype != RT_TXM_DTYPE_FLOAT) return "model tensor has a bad dtype";
        if (!rt_txm_read_u32(data, len, &index, &rank)) return "model file is truncated";
        if (rank < 1 || rank > 4) return "model tensor rank must be from 1 to 4";
        tensor->dtype = dtype;
        tensor->rank = rank;
        uint64_t elements = 1;
        for (uint32_t axis = 0; axis < rank; axis++) {
            uint64_t dim = 0;
            if (!rt_txm_read_u64(data, len, &index, &dim)) return "model file is truncated";
            if (dim == 0) return "model tensor dimension must be at least 1";
            if (elements > UINT64_MAX / dim) return "model tensor dimension product overflows";
            elements *= dim;
            tensor->dims[axis] = dim;
        }
        size_t elem_size = dtype == RT_TXM_DTYPE_FLOAT ? sizeof(double) : sizeof(int64_t);
        if (elements > SIZE_MAX / elem_size) return "model tensor dimension product overflows";
        size_t bytes = (size_t)elements * elem_size;
        if (index + bytes < index || index + bytes > len) return "model file is truncated";
        void* host = malloc(bytes == 0 ? 1 : bytes);
        if (host == NULL) return "model tensor allocation failed";
        memcpy(host, data + index, bytes);
        index += bytes;
        tensor->count = elements;
        tensor->host = host;
        g_rt_txm.count = n + 1;
        if (dtype == RT_TXM_DTYPE_FLOAT && elements == 1) {
            memcpy(&tensor->scalar, host, sizeof(double));
        }
    }
    if (index != len) return "model file has trailing bytes";
    g_rt_txm.count = count;
    return NULL;
}

static RT_UNUSED rt_txm_tensor* rt_txm_find(rt_string name) {
    if (!g_rt_txm.loaded && g_rt_txm.count == 0) return NULL;
    for (uint32_t i = 0; i < g_rt_txm.count; i++) {
        rt_txm_tensor* tensor = &g_rt_txm.tensors[i];
        if (tensor->name_len == name.len && name.len > 0 && memcmp(tensor->name, name.data, name.len) == 0) {
            return tensor;
        }
    }
    return NULL;
}

// CUDA dim3 stores each dimension in 32 bits. Round up without overflowing int64.
static RT_UNUSED uint32_t rt_gpu_launch_dim(int64_t extent, uint32_t block) {
    if (extent <= 0) rt_runtime_fail("gpu launch dimension must be positive");
    int64_t count = 1 + (extent - 1) / block;
    if (count > UINT32_MAX) rt_runtime_fail("gpu launch dimension too large");
    return (uint32_t)count;
}

static RT_UNUSED int64_t rt_gpu_dim(rt_string name, int64_t axis) {
    if (!g_rt_txm.loaded) rt_runtime_fail("gpu.mount has not been called");
    rt_txm_tensor* tensor = rt_txm_find(name);
    if (tensor == NULL) rt_runtime_fail("unknown model tensor");
    if (axis < 0 || axis >= tensor->rank) rt_runtime_fail("model tensor axis is out of range");
    return (int64_t)tensor->dims[axis];
}

static RT_UNUSED double rt_gpu_scalar(rt_string name) {
    if (!g_rt_txm.loaded) rt_runtime_fail("gpu.mount has not been called");
    rt_txm_tensor* tensor = rt_txm_find(name);
    if (tensor == NULL || tensor->dtype != RT_TXM_DTYPE_FLOAT || tensor->count != 1) {
        rt_runtime_fail("gpu.scalar expects a one-element float tensor");
    }
    return tensor->scalar;
}

static RT_UNUSED rt_slice_float rt_gpu_host_floats(rt_string name) {
    if (!g_rt_txm.loaded) rt_runtime_fail("gpu.mount has not been called");
    rt_txm_tensor* tensor = rt_txm_find(name);
    if (tensor == NULL || tensor->dtype != RT_TXM_DTYPE_FLOAT) rt_runtime_fail("gpu.hostFloats expects a float tensor");
    return RT_LIT(rt_slice_float, (double*)tensor->host, (size_t)tensor->count);
}

static RT_UNUSED rt_slice_int rt_gpu_host_ints(rt_string name) {
    if (!g_rt_txm.loaded) rt_runtime_fail("gpu.mount has not been called");
    rt_txm_tensor* tensor = rt_txm_find(name);
    if (tensor == NULL || tensor->dtype != RT_TXM_DTYPE_INT) rt_runtime_fail("gpu.hostInts expects an int tensor");
    return RT_LIT(rt_slice_int, (int64_t*)tensor->host, (size_t)tensor->count);
}

#ifdef TRUX_RUNTIME_CUDA
// Buffer copies retain the allocation ID. Reuse of a CUDA address must
// never revive an alias after free. ID zero denotes a runtime-owned buffer.
template<typename T> struct rt_gpu_buffer {
    T* data;
    size_t len;
    uint64_t id;
};
typedef rt_gpu_buffer<int64_t> rt_gpu_buffer_int;
typedef rt_gpu_buffer<double> rt_gpu_buffer_float;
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

static RT_UNUSED rt_gpu_buffer_float rt_gpu_alloc_float(int64_t count) {
    return rt_gpu_alloc<double>(count);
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
static __device__ __forceinline__ bool rt_gpu_claim(rt_gpu_access* cell, bool write) {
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
    rt_gpu_view<T> buffer, int64_t index, const char* file, int line, bool write) {
    bool outside = (uint64_t)index >= buffer.len;
    if (outside || (track && buffer.access && !rt_gpu_claim(buffer.access + index, write))) {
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

static RT_UNUSED void rt_gpu_copy_to_device_float(rt_slice_float host, rt_gpu_buffer_float device) {
    rt_gpu_validate(device);
    if (host.len > device.len) rt_runtime_fail("gpu copyToDevice host slice is larger than device buffer");
    if (!device.id && !rt_gpu_ws_by_device(device.data)) rt_runtime_fail("cannot write a mounted GPU tensor");
    rt_gpu_upload(host.data, device.data, host.len * sizeof(double));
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

template<typename T> static void rt_gpu_free(rt_gpu_buffer<T> buffer) {
    rt_gpu_validate(buffer);
    if (!buffer.id) rt_runtime_fail("gpu.free cannot free a mounted tensor or workspace");
    rt_gpu_release(buffer.id);
}

static RT_UNUSED void rt_gpu_free_int(rt_gpu_buffer_int buffer) { rt_gpu_free(buffer); }
static RT_UNUSED void rt_gpu_free_float(rt_gpu_buffer_float buffer) { rt_gpu_free(buffer); }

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

typedef struct {
    int64_t width;
    int64_t height;
    int64_t max_value;
    size_t pixel_start;
} rt_ppm_header;

static RT_UNUSED void rt_ppm_skip_space_and_comments(rt_string contents, size_t* index) {
    rt_check_string(contents);
    for (;;) {
        while (*index < contents.len && isspace((unsigned char)contents.data[*index])) {
            (*index)++;
        }
        if (*index >= contents.len || contents.data[*index] != '#') {
            return;
        }
        while (*index < contents.len && contents.data[*index] != '\n' && contents.data[*index] != '\r') {
            (*index)++;
        }
    }
}

static RT_UNUSED bool rt_ppm_try_read_int_token(rt_string contents, size_t* index, int64_t* out_value) {
    rt_ppm_skip_space_and_comments(contents, index);
    if (*index >= contents.len || !isdigit((unsigned char)contents.data[*index])) {
        return false;
    }

    int64_t value = 0;
    while (*index < contents.len && isdigit((unsigned char)contents.data[*index])) {
        int digit = contents.data[*index] - '0';
        if (value > (INT64_MAX - digit) / 10) {
            return false;
        }
        value = value * 10 + digit;
        (*index)++;
    }
    *out_value = value;
    return true;
}

static RT_UNUSED int64_t rt_ppm_read_int_token(rt_string contents, size_t* index, const char* what) {
    int64_t value = 0;
    if (!rt_ppm_try_read_int_token(contents, index, &value)) {
        fprintf(stderr, "trux runtime error: expected ppm %s\n", what);
        exit(1);
    }
    return value;
}

static RT_UNUSED bool rt_ppm_try_read_header(rt_arena* arena, rt_string contents, rt_ppm_header* out_header, rt_error* out_err) {
    rt_check_string(contents);
    size_t index = 0;
    rt_ppm_skip_space_and_comments(contents, &index);
    if (index + 2 > contents.len || contents.data[index] != 'P' || contents.data[index + 1] != '3') {
        *out_err = rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"expected P3 ppm image", 21));
        return false;
    }
    index += 2;

    int64_t width = 0;
    int64_t height = 0;
    int64_t max_value = 0;
    if (!rt_ppm_try_read_int_token(contents, &index, &width) ||
        !rt_ppm_try_read_int_token(contents, &index, &height) ||
        !rt_ppm_try_read_int_token(contents, &index, &max_value)) {
        *out_err = rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"invalid ppm header", 18));
        return false;
    }
    if (width <= 0 || height <= 0) {
        *out_err = rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"ppm width and height must be positive", 37));
        return false;
    }
    if (max_value != 255) {
        *out_err = rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"only 8-bit P3 ppm images with max value 255 are supported", 57));
        return false;
    }
    rt_ppm_skip_space_and_comments(contents, &index);
    *out_header = RT_LIT(rt_ppm_header, width, height, max_value, index);
    return true;
}

static RT_UNUSED rt_ppm_header rt_ppm_read_header(rt_string contents) {
    rt_arena arena;
    rt_arena_init(&arena);
    rt_ppm_header header;
    rt_error err = NULL;
    if (!rt_ppm_try_read_header(&arena, contents, &header, &err)) {
        char* c_msg = rt_string_to_c_string(err->message, "ppm error");
        rt_arena_deinit(&arena);
        fprintf(stderr, "trux runtime error: %s\n", c_msg);
        exit(1);
    }
    rt_arena_deinit(&arena);
    return header;
}

static RT_UNUSED int64_t rt_image_width(rt_string path) {
    rt_arena arena;
    rt_arena_init(&arena);
    trux_tuple_string_error res = rt_read_file(&arena, path);
    if (res.f1 != NULL) {
        rt_runtime_fail("failed to read ppm image file");
    }
    rt_ppm_header header = rt_ppm_read_header(res.f0);
    int64_t width = header.width;
    rt_arena_deinit(&arena);
    return width;
}

static RT_UNUSED int64_t rt_image_height(rt_string path) {
    rt_arena arena;
    rt_arena_init(&arena);
    trux_tuple_string_error res = rt_read_file(&arena, path);
    if (res.f1 != NULL) {
        rt_runtime_fail("failed to read ppm image file");
    }
    rt_ppm_header header = rt_ppm_read_header(res.f0);
    int64_t height = header.height;
    rt_arena_deinit(&arena);
    return height;
}

static RT_UNUSED trux_tuple_slice_int_error rt_read_ppm(rt_arena* arena, rt_string path) {
    trux_tuple_string_error res = rt_read_file(arena, path);
    if (res.f1 != NULL) {
        return RT_LIT(trux_tuple_slice_int_error, rt_make_slice_int(arena, 0), res.f1);
    }
    rt_string contents = res.f0;
    rt_ppm_header header;
    rt_error header_err = NULL;
    if (!rt_ppm_try_read_header(arena, contents, &header, &header_err)) {
        return RT_LIT(trux_tuple_slice_int_error, rt_make_slice_int(arena, 0), header_err);
    }
    // A P3 channel needs at least one digit. Reject impossible headers before allocation.
    uint64_t max_pixels = SIZE_MAX / sizeof(int64_t) / 3;
    if ((uint64_t)header.width > max_pixels / (uint64_t)header.height) {
        return RT_LIT(trux_tuple_slice_int_error, rt_make_slice_int(arena, 0), rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"ppm image too large", 19)));
    }
    size_t count = (size_t)header.width * (size_t)header.height * 3;
    if (count > contents.len - header.pixel_start) {
        return RT_LIT(trux_tuple_slice_int_error, rt_make_slice_int(arena, 0), rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"expected ppm pixel value", 24)));
    }

    rt_slice_int pixels = rt_make_slice_int(arena, (int64_t)count);
    size_t index = header.pixel_start;
    for (size_t i = 0; i < count; i++) {
        int64_t value = 0;
        if (!rt_ppm_try_read_int_token(contents, &index, &value)) {
            return RT_LIT(trux_tuple_slice_int_error, pixels, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"expected ppm pixel value", 24)));
        }
        if (value < 0 || value > 255) {
            return RT_LIT(trux_tuple_slice_int_error, pixels, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"ppm pixel value must be between 0 and 255", 41)));
        }
        pixels.data[i] = value;
    }

    rt_ppm_skip_space_and_comments(contents, &index);
    if (index < contents.len) {
        return RT_LIT(trux_tuple_slice_int_error, pixels, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"unexpected trailing data in ppm image", 37)));
    }
    return RT_LIT(trux_tuple_slice_int_error, pixels, NULL);
}

static RT_UNUSED rt_error rt_write_ppm(rt_arena* arena, rt_string path, rt_slice_int pixels, int64_t width_value, int64_t height_value) {
    if (width_value <= 0 || height_value <= 0) {
        return rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"ppm dimensions must be positive", 31));
    }
    size_t width = (size_t)width_value;
    size_t height = (size_t)height_value;
    if (width > SIZE_MAX / height || width * height > SIZE_MAX / 3) {
        return rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"ppm image dimensions overflow", 29));
    }
    size_t expected = width * height * 3;
    rt_check_array_like(pixels.data, pixels.len, "ppm pixels");
    if (pixels.len != expected) {
        return rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"ppm pixel count does not match dimensions", 41));
    }

    // Validate all channels before truncating an existing image.
    for (size_t i = 0; i < pixels.len; i++) {
        int64_t value = pixels.data[i];
        if (value < 0 || value > 255) {
            return rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"ppm pixel value must be between 0 and 255", 41));
        }
    }

    char* c_path = rt_string_to_c_string(path, "file path");
    FILE* file = fopen(c_path, "wb");
    if (file == NULL) {
        free(c_path);
        return rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"failed to open ppm for writing", 30));
    }
    if (fprintf(file, "P3\n%zu %zu\n255\n", width, height) < 0) {
        fclose(file);
        free(c_path);
        return rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"write failed", 12));
    }

    for (size_t i = 0; i < pixels.len; i++) {
        int64_t value = pixels.data[i];
        if (fprintf(file, "%" PRId64, value) < 0) {
            fclose(file);
            free(c_path);
            return rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"write failed", 12));
        }
        if (fputc((i + 1) % 12 == 0 || i + 1 == pixels.len ? '\n' : ' ', file) == EOF) {
            fclose(file);
            free(c_path);
            return rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"write failed", 12));
        }
    }

    if (fclose(file) != 0) {
        free(c_path);
        return rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"close ppm after writing failed", 30));
    }
    free(c_path);
    return NULL;
}

static RT_UNUSED bool rt_csv_is_newline(uint8_t ch) {
    return ch == '\n' || ch == '\r';
}

static RT_UNUSED void rt_csv_consume_newline(rt_string contents, size_t* index) {
    uint8_t ch = contents.data[*index];
    (*index)++;
    if (ch == '\r' && *index < contents.len && contents.data[*index] == '\n') {
        (*index)++;
    }
}

static RT_UNUSED trux_tuple_list_string_error rt_read_csv(rt_arena* arena, rt_string path, int64_t columns_value) {
    if (columns_value <= 0) {
        return RT_LIT(trux_tuple_list_string_error, rt_list_string_new(arena, 0), rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"csv columns must be positive", 28)));
    }
    size_t columns = (size_t)columns_value;
    trux_tuple_string_error file_res = rt_read_file(arena, path);
    if (file_res.f1 != NULL) {
        return RT_LIT(trux_tuple_list_string_error, rt_list_string_new(arena, 0), file_res.f1);
    }
    rt_string contents = file_res.f0;
    rt_list_string* cells = rt_list_string_new(arena, 0);
    if (contents.len == 0) {
        return RT_LIT(trux_tuple_list_string_error, cells, NULL);
    }

    size_t index = 0;
    size_t row_columns = 0;
    bool pending_empty = false;

    while (index < contents.len || pending_empty) {
        pending_empty = false;
        // The file belongs to the result arena. Only doubled quotes need a copy.
        size_t start = index;
        size_t end = index;
        size_t escapes = 0;
        if (index < contents.len && contents.data[index] == '"') {
            start = ++index;
            for (;;) {
                if (index == contents.len) {
                    return RT_LIT(trux_tuple_list_string_error, cells, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"unterminated csv quoted field", 29)));
                }
                if (contents.data[index++] != '"') continue;
                if (index == contents.len || contents.data[index] != '"') break;
                escapes++;
                index++;
            }
            end = index - 1;
            if (index < contents.len && contents.data[index] != ',' && !rt_csv_is_newline(contents.data[index])) {
                return RT_LIT(trux_tuple_list_string_error, cells, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"expected csv delimiter after quoted field", 41)));
            }
        } else {
            while (index < contents.len && contents.data[index] != ',' && !rt_csv_is_newline(contents.data[index])) {
                if (contents.data[index] == '"') {
                    return RT_LIT(trux_tuple_list_string_error, cells, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"unexpected quote in csv field", 29)));
                }
                index++;
            }
            end = index;
        }

        rt_string cell = RT_LIT(rt_string, contents.data + start, end - start - escapes);
        if (escapes > 0) {
            uint8_t* decoded = (uint8_t*)rt_arena_alloc(arena, cell.len);
            for (size_t i = start, j = 0; i < end; i++) {
                decoded[j++] = contents.data[i];
                if (contents.data[i] == '"') i++;
            }
            cell.data = decoded;
        }
        rt_list_string_append(cells, cell);
        row_columns++;

        if (index >= contents.len) {
            if (row_columns != columns) {
                return RT_LIT(trux_tuple_list_string_error, cells, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"csv row column count mismatch", 29)));
            }
            break;
        }
        if (contents.data[index] == ',') {
            index++;
            if (index >= contents.len) {
                pending_empty = true;
            }
            continue;
        }
        if (rt_csv_is_newline(contents.data[index])) {
            rt_csv_consume_newline(contents, &index);
            if (row_columns != columns) {
                return RT_LIT(trux_tuple_list_string_error, cells, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"csv row column count mismatch", 29)));
            }
            row_columns = 0;
            continue;
        }

        return RT_LIT(trux_tuple_list_string_error, cells, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"invalid csv parser state", 24)));
    }

    return RT_LIT(trux_tuple_list_string_error, cells, NULL);
}

static RT_UNUSED bool rt_csv_cell_needs_quotes(rt_string cell) {
    rt_check_string(cell);
    for (size_t i = 0; i < cell.len; i++) {
        uint8_t ch = cell.data[i];
        if (ch == ',' || ch == '"' || ch == '\n' || ch == '\r') {
            return true;
        }
    }
    return false;
}

static RT_UNUSED bool rt_csv_write_cell(FILE* file, rt_string cell) {
    if (!rt_csv_cell_needs_quotes(cell)) {
        return cell.len == 0 || fwrite(cell.data, 1, cell.len, file) == cell.len;
    }

    if (fputc('"', file) == EOF) return false;
    for (size_t i = 0; i < cell.len; i++) {
        if (cell.data[i] == '"' && fputc('"', file) == EOF) return false;
        if (fputc(cell.data[i], file) == EOF) return false;
    }
    return fputc('"', file) != EOF;
}

static RT_UNUSED rt_error rt_write_csv(rt_arena* arena, rt_string path, rt_list_string* cells, int64_t columns_value) {
    if (columns_value <= 0) {
        return rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"csv columns must be positive", 28));
    }
    size_t columns = (size_t)columns_value;
    rt_check_array_like(cells->data, cells->len, "csv cells");
    if (cells->len % columns != 0) {
        return rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"csv cell count is not divisible by columns", 42));
    }

    char* c_path = rt_string_to_c_string(path, "file path");
    FILE* file = fopen(c_path, "wb");
    if (file == NULL) {
        free(c_path);
        return rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"failed to open csv for writing", 30));
    }

    for (size_t i = 0; i < cells->len; i++) {
        int separator = (i + 1) % columns == 0 ? '\n' : ',';
        if (!rt_csv_write_cell(file, cells->data[i]) || fputc(separator, file) == EOF) {
            fclose(file);
            free(c_path);
            return rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"write failed", 12));
        }
    }

    if (fclose(file) != 0) {
        free(c_path);
        return rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"failed to close csv after writing", 33));
    }
    free(c_path);
    return NULL;
}

static RT_UNUSED rt_string rt_string_from_c(rt_arena* arena, const char* s) {
    if (s == NULL) {
        return RT_LIT(rt_string, NULL, 0);
    }
    size_t len = strlen(s);
    if (len == 0) {
        return RT_LIT(rt_string, NULL, 0);
    }
    uint8_t* data = (uint8_t*)rt_arena_alloc(arena, len);
    memcpy(data, s, len);
    return RT_LIT(rt_string, data, len);
}

static int rt_compare_strings(const void* a, const void* b) {
    const rt_string* sa = (const rt_string*)a;
    const rt_string* sb = (const rt_string*)b;
    size_t min_len = sa->len < sb->len ? sa->len : sb->len;
    if (min_len > 0) {
        int cmp = memcmp(sa->data, sb->data, min_len);
        if (cmp != 0) {
            return cmp;
        }
    }
    if (sa->len < sb->len) return -1;
    if (sa->len > sb->len) return 1;
    return 0;
}

static RT_UNUSED rt_error rt_create_dir(rt_arena* arena, rt_string path) {
    char* c_path = rt_string_to_c_string(path, "dir path");
    int res = mkdir(c_path, 0777);
    free(c_path);
    if (res != 0) {
        return rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"failed to create directory", 26));
    }
    return NULL;
}

static RT_UNUSED rt_error rt_remove(rt_arena* arena, rt_string path) {
    char* c_path = rt_string_to_c_string(path, "path");
    int res = remove(c_path);
    free(c_path);
    if (res != 0) {
        return rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"failed to remove", 16));
    }
    return NULL;
}

static RT_UNUSED bool rt_exists(rt_string path) {
    char* c_path = rt_string_to_c_string(path, "path");
    struct stat st;
    int res = stat(c_path, &st);
    free(c_path);
    return res == 0;
}

static RT_UNUSED bool rt_is_file(rt_string path) {
    char* c_path = rt_string_to_c_string(path, "path");
    struct stat st;
    int res = stat(c_path, &st);
    free(c_path);
    return res == 0 && S_ISREG(st.st_mode);
}

static RT_UNUSED bool rt_is_dir(rt_string path) {
    char* c_path = rt_string_to_c_string(path, "path");
    struct stat st;
    int res = stat(c_path, &st);
    free(c_path);
    return res == 0 && S_ISDIR(st.st_mode);
}

static RT_UNUSED trux_tuple_list_string_error rt_read_dir(rt_arena* arena, rt_string path) {
    rt_list_string* entries = rt_list_string_new(arena, 0);
    char* c_path = rt_string_to_c_string(path, "dir path");
    DIR* dir = opendir(c_path);
    if (dir == NULL) {
        free(c_path);
        return RT_LIT(trux_tuple_list_string_error, entries, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"failed to open directory", 24)));
    }
    for (;;) {
        errno = 0;
        struct dirent* entry = readdir(dir);
        if (entry == NULL) {
            if (errno == 0) break;
            closedir(dir);
            free(c_path);
            return RT_LIT(trux_tuple_list_string_error, entries, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"failed to read directory", 24)));
        }
        if (strcmp(entry->d_name, ".") == 0 || strcmp(entry->d_name, "..") == 0) {
            continue;
        }
        rt_string name = rt_string_from_c(arena, entry->d_name);
        rt_list_string_append(entries, name);
    }
    free(c_path);
    if (closedir(dir) != 0) {
        return RT_LIT(trux_tuple_list_string_error, entries, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"failed to close directory", 25)));
    }
    if (entries->len > 1) {
        qsort(entries->data, entries->len, sizeof(rt_string), rt_compare_strings);
    }
    return RT_LIT(trux_tuple_list_string_error, entries, NULL);
}

#if defined(__CUDA_ARCH__)
static RT_UNUSED void rt_env_load(rt_arena* arena) {
    (void)arena;
}

static RT_UNUSED int64_t rt_env_len(void) {
    return 0;
}

static RT_UNUSED rt_string rt_env_key(int64_t index) {
    (void)index;
    return RT_LIT(rt_string, NULL, 0);
}

static RT_UNUSED rt_string rt_env_value(int64_t index) {
    (void)index;
    return RT_LIT(rt_string, NULL, 0);
}
#else
typedef struct {
    rt_string* keys;
    rt_string* values;
    int64_t len;
    int64_t cap;
} rt_env_table;

static rt_env_table trux_env_table;

static RT_UNUSED void rt_env_fail(const char* message) {
    fprintf(stderr, "trux runtime error: %s\n", message);
    exit(1);
}

static RT_UNUSED void rt_env_fail_line(int64_t line, const char* message) {
    fprintf(stderr, "trux runtime error: .env:%" PRId64 ": %s\n", line, message);
    exit(1);
}

static RT_UNUSED rt_string rt_env_copy(rt_arena* arena, const uint8_t* data, size_t len) {
    if (len == 0) {
        return RT_LIT(rt_string, NULL, 0);
    }
    uint8_t* copy = (uint8_t*)rt_arena_alloc(arena, len);
    memcpy(copy, data, len);
    return RT_LIT(rt_string, copy, len);
}

static RT_UNUSED void rt_env_grow(void) {
    if (trux_env_table.len < trux_env_table.cap) {
        return;
    }
    int64_t cap = trux_env_table.cap == 0 ? 8 : trux_env_table.cap * 2;
    if (cap < trux_env_table.cap) {
        rt_runtime_fail("allocation failed");
    }
    rt_string* keys = (rt_string*)realloc(trux_env_table.keys, (size_t)cap * sizeof(rt_string));
    if (keys == NULL) {
        rt_runtime_fail("allocation failed");
    }
    trux_env_table.keys = keys;
    rt_string* values = (rt_string*)realloc(trux_env_table.values, (size_t)cap * sizeof(rt_string));
    if (values == NULL) {
        rt_runtime_fail("allocation failed");
    }
    trux_env_table.values = values;
    trux_env_table.cap = cap;
}

static RT_UNUSED void rt_env_upsert(rt_arena* arena, const uint8_t* key, size_t key_len, const uint8_t* value, size_t value_len) {
    rt_string key_view = RT_LIT(rt_string, key_len == 0 ? NULL : key, key_len);
    for (int64_t i = 0; i < trux_env_table.len; i++) {
        if (rt_string_equal(trux_env_table.keys[i], key_view)) {
            trux_env_table.values[i] = rt_env_copy(arena, value, value_len);
            return;
        }
    }
    rt_env_grow();
    trux_env_table.keys[trux_env_table.len] = rt_env_copy(arena, key, key_len);
    trux_env_table.values[trux_env_table.len] = rt_env_copy(arena, value, value_len);
    trux_env_table.len++;
}

static RT_UNUSED void rt_env_add_entry(rt_arena* arena, const char* entry, size_t len) {
    size_t eq = 0;
    while (eq < len && (unsigned char)entry[eq] != '=') {
        eq++;
    }
    if (eq == len || eq == 0) {
        return;
    }
    rt_env_upsert(arena, (const uint8_t*)entry, eq, (const uint8_t*)entry + eq + 1, len - eq - 1);
}

static RT_UNUSED void rt_env_load_process(rt_arena* arena) {
    extern char** environ;
    if (environ == NULL) {
        return;
    }
    for (char** cursor = environ; *cursor != NULL; cursor++) {
        rt_env_add_entry(arena, *cursor, strlen(*cursor));
    }
}

static RT_UNUSED bool rt_env_space(unsigned char c) {
    return c == ' ' || c == '\t';
}

static RT_UNUSED bool rt_env_key_ok(const uint8_t* data, size_t len) {
    if (len == 0) {
        return false;
    }
    unsigned char first = data[0];
    if (!((first >= 'A' && first <= 'Z') || (first >= 'a' && first <= 'z') || first == '_')) {
        return false;
    }
    for (size_t i = 1; i < len; i++) {
        unsigned char c = data[i];
        if (!((c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_')) {
            return false;
        }
    }
    return true;
}

static RT_UNUSED void rt_env_parse_line(rt_arena* arena, const uint8_t* data, size_t len, int64_t line_no) {
    size_t start = 0;
    while (start < len && rt_env_space(data[start])) {
        start++;
    }
    if (start == len || data[start] == '#') {
        return;
    }
    size_t eq = start;
    while (eq < len && data[eq] != '=') {
        eq++;
    }
    if (eq == len) {
        rt_env_fail_line(line_no, "invalid line");
    }
    size_t key_end = eq;
    while (key_end > start && rt_env_space(data[key_end - 1])) {
        key_end--;
    }
    if (!rt_env_key_ok(data + start, key_end - start)) {
        rt_env_fail_line(line_no, "invalid key");
    }
    rt_env_upsert(arena, data + start, key_end - start, data + eq + 1, len - (eq + 1));
}

static RT_UNUSED void rt_env_parse(rt_arena* arena, const uint8_t* data, size_t len) {
    size_t i = 0;
    int64_t line_no = 1;
    while (i < len) {
        size_t start = i;
        while (i < len && data[i] != '\n') {
            i++;
        }
        size_t end = i;
        if (i < len && data[i] == '\n') {
            i++;
        }
        if (end > start && data[end - 1] == '\r') {
            end--;
        }
        rt_env_parse_line(arena, data + start, end - start, line_no);
        line_no++;
    }
}

static RT_UNUSED void rt_env_load_file(rt_arena* arena) {
    const char* path = ".env";
    struct stat st;
    if (stat(path, &st) != 0) {
        if (errno == ENOENT) {
            return;
        }
        rt_env_fail(".env: cannot open");
    }
    if (!S_ISREG(st.st_mode)) {
        rt_env_fail(".env: not a regular file");
    }
    FILE* file = fopen(path, "rb");
    if (file == NULL) {
        rt_env_fail(".env: cannot open");
    }
    if (fseek(file, 0, SEEK_END) != 0) {
        fclose(file);
        rt_env_fail(".env: cannot read");
    }
    long file_size = ftell(file);
    if (file_size < 0) {
        fclose(file);
        rt_env_fail(".env: cannot read");
    }
    if (fseek(file, 0, SEEK_SET) != 0) {
        fclose(file);
        rt_env_fail(".env: cannot read");
    }
    size_t size = (size_t)file_size;
    uint8_t* data = NULL;
    if (size > 0) {
        data = (uint8_t*)malloc(size);
        if (data == NULL) {
            fclose(file);
            rt_runtime_fail("allocation failed");
        }
        if (fread(data, 1, size, file) != size) {
            free(data);
            fclose(file);
            rt_env_fail(".env: cannot read");
        }
    }
    if (fclose(file) != 0) {
        free(data);
        rt_env_fail(".env: cannot read");
    }
    if (size > 0) {
        rt_env_parse(arena, data, size);
    }
    free(data);
}

static RT_UNUSED void rt_env_load(rt_arena* arena) {
    rt_env_load_process(arena);
    rt_env_load_file(arena);
}

static RT_UNUSED int64_t rt_env_len(void) {
    return trux_env_table.len;
}

static RT_UNUSED rt_string rt_env_key(int64_t index) {
    return trux_env_table.keys[index];
}

static RT_UNUSED rt_string rt_env_value(int64_t index) {
    return trux_env_table.values[index];
}
#endif

#endif
`
