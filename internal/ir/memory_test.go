package ir

import (
	"strings"
	"testing"

	"github.com/claudioscheer/trux/internal/types"
)

func buildIRForMemoryTest(t *testing.T, src string) *Program {
	t.Helper()
	prog := mustLoadProgram(t, src)
	info, err := types.Check(prog)
	if err != nil {
		t.Fatalf("typecheck failed: %v", err)
	}
	typedIR, err := Build(prog, info)
	if err != nil {
		t.Fatalf("ir.Build failed: %v", err)
	}
	return typedIR
}

func funcPlan(t *testing.T, prog *Program, name string) *FuncMemoryPlan {
	t.Helper()
	for _, fn := range prog.Functions {
		if fn.Name == name {
			if fn.Memory == nil {
				t.Fatalf("function %q missing Memory plan", name)
			}
			return fn.Memory
		}
	}
	t.Fatalf("function %q not found", name)
	return nil
}

func TestMemoryPassFrameAndLoopRewindDecisions(t *testing.T) {
	prog := buildIRForMemoryTest(t, `package main

import "strings"

type State struct {
	total int
	saved []int
}

func add(a int, b int) int {
	return a + b
}

func pushWord(mut words list[string], i int) int {
	append(words, "item-" + "x")
	return i
}

func loopScalarField() int {
	let s State = State{total: 0, saved: make([]int, 0)}
	for let i int = 0; i < 10; i = i + 1 {
		let tmp []int = make([]int, 64)
		tmp[0] = i
		s.total = s.total + tmp[0]
	}
	return s.total
}

func loopBuilder() string {
	let sb *strings.Builder = strings.builder()
	for let i int = 0; i < 8; i = i + 1 {
		let piece string = "a" + "b"
		strings.append(sb, piece)
	}
	return strings.build(sb)
}

func loopEscapesField() []int {
	let s State = State{total: 0, saved: make([]int, 0)}
	for let i int = 0; i < 4; i = i + 1 {
		let tmp []int = make([]int, 16)
		s.saved = tmp
	}
	return s.saved
}

func loopEscapesOuterVar() string {
	let out string = ""
	for let i int = 0; i < 4; i = i + 1 {
		out = out + "x"
	}
	return out
}

func loopCallsMutCollection() int {
	let words list[string] = list[string]{}
	for let i int = 0; i < 4; i = i + 1 {
		let tmp []int = make([]int, 16)
		tmp[0] = i
		let _ int = pushWord(words, tmp[0])
	}
	return len(words)
}

func loopNoAlloc() int {
	let sum int = 0
	for let i int = 0; i < 10; i = i + 1 {
		sum = sum + i
	}
	return sum
}

func main() int {
	return add(loopScalarField(), loopNoAlloc()) + len(loopBuilder()) + len(loopEscapesField()) + len(loopEscapesOuterVar()) + loopCallsMutCollection()
}
`)

	if funcPlan(t, prog, "add").NeedsFrame {
		t.Fatalf("scalar add should not need a frame arena")
	}
	if !funcPlan(t, prog, "loopScalarField").NeedsFrame {
		t.Fatalf("loopScalarField should need a frame arena")
	}

	sf := funcPlan(t, prog, "loopScalarField")
	if len(sf.Loops) != 1 || !sf.Loops[0].Allocates || !sf.Loops[0].Rewinds {
		t.Fatalf("loopScalarField loop = %+v, want allocates=true rewinds=true", sf.Loops)
	}

	lb := funcPlan(t, prog, "loopBuilder")
	if len(lb.Loops) != 1 || !lb.Loops[0].Allocates || !lb.Loops[0].Rewinds {
		t.Fatalf("loopBuilder loop = %+v, want allocates=true rewinds=true", lb.Loops)
	}

	ef := funcPlan(t, prog, "loopEscapesField")
	if len(ef.Loops) != 1 || !ef.Loops[0].Allocates || ef.Loops[0].Rewinds || !strings.Contains(ef.Loops[0].Reason, "outer struct field") {
		t.Fatalf("loopEscapesField loop = %+v, want no-rewind citing outer struct field", ef.Loops)
	}

	ev := funcPlan(t, prog, "loopEscapesOuterVar")
	if len(ev.Loops) != 1 || !ev.Loops[0].Allocates || ev.Loops[0].Rewinds || !strings.Contains(ev.Loops[0].Reason, `outer variable "out"`) {
		t.Fatalf("loopEscapesOuterVar loop = %+v, want no-rewind citing outer variable", ev.Loops)
	}

	mc := funcPlan(t, prog, "loopCallsMutCollection")
	if len(mc.Loops) != 1 || !mc.Loops[0].Allocates || mc.Loops[0].Rewinds || !strings.Contains(mc.Loops[0].Reason, "mutable dynamic collection") {
		t.Fatalf("loopCallsMutCollection loop = %+v, want no-rewind citing mutable dynamic collection", mc.Loops)
	}

	na := funcPlan(t, prog, "loopNoAlloc")
	if len(na.Loops) != 1 || na.Loops[0].Allocates || na.Loops[0].Rewinds {
		t.Fatalf("loopNoAlloc loop = %+v, want allocates=false rewinds=false", na.Loops)
	}
}

