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
	plain := func(supply string) func(t *testing.T) map[string]string {
		return func(t *testing.T) map[string]string { return marginRecords(supply) }
	}
	cases := []struct {
		name    string
		files   func(t *testing.T) map[string]string
		args    []string
		version string                          // when set, the running version
		setup   func(t *testing.T) (dir string) // when set, the workspace is not used
	}{
		{name: "pass", files: plain("5.5 V"), args: []string{"margin", chainID}},
		{name: "fail", files: change("current: 4 A", "current: 6 A"), args: []string{"margin", chainID}},
		{name: "short", files: plain("4.7 V"), args: []string{"margin", chainID}},
		{name: "not-checked", files: change("current: 4 A", "current: ''"), args: []string{"margin", chainID}},
		{name: "short-and-not-checked",
			files: change("voltage: {value: 5.5 V, source: bench measurement}, current_rating: {value: 5 A,",
				"voltage: {value: 5.5 V, rating: Output}, current_rating: {value: 3 A,"),
			args: []string{"margin", chainID}},
		{name: "warning",
			files: func(t *testing.T) map[string]string {
				recs := marginRecords("5.5 V")
				recs["part/"+jackID+".md"] = strings.Replace(recs["part/"+jackID+".md"], "30 milliohm max", "30 milliohm", 1)
				return recs
			},
			args: []string{"margin", chainID}},
		{name: "chain-with-errors", files: change("current: 4 A", "current: 4 A\nbogus_field: 1"), args: []string{"margin", chainID}},
		{name: "not-a-chain",
			files: func(t *testing.T) map[string]string {
				recs := marginRecords("5.5 V")
				recs["initiative/"+ini+".md"] = rec(ini, "Search", "slug: search", "status: active", "purpose: Find things.")
				recs["task/task_a1a1a1.md"] = rec("task_a1a1a1", "Build the index", "status: accepted", "part_of: "+ini, "progress: in_progress")
				return recs
			},
			args: []string{"margin", "task_a1a1a1"}},
		{name: "part", files: plain("5.5 V"), args: []string{"margin", jackID}},
		{name: "element", files: plain("5.5 V"), args: []string{"margin", chainID + "/e3"}},
		{name: "unknown-name", files: plain("5.5 V"), args: []string{"margin", "chain_zzzzzz"}},
		{name: "no-argument", files: plain("5.5 V"), args: []string{"margin"}},
		{name: "two-arguments", files: plain("5.5 V"), args: []string{"margin", chainID, chainID}},
		{name: "other-version", files: plain("5.5 V"), args: []string{"margin", chainID}, version: "other"},
		{name: "outside-workspace", args: []string{"margin", chainID},
			setup: func(t *testing.T) string {
				t.Setenv("LOREMASON_WORKSPACE", "")
				dir := t.TempDir()
				t.Chdir(dir)
				return dir
			}},
		{name: "override-not-marked", args: []string{"margin", chainID},
			setup: func(t *testing.T) string {
				dir := t.TempDir()
				t.Setenv("LOREMASON_WORKSPACE", dir)
				return dir
			}},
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
