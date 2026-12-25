//go:build slow

package main

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"

	"github.com/andycondon/loremason/internal/slowtest"
)

// checkout is the top of this checkout, the repository the real cases' commits
// are in. It calls slowtest.Git, so a test calls it before t.Parallel's
// subtests start.
func checkout(t *testing.T) string {
	t.Helper()
	return slowtest.Git(t, ".", "rev-parse", "--show-toplevel")
}

func realCases(t *testing.T) []evalCase {
	t.Helper()
	files, err := fs.Sub(embedded, "cases")
	require.NoError(t, err)
	cases, err := readCases(files)
	require.NoError(t, err)
	require.NotEmpty(t, cases)
	return cases
}

func prepared(t *testing.T, repo string, c evalCase) string {
	t.Helper()
	folder, err := prepare(context.Background(), repo, c)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(folder)) })
	return folder
}

func claimsPath(c evalCase) string {
	return strings.TrimSuffix(c.Page, ".md") + ".claims.yaml"
}

// tree is the files of a commit: each path's mode and object, which is the
// same exactly when the bytes are.
func tree(t *testing.T, dir, commit string) map[string]string {
	t.Helper()
	files := map[string]string{}
	for _, entry := range strings.Split(slowtest.Git(t, dir, "ls-tree", "-r", "-z", "--full-tree", commit), "\x00") {
		if what, name, found := strings.Cut(entry, "\t"); found {
			files[name] = what
		}
	}
	return files
}

// entry is what tree says of a plain file that holds text.
func entry(t *testing.T, text string) string {
	t.Helper()
	name := filepath.Join(t.TempDir(), "blob")
	require.NoError(t, os.WriteFile(name, []byte(text), 0o644))
	return "100644 blob " + slowtest.Git(t, ".", "hash-object", "--no-filters", name)
}

func TestWhatTheCheckerCanSeeInACase(t *testing.T) {
	repo := checkout(t)
	for _, c := range realCases(t) {
		t.Run(c.Name, func(t *testing.T) {
			t.Parallel()
			folder := prepared(t, repo, c)

			commits := strings.Fields(slowtest.Git(t, folder, "rev-list", "--reverse", "--all"))
			require.Len(t, commits, len(c.Versions))
			assert.Equal(t, "refs/heads/main", slowtest.Git(t, folder, "for-each-ref", "--format=%(refname)"))
			assert.Empty(t, slowtest.Git(t, folder, "remote"))
			assert.NoFileExists(t, filepath.Join(folder, ".git", "objects", "info", "alternates"))
			assert.NoFileExists(t, filepath.Join(folder, ".git", "FETCH_HEAD"))
			assert.Empty(t, slowtest.Git(t, folder, "status", "--porcelain"))

			for i, commit := range commits {
				want := tree(t, repo, c.Versions[i])
				want[c.Page] = entry(t, c.PageText)
				if len(c.Versions) == 2 {
					want[claimsPath(c)] = entry(t, c.Claims)
				}
				assert.Equal(t, want, tree(t, folder, commit), "the files of version %s", c.Versions[i])
			}

			// A file that holds the whole text of an answers file holds its
			// first line, answersMark, so the two marks cover all three.
			args := append([]string{"grep", "--files-with-matches", "-F", "-e", pageSeparator, "-e", answersMark}, commits...)
			grep := exec.Command("git", args...)
			grep.Dir = folder
			out, err := grep.Output()
			var exit *exec.ExitError
			require.True(t, errors.As(err, &exit) && exit.ExitCode() == 1, "git grep found a mark, or failed: %v\n%s", err, out)
		})
	}
}

func TestWhatTheRecheckIsGiven(t *testing.T) {
	repo := checkout(t)
	rechecks := 0
	for _, c := range realCases(t) {
		if len(c.Versions) != 2 {
			continue
		}
		rechecks++
		folder := prepared(t, repo, c)

		data, err := os.ReadFile(filepath.Join(folder, filepath.FromSlash(claimsPath(c))))
		require.NoError(t, err)
		var claims struct {
			Claims []struct {
				Proofs []any `yaml:"proofs"`
			} `yaml:"claims"`
		}
		require.NoError(t, yaml.Unmarshal(data, &claims))
		assert.Len(t, claims.Claims, 50)
		for i, claim := range claims.Claims {
			assert.NotEmpty(t, claim.Proofs, "claim %d", i+1)
		}

		// The page and the claims are the same in both commits, whatever the
		// versions themselves held there.
		diff := func(dir, from, to string) string {
			return slowtest.Git(t, dir, "diff", "--full-index", "--no-renames", from, to, "--",
				".", ":(exclude)"+c.Page, ":(exclude)"+claimsPath(c))
		}
		want := diff(repo, c.Versions[0], c.Versions[1])
		require.NotEmpty(t, want)
		assert.Equal(t, want, diff(folder, "HEAD~1", "HEAD"))
		assert.NotContains(t, slowtest.Git(t, folder, "diff", "--name-only", "HEAD~1", "HEAD"), c.Page)
		assert.NotContains(t, slowtest.Git(t, folder, "diff", "--name-only", "HEAD~1", "HEAD"), claimsPath(c))
	}
	assert.Equal(t, 1, rechecks)
}

func TestACommitThatIsNotThere(t *testing.T) {
	repo := t.TempDir()
	slowtest.Git(t, repo, "init", "--quiet")
	slowtest.Git(t, repo, "commit", "--quiet", "--allow-empty", "-m", "one")
	temp := t.TempDir()
	t.Setenv("TMPDIR", temp)
	const missing = "0123456789012345678901234567890123456789"

	folder, err := prepare(context.Background(), repo, evalCase{Page: "page.md", PageText: "a page\n", Versions: []string{missing}})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "no commit "+missing)
	assert.Contains(t, err.Error(), "git fetch origin "+missing)
	assert.Empty(t, folder)
	left, err := os.ReadDir(temp)
	require.NoError(t, err)
	assert.Empty(t, left)
}
