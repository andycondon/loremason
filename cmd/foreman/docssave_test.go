package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// saveRepo makes a checkout in no workspace and with no profile that holds
// files, and goes into it.
func saveRepo(t *testing.T, files map[string]string) {
	t.Helper()
	top := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(top, ".git"), 0o755))
	for name, text := range files {
		file := filepath.Join(top, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o755))
		require.NoError(t, os.WriteFile(file, []byte(text), 0o644))
	}
	t.Chdir(top)
}

// save runs docs save for page with given on its standard input.
func save(t *testing.T, page, given string) (code int, stdout, stderr string) {
	t.Helper()
	real := stdin
	t.Cleanup(func() { stdin = real })
	stdin = strings.NewReader(given)
	return foreman("docs", "save", page)
}

func readText(t *testing.T, file string) string {
	t.Helper()
	data, err := os.ReadFile(file)
	require.NoError(t, err)
	return string(data)
}

const guideClaims = `claims:
  - text: A gate is shut at first.
    basis: enforced
    proofs:
      - file: gate.go
        lines: 4
      - file: docs/rules.md
        lines: 5
  - text: An agent opens no gate.
    basis: told
    proofs:
      - file: limits.toml
        lines: 1-2
  - text: Nothing is pushed.
    basis: observed
    proofs:
      - file: gate.go
        whole: true
`

var saveFiles = map[string]string{
	"docs/guide.md": "# Guide\n",
	"docs/other.md": "# Other\n",
	"docs/rules.md": "# Rules\n\n## Gates\n\nAn agent opens no gate.\n",
	"gate.go":       "package gate\n\nfunc Open() bool {\n\treturn false\n}\n",
	"limits.toml":   "[gate]\nopen = false\n",
}

const oneClaim = "claims:\n  - text: The limits say so.\n    basis: told\n    proofs:\n      - file: limits.toml\n        lines: 2\n"

func TestDocsSaveWritesAClaimsFileForEachPage(t *testing.T) {
	golden, err := filepath.Abs(filepath.Join("testdata", "docs-save", "want.yaml"))
	require.NoError(t, err)
	saveRepo(t, saveFiles)

	code, stdout, stderr := save(t, "docs/guide.md", guideClaims)

	require.Equal(t, 0, code, stderr)
	assert.Empty(t, stderr)
	assert.Equal(t, "docs/guide.claims.yaml: 3 claims\n", stdout)
	got := readText(t, "docs/guide.claims.yaml")
	if *update {
		require.NoError(t, os.MkdirAll(filepath.Dir(golden), 0o755))
		require.NoError(t, os.WriteFile(golden, []byte(got), 0o644))
	}
	assert.Equal(t, readText(t, golden), got)

	t.Chdir("docs")
	code, stdout, stderr = save(t, "docs/other.md", oneClaim)

	require.Equal(t, 0, code, stderr)
	assert.Equal(t, "docs/other.claims.yaml: 1 claim\n", stdout)
	other := readText(t, "other.claims.yaml")
	assert.Contains(t, other, "The limits say so.")
	assert.NotContains(t, other, "A gate is shut at first.")
	assert.Equal(t, got, readText(t, "guide.claims.yaml"))
}

func TestDocsSaveReplacesAPagesClaims(t *testing.T) {
	saveRepo(t, saveFiles)
	code, _, stderr := save(t, "docs/guide.md", guideClaims)
	require.Equal(t, 0, code, stderr)

	code, _, stderr = save(t, "docs/guide.md", oneClaim)

	require.Equal(t, 0, code, stderr)
	got := readText(t, "docs/guide.claims.yaml")
	assert.Contains(t, got, "The limits say so.")
	for _, old := range []string{"A gate is shut at first.", "An agent opens no gate.", "Nothing is pushed."} {
		assert.NotContains(t, got, old)
	}
}

