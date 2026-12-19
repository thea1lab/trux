package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/claudioscheer/trux/internal/formatter"
)

func TestStringsStdlibProven(t *testing.T) {
	src := `package main

import "strings"

func normalizeTag(raw string) string
	requires len(raw) <= 64
	ensures len(result) <= 64
{
	let clean = strings.trim(raw)
	return strings.toLower(clean)
}

func main() int ensures result == 0 {
	// Split and join
	let parts = strings.split("alpha,beta,gamma,", ",")
	assert(len(parts) == 4, "split preserves trailing empty field")
	assert(parts[0] == "alpha" && parts[1] == "beta" && parts[2] == "gamma" && parts[3] == "", "split elements")
	assert(strings.join(parts, "-") == "alpha-beta-gamma-", "join round-trip")

	let emptySplit = strings.split("", ",")
	assert(len(emptySplit) == 1 && emptySplit[0] == "", "split empty string with non-empty sep")

	let chars = strings.split("abc", "")
	assert(len(chars) == 3 && chars[0] == "a" && chars[2] == "c", "split with empty sep splits bytes")
	assert(len(strings.split("", "")) == 0, "split empty string with empty sep")
	assert(strings.join(list[string]{}, ",") == "", "join empty list")
	assert(strings.join(list[string]{"only"}, ",") == "only", "join single element")

	// Multi-byte separator with partial prefix match
	let multi = strings.split("a::b:c::d", "::")
	assert(len(multi) == 3 && multi[0] == "a" && multi[1] == "b:c" && multi[2] == "d", "multi-byte split")

	// Trimming
	assert(strings.trim(" \t\nhi there\n\t ") == "hi there", "trim whitespace")
	assert(strings.trimLeft("  \thi  ") == "hi  ", "trimLeft")
	assert(strings.trimRight("  hi\t\n") == "  hi", "trimRight")
	assert(strings.trimChars("...///trux///..", "./") == "trux", "trimChars")
	assert(strings.trimPrefix("https://trux.dev", "https://") == "trux.dev", "trimPrefix hit")
	assert(strings.trimPrefix("http://trux.dev", "https://") == "http://trux.dev", "trimPrefix miss")
	assert(strings.trimSuffix("main.tx", ".tx") == "main", "trimSuffix hit")
	assert(strings.trimSuffix("main.go", ".tx") == "main.go", "trimSuffix miss")

	// Replacement
	assert(strings.replace("a-b-c-d", "-", "_", 2) == "a_b_c-d", "replace bounded count")
	assert(strings.replace("a-b-c", "-", "_", 0) == "a-b-c", "replace zero count")
	assert(strings.replace("a-b-c", "-", "_", -1) == "a_b_c", "replace negative count replaces all")
	assert(strings.replaceAll("foo bar foo", "foo", "baz") == "baz bar baz", "replaceAll")
	assert(strings.replaceAll("ab", "", "-") == "-a-b-", "replaceAll empty old")
	assert(strings.replace("ab", "", "-", 2) == "-a-b", "replace empty old bounded")
	assert(strings.replaceAll("aaaa", "aa", "b") == "bb", "replaceAll non-overlapping")

	// Prefix, suffix, index, count, case, repeat
	assert(strings.hasPrefix("trux-lang", "trux") && !strings.hasPrefix("trux", "trux-lang"), "hasPrefix")
	assert(strings.hasSuffix("main.tx", ".tx") && !strings.hasSuffix("main.tx", ".c"), "hasSuffix")
	assert(strings.index("banana", "na") == 2 && strings.index("banana", "xyz") == -1 && strings.index("hi", "") == 0, "index")
	assert(strings.count("banana", "na") == 2 && strings.count("aaaa", "aa") == 2 && strings.count("ab", "") == 3, "count")
	assert(strings.toLower("TruX 123!") == "trux 123!", "toLower")
	assert(strings.toUpper("TruX 123!") == "TRUX 123!", "toUpper")
	assert(strings.repeat("ha", 3) == "hahaha" && strings.repeat("ha", 0) == "", "repeat")

	// Builder + helper integration
	let b = strings.builder()
	strings.append(b, normalizeTag("  Trux  "))
	strings.append(b, ":")
	strings.append(b, strings.repeat("ok", 2))
	assert(strings.build(b) == "trux:okok", "builder + helpers")
	return 0
}
`
	formatted, err := formatter.Format("strings_lib.tx", src)
	if err != nil {
		t.Fatalf("format failed: %v", err)
	}
	path := filepath.Join(t.TempDir(), "strings_lib.tx")
	if err := os.WriteFile(path, []byte(formatted), 0644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runFile(&out, path); err != nil {
		t.Fatalf("proven strings stdlib test failed: %v\n%s", err, out.String())
	}
}

func TestStringsStdlibErrors(t *testing.T) {
	// Proof rejection for negative repeat count.
	badProof := "package main\nimport \"strings\"\nfunc main() int ensures result == 0 {\n  let _ = strings.repeat(\"x\", -1)\n  return 0\n}\n"
	formatted, err := formatter.Format("bad_repeat.tx", badProof)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "bad_repeat.tx")
	if err := os.WriteFile(path, []byte(formatted), 0644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runFile(&out, path); err == nil || !strings.Contains(err.Error(), "negative") {
		t.Fatalf("expected negative repeat proof failure, got %v", err)
	}

	// Runtime trap for negative repeat count when bypassing proof.
	badRT := "package main\nimport \"strings\"\nfunc main() int {\n  let _ = strings.repeat(\"x\", -2)\n  return 0\n}\n"
	pathRT := filepath.Join(t.TempDir(), "bad_repeat_rt.tx")
	if err := os.WriteFile(pathRT, []byte(badRT), 0644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := runBackendFixture(&out, pathRT); err == nil || !strings.Contains(err.Error(), "non-negative") {
		t.Fatalf("expected negative repeat runtime trap, got %v", err)
	}
}
