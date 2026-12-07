package testws

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// Git runs git in dir as a person with a name, and returns its trimmed
// output. A failure fails the test. The test is skipped when git isn't
// installed. The first call in a test clears the variables that would point
// git at another repository (GIT_DIR, GIT_WORK_TREE, GIT_COMMON_DIR,
// GIT_INDEX_FILE), as when the tests run inside a git hook, and restores
// them when the test ends.
func Git(t testing.TB, dir string, args ...string) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	if os.Getenv("GIT_DIR")+os.Getenv("GIT_WORK_TREE")+os.Getenv("GIT_COMMON_DIR")+os.Getenv("GIT_INDEX_FILE") != "" {
		for _, k := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE"} {
			t.Setenv(k, "") // t.Setenv restores the value at the end of the test
			os.Unsetenv(k)
		}
	}
	cmd := exec.Command("git", append([]string{"-c", "user.name=T", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// SumHex is the SHA-256 of b in lowercase hexadecimal, the form a record's
// checksum field takes.
func SumHex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
