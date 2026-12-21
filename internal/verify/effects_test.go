package verify

import (
	"os"
	"strings"
	"testing"

	"github.com/claudioscheer/trux/internal/ir"
	"github.com/claudioscheer/trux/internal/modules"
	"github.com/claudioscheer/trux/internal/types"
)

func checkSource(t *testing.T, source string) Report {
	t.Helper()
	loaded, err := modules.LoadWithSources("main.tx", map[string]string{"main.tx": "package main\n" + source})
	if err != nil {
		t.Fatal(err)
	}
	info, err := types.Check(loaded.Program)
	if err != nil {
		t.Fatal(err)
	}
	input, err := ir.Build(loaded.Program, info)
	if err != nil {
		t.Fatal(err)
	}
	return Check(input, DefaultLimit)
}

func TestExternalObligations(t *testing.T) {
	const listener = `import "http"
 func index(request int) int ensures result==0 { http.text(request,200,"ok") return 0 }
 func main() int ensures serving(8080){http.get("/",index) http.listen(8080) return 0}`
	const db = `import "sqlite"
 func main() int ensures result==0||result==1 {
 let db *sqlite.DB,err error=sqlite.open(":memory:")
 if err!=nil {return 1}
 let _ error=sqlite.close(db)
 return 0
 }`
	const input = `import "csv"
 func main() int ensures result==0||result==1 {
 let cells list[string],err error=csv.read("data.csv",2)
 if err!=nil||len(cells)<2{return 1}
 print(cells[1])
 return 0
 }`
	const read = `import "io"
 func main() int ensures result==0||result==1 {
 let n int,err error=io.tryReadInt()
 if err!=nil||n==9223372036854775807{return 1}
 print(n+1)
 return 0
 }`
	const builder = `import "strings"
 func makeText(n int) string requires n>=0 requires n<=100000 ensures len(result)==n*2{
 let b *strings.Builder=strings.builder()
 for let i=0;i<n;i+=1 {strings.append(b,"ok")}
 return strings.build(b)
 }
 func main() int ensures result==0{return 0}`
	for _, tc := range []struct{ name, src, old, new, want string }{
		{"service", listener, "", "", ""},
		{"port", listener, "serving(8080)", "serving(8081)", "listener"},
		{"invalid request", listener, "text(request", "text(0", "live request"},
		{"missing response", listener, `http.text(request,200,"ok")`, "", "exactly once"},
		{"double response", listener, "return 0", `http.status(request,200) return 0`, "already answered"},
		{"callback precondition", listener, "ensures result", "requires request==0 ensures result", "every request"},
		{"callback misuse", listener, "http.get", "index(0) http.get", "setup"},
		{"status", listener, "200", "700", "status"},
		{"database", db, "", "", ""},
		{"unchecked open", db, "if err!=nil {return 1}", "", "check the error"},
		{"unclosed database", db, "let _ error=sqlite.close(db)", "", "unreleased database"},
		{"double close", db, "return 0", "let _ error=sqlite.close(db) return 0", "released database"},
		{"csv", input, "", "", ""},
		{"bounds", input, "<2", "<1", "bounds"},
		{"csv failure", input, "if err!=nil||", `assert(err==nil,"read") if `, "assertion"},
		{"int", read, "", "", ""},
		{"overflow", read, "||n==9223372036854775807", "", "overflow"},
		{"builder", builder, "", "", ""},
		{"builder length", builder, "n*2", "n*3", "ensures"},
		{"builder progress", builder, "i+=1", "i+=0", "work limit"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := strings.Replace(tc.src, tc.old, tc.new, 1)
			r := checkSource(t, src)
			reasons := ""
			for _, result := range r.Results {
				reasons += result.Reason + "\n"
			}
			if r.Passed() != (tc.want == "") || !strings.Contains(reasons, tc.want) {
				t.Fatalf("unexpected result %q", reasons)
			}
		})
	}
}

