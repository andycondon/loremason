package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/testws"
)

// TestMarginGolden holds what sparky margin prints, case by case.
func TestMarginGolden(t *testing.T) {
	chainFile := "chain/" + chainID + ".md"
	change := func(old, new string) func(t *testing.T) map[string]string {
		return func(t *testing.T) map[string]string {
			recs := marginRecords("5.5 V")
			if !strings.Contains(recs[chainFile], old) {
				t.Fatalf("chain lacks %q", old)
			}
			recs[chainFile] = strings.Replace(recs[chainFile], old, new, 1)
			return recs
		}
	}
	cases := []struct {
		name    string
		files   func(t *testing.T) map[string]string
		args    []string
		version string                          // when set, the running version
		setup   func(t *testing.T) (dir string) // when set, the workspace is not used
	}{
		{name: "not-checked", files: change("current: 4 A", "current: ''"), args: []string{"margin", chainID}},
	}
	pkgDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var w *testws.Workspace
			var tmp string
			if c.setup != nil {
				useVersion(t, testws.Version)
				tmp = c.setup(t)
			} else {
				w = newWorkspace(t, c.files(t))
				if c.version != "" {
					useVersion(t, c.version)
				}
			}
			var sb strings.Builder
			goldenRun(t, &sb, c.args...)
			got := sb.String()
			if w != nil {
				got = normalise(w, got)
			} else {
				if real, err := filepath.EvalSymlinks(tmp); err == nil {
					got = strings.ReplaceAll(got, real, "<tmp>")
				}
				got = strings.ReplaceAll(got, tmp, "<tmp>")
			}
			path := filepath.Join(pkgDir, "testdata", "margin", c.name+".txt")
			if *update {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("%s differs from %s; run with -update to rewrite it\n--- got\n%s\n--- want\n%s", c.name, path, got, want)
			}
		})
	}
}
