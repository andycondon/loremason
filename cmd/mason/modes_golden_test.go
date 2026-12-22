package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/testws"
)

// TestModesGolden pins, word for word, the output modes that no other
// golden-file test covers: find, show and where with --links, show with
// --review, sync with --dry-run, pages with and
// without --dry-run, and init, status, gate, reopened, and symbols
// check and diff. Run with -update to rewrite testdata/modes.
func TestModesGolden(t *testing.T) {
	cases := []struct {
		name string
		// run sets up the workspace, runs mason and returns the workspace
		// whose root the transcript hides.
		run func(t *testing.T, sb *strings.Builder) *testws.Workspace
	}{
		{name: "find-links", run: func(t *testing.T, sb *strings.Builder) *testws.Workspace {
			w := newWorkspace(t, initiativeWorkspace(t))
			goldenRun(t, sb, "find", "--links", "index")
			return w
		}},
		{name: "show-links", run: func(t *testing.T, sb *strings.Builder) *testws.Workspace {
			w := newWorkspace(t, initiativeWorkspace(t))
			goldenRun(t, sb, "sync")
			goldenRun(t, sb, "show", "--links", "task_b2b2b2")
			return w
		}},
		{name: "show-review", run: func(t *testing.T, sb *strings.Builder) *testws.Workspace {
			root := reviewWorkspace(t, "ws", "bin/review")
			goldenRun(t, sb, "show", "--review", "bel_7k3m9q")
			return &testws.Workspace{Root: root}
		}},
		{name: "where-links", run: func(t *testing.T, sb *strings.Builder) *testws.Workspace {
			w := newWorkspace(t, initiativeWorkspace(t))
			goldenRun(t, sb, "where", "--links", "search")
			return w
		}},
		{name: "sync-dry-run", run: func(t *testing.T, sb *strings.Builder) *testws.Workspace {
			w := newWorkspace(t, initiativeWorkspace(t))
			goldenRun(t, sb, "sync", "--dry-run")
			return w
		}},
		{name: "pages", run: func(t *testing.T, sb *strings.Builder) *testws.Workspace {
			w := pagesWorkspace(t)
			goldenRun(t, sb, "pages")
			goldenRun(t, sb, "pages")
			return w
		}},
		{name: "pages-dry-run", run: func(t *testing.T, sb *strings.Builder) *testws.Workspace {
			w := pagesWorkspace(t)
			goldenRun(t, sb, "pages", "--dry-run")
			return w
		}},
		{name: "init", run: func(t *testing.T, sb *strings.Builder) *testws.Workspace {
			initEnv(t)
			dir := t.TempDir()
			t.Chdir(dir)
			goldenRun(t, sb, "init", "new-ws")
			return &testws.Workspace{Root: dir}
		}},
		{name: "status", run: func(t *testing.T, sb *strings.Builder) *testws.Workspace {
			w := newWorkspace(t, localTask(t, "status: proposed"))
			goldenRun(t, sb, "sync")
			goldenRun(t, sb, "status", "accepted", "task_g1g1g1")
			return w
		}},
		{name: "gate", run: func(t *testing.T, sb *strings.Builder) *testws.Workspace {
			w := newWorkspace(t, localTask(t, "status: accepted"))
			goldenRun(t, sb, "gate", "task_g1g1g1")
			return w
		}},
		{name: "reopened", run: func(t *testing.T, sb *strings.Builder) *testws.Workspace {
			w := newWorkspace(t, map[string]string{
				"belief/bel_7k3m9q.md": strings.Replace(testws.Belief, "status: held", "status: incorrect", 1),
				"task/task_9w4hzd.md":  task,
			})
			goldenRun(t, sb, "reopened")
			return w
		}},
		{name: "new-help", run: func(t *testing.T, sb *strings.Builder) *testws.Workspace {
			w := newWorkspace(t, map[string]string{})
			goldenRun(t, sb, "new", "task", "--help")
			return w
		}},
		{name: "symbols-check", run: func(t *testing.T, sb *strings.Builder) *testws.Workspace {
			dir := t.TempDir()
			t.Chdir(dir)
			writeTables(t, dir, map[string]string{"good.json": wellFormedTable, "bad.json": missingHashTable, "other.json": notATable})
			goldenRun(t, sb, "symbols", "check", "good.json")
			goldenRun(t, sb, "symbols", "check", "bad.json")
			goldenRun(t, sb, "symbols", "check", "other.json")
			return &testws.Workspace{Root: dir}
		}},
		{name: "symbols-diff", run: func(t *testing.T, sb *strings.Builder) *testws.Workspace {
			dir := t.TempDir()
			t.Chdir(dir)
			writeTables(t, dir, map[string]string{"old.json": oldTable, "new.json": newTable, "bad.json": missingHashTable})
			goldenRun(t, sb, "symbols", "diff", "old.json", "new.json")
			goldenRun(t, sb, "symbols", "diff", "old.json", "old.json")
			goldenRun(t, sb, "symbols", "diff", "old.json", "bad.json")
			goldenRun(t, sb, "symbols", "diff", "bad.json", "bad.json")
			return &testws.Workspace{Root: dir}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// The path is made absolute first: the init case changes folder.
			path, err := filepath.Abs(filepath.Join("testdata", "modes", c.name+".txt"))
			if err != nil {
				t.Fatal(err)
			}
			var sb strings.Builder
			w := c.run(t, &sb)
			got := normalise(w, sb.String())
			checkGolden(t, path, got)
		})
	}
}
