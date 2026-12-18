package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/andycondon/loremason/internal/index"
	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/internal/workspace"
)

// These tests cover how a record is written as a link.

func TestRecordFormatLine(t *testing.T) {
	w := newWorkspace(t, nil)
	ws, err := workspace.Find(w.Root, "")
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.ToSlash(ws.Root)
	s := index.Summary{ID: "bel_a1a1a1", Type: "belief", Status: "held", Title: "A", Path: "graph/belief/bel_a1a1a1.md"}
	tests := []struct {
		name string
		f    recordFormat
		s    index.Summary
		want string
	}{
		{"plain without the flag", recordFormat{ws: ws}, s, "bel_a1a1a1  belief  held  A"},
		{"link", recordFormat{ws: ws, links: true}, s, "[A](file://" + root + "/graph/belief/bel_a1a1a1.md) (bel_a1a1a1)  belief  held"},
		{"no status", recordFormat{ws: ws, links: true}, withStatus(s, ""), "[A](file://" + root + "/graph/belief/bel_a1a1a1.md) (bel_a1a1a1)  belief  -"},
		{"brackets in the title", recordFormat{ws: ws, links: true}, withTitle(s, "a [b] c"), "[a \\[b\\] c](file://" + root + "/graph/belief/bel_a1a1a1.md) (bel_a1a1a1)  belief  held"},
		{"no path falls back", recordFormat{ws: ws, links: true}, withPath(s, ""), "bel_a1a1a1  belief  held  A"},
	}
	for _, tc := range tests {
		if got := tc.f.line(tc.s); got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", tc.name, got, tc.want)
		}
	}
}

func withStatus(s index.Summary, v string) index.Summary { s.Status = v; return s }
func withTitle(s index.Summary, v string) index.Summary  { s.Title = v; return s }
func withPath(s index.Summary, v string) index.Summary   { s.Path = v; return s }

// reviewWorkspace is a workspace with a task, a review setting, and a root
// whose name needs quoting.
func reviewWorkspace(t *testing.T, name, review string) string {
	t.Helper()
	w := testws.New(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief})
	root := filepath.Join(t.TempDir(), name)
	if err := os.Rename(w.Root, root); err != nil {
		t.Fatal(err)
	}
	if review != "" {
		cfg := filepath.Join(root, ".loremason", "config.yaml")
		data, err := os.ReadFile(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(cfg, append(data, []byte("review: "+review+"\n")...), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	useVersion(t, testws.Version)
	t.Setenv("LOREMASON_WORKSPACE", root)
	return root
}
