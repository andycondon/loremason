//go:build slow

package slowtest

import (
	"path/filepath"
	"testing"
)

// Rumdl puts rumdl 0.4.4 first on the PATH for the rest of the test, installed
// with npm into a folder of the test's own, so it needs the network. The
// markdown toolset's install command pins the same version: change both
// together.
func Rumdl(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	npmInstall(t, dir, "rumdl@0.4.4")
	rumdl := filepath.Join(dir, "node_modules", ".bin", "rumdl")
	FakeProgram(t, "rumdl", `exec "`+rumdl+`" "$@"`)
}
