package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// listClaims makes docs due find files as the repo's claims files, or fail with
// err.
func listClaims(t *testing.T, err error, files ...string) {
	t.Helper()
	real := docsClaims
	t.Cleanup(func() { docsClaims = real })
	docsClaims = func(string) ([]string, error) { return files, err }
}

func TestDocsDueListsTheDoubtfulClaims(t *testing.T) {
	golden, err := filepath.Abs(filepath.Join("testdata", "docs-due", "output.txt"))
	require.NoError(t, err)
	saveRepo(t, map[string]string{
		"docs/gates.md":  "# Gates\n\nA gate is shut\nat first. Nothing is pushed.\n",
		"docs/limits.md": "# Limits\n\nThe limits shut the gate. An agent opens none.\n",
		"gate.go":        "package gate\n\nfunc Open() bool {\n\treturn false\n}\n",
		"limits.toml":    "[gate]\nopen = false\n",
		"rules.md":       "# Rules\n\nAn agent opens no gate.\n",
	})
	code, _, stderr := save(t, "docs/gates.md", `claims:
  - text: |-
      A gate is shut
      at first.
    basis: enforced
    proofs:
      - file: gate.go
        lines: 4
      - file: limits.toml
        lines: 2
  - text: Nothing is pushed.
    basis: observed
    proofs:
      - file: gate.go
        whole: true
`)
	require.Equal(t, 0, code, stderr)
	code, _, stderr = save(t, "docs/limits.md", `claims:
  - text: The limits shut the gate.
    basis: enforced
    proofs:
      - file: limits.toml
        lines: 1
  - text: An agent opens none.
    basis: told
    proofs:
      - file: rules.md
        lines: 3
`)
	require.Equal(t, 0, code, stderr)
	listClaims(t, nil, "docs/gates.claims.yaml", "docs/limits.claims.yaml")

	code, stdout, stderr := foreman("docs", "due")

	require.Equal(t, 0, code, stderr)
	assert.Empty(t, stdout)
	assert.Empty(t, stderr)

	require.NoError(t, os.WriteFile("limits.toml", []byte("[gate]\nopen = true\n"), 0o644))
	require.NoError(t, os.WriteFile("docs/limits.md", []byte("# Limits\n\nThe limits shut the gate. No agent opens one.\n"), 0o644))
	t.Chdir("docs")

	code, stdout, stderr = foreman("docs", "due")

	require.Equal(t, 0, code, stderr)
	assert.Empty(t, stderr)
	if *update {
		require.NoError(t, os.MkdirAll(filepath.Dir(golden), 0o755))
		require.NoError(t, os.WriteFile(golden, []byte(stdout), 0o644))
	}
	assert.Equal(t, readText(t, golden), stdout)
}

func TestDocsDueListsNothingWithNoSavedClaims(t *testing.T) {
	saveRepo(t, saveFiles)
	listClaims(t, nil)
	t.Setenv("PATH", t.TempDir())

	code, stdout, stderr := foreman("docs", "due")

	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, stdout)
	assert.Empty(t, stderr)
}

func TestDocsDueFailsWhenItCannotCompare(t *testing.T) {
	for _, row := range []struct {
		scenario   string
		files      map[string]string
		claims     []string
		listing    error
		says       []string
		noPrograms bool // nothing is on the PATH
	}{
		{scenario: "files that can't be listed", listing: errors.New("git is broken"), says: []string{"git is broken"}},
		{
			scenario: "two broken claims files",
			files:    map[string]string{"one.claims.yaml": "page: one.md\n", "two.claims.yaml": "claims: []\n"},
			claims:   []string{"one.claims.yaml", "two.claims.yaml"},
			says:     []string{"one.claims.yaml: ", "two.claims.yaml: "},
		},
		{
			scenario: "no compiler for a JavaScript proof",
			files: map[string]string{
				"app.js": "start();\n",
				"page.claims.yaml": "page: page.md\nclaims:\n  - text: It starts.\n    basis: told\n" +
					"    proofs:\n      - file: app.js\n        lines: start();\n",
				"page.md": "It starts.\n",
			},
			claims:     []string{"page.claims.yaml"},
			says:       []string{"the TypeScript compiler is missing"},
			noPrograms: true,
		},
	} {
		t.Run(row.scenario, func(t *testing.T) {
			saveRepo(t, row.files)
			listClaims(t, row.listing, row.claims...)
			if row.noPrograms {
				t.Setenv("PATH", t.TempDir())
			}

			code, stdout, stderr := foreman("docs", "due")

			assert.Equal(t, 1, code)
			assert.Empty(t, stdout)
			for _, want := range row.says {
				assert.Contains(t, stderr, want)
			}
		})
	}
}
