package observe

import (
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/fingerprint"
	"github.com/andycondon/loremason/internal/testws"
)

func fp(t *testing.T, s string) fingerprint.FP {
	t.Helper()
	f, err := fingerprint.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

const (
	url1 = "https://github.com/o/r/issues/1"
	url2 = "https://github.com/o/r/issues/2"
)

func TestHashOfTheZeroSnapshotIsEmpty(t *testing.T) {
	if h := (Snapshot{}).Hash(); h != "" {
		t.Errorf("Hash = %q", h)
	}
}

func TestHashIgnoresTitlesAndBodies(t *testing.T) {
	a := NewSnapshot(map[string]Copy{url1: {FP: fp(t, "fp1:aaaaaaaaaaaa"), Title: "a", Body: "a"}})
	b := NewSnapshot(map[string]Copy{url1: {FP: fp(t, "fp1:aaaaaaaaaaaa"), Title: "b", Body: "b"}})
	if a.Hash() == "" || a.Hash() != b.Hash() {
		t.Errorf("hashes %q and %q", a.Hash(), b.Hash())
	}
}

func TestHashDoesNotDependOnMapOrder(t *testing.T) {
	build := func() Snapshot {
		return NewSnapshot(map[string]Copy{
			url1: {FP: fp(t, "fp1:aaaaaaaaaaaa")},
			url2: {FP: fp(t, "fp1:bbbbbbbbbbbb")},
		})
	}
	for i := 0; i < 20; i++ {
		first, second := build().Hash(), build().Hash()
		if first != second {
			t.Fatal("hash differs between builds")
		}
	}
}

func TestHashChangesWhenAFingerprintChanges(t *testing.T) {
	a := NewSnapshot(map[string]Copy{url1: {FP: fp(t, "fp1:aaaaaaaaaaaa")}})
	b := NewSnapshot(map[string]Copy{url1: {FP: fp(t, "fp1:bbbbbbbbbbbb")}})
	if a.Hash() == b.Hash() {
		t.Error("hash didn't change")
	}
}

func TestNewSnapshotCopiesTheMap(t *testing.T) {
	m := map[string]Copy{url1: {FP: fp(t, "fp1:aaaaaaaaaaaa")}}
	s := NewSnapshot(m)
	delete(m, url1)
	if _, ok := s.Copy(url1); !ok {
		t.Error("snapshot lost its copy when the map changed")
	}
}

func TestObserveSetsWhatTheGraphObservedForHeldUrlsOnly(t *testing.T) {
	rec := func(id, title string, lines ...string) string {
		s := "---\nid: " + id + "\ntitle: " + title + "\n"
		for _, l := range lines {
			s += l + "\n"
		}
		return s + "created: 2026-11-22\n---\n\nBody.\n"
	}
	w := testws.New(t, map[string]string{
		"artifact/art_a1a1a1.md": rec("art_a1a1a1", "Issue", "kind: issue", "url: "+url1, `acked_fp: "fp1:aaaaaaaaaaaa"`),
		"task/task_x1x1x1.md":    rec("task_x1x1x1", "Task", "tracked_in: [art_a1a1a1]"),
	})
	g := w.Load()
	want := fp(t, "fp1:bbbbbbbbbbbb")
	NewSnapshot(map[string]Copy{url1: {FP: want}}).Observe(g)
	if o, _ := g.Node("task_x1x1x1").Outside(); o.Observed != want {
		t.Errorf("Observed = %v, want %v", o.Observed, want)
	}
	NewSnapshot(map[string]Copy{url2: {FP: want}}).Observe(g)
	if o, _ := g.Node("task_x1x1x1").Outside(); !o.Observed.IsZero() {
		t.Errorf("Observed = %v after the url was no longer held", o.Observed)
	}
}

func TestAgo(t *testing.T) {
	tests := []struct {
		d    time.Duration
		want string
	}{
		{0, "just now"},
		{59 * time.Second, "just now"},
		{time.Minute, "1m ago"},
		{12 * time.Minute, "12m ago"},
		{time.Hour, "1h ago"},
		{47 * time.Hour, "47h ago"},
		{48 * time.Hour, "2d ago"},
		{75 * time.Hour, "3d ago"},
	}
	for _, tt := range tests {
		if got := Ago(tt.d); got != tt.want {
			t.Errorf("Ago(%v) = %q, want %q", tt.d, got, tt.want)
		}
	}
}

func TestNoCopyErrorErrorIsItsWords(t *testing.T) {
	var err error = &NoCopyError{URL: url1, NotFound: true, Words: "gone for good"}
	if err.Error() != "gone for good" {
		t.Errorf("Error = %q", err.Error())
	}
}
