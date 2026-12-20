//go:build slow

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/slowtest"
)

// TestInstallPutsBothBinariesOnThePath installs every command into an empty
// folder, finds each by name on a PATH of only that folder, and checks they
// report the same version.
func TestInstallPutsBothBinariesOnThePath(t *testing.T) {
	goTool, err := slowtest.LookPath("go")
	if err != nil {
		t.Skip("no go")
	}
	bin := t.TempDir()
	install := slowtest.Command(goTool, "install", "./cmd/...")
	install.Dir = filepath.Join("..", "..")
	install.Env = append(os.Environ(), "GOBIN="+bin, "GOPROXY=off", "GOFLAGS=-buildvcs=false")
	if out, err := install.CombinedOutput(); err != nil {
		t.Fatalf("go install: %v\n%s\nmason's modules must be in the module cache: run `go mod download` first", err, out)
	}
	t.Setenv("PATH", bin)
	versions := map[string]string{}
	for _, name := range []string{"mason", "sparky"} {
		path, err := slowtest.LookPath(name)
		if err != nil {
			t.Fatalf("%s is not on the path: %v", name, err)
		}
		if filepath.Dir(path) != bin {
			t.Errorf("%s found at %s, want it in %s", name, path, bin)
		}
		out, err := slowtest.Command(path, "--version").Output()
		if err != nil {
			t.Fatalf("%s --version: %v", name, err)
		}
		got, ok := strings.CutPrefix(strings.TrimSpace(string(out)), name+" ")
		if !ok {
			t.Fatalf("%s --version printed %q", name, out)
		}
		versions[name] = got
	}
	if versions["mason"] != versions["sparky"] {
		t.Errorf("versions differ: %v", versions)
	}
}
