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

static RT_UNUSED rt_error rt_native_error(rt_arena* arena, int status) {
    char* message = (char*)rt_arena_alloc(arena, 64);
    int n = status ? snprintf(message, 64, "native adapter failed (status %d)", status)
                   : snprintf(message, 64, "nonfinite native result");
    return rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)message, (size_t)n));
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

static RT_UNUSED bool rt_strings_is_ascii_space(uint8_t ch) {
    return ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' || ch == '\v' || ch == '\f';
}

static RT_UNUSED bool rt_strings_has_prefix(rt_arena* arena, rt_string s, rt_string prefix) {
    (void)arena;
    rt_check_string(s);
    rt_check_string(prefix);
    if (prefix.len == 0) {
        return true;
    }
    if (prefix.len > s.len) {
        return false;
    }
    return memcmp(s.data, prefix.data, prefix.len) == 0;
}

static RT_UNUSED bool rt_strings_has_suffix(rt_arena* arena, rt_string s, rt_string suffix) {
    (void)arena;
    rt_check_string(s);
    rt_check_string(suffix);
    if (suffix.len == 0) {
        return true;
    }
    if (suffix.len > s.len) {
        return false;
    }
    return memcmp(s.data + (s.len - suffix.len), suffix.data, suffix.len) == 0;
}

static RT_UNUSED int64_t rt_strings_index(rt_arena* arena, rt_string s, rt_string sub) {
    (void)arena;
    rt_check_string(s);
    rt_check_string(sub);
    if (sub.len == 0) {
        return 0;
    }
    if (sub.len > s.len) {
        return -1;
    }
    const uint8_t* cursor = s.data;
    size_t remaining = s.len;
    while (remaining >= sub.len) {
        const void* found = memchr(cursor, sub.data[0], remaining - sub.len + 1);
        if (found == NULL) {
            return -1;
        }
        cursor = (const uint8_t*)found;
        if (memcmp(cursor, sub.data, sub.len) == 0) {
            return rt_checked_len_i64((size_t)(cursor - s.data));
        }
        cursor++;
        remaining = s.len - (size_t)(cursor - s.data);
    }
    return -1;
}

static RT_UNUSED int64_t rt_strings_count(rt_arena* arena, rt_string s, rt_string sub) {
    (void)arena;
    rt_check_string(s);
    rt_check_string(sub);
    if (sub.len == 0) {
        int64_t n = rt_checked_len_i64(s.len);
        return rt_add_i64(n, 1);
    }
    if (sub.len > s.len) {
        return 0;
    }
    int64_t count = 0;
    size_t pos = 0;
    while (pos + sub.len <= s.len) {
        const void* found = memchr(s.data + pos, sub.data[0], s.len - pos - sub.len + 1);
        if (found == NULL) {
            break;
        }
        size_t idx = (size_t)((const uint8_t*)found - s.data);
        if (memcmp(s.data + idx, sub.data, sub.len) == 0) {
            count++;
            pos = idx + sub.len;
        } else {
            pos = idx + 1;
        }
    }
    return count;
}

static RT_UNUSED rt_string rt_strings_trim_left(rt_arena* arena, rt_string s) {
    rt_check_string(s);
    size_t start = 0;
    while (start < s.len && rt_strings_is_ascii_space(s.data[start])) {
        start++;
    }
    rt_string sub = RT_LIT(rt_string, start == s.len ? NULL : s.data + start, s.len - start);
    return rt_string_clone(arena, sub);
}

static RT_UNUSED rt_string rt_strings_trim_right(rt_arena* arena, rt_string s) {
    rt_check_string(s);
    size_t end = s.len;
    while (end > 0 && rt_strings_is_ascii_space(s.data[end - 1])) {
        end--;
    }
    rt_string sub = RT_LIT(rt_string, end == 0 ? NULL : s.data, end);
    return rt_string_clone(arena, sub);
}