func TestDocsSaveLeavesTheClaimsFileWhenAClaimIsRefused(t *testing.T) {
	const claim = "claims:\n  - text: It holds.\n"
	const proofs = "    proofs:\n      - file: limits.toml\n        lines: 1\n"
	const strengths = "write enforced, told or observed"
	for _, row := range []struct {
		scenario, given string
		says            []string
		noPrograms      bool // nothing is on the PATH
	}{
		{
			scenario: "lines that aren't there",
			given:    claim + "    basis: told\n    proofs:\n      - file: limits.toml\n        lines: 2-9\n",
			says:     []string{`claim 1 ("It holds.")`, "limits.toml"},
		},
		{scenario: "no proof", given: claim + "    basis: told\n", says: []string{`claim 1 ("It holds.")`}},
		{scenario: "no strength", given: claim + proofs, says: []string{`claim 1 ("It holds.")`, strengths}},
		{scenario: "an unknown strength", given: claim + "    basis: guessed\n" + proofs, says: []string{`claim 1 ("It holds.")`, strengths}},
		{
			scenario:   "no compiler for a JavaScript proof",
			given:      claim + "    basis: told\n    proofs:\n      - file: app.js\n        lines: 1\n",
			says:       []string{"the TypeScript compiler is missing"},
			noPrograms: true,
		},
	} {
		t.Run(row.scenario, func(t *testing.T) {
			saveRepo(t, saveFiles)
			require.NoError(t, os.WriteFile("app.js", []byte("start();\n"), 0o644))
			code, _, stderr := save(t, "docs/guide.md", oneClaim)
			require.Equal(t, 0, code, stderr)
			before := readText(t, "docs/guide.claims.yaml")
			if row.noPrograms {
				t.Setenv("PATH", t.TempDir())
			}

			code, stdout, stderr := save(t, "docs/guide.md", row.given)

			assert.Equal(t, 1, code)
			assert.Empty(t, stdout)
			for _, want := range row.says {
				assert.Contains(t, stderr, want)
			}
			assert.Equal(t, before, readText(t, "docs/guide.claims.yaml"))
		})
	}
}

func TestDocsSaveRefusesAFileThatLeadsOutOfTheRepo(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "secret.toml")
	require.NoError(t, os.WriteFile(outside, []byte("key = 1\n"), 0o644))
	saveRepo(t, saveFiles)
	require.NoError(t, os.Symlink(outside, "link.toml"))
	code, _, stderr := save(t, "docs/guide.md", oneClaim)
	require.Equal(t, 0, code, stderr)
	before := readText(t, "docs/guide.claims.yaml")

	code, stdout, stderr := save(t, "docs/guide.md",
		"claims:\n  - text: It holds.\n    basis: told\n    proofs:\n      - file: link.toml\n        lines: 1\n")

	assert.Equal(t, 1, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, `claim 1 ("It holds.")`)
	assert.Contains(t, stderr, "link.toml")
	assert.Equal(t, before, readText(t, "docs/guide.claims.yaml"))
}

// saveKeep runs docs save --keep for page with given on its standard input.
func saveKeep(t *testing.T, page, given string) (code int, stdout, stderr string) {
	t.Helper()
	real := stdin
	t.Cleanup(func() { stdin = real })
	stdin = strings.NewReader(given)
	return foreman("docs", "save", "--keep", page)
}

func TestDocsSaveKeepChangesSomeOfAPagesClaims(t *testing.T) {
	saveRepo(t, saveFiles)
	code, _, stderr := save(t, "docs/guide.md", guideClaims)
	require.Equal(t, 0, code, stderr)

	code, stdout, stderr := saveKeep(t, "docs/guide.md", oneClaim+"drop:\n  - Nothing is pushed.\n")

	require.Equal(t, 0, code, stderr)
	assert.Equal(t, "docs/guide.claims.yaml: 3 claims\n", stdout)
	got := readText(t, "docs/guide.claims.yaml")
	assert.Contains(t, got, "The limits say so.")
	assert.Contains(t, got, "An agent opens no gate.")
	assert.NotContains(t, got, "Nothing is pushed.")

	code, stdout, stderr = saveKeep(t, "docs/guide.md", "drop: [It hums.]\n")

	assert.Equal(t, 1, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, `"It hums."`)
	assert.Equal(t, got, readText(t, "docs/guide.claims.yaml"))

	code, stdout, stderr = saveKeep(t, "docs/other.md", oneClaim)

	assert.Equal(t, 1, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "save without `--keep`")
	assert.NoFileExists(t, "docs/other.claims.yaml")
}

func TestDocsRefusesMistakenArguments(t *testing.T) {
	for _, row := range []struct {
		args []string
		says string
	}{
		{[]string{"lint"}, "give check, save, due or rechecked"},
		{[]string{"lint", "page.md"}, "give check, save, due or rechecked"},
		{[]string{"lint", "--keep"}, "lint isn't something docs does"},
		{[]string{"due", "page.md"}, "docs due takes no page"},
		{[]string{"check", "page.md"}, "docs check takes no page"},
		{[]string{"save"}, "docs save needs the page"},
		{[]string{"due", "--keep"}, "docs due takes no --keep"},
		{[]string{"check", "--keep"}, "docs check takes no --keep"},
	} {
		code, _, stderr := foreman(append([]string{"docs"}, row.args...)...)
		assert.Equal(t, 2, code, row.args)
		assert.Contains(t, stderr, row.says, row.args)
	}
}
