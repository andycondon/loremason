package sparkytest

import (
	"os"
	"path/filepath"
	"testing"
)

// FakeGit puts a stand-in git first on the PATH for the rest of the test. It
// gives committed as the text of any file it is asked for, last changed by one
// fixed commit. When committed is "", no file is committed, and it fails as git
// does. It is a shell script, so it needs no Go program built.
func FakeGit(t *testing.T, committed string) {
	t.Helper()
	dir := t.TempDir()
	if committed != "" {
		if err := os.WriteFile(filepath.Join(dir, "committed"), []byte(committed), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	script := `#!/bin/sh
while [ $# -gt 0 ]; do
	case "$1" in
	rev-parse) echo .git; exit 0 ;;
	cat-file)
		if [ -f "${0%/*}/committed" ]; then exec cat "${0%/*}/committed"; fi
		echo "fatal: path does not exist in 'HEAD'" >&2
		exit 128 ;;
	log) printf '1a2b3c4\0002026-01-02\000Sam Example\000Draw the board\n'; exit 0 ;;
	esac
	shift
done
echo "stand-in git: unexpected command" >&2
exit 1
`
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}
