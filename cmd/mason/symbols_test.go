package main

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

// This test proves the symbols command is wired: its actions, its arguments
// and its exit codes. The rules for a well formed table and for a diff are
// tested in internal/symbols.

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
