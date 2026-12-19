package c

const rtFmtSource = `static RT_UNUSED trux_tuple_int_error rt_strconv_parse_int_base(rt_arena* arena, rt_string s, int64_t base) {
    rt_check_string(s);
    if (base < 2 || base > 36) {
        return RT_LIT(trux_tuple_int_error, 0, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"invalid integer base", 20)));
    }
    if (s.len == 0) {
        return RT_LIT(trux_tuple_int_error, 0, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"invalid integer syntax", 22)));
    }
    size_t i = 0;
    bool neg = false;
    if (s.data[0] == '-') {
        neg = true;
        i = 1;
    } else if (s.data[0] == '+') {
        i = 1;
    }
    if (i >= s.len) {
        return RT_LIT(trux_tuple_int_error, 0, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"invalid integer syntax", 22)));
    }
    uint64_t limit = neg ? ((uint64_t)INT64_MAX + 1u) : (uint64_t)INT64_MAX;
    uint64_t ubase = (uint64_t)base;
    uint64_t acc = 0;
    for (; i < s.len; i++) {
        uint8_t ch = s.data[i];
        uint64_t digit = 0;
        if (ch >= '0' && ch <= '9') {
            digit = (uint64_t)(ch - '0');
        } else if (ch >= 'a' && ch <= 'z') {
            digit = (uint64_t)(ch - 'a' + 10);
        } else if (ch >= 'A' && ch <= 'Z') {
            digit = (uint64_t)(ch - 'A' + 10);
        } else {
            return RT_LIT(trux_tuple_int_error, 0, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"invalid integer syntax", 22)));
        }
        if (digit >= ubase) {
            return RT_LIT(trux_tuple_int_error, 0, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"invalid integer syntax", 22)));
        }
        if (acc > (limit - digit) / ubase) {
            return RT_LIT(trux_tuple_int_error, 0, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"integer value out of range", 26)));
        }
        acc = acc * ubase + digit;
    }
    int64_t out = 0;
    if (neg) {
        if (acc == ((uint64_t)INT64_MAX + 1u)) {
            out = INT64_MIN;
        } else {
            out = -(int64_t)acc;
        }
    } else {
        out = (int64_t)acc;
    }
    return RT_LIT(trux_tuple_int_error, out, NULL);
}

static RT_UNUSED trux_tuple_int_error rt_strconv_parse_int(rt_arena* arena, rt_string s) {
    return rt_strconv_parse_int_base(arena, s, 10);
}

static RT_UNUSED trux_tuple_float_error rt_strconv_parse_float(rt_arena* arena, rt_string s) {
    rt_check_string(s);
    if (s.len == 0) {
        return RT_LIT(trux_tuple_float_error, 0.0, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"invalid float syntax", 20)));
    }
    if (rt_strings_is_ascii_space(s.data[0]) || rt_strings_is_ascii_space(s.data[s.len - 1])) {
        return RT_LIT(trux_tuple_float_error, 0.0, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"invalid float syntax", 20)));
    }
    for (size_t i = 0; i < s.len; i++) {
        if (s.data[i] == '\0') {
            return RT_LIT(trux_tuple_float_error, 0.0, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"invalid float syntax", 20)));
        }
    }
    char stack_buf[128];
    char* buf = stack_buf;
    if (s.len >= sizeof(stack_buf)) {
        buf = (char*)malloc(s.len + 1);
        if (buf == NULL) {
            rt_runtime_fail("allocation failed");
        }
    }
    memcpy(buf, s.data, s.len);
    buf[s.len] = '\0';
    errno = 0;
    char* end = NULL;
    double val = strtod(buf, &end);
    bool full = (end == buf + s.len);
    int errnum = errno;
    if (buf != stack_buf) {
        free(buf);
    }
    if (!full) {
        return RT_LIT(trux_tuple_float_error, 0.0, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"invalid float syntax", 20)));
    }
    if (errnum == ERANGE && (val == HUGE_VAL || val == -HUGE_VAL)) {
        return RT_LIT(trux_tuple_float_error, 0.0, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"float value out of range", 24)));
    }
    return RT_LIT(trux_tuple_float_error, val, NULL);
}

static RT_UNUSED trux_tuple_bool_error rt_strconv_parse_bool(rt_arena* arena, rt_string s) {
    rt_check_string(s);
    if (s.len == 4 && memcmp(s.data, "true", 4) == 0) {
        return RT_LIT(trux_tuple_bool_error, true, NULL);
    }
    if (s.len == 5 && memcmp(s.data, "false", 5) == 0) {
        return RT_LIT(trux_tuple_bool_error, false, NULL);
    }
    return RT_LIT(trux_tuple_bool_error, false, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"invalid bool syntax", 19)));
}

static RT_UNUSED rt_string rt_strconv_format_int_base(rt_arena* arena, int64_t value, int64_t base) {
    if (base < 2 || base > 36) {
        rt_runtime_fail("strconv.formatIntBase base must be between 2 and 36");
    }
    static const char digits[] = "0123456789abcdefghijklmnopqrstuvwxyz";
    char buf[70];
    size_t pos = sizeof(buf);
    bool neg = value < 0;
    uint64_t mag = neg ? ((uint64_t)(-(value + 1)) + 1u) : (uint64_t)value;
    uint64_t ubase = (uint64_t)base;
    if (mag == 0) {
        buf[--pos] = '0';
    } else {
        while (mag > 0) {
            buf[--pos] = digits[mag % ubase];
            mag /= ubase;
        }
    }
    if (neg) {
        buf[--pos] = '-';
    }
    size_t len = sizeof(buf) - pos;
    uint8_t* out = (uint8_t*)rt_arena_alloc(arena, len);
    memcpy(out, buf + pos, len);
    return RT_LIT(rt_string, out, len);
}

static RT_UNUSED rt_string rt_strconv_format_int(rt_arena* arena, int64_t value) {
    return rt_strconv_format_int_base(arena, value, 10);
}

static RT_UNUSED rt_string rt_strconv_format_float(rt_arena* arena, double value, int64_t precision) {
    char stack_buf[128];
    int needed = 0;
    if (precision < 0) {
        needed = snprintf(stack_buf, sizeof(stack_buf), "%g", value);
    } else {
        int prec = precision > 1000 ? 1000 : (int)precision;
        needed = snprintf(stack_buf, sizeof(stack_buf), "%.*f", prec, value);
    }
    if (needed < 0) {
        rt_runtime_fail("float formatting failed");
    }
    size_t len = (size_t)needed;
    uint8_t* out = (uint8_t*)rt_arena_alloc(arena, len);
    if (len < sizeof(stack_buf)) {
        memcpy(out, stack_buf, len);
    } else {
        char* tmp = (char*)malloc(len + 1);
        if (tmp == NULL) {
            rt_runtime_fail("allocation failed");
        }
        if (precision < 0) {
            snprintf(tmp, len + 1, "%g", value);
        } else {
            int prec = precision > 1000 ? 1000 : (int)precision;
            snprintf(tmp, len + 1, "%.*f", prec, value);
        }
        memcpy(out, tmp, len);
        free(tmp);
    }
    return RT_LIT(rt_string, out, len);
}

static RT_UNUSED rt_string rt_strconv_format_bool(rt_arena* arena, bool value) {
    const char* lit = value ? "true" : "false";
    size_t len = value ? 4 : 5;
    uint8_t* out = (uint8_t*)rt_arena_alloc(arena, len);
    memcpy(out, lit, len);
    return RT_LIT(rt_string, out, len);
}

typedef enum {
    RT_FMT_INT = 0,
    RT_FMT_UINT = 1,
    RT_FMT_FLOAT = 2,
    RT_FMT_BOOL = 3,
    RT_FMT_STRING = 4,
    RT_FMT_ERROR = 5
} rt_fmt_kind;

typedef struct {
    rt_fmt_kind kind;
    int64_t i;
    uint64_t u;
    double f;
    bool b;
    rt_string s;
    rt_error e;
} rt_fmt_arg;

static RT_UNUSED rt_fmt_arg rt_fmt_arg_i64(int64_t v) {
    rt_fmt_arg a;
    memset(&a, 0, sizeof(a));
    a.kind = RT_FMT_INT;
    a.i = v;
    return a;
}

static RT_UNUSED rt_fmt_arg rt_fmt_arg_u64(uint64_t v) {
    rt_fmt_arg a;
    memset(&a, 0, sizeof(a));
    a.kind = RT_FMT_UINT;
    a.u = v;
    return a;
}

static RT_UNUSED rt_fmt_arg rt_fmt_arg_f64(double v) {
    rt_fmt_arg a;
    memset(&a, 0, sizeof(a));
    a.kind = RT_FMT_FLOAT;
    a.f = v;
    return a;
}

static RT_UNUSED rt_fmt_arg rt_fmt_arg_bool(bool v) {
    rt_fmt_arg a;
    memset(&a, 0, sizeof(a));
    a.kind = RT_FMT_BOOL;
    a.b = v;
    return a;
}

static RT_UNUSED rt_fmt_arg rt_fmt_arg_str(rt_string v) {
    rt_fmt_arg a;
    memset(&a, 0, sizeof(a));
    a.kind = RT_FMT_STRING;
    a.s = v;
    return a;
}

static RT_UNUSED rt_fmt_arg rt_fmt_arg_err(rt_error v) {
    rt_fmt_arg a;
    memset(&a, 0, sizeof(a));
    a.kind = RT_FMT_ERROR;
    a.e = v;
    return a;
}

static RT_UNUSED void rt_fmt_buf_push(uint8_t** data, size_t* len, size_t* cap, const uint8_t* src, size_t n) {
    if (n == 0) {
        return;
    }
    if (*len > SIZE_MAX - n) {
        rt_runtime_fail("fmt output size overflow");
    }
    size_t need = *len + n;
    if (need > *cap) {
        size_t next_cap = *cap == 0 ? 64 : *cap;
        while (next_cap < need) {
            if (next_cap > SIZE_MAX / 2) {
                next_cap = need;
                break;
            }
            next_cap *= 2;
        }
        uint8_t* next = (uint8_t*)realloc(*data, next_cap);
        if (next == NULL) {
            rt_runtime_fail("allocation failed");
        }
        *data = next;
        *cap = next_cap;
    }
    memcpy(*data + *len, src, n);
    *len = need;
}

static RT_UNUSED void rt_fmt_buf_push_cstr(uint8_t** data, size_t* len, size_t* cap, const char* s) {
    rt_fmt_buf_push(data, len, cap, (const uint8_t*)s, strlen(s));
}

static RT_UNUSED void rt_fmt_buf_push_padded(uint8_t** data, size_t* len, size_t* cap, const uint8_t* src, size_t n, int width, bool left_align, bool zero_pad, bool has_sign_prefix) {
    if (width <= 0 || (size_t)width <= n) {
        rt_fmt_buf_push(data, len, cap, src, n);
        return;
    }
    size_t pad = (size_t)width - n;
    uint8_t pad_ch = (zero_pad && !left_align) ? (uint8_t)'0' : (uint8_t)' ';
    if (left_align) {
        rt_fmt_buf_push(data, len, cap, src, n);
        for (size_t i = 0; i < pad; i++) {
            rt_fmt_buf_push(data, len, cap, &pad_ch, 1);
        }
        return;
    }
    if (zero_pad && has_sign_prefix && n > 0 && (src[0] == '-' || src[0] == '+' || src[0] == ' ')) {
        rt_fmt_buf_push(data, len, cap, src, 1);
        for (size_t i = 0; i < pad; i++) {
            rt_fmt_buf_push(data, len, cap, &pad_ch, 1);
        }
        rt_fmt_buf_push(data, len, cap, src + 1, n - 1);
        return;
    }
    for (size_t i = 0; i < pad; i++) {
        rt_fmt_buf_push(data, len, cap, &pad_ch, 1);
    }
    rt_fmt_buf_push(data, len, cap, src, n);
}

static RT_UNUSED void rt_fmt_format_one(uint8_t** data, size_t* len, size_t* cap, rt_fmt_arg arg, char verb, int width, int prec, bool left_align, bool zero_pad, bool plus_sign, bool space_sign) {
    char num_buf[128];
    if (verb == 'v') {
        switch (arg.kind) {
        case RT_FMT_INT: verb = 'd'; break;
        case RT_FMT_UINT: verb = 'd'; break;
        case RT_FMT_FLOAT: verb = 'g'; break;
        case RT_FMT_BOOL: verb = 't'; break;
        case RT_FMT_STRING: verb = 's'; break;
        case RT_FMT_ERROR: verb = 's'; break;
        }
    }
    switch (verb) {
    case 'd': {
        if (arg.kind == RT_FMT_INT) {
            const char* prefix = "";
            if (arg.i >= 0) {
                if (plus_sign) prefix = "+";
                else if (space_sign) prefix = " ";
            }
            int n = snprintf(num_buf, sizeof(num_buf), "%s%" PRId64, prefix, arg.i);
            rt_fmt_buf_push_padded(data, len, cap, (const uint8_t*)num_buf, (size_t)n, width, left_align, zero_pad, true);
        } else if (arg.kind == RT_FMT_UINT) {
            const char* prefix = plus_sign ? "+" : (space_sign ? " " : "");
            int n = snprintf(num_buf, sizeof(num_buf), "%s%" PRIu64, prefix, arg.u);
            rt_fmt_buf_push_padded(data, len, cap, (const uint8_t*)num_buf, (size_t)n, width, left_align, zero_pad, true);
        } else {
            rt_fmt_buf_push_cstr(data, len, cap, "%!d");
        }
        break;
    }
    case 'x':
    case 'X': {
        uint64_t uv = 0;
        bool neg = false;
        if (arg.kind == RT_FMT_INT) {
            if (arg.i < 0) {
                neg = true;
                uv = ((uint64_t)(-(arg.i + 1)) + 1u);
            } else {
                uv = (uint64_t)arg.i;
            }
        } else if (arg.kind == RT_FMT_UINT) {
            uv = arg.u;
        } else {
            rt_fmt_buf_push_cstr(data, len, cap, "%!x");
            break;
        }
        const char* fmt_str = (verb == 'x') ? (neg ? "-%" PRIx64 : "%" PRIx64) : (neg ? "-%" PRIX64 : "%" PRIX64);
        int n = snprintf(num_buf, sizeof(num_buf), fmt_str, uv);
        rt_fmt_buf_push_padded(data, len, cap, (const uint8_t*)num_buf, (size_t)n, width, left_align, zero_pad, true);
        break;
    }
    case 'f':
    case 'g': {
        if (arg.kind != RT_FMT_FLOAT) {
            rt_fmt_buf_push_cstr(data, len, cap, "%!f");
            break;
        }
        int p = prec >= 0 ? (prec > 1000 ? 1000 : prec) : (verb == 'f' ? 6 : 6);
        int needed = 0;
        if (verb == 'f') {
            if (plus_sign) needed = snprintf(num_buf, sizeof(num_buf), "%+.*f", p, arg.f);
            else if (space_sign) needed = snprintf(num_buf, sizeof(num_buf), "% .*f", p, arg.f);
            else needed = snprintf(num_buf, sizeof(num_buf), "%.*f", p, arg.f);
        } else {
            if (prec >= 0) {
                if (plus_sign) needed = snprintf(num_buf, sizeof(num_buf), "%+.*g", p, arg.f);
                else if (space_sign) needed = snprintf(num_buf, sizeof(num_buf), "% .*g", p, arg.f);
                else needed = snprintf(num_buf, sizeof(num_buf), "%.*g", p, arg.f);
            } else {
                if (plus_sign) needed = snprintf(num_buf, sizeof(num_buf), "%+g", arg.f);
                else if (space_sign) needed = snprintf(num_buf, sizeof(num_buf), "% g", arg.f);
                else needed = snprintf(num_buf, sizeof(num_buf), "%g", arg.f);
            }
        }
        if (needed >= 0 && (size_t)needed < sizeof(num_buf)) {
            rt_fmt_buf_push_padded(data, len, cap, (const uint8_t*)num_buf, (size_t)needed, width, left_align, zero_pad, true);
        } else if (needed > 0) {
            char* tmp = (char*)malloc((size_t)needed + 1);
            if (tmp == NULL) {
                rt_runtime_fail("allocation failed");
            }
            if (verb == 'f') snprintf(tmp, (size_t)needed + 1, "%.*f", p, arg.f);
            else snprintf(tmp, (size_t)needed + 1, "%g", arg.f);
            rt_fmt_buf_push_padded(data, len, cap, (const uint8_t*)tmp, (size_t)needed, width, left_align, zero_pad, true);
            free(tmp);
        }
        break;
    }
    case 't': {
        if (arg.kind != RT_FMT_BOOL) {
            rt_fmt_buf_push_cstr(data, len, cap, "%!t");
            break;
        }
        const char* lit = arg.b ? "true" : "false";
        rt_fmt_buf_push_padded(data, len, cap, (const uint8_t*)lit, strlen(lit), width, left_align, false, false);
        break;
    }
    case 's': {
        if (arg.kind == RT_FMT_STRING) {
            rt_check_string(arg.s);
            rt_fmt_buf_push_padded(data, len, cap, arg.s.data, arg.s.len, width, left_align, false, false);
        } else if (arg.kind == RT_FMT_ERROR) {
            if (arg.e == NULL) {
                const char* lit = "<nil>";
                rt_fmt_buf_push_padded(data, len, cap, (const uint8_t*)lit, 5, width, left_align, false, false);
            } else {
                rt_check_string(arg.e->message);
                rt_fmt_buf_push_padded(data, len, cap, arg.e->message.data, arg.e->message.len, width, left_align, false, false);
            }
        } else {
            rt_fmt_buf_push_cstr(data, len, cap, "%!s");
        }
        break;
    }
    default:
        rt_fmt_buf_push_cstr(data, len, cap, "%!?");
        break;
    }
}

static RT_UNUSED rt_string rt_fmt_sprintf(rt_arena* arena, rt_string format, const rt_fmt_arg* args, size_t arg_count) {
    rt_check_string(format);
    uint8_t* data = NULL;
    size_t len = 0;
    size_t cap = 0;
    size_t arg_idx = 0;
    size_t lit_start = 0;
    for (size_t i = 0; i < format.len; i++) {
        if (format.data[i] != '%') {
            continue;
        }
        if (i > lit_start) {
            rt_fmt_buf_push(&data, &len, &cap, format.data + lit_start, i - lit_start);
        }
        i++;
        if (i >= format.len) {
            uint8_t pct = '%';
            rt_fmt_buf_push(&data, &len, &cap, &pct, 1);
            lit_start = format.len;
            break;
        }
        if (format.data[i] == '%') {
            uint8_t pct = '%';
            rt_fmt_buf_push(&data, &len, &cap, &pct, 1);
            lit_start = i + 1;
            continue;
        }
        bool left_align = false;
        bool plus_sign = false;
        bool space_sign = false;
        bool zero_pad = false;
        while (i < format.len) {
            uint8_t ch = format.data[i];
            if (ch == '-') left_align = true;
            else if (ch == '+') plus_sign = true;
            else if (ch == ' ') space_sign = true;
            else if (ch == '0') zero_pad = true;
            else break;
            i++;
        }
        int width = 0;
        while (i < format.len && format.data[i] >= '0' && format.data[i] <= '9') {
            if (width < 10000) {
                width = width * 10 + (int)(format.data[i] - '0');
            }
            i++;
        }
        int prec = -1;
        if (i < format.len && format.data[i] == '.') {
            i++;
            prec = 0;
            while (i < format.len && format.data[i] >= '0' && format.data[i] <= '9') {
                if (prec < 1000) {
                    prec = prec * 10 + (int)(format.data[i] - '0');
                }
                i++;
            }
        }
        if (i >= format.len) {
            lit_start = format.len;
            break;
        }
        char verb = (char)format.data[i];
        if (arg_idx < arg_count) {
            rt_fmt_format_one(&data, &len, &cap, args[arg_idx++], verb, width, prec, left_align, zero_pad, plus_sign, space_sign);
        } else {
            rt_fmt_buf_push_cstr(&data, &len, &cap, "%!(MISSING)");
        }
        lit_start = i + 1;
    }
    if (lit_start < format.len) {
        rt_fmt_buf_push(&data, &len, &cap, format.data + lit_start, format.len - lit_start);
    }
    if (len == 0) {
        free(data);
        return RT_LIT(rt_string, NULL, 0);
    }
    uint8_t* arena_out = (uint8_t*)rt_arena_alloc(arena, len);
    memcpy(arena_out, data, len);
    free(data);
    return RT_LIT(rt_string, arena_out, len);
}

static RT_UNUSED void rt_fmt_printf(rt_arena* arena, rt_string format, const rt_fmt_arg* args, size_t arg_count) {
    rt_string out = rt_fmt_sprintf(arena, format, args, arg_count);
    if (out.len > 0) {
        fwrite(out.data, 1, out.len, stdout);
    }
}

static RT_UNUSED void rt_fmt_println(rt_arena* arena, const rt_fmt_arg* args, size_t arg_count) {
    (void)arena;
    uint8_t* data = NULL;
    size_t len = 0;
    size_t cap = 0;
    uint8_t sp = ' ';
    uint8_t nl = '\n';
    for (size_t i = 0; i < arg_count; i++) {
        if (i > 0) {
            rt_fmt_buf_push(&data, &len, &cap, &sp, 1);
        }
        rt_fmt_format_one(&data, &len, &cap, args[i], 'v', 0, -1, false, false, false, false);
    }
    rt_fmt_buf_push(&data, &len, &cap, &nl, 1);
    fwrite(data, 1, len, stdout);
    free(data);
}

static RT_UNUSED void rt_testing_print_fmt_arg(FILE* stream, rt_fmt_arg arg) {
    uint8_t* data = NULL;
    size_t len = 0;
    size_t cap = 0;
    rt_fmt_format_one(&data, &len, &cap, arg, 'v', 0, -1, false, false, false, false);
    if (len > 0) {
        fwrite(data, 1, len, stream);
    }
    free(data);
}

static RT_UNUSED void rt_testing_assert_eq_at(bool equal, rt_fmt_arg got, rt_fmt_arg want, rt_string msg, const char* file, int line, int col) {
    if (equal) {
        return;
    }
    fprintf(stderr, "assertion failed: ");
    if (msg.len > 0) {
        fwrite(msg.data, 1, msg.len, stderr);
    }
    fprintf(stderr, "\n  got:  ");
    rt_testing_print_fmt_arg(stderr, got);
    fprintf(stderr, "\n  want: ");
    rt_testing_print_fmt_arg(stderr, want);
    fprintf(stderr, "\n  at %s:%d:%d\n", file, line, col);
    exit(1);
}

static RT_UNUSED void rt_testing_assert_ne_at(bool equal, rt_fmt_arg got, rt_string msg, const char* file, int line, int col) {
    if (!equal) {
        return;
    }
    fprintf(stderr, "assertion failed: ");
    if (msg.len > 0) {
        fwrite(msg.data, 1, msg.len, stderr);
    }
    fprintf(stderr, "\n  got unexpected equal value: ");
    rt_testing_print_fmt_arg(stderr, got);
    fprintf(stderr, "\n  at %s:%d:%d\n", file, line, col);
    exit(1);
}

static RT_UNUSED void rt_testing_assert_approx_at(double got, double want, double tol, rt_string msg, const char* file, int line, int col) {
    double diff = fabs(got - want);
    if (!isnan(got) && !isnan(want) && !isnan(tol) && tol >= 0.0 && diff <= tol) {
        return;
    }
    fprintf(stderr, "assertion failed: ");
    if (msg.len > 0) {
        fwrite(msg.data, 1, msg.len, stderr);
    }
    fprintf(stderr, "\n  got:  %.15g\n  want: %.15g (+/- %.15g, diff=%.15g)\n  at %s:%d:%d\n", got, want, tol, diff, file, line, col);
    exit(1);
}

static RT_UNUSED void rt_testing_assert_bool_at(bool cond, bool want, rt_string msg, const char* file, int line, int col) {
    if (cond == want) {
        return;
    }
    fprintf(stderr, "assertion failed: ");
    if (msg.len > 0) {
        fwrite(msg.data, 1, msg.len, stderr);
    }
    fprintf(stderr, "\n  got:  %s\n  want: %s\n  at %s:%d:%d\n", cond ? "true" : "false", want ? "true" : "false", file, line, col);
    exit(1);
}

static RT_UNUSED void rt_testing_assert_nil_at(rt_error err, rt_string msg, const char* file, int line, int col) {
    if (err == NULL) {
        return;
    }
    fprintf(stderr, "assertion failed: ");
    if (msg.len > 0) {
        fwrite(msg.data, 1, msg.len, stderr);
    }
    fprintf(stderr, "\n  got error: ");
    rt_string em = rt_error_message(err);
    if (em.len > 0) {
        fwrite(em.data, 1, em.len, stderr);
    }
    fprintf(stderr, "\n  want: nil\n  at %s:%d:%d\n", file, line, col);
    exit(1);
}

static RT_UNUSED void rt_testing_assert_err_at(rt_error err, rt_string msg, const char* file, int line, int col) {
    if (err != NULL) {
        return;
    }
    fprintf(stderr, "assertion failed: ");
    if (msg.len > 0) {
        fwrite(msg.data, 1, msg.len, stderr);
    }
    fprintf(stderr, "\n  got:  nil\n  want: non-nil error\n  at %s:%d:%d\n", file, line, col);
    exit(1);
}

static RT_UNUSED void rt_testing_assert_contains_at(rt_string haystack, rt_string needle, rt_string msg, const char* file, int line, int col) {
    if (rt_string_contains(needle, haystack)) {
        return;
    }
    fprintf(stderr, "assertion failed: ");
    if (msg.len > 0) {
        fwrite(msg.data, 1, msg.len, stderr);
    }
    fprintf(stderr, "\n  text: ");
    if (haystack.len > 0) {
        fwrite(haystack.data, 1, haystack.len, stderr);
    }
    fprintf(stderr, "\n  missing substring: ");
    if (needle.len > 0) {
        fwrite(needle.data, 1, needle.len, stderr);
    }
    fprintf(stderr, "\n  at %s:%d:%d\n", file, line, col);
    exit(1);
}

`
