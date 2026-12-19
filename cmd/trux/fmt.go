package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/claudioscheer/trux/internal/formatter"
	"github.com/spf13/cobra"
)

var fmtRecursive, fmtCheck bool

var fmtCmd = &cobra.Command{
	Use:          "fmt [--check] [-r] [file.tx]",
	Short:        "Format trux source files",
	Args:         cobra.MaximumNArgs(1),
	SilenceUsage: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		if fmtRecursive {
			root := "."
			if len(args) == 1 {
				root = args[0]
			}
			return formatRecursive(root)
		}

		if len(args) != 1 {
			return fmt.Errorf("fmt requires a file unless -r is set")
		}

		return formatPath(args[0])
	},
}

func init() {
	fmtCmd.Flags().BoolVarP(&fmtRecursive, "recursive", "r", false, "format .tx files recursively")
	fmtCmd.Flags().BoolVar(&fmtCheck, "check", false, "report formatting differences without editing files")
	rootCmd.AddCommand(fmtCmd)
}

func formatPath(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	if info.IsDir() {
		return fmt.Errorf("read %s: is a directory", path)
	}
	if filepath.Ext(path) != ".tx" {
		return fmt.Errorf("fmt expects a .tx file, got %s", path)
	}

	src, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}

	formatted, err := formatter.Format(path, string(src))
	if err != nil {
		return formatSourceError(path, string(src), nil, err)
	}
	if formatted == string(src) {
		return nil
	}

	if fmtCheck {
		return formatDifference(path, string(src), formatted)
	}
	if err := os.WriteFile(path, []byte(formatted), info.Mode().Perm()); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}

	return nil
}

func formatRecursive(root string) error {
	info, err := os.Stat(root)
	if err != nil {
		return fmt.Errorf("read %s: %w", root, err)
	}
	if !info.IsDir() {
		return formatPath(root)
	}

	return filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			switch entry.Name() {
			case ".git", "node_modules":
				return filepath.SkipDir
			default:
				return nil
			}
		}
		if filepath.Ext(path) != ".tx" {
			return nil
		}
		return formatPath(path)
	})
}

func formatDifference(path, src, formatted string) error {
	i := 0
	for i < len(src) && i < len(formatted) && src[i] == formatted[i] {
		i++
	}
	return fmt.Errorf("%s:%d: formatting required, run trux fmt %q", path, 1+strings.Count(src[:i], "\n"), path)
}
