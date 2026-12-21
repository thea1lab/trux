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

// TestGPUPrecision compares the same example kernels with three storage widths. Tensor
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
		for _, variant := range []struct{ name, scalar string }{
			{"float64", "float64"},
			{"float32", "float32"},
			{"mixed16", "float32"},
			{"float16", "float32"},
		} {
			t.Run(name+"/"+variant.name, func(t *testing.T) {
				src := template("common") + template(name)
				for key, part := range parts {
					src = strings.ReplaceAll(src, "@"+key+"@", part)
				}
				// Compare both experiments against the existing 32-bit gates.
				// Report misses without accepting them as new tolerances.
				experiment := variant.name != variant.scalar
				cnnLimit, logitLimit := "0.00001", "0.0001"
				if variant.name == "float64" {
					cnnLimit, logitLimit = "0.0", "0.000000001"
				}
				src = strings.NewReplacer("REAL", variant.scalar, "@RUNS@", runs,
					"@EXPERIMENT@", strconv.FormatBool(experiment),
					"@CNN_LIMIT@", cnnLimit, "@LOGIT_LIMIT@", logitLimit).Replace(src)
				exe := filepath.Join(t.TempDir(), "bench")
				path := exe + ".tx"
				if err := os.WriteFile(path, []byte(src), 0600); err != nil {
					t.Fatal(err)
				}
				result, err := compileFile(path, compileOptions{fixture: backendTestCase{}})
				if err != nil {
					t.Fatal(err)
				}
				if experiment {
					halfStorage(t, result, variant.name == "float16")
				}
				if runGPU {
					cu, err := writeGeneratedFiles(filepath.Dir(exe), "bench", result)
					if err != nil {
						t.Fatal(err)
					}
					if err := compileGenerated(cu, exe, generatedCompileOptions{UsesCUDA: true}); err != nil {
						t.Fatal(err)
					}
					runPrecisionFixture(t, exe, model, runs, name)
				}
			})
		}
	}
}

// Specialize only the generated test fixture. Host reference calculations
// and comparisons stay at their original precision.
func halfStorage(t *testing.T, result *compileResult, halfMath bool) {
	t.Helper()
	h := &result.RuntimeHeaders[0].Source
	for from, to := range map[string]string{
		"RT_DEFINE_COLLECTIONS(float32, float)":      "RT_DEFINE_COLLECTIONS(float32, bench_half)",
		"rt_gpu_buffer<float> rt_gpu_buffer_float32": "rt_gpu_buffer<bench_half> rt_gpu_buffer_float32",
		"rt_gpu_alloc<float>(count)":                 "rt_gpu_alloc<bench_half>(count)",
	} {
		if strings.Count(*h, from) != 1 {
			t.Fatalf("expected exactly one storage declaration %q", from)
		}
		*h = strings.Replace(*h, from, to, 1)
	}
	if !strings.Contains(result.CSource, "rt_gpu_view<float>") {
		t.Fatal("missing float32 kernel views")
	}
	// In mixed mode, round on store and widen on load.
	storage := `struct bench_half {
    __half data;
    __host__ __device__ bench_half() = default;
    __host__ __device__ bench_half(float v) : data(__float2half_rn(v)) {}
    __host__ __device__ operator float() const { return __half2float(data); }
};`
	src := strings.ReplaceAll(result.CSource, "rt_gpu_view<float>", "rt_gpu_view<bench_half>")
	if halfMath {
		storage = "using bench_half = __half;"
		kernels := regexp.MustCompile(`(?ms)^__global__ void [^;{]+(?:;|\{.*?^\})`)
		scalar := regexp.MustCompile(`\bfloat\b`)
		number := regexp.MustCompile(`\b[0-9]+\.[0-9]+f\b`)
		math := strings.NewReplacer("expf(", "hexp(", "sqrtf(", "hsqrt(")
		if count := strings.Count(src, "__global__ void "); count == 0 || len(kernels.FindAllStringIndex(src, -1)) != count {
			t.Fatal("unrecognized CUDA kernel layout")
		}
		src = kernels.ReplaceAllStringFunc(src, func(kernel string) string {
			kernel = scalar.ReplaceAllString(kernel, "bench_half")
			kernel = number.ReplaceAllString(kernel, "__float2half_rn($0)")
			return math.Replace(kernel)
		})
	}
	result.CSource = "#include <cuda_fp16.h>\n" + storage + `
static_assert(sizeof(bench_half) == 2, "expected binary16");
` + src
}

func runPrecisionFixture(t *testing.T, exe, model, runs, name string) {
	t.Helper()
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
	// Use resident buffers with three storage widths. The example's named workspaces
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
