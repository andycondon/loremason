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
// The markdown toolset's install command pins the same version: change both
// together.
func Mermaid(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	cmd := exec.Command("npm", "install", "--no-audit", "--no-fund", "--prefix", dir,
		"@mermaid-js/mermaid-cli@12.2.0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("npm install mermaid-cli: %v\n%s", err, out)
	}
	config := filepath.Join(dir, "puppeteer.json")
	if err := os.WriteFile(config, []byte(`{"args": ["--no-sandbox"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	mmdc := filepath.Join(dir, "node_modules", ".bin", "mmdc")
	FakeProgram(t, "mmdc", `exec "`+mmdc+`" -p "`+config+`" "$@"`)
}
