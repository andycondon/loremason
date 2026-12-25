package repoprofile_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/andycondon/loremason/packs/foreman/repoprofile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---- Parse ----

func TestParseReadsTheLinters(t *testing.T) {
	p, err := repoprofile.Parse([]byte(`docs:
  linters:
    - name: spelling
      run: spell docs/*.md
    - name: style
      run: style . | tee out
      warn_only: true
`))
	require.NoError(t, err)
	assert.Equal(t, repoprofile.Profile{Docs: repoprofile.Docs{Linters: []repoprofile.Linter{
		{Name: "spelling", Run: "spell docs/*.md"},
		{Name: "style", Run: "style . | tee out", WarnOnly: true},
	}}}, p)
}

func TestParseTakesASectionWithNoLinters(t *testing.T) {
	for _, in := range []string{"docs: {}\n", "docs:\n  linters: []\n"} {
		p, err := repoprofile.Parse([]byte(in))
		require.NoError(t, err, in)
		assert.Empty(t, p.Docs.Linters, in)
	}
}

func TestParseRefuses(t *testing.T) {
	for name, c := range map[string]struct{ in, want string }{
		"an empty file":           {"", "`docs` is missing"},
		"no docs section":         {"{}\n", "`docs` is missing"},
		"a blank docs section":    {"docs:\n", "`docs` is missing"},
		"an unknown top key":      {"docs: {}\ncode: {}\n", "code"},
		"an unknown docs key":     {"docs:\n  rules: []\n", "rules"},
		"an unknown linter key":   {"docs:\n  linters:\n    - {name: a, run: b, when: c}\n", "when"},
		"a second document":       {"docs: {}\n---\ndocs: {}\n", "second"},
		"a linter with no name":   {"docs:\n  linters:\n    - {run: b}\n", "docs.linters[0].name"},
		"a linter with no run":    {"docs:\n  linters:\n    - {name: a, run: b}\n    - {name: c, run: ' '}\n", "docs.linters[1].run"},
		"two linters of one name": {"docs:\n  linters:\n    - {name: a, run: b}\n    - {name: a, run: c}\n", "docs.linters[1].name"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := repoprofile.Parse([]byte(c.in))
			assert.ErrorContains(t, err, c.want)
		})
	}
}

// ---- Find ----

const profile = "docs:\n  linters:\n    - {name: top, run: lint}\n"

func write(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

// repo makes a folder with a .git folder and a profile.
func repo(t *testing.T) string {
	t.Helper()
	top := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(top, ".git"), 0o755))
	write(t, filepath.Join(top, ".loremason.yaml"), profile)
	return top
}

func assertFinds(t *testing.T, from, top string) {
	t.Helper()
	got, p, err := repoprofile.Find(from)
	require.NoError(t, err)
	assert.Equal(t, top, got)
	require.Len(t, p.Docs.Linters, 1)
	assert.Equal(t, "top", p.Docs.Linters[0].Name)
}

func TestFindFromTheTop(t *testing.T) {
	top := repo(t)
	assertFinds(t, top, top)
}

func TestFindFromAFolderBelow(t *testing.T) {
	top := repo(t)
	below := filepath.Join(top, "a", "b")
	require.NoError(t, os.MkdirAll(below, 0o755))
	assertFinds(t, below, top)
}

func TestFindTakesAGitFileAsTheTop(t *testing.T) {
	top := t.TempDir()
	write(t, filepath.Join(top, ".git"), "gitdir: elsewhere\n")
	write(t, filepath.Join(top, ".loremason.yaml"), profile)
	assertFinds(t, top, top)
}

func TestFindPassesOverAProfileBelowTheTop(t *testing.T) {
	top := repo(t)
	below := filepath.Join(top, "a")
	write(t, filepath.Join(below, ".loremason.yaml"), "docs: {}\n")
	assertFinds(t, below, top)
}

func TestFindFailsOutsideACheckout(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, ".loremason.yaml"), profile)
	_, _, err := repoprofile.Find(dir)
	assert.ErrorContains(t, err, ".git")
}

func TestFindFailsWithNoProfile(t *testing.T) {
	top := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(top, ".git"), 0o755))
	_, _, err := repoprofile.Find(top)
	require.ErrorIs(t, err, fs.ErrNotExist)
	assert.ErrorContains(t, err, filepath.Join(top, ".loremason.yaml"))
}

func TestFindNamesAProfileItCannotParse(t *testing.T) {
	top := repo(t)
	write(t, filepath.Join(top, ".loremason.yaml"), "docs:\n")
	_, _, err := repoprofile.Find(top)
	assert.ErrorContains(t, err, filepath.Join(top, ".loremason.yaml"))
}
