//go:build slow

package slowtest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const lycheeVersion = "0.24.2"

// Lychee puts lychee 0.24.2 first on the PATH for the rest of the test. It uses
// the one on the PATH when that is this version. Otherwise it installs it with
// cargo install into a folder in the user's cache folder, which is kept between
// runs and shared by packages: the build takes over a minute, and needs cargo
// and the network. ci.yml, docs.yml and the markdown toolset's install command
// pin the same version: change all four together.
func Lychee(t *testing.T) {
	t.Helper()
	out, err := exec.Command("lychee", "--version").Output()
	if err == nil && strings.TrimSpace(string(out)) == "lychee "+lycheeVersion {
		if path, err := exec.LookPath("lychee"); err == nil {
			first(t, filepath.Dir(path))
			return
		}
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(cache, "loremason", "lychee-"+lycheeVersion)
	cmd := exec.Command("cargo", "install", "--locked", "--debug", "--root", root, "lychee@"+lycheeVersion)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("cargo install lychee: %v\n%s", err, out)
	}
	first(t, filepath.Join(root, "bin"))
}

// first puts dir first on the PATH for the rest of the test.
func first(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}
