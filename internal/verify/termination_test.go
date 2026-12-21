package verify

import (
	"strings"
	"testing"
)

func TestMutualInduction(t *testing.T) {
	const src = `func a(n int) int requires n>=0 ensures result==0 {
	 if n==0 {return 0}
	 if n>10 {return b(n-2)}
	 return b(n-1)
	}
	func b(x int) int requires x>=0 ensures result==0 {
	 if x==0 {return 0}
	 return a(x-1)
	}`
	for _, tc := range []struct{ from, to string }{
		{"", ""}, {"b(n-1)", "b(n)"}, {"b(n-2)", "b(n)"}, {"a(x-1)", "a(x)"}, {"x-1", "x-2"}, {"return 0", "return 1"},
	} {
		r := Check(fixture(t, strings.Replace(src, tc.from, tc.to, 1)), DefaultLimit)
		if r.Passed() != (tc.from == "") {
			t.Errorf("%q: %+v", tc.to, r.Results[0])
		}
	}
}

func TestInferCounter(t *testing.T) {
	const src = `func f(n int) int requires n>=0 ensures result==0 {
	 let x=n
	 for x>0 { assert(x>=1,"positive") x-=1 }
	 for x<1000000000 { x+=1 }
	 return x-1000000000
	}`
	for _, tc := range []struct{ from, to string }{
		{"", ""}, {"x>=1", "x>1"}, {"x-=1", "x-=0"}, {"x+=1", "x+=2"},
	} {
		r := Check(fixture(t, strings.Replace(src, tc.from, tc.to, 1)), 2000)
		if r.Passed() != (tc.from == "") {
			t.Errorf("%q: %+v", tc.to, r.Results[0])
		}
	}
}

func TestExactCounterPreservesCorrelations(t *testing.T) {
	const src = `func main() int ensures result==0 {
        let i=0
        for i<128 {
            assert(i*(128-i)<=4096,"bound")
            i+=1
        }
        return i-128
    }`
	if r := checkSource(t, src); !r.Passed() {
		t.Fatal(r.Results[0])
	}
}

func TestInductiveLocalShadow(t *testing.T) {
	const src = `func main() int ensures result==0 {
        let k=0
        let i=0
        for i<3 invariant i>=0 invariant i<=3 decreases 3-i {
            let k=true
            k=false
            print(k)
            i+=1
        }
        return k
    }`
	if r := checkSource(t, src); !r.Passed() {
		t.Fatal(r.Results[0])
	}
}

func TestIndirectCallNotRecursion(t *testing.T) {
	const src = `func id(x int) int ensures result==x {return x}
    func f(x int) int ensures result==x {return g(x)}
    func g(x int) int ensures result==x {let local func(int) int=id return local(x)}
    func main() int ensures result==0 {let cb func(int) int=f return cb(0)}`
	if r := checkSource(t, src); !r.Passed() {
		t.Fatal(r.Results[0])
	}
	if r := checkSource(t, strings.Replace(src, "int=id", "int=f", 1)); r.Passed() {
		t.Fatal("accepted recursive callback")
	}
}

func TestLexicographicRecursion(t *testing.T) {
	const src = `func walk(x int,y int) int requires x>=0 requires y>=0 ensures result==0 {
	  if y>0 {return walk(x,y-1)}
	  if x>0 {return walk(x-1,10)}
	  return 0
	}
func main() int ensures result==0 {return walk(2,3)}`
	for _, edit := range [][2]string{{}, {"x,y-1", "x,y"}, {"x-1,10", "x,10"}, {"x,y-1", "x,y-2"}, {"x-1,10", "x-1,-1"}} {
		r := checkSource(t, strings.Replace(src, edit[0], edit[1], 1))
		if r.Passed() != (edit[0] == "") {
			t.Errorf("%v: %+v", edit, r.Results[0])
		}
	}
}

func TestBranchingLoopMeasures(t *testing.T) {
	const src = `func run(n int) int requires n>=0 ensures result==0 {
		let left=n
		let inner=3
		for left>0 invariant left>=0 invariant inner>=0 decreases left decreases inner {
			if inner>0 {inner-=1} else {left-=1 inner=3}
		}
		return left
	}`
	for _, edit := range [][2]string{{}, {"left-=1", "left-=0"}, {"inner-=1", "inner-=0"}, {"inner=3}", "inner=-1}"}, {"inner-=1", "left=10 inner-=1"}, {"inner-=1", "inner-=1 inner=3"}, {"left-=1", "let left=1 left-=1"}} {
		r := Check(fixture(t, strings.Replace(src, edit[0], edit[1], 1)), DefaultLimit)
		if r.Passed() != (edit[0] == "") {
			t.Errorf("%v: %+v", edit, r.Results[0])
		}
	}
}

func TestRankedBranchContinuation(t *testing.T) {
	const src = `func run(n int) int requires n>=0 ensures result==0 {
 let a=n
 let b=1
 let last=0
 for a>0 invariant a>=0 invariant b>=0 invariant last>=0 decreases a decreases b {
   if b>0 {b-=1} else {a-=1 b=3}
   last=b
   assert(last>=0,"last")
 }
 return a
}`
	for _, edit := range [][2]string{{}, {"last=b", "last=-1"}, {"b-=1", "last=1"}, {"last=b", "b=1"}, {"last>=0,\"last\"", "last>0,\"last\""}} {
		r := Check(fixture(t, strings.Replace(src, edit[0], edit[1], 1)), DefaultLimit)
		if r.Passed() != (edit[0] == "") {
			t.Errorf("%v: %+v", edit, r.Results[0])
		}
	}
}
