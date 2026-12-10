package observetest

import (
	"context"
	"errors"
	"reflect"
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

func TestReadShowsWhatIsHeldAndRecordsNothing(t *testing.T) {
	f := New()
	other := "https://github.com/o/r/issues/2"
	gone := "https://github.com/o/r/issues/3"
	goneHeld := "https://github.com/o/r/issues/4"
	slow := "https://github.com/o/r/issues/5"
	f.Set(url, "Held", "Body.", "closed")
	f.Set(goneHeld, "Old", "Kept.", "open")
	f.SetNotFound(gone)
	f.SetNotFound(goneHeld)
	f.SetAge(gone, 3*time.Hour)
	f.Set(slow, "Slow", "S.", "open")
	f.SetHeldNotice(slow, "shown from the copy fetched 3h ago")
	f.SetReading(slow, observe.FromHeld, "GitHub couldn't be reached in time (5s)")
	if _, err := f.Snapshot(); err != nil {
		t.Fatal(err)
	}
	rows := []struct {
		name string
		t    observe.Target
		want observe.Reading
	}{
		{"held", observe.Target{ID: "task_a1a1a1", Title: "Frozen", URL: url},
			observe.Reading{Shown: observe.Shown{Title: "Held", Body: "Body.", State: "closed", Closed: true, URL: url}, From: observe.FromSource}},
		{"nothing held", observe.Target{ID: "task_b2b2b2", Title: "Own", URL: other},
			observe.Reading{Shown: observe.Shown{Title: "Own", URL: other}, From: observe.FromNothing, Why: "no copy is held"}},
		{"not found, none held", observe.Target{ID: "task_c3c3c3", Title: "Gone", URL: gone},
			observe.Reading{Shown: observe.Shown{Title: "Gone", URL: gone, NotFound: true, Notice: "the issue couldn't be found or read (checked 3h ago)"}, From: observe.FromNothing, Why: "the issue couldn't be found or read"}},
		{"not found, a copy held", observe.Target{ID: "task_d4d4d4", Title: "Frozen d", URL: goneHeld},
			observe.Reading{Shown: observe.Shown{Title: "Old", Body: "Kept.", State: "open", URL: goneHeld, NotFound: true, Notice: "the issue couldn't be found or read (checked just now)"}, From: observe.FromHeld, Why: "the issue couldn't be found or read"}},
		{"SetReading", observe.Target{ID: "task_e5e5e5", Title: "Frozen e", URL: slow},
			observe.Reading{Shown: observe.Shown{Title: "Slow", Body: "S.", State: "open", URL: slow, Notice: "shown from the copy fetched 3h ago"}, From: observe.FromHeld, Why: "GitHub couldn't be reached in time (5s)"}},
	}
	for _, row := range rows {
		if got := f.Read(context.Background(), row.t); !reflect.DeepEqual(got, row.want) {
			t.Errorf("%s: Read = %+v, want %+v", row.name, got, row.want)
		}
	}
	if got := f.Refreshed(); len(got) != 0 {
		t.Errorf("Refreshed = %v", got)
	}
	if f.Refresh(context.Background(), nil, false).Changed {
		t.Error("Read changed what the fake holds")
	}
}

func TestAddressTakesHTTPSOnly(t *testing.T) {
	f := New()
	rows := []struct {
		in, url string
		ok      bool
	}{
		{url, url, true},
		{"https://example.com/x", "https://example.com/x", true},
		{"http://github.com/o/r/issues/1", "http://github.com/o/r/issues/1", false},
		{"task_a1a1a1", "task_a1a1a1", false},
		{"", "", false},
	}
	for _, row := range rows {
		got, ok := f.Address(row.in)
		if got != row.url || ok != row.ok {
			t.Errorf("Address(%q) = %q, %v; want %q, %v", row.in, got, ok, row.url, row.ok)
		}
	}
}
