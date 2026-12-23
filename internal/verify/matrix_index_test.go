package verify

import (
	"strings"
	"testing"
)

func TestSymbolicNestedArrays(t *testing.T) {
	const set = `func set(mut xs [2][3]int,r int,c int,v int) int
 requires r>=0 && r<len(xs)
 requires c>=0 && c<len(xs[r])
 ensures result==v
 {xs[r][c]=v return xs[r][c]}`
	const local = `func f(r int,c int) int requires r>=0 && r<2 requires c>=0 && c<3 ensures result==7 {
 let xs=[2][3]int{[3]int{1,2,3},[3]int{4,5,6}}
 BODY }`
	for _, tt := range []struct{ name, source, reason string }{
		{"matrix", set, ""},
		{"shape exceeds budget", strings.Replace(set, "[2][3]int", "[2][9223372036854775807]int", 1), "work limit"},
		{"local", "xs[r][c]=7 return xs[r][c]", ""},
		{"column only", "xs[0][c]=7 return xs[0][c]", ""},
		{"row only", "xs[r][0]=7 return xs[r][0]", ""},
		{"bounded increment", `func bump(mut xs [2][3]int,r int,c int) int
   requires r>=0 && r<2 requires c>=0 && c<3
   requires allBetween(xs[0],0,10) requires allBetween(xs[1],0,10)
   ensures result==xs[r][c]+1 {xs[r][c]+=1 return xs[r][c]}`, ""},
		{"boolean", `func put(mut xs [2][3]bool,r int,c int) bool requires r>=0 && r<2 requires c>=0 && c<3 ensures result {xs[r][c]=true return xs[r][c]}`, ""},
		{"call with row alias", set + "\n" + strings.Replace(local, "BODY", "let view=xs[0][:] let _=set(xs,r,c,7) return view[0]", 1), "alias"},
		{"disjoint row view", `let view=xs[0][:] xs[1][c]=7 assert(view[0]==1,"untouched") return xs[1][c]`, ""},
		{"compound", "xs[r][c]=5 xs[r][c]+=2 return xs[r][c]", ""},
		{"disjoint columns", "xs[r][0]=7 xs[r][1]=8 return xs[r][0]", ""},
		{"untouched column", "xs[r][0]=7 assert(xs[0][1]==2,\"column\") return xs[r][0]", ""},
		{"overlap", "xs[r][c]=7 xs[1][0]=3 return xs[r][c]", "ensures"},
		{"same ranges", strings.Replace(set, "return xs[r][c]", "return xs[1-r][c]", 1), "ensures"},
		{"entry", strings.Replace(strings.Replace(set, "result==v", "result==xs[r][c]", 1), "xs[r][c]=v return xs[r][c]", "let old=xs[r][c] xs[r][c]=v return old", 1), ""},
		{"negative row", strings.Replace(set, "r>=0 && ", "", 1), "bounds"},
		{"negative column", strings.Replace(set, "c>=0 && ", "", 1), "bounds"},
		{"row at end", strings.Replace(set, "r<len", "r<=len", 1), "bounds"},
		{"column at end", strings.Replace(set, "c<len", "c<=len", 1), "bounds"},
		{"swapped", "xs[c][r]=7 return 7", "bounds"},
		{"original cell", "xs[r][c]=7 assert(xs[0][0]==1,\"old\") return 7", "assertion"},
		{"caller", set + "\n" + strings.Replace(local, "BODY", "let _=set(xs,r,c,7) return xs[r][c]", 1), ""},
		{"overflow", "xs[r][c]=9223372036854775807 xs[r][c]+=1 return 7", "overflow"},
		{"bad call", set + "\n" + strings.Replace(local, "BODY", "let _=set(xs,r,3,7) return 7", 1), "requires"},
		{"may overlap", "xs[r][c]=7 xs[0][c]=8 return xs[r][c]", "ensures"},
		{"same row different column", "xs[r][c]=7 return xs[r][2-c]", "ensures"},
		{"deep literal", `func f(i int,j int,k int) int
   requires i>=0 && i<2 requires j>=0 && j<2 requires k>=0 && k<2
   ensures result==9 {
   let a=[2][2][2]int{[2][2]int{[2]int{1,2},[2]int{3,4}},[2][2]int{[2]int{5,6},[2]int{7,8}}}
   assert(a[1][0][1]==6,"layout")
   a[i][j][k]=9
   return a[i][j][k]
   }`, ""},
		{"cube inner bound", `func put(mut xs [2][3][4]int,k int) int
   requires k>=0 && k<=4 ensures result==1 {xs[1][0][k]=1 return 1}`, "bounds"},
		{"cube", `func put(mut a [2][3][4]int,i int,j int,k int) int
 requires i>=0 && i<len(a)
 requires j>=0 && j<len(a[i])
 requires k>=0 && k<len(a[i][j])
 ensures result==9 {a[i][j][k]=9 return a[i][j][k]}`, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			src := tt.source
			if !strings.HasPrefix(src, "func ") {
				src = strings.Replace(local, "BODY", src, 1)
			}
			checkIndexProof(t, src, tt.reason)
		})
	}
}
