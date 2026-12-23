package verify

import (
	"strings"
	"testing"
)

func TestSymbolicArrayWrites(t *testing.T) {
	const set = `func set(mut xs [5]int, i int, value int) int
 requires i>=0 && i<len(xs)
 ensures result==value
 {xs[i]=value return xs[i]}`
	const local = `func f(i int,j int) int
 requires i>=0 && i<3
 requires j>=0 && j<3
 ensures result==7
 {let xs=[5]int{1,2,3,4,5} let view=xs[1:4] BODY}`
	for _, tt := range []struct{ name, src, reason string }{
		{"set", set, ""},
		{"negative", strings.Replace(set, "i>=0 && ", "", 1), "bounds"},
		{"past end", strings.Replace(set, "i<len", "i<=len", 1), "bounds"},
		{"wrong result", strings.Replace(set, "xs[i]=value", "xs[i]=0", 1), "ensures"},
		{"replace", `func replace(mut xs [5]int,i int,v int) int requires i>=0 && i<len(xs) ensures result==xs[i] {let old=xs[i] xs[i]=v assert(xs[i]==v,"stored") return old}`, ""},
		{"write twice", `xs[i]=8 xs[i]=7 return xs[i]`, ""},
		{"compound", `xs[i]=6 xs[i]+=1 return xs[i]`, ""},
		{"compound overflow", `xs[i]=9223372036854775807 xs[i]+=1 return 7`, "overflow"},
		{"compound entry", `func bump(mut xs [5]int,i int) int requires i>=0 && i<len(xs) requires allBetween(xs,0,10) ensures result==xs[i]+1 {xs[i]+=1 return xs[i]}`, ""},
		{"view", `view[i]=7 return xs[i+1]`, ""},
		{"different offsets", `view[i]=7 return xs[i]`, "ensures"},
		{"view bounds", `view[i+1]=7 return 7`, "bounds"},
		{"view overwrite", `xs[i+1]=7 view[i]=9 return xs[i+1]`, "ensures"},
		{"range sees possible writes", `xs[i]=7 for let item in xs {assert(item<=5,"old range")} return 7`, "assertion"},
		{"concrete override", `xs[i]=5 xs[0]=7 return xs[0]`, ""},
		{"other direction", `xs[i+1]=7 return view[i]`, ""},
		{"disjoint write", `view[i]=7 xs[0]=1 return view[i]`, ""},
		{"overlapping write", `view[i]=7 xs[2]=1 return view[i]`, "ensures"},
		{"overlapping indices", `xs[i]=7 xs[j]=1 return xs[i]`, "ensures"},
		{"different index", `xs[i]=7 return xs[j]`, "ensures"},
		{"may have changed", `xs[i]=7 assert(xs[1]==2,"unchanged") return 7`, "assertion"},
		{"not every cell changed", `xs[i]=7 return xs[1]`, "ensures"},
		{"unaffected cells", `view[i]=7 assert(xs[0]==1 && xs[4]==5,"ends") return view[i]`, ""},
		{"forward", set + "\n" + `func f(i int,j int) int requires i>=0 && i<5 ensures result==7 {let xs=[5]int{1,2,3,4,5} let view=xs[:] let _=set(xs,i,7) return view[i]}`, ""},
		{"callee may overwrite", set + "\n" + `func f(i int,j int) int requires i>=0 && i<5 requires j>=0 && j<5 ensures result==7 {let xs=[5]int{1,2,3,4,5} xs[i]=7 let _=set(xs,j,8) return xs[i]}`, "ensures"},
		{"string", `func f(mut xs [3]string,i int,v string) string requires i>=0 && i<3 ensures result==v {xs[i]=v return xs[i]}`, ""},
		{"bool", `func f(mut xs [3]bool,i int) bool requires i>=0 && i<3 ensures result {xs[i]=true return xs[i]}`, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			src := tt.src
			if !strings.HasPrefix(src, "func ") {
				src = strings.Replace(local, "BODY", src, 1)
			}
			checkIndexProof(t, src, tt.reason)
		})
	}
}
