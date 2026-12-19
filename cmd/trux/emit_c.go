package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

var emitCOutDir string
var emitSeparate bool

var emitCCmd = &cobra.Command{
	Use:          "emit-c <file.tx>",
	Short:        "Emit generated C or CUDA source for a trux program",
	Args:         cobra.ExactArgs(1),
	SilenceUsage: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		result, err := compileFile(args[0], compileOptions{})
		if err != nil {
			return err
		}
		stem := strings.TrimSuffix(filepath.Base(args[0]), filepath.Ext(args[0]))
		outDir := emitCOutDir
		if outDir == "" {
			outDir = filepath.Join("out", stem)
		}
		if emitSeparate {
			if result.Partitions == nil || len(result.Partitions.Sources) < 2 {
				return fmt.Errorf("--separate requires a multi-package host program with a shared C runtime")
			}
			if err := writeGeneratedHeaders(outDir, result); err != nil {
				return err
			}
			paths, err := writePackages(outDir, stem, result.Partitions)
			if err != nil {
				return err
			}
			for _, path := range paths {
				fmt.Fprintln(cmd.OutOrStdout(), path)
			}
		} else {
			sourcePath, err := writeGeneratedFiles(outDir, stem, result)
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), sourcePath)
		}
		headers := result.RuntimeHeaders
		if len(headers) == 0 && result.RuntimeHeaderName != "" {
			headers = []runtimeHeader{{Name: result.RuntimeHeaderName, Source: result.RuntimeHeader}}
		}
		for _, header := range headers {
			if header.Name != "" {
				fmt.Fprintln(cmd.OutOrStdout(), filepath.Join(outDir, header.Name))
			}
		}
		return nil
	},
}

func init() {
	emitCCmd.Flags().BoolVar(&emitSeparate, "separate", false, "emit one C file per host package and a shared header")
	emitCCmd.Flags().StringVar(&emitCOutDir, "out-dir", "", "directory for generated source and runtime header")
	rootCmd.AddCommand(emitCCmd)
}
