package verify

import (
	"strings"
	"testing"
)

func TestSymbolicJaggedWrites(t *testing.T) {
	const set = `func set(mut xs list[list[int]], r int,c int,v int) int
 requires r>=0 && r<len(xs)
 requires c>=0 && c<len(xs[r])
 ensures result==v
 {xs[r][c]=v return xs[r][c]}`
	const local = `func f(r int,c int) int ensures result==7 {
 let xs=list[list[int]]{list[int]{1},list[int]{2,3},list[int]{}}
 if r<0 || r>=len(xs) || c<0 || c>=len(xs[r]) {return 7}
 BODY }`
	const slicesSrc = `func f(r int,c int) int ensures result==7 {
 let xs=make([][]int,3)
 xs[0]=make([]int,1)
 xs[1]=make([]int,2)
 if r<0 || r>=len(xs) || c<0 || c>=len(xs[r]) {return 7}
 BODY }`
	for _, tt := range []struct{ name, src, reason string }{
		{"list", set, ""},
		{"slices", strings.ReplaceAll(set, "list[list[int]]", "[][]int"), ""},
		{"mixed", strings.ReplaceAll(set, "list[list[int]]", "list[[]int]"), ""},
		{"slice of lists", strings.ReplaceAll(set, "list[list[int]]", "[]list[int]"), ""},
		{"bounded mixed", strings.NewReplacer("list[list[int]]", "list[[]int]", "requires r>=", "requires len(xs)==2 requires r>=").Replace(set), ""},
		{"boolean slices", strings.NewReplacer("list[list[int]]", "[][]bool", "v int) int", "v bool) bool").Replace(set), ""},
		{"large lengths", strings.Replace(set, "requires r>=", "requires len(xs)>=100000000 requires r>=", 1), ""},
		{"large row", strings.Replace(set, "requires c>=", "requires len(xs[r])>=100000000 requires c>=", 1), ""},
		{"forward symbolic input", set + `
func forward(mut rows list[list[int]],i int,j int,v int) int
  requires i>=0 && i<len(rows) requires j>=0 && j<len(rows[i])
  ensures result==v {let _=set(rows,i,j,v) return rows[i][j]}`, ""},
		{"last", `func last(mut xs list[list[int]],r int) int
  requires r>=0 && r<len(xs) requires len(xs[r])>0
  ensures result==7 {xs[r][len(xs[r])-1]=7 return xs[r][len(xs[r])-1]}`, ""},
		{"same length range", `func f(mut xs list[list[int]],r int,s int,c int) int
  requires r>=0 && r<len(xs) requires s>=0 && s<len(xs)
  requires c>=0 && c<len(xs[r]) ensures result==7 {xs[s][c]=7 return 7}`, "bounds"},
		{"disjoint columns", `func f(mut xs list[list[int]],r int) int
  requires r>=0 && r<len(xs) requires len(xs[r])>=2
  ensures result==7 {xs[r][0]=7 xs[r][1]=8 return xs[r][0]}`, ""},
		{"possible shared rows", `func f(mut xs list[list[int]]) int
  requires len(xs)==2 requires len(xs[0])>0 requires len(xs[1])>0
  ensures result==7 {xs[0][0]=7 xs[1][0]=8 return xs[0][0]}`, "ensures"},
		{"fresh list rows", `func f(r int,c int) int ensures result==7 {
  let xs=make([]list[int],2)
  xs[0]=list[int]{1} xs[1]=list[int]{2,3}
  if r<0 || r>=len(xs) || c<0 || c>=len(xs[r]) {return 7}
  xs[r][c]=7 return xs[r][c]}`, ""},
		{"published row", `func f() int ensures result==7 {
  let xs=make([]list[int],2)
  let row=list[int]{7}
  xs[0]=row xs[1]=row
  xs[0][0]=3 return xs[1][0]}`, "shared"},
		{"guarded write", `func f(mut xs list[list[int]],r int,c int) int ensures result==0 {
  if r>=0 && r<len(xs) && c>=0 && c<len(xs[r]) {
    xs[r][c]=7 assert(xs[r][c]==7,"updated")
  }
  return 0 }`, ""},
		{"conditional local", `if c==0 { xs[r][c]=7 } assert(xs[1][1]==3,"other column") return 7`, ""},
		{"conditional local not guaranteed", "if c==0 { xs[r][c]=7 } return xs[r][c]", "ensures"},
		{"conditional entry no longer valid", `func f(mut xs [][]int,r int,c int,b bool) int
  requires r>=0 && r<len(xs) requires c>=0 && c<len(xs[r])
  ensures result==xs[r][c] {if b {xs[r][c]=7} return xs[r][c]}`, "ensures"},
		{"nested conditional entry", `func f(mut xs [][]int,r int,c int,b bool,d bool) int
  requires r>=0 && r<len(xs) requires c>=0 && c<len(xs[r])
  ensures result==xs[r][c] {if b {if d {xs[r][c]=7}} return xs[r][c]}`, "ensures"},
		{"entry", strings.Replace(strings.Replace(set, "result==v", "result==xs[r][c]", 1), "xs[r][c]=v return xs[r][c]", "let old=xs[r][c] xs[r][c]=v return old", 1), ""},
		{"negative row", strings.Replace(set, "r>=0 && ", "", 1), "bounds"},
		{"negative column", strings.Replace(set, "c>=0 && ", "", 1), "bounds"},
		{"off by one", strings.Replace(set, "c<len", "c<=len", 1), "bounds"},
		{"row past end", strings.Replace(set, "r<len", "r<=len", 1), "bounds"},
		{"length before row guard", strings.Replace(set, "requires r>=0 && r<len(xs)", "requires len(xs[r])>0 requires r>=0 && r<len(xs)", 1), "bounds"},
		{"wrong row guard", strings.Replace(set, "c<len(xs[r])", "len(xs)>0 && c<len(xs[0])", 1), "bounds"},
		{"local", "xs[r][c]=7 return xs[r][c]", ""},
		{"compound", "xs[r][c]=5 xs[r][c]+=2 return xs[r][c]", ""},
		{"changed row", "xs[0][c]=7 return 7", "bounds"},
		{"alias", "let view=xs[0] xs[r][c]=7 return 7", "alias"},
		{"caller", set + "\n" + strings.Replace(local, "BODY", "let _=set(xs,r,c,7) return xs[r][c]", 1), ""},
		{"slices caller", strings.ReplaceAll(set, "list[list[int]]", "[][]int") + "\n" + strings.Replace(slicesSrc, "BODY", "let _=set(xs,r,c,7) return xs[r][c]", 1), ""},
		{"caller live row view", set + "\n" + strings.Replace(local, "BODY", "let view=xs[0] let _=set(xs,r,c,7) return view[0]", 1), "alias"},
		{"short row", set + "\n" + strings.Replace(local, "BODY", "let _=set(xs,0,1,7) return 7", 1), "requires"},
		{"empty row", set + "\n" + strings.Replace(local, "BODY", "let _=set(xs,2,0,7) return 7", 1), "requires"},
		{"overflow", "xs[r][c]=9223372036854775807 xs[r][c]+=1 return 7", "overflow"},
		{"overlap", "xs[r][c]=7 xs[1][0]=3 return xs[r][c]", "ensures"},
		{"other element", "xs[r][c]=7 return xs[0][0]", "ensures"},
		{"stale size", strings.Replace(slicesSrc, "BODY", "xs[1]=make([]int,1) xs[r][c]=7 return 7", 1), "bounds"},
		{"concrete", `func f() int ensures result==7 {let xs=list[list[int]]{list[int]{1},list[int]{2,3}} xs[1][1]=7 assert(xs[0][0]==1,"unchanged") return xs[1][1]}`, ""},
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
