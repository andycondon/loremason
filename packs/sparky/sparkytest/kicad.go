package sparkytest

import (
	"os"
	"path/filepath"
	"testing"
)

// FakeKiCad puts a stand-in kicad-cli first on the PATH for the rest of the
// test. Whatever it is asked, it writes netlist to the file given with
// --output. It is a shell script, so it needs no Go program built.
func FakeKiCad(t *testing.T, netlist string) {
	t.Helper()
	dir := t.TempDir()
	saved := filepath.Join(dir, "netlist.xml")
	if err := os.WriteFile(saved, []byte(netlist), 0o644); err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
while [ $# -gt 0 ]; do
	if [ "$1" = --output ]; then cp "${0%/*}/netlist.xml" "$2"; fi
	shift
done
`
	if err := os.WriteFile(filepath.Join(dir, "kicad-cli"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}
