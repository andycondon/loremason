//go:build slow

// Package slowtest holds every test helper that runs another program. Every
// file in it carries the slow build tag, and depguard refuses os/exec in test
// files outside it, so a test that uses a helper here without the tag fails to
// build in make test.
package slowtest

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Command is exec.Command: a command for the named program.
func Command(name string, args ...string) *exec.Cmd { return exec.Command(name, args...) }

// LookPath is exec.LookPath: the path of the named program on the PATH.
func LookPath(name string) (string, error) { return exec.LookPath(name) }

// IsNotFound reports whether err says a program wasn't found on the PATH.
func IsNotFound(err error) bool { return errors.Is(err, exec.ErrNotFound) }

// ExitCode is the exit code of the program err reports, and whether err wraps
// an exit failure at all.
func ExitCode(err error) (int, bool) {
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return 0, false
	}
	return exit.ExitCode(), true
}

// FakeProgram puts a program called name, a shell script with the given body,
// first on the PATH for the rest of the test.
func FakeProgram(t *testing.T, name, body string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// GoDeps lists the packages the package in the test's working folder depends
// on, itself included.
func GoDeps(t *testing.T) []string {
	t.Helper()
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	return strings.Fields(string(out))
}
