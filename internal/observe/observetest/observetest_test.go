package observetest

import (
	"context"
	"errors"
	"testing"

	"github.com/andycondon/loremason/internal/observe"
)

const url = "https://github.com/o/r/issues/1"

func TestRefreshShowsAHeldCopyAndFallsBackToTheTarget(t *testing.T) {
	f := New()
	f.Set(url, "Held", "Body.", "closed")
	ts := []observe.Target{
		{ID: "task_a1a1a1", Title: "Frozen", URL: url},
		{ID: "task_b2b2b2", Title: "Other", URL: "https://github.com/o/r/issues/2"},
	}
	r := f.Refresh(context.Background(), ts, false)
	a := r.Shown["task_a1a1a1"]
	if a.Title != "Held" || a.Body != "Body." || a.State != "closed" || !a.Closed || a.URL != url || a.Notice != "" || !a.HasContent() {
		t.Errorf("held shown = %+v", a)
	}
	b := r.Shown["task_b2b2b2"]
	if b.Title != "Other" || b.URL != ts[1].URL || b.HasContent() {
		t.Errorf("fallback shown = %+v", b)
	}
	if f.Refreshes() != 1 {
		t.Errorf("Refreshes = %d", f.Refreshes())
	}
}

func TestChangedFollowsSetAndSnapshot(t *testing.T) {
	f := New()
	changed := func() bool { return f.Refresh(context.Background(), nil, false).Changed }
	f.Set(url, "T", "B", "open")
	if !changed() {
		t.Error("not changed after Set")
	}
	if _, err := f.Snapshot(); err != nil {
		t.Fatal(err)
	}
	if changed() {
		t.Error("changed after Snapshot")
	}
	f.Set(url, "T", "B", "open")
	if changed() {
		t.Error("changed after setting the same copy again")
	}
	f.Set(url, "T", "B", "closed")
	if !changed() {
		t.Error("not changed after a new state")
	}
}

func TestErrComesBackWithWhatIsHeld(t *testing.T) {
	f := New()
	want := f.Set(url, "T", "B", "open")
	f.Err = errors.New("boom")
	snap, err := f.Snapshot()
	if err != f.Err {
		t.Errorf("Snapshot err = %v", err)
	}
	if c, ok := snap.Copy(url); !ok || c.FP != want {
		t.Errorf("Copy = %+v, %v", c, ok)
	}
	d, err := f.Drift(url, want)
	if err != f.Err || d == nil || d.Acknowledged == nil {
		t.Errorf("Drift = %+v, %v", d, err)
	}
}

func TestDriftHoldsTheAcknowledgedCopyOnlyWhenItMatches(t *testing.T) {
	f := New()
	f.Set(url, "T", "B", "open")
	d, err := f.Drift(url, FP("other", "other"))
	if err != nil || d == nil || d.Acknowledged != nil || d.URL != url {
		t.Errorf("Drift = %+v, %v", d, err)
	}
	if d, _ := f.Drift("https://github.com/o/r/issues/9", FP("T", "B")); d != nil {
		t.Errorf("Drift of an unheld url = %+v", d)
	}
}
