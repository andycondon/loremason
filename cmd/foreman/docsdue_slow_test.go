//go:build slow

package main

import (
	"os"
	"testing"

	"github.com/andycondon/loremason/internal/slowtest"
	"github.com/andycondon/loremason/packs/foreman/claims"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

// It isn't parallel: slowtest.TypeScript sets the PATH.
func TestDocsSaveAndDueWorkInACheckoutWithNoWorkspace(t *testing.T) {
	slowtest.TypeScript(t)
	saveRepo(t, map[string]string{
		"page.md":  "# A page\n\nA gate is shut. Nothing is pushed. It listens.\n",
		"gate.go":  "package gate\n\nfunc Open() bool {\n\treturn false\n}\n",
		"rules.md": "# Rules\n\n## Pushing\n\nNever push.\n",
		"app.js":   "const port = 8080;\n\nexport function start() {\n  return new Server(port);\n}\n",
	})
	slowtest.Git(t, ".", "init")

	code, _, stderr := save(t, "page.md", `claims:
  - text: A gate is shut.
    basis: enforced
    proofs:
      - file: gate.go
        lines: 4
  - text: Nothing is pushed.
    basis: told
    proofs:
      - file: rules.md
        lines: 5
  - text: It listens.
    basis: enforced
    proofs:
      - file: app.js
        lines: 4
`)

	require.Equal(t, 0, code, stderr)
	var saved claims.Saved
	require.NoError(t, yaml.Unmarshal([]byte(readText(t, "page.claims.yaml")), &saved))
	var names []string
	for _, c := range saved.Claims {
		for _, p := range c.Proofs {
			names = append(names, p.Name)
		}
	}
	assert.Equal(t, []string{"Open", "## Pushing", "start"}, names)

	code, stdout, stderr := foreman("docs", "due")

	require.Equal(t, 0, code, stderr)
	assert.Empty(t, stdout)

	for file, text := range map[string]string{
		"gate.go":  "package gate\n\nfunc Unlock() bool {\n\treturn false\n}\n",
		"rules.md": "# Rules\n\n## Publishing\n\nNever push.\n",
		"app.js":   "const port = 8080;\n\nexport function listen() {\n  return new Server(port);\n}\n",
	} {
		require.NoError(t, os.WriteFile(file, []byte(text), 0o644))
	}

	code, stdout, stderr = foreman("docs", "due")

	require.Equal(t, 0, code, stderr)
	assert.Equal(t, "page.md: A gate is shut.\n  gate.go: the name around the lines has changed\n"+
		"page.md: Nothing is pushed.\n  rules.md: the name around the lines has changed\n"+
		"page.md: It listens.\n  app.js: the name around the lines has changed\n", stdout)
}
