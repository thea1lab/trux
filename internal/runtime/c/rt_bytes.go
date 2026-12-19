package c

const rtBytesSource = `static RT_UNUSED void rt_bytes_append_raw(rt_list_uint8* buf, const uint8_t* src, size_t n) {
    if (buf == NULL) {
        rt_runtime_fail("nil byte buffer");
    }
    if (n == 0) {
        return;
    }
    if (buf->len > SIZE_MAX - n) {
        rt_runtime_fail("byte buffer length overflow");
    }
    size_t new_len = buf->len + n;
    if (new_len > (size_t)INT64_MAX) {
        rt_runtime_fail("byte buffer length overflow");
    }
    if (new_len > buf->cap) {
        rt_list_uint8_reserve(buf, (int64_t)new_len);
    }
    memcpy(buf->data + buf->len, src, n);
    buf->len = new_len;
}

static RT_UNUSED rt_list_uint8* rt_bytes_from_string(rt_arena* arena, rt_string s) {
    rt_list_uint8* out = rt_list_uint8_new(arena, s.len);
    if (s.len > 0) {
        memcpy(out->data, s.data, s.len);
        out->len = s.len;
    }
    return out;
}

static RT_UNUSED rt_string rt_bytes_to_string(rt_arena* arena, rt_list_uint8* buf) {
    rt_check_array_like(buf->data, buf->len, "list");
    if (buf->len == 0) {
        return RT_LIT(rt_string, (const uint8_t*)"", 0);
    }
    uint8_t* data = (uint8_t*)rt_arena_alloc_count(arena, buf->len + 1, sizeof(uint8_t), false);
    memcpy(data, buf->data, buf->len);
    data[buf->len] = '\0';
    return RT_LIT(rt_string, data, buf->len);
}

static RT_UNUSED void rt_bytes_append_string(rt_list_uint8* buf, rt_string s) {
    rt_bytes_append_raw(buf, s.data, s.len);
}

static RT_UNUSED void rt_bytes_append_bytes(rt_list_uint8* buf, rt_list_uint8* other) {
    rt_check_array_like(buf->data, buf->len, "list");
    rt_check_array_like(other->data, other->len, "list");
    size_t add_len = other->len;
    if (add_len == 0) {
        return;
    }
    if (buf->len > SIZE_MAX - add_len) {
        rt_runtime_fail("byte buffer length overflow");
    }
    size_t old_len = buf->len;
    size_t new_len = old_len + add_len;
    if (new_len > (size_t)INT64_MAX) {
        rt_runtime_fail("byte buffer length overflow");
    }
    if (new_len > buf->cap) {
        rt_list_uint8_reserve(buf, (int64_t)new_len);
    }
    memmove(buf->data + old_len, other->data, add_len);
    buf->len = new_len;
}

static RT_UNUSED bool rt_bytes_equal(rt_list_uint8* a, rt_list_uint8* b) {
    rt_check_array_like(a->data, a->len, "list");
    rt_check_array_like(b->data, b->len, "list");
    if (a->len != b->len) {
        return false;
    }
    if (a->len == 0) {
        return true;
    }
    return memcmp(a->data, b->data, a->len) == 0;
}

static RT_UNUSED void rt_bytes_append_u32_le(rt_list_uint8* buf, uint32_t value) {
    uint8_t raw[4];
    raw[0] = (uint8_t)(value & 0xffu);
    raw[1] = (uint8_t)((value >> 8) & 0xffu);
    raw[2] = (uint8_t)((value >> 16) & 0xffu);
    raw[3] = (uint8_t)((value >> 24) & 0xffu);
    rt_bytes_append_raw(buf, raw, 4);
}

static RT_UNUSED void rt_bytes_append_u32_be(rt_list_uint8* buf, uint32_t value) {
    uint8_t raw[4];
    raw[0] = (uint8_t)((value >> 24) & 0xffu);
    raw[1] = (uint8_t)((value >> 16) & 0xffu);
    raw[2] = (uint8_t)((value >> 8) & 0xffu);
    raw[3] = (uint8_t)(value & 0xffu);
    rt_bytes_append_raw(buf, raw, 4);
}

static RT_UNUSED void rt_bytes_append_i32_le(rt_list_uint8* buf, int32_t value) {
    uint32_t bits = 0;
    memcpy(&bits, &value, sizeof(bits));
    rt_bytes_append_u32_le(buf, bits);
}

static RT_UNUSED void rt_bytes_append_i32_be(rt_list_uint8* buf, int32_t value) {
    uint32_t bits = 0;
    memcpy(&bits, &value, sizeof(bits));
    rt_bytes_append_u32_be(buf, bits);
}

static RT_UNUSED void rt_bytes_append_u64_le(rt_list_uint8* buf, uint64_t value) {
    uint8_t raw[8];
    raw[0] = (uint8_t)(value & 0xffu);
    raw[1] = (uint8_t)((value >> 8) & 0xffu);
    raw[2] = (uint8_t)((value >> 16) & 0xffu);
    raw[3] = (uint8_t)((value >> 24) & 0xffu);
    raw[4] = (uint8_t)((value >> 32) & 0xffu);
    raw[5] = (uint8_t)((value >> 40) & 0xffu);
    raw[6] = (uint8_t)((value >> 48) & 0xffu);
    raw[7] = (uint8_t)((value >> 56) & 0xffu);
    rt_bytes_append_raw(buf, raw, 8);
}

static RT_UNUSED void rt_bytes_append_u64_be(rt_list_uint8* buf, uint64_t value) {
    uint8_t raw[8];
    raw[0] = (uint8_t)((value >> 56) & 0xffu);
    raw[1] = (uint8_t)((value >> 48) & 0xffu);
    raw[2] = (uint8_t)((value >> 40) & 0xffu);
    raw[3] = (uint8_t)((value >> 32) & 0xffu);
    raw[4] = (uint8_t)((value >> 24) & 0xffu);
    raw[5] = (uint8_t)((value >> 16) & 0xffu);
    raw[6] = (uint8_t)((value >> 8) & 0xffu);
    raw[7] = (uint8_t)(value & 0xffu);
    rt_bytes_append_raw(buf, raw, 8);
}

static RT_UNUSED void rt_bytes_append_i64_le(rt_list_uint8* buf, int64_t value) {
    uint64_t bits = 0;
    memcpy(&bits, &value, sizeof(bits));
    rt_bytes_append_u64_le(buf, bits);
}

static RT_UNUSED void rt_bytes_append_i64_be(rt_list_uint8* buf, int64_t value) {
    uint64_t bits = 0;
    memcpy(&bits, &value, sizeof(bits));
    rt_bytes_append_u64_be(buf, bits);
}

static RT_UNUSED void rt_bytes_append_f32_le(rt_list_uint8* buf, float value) {
    uint32_t bits = 0;
    memcpy(&bits, &value, sizeof(bits));
    rt_bytes_append_u32_le(buf, bits);
}

static RT_UNUSED void rt_bytes_append_f32_be(rt_list_uint8* buf, float value) {
    uint32_t bits = 0;
    memcpy(&bits, &value, sizeof(bits));
    rt_bytes_append_u32_be(buf, bits);
}

static RT_UNUSED void rt_bytes_append_f64_le(rt_list_uint8* buf, double value) {
    uint64_t bits = 0;
    memcpy(&bits, &value, sizeof(bits));
    rt_bytes_append_u64_le(buf, bits);
}

static RT_UNUSED void rt_bytes_append_f64_be(rt_list_uint8* buf, double value) {
    uint64_t bits = 0;
    memcpy(&bits, &value, sizeof(bits));
    rt_bytes_append_u64_be(buf, bits);
}

static RT_UNUSED bool rt_bytes_check_range(rt_list_uint8* buf, int64_t offset, size_t width) {
    rt_check_array_like(buf->data, buf->len, "list");
    if (offset < 0) {
        return false;
    }
    uint64_t uoff = (uint64_t)offset;
    uint64_t ulen = (uint64_t)buf->len;
    if (uoff > ulen || ulen - uoff < (uint64_t)width) {
        return false;
    }
    return true;
}

static RT_UNUSED uint32_t rt_bytes_load_u32_le(const uint8_t* p) {
    return ((uint32_t)p[0]) |
           ((uint32_t)p[1] << 8) |
           ((uint32_t)p[2] << 16) |
           ((uint32_t)p[3] << 24);
}

static RT_UNUSED uint32_t rt_bytes_load_u32_be(const uint8_t* p) {
    return ((uint32_t)p[0] << 24) |
           ((uint32_t)p[1] << 16) |
           ((uint32_t)p[2] << 8) |
           ((uint32_t)p[3]);
}

static RT_UNUSED uint64_t rt_bytes_load_u64_le(const uint8_t* p) {
    return ((uint64_t)p[0]) |
           ((uint64_t)p[1] << 8) |
           ((uint64_t)p[2] << 16) |
           ((uint64_t)p[3] << 24) |
           ((uint64_t)p[4] << 32) |
           ((uint64_t)p[5] << 40) |
           ((uint64_t)p[6] << 48) |
           ((uint64_t)p[7] << 56);
}

static RT_UNUSED uint64_t rt_bytes_load_u64_be(const uint8_t* p) {
    return ((uint64_t)p[0] << 56) |
           ((uint64_t)p[1] << 48) |
           ((uint64_t)p[2] << 40) |
           ((uint64_t)p[3] << 32) |
           ((uint64_t)p[4] << 24) |
           ((uint64_t)p[5] << 16) |
           ((uint64_t)p[6] << 8) |
           ((uint64_t)p[7]);
}

static RT_UNUSED trux_tuple_uint32_error rt_bytes_read_u32_le(rt_arena* arena, rt_list_uint8* buf, int64_t offset) {
    if (!rt_bytes_check_range(buf, offset, 4)) {
        return RT_LIT(trux_tuple_uint32_error, 0u, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"byte buffer read out of range", 29)));
    }
    return RT_LIT(trux_tuple_uint32_error, rt_bytes_load_u32_le(buf->data + (size_t)offset), NULL);
}

static RT_UNUSED trux_tuple_uint32_error rt_bytes_read_u32_be(rt_arena* arena, rt_list_uint8* buf, int64_t offset) {
    if (!rt_bytes_check_range(buf, offset, 4)) {
        return RT_LIT(trux_tuple_uint32_error, 0u, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"byte buffer read out of range", 29)));
    }
    return RT_LIT(trux_tuple_uint32_error, rt_bytes_load_u32_be(buf->data + (size_t)offset), NULL);
}

static RT_UNUSED trux_tuple_int32_error rt_bytes_read_i32_le(rt_arena* arena, rt_list_uint8* buf, int64_t offset) {
    if (!rt_bytes_check_range(buf, offset, 4)) {
        return RT_LIT(trux_tuple_int32_error, 0, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"byte buffer read out of range", 29)));
    }
    uint32_t bits = rt_bytes_load_u32_le(buf->data + (size_t)offset);
    int32_t out = 0;
    memcpy(&out, &bits, sizeof(out));
    return RT_LIT(trux_tuple_int32_error, out, NULL);
}

static RT_UNUSED trux_tuple_int32_error rt_bytes_read_i32_be(rt_arena* arena, rt_list_uint8* buf, int64_t offset) {
    if (!rt_bytes_check_range(buf, offset, 4)) {
        return RT_LIT(trux_tuple_int32_error, 0, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"byte buffer read out of range", 29)));
    }
    uint32_t bits = rt_bytes_load_u32_be(buf->data + (size_t)offset);
    int32_t out = 0;
    memcpy(&out, &bits, sizeof(out));
    return RT_LIT(trux_tuple_int32_error, out, NULL);
}

static RT_UNUSED trux_tuple_int_error rt_bytes_read_i64_le(rt_arena* arena, rt_list_uint8* buf, int64_t offset) {
    if (!rt_bytes_check_range(buf, offset, 8)) {
        return RT_LIT(trux_tuple_int_error, 0, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"byte buffer read out of range", 29)));
    }
    uint64_t bits = rt_bytes_load_u64_le(buf->data + (size_t)offset);
    int64_t out = 0;
    memcpy(&out, &bits, sizeof(out));
    return RT_LIT(trux_tuple_int_error, out, NULL);
}

static RT_UNUSED trux_tuple_int_error rt_bytes_read_i64_be(rt_arena* arena, rt_list_uint8* buf, int64_t offset) {
    if (!rt_bytes_check_range(buf, offset, 8)) {
        return RT_LIT(trux_tuple_int_error, 0, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"byte buffer read out of range", 29)));
    }
    uint64_t bits = rt_bytes_load_u64_be(buf->data + (size_t)offset);
    int64_t out = 0;
    memcpy(&out, &bits, sizeof(out));
    return RT_LIT(trux_tuple_int_error, out, NULL);
}

static RT_UNUSED trux_tuple_float32_error rt_bytes_read_f32_le(rt_arena* arena, rt_list_uint8* buf, int64_t offset) {
    if (!rt_bytes_check_range(buf, offset, 4)) {
        return RT_LIT(trux_tuple_float32_error, 0.0f, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"byte buffer read out of range", 29)));
    }
    uint32_t bits = rt_bytes_load_u32_le(buf->data + (size_t)offset);
    float out = 0.0f;
    memcpy(&out, &bits, sizeof(out));
    return RT_LIT(trux_tuple_float32_error, out, NULL);
}

static RT_UNUSED trux_tuple_float32_error rt_bytes_read_f32_be(rt_arena* arena, rt_list_uint8* buf, int64_t offset) {
    if (!rt_bytes_check_range(buf, offset, 4)) {
        return RT_LIT(trux_tuple_float32_error, 0.0f, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"byte buffer read out of range", 29)));
    }
    uint32_t bits = rt_bytes_load_u32_be(buf->data + (size_t)offset);
    float out = 0.0f;
    memcpy(&out, &bits, sizeof(out));
    return RT_LIT(trux_tuple_float32_error, out, NULL);
}

static RT_UNUSED trux_tuple_float_error rt_bytes_read_f64_le(rt_arena* arena, rt_list_uint8* buf, int64_t offset) {
    if (!rt_bytes_check_range(buf, offset, 8)) {
        return RT_LIT(trux_tuple_float_error, 0.0, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"byte buffer read out of range", 29)));
    }
    uint64_t bits = rt_bytes_load_u64_le(buf->data + (size_t)offset);
    double out = 0.0;
    memcpy(&out, &bits, sizeof(out));
    return RT_LIT(trux_tuple_float_error, out, NULL);
}

static RT_UNUSED trux_tuple_float_error rt_bytes_read_f64_be(rt_arena* arena, rt_list_uint8* buf, int64_t offset) {
    if (!rt_bytes_check_range(buf, offset, 8)) {
        return RT_LIT(trux_tuple_float_error, 0.0, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"byte buffer read out of range", 29)));
    }
    uint64_t bits = rt_bytes_load_u64_be(buf->data + (size_t)offset);
    double out = 0.0;
    memcpy(&out, &bits, sizeof(out));
    return RT_LIT(trux_tuple_float_error, out, NULL);
}

static RT_UNUSED rt_string rt_bytes_hex_encode(rt_arena* arena, rt_list_uint8* buf) {
    rt_check_array_like(buf->data, buf->len, "list");
    if (buf->len == 0) {
        return RT_LIT(rt_string, (const uint8_t*)"", 0);
    }
    if (buf->len > (SIZE_MAX - 1) / 2) {
        rt_runtime_fail("hex output too large");
    }
    static const char hex_digits[] = "0123456789abcdef";
    size_t out_len = buf->len * 2;
    uint8_t* out = (uint8_t*)rt_arena_alloc_count(arena, out_len + 1, sizeof(uint8_t), false);
    for (size_t i = 0; i < buf->len; i++) {
        uint8_t b = buf->data[i];
        out[i * 2] = (uint8_t)hex_digits[(b >> 4) & 0x0fu];
        out[i * 2 + 1] = (uint8_t)hex_digits[b & 0x0fu];
    }
    out[out_len] = '\0';
    return RT_LIT(rt_string, out, out_len);
}

static RT_UNUSED int rt_bytes_hex_nibble(uint8_t c) {
    if (c >= '0' && c <= '9') return (int)(c - '0');
    if (c >= 'a' && c <= 'f') return (int)(c - 'a' + 10);
    if (c >= 'A' && c <= 'F') return (int)(c - 'A' + 10);
    return -1;
}

static RT_UNUSED trux_tuple_list_uint8_error rt_bytes_hex_decode(rt_arena* arena, rt_string s) {
    if ((s.len & 1u) != 0) {
        return RT_LIT(trux_tuple_list_uint8_error, rt_list_uint8_new(arena, 0),
                      rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"hex string has odd length", 25)));
    }
    size_t out_len = s.len / 2;
    rt_list_uint8* out = rt_list_uint8_new(arena, out_len);
    for (size_t i = 0; i < out_len; i++) {
        int hi = rt_bytes_hex_nibble(s.data[i * 2]);
        int lo = rt_bytes_hex_nibble(s.data[i * 2 + 1]);
        if (hi < 0 || lo < 0) {
            return RT_LIT(trux_tuple_list_uint8_error, rt_list_uint8_new(arena, 0),
                          rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"invalid hexadecimal character", 29)));
        }
        out->data[i] = (uint8_t)((hi << 4) | lo);
    }
    out->len = out_len;
    return RT_LIT(trux_tuple_list_uint8_error, out, NULL);
}

static RT_UNUSED rt_string rt_bytes_base64_encode_impl(rt_arena* arena, rt_list_uint8* buf, const char* alphabet, bool pad) {
    rt_check_array_like(buf->data, buf->len, "list");
    if (buf->len == 0) {
        return RT_LIT(rt_string, (const uint8_t*)"", 0);
    }
    size_t full_groups = buf->len / 3;
    size_t rem = buf->len % 3;
    if (full_groups > (SIZE_MAX - 5) / 4) {
        rt_runtime_fail("base64 output too large");
    }
    size_t out_len = full_groups * 4;
    if (rem == 1) {
        out_len += pad ? 4 : 2;
    } else if (rem == 2) {
        out_len += pad ? 4 : 3;
    }
    uint8_t* out = (uint8_t*)rt_arena_alloc_count(arena, out_len + 1, sizeof(uint8_t), false);
    size_t di = 0;
    size_t si = 0;
    for (size_t g = 0; g < full_groups; g++) {
        uint32_t v = ((uint32_t)buf->data[si] << 16) |
                     ((uint32_t)buf->data[si + 1] << 8) |
                     ((uint32_t)buf->data[si + 2]);
        si += 3;
        out[di++] = (uint8_t)alphabet[(v >> 18) & 0x3fu];
        out[di++] = (uint8_t)alphabet[(v >> 12) & 0x3fu];
        out[di++] = (uint8_t)alphabet[(v >> 6) & 0x3fu];
        out[di++] = (uint8_t)alphabet[v & 0x3fu];
    }
    if (rem == 1) {
        uint32_t v = (uint32_t)buf->data[si] << 16;
        out[di++] = (uint8_t)alphabet[(v >> 18) & 0x3fu];
        out[di++] = (uint8_t)alphabet[(v >> 12) & 0x3fu];
        if (pad) {
            out[di++] = (uint8_t)'=';
            out[di++] = (uint8_t)'=';
        }
    } else if (rem == 2) {
        uint32_t v = ((uint32_t)buf->data[si] << 16) | ((uint32_t)buf->data[si + 1] << 8);
        out[di++] = (uint8_t)alphabet[(v >> 18) & 0x3fu];
        out[di++] = (uint8_t)alphabet[(v >> 12) & 0x3fu];
        out[di++] = (uint8_t)alphabet[(v >> 6) & 0x3fu];
        if (pad) {
            out[di++] = (uint8_t)'=';
        }
    }
    out[out_len] = '\0';
    return RT_LIT(rt_string, out, out_len);
}

static RT_UNUSED int rt_bytes_base64_val(uint8_t c, bool url_safe) {
    if (c >= 'A' && c <= 'Z') return (int)(c - 'A');
    if (c >= 'a' && c <= 'z') return (int)(c - 'a' + 26);
    if (c >= '0' && c <= '9') return (int)(c - '0' + 52);
    if (url_safe) {
        if (c == '-') return 62;
        if (c == '_') return 63;
    } else {
        if (c == '+') return 62;
        if (c == '/') return 63;
    }
    return -1;
}

static RT_UNUSED trux_tuple_list_uint8_error rt_bytes_base64_decode_impl(rt_arena* arena, rt_string s, bool url_safe) {
    if (s.len == 0) {
        return RT_LIT(trux_tuple_list_uint8_error, rt_list_uint8_new(arena, 0), NULL);
    }
    size_t len = s.len;
    size_t pad = 0;
    if (!url_safe) {
        if ((len & 3u) != 0) {
            return RT_LIT(trux_tuple_list_uint8_error, rt_list_uint8_new(arena, 0),
                          rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"invalid base64 length", 21)));
        }
        if (s.data[len - 1] == '=') {
            pad++;
            if (s.data[len - 2] == '=') {
                pad++;
            }
        }
        len -= pad;
    } else {
        if ((len & 3u) == 1u) {
            return RT_LIT(trux_tuple_list_uint8_error, rt_list_uint8_new(arena, 0),
                          rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"invalid base64 length", 21)));
        }
    }
    size_t full_groups = len / 4;
    size_t rem = len % 4;
    if (!url_safe) {
        if ((pad == 1 && rem != 3) || (pad == 2 && rem != 2) || (pad == 0 && rem != 0)) {
            return RT_LIT(trux_tuple_list_uint8_error, rt_list_uint8_new(arena, 0),
                          rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"invalid base64 padding", 22)));
        }
    }
    size_t out_len = full_groups * 3 + (rem == 2 ? 1 : (rem == 3 ? 2 : 0));
    rt_list_uint8* out = rt_list_uint8_new(arena, out_len);
    size_t si = 0;
    size_t di = 0;
    for (size_t g = 0; g < full_groups; g++) {
        int a = rt_bytes_base64_val(s.data[si], url_safe);
        int b = rt_bytes_base64_val(s.data[si + 1], url_safe);
        int c = rt_bytes_base64_val(s.data[si + 2], url_safe);
        int d = rt_bytes_base64_val(s.data[si + 3], url_safe);
        si += 4;
        if (a < 0 || b < 0 || c < 0 || d < 0) {
            return RT_LIT(trux_tuple_list_uint8_error, rt_list_uint8_new(arena, 0),
                          rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"invalid base64 character", 24)));
        }
        uint32_t v = ((uint32_t)a << 18) | ((uint32_t)b << 12) | ((uint32_t)c << 6) | (uint32_t)d;
        out->data[di++] = (uint8_t)((v >> 16) & 0xffu);
        out->data[di++] = (uint8_t)((v >> 8) & 0xffu);
        out->data[di++] = (uint8_t)(v & 0xffu);
    }
    if (rem == 2) {
        int a = rt_bytes_base64_val(s.data[si], url_safe);
        int b = rt_bytes_base64_val(s.data[si + 1], url_safe);
        if (a < 0 || b < 0) {
            return RT_LIT(trux_tuple_list_uint8_error, rt_list_uint8_new(arena, 0),
                          rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"invalid base64 character", 24)));
        }
        if ((b & 0x0f) != 0) {
            return RT_LIT(trux_tuple_list_uint8_error, rt_list_uint8_new(arena, 0),
                          rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"invalid base64 padding", 22)));
        }
        uint32_t v = ((uint32_t)a << 18) | ((uint32_t)b << 12);
        out->data[di++] = (uint8_t)((v >> 16) & 0xffu);
    } else if (rem == 3) {
        int a = rt_bytes_base64_val(s.data[si], url_safe);
        int b = rt_bytes_base64_val(s.data[si + 1], url_safe);
        int c = rt_bytes_base64_val(s.data[si + 2], url_safe);
        if (a < 0 || b < 0 || c < 0) {
            return RT_LIT(trux_tuple_list_uint8_error, rt_list_uint8_new(arena, 0),
                          rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"invalid base64 character", 24)));
        }
        if ((c & 0x03) != 0) {
            return RT_LIT(trux_tuple_list_uint8_error, rt_list_uint8_new(arena, 0),
                          rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"invalid base64 padding", 22)));
        }
        uint32_t v = ((uint32_t)a << 18) | ((uint32_t)b << 12) | ((uint32_t)c << 6);
        out->data[di++] = (uint8_t)((v >> 16) & 0xffu);
        out->data[di++] = (uint8_t)((v >> 8) & 0xffu);
    }
    out->len = out_len;
    return RT_LIT(trux_tuple_list_uint8_error, out, NULL);
}

static RT_UNUSED rt_string rt_bytes_base64_encode(rt_arena* arena, rt_list_uint8* buf) {
    return rt_bytes_base64_encode_impl(arena, buf, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/", true);
}

static RT_UNUSED trux_tuple_list_uint8_error rt_bytes_base64_decode(rt_arena* arena, rt_string s) {
    return rt_bytes_base64_decode_impl(arena, s, false);
}

static RT_UNUSED rt_string rt_bytes_base64url_encode(rt_arena* arena, rt_list_uint8* buf) {
    return rt_bytes_base64_encode_impl(arena, buf, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_", false);
}

static RT_UNUSED trux_tuple_list_uint8_error rt_bytes_base64url_decode(rt_arena* arena, rt_string s) {
    return rt_bytes_base64_decode_impl(arena, s, true);
}

`
