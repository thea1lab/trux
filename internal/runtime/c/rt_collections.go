package c

const rtCollectionsSource = `#define RT_CLONE_VALUE_int(ARENA, VALUE) (VALUE)
#define RT_CLONE_VALUE_int32(ARENA, VALUE) (VALUE)
#define RT_CLONE_VALUE_uint8(ARENA, VALUE) (VALUE)
#define RT_CLONE_VALUE_uint32(ARENA, VALUE) (VALUE)
#define RT_CLONE_VALUE_float(ARENA, VALUE) (VALUE)
#define RT_CLONE_VALUE_float32(ARENA, VALUE) (VALUE)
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
    rt_clone_enter(&_cg, arena); \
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
    rt_clone_enter(&_cg, arena); \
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
    rt_clone_enter(&_cg, arena); \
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
} \
static RT_UNUSED void rt_list_##NAME##_reserve(rt_list_##NAME* list, int64_t min_cap) { \
    rt_check_array_like(list->data, list->len, "list"); \
    size_t target = rt_checked_count(min_cap, "list capacity"); \
    if (target <= list->cap) { \
        return; \
    } \
    CTYPE* data = (CTYPE*)realloc(list->data, rt_checked_bytes(target, sizeof(CTYPE))); \
    if (data == NULL) { \
        rt_runtime_fail("allocation failed"); \
    } \
    list->data = data; \
    list->cap = target; \
} \
static RT_UNUSED CTYPE rt_list_##NAME##_remove(rt_list_##NAME* list, int64_t index) { \
    rt_check_array_like(list->data, list->len, "list"); \
    size_t idx = rt_check_index(list->len, index); \
    CTYPE removed = list->data[idx]; \
    if (idx + 1 < list->len) { \
        memmove(list->data + idx, list->data + idx + 1, (list->len - idx - 1) * sizeof(CTYPE)); \
    } \
    list->len--; \
    return removed; \
} \
static RT_UNUSED CTYPE rt_list_##NAME##_pop(rt_list_##NAME* list) { \
    rt_check_array_like(list->data, list->len, "list"); \
    if (list->len == 0) { \
        rt_runtime_fail("pop from empty list"); \
    } \
    list->len--; \
    return list->data[list->len]; \
}

RT_DEFINE_COLLECTIONS(int, int64_t)
RT_DEFINE_COLLECTIONS(int32, int32_t)
RT_DEFINE_COLLECTIONS(uint8, uint8_t)
RT_DEFINE_COLLECTIONS(uint32, uint32_t)
RT_DEFINE_COLLECTIONS(float, double)
RT_DEFINE_COLLECTIONS(float32, float)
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

static RT_UNUSED uint64_t rt_hash_int32(int32_t key) {
    return rt_hash_int((int64_t)key);
}

static RT_UNUSED bool rt_eq_int32(int32_t a, int32_t b) {
    return a == b;
}

static RT_UNUSED uint64_t rt_hash_uint8(uint8_t key) {
    return rt_hash_int((int64_t)key);
}

static RT_UNUSED bool rt_eq_uint8(uint8_t a, uint8_t b) {
    return a == b;
}

static RT_UNUSED uint64_t rt_hash_uint32(uint32_t key) {
    return rt_hash_int((int64_t)key);
}

static RT_UNUSED bool rt_eq_uint32(uint32_t a, uint32_t b) {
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
    rt_clone_enter(&_cg, arena); \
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

typedef struct {
    uint32_t f0;
    rt_error f1;
} trux_tuple_uint32_error;

typedef struct {
    int32_t f0;
    rt_error f1;
} trux_tuple_int32_error;

typedef struct {
    float f0;
    rt_error f1;
} trux_tuple_float32_error;

typedef struct {
    rt_list_uint8* f0;
    rt_error f1;
} trux_tuple_list_uint8_error;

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

// Validation and upload consume the same parsed bytes. Check the exact
// dimensions and bound all floating inputs, including rejection of NaN.
static RT_UNUSED bool rt_txm_matches(const char* key, uint32_t dtype, double lo, double hi, uint32_t rank,
                                     uint64_t a, uint64_t b, uint64_t c, uint64_t d) {
    rt_string name = RT_LIT(rt_string, (const uint8_t*)key, strlen(key));
    rt_txm_tensor* t = rt_txm_find(name);
    if (!t || t->dtype != dtype || t->rank != rank) return false;
    uint64_t dims[4] = {a, b, c, d};
    for (uint32_t i = 0; i < rank; i++) if (dims[i] != t->dims[i]) return false;
    if (dtype == RT_TXM_DTYPE_FLOAT) {
        double* data = (double*)t->host;
        for (uint64_t i = 0; i < t->count; i++)
            if (!(data[i] >= lo && data[i] <= hi)) return false;
    }
    return true;
}

static RT_UNUSED bool rt_txm_count_at(const char* key, uint64_t i, int64_t expected) {
    rt_string name = RT_LIT(rt_string, (const uint8_t*)key, strlen(key));
    rt_txm_tensor* t = rt_txm_find(name);
    return t && t->dtype == RT_TXM_DTYPE_INT && i < t->count && ((int64_t*)t->host)[i] == expected;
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

`
