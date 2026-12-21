package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// This test proves the symbols command is wired: its actions, its arguments
// and its exit codes. The rules for a well formed table and for a diff are
// tested in internal/symbols.

const (
	wellFormedTable = `{
  "format": "loremason-symbols/1",
  "language": "go",
  "symbols": [
    {"name": "example.com/p.Run", "kind": "func", "signature": "func Run() error", "source_hash": "aa11", "callers": []}
  ]
}
`
	missingHashTable = `{
  "format": "loremason-symbols/1",
  "language": "go",
  "symbols": [
    {"name": "example.com/p.Run", "kind": "func", "signature": "func Run() error", "callers": []}
  ]
}
`
	notATable = `{"hello": "world"}
`
	oldTable = `{
  "format": "loremason-symbols/1",
  "language": "go",
  "symbols": [
    {"name": "example.com/p.Gone", "kind": "func", "signature": "func Gone()", "source_hash": "g1", "callers": []},
    {"name": "example.com/p.Sig", "kind": "func", "signature": "func Sig(a int)", "source_hash": "s1", "callers": []},
    {"name": "example.com/p.Src", "kind": "func", "signature": "func Src()", "source_hash": "r1", "callers": []},
    {"name": "example.com/p.Same", "kind": "func", "signature": "func Same()", "source_hash": "m1", "callers": []}
  ]
}
`
	newTable = `{
  "format": "loremason-symbols/1",
  "language": "go",
  "symbols": [
    {"name": "example.com/p.New", "kind": "func", "signature": "func New() *T", "source_hash": "n1", "callers": []},
    {"name": "example.com/p.Sig", "kind": "func", "signature": "func Sig(a int, b string)", "source_hash": "s1", "callers": []},
    {"name": "example.com/p.Src", "kind": "func", "signature": "func Src()", "source_hash": "r2", "callers": []},
    {"name": "example.com/p.Same", "kind": "func", "signature": "func Same()", "source_hash": "m1", "callers": []}
  ]
}
`
)

// writeTables writes each file, named relative to dir.
func writeTables(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644))
	}
}

func TestSymbolsWiring(t *testing.T) {
	dir := t.TempDir()
	writeTables(t, dir, map[string]string{"a.json": wellFormedTable, "b.json": wellFormedTable, "bad.json": missingHashTable})
	p := func(name string) string { return filepath.Join(dir, name) }

	tests := []struct {
		name string
		args []string
		want int
	}{
		{"check a well formed table", []string{"symbols", "check", p("a.json")}, 0},
		{"check a table missing a field", []string{"symbols", "check", p("bad.json")}, 1},
		{"diff two well formed tables", []string{"symbols", "diff", p("a.json"), p("b.json")}, 0},
		{"unknown action", []string{"symbols", "frob", p("a.json")}, 2},
		{"check with two tables", []string{"symbols", "check", p("a.json"), p("b.json")}, 2},
		{"diff with one table", []string{"symbols", "diff", p("a.json")}, 2},
		{"check a missing file", []string{"symbols", "check", p("none.json")}, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, _, _ := mason(tt.args...)
			assert.Equal(t, tt.want, code)
		})
	}
}
