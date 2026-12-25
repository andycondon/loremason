//go:build slow

package main

import (
	"testing"

	"github.com/andycondon/loremason/internal/slowtest"
	"github.com/andycondon/loremason/packs/foreman/claims"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

// It isn't parallel: slowtest.TypeScript sets the PATH.
func TestDocsSaveNamesTheFunctionInAJavaScriptFile(t *testing.T) {
	slowtest.TypeScript(t)
	saveRepo(t, map[string]string{
		"page.md": "# A page\n",
		"app.js":  "const port = 8080;\n\nexport function start() {\n  return new Server(port);\n}\n",
	})

	code, _, stderr := save(t, "page.md",
		"claims:\n  - text: It listens.\n    basis: enforced\n    proofs:\n      - file: app.js\n        lines: 4\n")

	require.Equal(t, 0, code, stderr)
	var saved claims.Saved
	require.NoError(t, yaml.Unmarshal([]byte(readText(t, "page.claims.yaml")), &saved))
	require.Len(t, saved.Claims, 1)
	require.Len(t, saved.Claims[0].Proofs, 1)
	proof := saved.Claims[0].Proofs[0]
	assert.Equal(t, "  return new Server(port);", proof.Lines)
	assert.Contains(t, proof.Name, "start")
}
