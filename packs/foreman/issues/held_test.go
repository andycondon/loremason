package issues

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/fingerprint"
	"github.com/andycondon/loremason/internal/observe"
	"github.com/andycondon/loremason/packs/foreman/tracker"
)

// cacheState lists each file under root with its size and modtime.
func cacheState(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		out = append(out, fmt.Sprintf("%s %d %d", p, info.Size(), info.ModTime().UnixNano()))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestHeldShowsWhatIsHeldWithoutAsking(t *testing.T) {
	g := newRig(t)
	openU, closedU := issueURL("o/r", 1), issueURL("o/r", 2)
	goneU, oldU, newU := issueURL("o/r", 3), issueURL("o/old", 1), issueURL("o/new", 7)
	g.issue(openU, "Open one", "b1")
	closed := g.issue(closedU, "Closed one", "b2")
	closed.State = tracker.Closed
	g.fake.Issues[closedU] = closed
	g.issue(goneU, "Gone one", "b3")
	g.issue(oldU, "Moved one", "b4")
	none := fingerprint.FP{}
	open, clo, gone, moved := target("task_a1a1a1", openU, none), target("task_b2b2b2", closedU, none), target("task_c3c3c3", goneU, none), target("task_d4d4d4", oldU, none)
	g.refresh(true, open, clo, gone, moved)

	delete(g.fake.Issues, goneU)
	delete(g.fake.Issues, oldU)
	g.issue(newU, "Moved one", "b4")
	g.fake.Transfers[oldU] = newU
	g.refresh(true, gone, moved)
	g.fake.Reset()

	bad := target("task_e5e5e5", "not an address", none)
	nothing := target("task_f6f6f6", issueURL("o/r", 99), none)
	ts := []observe.Target{open, clo, gone, moved, bad, nothing}

	before := cacheState(t, g.root)
	g.clock = g.clock.Add(3 * time.Hour)
	run := g.r.Held(ts)

	if s := run.Shown[open.ID]; s.State != tracker.Open || s.Notice != (Notice{Kind: Held, Age: 3 * time.Hour}) {
		t.Errorf("open: %+v", s)
	}
	if s := run.Shown[clo.ID]; s.State != tracker.Closed || s.Notice.Kind != Held {
		t.Errorf("closed: %+v", s)
	}
	if s := run.Shown[gone.ID]; s.Notice.Kind != NotFound || s.Notice.Age != 3*time.Hour || s.State != "" {
		t.Errorf("not found: %+v", s)
	}
	if s := run.Shown[moved.ID]; s.URL != newU || s.MovedFrom != oldU || s.Notice.Kind != Held {
		t.Errorf("moved: %+v", s)
	}
	if s := run.Shown[bad.ID]; s.Notice.Kind != NotAnAddress || s.Title != bad.Title || s.URL != bad.URL {
		t.Errorf("not an address: %+v", s)
	}
	if s := run.Shown[nothing.ID]; s.Title != nothing.Title || s.URL != nothing.URL || s.Notice != (Notice{}) || s.State != "" {
		t.Errorf("nothing held: %+v", s)
	}
	if len(g.fake.Calls) != 0 {
		t.Errorf("calls: %v", g.fake.Calls)
	}
	if after := cacheState(t, g.root); !reflect.DeepEqual(before, after) {
		t.Errorf("cache changed:\n%v\n%v", before, after)
	}
	rep := (&Provider{r: g.r}).Held(ts)
	if rep.Changed || len(rep.FirstAcks) != 0 {
		t.Errorf("report %+v", rep)
	}
	if got := rep.Shown[clo.ID].Notice; got != "shown from the copy fetched 3h ago" {
		t.Errorf("notice %q", got)
	}
	if len(run.Warnings) != 0 || len(run.Failures) != 0 {
		t.Errorf("run %+v", run)
	}
}

func TestHeldOnAnUnreadableCacheShowsTheTargetsOwn(t *testing.T) {
	g := newRig(t)
	if err := os.MkdirAll(filepath.Join(g.root, ".loremason", "cache"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(g.root, ".loremason", "cache", "issues"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	tk := target("task_a1a1a1", issueURL("o/r", 1), fingerprint.FP{})
	run := g.r.Held([]observe.Target{tk})
	if s := run.Shown[tk.ID]; s.Title != tk.Title || s.URL != tk.URL || s.Notice != (Notice{}) {
		t.Errorf("shown %+v", s)
	}
	if len(run.Warnings) != 0 || len(g.fake.Calls) != 0 {
		t.Errorf("run %+v calls %v", run, g.fake.Calls)
	}
}
