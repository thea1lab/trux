package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/modules"
	"github.com/claudioscheer/trux/internal/token"
	"github.com/spf13/cobra"
)

var (
	testFailFast   bool
	testBench      bool
	testBenchOnly  bool
	testBenchTime  int64
	testBenchIters int64
)

const (
	testColorGreen = "\033[32m"
	testColorRed   = "\033[31m"
	testColorReset = "\033[0m"
)

var testCmd = &cobra.Command{
	Use:          "test [file.test.tx]",
	Short:        "Run trux unit tests and benchmarks",
	Args:         cobra.MaximumNArgs(1),
	SilenceUsage: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		root := "."
		if len(args) == 1 {
			root = args[0]
		}
		return runTests(cmd.OutOrStdout(), root, testOptions{
			FailFast:    testFailFast,
			Bench:       testBench || testBenchOnly,
			BenchOnly:   testBenchOnly,
			BenchTimeMs: testBenchTime,
			BenchIters:  testBenchIters,
		})
	},
}

func init() {
	testCmd.Flags().BoolVar(&testFailFast, "fail-fast", false, "stop after the first failing test")
	testCmd.Flags().BoolVar(&testBench, "bench", false, "also run bench* benchmark functions")
	testCmd.Flags().BoolVar(&testBenchOnly, "bench-only", false, "run only bench* benchmark functions")
	testCmd.Flags().Int64Var(&testBenchTime, "bench-time", 100, "minimum duration in milliseconds per benchmark")
	testCmd.Flags().Int64Var(&testBenchIters, "bench-iters", 0, "fixed iteration count per benchmark (0 = adaptive)")
	rootCmd.AddCommand(testCmd)
}

type testOptions struct {
	fixture     backendFixture
	FailFast    bool
	Bench       bool
	BenchOnly   bool
	BenchTimeMs int64
	BenchIters  int64
}

type benchResult struct {
	Test      testCase
	Passed    bool
	Iters     int64
	ElapsedNs int64
	Output    string
	Err       error
}

type testCase struct {
	Path         string
	Name         string
	InternalName string
}

type testResult struct {
	Test   testCase
	Passed bool
	Output string
	Err    error
}

type failedTestDetails struct {
	Path   string
	Name   string
	Output string
	Err    error
}

