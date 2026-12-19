package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/claudioscheer/trux/internal/formatter"
)

func TestBytesPackageEndToEnd(t *testing.T) {
	source := `package main

import "bytes"

func main() int
  ensures result == 0 || result == 1
{
  let b = bytes.fromString("hello")
  assert(len(b) == 5, "fromString len")
  assert(b[0] == 104, "h byte")
  if bytes.toString(b) != "hello" {
    return 1
  }

  bytes.appendString(b, "!")
  assert(len(b) == 6, "appendString len")
  if bytes.toString(b) != "hello!" {
    return 1
  }

  let copy = bytes.fromString("hello!")
  if !bytes.equal(b, copy) {
    return 1
  }
  bytes.appendBytes(b, b)
  assert(len(b) == 12, "self appendBytes len")
  if bytes.toString(b) != "hello!hello!" {
    return 1
  }
  if bytes.equal(b, copy) {
    return 1
  }

  let bin = list[uint8]{}
  bytes.appendUint32LE(bin, 305419896)
  bytes.appendUint32BE(bin, 305419896)
  bytes.appendInt32LE(bin, -123456)
  bytes.appendInt32BE(bin, -123456)
  bytes.appendInt64LE(bin, -9876543210123)
  bytes.appendInt64BE(bin, -9876543210123)
  bytes.appendFloat32LE(bin, 1.5)
  bytes.appendFloat32BE(bin, -2.25)
  bytes.appendFloat64LE(bin, 3.141592653589793)
  bytes.appendFloat64BE(bin, -0.125)
  assert(len(bin) == 56, "binary len")
  if bin[0] != 120 || bin[1] != 86 || bin[2] != 52 || bin[3] != 18 {
    return 1
  }
  if bin[4] != 18 || bin[5] != 52 || bin[6] != 86 || bin[7] != 120 {
    return 1
  }

  let u1, e1 = bytes.readUint32LE(bin, 0)
  if e1 != nil || u1 != 305419896 {
    return 1
  }
  let u2, e2 = bytes.readUint32BE(bin, 4)
  if e2 != nil || u2 != 305419896 {
    return 1
  }
  let i1, e3 = bytes.readInt32LE(bin, 8)
  if e3 != nil || i1 != -123456 {
    return 1
  }
  let i2, e4 = bytes.readInt32BE(bin, 12)
  if e4 != nil || i2 != -123456 {
    return 1
  }
  let l1, e5 = bytes.readInt64LE(bin, 16)
  if e5 != nil || l1 != -9876543210123 {
    return 1
  }
  let l2, e6 = bytes.readInt64BE(bin, 24)
  if e6 != nil || l2 != -9876543210123 {
    return 1
  }
  let f1, e7 = bytes.readFloat32LE(bin, 32)
  if e7 != nil || f1 != 1.5 {
    return 1
  }
  let f2, e8 = bytes.readFloat32BE(bin, 36)
  if e8 != nil || f2 != -2.25 {
    return 1
  }
  let d1, e9 = bytes.readFloat64LE(bin, 40)
  if e9 != nil || d1 != 3.141592653589793 {
    return 1
  }
  let d2, e10 = bytes.readFloat64BE(bin, 48)
  if e10 != nil || d2 != -0.125 {
    return 1
  }

  let _, oobNeg = bytes.readUint32LE(bin, -1)
  if oobNeg == nil {
    return 1
  }
  let _, oobEnd = bytes.readUint32LE(bin, 53)
  if oobEnd == nil {
    return 1
  }

  let hex = bytes.hexEncode(list[uint8]{0, 15, 171, 255})
  if hex != "000fabff" {
    return 1
  }
  let decodedHex, hexErr = bytes.hexDecode("000FABff")
  if hexErr != nil || !bytes.equal(decodedHex, list[uint8]{0, 15, 171, 255}) {
    return 1
  }
  let _, oddHexErr = bytes.hexDecode("abc")
  if oddHexErr == nil {
    return 1
  }
  let _, badHexErr = bytes.hexDecode("zz")
  if badHexErr == nil {
    return 1
  }

  if bytes.base64Encode(bytes.fromString("")) != "" {
    return 1
  }
  if bytes.base64Encode(bytes.fromString("f")) != "Zg==" {
    return 1
  }
  if bytes.base64Encode(bytes.fromString("fo")) != "Zm8=" {
    return 1
  }
  if bytes.base64Encode(bytes.fromString("foo")) != "Zm9v" {
    return 1
  }
  if bytes.base64Encode(bytes.fromString("foob")) != "Zm9vYg==" {
    return 1
  }
  if bytes.base64Encode(bytes.fromString("fooba")) != "Zm9vYmE=" {
    return 1
  }
  if bytes.base64Encode(bytes.fromString("foobar")) != "Zm9vYmFy" {
    return 1
  }

  let b64Out, b64Err = bytes.base64Decode("Zm9vYmE=")
  if b64Err != nil || bytes.toString(b64Out) != "fooba" {
    return 1
  }
  let _, b64BadLen = bytes.base64Decode("abc")
  if b64BadLen == nil {
    return 1
  }
  let _, b64BadPad = bytes.base64Decode("Zh==")
  if b64BadPad == nil {
    return 1
  }
  let _, b64BadChar = bytes.base64Decode("Zm9!")
  if b64BadChar == nil {
    return 1
  }

  let special = list[uint8]{251, 255, 254}
  if bytes.base64Encode(special) != "+//+" {
    return 1
  }
  if bytes.base64URLEncode(special) != "-__-" {
    return 1
  }
  let urlOut, urlErr = bytes.base64URLDecode("-__-")
  if urlErr != nil || !bytes.equal(urlOut, special) {
    return 1
  }
  let urlShort = bytes.base64URLEncode(bytes.fromString("f"))
  if urlShort != "Zg" {
    return 1
  }
  let urlShortOut, urlShortErr = bytes.base64URLDecode("Zg")
  if urlShortErr != nil || bytes.toString(urlShortOut) != "f" {
    return 1
  }
  let _, urlBadLen = bytes.base64URLDecode("a")
  if urlBadLen == nil {
    return 1
  }
  let _, urlBadBits = bytes.base64URLDecode("Zh")
  if urlBadBits == nil {
    return 1
  }

  print("bytes ok")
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
	if strings.TrimSpace(stdout.String()) != "bytes ok" {
		t.Fatalf("unexpected stdout: %q", stdout.String())
	}
}

func TestBytesMutationChecks(t *testing.T) {
	t.Run("immutable param rejected", func(t *testing.T) {
		source := `package main

import "bytes"

func bad(b list[uint8]) int {
  bytes.appendUint32LE(b, 1)
  return len(b)
}

func main() int
  ensures result == 0
{
  return bad(list[uint8]{})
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
		if err == nil {
			t.Fatalf("expected error mutating borrowed list[uint8]")
		}
	})

	t.Run("live view rejected by verifier", func(t *testing.T) {
		source := `package main

import "bytes"

func main() int
  ensures result == 0
{
  let b = list[uint8]{1, 2, 3, 4}
  let view = b[:]
  bytes.appendUint32LE(b, 5)
  print(view[0])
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
		if err == nil || !strings.Contains(err.Error(), "live view") {
			t.Fatalf("expected live view rejection, got: %v", err)
		}
	})
}
