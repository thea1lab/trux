package main

import (
	"fmt"
	"os"

	"github.com/claudioscheer/trux/internal/language"
	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:           "trux",
	Short:         "Trux is a Go-inspired language with built-in contract verification",
	Version:       language.Version,
	SilenceErrors: true,
	Long: `Trux requires a proof of every loaded function on typed IR before
generating C. Missing contracts and inconclusive proofs stop compilation.

Use "trux verify" to check a program, "trux build" to compile it, or
"trux check-proof" to validate a scalar proof certificate.

Read the guarantee at https://trux.thea1lab.com/docs/guide/contracts/`,
}

func execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
