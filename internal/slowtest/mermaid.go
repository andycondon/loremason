//go:build slow

package slowtest

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Mermaid puts mmdc, from Mermaid CLI 12.2.0, first on the PATH for the rest of
// the test, installed with npm into a folder of the test's own. npm brings
// puppeteer, which downloads a browser unless PUPPETEER_EXECUTABLE_PATH names
// one, so it needs the network. Chrome's sandbox doesn't start as root or on
// GitHub's Ubuntu runners, so the mmdc on the PATH runs the browser without it.
// docs.yml and the markdown toolset's install command pin the same version:
// change all three together.
func Mermaid(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	npmInstall(t, dir, "@mermaid-js/mermaid-cli@12.2.0")
	config := filepath.Join(dir, "puppeteer.json")
	if err := os.WriteFile(config, []byte(`{"args": ["--no-sandbox"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	mmdc := filepath.Join(dir, "node_modules", ".bin", "mmdc")
	FakeProgram(t, "mmdc", `exec "`+mmdc+`" -p "`+config+`" "$@"`)
}

// npmInstall installs an npm package, named with its version, into dir.
func npmInstall(t *testing.T, dir, pkg string) {
	t.Helper()
	cmd := exec.Command("npm", "install", "--no-audit", "--no-fund", "--prefix", dir, pkg)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("npm install %s: %v\n%s", pkg, err, out)
	}
}
