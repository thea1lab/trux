package verify

import (
	"math"
	"strings"
	"testing"

	"github.com/claudioscheer/trux/internal/ir"
	"github.com/claudioscheer/trux/internal/parser"
	"github.com/claudioscheer/trux/internal/types"
)

func fixture(t testing.TB, src string) *ir.Program {
	t.Helper()
	p, err := parser.Parse("package main\n" + src + "\nfunc main() int ensures result == 0 { return 0 }")
	if err != nil {
		t.Fatal(err)
	}
	info, err := types.Check(p)
	if err != nil {
		t.Fatal(err)
	}
	prog, err := ir.Build(p, info)
	if err != nil {
		t.Fatal(err)
	}
	return prog
}

const clamp = `func capScore(score int) int
 ensures result == min(100, max(0, score))
{
 if score > 100 { return 100 }
 if score < 0 { return 0 }
 return score
}`

func TestVerify(t *testing.T) {
	const divide = "func divide(a int, b int) int requires b > 0 ensures result == a / b { return a / b }"
	for _, tt := range []struct{ name, source, status, reason string }{
		{"original", clamp, "proven", ""},
		{"equivalent", strings.Replace(clamp, "> 100", "> 99", 1), "proven", ""},
		{"regression", strings.Replace(clamp, "> 100", "> 98", 1), "disproven", "score = 99, result = 100, expected = 99"},
		{"constant", "func f(x int) int ensures result == min(100, max(0, x)) { return 0 }", "disproven", "expected = 100"},
		{"shadow", "func f(x int) int ensures result == x { if x > 0 { let x = 0 return x } return x }", "disproven", "expected = 1"},
		{"predicate", "func f(x int) bool ensures result == (x > 0) { return x > 0 }", "proven", ""},
		{"boolean", "func f(x bool) bool ensures result == x { if x { return true } return false }", "proven", ""},
		{"early return", "func f(x int) int ensures result >= 0 { if x <= 0 { return 0 } return divide(100,x) }\n" + divide, "proven", ""},
		{"unrestricted", "func f(x int) int ensures result >= 0 { return divide(100,x) }\n" + divide, "disproven", "precondition"},
		{"overflow", "func f(x int) int ensures result >= 0 { return capScore(x+1) }\n" + clamp, "disproven", "x = 9223372036854775807"},
		{"guarded zero", "func f(x int) bool ensures result { return x == 0 || 100 / x <= 100 }", "proven", ""},
		{"negative one", "func f(x int) int requires x != 0 ensures result <= 0 { return -9223372036854775808 / x }", "disproven", "overflow"},
		{"short circuit", "func f(x int) bool ensures result { return x <= 0 || 100 / x >= 0 }", "proven", ""},
		{"assert", "func f(x int) int ensures result == x { assert(x > 0, \"positive\") return x }", "disproven", "assertion"},
		{"empty", "func f(x int) int requires x > 2 requires x < 3 ensures result == 1 { return 1 }", "unknown", "contradictory"},
		{"loop", "func f(x int) int ensures result == 1 { for x > 0 { x = x - 1 } return 1 }", "unknown", "loop"},
		{"recursion", "func f(x int) int ensures result == 1 { return f(x) }", "unknown", "recursive"},
		{"unused", "func f() int { return 1 }", "unknown", "missing ensures"},
		{"arithmetic", "func f(x int) int requires x < 100 ensures result == x + 1 { return x + 1 }", "proven", ""},
		{"unrelated", "func f(x int,y int) int ensures result == y { return x }", "disproven", "expected"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			report := Check(fixture(t, tt.source), DefaultLimit)
			r := report.Results[0]
			if r.Status != tt.status || !strings.Contains(r.Reason, tt.reason) || report.Passed() != (tt.status == "proven") {
				t.Fatalf("%+v", r)
			}
		})
	}
}

