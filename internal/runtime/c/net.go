package c

const NetHeaderName = "trux_net_runtime.h"

const NetHeaderSource = `
#ifndef TRUX_NET_RUNTIME_H
#define TRUX_NET_RUNTIME_H

#include <sys/socket.h>
#include <sys/time.h>
#include <netdb.h>
#include <arpa/inet.h>
#include <netinet/in.h>

typedef struct trux_net_conn {
    int fd;
} trux_net_conn;

typedef struct trux_net_listener {
    int fd;
    int port;
} trux_net_listener;

typedef struct trux_net_udp {
    int fd;
    int port;
} trux_net_udp;

typedef struct trux_net_response {
    int64_t status;
    rt_string body;
    rt_string* header_keys;
    rt_string* header_vals;
    size_t header_count;
} trux_net_response;

#endif /* TRUX_NET_RUNTIME_H */
`

const NetImplSource = `
/* --- Net (TCP / UDP / HTTP client) Runtime Implementation --- */

#ifndef MSG_NOSIGNAL
#define MSG_NOSIGNAL 0
#endif

static RT_UNUSED rt_error rt_net_errno_error(rt_arena* arena, const char* prefix, int errnum) {
    char buf[256];
    snprintf(buf, sizeof(buf), "%s: %s", prefix, strerror(errnum));
    return rt_error_new(arena, rt_string_from_c(arena, buf));
}

static RT_UNUSED char* rt_net_dup_cstr(rt_string s) {
    for (size_t i = 0; i < s.len; i++) {
        if (s.data[i] == '\0') {
            return NULL;
        }
    }
    char* out = (char*)malloc(s.len + 1);
    if (out == NULL) {
        return NULL;
    }
    if (s.len > 0) {
        memcpy(out, s.data, s.len);
    }
    out[s.len] = '\0';
    return out;
}

static RT_UNUSED int rt_net_sock_local_port(int fd) {
    struct sockaddr_storage addr;
    socklen_t addr_len = sizeof(addr);
    if (getsockname(fd, (struct sockaddr*)&addr, &addr_len) != 0) {
        return 0;
    }
    if (addr.ss_family == AF_INET) {
        return (int)ntohs(((struct sockaddr_in*)&addr)->sin_port);
    }
    if (addr.ss_family == AF_INET6) {
        return (int)ntohs(((struct sockaddr_in6*)&addr)->sin6_port);
    }
    return 0;
}

static RT_UNUSED rt_error rt_net_apply_timeout(rt_arena* arena, int fd, int64_t millis) {
    if (fd < 0) {
        return rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"socket is closed", 16));
    }
    if (millis < 0) {
        return rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"timeout must be non-negative", 28));
    }
    struct timeval tv;
    tv.tv_sec = (time_t)(millis / 1000);
    tv.tv_usec = (suseconds_t)((millis % 1000) * 1000);
    if (setsockopt(fd, SOL_SOCKET, SO_RCVTIMEO, &tv, sizeof(tv)) != 0) {
        return rt_net_errno_error(arena, "setsockopt SO_RCVTIMEO failed", errno);
    }
    if (setsockopt(fd, SOL_SOCKET, SO_SNDTIMEO, &tv, sizeof(tv)) != 0) {
        return rt_net_errno_error(arena, "setsockopt SO_SNDTIMEO failed", errno);
    }
    return NULL;
}

static RT_UNUSED int rt_net_bind_socket(rt_arena* arena, rt_string host, int64_t port, int socktype, bool do_listen, int* out_port, rt_error* out_err) {
    if (port < 0 || port > 65535) {
        *out_err = rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"port out of range", 17));
        return -1;
    }
    char* host_c = NULL;
    if (host.len > 0) {
        host_c = rt_net_dup_cstr(host);
        if (host_c == NULL) {
            *out_err = rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"invalid host string", 19));
            return -1;
        }
    }
    char port_buf[16];
    snprintf(port_buf, sizeof(port_buf), "%lld", (long long)port);
    struct addrinfo hints;
    memset(&hints, 0, sizeof(hints));
    hints.ai_family = AF_UNSPEC;
    hints.ai_socktype = socktype;
    hints.ai_flags = AI_PASSIVE;

    struct addrinfo* res = NULL;
    int rc = getaddrinfo(host_c, port_buf, &hints, &res);
    free(host_c);
    if (rc != 0) {
        char msg[256];
        snprintf(msg, sizeof(msg), "resolve failed: %s", gai_strerror(rc));
        *out_err = rt_error_new(arena, rt_string_from_c(arena, msg));
        return -1;
    }
    int fd = -1;
    int last_err = 0;
    for (struct addrinfo* p = res; p != NULL; p = p->ai_next) {
        fd = socket(p->ai_family, p->ai_socktype, p->ai_protocol);
        if (fd < 0) {
            last_err = errno;
            continue;
        }
        int opt = 1;
        (void)setsockopt(fd, SOL_SOCKET, SO_REUSEADDR, &opt, sizeof(opt));
        if (bind(fd, p->ai_addr, p->ai_addrlen) == 0) {
            if (!do_listen || listen(fd, 64) == 0) {
                break;
            }
        }
        last_err = errno;
        close(fd);
        fd = -1;
    }
    freeaddrinfo(res);
    if (fd < 0) {
        *out_err = rt_net_errno_error(arena, do_listen ? "tcp listen failed" : "udp bind failed", last_err);
        return -1;
    }
    *out_port = rt_net_sock_local_port(fd);
    *out_err = NULL;
    return fd;
}

static RT_UNUSED trux_tuple_ptr_struct_17_trux_net_listener_error rt_net_listen_tcp(rt_arena* arena, rt_string host, int64_t port) {
    int bound_port = 0;
    rt_error err = NULL;
    int fd = rt_net_bind_socket(arena, host, port, SOCK_STREAM, true, &bound_port, &err);
    if (fd < 0) {
        return RT_LIT(trux_tuple_ptr_struct_17_trux_net_listener_error, NULL, err);
    }
    trux_net_listener* ln = (trux_net_listener*)rt_arena_alloc(arena, sizeof(trux_net_listener));
    ln->fd = fd;
    ln->port = bound_port;
    return RT_LIT(trux_tuple_ptr_struct_17_trux_net_listener_error, ln, NULL);
}

static RT_UNUSED int64_t rt_net_listener_port(trux_net_listener* ln) {
    if (ln == NULL) {
        return 0;
    }
    return (int64_t)ln->port;
}

static RT_UNUSED trux_tuple_ptr_struct_13_trux_net_conn_error rt_net_accept(rt_arena* arena, trux_net_listener* ln) {
    if (ln == NULL || ln->fd < 0) {
        return RT_LIT(trux_tuple_ptr_struct_13_trux_net_conn_error, NULL,
                      rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"listener is closed", 18)));
    }
    int cfd = -1;
    for (;;) {
        cfd = accept(ln->fd, NULL, NULL);
        if (cfd < 0 && errno == EINTR) {
            continue;
        }
        break;
    }
    if (cfd < 0) {
        return RT_LIT(trux_tuple_ptr_struct_13_trux_net_conn_error, NULL,
                      rt_net_errno_error(arena, "accept failed", errno));
    }
    trux_net_conn* conn = (trux_net_conn*)rt_arena_alloc(arena, sizeof(trux_net_conn));
    conn->fd = cfd;
    return RT_LIT(trux_tuple_ptr_struct_13_trux_net_conn_error, conn, NULL);
}

static RT_UNUSED void rt_net_close_listener(trux_net_listener* ln) {
    if (ln != NULL && ln->fd >= 0) {
        close(ln->fd);
        ln->fd = -1;
    }
}

static RT_UNUSED int rt_net_connect_tcp_fd(rt_arena* arena, const char* host_c, int64_t port, rt_error* out_err) {
    if (port < 1 || port > 65535) {
        *out_err = rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"port out of range", 17));
        return -1;
    }
    char port_buf[16];
    snprintf(port_buf, sizeof(port_buf), "%lld", (long long)port);
    struct addrinfo hints;
    memset(&hints, 0, sizeof(hints));
    hints.ai_family = AF_UNSPEC;
    hints.ai_socktype = SOCK_STREAM;
    struct addrinfo* res = NULL;
    int rc = getaddrinfo(host_c, port_buf, &hints, &res);
    if (rc != 0) {
        char msg[256];
        snprintf(msg, sizeof(msg), "resolve failed: %s", gai_strerror(rc));
        *out_err = rt_error_new(arena, rt_string_from_c(arena, msg));
        return -1;
    }
    int fd = -1;
    int last_err = 0;
    for (struct addrinfo* p = res; p != NULL; p = p->ai_next) {
        fd = socket(p->ai_family, p->ai_socktype, p->ai_protocol);
        if (fd < 0) {
            last_err = errno;
            continue;
        }
        if (connect(fd, p->ai_addr, p->ai_addrlen) == 0) {
            break;
        }
        last_err = errno;
        close(fd);
        fd = -1;
    }
    freeaddrinfo(res);
    if (fd < 0) {
        *out_err = rt_net_errno_error(arena, "tcp connect failed", last_err);
        return -1;
    }
    *out_err = NULL;
    return fd;
}

static RT_UNUSED trux_tuple_ptr_struct_13_trux_net_conn_error rt_net_dial_tcp(rt_arena* arena, rt_string host, int64_t port) {
    char* host_c = rt_net_dup_cstr(host);
    if (host_c == NULL || host.len == 0) {
        free(host_c);
        return RT_LIT(trux_tuple_ptr_struct_13_trux_net_conn_error, NULL,
                      rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"invalid host string", 19)));
    }
    rt_error err = NULL;
    int fd = rt_net_connect_tcp_fd(arena, host_c, port, &err);
    free(host_c);
    if (fd < 0) {
        return RT_LIT(trux_tuple_ptr_struct_13_trux_net_conn_error, NULL, err);
    }
    trux_net_conn* conn = (trux_net_conn*)rt_arena_alloc(arena, sizeof(trux_net_conn));
    conn->fd = fd;
    return RT_LIT(trux_tuple_ptr_struct_13_trux_net_conn_error, conn, NULL);
}

static RT_UNUSED rt_error rt_net_set_timeout_millis(rt_arena* arena, trux_net_conn* conn, int64_t millis) {
    if (conn == NULL) {
        return rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"connection is closed", 20));
    }
    return rt_net_apply_timeout(arena, conn->fd, millis);
}

static RT_UNUSED rt_error rt_net_write_all_fd(rt_arena* arena, int fd, const uint8_t* data, size_t len, int64_t* written_out) {
    size_t sent = 0;
    while (sent < len) {
        ssize_t n = send(fd, data + sent, len - sent, MSG_NOSIGNAL);
        if (n < 0) {
            if (errno == EINTR) {
                continue;
            }
            if (written_out != NULL) {
                *written_out = (int64_t)sent;
            }
            return rt_net_errno_error(arena, "tcp write failed", errno);
        }
        if (n == 0) {
            if (written_out != NULL) {
                *written_out = (int64_t)sent;
            }
            return rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"tcp write closed", 16));
        }
        sent += (size_t)n;
    }
    if (written_out != NULL) {
        *written_out = (int64_t)sent;
    }
    return NULL;
}

static RT_UNUSED trux_tuple_int_error rt_net_write(rt_arena* arena, trux_net_conn* conn, rt_list_uint8* data) {
    if (conn == NULL || conn->fd < 0) {
        return RT_LIT(trux_tuple_int_error, 0, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"connection is closed", 20)));
    }
    rt_check_array_like(data->data, data->len, "list");
    int64_t written = 0;
    rt_error err = rt_net_write_all_fd(arena, conn->fd, data->data, data->len, &written);
    return RT_LIT(trux_tuple_int_error, written, err);
}

static RT_UNUSED trux_tuple_int_error rt_net_write_string(rt_arena* arena, trux_net_conn* conn, rt_string s) {
    if (conn == NULL || conn->fd < 0) {
        return RT_LIT(trux_tuple_int_error, 0, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"connection is closed", 20)));
    }
    int64_t written = 0;
    rt_error err = rt_net_write_all_fd(arena, conn->fd, s.data, s.len, &written);
    return RT_LIT(trux_tuple_int_error, written, err);
}

static RT_UNUSED trux_tuple_list_uint8_error rt_net_read(rt_arena* arena, trux_net_conn* conn, int64_t max_bytes) {
    if (conn == NULL || conn->fd < 0) {
        return RT_LIT(trux_tuple_list_uint8_error, rt_list_uint8_new(arena, 0),
                      rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"connection is closed", 20)));
    }
    if (max_bytes < 0) {
        return RT_LIT(trux_tuple_list_uint8_error, rt_list_uint8_new(arena, 0),
                      rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"maxBytes must be non-negative", 29)));
    }
    if (max_bytes == 0) {
        return RT_LIT(trux_tuple_list_uint8_error, rt_list_uint8_new(arena, 0), NULL);
    }
    size_t want = (size_t)max_bytes;
    rt_list_uint8* out = rt_list_uint8_new(arena, want);
    ssize_t n = -1;
    for (;;) {
        n = recv(conn->fd, out->data, want, 0);
        if (n < 0 && errno == EINTR) {
            continue;
        }
        break;
    }
    if (n < 0) {
        return RT_LIT(trux_tuple_list_uint8_error, rt_list_uint8_new(arena, 0),
                      rt_net_errno_error(arena, "tcp read failed", errno));
    }
    out->len = (size_t)n;
    return RT_LIT(trux_tuple_list_uint8_error, out, NULL);
}

static RT_UNUSED trux_tuple_string_error rt_net_read_string(rt_arena* arena, trux_net_conn* conn, int64_t max_bytes) {
    trux_tuple_list_uint8_error res = rt_net_read(arena, conn, max_bytes);
    if (res.f1 != NULL) {
        return RT_LIT(trux_tuple_string_error, RT_LIT(rt_string, (const uint8_t*)"", 0), res.f1);
    }
    return RT_LIT(trux_tuple_string_error, rt_bytes_to_string(arena, res.f0), NULL);
}

static RT_UNUSED void rt_net_close(trux_net_conn* conn) {
    if (conn != NULL && conn->fd >= 0) {
        close(conn->fd);
        conn->fd = -1;
    }
}

static RT_UNUSED trux_tuple_ptr_struct_12_trux_net_udp_error rt_net_bind_udp(rt_arena* arena, rt_string host, int64_t port) {
    int bound_port = 0;
    rt_error err = NULL;
    int fd = rt_net_bind_socket(arena, host, port, SOCK_DGRAM, false, &bound_port, &err);
    if (fd < 0) {
        return RT_LIT(trux_tuple_ptr_struct_12_trux_net_udp_error, NULL, err);
    }
    trux_net_udp* sock = (trux_net_udp*)rt_arena_alloc(arena, sizeof(trux_net_udp));
    sock->fd = fd;
    sock->port = bound_port;
    return RT_LIT(trux_tuple_ptr_struct_12_trux_net_udp_error, sock, NULL);
}

static RT_UNUSED int64_t rt_net_udp_port(trux_net_udp* sock) {
    if (sock == NULL) {
        return 0;
    }
    return (int64_t)sock->port;
}

static RT_UNUSED rt_error rt_net_udp_set_timeout_millis(rt_arena* arena, trux_net_udp* sock, int64_t millis) {
    if (sock == NULL) {
        return rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"udp socket is closed", 20));
    }
    return rt_net_apply_timeout(arena, sock->fd, millis);
}

static RT_UNUSED trux_tuple_int_error rt_net_udp_send_to(rt_arena* arena, trux_net_udp* sock, rt_string host, int64_t port, rt_list_uint8* data) {
    if (sock == NULL || sock->fd < 0) {
        return RT_LIT(trux_tuple_int_error, 0, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"udp socket is closed", 20)));
    }
    if (port < 1 || port > 65535) {
        return RT_LIT(trux_tuple_int_error, 0, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"port out of range", 17)));
    }
    rt_check_array_like(data->data, data->len, "list");
    char* host_c = rt_net_dup_cstr(host);
    if (host_c == NULL || host.len == 0) {
        free(host_c);
        return RT_LIT(trux_tuple_int_error, 0, rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"invalid host string", 19)));
    }
    char port_buf[16];
    snprintf(port_buf, sizeof(port_buf), "%lld", (long long)port);
    struct addrinfo hints;
    memset(&hints, 0, sizeof(hints));
    hints.ai_family = AF_UNSPEC;
    hints.ai_socktype = SOCK_DGRAM;
    struct addrinfo* res = NULL;
    int rc = getaddrinfo(host_c, port_buf, &hints, &res);
    free(host_c);
    if (rc != 0) {
        char msg[256];
        snprintf(msg, sizeof(msg), "resolve failed: %s", gai_strerror(rc));
        return RT_LIT(trux_tuple_int_error, 0, rt_error_new(arena, rt_string_from_c(arena, msg)));
    }
    ssize_t n = -1;
    int last_err = 0;
    for (struct addrinfo* p = res; p != NULL; p = p->ai_next) {
        for (;;) {
            n = sendto(sock->fd, data->data, data->len, MSG_NOSIGNAL, p->ai_addr, p->ai_addrlen);
            if (n < 0 && errno == EINTR) {
                continue;
            }
            break;
        }
        if (n >= 0) {
            break;
        }
        last_err = errno;
    }
    freeaddrinfo(res);
    if (n < 0) {
        return RT_LIT(trux_tuple_int_error, 0, rt_net_errno_error(arena, "udp send failed", last_err));
    }
    return RT_LIT(trux_tuple_int_error, (int64_t)n, NULL);
}

static RT_UNUSED trux_tuple_list_uint8_error rt_net_udp_recv(rt_arena* arena, trux_net_udp* sock, int64_t max_bytes) {
    if (sock == NULL || sock->fd < 0) {
        return RT_LIT(trux_tuple_list_uint8_error, rt_list_uint8_new(arena, 0),
                      rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"udp socket is closed", 20)));
    }
    if (max_bytes < 0) {
        return RT_LIT(trux_tuple_list_uint8_error, rt_list_uint8_new(arena, 0),
                      rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"maxBytes must be non-negative", 29)));
    }
    if (max_bytes == 0) {
        return RT_LIT(trux_tuple_list_uint8_error, rt_list_uint8_new(arena, 0), NULL);
    }
    size_t want = (size_t)max_bytes;
    rt_list_uint8* out = rt_list_uint8_new(arena, want);
    ssize_t n = -1;
    for (;;) {
        n = recvfrom(sock->fd, out->data, want, 0, NULL, NULL);
        if (n < 0 && errno == EINTR) {
            continue;
        }
        break;
    }
    if (n < 0) {
        return RT_LIT(trux_tuple_list_uint8_error, rt_list_uint8_new(arena, 0),
                      rt_net_errno_error(arena, "udp recv failed", errno));
    }
    out->len = (size_t)n;
    return RT_LIT(trux_tuple_list_uint8_error, out, NULL);
}

static RT_UNUSED void rt_net_close_udp(trux_net_udp* sock) {
    if (sock != NULL && sock->fd >= 0) {
        close(sock->fd);
        sock->fd = -1;
    }
}

/* --- HTTP/1.1 client --- */

static RT_UNUSED bool rt_net_buf_push(uint8_t** data, size_t* len, size_t* cap, const uint8_t* src, size_t n) {
    if (n == 0) {
        return true;
    }
    if (*len > SIZE_MAX - n) {
        return false;
    }
    size_t need = *len + n;
    if (need > *cap) {
        size_t next = *cap == 0 ? 4096 : *cap;
        while (next < need) {
            if (next > SIZE_MAX / 2) {
                next = need;
                break;
            }
            next *= 2;
        }
        uint8_t* p = (uint8_t*)realloc(*data, next);
        if (p == NULL) {
            return false;
        }
        *data = p;
        *cap = next;
    }
    memcpy(*data + *len, src, n);
    *len = need;
    return true;
}

static RT_UNUSED bool rt_net_has_crlf(rt_string s) {
    for (size_t i = 0; i < s.len; i++) {
        if (s.data[i] == '\r' || s.data[i] == '\n' || s.data[i] == '\0') {
            return true;
        }
    }
    return false;
}

static RT_UNUSED bool rt_net_str_eq_ci(rt_string a, const char* b) {
    size_t blen = strlen(b);
    if (a.len != blen) {
        return false;
    }
    for (size_t i = 0; i < a.len; i++) {
        if (tolower((unsigned char)a.data[i]) != tolower((unsigned char)b[i])) {
            return false;
        }
    }
    return true;
}

static RT_UNUSED bool rt_net_decode_chunked(const uint8_t* raw, size_t raw_len, uint8_t** out_data, size_t* out_len) {
    size_t pos = 0;
    uint8_t* buf = NULL;
    size_t len = 0;
    size_t cap = 0;
    for (;;) {
        size_t line_start = pos;
        while (pos + 1 < raw_len && !(raw[pos] == '\r' && raw[pos + 1] == '\n')) {
            pos++;
        }
        if (pos + 1 >= raw_len) {
            free(buf);
            return false;
        }
        size_t hex_len = pos - line_start;
        size_t chunk_size = 0;
        bool got_digit = false;
        for (size_t i = 0; i < hex_len; i++) {
            uint8_t c = raw[line_start + i];
            if (c == ';') {
                break;
            }
            if (c == ' ' || c == '\t') {
                continue;
            }
            int d = -1;
            if (c >= '0' && c <= '9') d = (int)(c - '0');
            else if (c >= 'a' && c <= 'f') d = (int)(c - 'a' + 10);
            else if (c >= 'A' && c <= 'F') d = (int)(c - 'A' + 10);
            else {
                free(buf);
                return false;
            }
            got_digit = true;
            if (chunk_size > (SIZE_MAX - (size_t)d) / 16) {
                free(buf);
                return false;
            }
            chunk_size = chunk_size * 16 + (size_t)d;
        }
        if (!got_digit) {
            free(buf);
            return false;
        }
        pos += 2;
        if (chunk_size == 0) {
            *out_data = buf;
            *out_len = len;
            return true;
        }
        if (pos > raw_len || raw_len - pos < chunk_size + 2) {
            free(buf);
            return false;
        }
        if (!rt_net_buf_push(&buf, &len, &cap, raw + pos, chunk_size)) {
            free(buf);
            return false;
        }
        pos += chunk_size;
        if (raw[pos] != '\r' || raw[pos + 1] != '\n') {
            free(buf);
            return false;
        }
        pos += 2;
    }
}

static RT_UNUSED trux_tuple_ptr_struct_17_trux_net_response_error rt_net_http_request(
    rt_arena* arena,
    rt_string method,
    rt_string url,
    rt_map_string_string* headers,
    rt_string body
) {
    if (method.len == 0 || rt_net_has_crlf(method)) {
        return RT_LIT(trux_tuple_ptr_struct_17_trux_net_response_error, NULL,
                      rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"invalid HTTP method", 19)));
    }
    if (url.len < 7 || memcmp(url.data, "http://", 7) != 0 || rt_net_has_crlf(url)) {
        return RT_LIT(trux_tuple_ptr_struct_17_trux_net_response_error, NULL,
                      rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"unsupported or invalid URL (expected http://...)", 48)));
    }
    const uint8_t* p = url.data + 7;
    size_t rem = url.len - 7;
    size_t auth_end = 0;
    while (auth_end < rem && p[auth_end] != '/' && p[auth_end] != '?') {
        auth_end++;
    }
    if (auth_end == 0) {
        return RT_LIT(trux_tuple_ptr_struct_17_trux_net_response_error, NULL,
                      rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"URL missing host", 16)));
    }
    const uint8_t* host_ptr = p;
    size_t host_len = auth_end;
    int64_t port = 80;
    bool explicit_port = false;
    if (p[0] == '[') {
        size_t close_b = 1;
        while (close_b < auth_end && p[close_b] != ']') {
            close_b++;
        }
        if (close_b >= auth_end) {
            return RT_LIT(trux_tuple_ptr_struct_17_trux_net_response_error, NULL,
                          rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"invalid IPv6 host in URL", 24)));
        }
        host_ptr = p + 1;
        host_len = close_b - 1;
        if (close_b + 1 < auth_end) {
            if (p[close_b + 1] != ':') {
                return RT_LIT(trux_tuple_ptr_struct_17_trux_net_response_error, NULL,
                              rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"invalid port separator in URL", 29)));
            }
            explicit_port = true;
            port = 0;
            for (size_t i = close_b + 2; i < auth_end; i++) {
                if (p[i] < '0' || p[i] > '9') {
                    return RT_LIT(trux_tuple_ptr_struct_17_trux_net_response_error, NULL,
                                  rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"invalid port in URL", 19)));
                }
                port = port * 10 + (p[i] - '0');
                if (port > 65535) {
                    return RT_LIT(trux_tuple_ptr_struct_17_trux_net_response_error, NULL,
                                  rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"port out of range in URL", 24)));
                }
            }
        }
    } else {
        size_t colon = auth_end;
        for (size_t i = 0; i < auth_end; i++) {
            if (p[i] == ':') {
                colon = i;
                break;
            }
        }
        if (colon < auth_end) {
            host_len = colon;
            explicit_port = true;
            if (colon + 1 >= auth_end) {
                return RT_LIT(trux_tuple_ptr_struct_17_trux_net_response_error, NULL,
                              rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"empty port in URL", 17)));
            }
            port = 0;
            for (size_t i = colon + 1; i < auth_end; i++) {
                if (p[i] < '0' || p[i] > '9') {
                    return RT_LIT(trux_tuple_ptr_struct_17_trux_net_response_error, NULL,
                                  rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"invalid port in URL", 19)));
                }
                port = port * 10 + (p[i] - '0');
                if (port > 65535) {
                    return RT_LIT(trux_tuple_ptr_struct_17_trux_net_response_error, NULL,
                                  rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"port out of range in URL", 24)));
                }
            }
        }
    }
    if (host_len == 0 || port < 1) {
        return RT_LIT(trux_tuple_ptr_struct_17_trux_net_response_error, NULL,
                      rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"invalid host or port in URL", 27)));
    }

    char* host_c = (char*)malloc(host_len + 1);
    if (host_c == NULL) {
        return RT_LIT(trux_tuple_ptr_struct_17_trux_net_response_error, NULL,
                      rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"out of memory", 13)));
    }
    memcpy(host_c, host_ptr, host_len);
    host_c[host_len] = '\0';

    rt_error err = NULL;
    int fd = rt_net_connect_tcp_fd(arena, host_c, port, &err);
    free(host_c);
    if (fd < 0) {
        return RT_LIT(trux_tuple_ptr_struct_17_trux_net_response_error, NULL, err);
    }

    uint8_t* req = NULL;
    size_t req_len = 0;
    size_t req_cap = 0;
    const uint8_t* path_ptr = p + auth_end;
    size_t path_len = rem - auth_end;
    bool ok = rt_net_buf_push(&req, &req_len, &req_cap, method.data, method.len);
    ok = ok && rt_net_buf_push(&req, &req_len, &req_cap, (const uint8_t*)" ", 1);
    if (path_len == 0) {
        ok = ok && rt_net_buf_push(&req, &req_len, &req_cap, (const uint8_t*)"/", 1);
    } else if (path_ptr[0] == '?') {
        ok = ok && rt_net_buf_push(&req, &req_len, &req_cap, (const uint8_t*)"/", 1);
        ok = ok && rt_net_buf_push(&req, &req_len, &req_cap, path_ptr, path_len);
    } else {
        ok = ok && rt_net_buf_push(&req, &req_len, &req_cap, path_ptr, path_len);
    }
    ok = ok && rt_net_buf_push(&req, &req_len, &req_cap, (const uint8_t*)" HTTP/1.1\r\nHost: ", 17);
    ok = ok && rt_net_buf_push(&req, &req_len, &req_cap, p, explicit_port ? auth_end : auth_end);
    ok = ok && rt_net_buf_push(&req, &req_len, &req_cap, (const uint8_t*)"\r\nConnection: close\r\n", 21);

    bool has_cl = false;
    if (headers != NULL) {
        for (size_t i = 0; i < headers->entries_len; i++) {
            if (headers->entries[i].deleted) {
                continue;
            }
            rt_string hk = headers->entries[i].key;
            rt_string hv = headers->entries[i].value;
            if (hk.len == 0 || rt_net_has_crlf(hk) || rt_net_has_crlf(hv)) {
                free(req);
                close(fd);
                return RT_LIT(trux_tuple_ptr_struct_17_trux_net_response_error, NULL,
                              rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"invalid HTTP header", 19)));
            }
            if (rt_net_str_eq_ci(hk, "content-length")) {
                has_cl = true;
            }
            if (rt_net_str_eq_ci(hk, "host") || rt_net_str_eq_ci(hk, "connection")) {
                continue;
            }
            ok = ok && rt_net_buf_push(&req, &req_len, &req_cap, hk.data, hk.len);
            ok = ok && rt_net_buf_push(&req, &req_len, &req_cap, (const uint8_t*)": ", 2);
            ok = ok && rt_net_buf_push(&req, &req_len, &req_cap, hv.data, hv.len);
            ok = ok && rt_net_buf_push(&req, &req_len, &req_cap, (const uint8_t*)"\r\n", 2);
        }
    }
    if (!has_cl && (body.len > 0 || rt_net_str_eq_ci(method, "POST") || rt_net_str_eq_ci(method, "PUT") || rt_net_str_eq_ci(method, "PATCH"))) {
        char cl_buf[64];
        int cl_n = snprintf(cl_buf, sizeof(cl_buf), "Content-Length: %zu\r\n", body.len);
        ok = ok && rt_net_buf_push(&req, &req_len, &req_cap, (const uint8_t*)cl_buf, (size_t)cl_n);
    }
    ok = ok && rt_net_buf_push(&req, &req_len, &req_cap, (const uint8_t*)"\r\n", 2);
    ok = ok && rt_net_buf_push(&req, &req_len, &req_cap, body.data, body.len);
    if (!ok) {
        free(req);
        close(fd);
        return RT_LIT(trux_tuple_ptr_struct_17_trux_net_response_error, NULL,
                      rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"out of memory building HTTP request", 35)));
    }

    err = rt_net_write_all_fd(arena, fd, req, req_len, NULL);
    free(req);
    if (err != NULL) {
        close(fd);
        return RT_LIT(trux_tuple_ptr_struct_17_trux_net_response_error, NULL, err);
    }

    uint8_t* resp_raw = NULL;
    size_t resp_len = 0;
    size_t resp_cap = 0;
    uint8_t chunk[4096];
    const size_t max_resp = 64u * 1024u * 1024u;
    for (;;) {
        ssize_t n = recv(fd, chunk, sizeof(chunk), 0);
        if (n < 0) {
            if (errno == EINTR) {
                continue;
            }
            free(resp_raw);
            close(fd);
            return RT_LIT(trux_tuple_ptr_struct_17_trux_net_response_error, NULL,
                          rt_net_errno_error(arena, "HTTP read failed", errno));
        }
        if (n == 0) {
            break;
        }
        if (resp_len + (size_t)n > max_resp || !rt_net_buf_push(&resp_raw, &resp_len, &resp_cap, chunk, (size_t)n)) {
            free(resp_raw);
            close(fd);
            return RT_LIT(trux_tuple_ptr_struct_17_trux_net_response_error, NULL,
                          rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"HTTP response too large", 23)));
        }
    }
    close(fd);

    size_t hdr_end = SIZE_MAX;
    for (size_t i = 0; i + 3 < resp_len; i++) {
        if (resp_raw[i] == '\r' && resp_raw[i + 1] == '\n' && resp_raw[i + 2] == '\r' && resp_raw[i + 3] == '\n') {
            hdr_end = i;
            break;
        }
    }
    if (hdr_end == SIZE_MAX) {
        free(resp_raw);
        return RT_LIT(trux_tuple_ptr_struct_17_trux_net_response_error, NULL,
                      rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"malformed HTTP response", 23)));
    }

    // Parse status line: HTTP/1.x NNN ...
    size_t line_end = 0;
    while (line_end + 1 < hdr_end && !(resp_raw[line_end] == '\r' && resp_raw[line_end + 1] == '\n')) {
        line_end++;
    }
    if (line_end + 1 >= hdr_end) {
        line_end = hdr_end;
    }
    size_t sp = 0;
    while (sp < line_end && resp_raw[sp] != ' ') {
        sp++;
    }
    if (sp + 4 > line_end || resp_raw[sp] != ' ') {
        free(resp_raw);
        return RT_LIT(trux_tuple_ptr_struct_17_trux_net_response_error, NULL,
                      rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"malformed HTTP status line", 26)));
    }
    sp++;
    int64_t status = 0;
    for (int d = 0; d < 3; d++) {
        uint8_t c = resp_raw[sp + (size_t)d];
        if (c < '0' || c > '9') {
            free(resp_raw);
            return RT_LIT(trux_tuple_ptr_struct_17_trux_net_response_error, NULL,
                          rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"invalid HTTP status code", 24)));
        }
        status = status * 10 + (c - '0');
    }

    // Count headers
    size_t header_count = 0;
    size_t pos = line_end + 2;
    while (pos < hdr_end) {
        size_t next = pos;
        while (next + 1 < hdr_end && !(resp_raw[next] == '\r' && resp_raw[next + 1] == '\n')) {
            next++;
        }
        if (next + 1 >= hdr_end) {
            next = hdr_end;
        }
        if (next > pos) {
            header_count++;
        }
        pos = next + 2;
    }

    rt_string* hkeys = NULL;
    rt_string* hvals = NULL;
    if (header_count > 0) {
        hkeys = (rt_string*)rt_arena_alloc_count(arena, header_count, sizeof(rt_string), false);
        hvals = (rt_string*)rt_arena_alloc_count(arena, header_count, sizeof(rt_string), false);
    }

    bool is_chunked = false;
    int64_t content_length = -1;
    size_t hi = 0;
    pos = line_end + 2;
    while (pos < hdr_end && hi < header_count) {
        size_t next = pos;
        while (next + 1 < hdr_end && !(resp_raw[next] == '\r' && resp_raw[next + 1] == '\n')) {
            next++;
        }
        if (next + 1 >= hdr_end) {
            next = hdr_end;
        }
        size_t colon = pos;
        while (colon < next && resp_raw[colon] != ':') {
            colon++;
        }
        if (colon < next) {
            size_t klen = colon - pos;
            while (klen > 0 && (resp_raw[pos + klen - 1] == ' ' || resp_raw[pos + klen - 1] == '\t')) {
                klen--;
            }
            size_t vstart = colon + 1;
            while (vstart < next && (resp_raw[vstart] == ' ' || resp_raw[vstart] == '\t')) {
                vstart++;
            }
            size_t vend = next;
            while (vend > vstart && (resp_raw[vend - 1] == ' ' || resp_raw[vend - 1] == '\t')) {
                vend--;
            }
            size_t vlen = vend - vstart;
            uint8_t* kcopy = (uint8_t*)rt_arena_alloc_count(arena, klen + 1, sizeof(uint8_t), false);
            for (size_t i = 0; i < klen; i++) {
                kcopy[i] = (uint8_t)tolower((unsigned char)resp_raw[pos + i]);
            }
            kcopy[klen] = '\0';
            uint8_t* vcopy = (uint8_t*)rt_arena_alloc_count(arena, vlen + 1, sizeof(uint8_t), false);
            if (vlen > 0) {
                memcpy(vcopy, resp_raw + vstart, vlen);
            }
            vcopy[vlen] = '\0';
            hkeys[hi] = RT_LIT(rt_string, kcopy, klen);
            hvals[hi] = RT_LIT(rt_string, vcopy, vlen);
            if (rt_net_str_eq_ci(hkeys[hi], "transfer-encoding")) {
                if (rt_string_contains(RT_LIT(rt_string, (const uint8_t*)"chunked", 7), hvals[hi])) {
                    is_chunked = true;
                }
            } else if (rt_net_str_eq_ci(hkeys[hi], "content-length")) {
                int64_t parsed_cl = 0;
                bool cl_ok = vlen > 0;
                for (size_t i = 0; i < vlen; i++) {
                    if (vcopy[i] < '0' || vcopy[i] > '9') {
                        cl_ok = false;
                        break;
                    }
                    parsed_cl = parsed_cl * 10 + (vcopy[i] - '0');
                }
                if (cl_ok) {
                    content_length = parsed_cl;
                }
            }
            hi++;
        }
        pos = next + 2;
    }

    const uint8_t* body_raw = resp_raw + hdr_end + 4;
    size_t body_raw_len = resp_len - (hdr_end + 4);
    rt_string body_out = RT_LIT(rt_string, (const uint8_t*)"", 0);

    if (!rt_net_str_eq_ci(method, "HEAD") && status != 204 && status != 304 && !(status >= 100 && status < 200)) {
        if (is_chunked) {
            uint8_t* decoded = NULL;
            size_t decoded_len = 0;
            if (!rt_net_decode_chunked(body_raw, body_raw_len, &decoded, &decoded_len)) {
                free(resp_raw);
                return RT_LIT(trux_tuple_ptr_struct_17_trux_net_response_error, NULL,
                              rt_error_new(arena, RT_LIT(rt_string, (const uint8_t*)"invalid chunked HTTP body", 25)));
            }
            if (decoded_len > 0) {
                uint8_t* bcopy = (uint8_t*)rt_arena_alloc_count(arena, decoded_len + 1, sizeof(uint8_t), false);
                memcpy(bcopy, decoded, decoded_len);
                bcopy[decoded_len] = '\0';
                body_out = RT_LIT(rt_string, bcopy, decoded_len);
            }
            free(decoded);
        } else {
            size_t use_len = body_raw_len;
            if (content_length >= 0 && (size_t)content_length < use_len) {
                use_len = (size_t)content_length;
            }
            if (use_len > 0) {
                uint8_t* bcopy = (uint8_t*)rt_arena_alloc_count(arena, use_len + 1, sizeof(uint8_t), false);
                memcpy(bcopy, body_raw, use_len);
                bcopy[use_len] = '\0';
                body_out = RT_LIT(rt_string, bcopy, use_len);
            }
        }
    }
    free(resp_raw);

    trux_net_response* out = (trux_net_response*)rt_arena_alloc(arena, sizeof(trux_net_response));
    out->status = status;
    out->body = body_out;
    out->header_keys = hkeys;
    out->header_vals = hvals;
    out->header_count = hi;
    return RT_LIT(trux_tuple_ptr_struct_17_trux_net_response_error, out, NULL);
}

static RT_UNUSED trux_tuple_ptr_struct_17_trux_net_response_error rt_net_http_get(rt_arena* arena, rt_string url) {
    return rt_net_http_request(arena, RT_LIT(rt_string, (const uint8_t*)"GET", 3), url, NULL, RT_LIT(rt_string, (const uint8_t*)"", 0));
}

static RT_UNUSED trux_tuple_ptr_struct_17_trux_net_response_error rt_net_http_post(rt_arena* arena, rt_string url, rt_string content_type, rt_string body) {
    rt_map_string_string* hdrs = rt_map_string_string_new(arena, 1);
    if (content_type.len > 0) {
        rt_map_string_string_set(hdrs, RT_LIT(rt_string, (const uint8_t*)"Content-Type", 12), content_type);
    }
    return rt_net_http_request(arena, RT_LIT(rt_string, (const uint8_t*)"POST", 4), url, hdrs, body);
}

static RT_UNUSED int64_t rt_net_response_status(trux_net_response* res) {
    if (res == NULL) {
        return 0;
    }
    return res->status;
}

static RT_UNUSED rt_string rt_net_response_body(rt_arena* arena, trux_net_response* res) {
    if (res == NULL) {
        return RT_LIT(rt_string, (const uint8_t*)"", 0);
    }
    return rt_string_clone(arena, res->body);
}

static RT_UNUSED rt_string rt_net_response_header(rt_arena* arena, trux_net_response* res, rt_string name) {
    if (res == NULL || name.len == 0) {
        return RT_LIT(rt_string, (const uint8_t*)"", 0);
    }
    for (size_t i = 0; i < res->header_count; i++) {
        if (res->header_keys[i].len == name.len) {
            bool match = true;
            for (size_t j = 0; j < name.len; j++) {
                if (res->header_keys[i].data[j] != (uint8_t)tolower((unsigned char)name.data[j])) {
                    match = false;
                    break;
                }
            }
            if (match) {
                return rt_string_clone(arena, res->header_vals[i]);
            }
        }
    }
    return RT_LIT(rt_string, (const uint8_t*)"", 0);
}

static RT_UNUSED rt_map_string_string* rt_net_response_headers(rt_arena* arena, trux_net_response* res) {
    size_t n = res == NULL ? 0 : res->header_count;
    rt_map_string_string* out = rt_map_string_string_new(arena, n);
    for (size_t i = 0; i < n; i++) {
        rt_map_string_string_set(out, rt_string_clone(arena, res->header_keys[i]), rt_string_clone(arena, res->header_vals[i]));
    }
    return out;
}
`
