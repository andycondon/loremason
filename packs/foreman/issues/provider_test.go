package issues

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/fingerprint"
	"github.com/andycondon/loremason/internal/observe"
	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/packs/foreman/issuecache"
	"github.com/andycondon/loremason/packs/foreman/tracker"
)

func TestProviderSnapshotHoldsOnlyFoundEntries(t *testing.T) {
	g := newRig(t)
	p := &Provider{r: g.r}
	found := issuecache.Entry{URL: issueURL("o/r", 1), CurrentURL: issueURL("o/r", 1), Result: issuecache.Found, CheckedAt: t0, Title: "T", Body: "B", State: tracker.Open, FP: fpIssue("T", "B")}
	gone := issuecache.Entry{URL: issueURL("o/r", 2), Result: issuecache.NotFound, CheckedAt: t0}
	for _, e := range []issuecache.Entry{found, gone} {
		if err := issuecache.Write(g.root, e); err != nil {
			t.Fatal(err)
		}
	}
	snap, err := p.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	c, ok := snap.Copy(found.URL)
	if !ok || c.FP != found.FP || c.Title != "T" || c.Body != "B" {
		t.Errorf("copy = %+v, %v", c, ok)
	}
	if _, ok := snap.Copy(gone.URL); ok {
		t.Error("a NotFound entry is in the snapshot")
	}
}

