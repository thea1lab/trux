package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/claudioscheer/trux/internal/certificate"
	codegenc "github.com/claudioscheer/trux/internal/codegen/c"
	"github.com/claudioscheer/trux/internal/ir"
	"github.com/claudioscheer/trux/internal/modules"
	runtimec "github.com/claudioscheer/trux/internal/runtime/c"
	"github.com/spf13/cobra"
)

func snapshot(loaded *modules.Result) string {
	h := sha256.New()
	for _, path := range slices.Sorted(maps.Keys(loaded.Sources)) {
		rel, err := filepath.Rel(filepath.Dir(loaded.EntryPath), path)
		if err != nil {
			rel = path
		}
		src := loaded.Sources[path]
		fmt.Fprintf(h, "%t:%d:%s:%d:", path == loaded.EntryPath, len(rel), rel, len(src))
		io.WriteString(h, src)
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func writeCertificate(path string, loaded *modules.Result, p *ir.Program) error {
	proof, err := certificate.Generate(p, snapshot(loaded))
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(proof, "", "  ")
	if err != nil {
		return err
	}
	// Exclusive creation prevents replacing a source file or an earlier proof.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	_, err = f.Write(append(data, '\n'))
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(path)
	}
	return err
}

func init() {
	var native bool
	cmd := &cobra.Command{
		Use:   "check-proof <file.tx> <certificate.json>",
		Short: "Check a source-bound scalar proof with a separate interpreter",
		Args:  cobra.ExactArgs(2), SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			loaded, err := modules.Load(args[0])
			if err != nil {
				return err
			}
			p, err := frontend(args[0], loaded, nil, true)
			if err != nil {
				return err
			}
			file, err := os.Open(args[1])
			if err != nil {
				return err
			}
			defer file.Close()
			const maxSize = 16 << 20
			data, err := io.ReadAll(io.LimitReader(file, maxSize+1))
			if err != nil {
				return err
			}
			if len(data) > maxSize {
				return fmt.Errorf("certificate too large")
			}
			var proof certificate.Proof
			decoder := json.NewDecoder(bytes.NewReader(data))
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&proof); err != nil {
				return err
			}
			if decoder.Decode(new(any)) != io.EOF {
				return fmt.Errorf("trailing certificate data")
			}
			result, err := certificate.Check(p, snapshot(loaded), proof)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Certificate checked for %d functions. main returns %d.\n", len(p.Functions), result)
			if native {
				// All code generation must also pass the standard verifier.
				if err := prove(p, false, io.Discard); err != nil {
					return err
				}
				return compareNative(cmd.OutOrStdout(), p, proof)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&native, "native", false, "compile and run C11 comparisons at -O0 and -O2")
	rootCmd.AddCommand(cmd)
}

func cInteger(x int64) string {
	if x == math.MinInt64 {
		return "INT64_MIN"
	}
	return strconv.FormatInt(x, 10) + "LL"
}

// Compare real C functions with certified results at both ends and
// the midpoint of each admissible interval. This is differential testing,
// not a proof of the C backend, runtime, or native toolchain.
func compareNative(out io.Writer, p *ir.Program, proof certificate.Proof) error {
	generated, err := codegenc.GenerateWithOptions(p, codegenc.Options{})
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "trux-compare-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	var src strings.Builder
	src.WriteString("#define main trux_original_main\n" + generated + "\n#undef main\nint main(void){\nrt_arena a; rt_arena_init(&a); rt_context ctx={&a,NULL,0,0};\n")
	count := 0
	for _, f := range p.Functions {
		for _, row := range proof.Functions[f.Name] {
			if row.Kind == "excluded" {
				continue
			}
			mid := (row.Low & row.High) + ((row.Low ^ row.High) >> 1)
			for _, x := range slices.Compact([]int64{row.Low, mid, row.High}) {
				want := row.Constant
				if row.Kind == "identity" {
					want = x
				}
				arg := ""
				if len(f.Params) > 0 {
					arg = ", " + cInteger(x)
				}
				fmt.Fprintf(&src, "if (trux_f_%d_%s(&ctx,&a%s)!=%s) {fprintf(stderr,\"mismatch in %s at %d\\n\");return 1;}\n", len(f.Name), f.Name, arg, cInteger(want), f.Name, x)
				count++
			}
		}
	}
	src.WriteString("rt_context_free_chunks(&ctx); rt_arena_deinit(&a); return 0;}\n")
	path, err := writeGeneratedFiles(dir, "compare", &compileResult{CSource: src.String(), RuntimeHeaderName: runtimec.HeaderName, RuntimeHeader: runtimec.Source})
	if err != nil {
		return err
	}
	for _, debug := range []bool{true, false} {
		bin := filepath.Join(dir, "check")
		if err := compileGenerated(path, bin, generatedCompileOptions{Debug: debug}); err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		output, err := exec.CommandContext(ctx, bin).CombinedOutput()
		cancel()
		if err != nil {
			return fmt.Errorf("native comparison failed: %w: %s", err, output)
		}
	}
	fmt.Fprintf(out, "%d native cases passed at both -O0 and -O2.\n", count)
	return nil
}
