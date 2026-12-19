package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/claudioscheer/trux/internal/formatter"
)

func TestListCapReserveRemovePopProven(t *testing.T) {
	src := `package main

func growAndTrim(mut xs list[int]) int
	requires len(xs) == 2
	requires allBetween(xs, 0, 100)
	ensures result >= 0
	ensures result <= 100
{
	reserve(xs, 16)
	append(xs, 30)
	let mid = remove(xs, 1)
	return mid
}

func main() int ensures result == 0 {
	let a = list[int]{10, 20}
	let alias = a
	let independent = clone(a)
	assert(cap(a) >= len(a), "initial cap >= len")

	reserve(alias, 12)
	assert(cap(a) >= 12, "alias observes reserve")
	assert(len(a) == 2, "reserve preserves length")
	assert(a[0] == 10 && a[1] == 20, "reserve preserves elements")

	// Reserving smaller capacity is a no-op and preserves existing capacity.
	let beforeCap = cap(a)
	reserve(a, 2)
	assert(cap(a) == beforeCap, "smaller reserve is a no-op")

	// Helper mutating through a mut parameter updates caller handle and aliases.
	let removed = growAndTrim(a)
	assert(removed == 20, "remove returns middle element")
	assert(len(alias) == 2 && cap(alias) >= 16, "alias observes helper reserve and remove")
	assert(alias[0] == 10 && alias[1] == 30, "elements shifted left")

	// pop returns the last element and preserves capacity.
	let capBeforePop = cap(a)
	let last = pop(alias)
	assert(last == 30, "pop returns last element")
	assert(len(a) == 1 && a[0] == 10, "alias observes pop")
	assert(cap(a) == capBeforePop, "pop preserves capacity")

	// Statement-only forms of remove and pop discard the removed value.
	append(a, 40)
	append(a, 50)
	remove(a, 0)
	assert(len(alias) == 2 && alias[0] == 40 && alias[1] == 50, "statement remove shifts left")
	pop(a)
	assert(len(alias) == 1 && alias[0] == 40, "statement pop drops last element")

	// Independent clone is unaffected by any alias mutation.
	assert(len(independent) == 2 && independent[0] == 10 && independent[1] == 20, "clone stays independent")
	return 0
}
`
	formatted, err := formatter.Format("list_ops.tx", src)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "list_ops.tx")
	if err := os.WriteFile(path, []byte(formatted), 0644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runFile(&out, path); err != nil {
		t.Fatalf("proven list ops program failed: %v\n%s", err, out.String())
	}
}

