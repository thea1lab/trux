package main

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/claudioscheer/trux/internal/formatter"
)

func TestNetTCPAndUDPLoopback(t *testing.T) {
	source := `package main

import "bytes"
import "net"
import "testing"

func main() int
  ensures result == 0 || result == 1
{
  // TCP loopback listener + client with defer cleanup.
  let ln, lerr = net.listenTcp("127.0.0.1", 0)
  testing.assertNil(lerr, "listenTcp")
  defer net.closeListener(ln)

  let port = net.listenerPort(ln)
  let client, cerr = net.dialTcp("127.0.0.1", port)
  testing.assertNil(cerr, "dialTcp")
  defer net.close(client)

  let server, aerr = net.accept(ln)
  testing.assertNil(aerr, "accept")
  defer net.close(server)

  testing.assertNil(net.setTimeoutMillis(client, 2000), "client timeout")
  testing.assertNil(net.setTimeoutMillis(server, 2000), "server timeout")

  let n1, werr1 = net.writeString(client, "ping-tcp")
  testing.assertNil(werr1, "writeString")
  testing.assertEq(n1, 8, "writeString count")

  let got1, rerr1 = net.readString(server, 64)
  testing.assertNil(rerr1, "readString")
  testing.assertEq(got1, "ping-tcp", "tcp string payload")

  let reply = bytes.fromString("pong-bytes")
  let n2, werr2 = net.write(server, reply)
  testing.assertNil(werr2, "write bytes")
  testing.assertEq(n2, 10, "write bytes count")

  let got2, rerr2 = net.read(client, 64)
  testing.assertNil(rerr2, "read bytes")
  testing.assertEq(bytes.toString(got2), "pong-bytes", "tcp byte payload")

  // UDP loopback datagram exchange with defer cleanup.
  let u1, uerr1 = net.bindUdp("127.0.0.1", 0)
  testing.assertNil(uerr1, "bindUdp 1")
  defer net.closeUdp(u1)

  let u2, uerr2 = net.bindUdp("127.0.0.1", 0)
  testing.assertNil(uerr2, "bindUdp 2")
  defer net.closeUdp(u2)

  testing.assertNil(net.udpSetTimeoutMillis(u1, 2000), "udp timeout 1")
  testing.assertNil(net.udpSetTimeoutMillis(u2, 2000), "udp timeout 2")

  let u2Port = net.udpPort(u2)
  let sent, serr = net.udpSendTo(u1, "127.0.0.1", u2Port, bytes.fromString("hello-udp"))
  testing.assertNil(serr, "udpSendTo")
  testing.assertEq(sent, 9, "udp sent len")

  let dgram, gerr = net.udpRecv(u2, 128)
  testing.assertNil(gerr, "udpRecv")
  testing.assertEq(bytes.toString(dgram), "hello-udp", "udp payload")

  print("tcp udp ok")
  return 0
}
`
	dir := t.TempDir()
	path := filepath.Join(dir, "main.tx")
	formatted, err := formatter.Format(path, source)
	if err != nil {
		t.Fatalf("format failed: %v", err)
	}
	if err := os.WriteFile(path, []byte(formatted), 0o644); err != nil {
		t.Fatalf("write failed: %v", err)
	}
	var stdout bytes.Buffer
	if err := runFile(&stdout, path); err != nil {
		t.Fatalf("runFile failed: %v", err)
	}
	if strings.TrimSpace(stdout.String()) != "tcp udp ok" {
		t.Fatalf("unexpected stdout: %q", stdout.String())
	}
}

func TestNetHTTPClientAgainstLocalServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/hello":
			w.Header().Set("X-Custom-Header", "trux-client")
			w.WriteHeader(http.StatusOK)
			_, _ = fmt.Fprintf(w, "hi %s", r.URL.Query().Get("name"))
		case "/echo":
			body, _ := io.ReadAll(r.Body)
			w.Header().Set("X-Method", r.Method)
			w.Header().Set("X-Seen-Token", r.Header.Get("X-Token"))
			w.Header().Set("X-Content-Type", r.Header.Get("Content-Type"))
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write(body)
		case "/chunked":
			flusher, ok := w.(http.Flusher)
			w.Header().Set("Content-Type", "text/plain")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("part1-"))
			if ok {
				flusher.Flush()
			}
			_, _ = w.Write([]byte("part2"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	source := fmt.Sprintf(`package main

import "net"
import "testing"

func main() int
  ensures result == 0 || result == 1
{
  let r1, e1 = net.httpGet(%q)
  testing.assertNil(e1, "httpGet")
  testing.assertEq(net.responseStatus(r1), 200, "get status")
  testing.assertEq(net.responseBody(r1), "hi world", "get body")
  testing.assertEq(net.responseHeader(r1, "X-Custom-Header"), "trux-client", "case-insensitive header")
  let hdrs = net.responseHeaders(r1)
  let hval, hok = hdrs["x-custom-header"]
  testing.assertTrue(hok, "header map key")
  testing.assertEq(hval, "trux-client", "header map val")

  let r2, e2 = net.httpPost(%q, "application/json", "{\"ok\":true}")
  testing.assertNil(e2, "httpPost")
  testing.assertEq(net.responseStatus(r2), 201, "post status")
  testing.assertEq(net.responseBody(r2), "{\"ok\":true}", "post body")
  testing.assertEq(net.responseHeader(r2, "x-content-type"), "application/json", "post content-type")

  let reqHdrs = map[string]string{"X-Token": "secret-42", "Content-Type": "text/plain"}
  let r3, e3 = net.httpRequest("PUT", %q, reqHdrs, "updated")
  testing.assertNil(e3, "httpRequest PUT")
  testing.assertEq(net.responseStatus(r3), 201, "put status")
  testing.assertEq(net.responseBody(r3), "updated", "put body")
  testing.assertEq(net.responseHeader(r3, "x-method"), "PUT", "put method")
  testing.assertEq(net.responseHeader(r3, "x-seen-token"), "secret-42", "put custom header")

  let r4, e4 = net.httpGet(%q)
  testing.assertNil(e4, "chunked get")
  testing.assertEq(net.responseStatus(r4), 200, "chunked status")
  testing.assertEq(net.responseBody(r4), "part1-part2", "chunked body")

  let _, badUrlErr = net.httpGet("ftp://example.com/")
  testing.assertErr(badUrlErr, "unsupported scheme")

  print("http client ok")
  return 0
}
`, srv.URL+"/hello?name=world", srv.URL+"/echo", srv.URL+"/echo", srv.URL+"/chunked")

	dir := t.TempDir()
	path := filepath.Join(dir, "main.tx")
	formatted, err := formatter.Format(path, source)
	if err != nil {
		t.Fatalf("format failed: %v", err)
	}
	if err := os.WriteFile(path, []byte(formatted), 0o644); err != nil {
		t.Fatalf("write failed: %v", err)
	}
	var stdout bytes.Buffer
	if err := runFile(&stdout, path); err != nil {
		t.Fatalf("runFile failed: %v", err)
	}
	if strings.TrimSpace(stdout.String()) != "http client ok" {
		t.Fatalf("unexpected stdout: %q", stdout.String())
	}
}

func TestNetVerifierBounds(t *testing.T) {
	source := `package main

import "net"

func main() int
  ensures result == 0
{
  let _, err = net.dialTcp("127.0.0.1", 70000)
  if err != nil {
    return 0
  }
  return 0
}
`
	dir := t.TempDir()
	path := filepath.Join(dir, "main.tx")
	formatted, err := formatter.Format(path, source)
	if err != nil {
		t.Fatalf("format failed: %v", err)
	}
	if err := os.WriteFile(path, []byte(formatted), 0o644); err != nil {
		t.Fatalf("write failed: %v", err)
	}
	var stdout bytes.Buffer
	err = runFile(&stdout, path)
	if err == nil || !strings.Contains(err.Error(), "[1, 65535]") {
		t.Fatalf("expected port range verification failure, got: %v", err)
	}
}
