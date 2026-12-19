package main

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/claudioscheer/trux/internal/formatter"
	"github.com/claudioscheer/trux/internal/ir"
	"github.com/claudioscheer/trux/internal/modules"
	"github.com/claudioscheer/trux/internal/verify"
	"github.com/spf13/cobra"
)

func init() {
	var all, jsonOutput bool
	var proofFile string
	cmd := &cobra.Command{
		Use:   "verify <file.tx>",
		Short: "Prove function contracts without generating C",
		Long: `Prove every loaded function on typed Trux IR without generating C.
Each function needs a postcondition and main must be unconditional.

Verification checks formatting first. A counterexample, an inconclusive
proof or an empty target set fails the command.`,
		Example:      "  trux verify --certificate scores.json examples/projects/verified_scores/main.tx\n  trux verify --all --json examples/projects/verified_scores/main.tx",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !all {
				return fmt.Errorf("whole-program verification cannot be disabled")
			}
			path := args[0]
			loaded, err := modules.Load(path)
			if err != nil {
				return formatSourceError(path, "", nil, err)
			}
			program, err := frontend(path, loaded, nil, true)
			if err != nil {
				return err
			}
			if err := prove(program, jsonOutput, cmd.OutOrStdout()); err != nil {
				return err
			}
			if proofFile != "" {
				return writeCertificate(proofFile, loaded, program)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&proofFile, "certificate", "", "create a new scalar proof certificate file")
	cmd.Flags().BoolVar(&all, "all", true, "require a proven postcondition for every loaded function")
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "write the verification report as JSON")
	rootCmd.AddCommand(cmd)
}

func checkFormatting(loaded *modules.Result) error {
	for _, path := range slices.Sorted(maps.Keys(loaded.Sources)) {
		src := loaded.Sources[path]
		formatted, err := formatter.FormatParsed(path, src, loaded.Program)
		if err != nil {
			return err
		}
		if formatted != src {
			return formatDifference(path, src, formatted)
		}
	}
	return nil
}

func prove(program *ir.Program, jsonOutput bool, out io.Writer) error {
	if out == nil {
		out = io.Discard
	}
	report := verify.Check(program, verify.DefaultLimit)
	if jsonOutput {
		if err := json.NewEncoder(out).Encode(report); err != nil {
			return err
		}
	} else {
		roots := make([]string, len(report.Roots))
		for i, name := range report.Roots {
			roots[i] = sourceName(name)
		}
		fmt.Fprintf(out, "%d checked, %d unchecked. Roots: %s\n", report.Checked, report.Unchecked, strings.Join(roots, ", "))
		for _, r := range report.Results {
			kind := "safety"
			if r.Functional {
				kind = "contract"
			}
			message := r.Status
			if r.Reason != "" {
				message += ": " + r.Reason
			}
			fmt.Fprintf(out, "%s:%d:%d: %s %s %s\n", r.Pos.File, r.Pos.Line, r.Pos.Column, sourceName(r.Name), kind, message)
		}
	}
	if len(report.Roots) == 0 {
		return fmt.Errorf("no verification targets")
	}
	if !report.Passed() {
		return fmt.Errorf("verification failed")
	}
	return nil
}

// Keep unique internal names in JSON. Text diagnostics include the source path.
func sourceName(name string) string {
	for _, prefix := range []string{"__trux_inst_", "__trux_mod_"} {
		if rest, ok := strings.CutPrefix(name, prefix); ok {
			if _, original, ok := strings.Cut(rest, "_"); ok {
				name = original
			}
		}
	}
	if rest, ok := strings.CutPrefix(name, "__trux_method_"); ok {
		size, body, _ := strings.Cut(rest, "_")
		if n, err := strconv.Atoi(size); err == nil && n > 0 && n < len(body) {
			return body[:n] + "." + body[n+1:]
		}
	}
	return name
}