func TestListOpsDynamicElementsAndRangeShrink(t *testing.T) {
	src := `package main

func buildWords() list[string] {
	let words = list[string]{}
	reserve(words, 8)
	append(words, "alpha")
	append(words, "beta")
	append(words, "gamma")
	append(words, "delta")
	let second = remove(words, 1)
	assert(second == "beta", "removed string matches")
	let tail = pop(words)
	assert(tail == "delta", "popped string matches")
	assert(cap(words) >= 8 && len(words) == 2, "string list cap and len")
	return words
}

func main() int {
	let words = buildWords()
	assert(len(words) == 2 && words[0] == "alpha" && words[1] == "gamma", "returned string list intact")

	// Nested lists survive reserve, remove, and pop.
	let rows = list[list[int]]{list[int]{1, 2}, list[int]{3, 4}, list[int]{5, 6}}
	reserve(rows, 10)
	let middle = remove(rows, 1)
	assert(len(middle) == 2 && middle[0] == 3 && middle[1] == 4, "removed nested list intact")
	let endRow = pop(rows)
	assert(len(endRow) == 2 && endRow[0] == 5 && endRow[1] == 6, "popped nested list intact")
	assert(len(rows) == 1 && rows[0][1] == 2 && cap(rows) >= 10, "remaining nested row intact")

	// Alias growth via append triggers reallocation; original handle observes new elements and cap.
	let nums = list[int]{}
	let alias = nums
	reserve(nums, 4)
	assert(cap(alias) >= 4, "empty list reserve visible through alias")
	for let i in 40 {
		append(alias, i)
	}
	assert(len(nums) == 40 && cap(nums) >= 40 && nums[39] == 39, "alias observes reallocation growth")

	// Shrinking a list during a range loop stops cleanly when the index reaches the current length.
	let shrinking = list[int]{10, 20, 30, 40}
	let seen = 0
	for let x in shrinking {
		seen += x
		pop(shrinking)
	}
	assert(seen == 30 && len(shrinking) == 2, "range loop stops cleanly when list shrinks")
	return 0
}
`
	path := filepath.Join(t.TempDir(), "list_dynamic.tx")
	if err := os.WriteFile(path, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runBackendFixture(&out, path); err != nil {
		t.Fatalf("dynamic list ops program failed: %v\n%s", err, out.String())
	}
}

func TestListOpsCompileAndRuntimeErrors(t *testing.T) {
	compileCases := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "cap on slice rejected",
			src:  "package main\nfunc main() int ensures result == 0 { let s = make([]int, 2) let c = cap(s) return c }\n",
			want: "cap expects list argument",
		},
		{
			name: "reserve in expression position rejected",
			src:  "package main\nfunc main() int ensures result == 0 { let a = list[int]{1} let x = reserve(a, 4) return x }\n",
			want: "reserve can only be used as a statement",
		},
		{
			name: "reserve on borrowed list parameter rejected",
			src:  "package main\nfunc f(xs list[int]) int ensures result == 0 { reserve(xs, 8) return 0 }\nfunc main() int ensures result == 0 { return 0 }\n",
			want: "cannot mutate parameter-owned collection",
		},
		{
			name: "remove on borrowed list parameter rejected",
			src:  "package main\nfunc f(xs list[int]) int requires len(xs) > 0 ensures result == 0 { let _ = remove(xs, 0) return 0 }\nfunc main() int ensures result == 0 { return 0 }\n",
			want: "cannot mutate parameter-owned collection",
		},
		{
			name: "pop on borrowed list parameter rejected",
			src:  "package main\nfunc f(xs list[int]) int requires len(xs) > 0 ensures result == 0 { let _ = pop(xs) return 0 }\nfunc main() int ensures result == 0 { return 0 }\n",
			want: "cannot mutate parameter-owned collection",
		},
		{
			name: "proof rejects reserve with live slice view",
			src:  "package main\nfunc main() int ensures result == 0 { let a = list[int]{1, 2} let v = a[:] reserve(a, 16) assert(v[0] == 1, \"ok\") return 0 }\n",
			want: "live view",
		},
		{
			name: "proof rejects remove with live slice view",
			src:  "package main\nfunc main() int ensures result == 0 { let a = list[int]{1, 2} let v = a[:] remove(a, 0) assert(v[0] == 1, \"ok\") return 0 }\n",
			want: "live view",
		},
		{
			name: "proof rejects pop on empty list",
			src:  "package main\nfunc main() int ensures result == 0 { let a = list[int]{} pop(a) return 0 }\n",
			want: "empty",
		},
	}

	for _, tc := range compileCases {
		t.Run(tc.name, func(t *testing.T) {
			formatted, err := formatter.Format("bad.tx", tc.src)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "bad.tx")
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

	runtimeCases := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "runtime negative reserve traps",
			src:  "package main\nfunc main() int { let a = list[int]{1} reserve(a, -1) return 0 }\n",
			want: "non-negative",
		},
		{
			name: "runtime oob remove traps",
			src:  "package main\nfunc main() int { let a = list[int]{1} let x = remove(a, 1) return x }\n",
			want: "out of bounds",
		},
		{
			name: "runtime empty pop traps",
			src:  "package main\nfunc main() int { let a = list[int]{} let x = pop(a) return x }\n",
			want: "empty list",
		},
	}

	for _, tc := range runtimeCases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "trap.tx")
			if err := os.WriteFile(path, []byte(tc.src), 0644); err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			err := runBackendFixture(&out, path)
			if err == nil {
				t.Fatalf("expected runtime trap containing %q, got success", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected runtime trap containing %q, got %v", tc.want, err)
			}
		})
	}
}