// Use the checked-in programs to test both acceptance and rejection under
// a single local change. This exercises parsing, type checking and lowering
// without requiring native libraries or a GPU.
func TestProgramProofRegressions(t *testing.T) {
	for _, tc := range []struct{ file, old, new string }{
		{"benchmarks/runtime/ownership.tx", "return xs, ys", "return ys, xs"},
		{"benchmarks/runtime/ownership.tx", "local int = 51", "local int = 52"},
		{"benchmarks/runtime/ownership.tx", "x = 64", "x = 62"},
		{"benchmarks/runtime/nested_lifetimes.tx", "a.next = b", "a.next = a"},
		{"benchmarks/runtime/nested_lifetimes.tx", "*pc.first = 77", "*pc.first = 78"},
		{"benchmarks/runtime/nested_lifetimes.tx", "out.saved = buildDirectSlice(8)", "out.saved = buildDirectSlice(7)"},
		{"examples/mut_parameters.tx", "xs[0] = value", "xs[1] = value"},
		{"examples/mut_parameters.tx", "let back int = dequeue(&queue)", "let back int = dequeue(&queue)\n let extra int = dequeue(&queue)"},
		{"examples/mut_parameters.tx", "counts[key] = next", "counts[key] = 0"},
		{"examples/ownership_clone.tx", "return xs[1:3]", "return clone(xs[1:3])"},
		{"examples/ownership_clone.tx", "backup.scores[\"base\"] == 10", "backup.scores[\"base\"] == 50"},
		{"examples/nested_slices.tx", "copied[1][0] = 9.5", "copied[1][1] = 9.5"},
		{"examples/matrix_multiply_2x2.tx", "result[0][0] = left.cells[0][0]", "result[0][0] = left.cells[1][0]"},
		{"examples/primitives.tx", "return (a + b) / 2.0", "return (a + b) / b"},
		{"examples/performance_integer.tx", "requires i <= 3000000", "requires i <= 100"},
		{"benchmarks/runtime/mut_replace.tx", "m[\"k\"] = buf", "m[\"other\"] = buf"},
		{"benchmarks/http/mixed.tx", "scales(data, 2.0)", "scales(data, 3.0)"},
		{"benchmarks/http/mixed.tx", "doubleValue, 1, work", "doubleValue, 2, work"},
		{"benchmarks/http/server.tx", "json.setRoot(doc, obj)", ""},
		{"compare.tx", "dst[i] = i", "dst[i] = 0"},
		{"compare.tx", "dst[i + base] = i", "dst[i] = i"},
		{"compare.tx", "ensures dst[i] == i", "ensures dst[i] == 0"},
		{"compare.tx", "offset, n, dst, 0", "offset, n, dst, 1"},
		{"compare.tx", "direct, n, dst", "direct, n - 1, dst"},
		{"compare.tx", "gpu.sync()", ""},
		{"compare.tx", "host[i] == i", "host[i] == 0"},
		{"examples/gpu_matrix_multiply.tx", "a[row * n + k]", "a[col * n + k]"},
		{"examples/gpu_matrix_multiply.tx", "  gpu.sync()", ""},
		{"examples/gpu_matrix_multiply.tx", "n, n, dA, dB, dOut", "n, n, dB, dA, dOut"},
		{"examples/gpu_matrix_multiply.tx", "  gpu.free(dA)", ""},
		{"examples/performance_cnn.tx", "iy < height", "iy <= height"},
		{"examples/performance_cnn.tx", "weight[wIndex]", "weight[inIndex]"},
		{"examples/performance_cnn.tx", "gpu.alloc(n32)", "gpu.alloc(n16)"},
		{"examples/performance_cnn.tx", "fillFloat(image, 0.05, 1.0)", "fillFloat(image, 1.2, 1.0)"},
		{"examples/performance_stencil.tx", "currentGrid[index - 1]", "currentGrid[index + 1]"},
		{"examples/performance_stencil.tx", "width, height, dCurrent, dNext", "width, height, dCurrent, dCurrent"},
		{"examples/projects/rotate_image/main.tx", "readErr != nil", "false"},
		{"examples/projects/rotate_image/main.tx", "height - 1 - col", "height - col"},
	} {
		t.Run(tc.file, func(t *testing.T) {
			data, err := os.ReadFile("../../" + tc.file)
			if err != nil {
				t.Fatal(err)
			}
			source := strings.TrimPrefix(string(data), "package main\n")
			if r := checkSource(t, source); !r.Passed() {
				for _, f := range r.Results {
					if f.Status != "proven" {
						t.Errorf("%s: %s", f.Name, f.Reason)
					}
				}
			}
			if !strings.Contains(source, tc.old) {
				t.Fatalf("missing %q", tc.old)
			}
			if checkSource(t, strings.Replace(source, tc.old, tc.new, 1)).Passed() {
				t.Fatal("accepted broken program")
			}
		})
	}
}

func TestBuilderByteScan(t *testing.T) {
	const source = `import "strings"
func main() int ensures result == 0 {
  let b *strings.Builder = strings.builder()
  strings.append(b, "P")
  let alphabet string = "abc"
  for let i int = 0; i < 3; i += 1
    invariant i >= 0
    decreases 3 - i
  {
    strings.append(b, alphabet[i])
    strings.append(b, alphabet[0])
  }
  let text string = strings.build(b)
  assert(len(text) <= 7, "bound")
  return 0
}`
	for _, tc := range []struct{ name, from, to string }{
		{"valid", "", ""},
		{"prefix counts", "<= 7", "<= 6"},
		{"index bounds", "alphabet[i]", "alphabet[i + 1]"},
		{"variable width", "alphabet[i]", "alphabet"},
		{"conditional append", "strings.append(b, alphabet[i])", "if i == 0 { strings.append(b, alphabet[i]) }"},
		{"nested append", "strings.append(b, alphabet[i])", "for let j = 0; j < 3; j += 1 { strings.append(b, alphabet[j]) }"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := checkSource(t, strings.Replace(source, tc.from, tc.to, 1))
			if r.Passed() != (tc.from == "") {
				t.Fatalf("unexpected scan result: %+v", r.Results)
			}
		})
	}
}