func TestBudgetAndSelection(t *testing.T) {
	p := fixture(t, clamp)
	if r := Check(p, 1); r.Passed() || !strings.Contains(r.Results[0].Reason, "limit") {
		t.Fatal(r)
	}
	for _, fn := range p.Functions {
		fn.Contracts = nil
	}
	if r := Check(p, DefaultLimit); r.Passed() || r.Unchecked != 0 || r.Checked != 2 {
		t.Fatal(r)
	}
}

func TestArithmeticExtremes(t *testing.T) {
	for _, tt := range []struct {
		op   string
		x, y int64
	}{
		{"+", math.MaxInt64, 1}, {"-", math.MinInt64, 1}, {"*", math.MinInt64, -1}, {"*", -1, math.MinInt64},
		{"/", math.MinInt64, -1}, {"%", math.MinInt64, -1}, {"/", 0, 0}, {"%", 1, 0},
	} {
		if _, err := arithmetic(tt.op, point(tt.x), point(tt.y)); err == "" {
			t.Fatal(tt)
		}
	}
}

func TestSmallIntervals(t *testing.T) {
	var ranges []value
	for i := int64(-4); i <= 4; i++ {
		for j := i; j <= 4; j++ {
			ranges = append(ranges, value{lo: i, hi: j})
		}
	}
	for _, a := range ranges {
		for _, b := range ranges {
			for _, op := range []string{"+", "-", "*", "/", "%", "<", "<=", "==", "!=", ">", ">="} {
				var result value
				if inverse[op] != "" {
					result = compare(op, a, b)
				} else {
					var problem string
					result, problem = arithmetic(op, a, b)
					if problem != "" {
						if (op != "/" && op != "%") || !b.contains(0) {
							t.Fatal(problem)
						}
						continue
					}
				}
				for x := a.lo; x <= a.hi; x++ {
					for y := b.lo; y <= b.hi; y++ {
						var n int64
						if inverse[op] != "" {
							n = bit(map[string]bool{"<": x < y, "<=": x <= y, ">": x > y, ">=": x >= y, "==": x == y, "!=": x != y}[op])
							if n == 1 {
								s := scope{{"x", a}, {"y", b}}
								if !narrow(s, &ir.IdentExpr{Name: "x"}, op, b) || !s[0].v.contains(x) {
									t.Fatalf("lost %d %s %d", x, op, y)
								}
							}
						} else {
							n = (&replay{}).calculate(op, x, y)
						}
						if !result.contains(n) {
							t.Fatalf("%v %s %v excludes %d", a, op, b, n)
						}
					}
				}
			}
		}
	}
}