func runTests(out io.Writer, root string, opts testOptions) error {
	files, err := testFiles(root)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		_, err := fmt.Fprintln(out, "no tests found")
		return err
	}

	passed := 0
	failed := 0
	benchesRun := 0
	var failures []failedTestDetails
	for _, path := range files {
		tests, benches, err := loadTestAndBenchCases(path, opts.Bench || opts.BenchOnly)
		if err != nil {
			failed++
			printFileFailureLine(out, path)
			failures = append(failures, failedTestDetails{Path: path, Err: err})
			if opts.FailFast {
				printTestSummary(out, passed, failed)
				printFailureDetails(out, failures)
				return errors.New(colorRed(fmt.Sprintf("%d test(s) failed", failed)))
			}
			continue
		}

		if !opts.BenchOnly {
			for _, tc := range tests {
				result := runSingleTest(tc, opts.fixture)
				if result.Passed {
					passed++
					fmt.Fprintln(out, colorGreen(fmt.Sprintf("PASS %s %s", result.Test.Path, result.Test.Name)))
					continue
				}

				failed++
				printTestFailureLine(out, result)
				failures = append(failures, failedTestDetails{
					Path:   result.Test.Path,
					Name:   result.Test.Name,
					Output: result.Output,
					Err:    result.Err,
				})
				if opts.FailFast {
					printTestSummary(out, passed, failed)
					printFailureDetails(out, failures)
					return errors.New(colorRed(fmt.Sprintf("%d test(s) failed", failed)))
				}
			}
		}

		if opts.Bench || opts.BenchOnly {
			for _, bc := range benches {
				res := runSingleBench(bc, opts)
				if res.Passed {
					benchesRun++
					nsPerOp := float64(res.ElapsedNs) / float64(max(res.Iters, 1))
					opsPerSec := 0.0
					if res.ElapsedNs > 0 {
						opsPerSec = float64(res.Iters) * 1e9 / float64(res.ElapsedNs)
					}
					fmt.Fprintf(out, "BENCH %s %s  %d iters  %.1f ns/op  %.0f ops/s\n", res.Test.Path, res.Test.Name, res.Iters, nsPerOp, opsPerSec)
					continue
				}

				failed++
				fmt.Fprintln(out, colorRed(fmt.Sprintf("FAIL %s %s", res.Test.Path, res.Test.Name)))
				failures = append(failures, failedTestDetails{
					Path:   res.Test.Path,
					Name:   res.Test.Name,
					Output: res.Output,
					Err:    res.Err,
				})
				if opts.FailFast {
					printTestSummary(out, passed, failed)
					printFailureDetails(out, failures)
					return errors.New(colorRed(fmt.Sprintf("%d test(s) failed", failed)))
				}
			}
		}
	}

	if opts.BenchOnly {
		if failed > 0 {
			printFailureDetails(out, failures)
			return errors.New(colorRed(fmt.Sprintf("%d benchmark(s) failed", failed)))
		}
		fmt.Fprintln(out, colorGreen(fmt.Sprintf("%d benchmark(s) completed", benchesRun)))
		return nil
	}
	printTestSummary(out, passed, failed)
	if failed > 0 {
		printFailureDetails(out, failures)
		return errors.New(colorRed(fmt.Sprintf("%d test(s) failed", failed)))
	}
	return nil
}

