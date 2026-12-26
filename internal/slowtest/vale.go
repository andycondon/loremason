//go:build slow

package slowtest

import (
	"os"
	"os/exec"
	"testing"
)

// Vale puts Vale v3.33.1 first on the PATH for the rest of the test, installed
// with go install into a folder of the test's own. The first install on a
// machine downloads and builds it, so it needs the network. docs.yml and the
// markdown toolset's install command pin the same version: change all three
// together.
func Vale(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	cmd := exec.Command("go", "install", "github.com/vale-cli/vale/v3/cmd/vale@v3.33.1")
	cmd.Env = append(os.Environ(), "GOBIN="+dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go install vale: %v\n%s", err, out)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}
