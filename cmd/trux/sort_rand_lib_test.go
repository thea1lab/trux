package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/claudioscheer/trux/internal/formatter"
)

func TestSortAndRandPackagesEndToEnd(t *testing.T) {
	source := `package main

import "rand"
import "sort"

func main() int
  ensures result == 0 || result == 1
{
  let nums = list[int]{5, 1, 4, 1, 3, 2}
  if sort.isSortedInts(nums) {
    return 1
  }
  sort.ints(nums)
  if !sort.isSortedInts(nums) {
    return 1
  }
  if nums[0] != 1 || nums[1] != 1 || nums[2] != 2 || nums[5] != 5 {
    return 1
  }
  // Bounds preserved across sort (all elements in [1, 5])
  assert(nums[0] >= 1 && nums[5] <= 5, "bounds preserved")

  if sort.searchInts(nums, 1) != 0 {
    return 1
  }
  if sort.searchInts(nums, 3) != 3 {
    return 1
  }
  if sort.searchInts(nums, 9) != 6 {
    return 1
  }
  let idx, ok = sort.binarySearchInts(nums, 4)
  if !ok || idx != 4 {
    return 1
  }
  let missIdx, missOk = sort.binarySearchInts(nums, 0)
  if missOk || missIdx != 0 {
    return 1
  }

  sort.reverseInts(nums)
  if nums[0] != 5 || nums[5] != 1 {
    return 1
  }

  // Sub-slice sorting only affects that range.
  let sub = list[int]{9, 8, 3, 7, 2, 1}
  let mid = sub[1:5]
  sort.ints(mid)
  if sub[0] != 9 || sub[1] != 2 || sub[2] != 3 || sub[3] != 7 || sub[4] != 8 || sub[5] != 1 {
    return 1
  }

  // Floats and strings
  let fs = list[float]{3.5, -1.25, 0.0, 2.0}
  sort.floats(fs)
  if !sort.isSortedFloats(fs) || fs[0] != -1.25 || fs[3] != 3.5 {
    return 1
  }
  let fIdx, fOk = sort.binarySearchFloats(fs, 2.0)
  if !fOk || fIdx != 2 {
    return 1
  }
  sort.reverseFloats(fs)
  if fs[0] != 3.5 || fs[3] != -1.25 {
    return 1
  }

  let words = list[string]{"pear", "apple", "banana", "apple"}
  sort.strings(words)
  if !sort.isSortedStrings(words) || words[0] != "apple" || words[3] != "pear" {
    return 1
  }
  let sIdx, sOk = sort.binarySearchStrings(words, "banana")
  if !sOk || sIdx != 2 {
    return 1
  }
  sort.reverseStrings(words)
  if words[0] != "pear" || words[3] != "apple" {
    return 1
  }

  // Deterministic PRNG: same seed produces identical sequences.
  let r1 = rand.new(12345)
  let r2 = rand.new(12345)
  let r3 = rand.new(99999)
  let sameDiffSeed = true
  for let i = 0; i < 16; i = i + 1 {
    let a = rand.nextInt(r1)
    let b = rand.nextInt(r2)
    let c = rand.nextInt(r3)
    if a != b || a < 0 {
      return 1
    }
    if a != c {
      sameDiffSeed = false
    }
  }
  if sameDiffSeed {
    return 1
  }

  // Proven bounds on rand.intn and rand.intRange.
  let pick = rand.intn(r1, len(nums))
  let chosen = nums[pick]
  assert(chosen >= 1 && chosen <= 5, "picked valid element")

  let ranged = rand.intRange(r1, -10, 10)
  assert(ranged >= -10 && ranged < 10, "intRange proven bounds")

  let u = rand.nextFloat(r1)
  if u < 0.0 || u >= 1.0 {
    return 1
  }

  // Deterministic shuffle with identical seeds.
  let d1 = list[int]{0, 1, 2, 3, 4, 5, 6, 7}
  let d2 = list[int]{0, 1, 2, 3, 4, 5, 6, 7}
  let rs1 = rand.new(777)
  let rs2 = rand.new(777)
  rand.shuffleInts(rs1, d1)
  rand.shuffleInts(rs2, d2)
  for let i = 0; i < len(d1); i = i + 1 {
    if d1[i] != d2[i] {
      return 1
    }
  }
  sort.ints(d1)
  for let i = 0; i < len(d1); i = i + 1 {
    if d1[i] != i {
      return 1
    }
  }

  let sf = list[float]{1.0, 2.0, 3.0}
  rand.shuffleFloats(rs1, sf)
  let ss = list[string]{"a", "b", "c"}
  rand.shuffleStrings(rs1, ss)

  print("sort rand ok")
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
	if strings.TrimSpace(stdout.String()) != "sort rand ok" {
		t.Fatalf("unexpected stdout: %q", stdout.String())
	}
}

func TestSortAndRandValidation(t *testing.T) {
	cases := []struct {
		name    string
		source  string
		wantErr string
	}{
		{
			name: "borrowed slice cannot be sorted",
			source: `package main

import "sort"

func bad(xs []int) int
  ensures result == 0
{
  sort.ints(xs)
  return 0
}

func main() int
  ensures result == 0
{
  return bad(make([]int, 2))
}
`,
			wantErr: "mut",
		},
		{
			name: "rand.intn rejects non-positive bound",
			source: `package main

import "rand"

func main() int
  ensures result == 0
{
  let r = rand.new(1)
  let x = rand.intn(r, 0)
  print(x)
  return 0
}
`,
			wantErr: "positive bound",
		},
		{
			name: "rand.intRange rejects empty interval",
			source: `package main

import "rand"

func main() int
  ensures result == 0
{
  let r = rand.new(1)
  let x = rand.intRange(r, 5, 5)
  print(x)
  return 0
}
`,
			wantErr: "lo < hi",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "main.tx")
			formatted, err := formatter.Format(path, tc.source)
			if err != nil {
				t.Fatalf("format failed: %v", err)
			}
			if err := os.WriteFile(path, []byte(formatted), 0o644); err != nil {
				t.Fatalf("write failed: %v", err)
			}
			var stdout bytes.Buffer
			err = runFile(&stdout, path)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("expected error containing %q, got: %v", tc.wantErr, err)
			}
		})
	}
}
