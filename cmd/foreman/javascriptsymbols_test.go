package main

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestJavaScriptSymbolsFailsWithoutTheCompiler(t *testing.T) {
	t.Chdir(t.TempDir())
	require.NoError(t, os.WriteFile("a.js", []byte("function a() {}\n"), 0o644))
	real := javascriptFiles
	t.Cleanup(func() { javascriptFiles = real })
	javascriptFiles = func(string) ([]string, error) { return []string{"a.js"}, nil }
	t.Setenv("PATH", t.TempDir())

	code, stdout, stderr := foreman("javascript-symbols")

	assert.Equal(t, 1, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "the TypeScript compiler is missing")
}
