package verify

import (
	"os"
	"strings"
	"testing"

	"github.com/claudioscheer/trux/internal/ir"
	"github.com/claudioscheer/trux/internal/modules"
	"github.com/claudioscheer/trux/internal/types"
)

// Loading the actual modules exercises the same contracts as the native
// build, without requiring a model file, CUDA driver or HTTP listener.
func TestInferenceProofs(t *testing.T) {
	const server = "examples/projects/shakespeare_server/"
	const tiny = "examples/projects/tiny_transformer/"
	const digits = "examples/projects/digits_server/"
	const mnist = "examples/projects/mnist_mlp/"
	for _, tc := range []struct{ dir, file, old, new string }{
		{server, "main.tx", "", ""},
		{tiny, "main.tx", "", ""},
		{digits, "main.tx", "", ""},
		{mnist, "main.tx", "", ""},
		{mnist, "bench.tx", "", ""},
		{server, "main.tx", "scores[base + keyIdx] - best", "scores[base + keyIdx] + best"},
		{server, "main.tx", "keyIdx <= t", "keyIdx < t"},
		{server, "main.tx", "variance + delta * delta", "variance - delta * delta"},
		{server, "hostmath.tx", "input[inputBase + k]", "input[inputBase + k + 1]"},
		{server, "main.tx", "ln_eps scale 1", "ln_eps nonnegative 1"},
		{server, "main.tx", "softmaxK, heads *n", "softmaxK, heads *n * n"},
		{server, "main.tx", "gpu.sync()", ""},
		{server, "main.tx", "tokens[shift + 1]", "tokens[shift + 2]"},
		{server, "main.tx", "n >= 1 && n <= 128", "n >= 0 && n <= 128"},
		{server, "main.tx", "gpu.workspaceFloat(\"scores\", 65536)", "gpu.workspaceFloat(\"scores\", 65535)"},
		{server, "main.tx", "gpu.borrowFloat(\"k\")", "gpu.borrowFloat(\"q\")"},
		{tiny, "main.tx", "i < 108", "i <= 108"},
		{tiny, "main.tx", "invariant n >= 1 && n <= 128", "invariant n >= 0 && n <= 128"},
		{digits, "main.tx", "gamma nonnegative", "gamma float"},
		{digits, "main.tx", "dist + d * d", "dist - d * d"},
		{digits, "main.tx", "34 64 55", "999 64 55"},
		{mnist, "main.tx", "b1 float 8,", "b1 float 9,"},
		{mnist, "main.tx", "weight[weightBase + k]", "weight[weightBase + k + 1]"},
		{mnist, "main.tx", "expectedLogits[r * classes + c]", "expectedLogits[r * classes + c + 1]"},
		{mnist, "bench.tx", "gpuLogits[0:rows *classes]", "gpuLogits[0:maxRows *classes]"},
		{mnist, "bench.tx", "rows <= 10000", "rows <= 10001"},
	} {
		t.Run(tc.dir+tc.file+"/"+tc.old, func(t *testing.T) {
			files := map[string]string{}
			entry := tc.file
			if entry == "hostmath.tx" {
				entry = "main.tx"
			}
			for _, name := range []string{entry, "hostmath.tx"} {
				if name == "hostmath.tx" && tc.dir != tiny && tc.dir != server {
					continue
				}
				data, err := os.ReadFile("../../" + tc.dir + name)
				if err != nil {
					t.Fatal(err)
				}
				files[name] = string(data)
			}
			if !strings.Contains(files[tc.file], tc.old) {
				t.Fatalf("missing %q", tc.old)
			}
			files[tc.file] = strings.Replace(files[tc.file], tc.old, tc.new, 1)
			loaded, err := modules.LoadWithSources(entry, files)
			if err != nil {
				t.Fatal(err)
			}
			info, err := types.Check(loaded.Program)
			if err != nil {
				t.Fatal(err)
			}
			program, err := ir.Build(loaded.Program, info)
			if err != nil {
				t.Fatal(err)
			}
			r := Check(program, DefaultLimit)
			if r.Passed() != (tc.old == "") {
				for _, f := range r.Results {
					if f.Status != "proven" {
						t.Log(f.Name, f.Reason)
					}
				}
				t.Fatalf("proof passed = %t", r.Passed())
			}
		})
	}
}
