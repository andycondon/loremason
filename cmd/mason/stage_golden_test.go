package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/packs/foreman/issuecache/cachetest"
	"github.com/andycondon/loremason/packs/foreman/tracker"
	"github.com/andycondon/loremason/packs/foreman/tracker/trackertest"
)

// TestStageGolden is the review copy of what `mason where` prints for each
// spec stage.
func TestStageGolden(t *testing.T) {
	cases := []struct {
		name  string
		files func() map[string]string
		fake  *trackertest.Fake
		cache func(*testing.T, *testws.Workspace)
	}{
		{name: "ideation", files: func() map[string]string {
			return map[string]string{"initiative/" + ini + ".md": specFiles()["initiative/"+ini+".md"]}
		}},
		{name: "prd", files: specWith(func(f map[string]string) {
			delete(f, pathDD)
			delete(f, pathTask)
			f[pathPRD] = specPRD("prd_b2b2b2", "Search", "proposed")
			f[pathReq] = specReq("req_c3c3c3", "Results in a second", "proposed", "prd_b2b2b2")
		})},
		{name: "requirements", files: specWith(func(f map[string]string) {
			delete(f, pathDD)
			f[pathReq2] = specReq("req_c4c4c4", "Ranks by date", "proposed", "prd_b2b2b2")
		})},
		{name: "design", files: specWith(func(f map[string]string) { delete(f, pathDD) })},
		{name: "tasks", files: specWith(func(f map[string]string) {
			delete(f, pathTask)
			f["task/task_d4d4d4.md"] = specTask("task_d4d4d4", "Tidy the parser", "todo", "")
		})},
		{name: "building", files: func() map[string]string {
			f := specTracked(specFiles())
			f[pathTask] = specTask("task_a1a1a1", "Build the index", "in_progress", "req_c3c3c3")
			return f
		}, cache: func(t *testing.T, w *testws.Workspace) {
			cachetest.Issue(t, w, issueURL, "Issue title", "Body.")
		}},
		{name: "met", files: func() map[string]string { return specTracked(specFiles()) },
			fake: unreachedFake(tracker.NotReached), cache: closedCopy3h},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorkspace(t, c.files())
			if c.fake != nil {
				useTracker(t, c.fake)
			}
			if c.cache != nil {
				c.cache(t, w)
			}
			var sb strings.Builder
			goldenRun(t, &sb, "where", "search")
			got := normalise(w, sb.String())
			golden := filepath.Join("testdata", "stage", c.name+".txt")
			if *update {
				if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("got:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}
