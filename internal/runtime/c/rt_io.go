package c

const rtIOBaseSource = `static RT_UNUSED rt_string rt_string_trim_ascii(rt_string value) {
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

static RT_UNUSED trux_tuple_int_error rt_try_read_int(rt_arena* arena) {
    rt_string line = rt_string_trim_ascii(rt_read_line(arena));
    if (line.len && memchr(line.data, 0, line.len)) {
        return RT_LIT(trux_tuple_int_error, 0, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"invalid int input", 17)));
    }
    char* text = rt_string_to_c_string(line, "integer input");
    errno = 0;
    char* end = NULL;
    long long value = strtoll(text, &end, 10);
    if (errno == ERANGE || end == text || *end != 0) {
        free(text);
        return RT_LIT(trux_tuple_int_error, 0, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"invalid int input", 17)));
    }
    free(text);
    return RT_LIT(trux_tuple_int_error, (int64_t)value, NULL);
}

static RT_UNUSED int64_t rt_read_int(rt_arena* arena) {
    trux_tuple_int_error result = rt_try_read_int(arena);
    if (result.f1 != NULL) rt_runtime_fail("invalid int input");
    return result.f0;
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
    rt_check_string(path);
    if (path.len && memchr(path.data, 0, path.len)) {
        return RT_LIT(trux_tuple_string_error, RT_LIT(rt_string, NULL, 0), rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"invalid file path", 17)));
    }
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

static RT_UNUSED void rt_print_int32(int32_t value) {
    printf("%" PRId32, value);
}

static RT_UNUSED void rt_print_uint8(uint8_t value) {
    printf("%" PRIu8, value);
}

static RT_UNUSED void rt_print_uint32(uint32_t value) {
    printf("%" PRIu32, value);
}

static RT_UNUSED void rt_print_float(double value) {
    printf("%.15g", value);
}

static RT_UNUSED void rt_print_float32(float value) {
    printf("%.7g", (double)value);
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

`

const rtIOExtraSource = `typedef struct {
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

static RT_UNUSED trux_tuple_slice_int_error rt_read_ppm_impl(rt_arena* arena, rt_string path, bool check_size, int64_t width, int64_t height) {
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
    if (check_size && (width != header.width || height != header.height)) {
        return RT_LIT(trux_tuple_slice_int_error, rt_make_slice_int(arena, 0), rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"unexpected ppm dimensions", 25)));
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

static RT_UNUSED trux_tuple_slice_int_error rt_read_ppm(rt_arena* arena, rt_string path) {
    return rt_read_ppm_impl(arena, path, false, 0, 0);
}

static RT_UNUSED trux_tuple_slice_int_error rt_read_ppm_sized(rt_arena* arena, rt_string path, int64_t width, int64_t height) {
    return rt_read_ppm_impl(arena, path, true, width, height);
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

static RT_UNUSED void rt_os_set_args(int argc, char** argv) {
    (void)argc;
    (void)argv;
}

static RT_UNUSED rt_list_string* rt_os_args(rt_arena* arena) {
    return rt_list_string_new(arena, 0);
}

static RT_UNUSED void rt_os_exit(int64_t code) {
    (void)code;
}

static RT_UNUSED rt_string rt_os_getenv(rt_arena* arena, rt_string key) {
    (void)arena;
    (void)key;
    return RT_LIT(rt_string, NULL, 0);
}

static RT_UNUSED trux_tuple_string_bool rt_os_lookup_env(rt_arena* arena, rt_string key) {
    (void)arena;
    (void)key;
    return RT_LIT(trux_tuple_string_bool, RT_LIT(rt_string, NULL, 0), false);
}
#else
typedef struct {
    rt_string* keys;
    rt_string* values;
    int64_t len;
    int64_t cap;
} rt_env_table;

#ifdef TRUX_PACKAGE_IMPORT
extern rt_env_table trux_env_table;
#elif defined(TRUX_PACKAGE_ROOT)
rt_env_table trux_env_table;
#else
static rt_env_table trux_env_table;
#endif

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

#ifdef TRUX_PACKAGE_IMPORT
extern int trux_os_argc;
extern char** trux_os_argv;
#elif defined(TRUX_PACKAGE_ROOT)
int trux_os_argc = 0;
char** trux_os_argv = NULL;
#else
static int trux_os_argc = 0;
static char** trux_os_argv = NULL;
#endif

static RT_UNUSED void rt_os_set_args(int argc, char** argv) {
    trux_os_argc = argc;
    trux_os_argv = argv;
}

static RT_UNUSED rt_list_string* rt_os_args(rt_arena* arena) {
    size_t count = trux_os_argc > 0 ? (size_t)trux_os_argc : 0;
    rt_list_string* out = rt_list_string_new(arena, count);
    for (size_t i = 0; i < count; i++) {
        const char* s = trux_os_argv[i] != NULL ? trux_os_argv[i] : "";
        size_t len = strlen(s);
        rt_string val = RT_LIT(rt_string, NULL, 0);
        if (len > 0) {
            uint8_t* copy = (uint8_t*)rt_arena_alloc(arena, len);
            memcpy(copy, s, len);
            val = RT_LIT(rt_string, copy, len);
        }
        rt_list_string_append(out, val);
    }
    return out;
}

static RT_UNUSED void rt_os_exit(int64_t code) {
    fflush(stdout);
    fflush(stderr);
    exit((int)code);
}

static RT_UNUSED rt_string rt_os_getenv(rt_arena* arena, rt_string key) {
    rt_check_string(key);
    for (int64_t i = 0; i < trux_env_table.len; i++) {
        if (rt_string_equal(trux_env_table.keys[i], key)) {
            return rt_string_clone(arena, trux_env_table.values[i]);
        }
    }
    return RT_LIT(rt_string, NULL, 0);
}

static RT_UNUSED trux_tuple_string_bool rt_os_lookup_env(rt_arena* arena, rt_string key) {
    rt_check_string(key);
    for (int64_t i = 0; i < trux_env_table.len; i++) {
        if (rt_string_equal(trux_env_table.keys[i], key)) {
            return RT_LIT(trux_tuple_string_bool, rt_string_clone(arena, trux_env_table.values[i]), true);
        }
    }
    return RT_LIT(trux_tuple_string_bool, RT_LIT(rt_string, NULL, 0), false);
}
#endif

#endif
`
