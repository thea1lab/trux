package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestDeviceGeneration(t *testing.T) {
	const model = "../../examples/projects/tiny_transformer"
	raw, err := os.ReadFile(model + "/main.tx")
	if err != nil {
		t.Fatal(err)
	}
	result, err := compileFile(model+"/main.tx", compileOptions{})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	helper, err := os.ReadFile(model + "/hostmath.tx")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "hostmath.tx"), helper, 0600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ from, to, why string }{
		{"len(cpuText) <= 1152", "len(cpuText) <= 1151", "assertion may fail"},
		{"vocab[gpuTokens[i]]", "vocab[gpuTokens[i] + 1]", "unproved string bounds"},
		{"selectK, 1,", "selectK, 2,", "single greedy"},
		{"tokens[j] = tokens[j + 1]", "tokens[j] = tokens[j]", "cachedToken derivation"},
		{"dGenerated, n, vocabSize, step, 128", "dGenerated, n, vocabSize, n, 128", "invalid token output"},
		{"gpu.workspaceInt(\"generated\", 1024)", "gpu.workspaceInt(\"generated\", 1023)", "invalid token output"},
		{"generated[0:steps]", "generated[0:n]", "generated prefix"},
		{"start = 0", "start = 1", "invalid cache window update"},
		{"let rows int = n - start", "let rows int = n", "invalid cache window update"},
		{"layer * 128 * width", "layer * 127 * width", "invalid cache layer stride"},
		{"base + start *width", "base + n *width", "invalid cache suffix write"},
		{"key_cache\", 32768", "key_cache\", 32767", "invalid cache extent"},
		{"trace[step *vocabSize:", "trace[step:", "expected last logit row"},
		{"keyIdx <= t + (length - rows)", "keyIdx <= t", "cachedScores derivation"},
	} {
		p := filepath.Join(dir, "main.tx")
		if err := os.WriteFile(p, []byte(strings.Replace(string(raw), test.from, test.to, 1)), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := compileFile(p, compileOptions{}); err == nil || !strings.Contains(err.Error(), test.why) {
			t.Errorf("change %s: expected %s, got %v", test.from, test.why, err)
		}
	}
	t.Run("CUDA", func(t *testing.T) {
		requireNVCCAndCUDA(t)
		src, err := writeGeneratedFiles(dir, "generation", result)
		if err != nil {
			t.Fatal(err)
		}
		exe := filepath.Join(dir, "generation")
		if err := compileGenerated(src, exe, generatedCompileOptions{UsesCUDA: true}); err != nil {
			t.Fatal(err)
		}
		for _, test := range []struct{ prompt, steps string }{{"A", "1"}, {"JULIET", "10"}, {strings.Repeat("Ab", 63) + "A", "4"}} {
			cmd := exec.Command(exe)
			cmd.Dir = model
			cmd.Env = append(os.Environ(), "PROMPT="+test.prompt, "TOKENS="+test.steps)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			if !strings.Contains(string(out), "cached prefill microseconds ") || strings.Contains(string(out), "cached decode microseconds per token ") != (test.steps != "1") {
				t.Fatalf("wrong timing phases: %s", out)
			}
			_, text, ok := strings.Cut(string(out), "cpu text:\n")
			cpu, rest, gpuHeading := strings.Cut(text, "\ngpu text:\n")
			gpu, _, stats := strings.Cut(rest, "\ncached values checked ")
			steps, err := strconv.Atoi(test.steps)
			if err != nil || !ok || !gpuHeading || !stats || cpu != gpu || !strings.HasPrefix(cpu, test.prompt) || len(cpu) != len(test.prompt)+steps {
				t.Fatalf("unexpected decoded text: %s", out)
			}
			for _, want := range []string{"text mismatches 0", "cached values outside 1e-9 0", "inference transfers 1 up 1 down", "inference token mismatches 0", "gpu values outside 1e-9 0"} {
				if !strings.Contains(string(out), want+"\n") {
					t.Errorf("missing %s in %s", want, out)
				}
			}
		}
	})
}