static RT_UNUSED rt_string rt_strings_trim(rt_arena* arena, rt_string s) {
    rt_check_string(s);
    size_t start = 0;
    while (start < s.len && rt_strings_is_ascii_space(s.data[start])) {
        start++;
    }
    size_t end = s.len;
    while (end > start && rt_strings_is_ascii_space(s.data[end - 1])) {
        end--;
    }
    rt_string sub = RT_LIT(rt_string, start == end ? NULL : s.data + start, end - start);
    return rt_string_clone(arena, sub);
}

static RT_UNUSED rt_string rt_strings_trim_chars(rt_arena* arena, rt_string s, rt_string cutset) {
    rt_check_string(s);
    rt_check_string(cutset);
    if (s.len == 0 || cutset.len == 0) {
        return rt_string_clone(arena, s);
    }
    uint8_t cut[256];
    memset(cut, 0, sizeof(cut));
    for (size_t i = 0; i < cutset.len; i++) {
        cut[cutset.data[i]] = 1;
    }
    size_t start = 0;
    while (start < s.len && cut[s.data[start]]) {
        start++;
    }
    size_t end = s.len;
    while (end > start && cut[s.data[end - 1]]) {
        end--;
    }
    rt_string sub = RT_LIT(rt_string, start == end ? NULL : s.data + start, end - start);
    return rt_string_clone(arena, sub);
}

static RT_UNUSED rt_string rt_strings_trim_prefix(rt_arena* arena, rt_string s, rt_string prefix) {
    rt_check_string(s);
    rt_check_string(prefix);
    if (prefix.len > 0 && prefix.len <= s.len && memcmp(s.data, prefix.data, prefix.len) == 0) {
        size_t rem = s.len - prefix.len;
        rt_string sub = RT_LIT(rt_string, rem == 0 ? NULL : s.data + prefix.len, rem);
        return rt_string_clone(arena, sub);
    }
    return rt_string_clone(arena, s);
}

static RT_UNUSED rt_string rt_strings_trim_suffix(rt_arena* arena, rt_string s, rt_string suffix) {
    rt_check_string(s);
    rt_check_string(suffix);
    if (suffix.len > 0 && suffix.len <= s.len && memcmp(s.data + (s.len - suffix.len), suffix.data, suffix.len) == 0) {
        size_t rem = s.len - suffix.len;
        rt_string sub = RT_LIT(rt_string, rem == 0 ? NULL : s.data, rem);
        return rt_string_clone(arena, sub);
    }
    return rt_string_clone(arena, s);
}

static RT_UNUSED rt_string rt_strings_to_lower(rt_arena* arena, rt_string s) {
    rt_check_string(s);
    if (s.len == 0) {
        return RT_LIT(rt_string, NULL, 0);
    }
    uint8_t* out = (uint8_t*)rt_arena_alloc(arena, s.len);
    for (size_t i = 0; i < s.len; i++) {
        uint8_t ch = s.data[i];
        out[i] = (ch >= 'A' && ch <= 'Z') ? (uint8_t)(ch + ('a' - 'A')) : ch;
    }
    return RT_LIT(rt_string, out, s.len);
}

static RT_UNUSED rt_string rt_strings_to_upper(rt_arena* arena, rt_string s) {
    rt_check_string(s);
    if (s.len == 0) {
        return RT_LIT(rt_string, NULL, 0);
    }
    uint8_t* out = (uint8_t*)rt_arena_alloc(arena, s.len);
    for (size_t i = 0; i < s.len; i++) {
        uint8_t ch = s.data[i];
        out[i] = (ch >= 'a' && ch <= 'z') ? (uint8_t)(ch - ('a' - 'A')) : ch;
    }
    return RT_LIT(rt_string, out, s.len);
}

static RT_UNUSED rt_string rt_strings_repeat(rt_arena* arena, rt_string s, int64_t count) {
    rt_check_string(s);
    if (count < 0) {
        rt_runtime_fail("strings.repeat count must be non-negative");
    }
    if (count == 0 || s.len == 0) {
        return RT_LIT(rt_string, NULL, 0);
    }
    size_t times = (size_t)count;
    if (s.len > SIZE_MAX / times) {
        rt_runtime_fail("strings.repeat length overflow");
    }
    size_t total = s.len * times;
    uint8_t* out = (uint8_t*)rt_arena_alloc(arena, total);
    for (size_t i = 0; i < times; i++) {
        memcpy(out + i * s.len, s.data, s.len);
    }
    return RT_LIT(rt_string, out, total);
}

