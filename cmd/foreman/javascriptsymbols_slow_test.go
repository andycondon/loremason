//go:build slow

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/andycondon/loremason/internal/slowtest"
	"github.com/andycondon/loremason/internal/symbols"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// It isn't parallel: slowtest.TypeScript sets the PATH.
func TestJavaScriptSymbolsWritesTheTable(t *testing.T) {
	files := map[string]string{
		"app.js": "export function start() { return new Server(port); }\n" +
			"class Server {}\n" +
			"const port = 8080;\n" +
			"start();\n",
		"lib/util.mjs": "export function format(v) { return pad + v; }\n" +
			"export class Formatter { run(v) { return format(v); } }\n" +
			"export const pad = ' ';\n",
		"types.ts": "export function typed(): void {}\n",
	}
	golden, err := filepath.Abs(filepath.Join("testdata", "javascript-symbols", "table.json"))
	require.NoError(t, err)
	slowtest.TypeScript(t)
	dir := t.TempDir()
	slowtest.Git(t, dir, "init", "--quiet")
	t.Chdir(dir)
	for name, text := range files {
		require.NoError(t, os.MkdirAll(filepath.Dir(name), 0o755))
		require.NoError(t, os.WriteFile(name, []byte(text), 0o644))
	}

	code, stdout, stderr := foreman("javascript-symbols")

	require.Equal(t, 0, code, stderr)
	assert.Empty(t, stderr)
	table, diagnostics := symbols.Parse("table.json", []byte(stdout))
	require.Empty(t, diagnostics)
	var names []string
	for _, s := range table.Symbols {
		names = append(names, s.Name)
	}
	assert.Subset(t, names, []string{
		"app.js#start", "app.js#Server", "app.js#port",
		"lib/util.mjs#format", "lib/util.mjs#Formatter", "lib/util.mjs#pad",
	})
	for _, name := range names {
		assert.NotContains(t, name, "types.ts")
	}
	if *update {
		require.NoError(t, os.MkdirAll(filepath.Dir(golden), 0o755))
		require.NoError(t, os.WriteFile(golden, []byte(stdout), 0o644))
	}
	want, err := os.ReadFile(golden)
	require.NoError(t, err)
	assert.Equal(t, string(want), stdout)
}
