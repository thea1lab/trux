package c

const rtArenaSource = `static RT_UNUSED void rt_arena_init(rt_arena* arena) {
    arena->chunks = NULL;
    arena->lists = NULL;
    arena->owner = NULL;
#ifdef TRUX_MEMORY_STATS
    arena->prev_frame = NULL;
    if (!g_rt_mem_stats.atexit_registered) {
        g_rt_mem_stats.atexit_registered = true;
        atexit(rt_mem_stats_report);
    }
#endif
}

static RT_UNUSED void rt_arena_init_frame(rt_arena* arena, rt_context* ctx) {
    rt_arena_init(arena);
    arena->owner = ctx;
#ifdef TRUX_MEMORY_STATS
    arena->prev_frame = g_rt_stat_current_frame;
    g_rt_stat_current_frame = arena;
#endif
}

static RT_UNUSED void rt_context_free_chunks(rt_context* ctx) {
    if (ctx == NULL) {
        return;
    }
#ifdef TRUX_MEMORY_STATS
    g_rt_mem_stats.pool_retained_bytes = ctx->chunk_pool_bytes;
#endif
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
#ifdef TRUX_MEMORY_STATS
        if (ctx->chunk_pool_bytes > g_rt_mem_stats.pool_peak_bytes) {
            g_rt_mem_stats.pool_peak_bytes = ctx->chunk_pool_bytes;
        }
#endif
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
#ifdef TRUX_MEMORY_STATS
            g_rt_mem_stats.chunk_reuses++;
#endif
            RT_ASAN_POISON(best->data, best->cap);
            return best;
        }
    }
    return rt_arena_new_chunk(arena, min_cap);
}

static RT_UNUSED void rt_arena_reset(rt_arena* arena) {
    rt_arena_free_lists(arena);

#ifdef TRUX_MEMORY_STATS
    size_t freed = 0;
#endif
    rt_arena_chunk* chunk = arena->chunks;
    while (chunk != NULL) {
#ifdef TRUX_MEMORY_STATS
        freed += chunk->used;
#endif
        chunk->used = 0;
        RT_ASAN_POISON(chunk->data, chunk->cap);
        chunk = chunk->next;
    }
#ifdef TRUX_MEMORY_STATS
    rt_mem_stat_release(arena, freed);
#endif
}

static RT_UNUSED void rt_arena_deinit(rt_arena* arena) {
    rt_arena_free_lists(arena);

#ifdef TRUX_MEMORY_STATS
    size_t freed = 0;
#endif
    rt_arena_chunk* chunk = arena->chunks;
    while (chunk != NULL) {
        rt_arena_chunk* next = chunk->next;
#ifdef TRUX_MEMORY_STATS
        freed += chunk->used;
#endif
        chunk->used = 0;
        rt_context_pool_put(arena->owner, chunk);
        chunk = next;
    }
    arena->chunks = NULL;
#ifdef TRUX_MEMORY_STATS
    rt_mem_stat_release(arena, freed);
    if (g_rt_stat_current_frame == arena) {
        g_rt_stat_current_frame = arena->prev_frame;
    }
    arena->prev_frame = NULL;
#endif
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

#ifdef TRUX_MEMORY_STATS
    size_t freed = 0;
#endif
    rt_arena_chunk* chunk = arena->chunks;
    if (arena->owner != NULL) {
        while (chunk != NULL && chunk != mark.chunk) {
            rt_arena_chunk* next = chunk->next;
#ifdef TRUX_MEMORY_STATS
            freed += chunk->used;
#endif
            chunk->used = 0;
            rt_context_pool_put(arena->owner, chunk);
            chunk = next;
        }
        arena->chunks = mark.chunk;
    } else {
        while (chunk != NULL && chunk != mark.chunk) {
#ifdef TRUX_MEMORY_STATS
            freed += chunk->used;
#endif
            chunk->used = 0;
            RT_ASAN_POISON(chunk->data, chunk->cap);
            chunk = chunk->next;
        }
    }
    if (mark.chunk != NULL) {
#ifdef TRUX_MEMORY_STATS
        if (mark.chunk->used >= mark.used) {
            freed += mark.chunk->used - mark.used;
        }
#endif
        mark.chunk->used = mark.used;
        RT_ASAN_POISON((uint8_t*)mark.chunk->data + mark.used, mark.chunk->cap - mark.used);
    }
#ifdef TRUX_MEMORY_STATS
    rt_mem_stat_release(arena, freed);
#endif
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

static RT_UNUSED void rt_clone_enter(rt_clone_guard* guard, const rt_arena* arena) {
    if (g_rt_clone_depth == 0) {
        guard->storage.entries = NULL;
        guard->storage.cap = 0;
        guard->storage.len = 0;
        guard->owns_table = true;
        g_rt_clone_table = &guard->storage;
        RT_STAT_COPY_BEGIN(arena);
    } else {
        (void)arena;
        guard->owns_table = false;
    }
    g_rt_clone_depth++;
}

static RT_UNUSED void rt_clone_leave(rt_clone_guard* guard) {
    if (g_rt_clone_depth > 0) {
        g_rt_clone_depth--;
    }
    if (guard->owns_table) {
        RT_STAT_COPY_END();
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
#ifdef TRUX_MEMORY_STATS
    {
        int bucket = rt_mem_stat_bucket(arena);
        int own = (arena->owner == NULL) ? RT_MEM_BUCKET_DURABLE : RT_MEM_BUCKET_FRAME;
        g_rt_mem_stats.alloc_bytes[bucket] += aligned_size;
        g_rt_mem_stats.live_bytes[own] += aligned_size;
        if (g_rt_mem_stats.live_bytes[own] > g_rt_mem_stats.peak_bytes[own]) {
            g_rt_mem_stats.peak_bytes[own] = g_rt_mem_stats.live_bytes[own];
        }
        g_rt_mem_stats.total_live_bytes += aligned_size;
        if (g_rt_mem_stats.total_live_bytes > g_rt_mem_stats.total_peak_bytes) {
            g_rt_mem_stats.total_peak_bytes = g_rt_mem_stats.total_live_bytes;
        }
        if (g_rt_stat_copy_depth > 0) {
            g_rt_mem_stats.copy_bytes[g_rt_stat_copy_bucket] += aligned_size;
        }
    }
#endif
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

static RT_UNUSED int64_t rt_slice_length(size_t len, bool has_start, int64_t start, bool has_end, int64_t end) {
    rt_range r = rt_check_slice(len, has_start, start, has_end, end);
    return rt_checked_len_i64(r.end - r.start);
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

`
