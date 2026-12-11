package check

import (
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/testws"
)

// A task that covers a finding is valid.
func TestTaskCoversAFinding(t *testing.T) {
	w := testws.New(t, map[string]string{
		"finding/fnd_k3m9qx.md": "---\nid: fnd_k3m9qx\ntitle: A finding\ncreated: 2026-11-22\n---\n\nSome words.\n",
		"task/task_9w4hzd.md":   "---\nid: task_9w4hzd\ntitle: A task\nstatus: proposed\ncovers: [fnd_k3m9qx]\ncreated: 2026-11-22\n---\n" + taskSections,
	})
	if _, got := run(t, w.Root); got != "" {
		t.Errorf("a task covering a finding drew diagnostics:\n%s", got)
	}
}

func TestCoversOnlyTakesAFinding(t *testing.T) {
	w := testws.New(t, map[string]string{
		"decision/dec_6m4xkp.md": "---\nid: dec_6m4xkp\ntitle: A decision\nstatus: proposed\ncreated: 2026-11-22\n---\n",
		"task/task_9w4hzd.md":    "---\nid: task_9w4hzd\ntitle: A task\nstatus: proposed\ncovers: [dec_6m4xkp]\ncreated: 2026-11-22\n---\n" + taskSections,
	})
	_, got := run(t, w.Root)
	if want := "task_9w4hzd.md:5: error: `covers[0]` points at `dec_6m4xkp`, which is of type decision; it must point at finding"; !strings.Contains(got, want) {
		t.Errorf("no %q in:\n%s", want, got)
	}
}

// A covered finding's revision is sealed by the task's pin, even once the
// task is closed.
func TestCoveredFindingIsSealed(t *testing.T) {
	for _, status := range []string{"proposed", "rejected"} {
		w := testws.New(t, map[string]string{
			"finding/fnd_k3m9qx.md": document(documents["finding/fnd_k3m9qx.md"]),
			"task/task_9w4hzd.md":   "---\nid: task_9w4hzd\ntitle: A task\nstatus: " + status + "\ncovers:\n  - {to: fnd_k3m9qx, rev: 1, fp: \"fp1:000000000000\"}\ncreated: 2026-11-22\n---\n" + taskSections,
		})
		if _, got := run(t, w.Root); !strings.Contains(got, "the meaning changed, but revision 1 is sealed (task_9w4hzd)") {
			t.Errorf("a %s task's covered finding wasn't held to its revision:\n%s", status, got)
		}
	}
}
