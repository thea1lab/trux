#ifndef TRUX_EXAMPLE_NATIVE_H
#define TRUX_EXAMPLE_NATIVE_H

#include <errno.h>
#include <stdlib.h>
#include <string.h>

// strtod requires a terminator. Own the temporary and free it on every
// path after allocation. The borrowed Trux input can contain zero bytes.
static inline int parse_decimal(double* result, const uint8_t* data, size_t len) {
    if (!len || len == SIZE_MAX) return EINVAL;
    char* copy = (char*)malloc(len + 1);
    if (!copy) return ENOMEM;
    memcpy(copy, data, len);
    copy[len] = '\0';
    char* end;
    errno = 0;
    double number = strtod(copy, &end);
    int status = errno;
    if (!status && end != copy + len) status = EINVAL;
    free(copy);
    if (!status) *result = number;
    return status;
}

static inline int find_byte(int64_t* result, const uint8_t* data, size_t len, uint8_t byte) {
    const uint8_t* p = len ? (const uint8_t*)memchr(data, byte, len) : NULL;
    *result = p ? (int64_t)(p - data) : -1;
    return 0;
}
#endif
