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
