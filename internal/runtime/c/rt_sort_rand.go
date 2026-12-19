package c

const rtSortRandSource = `static RT_UNUSED int rt_cmp_i64(int64_t a, int64_t b) {
    return (a > b) - (a < b);
}

static RT_UNUSED int rt_cmp_f64(double a, double b) {
    bool a_nan = isnan(a);
    bool b_nan = isnan(b);
    if (a_nan || b_nan) {
        return a_nan == b_nan ? 0 : (a_nan ? -1 : 1);
    }
    return (a > b) - (a < b);
}

static RT_UNUSED int rt_cmp_str(rt_string a, rt_string b) {
    size_t n = a.len < b.len ? a.len : b.len;
    if (n > 0) {
        int c = memcmp(a.data, b.data, n);
        if (c != 0) {
            return c < 0 ? -1 : 1;
        }
    }
    return (a.len > b.len) - (a.len < b.len);
}

#define RT_DEFINE_SORT(NAME, CTYPE, CMP) \
static RT_UNUSED void rt_sort_##NAME(CTYPE* data, size_t len) { \
    rt_check_array_like(data, len, "collection"); \
    if (len < 2) { \
        return; \
    } \
    CTYPE* scratch = (CTYPE*)malloc(len * sizeof(CTYPE)); \
    if (scratch == NULL) { \
        rt_runtime_fail("out of memory in sort"); \
    } \
    CTYPE* src = data; \
    CTYPE* dst = scratch; \
    for (size_t width = 1; width < len; width *= 2) { \
        for (size_t i = 0; i < len; i += 2 * width) { \
            size_t mid = i + width < len ? i + width : len; \
            size_t end = i + 2 * width < len ? i + 2 * width : len; \
            size_t l = i; \
            size_t r = mid; \
            size_t k = i; \
            while (l < mid && r < end) { \
                if (CMP(src[l], src[r]) <= 0) { \
                    dst[k++] = src[l++]; \
                } else { \
                    dst[k++] = src[r++]; \
                } \
            } \
            while (l < mid) { \
                dst[k++] = src[l++]; \
            } \
            while (r < end) { \
                dst[k++] = src[r++]; \
            } \
        } \
        CTYPE* swap_buf = src; \
        src = dst; \
        dst = swap_buf; \
    } \
    if (src != data) { \
        memcpy(data, src, len * sizeof(CTYPE)); \
    } \
    free(scratch); \
} \
static RT_UNUSED void rt_reverse_##NAME(CTYPE* data, size_t len) { \
    rt_check_array_like(data, len, "collection"); \
    for (size_t i = 0; i < len / 2; i++) { \
        CTYPE tmp = data[i]; \
        data[i] = data[len - 1 - i]; \
        data[len - 1 - i] = tmp; \
    } \
} \
static RT_UNUSED bool rt_is_sorted_##NAME(const CTYPE* data, size_t len) { \
    rt_check_array_like(data, len, "collection"); \
    for (size_t i = 1; i < len; i++) { \
        if (CMP(data[i - 1], data[i]) > 0) { \
            return false; \
        } \
    } \
    return true; \
} \
static RT_UNUSED int64_t rt_search_##NAME(const CTYPE* data, size_t len, CTYPE target) { \
    rt_check_array_like(data, len, "collection"); \
    size_t lo = 0; \
    size_t hi = len; \
    while (lo < hi) { \
        size_t mid = lo + (hi - lo) / 2; \
        if (CMP(data[mid], target) < 0) { \
            lo = mid + 1; \
        } else { \
            hi = mid; \
        } \
    } \
    return (int64_t)lo; \
} \
static RT_UNUSED trux_tuple_int_bool rt_binary_search_##NAME(const CTYPE* data, size_t len, CTYPE target) { \
    int64_t idx = rt_search_##NAME(data, len, target); \
    bool found = (size_t)idx < len && CMP(data[(size_t)idx], target) == 0; \
    return RT_LIT(trux_tuple_int_bool, idx, found); \
}

RT_DEFINE_SORT(ints, int64_t, rt_cmp_i64)
RT_DEFINE_SORT(floats, double, rt_cmp_f64)
RT_DEFINE_SORT(strings, rt_string, rt_cmp_str)

typedef struct trux_rand_rng {
    uint64_t s[4];
} trux_rand_rng;

static RT_UNUSED uint64_t rt_rand_splitmix64(uint64_t* state) {
    uint64_t z = (*state += UINT64_C(0x9e3779b97f4a7c15));
    z = (z ^ (z >> 30)) * UINT64_C(0xbf58476d1ce4e5b9);
    z = (z ^ (z >> 27)) * UINT64_C(0x94d049bb133111eb);
    return z ^ (z >> 31);
}

static RT_UNUSED uint64_t rt_rand_rotl64(uint64_t x, int k) {
    return (x << k) | (x >> (64 - k));
}

static RT_UNUSED trux_rand_rng* rt_rand_new(rt_arena* arena, int64_t seed) {
    trux_rand_rng* r = (trux_rand_rng*)rt_arena_alloc(arena, sizeof(trux_rand_rng));
    uint64_t sm = (uint64_t)seed;
    r->s[0] = rt_rand_splitmix64(&sm);
    r->s[1] = rt_rand_splitmix64(&sm);
    r->s[2] = rt_rand_splitmix64(&sm);
    r->s[3] = rt_rand_splitmix64(&sm);
    return r;
}

static RT_UNUSED trux_rand_rng* rt_rand_rng_clone(rt_arena* arena, trux_rand_rng* r) {
    if (r == NULL) {
        return NULL;
    }
    static const uint8_t trux_clone_tag = 0;
    rt_clone_guard _cg;
    rt_clone_enter(&_cg, arena);
    trux_rand_rng* existing = (trux_rand_rng*)rt_clone_lookup(r, &trux_clone_tag);
    if (existing != NULL) {
        rt_clone_leave(&_cg);
        return existing;
    }
    trux_rand_rng* copy = (trux_rand_rng*)rt_arena_alloc(arena, sizeof(trux_rand_rng));
    *copy = *r;
    rt_clone_insert(r, &trux_clone_tag, copy);
    rt_clone_leave(&_cg);
    return copy;
}

static RT_UNUSED uint64_t rt_rand_next_u64(trux_rand_rng* r) {
    if (r == NULL) {
        rt_runtime_fail("nil rand.Rng");
    }
    const uint64_t result = rt_rand_rotl64(r->s[1] * 5u, 7) * 9u;
    const uint64_t t = r->s[1] << 17;
    r->s[2] ^= r->s[0];
    r->s[3] ^= r->s[1];
    r->s[1] ^= r->s[2];
    r->s[0] ^= r->s[3];
    r->s[2] ^= t;
    r->s[3] = rt_rand_rotl64(r->s[3], 45);
    return result;
}

static RT_UNUSED uint64_t rt_rand_bounded_u64(trux_rand_rng* r, uint64_t bound) {
    uint64_t threshold = (uint64_t)(UINT64_C(0) - bound) % bound;
    for (;;) {
        uint64_t v = rt_rand_next_u64(r);
        if (v >= threshold) {
            return v % bound;
        }
    }
}

static RT_UNUSED int64_t rt_rand_next_int(trux_rand_rng* r) {
    return (int64_t)(rt_rand_next_u64(r) >> 1);
}

static RT_UNUSED int64_t rt_rand_intn(trux_rand_rng* r, int64_t n) {
    if (n <= 0) {
        rt_runtime_fail("rand.intn bound must be positive");
    }
    return (int64_t)rt_rand_bounded_u64(r, (uint64_t)n);
}

static RT_UNUSED int64_t rt_rand_int_range(trux_rand_rng* r, int64_t lo, int64_t hi) {
    if (lo >= hi) {
        rt_runtime_fail("rand.intRange requires lo < hi");
    }
    uint64_t span = (uint64_t)hi - (uint64_t)lo;
    uint64_t offset = rt_rand_bounded_u64(r, span);
    return (int64_t)((uint64_t)lo + offset);
}

static RT_UNUSED double rt_rand_next_float(trux_rand_rng* r) {
    return (double)(rt_rand_next_u64(r) >> 11) * (1.0 / 9007199254740992.0);
}

#define RT_DEFINE_SHUFFLE(NAME, CTYPE) \
static RT_UNUSED void rt_rand_shuffle_##NAME(trux_rand_rng* r, CTYPE* data, size_t len) { \
    rt_check_array_like(data, len, "collection"); \
    if (r == NULL) { \
        rt_runtime_fail("nil rand.Rng"); \
    } \
    for (size_t i = len; i > 1; i--) { \
        size_t j = (size_t)rt_rand_bounded_u64(r, (uint64_t)i); \
        CTYPE tmp = data[i - 1]; \
        data[i - 1] = data[j]; \
        data[j] = tmp; \
    } \
}

RT_DEFINE_SHUFFLE(ints, int64_t)
RT_DEFINE_SHUFFLE(floats, double)
RT_DEFINE_SHUFFLE(strings, rt_string)

`
