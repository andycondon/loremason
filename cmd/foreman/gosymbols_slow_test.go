//go:build slow

package main

import (
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/andycondon/loremason/internal/symbols"
)

var update = flag.Bool("update", false, "rewrite the golden files with what foreman prints")

func TestGoSymbolsWritesATableMasonSymbolsAccepts(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go is not installed")
	}
	pkgDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	golden := filepath.Join(pkgDir, "testdata", "go-symbols", "table.json")
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(filepath.Join(pkgDir, "testdata", "gomod"))); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)

	code, stdout, stderr := foreman("go-symbols", "./...")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	table, diags := symbols.Parse("table.json", []byte(stdout))
	if len(diags) != 0 {
		t.Fatalf("mason symbols would reject the table: %v", diags)
	}
	if table.Language != "go" {
		t.Errorf("language = %q", table.Language)
	}
	callers := map[string][]string{}
	for _, s := range table.Symbols {
		callers[s.Name] = s.Callers
	}
	if got, want := callers["example.com/gomod/p.step"], []string{"example.com/gomod/p.Run"}; !slices.Equal(got, want) {
		t.Errorf("step callers = %v, want %v", got, want)
	}
	if got, want := callers["example.com/gomod/p.Run"], []string{"example.com/gomod/q.Main"}; !slices.Equal(got, want) {
		t.Errorf("Run callers = %v, want %v", got, want)
	}

	if *update {
		if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, []byte(stdout), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if stdout != string(want) {
		t.Errorf("output differs from %s; run with -update to rewrite it\n--- got\n%s\n--- want\n%s", golden, stdout, want)
	}
}
