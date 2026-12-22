package pinning

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/internal/testws/coretypes"
)

// Sync's first step: a file in its type's former folder moves to the type's
// own, keeping its ID, so nothing that links to it changes.

const (
	formerNotes = "---\nid: dg_c5r1tw\ntitle: Reading files safely\ncreated: 2026-11-22\n---\n\nThe notes.\n"
	formerTask  = "---\nid: task_9w4hzd\ntitle: Do it\nstatus: accepted\nprogress: todo\npart_of: [ini_2m8vqe]\ncovers: [dg_c5r1tw]\ncreated: 2026-11-22\n---\n\n## Intent\n\n## Value\n\n## Scope\n\n## Acceptance criteria\n"
	formerIni   = "---\nid: ini_2m8vqe\ntitle: Search\nslug: search\nstatus: active\npurpose: Find things.\ngoals: []\ncreated: 2026-11-22\n---\n\nBody.\n"
)

func TestSyncMovesFormerFolder(t *testing.T) {
	w := testws.NewWith(t, coretypes.FormerFinding(), map[string]string{
		"initiative/ini_2m8vqe.md": formerIni,
		"finding/dg_c5r1tw.md":     formerNotes,
		"task/task_9w4hzd.md":      formerTask,
	})
	// Pinned as a workspace from before the change would be, then put back in
	// the former folder.
	syncAs(t, w)
	notes, task := w.Read("finding/dg_c5r1tw.md"), w.Read("task/task_9w4hzd.md")
	if !strings.Contains(task, "{to: dg_c5r1tw, rev: 1, fp:") {
		t.Fatalf("the task's link isn't pinned:\n%s", task)
	}
	if err := os.Rename(w.Path("finding"), w.Path("digest")); err != nil {
		t.Fatal(err)
	}
	if got := problemsAs(t, w); got != "graph/digest/dg_c5r1tw.md:1: warning: `graph/digest/` is the former folder of finding; mason sync moves this file to graph/finding/dg_c5r1tw.md" {
		t.Fatalf("before the move:\n%s", got)
	}

	p := syncAs(t, w)
	if got := actions(p); got != "graph/digest/dg_c5r1tw.md: move to graph/finding/dg_c5r1tw.md" {
		t.Errorf("actions:\n%s", got)
	}
	if got := w.Read("finding/dg_c5r1tw.md"); got != notes {
		t.Errorf("the file didn't move byte for byte:\n%s", got)
	}
	if _, err := os.Stat(w.Path("digest")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the empty former folder is still there: %v", err)
	}
	if got := w.Read("task/task_9w4hzd.md"); got != task {
		t.Errorf("the task's pin changed:\n%s", got)
	}
	n := w.Node("dg_c5r1tw")
	if n.Type().Name != "finding" || n.File.Path != "graph/finding/dg_c5r1tw.md" || n.File.InFormerFolder() {
		t.Errorf("after the move: type %s, path %s", n.Type().Name, n.File.Path)
	}
	g, resolved := w.Load(), false
	for _, e := range g.Node("task_9w4hzd").Outgoing {
		resolved = resolved || e.Name == "covers" && e.Target == g.Node("dg_c5r1tw")
	}
	if !resolved {
		t.Error("the task's covers link no longer resolves")
	}
	if got := problemsAs(t, w); got != "" {
		t.Error(got)
	}
	if p := syncAs(t, w); !p.Empty() {
		t.Errorf("a second sync did something:\n%s", actions(p))
	}
}

func TestSyncMovesAndPinsInOnePlan(t *testing.T) {
	w := testws.NewWith(t, coretypes.FormerFinding(), map[string]string{
		"initiative/ini_2m8vqe.md": formerIni,
		"digest/dg_c5r1tw.md":      formerNotes,
		"task/task_9w4hzd.md":      formerTask,
	})
	syncAs(t, w)
	if got := w.Read("task/task_9w4hzd.md"); !strings.Contains(got, "{to: dg_c5r1tw, rev: 1, fp:") {
		t.Errorf("the task's link isn't pinned:\n%s", got)
	}
	if got := w.Read("finding/dg_c5r1tw.md"); !strings.Contains(got, "revisions:") {
		t.Errorf("the moved file has no revision:\n%s", got)
	}
	if got := problemsAs(t, w); got != "" {
		t.Error(got)
	}
}

func TestSyncMoveRefusesExistingTarget(t *testing.T) {
	other := strings.Replace(formerNotes, "The notes.", "Other notes.", 1)
	w := testws.NewWith(t, coretypes.FormerFinding(), map[string]string{
		"initiative/ini_2m8vqe.md": formerIni,
		"digest/dg_c5r1tw.md":      formerNotes,
		"finding/dg_c5r1tw.md":     other,
	})
	res := checkedAs(t, w)
	p := Sync(res.Graph, res.Broken(), today)
	err := Apply(w.Root, p)
	if err == nil || !strings.Contains(err.Error(), "graph/digest/dg_c5r1tw.md") || !strings.Contains(err.Error(), "graph/finding/dg_c5r1tw.md") {
		t.Fatalf("got %v, want an error naming both paths", err)
	}
	if w.Read("digest/dg_c5r1tw.md") != formerNotes || w.Read("finding/dg_c5r1tw.md") != other {
		t.Error("a refused move wrote something")
	}
}

