package pinning

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/testws"
)

// Sync's first step: a file in its type's former folder moves to the type's
// own, keeping its ID, so nothing that links to it changes.

const (
	formerSpec = "---\nid: dd_c5r1tw\ntitle: Reading files safely\nstatus: accepted\npart_of: [ini_2m8vqe]\ncreated: 2026-11-22\n---\n\nThe design.\n"
	formerTask = "---\nid: task_9w4hzd\ntitle: Do it\nstatus: accepted\nprogress: todo\npart_of: [ini_2m8vqe]\nderived_from: [dd_c5r1tw]\ncreated: 2026-11-22\n---\n\n## Intent\n\n## Value\n\n## Scope\n\n## Acceptance criteria\n"
	formerIni  = "---\nid: ini_2m8vqe\ntitle: Search\nslug: search\nstatus: active\npurpose: Find things.\ngoals: []\ncreated: 2026-11-22\n---\n\nBody.\n"
)

func TestSyncMovesFormerFolder(t *testing.T) {
	w := testws.New(t, map[string]string{
		"initiative/ini_2m8vqe.md": formerIni,
		"tech-spec/dd_c5r1tw.md":   formerSpec,
		"task/task_9w4hzd.md":      formerTask,
	})
	// Pinned as a workspace from before the change would be, then put back in
	// the former folder.
	sync(t, w)
	spec, task := w.Read("tech-spec/dd_c5r1tw.md"), w.Read("task/task_9w4hzd.md")
	if !strings.Contains(task, "{to: dd_c5r1tw, rev: 1, fp:") {
		t.Fatalf("the task's link isn't pinned:\n%s", task)
	}
	if err := os.Rename(w.Path("tech-spec"), w.Path("design-doc")); err != nil {
		t.Fatal(err)
	}
	if got := problems(t, w); !strings.Contains(got, "warning: `graph/design-doc/` is the former folder of tech_spec") || strings.Contains(got, "error") {
		t.Fatalf("before the move:\n%s", got)
	}

	p := sync(t, w)
	if got := actions(p); got != "graph/design-doc/dd_c5r1tw.md: move to graph/tech-spec/dd_c5r1tw.md" {
		t.Errorf("actions:\n%s", got)
	}
	if got := w.Read("tech-spec/dd_c5r1tw.md"); got != spec {
		t.Errorf("the file didn't move byte for byte:\n%s", got)
	}
	if _, err := os.Stat(w.Path("design-doc")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the empty former folder is still there: %v", err)
	}
	if got := w.Read("task/task_9w4hzd.md"); got != task {
		t.Errorf("the task's pin changed:\n%s", got)
	}
	n := w.Node("dd_c5r1tw")
	if n.Type().Name != "tech_spec" || n.File.Path != "graph/tech-spec/dd_c5r1tw.md" || n.File.InFormerFolder() {
		t.Errorf("after the move: type %s, path %s", n.Type().Name, n.File.Path)
	}
	g, resolved := w.Load(), false
	for _, e := range g.Node("task_9w4hzd").Outgoing {
		resolved = resolved || e.Name == "derived_from" && e.Target == g.Node("dd_c5r1tw")
	}
	if !resolved {
		t.Error("the task's derived_from link no longer resolves")
	}
	if got := problems(t, w); got != "" {
		t.Error(got)
	}
	if p := sync(t, w); !p.Empty() {
		t.Errorf("a second sync did something:\n%s", actions(p))
	}
}

func TestSyncMovesAndPinsInOnePlan(t *testing.T) {
	w := testws.New(t, map[string]string{
		"initiative/ini_2m8vqe.md": formerIni,
		"design-doc/dd_c5r1tw.md":  formerSpec,
		"task/task_9w4hzd.md":      formerTask,
	})
	sync(t, w)
	if got := w.Read("task/task_9w4hzd.md"); !strings.Contains(got, "{to: dd_c5r1tw, rev: 1, fp:") {
		t.Errorf("the task's link isn't pinned:\n%s", got)
	}
	if got := w.Read("tech-spec/dd_c5r1tw.md"); !strings.Contains(got, "revisions:") {
		t.Errorf("the moved file has no revision:\n%s", got)
	}
	if got := problems(t, w); got != "" {
		t.Error(got)
	}
}

func TestSyncMoveRefusesExistingTarget(t *testing.T) {
	other := strings.Replace(formerSpec, "The design.", "Another design.", 1)
	w := testws.New(t, map[string]string{
		"initiative/ini_2m8vqe.md": formerIni,
		"design-doc/dd_c5r1tw.md":  formerSpec,
		"tech-spec/dd_c5r1tw.md":   other,
	})
	res := checked(t, w)
	p := Sync(res.Graph, res.Broken(), today)
	err := Apply(w.Root, p)
	if err == nil || !strings.Contains(err.Error(), "graph/design-doc/dd_c5r1tw.md") || !strings.Contains(err.Error(), "graph/tech-spec/dd_c5r1tw.md") {
		t.Fatalf("got %v, want an error naming both paths", err)
	}
	if w.Read("design-doc/dd_c5r1tw.md") != formerSpec || w.Read("tech-spec/dd_c5r1tw.md") != other {
		t.Error("a refused move wrote something")
	}
}

