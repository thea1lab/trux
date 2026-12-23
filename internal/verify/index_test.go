package verify

import (
	"strings"
	"testing"
)

func checkIndexProof(t *testing.T, src, reason string) {
	t.Helper()
	report := Check(fixture(t, src), DefaultLimit)
	if reason == "" && report.Passed() {
		return
	}
	for _, fn := range report.Results {
		if fn.Status != "proven" {
			if reason != "" && strings.Contains(fn.Reason, reason) {
				return
			}
			t.Fatalf("unexpected verification failure: %+v", fn)
		}
	}
	if reason != "" {
		t.Fatalf("expected verification failure containing %q", reason)
	}
	t.Fatalf("incomplete proof: %+v", report)
}

func TestSymbolicIndex(t *testing.T) {
	const at = `func at(xs list[int], i int) int
 requires i >= 0 && i < len(xs)
 ensures result == xs[i]
 { return xs[i] }`
	for _, tt := range []struct{ name, src, reason string }{
		{"list", at, ""},
		{"large length bound", strings.Replace(at, "requires", "requires len(xs)<=1000000 requires", 1), ""},
		{"upper bound first", strings.Replace(at, "i >= 0 && i < len(xs)", "i < len(xs) && i >= 0", 1), ""},
		{"different element", strings.Replace(at, "return xs[i]", "return xs[0]", 1), "ensures"},
		{"stale guard", strings.Replace(at, "return xs[i]", "let j=i j+=1 return xs[j]", 1), "bounds"},
		{"slice", strings.ReplaceAll(at, "list[int]", "[]int"), ""},
		{"strings", strings.ReplaceAll(strings.ReplaceAll(at, "list[int]", "list[string]"), ") int", ") string"), ""},
		{"last", "func last(xs list[int]) int requires len(xs)>0 ensures result==xs[len(xs)-1] {return xs[len(xs)-1]}", ""},
		{"guard", `func read(xs list[int],i int) int ensures result==0 || result==xs[i] {
 if i<0 || i>=len(xs) {return 0}
 assert(i<len(xs),"bound")
 return at(xs,i)
 }` + "\n" + at, ""},
		{"saved length", strings.Replace(at, "return xs[i]", `let n=len(xs) assert(i<n,"still in bounds") return xs[i]`, 1), ""},
		{"distinct indices", `func pick(xs list[int],i int,j int) int
   requires i >= 0 && i < len(xs)
   requires j >= 0 && j < len(xs)
   ensures result == xs[j]
   {return xs[i]}`, "ensures"},
		{"reverse", strings.Replace(at, "i < len(xs)", "len(xs) > i", 1), ""},
		{"valid caller", at + "\nfunc read() int ensures result==5 {return at(list[int]{3,5},1)}", ""},
		{"empty caller", at + "\nfunc read() int ensures result==5 {return at(list[int]{},0)}", "requires"},
		{"past end", at + "\nfunc read() int ensures result==5 {return at(list[int]{5},1)}", "requires"},
		{"negative caller", at + "\nfunc read() int ensures result==5 {return at(list[int]{5},-1)}", "requires"},
		{"negative", strings.Replace(at, "i >= 0 && ", "", 1), "negative"},
		{"inclusive", strings.Replace(at, "i < len", "i <= len", 1), "bounds"},
		{"wrong result", strings.Replace(at, "return xs[i]", "return 0", 1), "ensures"},
		{"increment", strings.Replace(at, "return xs[i]", "return xs[i+1]", 1), "bounds"},
		{"clipped", strings.Replace(at, "result == xs[i]", "result == xs[max(i,1)]", 1), "bounds"},
		{"shadow", strings.Replace(at, "return xs[i]", "if true {let i=len(xs) return xs[i]} return xs[i]", 1), "bounds"},
		{"missing guard", "func first(xs list[int]) int ensures result==xs[0] {return xs[0]}", "bounds"},
		{"contradiction", strings.Replace(at, "ensures", "requires i>=len(xs) ensures", 1), "satisfiable"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			checkIndexProof(t, tt.src, tt.reason)
		})
	}
}

func TestDynamicIndexVersion(t *testing.T) {
	const src = `import "os"
 func at(xs list[string], i int) string requires i>=0 && i<len(xs) ensures result==xs[i] {return xs[i]}
 func read(i int) int ensures result == 0 {
   let xs=os.args()
   let ys=os.args()
   if i<0 || i>=len(xs) {return 0}
   BODY
   return 0
 }
 func main() int ensures result==0 {return read(0)}`
	for _, tt := range []struct{ name, body, reason string }{
		{"guarded", "print(at(xs,i))", ""},
		{"other list", "print(ys[i])", "bounds"},
		{"shadowed", "if true { let i=len(xs) print(xs[i]) }", "bounds"},
		{"reassigned", "let j=i j+=1 print(xs[j])", "bounds"},
		{"pop", "let _=pop(xs) print(xs[i])", "bounds"},
		{"conditional pop", "if i>0 { let _=pop(xs) } print(xs[i])", "bounds"},
		{"remove", "let _=remove(xs,i)", ""},
		{"removed", "let _=remove(xs,i) print(xs[i])", "bounds"},
		{"saved length after removal", "let n=len(xs) let _=pop(xs) if i<n {print(xs[i])}", "bounds"},
		{"new last index", "let _=pop(xs) if len(xs)>0 {print(xs[len(xs)-1])}", ""},
		{"fresh guard", "let _=pop(xs) if i<len(xs){print(xs[i])}", ""},
		{"changed value", `if len(xs)>1 {let old=xs[0] let _=remove(xs,0) assert(old==xs[0],"changed")}`, "assertion"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := checkSource(t, strings.Replace(src, "BODY", tt.body, 1))
			if r.Passed() != (tt.reason == "") || !strings.Contains(r.Results[1].Reason, tt.reason) {
				t.Fatalf("%+v", r.Results[1])
			}
		})
	}
}

func TestInputIndex(t *testing.T) {
	const src = `import "io"
 import "os"
 func at(xs list[string], i int) string requires i>=0 && i<len(xs) ensures result==xs[i] {return xs[i]}
 func main() int ensures result == 0 {
   let xs=os.args()
   let i int,err error=io.tryReadInt()
   if err!=nil || i<0 || i>=len(xs) {return 0}
   assert(at(xs,i)==xs[i],"same element")
   for let j,item in xs {assert(at(xs,j)==item,"range element")}
   return 0
 }`
	if r := checkSource(t, src); !r.Passed() {
		t.Fatalf("%+v", r.Results[1])
	}
}