func TestLoopAndMemoryProofs(t *testing.T) {
	const down = `func f(n int) int requires n >= 0 ensures result == 0 {
 let left = n
 for left > 0 invariant left >= 0 decreases left { left -= 1 }
 return left
 }`
	for _, test := range []struct{ name, src, want string }{
		{"inductive", down, ""},
		{"base", strings.Replace(down, "left >= 0", "left > 0", 1), "not established"},
		{"preservation", strings.Replace(down, "left > 0", "left >= 0", 1), "not preserved"},
		{"progress", strings.Replace(down, "left -= 1", "left -= 0", 1), "strict decrease"},
		{"measure", strings.Replace(down, "decreases left", "decreases -1", 1), "negative"},
		{"missing", strings.Replace(down, "decreases left", "", 1), "decreases"},
		{"counter shadow", strings.Replace(down, "left -= 1", "let left = 2 left -= 1", 1), "shadowed"},
		{"writes after let", "func f() int ensures result == 0 { let x=0 if true { let a=1 let b=2 let c=3 x=a+b+c } return x }", "ensures"},
		{"branch join", "func f(b bool) int ensures result == 1 { let x=1 if b { x=2 } return x }", "ensures"},
		{"finite recursion", "func f(n int) int requires n>=0 requires n<=8 ensures result == n { if n==0 {return 0} return 1+f(n-1) }", ""},
		{"recursive cycle", "func f(n int) int requires n>=0 requires n<=8 ensures result == n {return f(n)}", "recursive"},
		{"lookup", "func f(i int) int requires i>=0 requires i<2 ensures result>0 {let a=[2]int{1,2} return a[i]}", ""},
		{"upper", "func f() int ensures result>=0 {let a=[2]int{1,2} return a[2]}", "bounds"},
		{"lower", "func f() int ensures result>=0 {let a=list[int]{1} return a[-1]}", "bounds"},
		{"make", "func f() int ensures result==0 { let a=make([]int,3) return a[2] }", ""},
		{"slice", "func f() int ensures result==1 { let a=list[int]{0} let b=a[:] b[0]=1 return a[0] }", ""},
		{"stale alias", "func f() int ensures result==0 { let a=list[int]{0} let b=a[:] b[0]=1 return a[0] }", "ensures"},
		{"bad slice", "func f() int ensures result==0 { let a=list[int]{0} let b=a[1:0] return 0 }", "bounds"},
		{"range", "func f() int ensures result==8 { let a=list[int]{1,2} let sum=0 for let i,x in a { sum+=x a[1]=7 } return sum }", ""},
		{"pointer", "func f() int ensures result==4 {let x=1 let p *int=&x if true { *p=4 } return x}", ""},
		{"pointer alias", "func f() int ensures result==1 {let x=1 let p *int=&x x=2 return *p}", "ensures"},
		{"record", "type Pair struct { x int } func f(p Pair) Pair requires p.x>0 ensures result.x>0 {return Pair{x:p.x}}", ""},
		{"record copy", "type Pair struct { x int } func f() int ensures result==1 {let a=Pair{x:1} let b=a b.x=2 return a.x}", ""},
		{"same length", "func f() bool ensures result { return \"ab\" == \"cd\" }", "ensures"},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := Check(fixture(t, test.src), DefaultLimit)
			if r.Passed() != (test.want == "") || !strings.Contains(r.Results[0].Reason, test.want) {
				t.Fatalf("%+v", r.Results[0])
			}
		})
	}
}

func TestCollectionContracts(t *testing.T) {
	const sum = `func sum(xs list[int]) int
 requires len(xs)<=4 requires allBetween(xs,0,10)
 ensures result>=0 ensures result<=len(xs)*10 {
 let total=0
 for let x in xs {total+=x}
 return total
 }`
	for _, tc := range []struct{ name, src, reason string }{
		{"sum", sum, ""},
		{"unconstrained cells", strings.Replace(sum, "requires allBetween(xs,0,10)", "", 1), "ensures"},
		{"length coverage", strings.Replace(sum, "result<=len(xs)*10", "result<=39", 1), "ensures"},
		{"empty input", "func f(xs []int) int requires len(xs)<=2 ensures result==xs[0] {return xs[0]}", "bounds"},
		{"contradiction", "func f(xs []int) int requires len(xs)<=2 requires len(xs)>2 ensures result==0 {return 0}", "satisfiable"},
		{"index", "func f(xs [2]int) int ensures result==xs[1] {return xs[1]}", ""},
		{"bad call", "func f() int ensures result>0 {return sum(list[int]{11})}\n" + sum, "requires"},
		{"append", "func f() int ensures result==4 {let a=list[int]{3} append(a,4) return a[1]}", ""},
		{"clone", "func f() int ensures result==3 {let a=list[int]{3} let b=clone(a) b[0]=4 return a[0]}", ""},
		{"map", "func f() int ensures result==4 {let m=make(map[string]int) m[\"x\"]=4 return m[\"x\"]}", ""},
		{"absent", "func f() int ensures result==0 {let m=make(map[string]int) return m[\"x\"]}", "key present"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := Check(fixture(t, tc.src), DefaultLimit)
			if r.Passed() != (tc.reason == "") || !strings.Contains(r.Results[0].Reason, tc.reason) {
				t.Fatalf("%+v", r.Results[0])
			}
		})
	}
}