// Files named after a record, such as a review thread beside it, move with it.
func TestSyncMovesCompanionFiles(t *testing.T) {
	w := testws.New(t, map[string]string{
		"initiative/ini_2m8vqe.md": formerIni,
		"design-doc/dd_c5r1tw.md":  formerSpec,
	})
	thread := `{"threads": []}`
	if err := os.WriteFile(w.Path("design-doc/dd_c5r1tw.md.comments.json"), []byte(thread), 0o644); err != nil {
		t.Fatal(err)
	}
	sync(t, w)
	if got, err := os.ReadFile(w.Path("tech-spec/dd_c5r1tw.md.comments.json")); err != nil || string(got) != thread {
		t.Errorf("the review thread didn't follow its record: %q, %v", got, err)
	}
	if _, err := os.Stat(w.Path("design-doc")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the former folder is still there: %v", err)
	}
}

// A companion file's new path is checked like the record's own.
func TestSyncMoveRefusesExistingCompanionTarget(t *testing.T) {
	w := testws.New(t, map[string]string{
		"initiative/ini_2m8vqe.md": formerIni,
		"design-doc/dd_c5r1tw.md":  formerSpec,
	})
	if err := os.MkdirAll(w.Path("tech-spec"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"design-doc/dd_c5r1tw.md.comments.json", "tech-spec/dd_c5r1tw.md.comments.json"} {
		if err := os.WriteFile(w.Path(p), []byte(p), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	res := checked(t, w)
	err := Apply(w.Root, Sync(res.Graph, res.Broken(), today))
	if err == nil || !strings.Contains(err.Error(), "graph/tech-spec/dd_c5r1tw.md.comments.json") {
		t.Fatalf("got %v, want an error naming the companion's new path", err)
	}
	if w.Read("design-doc/dd_c5r1tw.md") != formerSpec {
		t.Error("a refused move wrote something")
	}
}

// Something that appears at the new path after Prepare checked it, before
// Commit writes, stops the move: Commit checks again.
func TestSyncMoveRefusesTargetMadeBeforeCommit(t *testing.T) {
	for _, target := range []string{"tech-spec/dd_c5r1tw.md", "tech-spec/dd_c5r1tw.md.comments.json"} {
		t.Run(target, func(t *testing.T) {
			w := testws.New(t, map[string]string{
				"initiative/ini_2m8vqe.md": formerIni,
				"design-doc/dd_c5r1tw.md":  formerSpec,
			})
			if err := os.WriteFile(w.Path("design-doc/dd_c5r1tw.md.comments.json"), []byte("{}"), 0o644); err != nil {
				t.Fatal(err)
			}
			res := checked(t, w)
			pr, err := Prepare(w.Root, Sync(res.Graph, res.Broken(), today))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(w.Path("tech-spec"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(w.Path(target), []byte("in the way"), 0o644); err != nil {
				t.Fatal(err)
			}
			err = pr.Commit()
			if err == nil || !strings.Contains(err.Error(), "graph/"+target) || !strings.Contains(err.Error(), "already exists") {
				t.Fatalf("got %v, want an error naming %s", err, target)
			}
			if w.Read("design-doc/dd_c5r1tw.md") != formerSpec {
				t.Error("the record left its former folder")
			}
			entries, _ := os.ReadDir(w.Path("tech-spec"))
			if len(entries) != 1 {
				t.Errorf("Commit left files behind in the new folder: %v", entries)
			}
		})
	}
}

// A record that is a symlink moves as a symlink, still pointing at the same
// file, which gets any edit.
func TestSyncMovesASymlinkAsALink(t *testing.T) {
	w := testws.New(t, map[string]string{
		"initiative/ini_2m8vqe.md": formerIni,
	})
	shared := filepath.Join(w.Root, "shared", "dd_c5r1tw.md")
	if err := os.MkdirAll(filepath.Dir(shared), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(shared, []byte(formerSpec), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(w.Path("design-doc"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../../shared/dd_c5r1tw.md", w.Path("design-doc/dd_c5r1tw.md")); err != nil {
		t.Fatal(err)
	}
	sync(t, w)
	link, err := os.Readlink(w.Path("tech-spec/dd_c5r1tw.md"))
	if err != nil || link != "../../shared/dd_c5r1tw.md" {
		t.Fatalf("the moved record isn't the same link: %q, %v", link, err)
	}
	got, err := os.ReadFile(shared)
	if err != nil || !strings.Contains(string(got), "revisions:") {
		t.Errorf("the linked file didn't get the edit: %v\n%s", err, got)
	}
	if _, err := os.Lstat(w.Path("design-doc")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the former folder is still there: %v", err)
	}
	if got := problems(t, w); got != "" {
		t.Error(got)
	}
}
