package main

import (
	"fmt"

	"github.com/spf13/cobra"
)

var (
	buildVerified      bool
	buildOutput        string
	buildExplainMemory bool
	buildExplainGPU    bool
	buildMemoryStats   bool
)

var buildCmd = &cobra.Command{
	Use:          "build [--verified] -o <output> <file.tx>",
	Short:        "Compile a trux program to an executable",
	Args:         cobra.ExactArgs(1),
	SilenceUsage: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		if !buildVerified {
			return fmt.Errorf("verification cannot be disabled")
		}
		if buildOutput == "" && !buildExplainMemory && !buildExplainGPU {
			return fmt.Errorf("build requires -o <output>")
		}
		return buildFileWithOptions(args[0], buildOutput, buildOptions{

			ExplainMemory: buildExplainMemory,
			ExplainGPU:    buildExplainGPU,
			MemoryStats:   buildMemoryStats,
			ExplainOut:    cmd.OutOrStdout(),
		})
	},
}

func init() {
	buildCmd.Flags().BoolVar(&buildVerified, "verified", true, "verification is mandatory")
	buildCmd.Flags().StringVarP(&buildOutput, "output", "o", "", "output executable path")
	buildCmd.Flags().BoolVar(&buildExplainMemory, "explain-memory", false, "print arena, copy, and loop-rewind decisions from IR analysis")
	buildCmd.Flags().BoolVar(&buildExplainGPU, "explain-gpu", false, "print GPU kernel independence proofs and runtime guard conditions")
	buildCmd.Flags().BoolVar(&buildMemoryStats, "memory-stats", false, "compile with runtime memory statistics reporting on exit")
	rootCmd.AddCommand(buildCmd)
}