func TestMemoryBackedges(t *testing.T) {
	const churn = `func f() int ensures result==0 {
 let m=make(map[int]int)
 for let i=0; i<2000000; i+=1
 invariant i>=0 invariant i<=2000000 invariant len(m)==0 decreases 2000000-i {
 m[i]=i delete(m,i)
 }
 return len(m)
 }`
	for _, tc := range []struct{ name, src, reason string }{
		{"restore", churn, ""},
		{"wrong key", strings.Replace(churn, "delete(m,i)", "delete(m,i+1)", 1), "deleted key"},
		{"leak", strings.Replace(churn, "delete(m,i)", "", 1), "backedge"},
		{"list alias", "func f() int ensures result==2 {let a=list[int]{1} let b=a append(b,2) return a[1]}", ""},
		{"append invalidates view", "func f() int ensures result==0 {let a=list[int]{1} let b=a[:] append(a,2) return 0}", "live view"},
		{"row bounds", "func f() int ensures result==0 {let a=list[list[int]]{list[int]{1}} append(a[1],2) return 0}", "bounds"},
		{"row alias", "func f() int ensures result==1 {let a=list[list[int]]{list[int]{1}} let b=a[0] append(a[0],2) return len(b)}", "alias"},
		{"bytes", "func f() string ensures result==\"ru\" {let a=\"trux\" return a[1:3]}", ""},
		{"bytes out of range", "func f() string ensures result==\"\" {let a=\"trux\" return a[4]}", "bounds"},
		{"struct pointer", "type Pair struct { x int } func f() int ensures result==2 {let a=Pair{x:1} let p *Pair=&a p.x+=1 return a.x}", ""},
		{"cap and reserve", "func f() int ensures result>=16 {let a=list[int]{1,2} reserve(a,16) return cap(a)}", ""},
		{"reserve alias", "func f() int ensures result>=12 {let a=list[int]{1} let b=a reserve(b,12) return cap(a)}", ""},
		{"reserve negative", "func f() int ensures result==0 {let a=list[int]{1} reserve(a,-1) return 0}", "capacity"},
		{"reserve live view", "func f() int ensures result==0 {let a=list[int]{1,2} let v=a[:] reserve(a,16) return v[0]}", "live view"},
		{"remove shifts and alias", "func f() int ensures result==23 {let a=list[int]{10,20,30} let b=a let x=remove(b,1) return x+len(a)+a[1]-29}", ""},
		{"remove oob", "func f() int ensures result==0 {let a=list[int]{1,2} let x=remove(a,2) return x}", "bounds"},
		{"remove live view", "func f() int ensures result==0 {let a=list[int]{1,2} let v=a[:] let x=remove(a,0) return x+v[0]}", "live view"},
		{"pop and cap preserved", "func f() int ensures result==3 {let a=list[int]{1,2,3} reserve(a,8) let x=pop(a) assert(cap(a)>=8, \"cap\") assert(len(a)==2, \"len\") return x}", ""},
		{"pop empty", "func f() int ensures result==0 {let a=list[int]{} let x=pop(a) return x}", "empty"},
		{"pop live view", "func f() int ensures result==0 {let a=list[int]{1,2} let v=a[:] let x=pop(a) return x+v[0]}", "live view"},
		{"mut helper reserve", "func prep(mut xs list[int]) int requires len(xs)<=4 ensures result==len(xs) {reserve(xs,10) return len(xs)}\nfunc f() int ensures result>=10 {let a=list[int]{1,2} let n=prep(a) assert(n==2, \"len\") return cap(a)}", ""},
		{"enum switch exhaustive", "type Color enum { Red, Green, Blue }\nfunc score(c Color) int ensures result>=1 && result<=3 {switch c { case Color.Green: return 2 case Color.Red: return 1 case Color.Blue: return 3 }}", ""},
		{"enum switch multi case", "type Color enum { Red, Green, Blue }\nfunc warm(c Color) bool ensures result==(c==Color.Red || c==Color.Blue) {switch c { case Color.Red, Color.Blue: return true case Color.Green: return false }}", ""},
		{"int switch default", "func classify(x int) int ensures result>=0 && result<=2 {switch x { case 0, 1: return 1 case 2: return 2 default: return 0 }}", ""},
		{"int switch falloff disproven", "func bad(x int) int ensures result==1 {let out = 0 switch x { case 1: out = 1 } return out}", "ensures"},
		{"defer lifo and arg capture", "func rec(mut log list[int], early bool) int requires len(log)==0 ensures result==0 {let v=10 defer append(log,v) v=20 if early {return 0} defer append(log,v) return 0}\nfunc f() int ensures result==30 {let a=list[int]{} let _=rec(a,false) assert(len(a)==2 && a[0]==20 && a[1]==10, \"lifo\") return a[0]+a[1]}", ""},
		{"defer early return skips later", "func rec(mut log list[int], early bool) int requires len(log)==0 ensures result==0 {defer append(log,1) if early {return 0} defer append(log,2) return 0}\nfunc f() int ensures result==1 {let a=list[int]{} let _=rec(a,true) assert(len(a)==1 && a[0]==1, \"early\") return a[0]}", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := Check(fixture(t, tc.src), DefaultLimit)
			if r.Passed() != (tc.reason == "") || !strings.Contains(r.Results[0].Reason, tc.reason) {
				t.Fatalf("%+v", r.Results[0])
			}
		})
	}
}

