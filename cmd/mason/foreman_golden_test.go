package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestForemanGolden pins what foreman's commands print and write, word for
// word: issue-body on a ready task, and hollow on a ready task. Run with
// -update to rewrite testdata/foreman.
func TestForemanGolden(t *testing.T) {
	plan := "---\nid: plan_k2x8wd\ntitle: A plan\nstatus: accepted\nderived_from: task_9w4hzd\ncreated: 2026-11-22\n---\n\nDo it.\n"
	withIssue := func(task string, more ...string) map[string]string {
		files := map[string]string{"artifact/art_a1a1a1.md": issueArtifact, "task/task_9w4hzd.md": task}
		for i := 0; i+1 < len(more); i += 2 {
			files[more[i]] = more[i+1]
		}
		return files
	}
	cases := []struct {
		name  string
		files map[string]string
		sync  bool
		cmds  [][]string
		read  []string
	}{
		{name: "issue-body-ready", files: withIssue(readyTaskFile("")), cmds: [][]string{{"issue-body", "task_9w4hzd"}}},
		{name: "hollow-ready", files: withIssue(readyTaskFile(""), "plan/plan_k2x8wd.md", plan), sync: true,
			cmds: [][]string{{"hollow", "task_9w4hzd", "--tracked-in", "art_a1a1a1"}, {"stale"}, {"validate"},
				{"hollow", "task_9w4hzd", "--tracked-in", "art_a1a1a1"}},
			read: []string{"graph/task/task_9w4hzd.md", "graph/plan/plan_k2x8wd.md"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorkspace(t, c.files)
			t.Setenv("LOREMASON_ISSUES_FETCH", "off")
			var sb strings.Builder
			if c.sync {
				goldenRun(t, &sb, "sync")
			}
			for _, args := range c.cmds {
				goldenRun(t, &sb, args...)
			}
			for _, rel := range c.read {
				goldenFile(t, &sb, w, rel)
			}
			got := normalise(w, sb.String())
			golden := filepath.Join("testdata", "foreman", c.name+".txt")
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
