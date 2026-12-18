---
title: "HTTP server"
description: "A plaintext HTTP server with three routes, built on the http package."
icon: "dns"
weight: 70
---

This example uses Linux and liburing. It calls `http.listen(8080)`, which accepts connections on all IPv4 interfaces.
For local testing only, replace that call with `http.serve("127.0.0.1", 8080, 1)`.

{{< details summary="`examples/projects/http_server/main.tx`" >}}

{{< include "examples/projects/http_server/main.tx" "trux" >}}

{{< /details >}}

| Route | Response |
| --- | --- |
| `GET /` | `hello from trux` |
| `GET /health` | `ok` |
| `POST /echo` | the request body, unchanged |

Start the server from the repository root. Run the two `curl` commands in a second terminal.

```bash
trux run examples/projects/http_server/main.tx

# Second terminal
curl http://127.0.0.1:8080/health
curl -X POST --data 'hello' http://127.0.0.1:8080/echo
```

For an example with persistent data, see [the $12 Server Challenge submission](/docs/benchmarks/server-challenge/).
It uses the same routing API to serve a feed, create posts and record likes in SQLite.

The `http` package does not support HTTPS; put a reverse proxy in front for TLS. See the [`http` package](/docs/stdlib/http/#https).