static RT_UNUSED rt_string rt_strings_replace(rt_arena* arena, rt_string s, rt_string old_str, rt_string new_str, int64_t count) {
    rt_check_string(s);
    rt_check_string(old_str);
    rt_check_string(new_str);
    if (count == 0) {
        return rt_string_clone(arena, s);
    }
    if (old_str.len == 0) {
        size_t max_reps = s.len + 1;
        size_t reps = (count < 0 || (uint64_t)count >= (uint64_t)max_reps) ? max_reps : (size_t)count;
        if (reps == 0) {
            return rt_string_clone(arena, s);
        }
        if (new_str.len > 0 && reps > (SIZE_MAX - s.len) / new_str.len) {
            rt_runtime_fail("strings.replace length overflow");
        }
        size_t total = s.len + reps * new_str.len;
        if (total == 0) {
            return RT_LIT(rt_string, NULL, 0);
        }
        uint8_t* out = (uint8_t*)rt_arena_alloc(arena, total);
        size_t dst = 0;
        size_t done = 0;
        for (size_t i = 0; i < s.len; i++) {
            if (done < reps) {
                if (new_str.len > 0) {
                    memcpy(out + dst, new_str.data, new_str.len);
                    dst += new_str.len;
                }
                done++;
            }
            out[dst++] = s.data[i];
        }
        if (done < reps && new_str.len > 0) {
            memcpy(out + dst, new_str.data, new_str.len);
            dst += new_str.len;
        }
        return RT_LIT(rt_string, out, dst);
    }
    if (old_str.len > s.len) {
        return rt_string_clone(arena, s);
    }
    size_t matches = 0;
    size_t pos = 0;
    while (pos + old_str.len <= s.len) {
        if (count > 0 && matches >= (size_t)count) {
            break;
        }
        const void* found = memchr(s.data + pos, old_str.data[0], s.len - pos - old_str.len + 1);
        if (found == NULL) {
            break;
        }
        size_t idx = (size_t)((const uint8_t*)found - s.data);
        if (memcmp(s.data + idx, old_str.data, old_str.len) == 0) {
            matches++;
            pos = idx + old_str.len;
        } else {
            pos = idx + 1;
        }
    }
    if (matches == 0) {
        return rt_string_clone(arena, s);
    }
    size_t base_len = s.len - matches * old_str.len;
    if (new_str.len > 0 && matches > (SIZE_MAX - base_len) / new_str.len) {
        rt_runtime_fail("strings.replace length overflow");
    }
    size_t total = base_len + matches * new_str.len;
    if (total == 0) {
        return RT_LIT(rt_string, NULL, 0);
    }
    uint8_t* out = (uint8_t*)rt_arena_alloc(arena, total);
    size_t dst = 0;
    size_t done = 0;
    pos = 0;
    while (done < matches && pos + old_str.len <= s.len) {
        const void* found = memchr(s.data + pos, old_str.data[0], s.len - pos - old_str.len + 1);
        if (found == NULL) {
            break;
        }
        size_t idx = (size_t)((const uint8_t*)found - s.data);
        if (memcmp(s.data + idx, old_str.data, old_str.len) == 0) {
            if (idx > pos) {
                memcpy(out + dst, s.data + pos, idx - pos);
                dst += idx - pos;
            }
            if (new_str.len > 0) {
                memcpy(out + dst, new_str.data, new_str.len);
                dst += new_str.len;
            }
            pos = idx + old_str.len;
            done++;
        } else {
            memcpy(out + dst, s.data + pos, idx - pos + 1);
            dst += idx - pos + 1;
            pos = idx + 1;
        }
    }
    if (pos < s.len) {
        memcpy(out + dst, s.data + pos, s.len - pos);
        dst += s.len - pos;
    }
    return RT_LIT(rt_string, out, dst);
}

