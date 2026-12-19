package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestGPUPrecision compares the same example kernels at both widths. Tensor
// contracts currently require float64, so these are backend fixtures only.
// Always type-check the generated programs, even without a CUDA device.
func TestGPUPrecision(t *testing.T) {
	const root = "../../"
	model := root + "examples/projects/tiny_transformer"
	read := func(name string) string {
		data, err := os.ReadFile(root + name)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	template := func(name string) string { return read("benchmarks/precision/" + name + ".tx.in") }
	runs := os.Getenv("TRUX_PRECISION_RUNS")
	runGPU := runs != ""
	if runs == "" {
		runs = "1"
	} else if n, err := strconv.Atoi(runs); err != nil || n < 1 || strconv.Itoa(n) != runs {
		t.Fatal("TRUX_PRECISION_RUNS must be a positive integer")
	}
	for _, name := range []string{"cnn", "transformer"} {
		var parts map[string]string
		if name == "cnn" {
			parts = precisionCNN(read("examples/performance_cnn.tx"))
		} else {
			parts = precisionTransformer(read("examples/projects/tiny_transformer/main.tx"))
		}
		for _, width := range []string{"float64", "float32"} {
			t.Run(name+"/"+width, func(t *testing.T) {
				src := template("common") + template(name)
				for key, part := range parts {
					src = strings.ReplaceAll(src, "@"+key+"@", part)
				}
				if width == "float64" {
					src = strings.NewReplacer("@CNN_LIMIT@", "0.0", "@LOGIT_LIMIT@", "0.000000001").Replace(src)
				} else {
					src = strings.NewReplacer("@CNN_LIMIT@", "0.00001", "@LOGIT_LIMIT@", "0.0001").Replace(src)
				}
				src = strings.NewReplacer("REAL", width, "@RUNS@", runs).Replace(src)
				exe := filepath.Join(t.TempDir(), "bench")
				path := exe + ".tx"
				if err := os.WriteFile(path, []byte(src), 0600); err != nil {
					t.Fatal(err)
				}
				if !runGPU {
					if _, err := compileFile(path, compileOptions{fixture: backendTestCase{}}); err != nil {
						t.Fatal(err)
					}
					return
				}
				runPrecisionFixture(t, path, exe, model, runs, name)
			})
		}
	}
}

func runPrecisionFixture(t *testing.T, path, exe, model, runs, name string) {
	t.Helper()
	if err := buildBackendFixture(path, exe); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe)
	cmd.Dir = model
	out, err := cmd.CombinedOutput()
	t.Logf("\n%s", out)
	if err != nil {
		t.Fatal(err)
	}
	var times []int64
	for _, line := range strings.Split(string(out), "\n") {
		if raw, ok := strings.CutPrefix(line, "nanos "); ok {
			ns, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || ns <= 0 {
				t.Fatalf("invalid timing %q", line)
			}
			times = append(times, ns)
		}
	}
	if strconv.Itoa(len(times)) != runs {
		t.Fatalf("expected %s samples, got %d", runs, len(times))
	}
	slices.Sort(times)
	ns := (float64(times[(len(times)-1)/2]) + float64(times[len(times)/2])) / 2
	if name == "cnn" {
		t.Logf("median %.3f ms, %.2f images/s", ns/1e6, 1e9/ns)
	} else {
		t.Logf("median %.3f ms, %.2f tokens/s", ns/1e6, 108e9/ns)
	}
}

func precisionSection(source, start, end string) string {
	_, rest, ok := strings.Cut(source, start)
	body, _, found := strings.Cut(rest, end)
	if !ok || !found {
		panic(fmt.Sprintf("example changed: missing section %q to %q", start, end))
	}
	return start + body
}

func precisionTypes(s string) string {
	return regexp.MustCompile(`\bfloat\b`).ReplaceAllString(s, "REAL")
}

func precisionKernels(source, end string) string {
	kernels := precisionSection(source, "kernel func", end)
	return precisionTypes(regexp.MustCompile(`(?m)^  ensures .*\n`).ReplaceAllString(kernels, ""))
}

func precisionCNN(s string) map[string]string {
	return map[string]string{
		"KERNELS":   precisionKernels(s, "// conv3Cpu"),
		"REFERENCE": precisionSection(s, "func conv3Cpu", "func printSeconds") + precisionSection(s, "func fillFloat", "func main"),
		"INPUTS":    precisionSection(s, "  let width int", "  let gpuOut") + precisionSection(s, "  fillFloat(image", "  let cpuStart"),
		"CPU":       precisionSection(s, "  conv3Cpu(image", "  let cpuEnd"),
		"UPLOAD":    strings.ReplaceAll(precisionTypes(precisionSection(s, "  let dImage", "  gpu.launch1d")), "gpu.from(", "upload("),
		"LAUNCH":    precisionSection(s, "  gpu.launch1d", "  let gpuEnd"),
	}
}

func precisionTransformer(s string) map[string]string {
	forward := precisionSection(s, "func forwardGpu", "kernel func selectK")
	launch := precisionSection(forward, "  gpu.copyToDevice", "  return 0")
	setup := precisionSection(forward, "  let width", "  let dTokens")
	setup = regexp.MustCompile(`gpu\.scalar\("[^"]+"\)`).ReplaceAllString(setup, "REAL($0)")
	// Use resident buffers at both widths. The example's named workspaces
	// and mounted device weights have a fixed 64-bit element type.
	weights := map[string]bool{}
	for _, match := range regexp.MustCompile(`gpu\.floats\("(\w+)"\)`).FindAllStringSubmatch(launch, -1) {
		if weights[match[1]] {
			continue
		}
		weights[match[1]] = true
		setup += fmt.Sprintf("  let w_%s gpu.Buffer[REAL] = upload(gpu.hostFloats(%q))\n", match[1], match[1])
		launch = strings.ReplaceAll(launch, match[0], "w_"+match[1])
	}
	sizes := map[string]string{}
	for _, match := range regexp.MustCompile(`gpu\.workspaceFloat\("(\w+)", (\d+)\)`).FindAllStringSubmatch(s, -1) {
		sizes[match[1]] = match[2]
	}
	for _, match := range regexp.MustCompile(`let (\w+) gpu\.Buffer\[float\] = gpu\.borrowFloat\("(\w+)"\)`).FindAllStringSubmatch(forward, -1) {
		setup += fmt.Sprintf("  let %s gpu.Buffer[REAL] = gpu.alloc(%s)\n", match[1], sizes[match[2]])
	}
	return map[string]string{
		"KERNELS": precisionKernels(s, "func forwardCpu"),
		"MOUNT":   precisionSection(s, "  if !gpu.tryMount", "  gpu.workspaceInt"),
		"SETUP":   precisionTypes(setup),
		"LAUNCH":  launch,
	}
}