func TestMemoryPassReturnAndStoreDecisions(t *testing.T) {
	prog := buildIRForMemoryTest(t, `package main

type Box struct {
	label string
	data []int
}

func directLocalSlice(n int) []int {
	let out []int = make([]int, n)
	out[0] = 7
	return out
}

func publish(b *Box, n int) int {
	b.data = make([]int, n)[:]
	let local []int = make([]int, n)
	b.data = local[:]
	return 0
}

func fullView(n int) []int {
	let out []int = make([]int, n)
	return out[:]
}

func explicitFullView(n int) []int {
	let out []int = make([]int, n)
	return out[0:len(out)]
}

func partialView(n int) []int {
	let out []int = make([]int, n)
	return out[1:]
}

func directConcat(name string) string {
	return "hello " + name
}

func borrowedView(xs []int) []int {
	return xs[1:3]
}

func frameFieldLiteral(name string) Box {
	let s string = "local " + name
	return Box{label: s, data: make([]int, 1)}
}

func duplicateLocal() ([]int, []int) {
	let out []int = make([]int, 2)
	return out, out
}

func storeTargets(b *Box, mut words list[string], mut m map[string][]int, mut rows [][]int, word string) int {
	let buf []int = make([]int, 4)
	append(words, word)
	append(words, "hi " + word)
	m["k"] = buf
	b.data = buf
	rows[0] = buf
	return 0
}

func main() int {
	let s []int = directLocalSlice(4)
	let _ []int = fullView(4)
	let _ []int = explicitFullView(4)
	let _ []int = partialView(4)
	let _ string = directConcat("trux")
	let _ []int = borrowedView(s)
	let _ Box = frameFieldLiteral("x")
	let _, _ []int = duplicateLocal()
	let b Box = Box{label: "", data: make([]int, 0)}
	let words list[string] = list[string]{}
	let m map[string][]int = make(map[string][]int)
	let rows [][]int = make([][]int, 1)
	let _ int = publish(&b, 4)
	return storeTargets(&b, words, m, rows, "w")
}
`)

	stores := funcPlan(t, prog, "publish").Stores
	if len(stores) != 2 || stores[0].Arena != ArenaDurable || stores[0].Copy || !stores[1].Copy {
		t.Fatalf("only a fresh allocation can go straight into durable storage: %+v", stores)
	}
	full := funcPlan(t, prog, "fullView")
	if !full.DirectResultLocals["out"] || full.Returns[0].Copy || !full.Returns[0].DirectTarget {
		t.Fatalf("full view should reuse the fresh result allocation: %+v", full)
	}
	if !funcPlan(t, prog, "explicitFullView").DirectResultLocals["out"] {
		t.Fatal("explicit full slice copied")
	}
	if funcPlan(t, prog, "partialView").DirectResultLocals["out"] {
		t.Fatal("partial view retained the entire allocation")
	}
	dls := funcPlan(t, prog, "directLocalSlice")
	if !dls.DirectResultLocals["out"] {
		t.Fatalf("directLocalSlice should place local out in DirectResultLocals")
	}
	if len(dls.Returns) != 1 || dls.Returns[0].Arena != ArenaResult || dls.Returns[0].Copy || !dls.Returns[0].DirectTarget {
		t.Fatalf("directLocalSlice return = %+v, want direct result return without copy", dls.Returns)
	}

	dc := funcPlan(t, prog, "directConcat")
	if len(dc.Returns) != 1 || dc.Returns[0].Arena != ArenaResult || dc.Returns[0].Copy || !dc.Returns[0].DirectTarget {
		t.Fatalf("directConcat return = %+v, want direct result return without copy", dc.Returns)
	}

	bv := funcPlan(t, prog, "borrowedView")
	if len(bv.Returns) != 1 || bv.Returns[0].Arena != ArenaResult || bv.Returns[0].Copy || bv.Returns[0].DirectTarget {
		t.Fatalf("borrowedView return = %+v, want borrowed return without copy", bv.Returns)
	}

	ffl := funcPlan(t, prog, "frameFieldLiteral")
	if len(ffl.Returns) != 1 || ffl.Returns[0].Arena != ArenaResult || !ffl.Returns[0].Copy {
		t.Fatalf("frameFieldLiteral return = %+v, want copy to result arena", ffl.Returns)
	}

	dup := funcPlan(t, prog, "duplicateLocal")
	if dup.DirectResultLocals["out"] {
		t.Fatalf("duplicateLocal must not mark out as DirectResultLocal when returned twice")
	}
	if len(dup.Returns) != 2 || !dup.Returns[0].Copy || !dup.Returns[1].Copy {
		t.Fatalf("duplicateLocal returns = %+v, want both copied", dup.Returns)
	}

	st := funcPlan(t, prog, "storeTargets")
	if len(st.Stores) != 5 {
		t.Fatalf("storeTargets stores = %d (%+v), want 5", len(st.Stores), st.Stores)
	}
	// 0: append(words, word) -> destination copy
	if st.Stores[0].Arena != ArenaDestination || !st.Stores[0].Copy {
		t.Fatalf("store[0] = %+v, want destination copy", st.Stores[0])
	}
	// 1: append(words, "hi " + word) -> destination direct
	if st.Stores[1].Arena != ArenaDestination || st.Stores[1].Copy {
		t.Fatalf("store[1] = %+v, want destination direct", st.Stores[1])
	}
	// 2: m["k"] = buf -> destination copy
	if st.Stores[2].Arena != ArenaDestination || !st.Stores[2].Copy {
		t.Fatalf("store[2] = %+v, want destination copy", st.Stores[2])
	}
	// 3: b.data = buf -> durable copy
	if st.Stores[3].Arena != ArenaDurable || !st.Stores[3].Copy {
		t.Fatalf("store[3] = %+v, want durable copy", st.Stores[3])
	}
	// 4: rows[0] = buf -> durable copy
	if st.Stores[4].Arena != ArenaDurable || !st.Stores[4].Copy {
		t.Fatalf("store[4] = %+v, want durable copy", st.Stores[4])
	}

	report := FormatMemoryReport(prog, "")
	for _, want := range []string{
		"func directLocalSlice",
		"let out -> arena=result",
		"append -> arena=destination [copy]",
		"field_assign -> arena=durable [copy]",
	} {
		if !strings.Contains(report, want) {
			t.Fatalf("FormatMemoryReport missing %q:\n%s", want, report)
		}
	}
}

func TestFormatGPUReportExplainsFastPathAndTrackedKernels(t *testing.T) {
	prog := buildIRForMemoryTest(t, `package main

import "gpu"

kernel func offsetWrite(i int, dst gpu.Buffer[int], base int) {
	dst[i + base] = i
}

kernel func scatter(i int, idx gpu.Buffer[int], dst gpu.Buffer[int]) {
	dst[idx[i]] = i
}

func main() int {
	let d gpu.Buffer[int] = gpu.alloc(8)
	let idx gpu.Buffer[int] = gpu.alloc(8)
	gpu.launch1d(offsetWrite, 8, d, 0)
	gpu.launch1d(scatter, 8, idx, d)
	gpu.sync()
	return 0
}
`)
	report := FormatGPUReport(prog, "")
	for _, want := range []string{
		"kernel offsetWrite",
		"fast path",
		"buffer dst: stride=1 offset=base",
		"kernel scatter",
		"tracked:",
		"launch offsetWrite in main",
		"launch scatter in main",
	} {
		if !strings.Contains(report, want) {
			t.Fatalf("FormatGPUReport missing %q:\n%s", want, report)
		}
	}
}
