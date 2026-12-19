package c

const rtStringsSource = `static RT_UNUSED bool rt_string_equal(rt_string left, rt_string right) {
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
    RT_STAT_COPY_BEGIN(arena);
    uint8_t* data = (uint8_t*)rt_arena_alloc(arena, value.len);
    memcpy(data, value.data, value.len);
    RT_STAT_COPY_END();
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
    rt_clone_enter(&_cg, arena);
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
    RT_STAT_COPY_BEGIN(arena);
    rt_error copied = (rt_error)rt_arena_alloc(arena, sizeof(rt_error_data));
    copied->message = rt_string_clone(arena, err->message);
    RT_STAT_COPY_END();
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

`
