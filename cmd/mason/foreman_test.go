package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/packs/foreman/toolset/shell"
)

// install-toolsets reaches the shipped toolsets, and the installer main wires
// runs commands through the shell in the workspace root.
func TestForemanWiresTheToolsetsAndTheInstaller(t *testing.T) {
	w := newWorkspace(t, nil)
	cfg := "version: " + testws.Version + "\nproducts:\n  iot: ../iot\ntoolsets:\n  iot:\n    - toolset: nope\n      paths: [server]\n"
	if err := os.WriteFile(filepath.Join(w.Root, ".loremason", "config.yaml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := mason("install-toolsets")
	if code != 1 || !strings.Contains(errOut, "foreman ships no toolset named nope; it ships: go, javascript, markdown (listed by iot)") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
	in, ok := toolsetInstaller(&cli.Env{Stdout: io.Discard, Stderr: io.Discard}, "/w").(shell.Installer)
	if !ok || in.Dir != "/w" {
		t.Errorf("installer = %#v", in)
	}
	r, ok := commandRunner(&cli.Env{Stdout: io.Discard, Stderr: io.Discard}, "/w").(shell.Runner)
	if !ok || r.Dir != "/w" {
		t.Errorf("runner = %#v", r)
	}
}
