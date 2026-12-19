package main

import "io"

// The native backend tests include runtime failures and language features
// whose contracts cannot yet be proven. CLI tests use the default options.
type backendTestCase struct{}

func (backendTestCase) backendTest() {}
func runBackendFixture(out io.Writer, path string) error {
	return runFileWithOptions(out, path, runOptions{fixture: backendTestCase{}})
}
func buildBackendFixture(path, output string) error {
	return buildFileWithOptions(path, output, buildOptions{fixture: backendTestCase{}})
}
