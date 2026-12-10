package observetest

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/fingerprint"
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
	if len(f.Refreshed()) != 2 {
		t.Errorf("Refreshed = %v", f.Refreshed())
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
	d, err = f.Drift("https://github.com/o/r/issues/9", FP("T", "B"))
	var nc *observe.NoCopyError
	if d != nil || !errors.As(err, &nc) || nc.NotFound || nc.Words != "the issue isn't in this checkout's cache" {
		t.Errorf("Drift of an unheld url = %+v, %v", d, err)
	}
}

func TestHeldShowsTheCopyWithItsNoticeAndRecordsNothing(t *testing.T) {
	f := New()
	other := "https://github.com/o/r/issues/2"
	f.Set(url, "Held", "Body.", "closed")
	f.Set(other, "Other", "B", "open")
	f.SetHeldNotice(other, "shown from the copy fetched 3h ago")
	ts := []observe.Target{
		{ID: "task_a1a1a1", Title: "Frozen", URL: url},
		{ID: "task_b2b2b2", Title: "Frozen b", URL: other},
		{ID: "task_c3c3c3", Title: "Own", URL: "https://github.com/o/r/issues/3"},
	}
	rep := f.Held(ts)
	a := rep.Shown["task_a1a1a1"]
	if a.Title != "Held" || a.Body != "Body." || a.State != "closed" || !a.Closed || a.URL != url || a.Notice != "shown from the held copy" {
		t.Errorf("default notice shown = %+v", a)
	}
	if b := rep.Shown["task_b2b2b2"]; b.Notice != "shown from the copy fetched 3h ago" || b.State != "open" {
		t.Errorf("set notice shown = %+v", b)
	}
	if c := rep.Shown["task_c3c3c3"]; c.Title != "Own" || c.URL != ts[2].URL || c.Notice != "" || c.HasContent() {
		t.Errorf("fallback shown = %+v", c)
	}
	if len(rep.FirstAcks) != 0 || rep.Changed {
		t.Errorf("report %+v", rep)
	}
	if got := f.Refreshed(); len(got) != 0 {
		t.Errorf("Refreshed = %v", got)
	}
}

func TestRefreshedListsEachTargetInOrder(t *testing.T) {
	f := New()
	f.Refresh(context.Background(), []observe.Target{{ID: "task_b2b2b2", URL: url}, {ID: "task_a1a1a1", URL: url}}, false)
	f.Refresh(context.Background(), []observe.Target{{ID: "task_c3c3c3", URL: url}}, true)
	got := f.Refreshed()
	want := []string{"task_b2b2b2", "task_a1a1a1", "task_c3c3c3"}
	if len(got) != len(want) {
		t.Fatalf("Refreshed = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Refreshed = %v, want %v", got, want)
		}
	}
}

func TestSetNotFoundShowsTheNoticeAndDriftSaysWhy(t *testing.T) {
	f := New()
	f.SetNotFound("u")
	f.SetAge("u", 3*time.Hour)
	ts := []observe.Target{{ID: "t", Title: "T", URL: "u"}}
	want := "the issue couldn't be found or read (checked 3h ago)"
	for name, r := range map[string]*observe.Report{"Refresh": f.Refresh(context.Background(), ts, false), "Held": f.Held(ts)} {
		s := r.Shown["t"]
		if !s.NotFound || s.Notice != want || s.Title != "T" || s.URL != "u" || s.HasContent() {
			t.Errorf("%s shown %+v", name, s)
		}
	}
	if got := f.Refreshed(); len(got) != 1 || got[0] != "t" {
		t.Errorf("Refreshed = %v", got)
	}
	_, err := f.Drift("u", fingerprint.FP{})
	var nc *observe.NoCopyError
	if !errors.As(err, &nc) || !nc.NotFound || nc.URL != "u" || nc.Words != want {
		t.Errorf("Drift err = %v", err)
	}
	f.Err = errors.New("boom")
	if _, err := f.Drift("u", fingerprint.FP{}); err != f.Err {
		t.Errorf("Err should win, got %v", err)
	}
}

func TestDriftFindsTheAcknowledgedCopyAfterASecondSet(t *testing.T) {
	f := New()
	a := f.Set("u", "T", "one", "open")
	f.Set("u", "T", "two", "open")
	f.Set("u", "T", "two", "open")
	d, err := f.Drift("u", a)
	if err != nil || d.Acknowledged == nil || d.Acknowledged.Body != "one" || d.Current.Body != "two" {
		t.Errorf("drift %+v err %v", d, err)
	}
	d, _ = f.Drift("u", FP("T", "other"))
	if d.Acknowledged != nil {
		t.Errorf("Acknowledged = %+v", d.Acknowledged)
	}
}

func TestSetAgeIsDriftsAge(t *testing.T) {
	f := New()
	f.Set("u", "T", "b", "open")
	f.SetAge("u", 90*time.Minute)
	d, _ := f.Drift("u", FP("T", "b"))
	if d.Age != 90*time.Minute {
		t.Errorf("Age = %v", d.Age)
	}
}
