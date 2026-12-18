package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/testws"
)

// TestModesGolden pins, word for word, the output modes that no other
// golden-file test covers: find, show and where with --links, show with
// --review, sync with --dry-run, and init, status, gate and reopened. Run with
// -update to rewrite testdata/modes.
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
