package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/claudioscheer/trux/internal/formatter"
)

func TestStrconvAndFmtProven(t *testing.T) {
	src := `package main

import "fmt"
import "strconv"

type Level enum {
	Info
	Warn
	Error
}

func main() int ensures result == 0 {
	// Integer parsing (base 10 and arbitrary bases, boundaries, errors)
	let i1, e1 = strconv.parseInt("42")
	assert(e1 == nil && i1 == 42, "parseInt positive")
	let i2, e2 = strconv.parseInt("-9223372036854775808")
	assert(e2 == nil && i2 == -9223372036854775808, "parseInt INT64_MIN")
	let i3, e3 = strconv.parseInt("9223372036854775807")
	assert(e3 == nil && i3 == 9223372036854775807, "parseInt INT64_MAX")
	let _, e4 = strconv.parseInt("9223372036854775808")
	assert(e4 != nil, "parseInt overflow error")
	let _, e5 = strconv.parseInt(" 42")
	assert(e5 != nil, "parseInt rejects leading space")
	let _, e6 = strconv.parseInt("12abc")
	assert(e6 != nil, "parseInt rejects trailing chars")
	let _, e7 = strconv.parseInt("")
	assert(e7 != nil, "parseInt rejects empty")

	let hexVal, he1 = strconv.parseIntBase("ff", 16)
	assert(he1 == nil && hexVal == 255, "parseIntBase hex")
	let binVal, be1 = strconv.parseIntBase("-1010", 2)
	assert(be1 == nil && binVal == -10, "parseIntBase bin")
	let _, badBase = strconv.parseIntBase("10", 1)
	assert(badBase != nil, "parseIntBase invalid base")

	// Float parsing
	let f1, fe1 = strconv.parseFloat("3.25")
	assert(fe1 == nil && f1 == 3.25, "parseFloat valid")
	let _, fe2 = strconv.parseFloat("1.5x")
	assert(fe2 != nil, "parseFloat rejects trailing junk")
	let _, fe3 = strconv.parseFloat(" 1.5")
	assert(fe3 != nil, "parseFloat rejects whitespace")

	// Bool parsing
	let b1, berr1 = strconv.parseBool("true")
	let b2, berr2 = strconv.parseBool("false")
	let _, berr3 = strconv.parseBool("yes")
	assert(berr1 == nil && b1 && berr2 == nil && !b2 && berr3 != nil, "parseBool")

	// Formatting scalars to strings
	assert(strconv.formatInt(-12345) == "-12345", "formatInt")
	assert(strconv.formatInt(-9223372036854775808) == "-9223372036854775808", "formatInt INT64_MIN")
	assert(strconv.formatIntBase(255, 16) == "ff", "formatIntBase hex")
	assert(strconv.formatIntBase(-10, 2) == "-1010", "formatIntBase bin")
	assert(strconv.formatFloat(3.5, 2) == "3.50", "formatFloat fixed")
	assert(strconv.formatFloat(3.5, -1) == "3.5", "formatFloat compact")
	assert(strconv.formatBool(true) == "true" && strconv.formatBool(false) == "false", "formatBool")

	// fmt.sprintf with padding, precision, hex, enums, bools, and %v
	let s1 = fmt.sprintf("%s %03d %.2f %x %X %t %%", "ok", 7, 1.5, 255, 255, true)
	assert(s1 == "ok 007 1.50 ff FF true %", "fmt.sprintf verbs")
	let s2 = fmt.sprintf("[%s] %v", Level.Warn, 99)
	assert(s2 == "[Warn] 99", "fmt.sprintf enum and %v")

	// fmt.printf and fmt.println output
	fmt.printf("pad=%03d ratio=%.2fx\n", 5, 2.5)
	fmt.println("done", Level.Info, 42, true)
	return 0
}
`
	formatted, err := formatter.Format("strconv_fmt.tx", src)
	if err != nil {
		t.Fatalf("format failed: %v", err)
	}
	path := filepath.Join(t.TempDir(), "strconv_fmt.tx")
	if err := os.WriteFile(path, []byte(formatted), 0644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runFile(&out, path); err != nil {
		t.Fatalf("proven strconv/fmt program failed: %v\n%s", err, out.String())
	}
	want := "pad=005 ratio=2.50x\ndone Info 42 true\n"
	if out.String() != want {
		t.Fatalf("stdout = %q, want %q", out.String(), want)
	}
}

func TestStrconvAndFmtErrors(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "fmt.sprintf wrong arg count rejected",
			src:  "package main\nimport \"fmt\"\nfunc main() int ensures result == 0 {\n  let _ = fmt.sprintf(\"%d %d\", 1)\n  return 0\n}\n",
			want: "expects more arguments",
		},
		{
			name: "fmt.sprintf too many args rejected",
			src:  "package main\nimport \"fmt\"\nfunc main() int ensures result == 0 {\n  let _ = fmt.sprintf(\"%d\", 1, 2)\n  return 0\n}\n",
			want: "expects 1 arguments, got 2",
		},
		{
			name: "fmt.sprintf verb type mismatch rejected",
			src:  "package main\nimport \"fmt\"\nfunc main() int ensures result == 0 {\n  let _ = fmt.sprintf(\"%d\", \"hi\")\n  return 0\n}\n",
			want: "expects an integer argument",
		},
		{
			name: "fmt.sprintf unknown verb rejected",
			src:  "package main\nimport \"fmt\"\nfunc main() int ensures result == 0 {\n  let _ = fmt.sprintf(\"%q\", \"hi\")\n  return 0\n}\n",
			want: "unknown format verb",
		},
		{
			name: "fmt.printf in expression position rejected",
			src:  "package main\nimport \"fmt\"\nfunc main() int ensures result == 0 {\n  let x = fmt.printf(\"hi\")\n  return 0\n}\n",
			want: "can only be used as a statement",
		},
		{
			name: "strconv.formatIntBase out of range rejected by verifier",
			src:  "package main\nimport \"strconv\"\nfunc main() int ensures result == 0 {\n  let _ = strconv.formatIntBase(10, 40)\n  return 0\n}\n",
			want: "between 2 and 36",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			formatted, err := formatter.Format("bad_fmt.tx", tc.src)
			if err != nil {
				t.Fatalf("format failed: %v", err)
			}
			path := filepath.Join(t.TempDir(), "bad_fmt.tx")
			if err := os.WriteFile(path, []byte(formatted), 0644); err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			err = runFile(&out, path)
			if err == nil {
				t.Fatalf("expected error containing %q, got success", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, err)
			}
		})
	}
}