func TestProviderSnapshotOfAnUnreadableCacheIsEmptyWithTheError(t *testing.T) {
	g := newRig(t)
	if err := os.MkdirAll(filepath.Join(g.root, ".loremason", "cache"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(g.root, ".loremason", "cache", "issues"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	snap, err := (&Provider{r: g.r}).Snapshot()
	if err == nil {
		t.Fatal("no error")
	}
	if snap.Hash() != "" {
		t.Errorf("snapshot not empty: %q", snap.Hash())
	}
}

func TestRunReportWordsEachNoticeAsNoticeStringDoes(t *testing.T) {
	notices := []Notice{
		{Kind: Stale, Age: 3 * time.Hour, Why: "gh isn't logged in"},
		{Kind: NeverFetched, Why: "why"},
		{Kind: NotFound, Age: time.Hour},
		{Kind: Off, Age: time.Hour, Why: "off"},
		{Kind: NotAnAddress},
	}
	run := &Run{Shown: map[string]Shown{}}
	for i, n := range notices {
		run.Shown[string(rune('a'+i))] = Shown{Title: "T", Notice: n}
	}
	rep := run.Report()
	for i, n := range notices {
		if got := rep.Shown[string(rune('a'+i))].Notice; got != n.String() || got == "" {
			t.Errorf("notice %d = %q, want %q", i, got, n.String())
		}
	}
}

func TestRunReportSetsClosedOnlyForClosed(t *testing.T) {
	run := &Run{Shown: map[string]Shown{
		"o": {Title: "O", State: tracker.Open, URL: "u", MovedFrom: "m", Body: "b"},
		"c": {State: tracker.Closed},
		"n": {},
	}, Wrote: true}
	rep := run.Report()
	if rep.Shown["o"].Closed || !rep.Shown["c"].Closed || rep.Shown["n"].Closed {
		t.Errorf("Closed: %+v", rep.Shown)
	}
	o := rep.Shown["o"]
	if o.State != "open" || o.Title != "O" || o.URL != "u" || o.MovedFrom != "m" || o.Body != "b" || o.Notice != "" {
		t.Errorf("open shown = %+v", o)
	}
	if !rep.Changed {
		t.Error("Changed not set from Wrote")
	}
}

func TestReportMarksNotFound(t *testing.T) {
	t.Run("Run.Report copies it", func(t *testing.T) {
		rep := (&Run{Shown: map[string]Shown{"n": {Title: "T", NotFound: true}, "f": {Title: "T", State: tracker.Open}}}).Report()
		if !rep.Shown["n"].NotFound || rep.Shown["f"].NotFound {
			t.Errorf("shown = %+v", rep.Shown)
		}
	})
	rows := []struct {
		name string
		show func(g *rig, p *Provider, ts []observe.Target) *observe.Report
	}{
		{"fresh entries", func(g *rig, p *Provider, ts []observe.Target) *observe.Report {
			return p.Refresh(context.Background(), ts, false)
		}},
		{"fetching off", func(g *rig, p *Provider, ts []observe.Target) *observe.Report {
			g.r.Settings.Off, g.r.Settings.OffWhy = true, "LOREMASON_ISSUES_FETCH=off"
			return p.Refresh(context.Background(), ts, true)
		}},
		{"held", func(g *rig, p *Provider, ts []observe.Target) *observe.Report {
			return p.Held(ts)
		}},
	}
	for _, c := range rows {
		t.Run(c.name, func(t *testing.T) {
			g := newRig(t)
			u1, u2 := issueURL("o/r", 1), issueURL("o/r", 2)
			put(t, g.root, issuecache.Entry{URL: u1, CurrentURL: u1, Result: issuecache.Found, CheckedAt: g.clock.Add(-time.Minute), Title: "Found one", State: tracker.Open})
			put(t, g.root, issuecache.Entry{URL: u2, CurrentURL: u2, Result: issuecache.NotFound, CheckedAt: g.clock.Add(-time.Minute), Title: "Kept title", State: tracker.Closed})
			ts := []observe.Target{target("task_a1a1a1", u1, fingerprint.FP{}), target("task_b2b2b2", u2, fingerprint.FP{})}
			rep := c.show(g, &Provider{r: g.r}, ts)
			wantCalls(t, g)
			if s := rep.Shown["task_a1a1a1"]; s.NotFound || s.State != "open" {
				t.Errorf("found %+v", s)
			}
			if s := rep.Shown["task_b2b2b2"]; !s.NotFound || s.State != "" || s.Closed || s.Title != "Kept title" || s.Notice == "" {
				t.Errorf("not found %+v", s)
			}
		})
	}
	t.Run("the tracker says not found", func(t *testing.T) {
		g := newRig(t)
		u1, u2 := issueURL("o/r", 1), issueURL("o/r", 2)
		g.issue(u1, "Found one", "b")
		g.fake.Errs[u2] = nil
		rep := (&Provider{r: g.r}).Refresh(context.Background(), []observe.Target{target("task_a1a1a1", u1, fingerprint.FP{}), target("task_b2b2b2", u2, fingerprint.FP{})}, false)
		if s := rep.Shown["task_a1a1a1"]; s.NotFound || s.State != "open" {
			t.Errorf("found %+v", s)
		}
		if s := rep.Shown["task_b2b2b2"]; !s.NotFound || s.State != "" {
			t.Errorf("not found %+v", s)
		}
		if g.entry(u2).Result != issuecache.NotFound {
			t.Errorf("entry result = %v", g.entry(u2).Result)
		}
	})
}

func TestRunReportKeepsFailureLinesBeforeWarnings(t *testing.T) {
	run := &Run{
		Shown:    map[string]Shown{},
		Failures: []*tracker.Error{{Kind: tracker.NotLoggedIn}},
		Warnings: []string{"the cache warning"},
		timeout:  time.Second,
	}
	rep := run.Report()
	lines := run.FailureLines()
	if len(rep.Warnings) != 2 || rep.Warnings[0] != lines[0] || rep.Warnings[1] != "the cache warning" {
		t.Errorf("Warnings = %q", rep.Warnings)
	}
}

func TestProviderDriftSaysWhyThereIsNoCopy(t *testing.T) {
	g := newRig(t)
	gone := issuecache.Entry{URL: issueURL("o/r", 2), Result: issuecache.NotFound, CheckedAt: time.Now().Add(-3 * time.Hour)}
	if err := issuecache.Write(g.root, gone); err != nil {
		t.Fatal(err)
	}
	rows := []struct {
		name     string
		url      string
		notFound bool
		words    string
	}{
		{"no entry", issueURL("o/r", 1), false, "the issue isn't in this checkout's cache"},
		{"not found entry", gone.URL, true, "the issue couldn't be found or read (checked 3h ago)"},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			d, err := (&Provider{r: g.r}).Drift(r.url, fingerprint.FP{})
			var nc *observe.NoCopyError
			if d != nil || !errors.As(err, &nc) {
				t.Fatalf("Drift = %+v, %v; want a NoCopyError", d, err)
			}
			if nc.URL != r.url || nc.NotFound != r.notFound || nc.Words != r.words {
				t.Errorf("NoCopyError = %+v", nc)
			}
		})
	}
}

func TestProviderDriftMapsTheCopies(t *testing.T) {
	g := newRig(t)
	acked := fpIssue("Old", "o")
	e := issuecache.Entry{URL: issueURL("o/r", 1), CurrentURL: issueURL("o/r", 1), Result: issuecache.Found, CheckedAt: time.Now().Add(-time.Hour), Title: "New", Body: "n", State: tracker.Open, FP: fpIssue("New", "n"),
		Acknowledged: &issuecache.Copy{FP: acked, Title: "Old", Body: "o", FetchedAt: t0}}
	if err := issuecache.Write(g.root, e); err != nil {
		t.Fatal(err)
	}
	d, err := (&Provider{r: g.r}).Drift(e.URL, acked)
	if err != nil || d == nil {
		t.Fatalf("Drift = %+v, %v", d, err)
	}
	if d.URL != e.URL || d.Current.Title != "New" || d.Current.FP != e.FP || d.Acknowledged == nil || d.Acknowledged.Title != "Old" || d.Age < time.Hour {
		t.Errorf("Drift = %+v", d)
	}
}

const driftURL = "https://github.com/o/r/issues/1"

func fpOf(t *testing.T, hex string) fingerprint.FP {
	t.Helper()
	f, err := fingerprint.Parse("fp1:" + hex)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func put(t *testing.T, root string, e issuecache.Entry) {
	t.Helper()
	if err := issuecache.Write(root, e); err != nil {
		t.Fatal(err)
	}
}

func foundCopy(t *testing.T, hex string) issuecache.Entry {
	return issuecache.Entry{
		URL: driftURL, CurrentURL: driftURL, Result: issuecache.Found,
		CheckedAt: time.Now().Add(-time.Hour), Title: "T " + hex, Body: "B " + hex,
		State: tracker.Open, FP: fpOf(t, hex),
	}
}

func TestProviderDrift(t *testing.T) {
	a, b := "aaaaaaaaaaaa", "bbbbbbbbbbbb"
	drift := func(t *testing.T, root string) (*observe.Drift, error) {
		return NewProvider(root, nil, Settings{}).Drift(driftURL, fpOf(t, a))
	}
	t.Run("changed since acknowledged", func(t *testing.T) {
		root := testws.New(t, nil).Root
		e := foundCopy(t, b)
		e.Acknowledged = &issuecache.Copy{FP: fpOf(t, a), Title: "T " + a, Body: "B " + a}
		put(t, root, e)
		got, err := drift(t, root)
		if err != nil || got == nil {
			t.Fatal(got, err)
		}
		if got.Current.FP != fpOf(t, b) || got.Acknowledged == nil || got.Acknowledged.FP != fpOf(t, a) {
			t.Errorf("got %+v", got)
		}
		if got.Age < time.Hour || got.URL != driftURL {
			t.Errorf("age/url = %v %q", got.Age, got.URL)
		}
	})
	t.Run("fresh checkout", func(t *testing.T) {
		root := testws.New(t, nil).Root
		put(t, root, foundCopy(t, b))
		got, err := drift(t, root)
		if err != nil || got == nil || got.Acknowledged != nil {
			t.Errorf("got %+v, %v", got, err)
		}
	})
	t.Run("current is acknowledged", func(t *testing.T) {
		root := testws.New(t, nil).Root
		put(t, root, foundCopy(t, a))
		got, err := drift(t, root)
		if err != nil || got == nil || got.Acknowledged == nil || got.Acknowledged.Title != "T "+a {
			t.Errorf("got %+v, %v", got, err)
		}
	})
	t.Run("moved issue uses current url", func(t *testing.T) {
		root := testws.New(t, nil).Root
		e := foundCopy(t, a)
		e.CurrentURL = "https://github.com/o/r2/issues/9"
		put(t, root, e)
		got, _ := drift(t, root)
		if got == nil || got.URL != e.CurrentURL {
			t.Errorf("got %+v", got)
		}
	})
	t.Run("no entry", func(t *testing.T) {
		got, err := drift(t, testws.New(t, nil).Root)
		var nc *observe.NoCopyError
		if got != nil || !errors.As(err, &nc) || nc.NotFound {
			t.Errorf("got %+v, %v", got, err)
		}
	})
	t.Run("not found entry", func(t *testing.T) {
		root := testws.New(t, nil).Root
		e := foundCopy(t, a)
		e.Result = issuecache.NotFound
		put(t, root, e)
		got, err := drift(t, root)
		var nc *observe.NoCopyError
		if got != nil || !errors.As(err, &nc) || !nc.NotFound {
			t.Errorf("got %+v, %v", got, err)
		}
	})
}

func TestProviderAddress(t *testing.T) {
	g := newRig(t)
	p := &Provider{r: g.r}
	for _, c := range []struct {
		in, url string
		ok      bool
	}{
		{issueURL("o/r", 1), issueURL("o/r", 1), true},
		{issueURL("o/r", 1) + "/", issueURL("o/r", 1), true},
		{"https://github.com/o/r/pull/1", "", false},
		{"alpha", "", false},
	} {
		url, ok := p.Address(c.in)
		if url != c.url || ok != c.ok {
			t.Errorf("Address(%q) = %q, %v; want %q, %v", c.in, url, ok, c.url, c.ok)
		}
	}
	wantCalls(t, g)
}
