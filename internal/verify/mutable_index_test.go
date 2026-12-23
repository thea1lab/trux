package verify

import (
	"strings"
	"testing"
)

func TestSymbolicMutation(t *testing.T) {
	const set = `func set(mut xs list[int], i int, v int) int
 requires i>=0 && i<len(xs)
 ensures result==v
 {xs[i]=v return xs[i]}`
	const push = `func push(mut xs list[int], v int) int
 ensures result==len(xs)+1
 {append(xs,v) assert(xs[len(xs)-1]==v,"tail") return len(xs)}`
	const pop = `func take(mut xs list[int]) int
 requires len(xs)>0
 ensures result==xs[len(xs)-1]
 {let v=pop(xs) return v}`
	for _, tt := range []struct{ name, src, reason string }{
		{"set", set, ""},
		{"slice", strings.ReplaceAll(set, "list[int]", "[]int"), ""},
		{"wrong value", strings.Replace(set, "xs[i]=v", "xs[i]=0", 1), "ensures"},
		{"bounds", strings.Replace(set, "i<len", "i<=len", 1), "bounds"},
		{"negative", strings.Replace(set, "i>=0 && ", "", 1), "bounds"},
		{"overflow", strings.Replace(set, "xs[i]=v", "xs[i]+=1", 1), "overflow"},
		{"entry snapshot", strings.Replace(set, "xs[i]=v return xs[i]", "let old=xs[i] xs[i]=v return old", 1), "ensures"},
		{"replace", `func replace(mut xs list[int],i int,v int) int
 requires i>=0 && i<len(xs) ensures result==xs[i]
 {let old=xs[i] xs[i]=v return old}`, ""},
		{"distinct", `func f(mut xs list[int]) int requires len(xs)>1 ensures result==xs[1] {xs[0]=4 return xs[1]}`, ""},
		{"possible alias", `func f(mut xs list[int],i int,j int) int requires i>=0 && i<len(xs) requires j>=0 && j<len(xs) ensures result==xs[j] {xs[i]=4 return xs[j]}`, "ensures"},
		{"push", push, ""},
		{"saved size", `func push(mut xs list[int],v int) int ensures result==v {let n=len(xs) append(xs,v) return xs[n]}`, ""},
		{"full list", strings.Replace(push, "ensures", "requires len(xs)==1073741824 ensures", 1), "growth"},
		{"caller invalidation", pop + "\n" + `func f(mut xs list[int],i int) int requires i>=0 && i<len(xs) ensures result==0 {let _=take(xs) xs[i]=0 return 0}`, "bounds"},
		{"push then pop", push + "\n" + pop + "\n" + `func f(mut xs list[int],v int) int ensures result==v {let _=push(xs,v) let x=take(xs) return x}`, ""},
		{"prefix", `func f(mut xs list[int],i int) int requires i>=0 && i<len(xs) ensures result==xs[i] {append(xs,42) return xs[i]}`, ""},
		{"restored length", `func f(mut xs list[int]) int ensures result==len(xs) {append(xs,42) let _=pop(xs) return len(xs)}`, ""},
		{"modified prefix", `func f(mut xs list[int]) int requires len(xs)>0 ensures result==xs[0] {append(xs,42) xs[0]=7 let _=pop(xs) return xs[0]}`, "ensures"},
		{"pop", pop, ""},
		{"empty pop", strings.Replace(pop, "requires len(xs)>0", "", 1), "non-empty"},
		{"remove", `func del(mut xs list[int],i int) int requires i>=0 && i<len(xs) ensures result==xs[i] {let v=remove(xs,i) return v}`, ""},
		{"stale", `func f(mut xs list[int],i int) int requires i>=0 && i<len(xs) ensures result==0 {let _=pop(xs) xs[i]=0 return 0}`, "bounds"},
		{"forward", set + "\n" + `func f(mut xs list[int],i int) int requires i>=0 && i<len(xs) ensures result==7 {let _=set(xs,i,7) return xs[i]}`, ""},
		{"concrete caller", set + "\n" + push + "\n" + pop + "\n" + `func f() int ensures result==7 {let a=list[int]{1} let _=push(a,5) let _=set(a,1,7) let x=take(a) assert(len(a)==1,"size") return x}`, ""},
		{"invalid caller", set + "\n" + `func f() int ensures result==0 {let a=list[int]{} let _=set(a,0,7) return 0}`, "requires"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			checkIndexProof(t, tt.src, tt.reason)
		})
	}
}

func TestMutableExternalList(t *testing.T) {
	const src = `import "os"
 func replace(mut xs list[string], i int, v string) string
 requires i>=0 && i<len(xs)
 ensures result==xs[i]
 {let old=xs[i] xs[i]=v return old}
 func push(mut xs list[string], v string) int
 ensures result==len(xs)+1
 {append(xs,v) return len(xs)}
 func main() int ensures result==0 {
   let xs=os.args()
   if len(xs)<=1 {return 0}
   let old=replace(xs,1,"changed")
   assert(xs[1]=="changed","stored")
   if len(xs)>=1073741824 {return 0}
   let n=push(xs,"tail")
   assert(n==len(xs) && xs[len(xs)-1]=="tail","append")
   return 0
 }`
	if r := checkSource(t, src); !r.Passed() {
		t.Fatal(r.Results[2])
	}
	unsafe := strings.Replace(src, "if len(xs)>=1073741824 {return 0}", "", 1)
	if r := checkSource(t, unsafe); r.Passed() || !strings.Contains(r.Results[2].Reason, "growth") {
		t.Fatal(r.Results[2])
	}
}