func TestInductiveStateAndRecursion(t *testing.T) {
	const down = `func f(n int) int requires n>=0 ensures result>=0 ensures result<=5 {
	let x=n let last=0
	for x>0 invariant x>=0 invariant last>=0 && last<=5 decreases x {
	 if x>10 {last=5} else {last=3}
	 x-=1
	}
	return last
	}`
	const rec = `func f(n int) int requires n>=0 ensures result==0 {
	if n==0 {return 0}
	return f(n-1)
	}`
	for _, tc := range []struct{ src, from, to string }{
		{down, "", ""}, {strings.NewReplacer("x>0", "x>1", "x-=1", "x-=2").Replace(down), "", ""},
		{down, "x-=1", "x-=0"}, {down, "x-=1", "x-=2"}, {down, "last=5", "last=6"}, {down, "last=3", "x+=1"},
		{rec, "", ""}, {rec, "n-1", "n-0"}, {rec, "n-1", "n-2"}, {rec, "return 0", "return 1"},
		{rec, "return f(n-1)", "if true { let n=2 return f(n-1) } return 0"},
	} {
		r := Check(fixture(t, strings.Replace(tc.src, tc.from, tc.to, 1)), DefaultLimit)
		if r.Passed() != (tc.from == "") {
			t.Errorf("substitution %q: %+v", tc.to, r.Results[0])
		}
	}
}

func TestCloneLongRing(t *testing.T) {
	nodes := make([]node, 600)
	for i := range nodes {
		fields := record{"next": {ref: &nodes[(i+1)%len(nodes)]}, "other": {ref: &nodes[0]}}
		nodes[i].content = value{fields: &fields}
	}
	c := checker{program: &program{limit: DefaultLimit}, Result: &Result{}}
	first := c.copyGraph(value{ref: &nodes[0]}).ref
	cur := first
	for i := range nodes {
		if cur == &nodes[i] || (i > 0 && cur == first) || (*cur.content.fields)["other"].ref != first {
			t.Fatalf("incorrect alias at %d", i)
		}
		cur = (*cur.content.fields)["next"].ref
	}
	if cur != first {
		t.Fatal("missing back edge")
	}
}

func TestPointwiseRelu(t *testing.T) {
	const src = `import "gpu"
kernel func activate(i int, data gpu.Buffer[float]) ensures relu(data) {
	if data[i] < 0.0 { data[i] = 0.0 }
}
func run() int ensures result == 0 {
	let host []float = make([]float, 8)
	host[0] = -3.0
	host[1] = 2.0
	let buf = gpu.from(host)
	gpu.launch1d(activate, 8, buf)
	gpu.sync()
	gpu.to(buf, host)
	gpu.free(buf)
	assert(host[0] >= 0.0, "nonnegative")
	return 0
}`
	for _, tc := range []struct{ from, to string }{
		{"", ""}, {"< 0.0", "> 0.0"}, {"= 0.0 }", "= 1.0 }"}, {"= 0.0 }", "+= 0.0 }"},
		{"8, buf", "7, buf"}, {"gpu.sync()", ""}, {">= 0.0", "> 0.0"},
	} {
		r := Check(fixture(t, strings.Replace(src, tc.from, tc.to, 1)), DefaultLimit)
		if r.Passed() != (tc.from == "") {
			t.Errorf("substitution %q: %+v", tc.to, r.Results)
		}
	}
}

