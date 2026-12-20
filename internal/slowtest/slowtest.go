//go:build slow

// Package slowtest holds the test helpers that run another program. Every file
// in it carries the slow build tag, so a test that uses a helper here without
// the tag fails to build in make test.
package slowtest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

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
