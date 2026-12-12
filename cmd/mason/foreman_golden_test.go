package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestForemanGolden pins what foreman's commands print, warn, refuse and
// write, word for word: issue-body on a ready, a not-ready and a promoted
// task, hollow and its refusals, their help, and new's refusal of a tracked
// task. Run with -update to rewrite testdata/foreman.
func TestForemanGolden(t *testing.T) {
	unready := strings.Replace(readyTaskFile(""), "Say which file could not be read.", "", 1)
	promoted := "---\nid: task_9w4hzd\ntitle: Report files\nstatus: accepted\ntracked_in: [art_a1a1a1]\ncreated: 2026-11-22\n---\n\nPromoted.\n"
	warned := readyTaskFile("") + "\nSee task_k3m9qx, [notes](../notes.md) and [site](https://example.com).\n\n## Notes\n\n_Only what the builder needs that the criteria can't say. Delete this section if there is nothing for it._\n"
	warned = strings.Replace(warned, "People find the file.", "_Why it is worth doing: what it makes possible, or what goes wrong without it._", 1)
	plan := "---\nid: plan_k2x8wd\ntitle: A plan\nstatus: accepted\nderived_from: task_9w4hzd\ncreated: 2026-11-22\n---\n\nDo it.\n"
	other := rec("task_k3m9qx", "Other", "status: proposed", "progress: todo")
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
		{name: "issue-body-warnings", files: withIssue(warned, "task/task_k3m9qx.md", other), cmds: [][]string{{"issue-body", "task_9w4hzd"}}},
		{name: "issue-body-not-ready", files: withIssue(unready), cmds: [][]string{{"issue-body", "task_9w4hzd"}}},
		{name: "issue-body-promoted", files: withIssue(promoted), cmds: [][]string{{"issue-body", "task_9w4hzd"}}},
		{name: "issue-body-plan", files: withIssue(readyTaskFile(""), "plan/plan_k2x8wd.md", plan), cmds: [][]string{{"issue-body", "plan_k2x8wd"}, {"issue-body"}}},
		{name: "hollow-ready", files: withIssue(readyTaskFile(""), "plan/plan_k2x8wd.md", plan), sync: true,
			cmds: [][]string{{"hollow", "task_9w4hzd", "--tracked-in", "art_a1a1a1"}, {"stale"}, {"validate"},
				{"hollow", "task_9w4hzd", "--tracked-in", "art_a1a1a1"}},
			read: []string{"graph/task/task_9w4hzd.md", "graph/plan/plan_k2x8wd.md"}},
		{name: "hollow-refusals", files: withIssue(readyTaskFile("")),
			cmds: [][]string{{"hollow", "task_9w4hzd"}, {"hollow", "task_9w4hzd", "--tracked-in", "art_nope00"},
				{"hollow", "task_9w4hzd", "--tracked-in", "task_9w4hzd"}, {"hollow"}},
			read: []string{"graph/task/task_9w4hzd.md"}},
		{name: "hollow-not-ready", files: withIssue(unready), cmds: [][]string{{"hollow", "task_9w4hzd", "--tracked-in", "art_a1a1a1"}},
			read: []string{"graph/task/task_9w4hzd.md"}},
		{name: "hollow-promoted", files: withIssue(promoted), cmds: [][]string{{"hollow", "task_9w4hzd", "--tracked-in", "art_a1a1a1"}}},
		{name: "help", files: map[string]string{},
			cmds: [][]string{{"--help"}, {"issue-body", "--help"}, {"hollow", "--help"}, {"new", "task", "--help"}}},
		{name: "new-tracked-in", files: withIssue(readyTaskFile(""), "initiative/"+ini+".md", rec(ini, "Search", "slug: search", "status: active", "purpose: Find things.")),
			cmds: [][]string{{"new", "task", "--title", "Ship it", "--tracked-in", "art_a1a1a1", "--part-of", "search"}}},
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