func testFiles(root string) ([]string, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", root, err)
	}
	if !info.IsDir() {
		if !isTestSource(root) {
			return nil, fmt.Errorf("test expects a .test.tx file, got %s", root)
		}
		return []string{root}, nil
	}

	var paths []string
	err = filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			switch entry.Name() {
			case ".git", "node_modules", "bin", "tmp":
				return filepath.SkipDir
			default:
				return nil
			}
		}
		if isTestSource(path) {
			paths = append(paths, path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	return paths, nil
}

func loadTestCases(path string) ([]testCase, error) {
	tests, _, err := loadTestAndBenchCases(path, false)
	return tests, err
}

func loadTestAndBenchCases(path string, allowBenchOnly bool) ([]testCase, []testCase, error) {
	loaded, err := modules.LoadTest(path)
	if err != nil {
		return nil, nil, formatSourceError(path, "", nil, err)
	}

	if err := rejectEntryMain(loaded); err != nil {
		return nil, nil, err
	}

	var tests []testCase
	var benches []testCase
	for _, fn := range loaded.Program.Functions {
		if !isEntryFunction(loaded, fn) {
			continue
		}
		name := displayTestName(fn.Name)
		if strings.HasPrefix(name, "test") {
			if err := validateTestFunction(path, fn, name); err != nil {
				return nil, nil, err
			}
			tests = append(tests, testCase{
				Path:         path,
				Name:         name,
				InternalName: fn.Name,
			})
			continue
		}
		if strings.HasPrefix(name, "bench") {
			if err := validateBenchFunction(path, fn, name); err != nil {
				return nil, nil, err
			}
			benches = append(benches, testCase{
				Path:         path,
				Name:         name,
				InternalName: fn.Name,
			})
		}
	}
	sort.Slice(tests, func(i, j int) bool {
		return tests[i].Name < tests[j].Name
	})
	sort.Slice(benches, func(i, j int) bool {
		return benches[i].Name < benches[j].Name
	})
	if len(tests) == 0 && (!allowBenchOnly || len(benches) == 0) {
		return nil, nil, fmt.Errorf("%s: no test functions found", path)
	}
	return tests, benches, nil
}

func runSingleBench(bc testCase, opts testOptions) benchResult {
	res := benchResult{Test: bc}
	compiled, err := compileBenchHarness(bc, opts)
	if err != nil {
		res.Err = err
		return res
	}
	var output bytes.Buffer
	err = runCompiledResult(&output, nil, compiled)
	res.Output = output.String()
	if err != nil {
		res.Err = err
		return res
	}
	for _, line := range strings.Split(strings.TrimSpace(res.Output), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 3 && fields[0] == "TRUX_BENCH" {
			iters, err1 := strconv.ParseInt(fields[1], 10, 64)
			elapsed, err2 := strconv.ParseInt(fields[2], 10, 64)
			if err1 == nil && err2 == nil {
				res.Iters = iters
				res.ElapsedNs = elapsed
				res.Passed = true
				return res
			}
		}
	}
	res.Err = fmt.Errorf("benchmark %s did not emit timing result", bc.Name)
	return res
}

func compileBenchHarness(bc testCase, opts testOptions) (*compileResult, error) {
	loaded, err := modules.LoadTest(bc.Path)
	if err != nil {
		return nil, formatSourceError(bc.Path, "", nil, err)
	}
	if err := rejectEntryMain(loaded); err != nil {
		return nil, err
	}
	found := false
	for _, fn := range loaded.Program.Functions {
		if !isEntryFunction(loaded, fn) {
			continue
		}
		name := displayTestName(fn.Name)
		if !strings.HasPrefix(name, "test") && !strings.HasPrefix(name, "bench") {
			continue
		}
		if strings.HasPrefix(name, "test") {
			if err := validateTestFunction(bc.Path, fn, name); err != nil {
				return nil, err
			}
		} else {
			if err := validateBenchFunction(bc.Path, fn, name); err != nil {
				return nil, err
			}
		}
		if fn.Name == bc.InternalName {
			found = true
		}
		fn.ReturnType = ast.IntType
		fn.Contracts = ast.TestPostcondition(fn.Pos)
		retVal := &ast.IntLiteral{Start: fn.Body.End, Value: "0"}
		fn.Body.Statements = append(fn.Body.Statements, &ast.ReturnStmt{
			Start:  fn.Body.End,
			Value:  retVal,
			Values: []ast.Expression{retVal},
		})
	}
	if !found {
		return nil, fmt.Errorf("%s: benchmark %s not found", bc.Path, bc.Name)
	}
	loaded.Program.Functions = append(loaded.Program.Functions, syntheticMain(bc.InternalName, token.Position{
		File:   loaded.EntryPath,
		Line:   1,
		Column: 1,
	}))
	return compileLoaded(bc.Path, loaded, compileOptions{
		fixture:        opts.fixture,
		BenchTarget:    bc.InternalName,
		BenchMinMillis: opts.BenchTimeMs,
		BenchIters:     opts.BenchIters,
	})
}

func runSingleTest(tc testCase, fixture backendFixture) testResult {
	result := testResult{Test: tc}
	compiled, err := compileTestHarness(tc, fixture)
	if err != nil {
		result.Err = err
		return result
	}

	var output bytes.Buffer
	err = runCompiledResult(&output, nil, compiled)
	result.Output = output.String()
	if err != nil {
		result.Err = err
		return result
	}

	result.Passed = true
	return result
}

func compileTestHarness(tc testCase, fixture backendFixture) (*compileResult, error) {
	loaded, err := modules.LoadTest(tc.Path)
	if err != nil {
		return nil, formatSourceError(tc.Path, "", nil, err)
	}
	if err := rejectEntryMain(loaded); err != nil {
		return nil, err
	}

	found := false
	for _, fn := range loaded.Program.Functions {
		if !isEntryFunction(loaded, fn) {
			continue
		}
		name := displayTestName(fn.Name)
		if !strings.HasPrefix(name, "test") && !strings.HasPrefix(name, "bench") {
			continue
		}
		if strings.HasPrefix(name, "test") {
			if err := validateTestFunction(tc.Path, fn, name); err != nil {
				return nil, err
			}
		} else {
			if err := validateBenchFunction(tc.Path, fn, name); err != nil {
				return nil, err
			}
		}
		if fn.Name == tc.InternalName {
			found = true
		}
		fn.ReturnType = ast.IntType
		fn.Contracts = ast.TestPostcondition(fn.Pos)
		retVal := &ast.IntLiteral{Start: fn.Body.End, Value: "0"}
		fn.Body.Statements = append(fn.Body.Statements, &ast.ReturnStmt{
			Start:  fn.Body.End,
			Value:  retVal,
			Values: []ast.Expression{retVal},
		})
	}
	if !found {
		return nil, fmt.Errorf("%s: test %s not found", tc.Path, tc.Name)
	}

	loaded.Program.Functions = append(loaded.Program.Functions, syntheticMain(tc.InternalName, token.Position{
		File:   loaded.EntryPath,
		Line:   1,
		Column: 1,
	}))
	return compileLoaded(tc.Path, loaded, compileOptions{fixture: fixture})
}

func syntheticMain(testName string, pos token.Position) *ast.FuncDecl {
	return &ast.FuncDecl{
		Contracts: ast.TestPostcondition(pos), Pos: pos,
		NamePos:    pos,
		Name:       "main",
		ReturnType: ast.IntType,
		Body: ast.Block{
			Start: pos,
			End:   pos,
			Statements: []ast.Statement{
				&ast.ExprStmt{Expr: &ast.CallExpr{Start: pos, Callee: testName}},
				&ast.ReturnStmt{Start: pos, Value: &ast.IntLiteral{Start: pos, Value: "0"}, Values: []ast.Expression{&ast.IntLiteral{Start: pos, Value: "0"}}},
			},
		},
	}
}

func validateTestFunction(path string, fn *ast.FuncDecl, name string) error {
	return validateHarnessFunction(path, fn, name, "test")
}

func validateBenchFunction(path string, fn *ast.FuncDecl, name string) error {
	return validateHarnessFunction(path, fn, name, "benchmark")
}

func validateHarnessFunction(path string, fn *ast.FuncDecl, name string, kind string) error {
	if fn.Device {
		return fmt.Errorf("%s:%d:%d: %s function %s must not be a device function", path, fn.NamePos.Line, fn.NamePos.Column, kind, name)
	}
	if fn.Kernel {
		return fmt.Errorf("%s:%d:%d: %s function %s must not be a kernel", path, fn.NamePos.Line, fn.NamePos.Column, kind, name)
	}
	if len(fn.Params) != 0 {
		return fmt.Errorf("%s:%d:%d: %s function %s must not have parameters", path, fn.NamePos.Line, fn.NamePos.Column, kind, name)
	}
	if fn.ReturnType != nil {
		return fmt.Errorf("%s:%d:%d: %s function %s must not declare a return type", path, fn.NamePos.Line, fn.NamePos.Column, kind, name)
	}
	if hasReturn(fn.Body.Statements) {
		return fmt.Errorf("%s:%d:%d: %s function %s must not return explicitly", path, fn.NamePos.Line, fn.NamePos.Column, kind, name)
	}
	return nil
}

func hasReturn(stmts []ast.Statement) bool {
	for _, stmt := range stmts {
		switch stmt := stmt.(type) {
		case *ast.ReturnStmt:
			return true
		case *ast.IfStmt:
			if hasReturn(stmt.Then.Statements) {
				return true
			}
			if stmt.Else != nil && hasReturn(stmt.Else.Statements) {
				return true
			}
		case *ast.ForStmt:
			if stmt.Init != nil && stmtHasReturn(stmt.Init) {
				return true
			}
			if stmt.Post != nil && stmtHasReturn(stmt.Post) {
				return true
			}
			if hasReturn(stmt.Body.Statements) {
				return true
			}
		}
	}
	return false
}

func stmtHasReturn(stmt ast.Statement) bool {
	switch stmt := stmt.(type) {
	case *ast.ReturnStmt:
		return true
	case *ast.IfStmt:
		return hasReturn(stmt.Then.Statements) || (stmt.Else != nil && hasReturn(stmt.Else.Statements))
	case *ast.ForStmt:
		return hasReturn(stmt.Body.Statements)
	default:
		return false
	}
}

func rejectEntryMain(loaded *modules.Result) error {
	for _, fn := range loaded.Program.Functions {
		if isEntryFunction(loaded, fn) && displayTestName(fn.Name) == "main" {
			return fmt.Errorf("%s:%d:%d: test file must not define main", loaded.EntryPath, fn.NamePos.Line, fn.NamePos.Column)
		}
	}
	return nil
}

func isEntryFunction(loaded *modules.Result, fn *ast.FuncDecl) bool {
	return filepath.Clean(fn.NamePos.File) == loaded.EntryPath
}

func displayTestName(name string) string {
	return strings.TrimPrefix(name, "__trux_mod_0_")
}

func isTestSource(path string) bool {
	return strings.HasSuffix(filepath.Base(path), ".test.tx")
}

func printFileFailureLine(out io.Writer, path string) {
	fmt.Fprintln(out, colorRed(fmt.Sprintf("FAIL %s", path)))
}

func printTestFailureLine(out io.Writer, result testResult) {
	fmt.Fprintln(out, colorRed(fmt.Sprintf("FAIL %s %s", result.Test.Path, result.Test.Name)))
}

func printFailureDetails(out io.Writer, failures []failedTestDetails) {
	if len(failures) == 0 {
		return
	}
	fmt.Fprintln(out, colorRed("failures:"))
	for _, failure := range failures {
		if failure.Name == "" {
			fmt.Fprintf(out, "\n%s\n", colorRed(fmt.Sprintf("FAIL %s", failure.Path)))
		} else {
			fmt.Fprintf(out, "\n%s\n", colorRed(fmt.Sprintf("FAIL %s %s", failure.Path, failure.Name)))
		}
		printTrace(out, failure)
		if strings.TrimSpace(failure.Output) != "" {
			fmt.Fprintf(out, "stdout:\n%s", failure.Output)
			if !strings.HasSuffix(failure.Output, "\n") {
				fmt.Fprintln(out)
			}
		}
		if failure.Err != nil {
			fmt.Fprintf(out, "%s\n%s\n", colorRed("error:"), cleanTestError(failure.Err))
		}
	}
}

func printTrace(out io.Writer, failure failedTestDetails) {
	fmt.Fprintln(out, "trace:")
	if failure.Name == "" {
		fmt.Fprintf(out, "  at %s\n", failure.Path)
		return
	}
	fmt.Fprintf(out, "  at %s (%s)\n", failure.Name, failure.Path)
	for _, line := range strings.Split(cleanTestError(failure.Err), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "at ") {
			fmt.Fprintf(out, "  %s\n", line)
		}
	}
}

func printTestSummary(out io.Writer, passed int, failed int) {
	line := fmt.Sprintf("%d passed, %d failed", passed, failed)
	if failed > 0 {
		fmt.Fprintln(out, colorRed(line))
		return
	}
	fmt.Fprintln(out, colorGreen(line))
}

func cleanTestError(err error) string {
	msg := strings.TrimSpace(err.Error())
	if strings.HasPrefix(msg, "execute ") {
		if _, rest, ok := strings.Cut(msg, "\n"); ok {
			trimmed := strings.TrimSpace(rest)
			if trimmed != "" {
				return trimmed
			}
		}
	}
	return msg
}

func colorGreen(text string) string {
	return testColorGreen + text + testColorReset
}

func colorRed(text string) string {
	return testColorRed + text + testColorReset
}