func TestPartialNetworkWrite(t *testing.T) {
	const src = `import "net"
func main() int ensures result >= 0 ensures result <= 4 {
	let client, err = net.dialTcp("127.0.0.1", 9090)
	if err != nil { return 0 }
	defer net.close(client)
	let n, _ = net.writeString(client, "ping")
	return n
}`
	for _, bound := range []string{"4", "3"} {
		r := checkSource(t, strings.Replace(src, "<= 4", "<= "+bound, 1))
		if r.Passed() != (bound == "4") {
			t.Errorf("bound %s: %+v", bound, r.Results)
		}
	}
}

func TestConditionalCyclicFields(t *testing.T) {
	const src = `type Node struct { n int, next *Node, tags list[int] }
func f(flag bool) int ensures result>=2 && result<=5 {
	let a *Node=&Node{n:2,next:nil,tags:list[int]{4}}
	a.next=a
	let b=clone(a)
	if flag { b.n=5 } else { b.n=b.next.n+1 }
	assert(a.n==2,"isolated")
	assert(b.tags[0]==4,"tags")
	return b.next.n
}`
	for _, tc := range []struct{ from, to string }{
		{"", ""}, {"b.n=5", "b.n=6"}, {"b.n=5", "a.n=5"}, {"tags[0]", "tags[1]"}, {"b.next.n+1", "b.next.n+4"},
	} {
		r := Check(fixture(t, strings.Replace(src, tc.from, tc.to, 1)), DefaultLimit)
		if r.Passed() != (tc.from == "") {
			t.Errorf("%q: %+v", tc.to, r.Results[0])
		}
	}
}

func TestGraphTopology(t *testing.T) {
	const src = `type Node struct {n int, next *Node, tags list[int]}
func change(flag bool) int ensures result>=2 && result<=5 {
	let a=&Node{n:1,next:nil,tags:list[int]{1}}
	let b=&Node{n:4,next:a,tags:list[int]{4}}
	let alias=a
	let before=a.tags[:]
	if flag {a.next=b} else {a.next=a}
	alias.next.n+=1
	alias.next.tags[0]=alias.next.n
	assert(a.next.tags[0]==a.next.n,"shared")
	if !flag {assert(before[0]==2,"updated view")}
	return a.next.n
}`
	for _, tc := range [][2]string{{}, {"a.next=b", "a.next=nil"}, {"<=5", "<=4"}, {"alias.next.n+=1", "alias.next.n+=2"}, {"tags[0]=", "tags[1]="}, {"==a.next.n", "==3"}, {"before[0]==2", "before[0]==1"}} {
		r := Check(fixture(t, strings.Replace(src, tc[0], tc[1], 1)), DefaultLimit)
		if r.Passed() != (tc[0] == "") {
			t.Errorf("%v %+v", tc, r.Results[0])
		}
	}
}

func TestFreshSliceLength(t *testing.T) {
	const src = `func size(a int,b int) int requires a>=0 && a<=10 requires b>=10 && b<=100 ensures result==b-a {
   return len(make([]int,100)[a:b])
 }`
	for _, edit := range [][2]string{{}, {"b<=100", "b<=101"}, {"a<=10", "a<=11"}, {"a>=0", "a>=-1"}, {"b-a", "b-a+1"}} {
		r := Check(fixture(t, strings.Replace(src, edit[0], edit[1], 1)), DefaultLimit)
		if r.Passed() != (edit[0] == "") {
			t.Errorf("%v: %+v", edit, r.Results[0])
		}
	}
}
