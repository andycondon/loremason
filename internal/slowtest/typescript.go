//go:build slow

package slowtest

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const typeScriptVersion = "6.0.3"

// TypeScript puts TypeScript 6.0.3's tsc first on the PATH for the rest of the
// test. It uses the one on the PATH when that is this version. Otherwise it
// installs it with npm into a folder of the test's own, so it needs the
// network. The javascript toolset's javascript.yaml, tsread.Read's message and
// .github/workflows/docs.yml pin the same version: change all four together.
func TypeScript(t *testing.T) {
	t.Helper()
	out, err := exec.Command("tsc", "--version").Output()
	if err == nil && strings.TrimSpace(string(out)) == "Version "+typeScriptVersion {
		if path, err := exec.LookPath("tsc"); err == nil {
			first(t, filepath.Dir(path))
			return
		}
	}
	dir := t.TempDir()
	npmInstall(t, dir, "typescript@"+typeScriptVersion)
	first(t, filepath.Join(dir, "node_modules", ".bin"))
}