static RT_UNUSED rt_string rt_strings_replace_all(rt_arena* arena, rt_string s, rt_string old_str, rt_string new_str) {
    return rt_strings_replace(arena, s, old_str, new_str, -1);
}

`

const rtStringsExtraSource = `static RT_UNUSED rt_list_string* rt_strings_split(rt_arena* arena, rt_string s, rt_string sep) {
    rt_check_string(s);
    rt_check_string(sep);
    if (sep.len == 0) {
        rt_list_string* out = rt_list_string_new(arena, s.len);
        for (size_t i = 0; i < s.len; i++) {
            rt_string ch = rt_string_clone(arena, RT_LIT(rt_string, s.data + i, 1));
            rt_list_string_append(out, ch);
        }
        return out;
    }
    rt_list_string* out = rt_list_string_new(arena, 0);
    size_t pos = 0;
    while (pos + sep.len <= s.len) {
        const void* found = memchr(s.data + pos, sep.data[0], s.len - pos - sep.len + 1);
        if (found == NULL) {
            break;
        }
        size_t idx = (size_t)((const uint8_t*)found - s.data);
        if (memcmp(s.data + idx, sep.data, sep.len) == 0) {
            rt_string part = RT_LIT(rt_string, idx == pos ? NULL : s.data + pos, idx - pos);
            rt_list_string_append(out, rt_string_clone(arena, part));
            pos = idx + sep.len;
        } else {
            size_t next_search = idx + 1;
            while (next_search + sep.len <= s.len) {
                const void* f2 = memchr(s.data + next_search, sep.data[0], s.len - next_search - sep.len + 1);
                if (f2 == NULL) {
                    next_search = s.len + 1;
                    break;
                }
                size_t i2 = (size_t)((const uint8_t*)f2 - s.data);
                if (memcmp(s.data + i2, sep.data, sep.len) == 0) {
                    rt_string part = RT_LIT(rt_string, i2 == pos ? NULL : s.data + pos, i2 - pos);
                    rt_list_string_append(out, rt_string_clone(arena, part));
                    pos = i2 + sep.len;
                    next_search = pos;
                    break;
                }
                next_search = i2 + 1;
            }
            if (next_search > s.len) {
                break;
            }
        }
    }
    rt_string tail = RT_LIT(rt_string, pos == s.len ? NULL : s.data + pos, s.len - pos);
    rt_list_string_append(out, rt_string_clone(arena, tail));
    return out;
}

static RT_UNUSED rt_string rt_strings_join(rt_arena* arena, rt_list_string* parts, rt_string sep) {
    rt_check_string(sep);
    if (parts == NULL || parts->len == 0) {
        return RT_LIT(rt_string, NULL, 0);
    }
    if (parts->len == 1) {
        return rt_string_clone(arena, parts->data[0]);
    }
    size_t total = 0;
    for (size_t i = 0; i < parts->len; i++) {
        rt_check_string(parts->data[i]);
        if (total > SIZE_MAX - parts->data[i].len) {
            rt_runtime_fail("strings.join length overflow");
        }
        total += parts->data[i].len;
        if (i + 1 < parts->len) {
            if (total > SIZE_MAX - sep.len) {
                rt_runtime_fail("strings.join length overflow");
            }
            total += sep.len;
        }
    }
    if (total == 0) {
        return RT_LIT(rt_string, NULL, 0);
    }
    uint8_t* out = (uint8_t*)rt_arena_alloc(arena, total);
    size_t dst = 0;
    for (size_t i = 0; i < parts->len; i++) {
        if (parts->data[i].len > 0) {
            memcpy(out + dst, parts->data[i].data, parts->data[i].len);
            dst += parts->data[i].len;
        }
        if (i + 1 < parts->len && sep.len > 0) {
            memcpy(out + dst, sep.data, sep.len);
            dst += sep.len;
        }
    }
    return RT_LIT(rt_string, out, dst);
}

`