// Files named after a record, such as a review thread beside it, move with it.
func TestSyncMovesCompanionFiles(t *testing.T) {
	w := testws.NewWith(t, coretypes.FormerFinding(), map[string]string{
		"initiative/ini_2m8vqe.md": formerIni,
		"digest/dg_c5r1tw.md":      formerNotes,
	})
	thread := `{"threads": []}`
	if err := os.WriteFile(w.Path("digest/dg_c5r1tw.md.comments.json"), []byte(thread), 0o644); err != nil {
		t.Fatal(err)
	}
	syncAs(t, w)
	if got, err := os.ReadFile(w.Path("finding/dg_c5r1tw.md.comments.json")); err != nil || string(got) != thread {
		t.Errorf("the review thread didn't follow its record: %q, %v", got, err)
	}
	if _, err := os.Stat(w.Path("digest")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the former folder is still there: %v", err)
	}
}

// A companion file's new path is checked like the record's own.
func TestSyncMoveRefusesExistingCompanionTarget(t *testing.T) {
	w := testws.NewWith(t, coretypes.FormerFinding(), map[string]string{
		"initiative/ini_2m8vqe.md": formerIni,
		"digest/dg_c5r1tw.md":      formerNotes,
	})
	if err := os.MkdirAll(w.Path("finding"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"digest/dg_c5r1tw.md.comments.json", "finding/dg_c5r1tw.md.comments.json"} {
		if err := os.WriteFile(w.Path(p), []byte(p), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	res := checkedAs(t, w)
	err := Apply(w.Root, Sync(res.Graph, res.Broken(), today))
	if err == nil || !strings.Contains(err.Error(), "graph/finding/dg_c5r1tw.md.comments.json") {
		t.Fatalf("got %v, want an error naming the companion's new path", err)
	}
	if w.Read("digest/dg_c5r1tw.md") != formerNotes {
		t.Error("a refused move wrote something")
	}
}

// Something that appears at the new path after Prepare checked it, before
// Commit writes, stops the move: Commit checks again.
func TestSyncMoveRefusesTargetMadeBeforeCommit(t *testing.T) {
	for _, target := range []string{"finding/dg_c5r1tw.md", "finding/dg_c5r1tw.md.comments.json"} {
		t.Run(target, func(t *testing.T) {
			w := testws.NewWith(t, coretypes.FormerFinding(), map[string]string{
				"initiative/ini_2m8vqe.md": formerIni,
				"digest/dg_c5r1tw.md":      formerNotes,
			})
			if err := os.WriteFile(w.Path("digest/dg_c5r1tw.md.comments.json"), []byte("{}"), 0o644); err != nil {
				t.Fatal(err)
			}
			res := checkedAs(t, w)
			pr, err := Prepare(w.Root, Sync(res.Graph, res.Broken(), today))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(w.Path("finding"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(w.Path(target), []byte("in the way"), 0o644); err != nil {
				t.Fatal(err)
			}
			err = pr.Commit()
			if err == nil || !strings.Contains(err.Error(), "graph/"+target) || !strings.Contains(err.Error(), "already exists") {
				t.Fatalf("got %v, want an error naming %s", err, target)
			}
			if w.Read("digest/dg_c5r1tw.md") != formerNotes {
				t.Error("the record left its former folder")
			}
			entries, _ := os.ReadDir(w.Path("finding"))
			if len(entries) != 1 {
				t.Errorf("Commit left files behind in the new folder: %v", entries)
			}
		})
	}
}

// A record that is a symlink moves as a symlink, still pointing at the same
// file, which gets any edit.
func TestSyncMovesASymlinkAsALink(t *testing.T) {
	w := testws.NewWith(t, coretypes.FormerFinding(), map[string]string{
		"initiative/ini_2m8vqe.md": formerIni,
	})
	shared := filepath.Join(w.Root, "shared", "dg_c5r1tw.md")
	if err := os.MkdirAll(filepath.Dir(shared), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(shared, []byte(formerNotes), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(w.Path("digest"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../../shared/dg_c5r1tw.md", w.Path("digest/dg_c5r1tw.md")); err != nil {
		t.Fatal(err)
	}
	syncAs(t, w)
	link, err := os.Readlink(w.Path("finding/dg_c5r1tw.md"))
	if err != nil || link != "../../shared/dg_c5r1tw.md" {
		t.Fatalf("the moved record isn't the same link: %q, %v", link, err)
	}
	got, err := os.ReadFile(shared)
	if err != nil || !strings.Contains(string(got), "revisions:") {
		t.Errorf("the linked file didn't get the edit: %v\n%s", err, got)
	}
	if _, err := os.Lstat(w.Path("digest")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the former folder is still there: %v", err)
	}
	if got := problemsAs(t, w); got != "" {
		t.Error(got)
	}
}
