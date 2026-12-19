package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/claudioscheer/trux/internal/modules"
	"github.com/claudioscheer/trux/internal/parser"
	"github.com/claudioscheer/trux/internal/token"
	semtypes "github.com/claudioscheer/trux/internal/types"
	"github.com/spf13/cobra"
)

var (
	runDebug         bool
	runExplainMemory bool
	runExplainGPU    bool
	runMemoryStats   bool
)

var runCmd = &cobra.Command{
	Use:          "run <file.tx> [-- args...]",
	Short:        "Compile and run a trux program",
	Long:         "Compile the given .tx file to C, invoke the C compiler, execute the resulting binary, and print its output.",
	Args:         cobra.MinimumNArgs(1),
	SilenceUsage: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runFileWithOptions(cmd.OutOrStdout(), args[0], runOptions{
			Debug:         runDebug,
			ExplainMemory: runExplainMemory,
			ExplainGPU:    runExplainGPU,
			MemoryStats:   runMemoryStats,
			ErrOut:        cmd.ErrOrStderr(),
			Stdin:         cmd.InOrStdin(),
			Args:          args[1:],
		})
	},
}

func init() {
	runCmd.Flags().BoolVar(&runDebug, "debug", false, "write per-phase compiler output to tmp/trux-debug")
	runCmd.Flags().BoolVar(&runExplainMemory, "explain-memory", false, "print arena, copy, and loop-rewind decisions to stderr")
	runCmd.Flags().BoolVar(&runExplainGPU, "explain-gpu", false, "print GPU kernel independence proofs and runtime guard conditions to stderr")
	runCmd.Flags().BoolVar(&runMemoryStats, "memory-stats", false, "print runtime arena allocation, peak, pool, and copy statistics to stderr on exit")
	rootCmd.AddCommand(runCmd)
}

type runOptions struct {
	fixture       backendFixture
	Debug         bool
	ExplainMemory bool
	ExplainGPU    bool
	MemoryStats   bool
	ErrOut        io.Writer
	Stdin         io.Reader
	Args          []string
}

func runFile(out io.Writer, path string) error {
	return runFileWithOptions(out, path, runOptions{})
}

func runFileWithOptions(out io.Writer, path string, opts runOptions) error {
	explainOut := opts.ErrOut
	if explainOut == nil {
		explainOut = os.Stderr
	}
	result, err := compileFile(path, compileOptions{
		fixture: opts.fixture, Debug: opts.Debug,
		DebugOut:      out,
		ExplainMemory: opts.ExplainMemory,
		ExplainGPU:    opts.ExplainGPU,
		MemoryStats:   opts.MemoryStats,
		ExplainOut:    explainOut,
	})
	if err != nil {
		return err
	}

	return runCompiledResultWithArgs(out, opts.ErrOut, opts.Stdin, result, opts.Args)
}

func runCompiledResult(out io.Writer, in io.Reader, result *compileResult) error {
	return runCompiledResultWithArgs(out, nil, in, result, nil)
}

func runCompiledResultWithErr(out io.Writer, errOut io.Writer, in io.Reader, result *compileResult) error {
	return runCompiledResultWithArgs(out, errOut, in, result, nil)
}

func runCompiledResultWithArgs(out io.Writer, errOut io.Writer, in io.Reader, result *compileResult, progArgs []string) error {
	tmpDir, err := os.MkdirTemp("", "trux-run-*")
	if err != nil {
		return fmt.Errorf("create run temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	cPath, err := writeGeneratedFiles(tmpDir, "main", result)
	if err != nil {
		return err
	}
	executablePath := filepath.Join(tmpDir, "main")
	if err := compileGenerated(cPath, executablePath, generatedCompileOptions{
		Partitions:  result.Partitions,
		UsesCUDA:    result.UsesCUDA,
		UsesHTTP:    result.UsesHTTP,
		UsesSQLite:  result.UsesSQLite,
		UsesJSON:    result.UsesJSON,
		UsesJWT:     result.UsesJWT,
		Debug:       result.Debug,
		MemoryStats: result.MemoryStats,
	}); err != nil {
		return err
	}

	return runExecutableWithArgs(out, errOut, in, executablePath, progArgs)
}

func formatSourceError(path string, src string, sources map[string]string, err error) error {
	var moduleErr *modules.Error
	if errors.As(err, &moduleErr) {
		return formatErrorAt(moduleErr.File, moduleErr.Source, moduleErr.Pos, moduleErr.Msg)
	}

	var parseErr *parser.ParseError
	if !errors.As(err, &parseErr) {
		var typeErr *semtypes.Error
		if !errors.As(err, &typeErr) {
			return err
		}

		errorPath, errorSource := sourceForPosition(path, src, sources, typeErr.Pos)
		return formatErrorAt(errorPath, errorSource, typeErr.Pos, typeErr.Msg)
	}

	errorPath, errorSource := sourceForPosition(path, src, sources, parseErr.Pos)
	return formatErrorAt(errorPath, errorSource, parseErr.Pos, parseErr.Msg)
}

func sourceForPosition(path string, src string, sources map[string]string, pos token.Position) (string, string) {
	if pos.File == "" {
		return path, src
	}
	if sources != nil {
		if source, ok := sources[pos.File]; ok {
			return pos.File, source
		}
	}

	return pos.File, src
}

func formatErrorAt(path string, src string, pos token.Position, msg string) error {
	return fmt.Errorf("%s:%d:%d: %s\n%s",
		path,
		pos.Line,
		pos.Column,
		msg,
		sourceContext(src, pos.Line, pos.Column, 2),
	)
}

func sourceContext(src string, lineNumber int, column int, radius int) string {
	if lineNumber < 1 {
		return ""
	}

	lines := strings.Split(src, "\n")
	if lineNumber > len(lines) {
		return ""
	}

	start := lineNumber - radius
	if start < 1 {
		start = 1
	}

	end := lineNumber + radius
	if end > len(lines) {
		end = len(lines)
	}

	width := len(strconv.Itoa(end))
	caretColumn := column
	if caretColumn < 1 {
		caretColumn = 1
	}

	var out bytes.Buffer
	for line := start; line <= end; line++ {
		fmt.Fprintf(&out, "%*d | %s\n", width, line, lines[line-1])
		if line == lineNumber {
			fmt.Fprintf(&out, "%s | %s^\n",
				strings.Repeat(" ", width),
				strings.Repeat(" ", caretColumn-1),
			)
		}
	}

	return strings.TrimRight(out.String(), "\n")
}
