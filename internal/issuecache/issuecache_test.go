package issuecache

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/fingerprint"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/internal/tracker"
)

func fp(t *testing.T, s string) fingerprint.FP {
	t.Helper()
	f, err := fingerprint.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func entry(t *testing.T, url, hex string) Entry {
	return Entry{
		URL: url, CurrentURL: url, Result: Found,
		CheckedAt: time.Date(2026, 12, 1, 10, 0, 0, 123, time.UTC),
		UpdatedAt: time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC),
		Title:     "T " + hex, Body: "B " + hex, State: tracker.Open,
		FP: fp(t, "fp1:"+hex),
	}
}

func mustWrite(t *testing.T, root string, e Entry) {
	t.Helper()
	if err := Write(root, e); err != nil {
		t.Fatal(err)
	}
}

func mustRead(t *testing.T, root string) *Snapshot {
	t.Helper()
	s, err := Read(root)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestWriteReadRoundTrips(t *testing.T) {
	root := t.TempDir()
	plain := entry(t, "https://github.com/o/r/issues/1", "aaaaaaaaaaaa")
	plain.CurrentURL = "https://github.com/o/r2/issues/9"
	acked := entry(t, "https://github.com/o/r/issues/2", "bbbbbbbbbbbb")
	acked.State = tracker.Closed
	acked.Acknowledged = &Copy{FP: fp(t, "fp1:cccccccccccc"), Title: "old", Body: "older", FetchedAt: time.Date(2026, 11, 1, 1, 2, 3, 4, time.UTC)}
	mustWrite(t, root, plain)
	mustWrite(t, root, acked)
	s := mustRead(t, root)
	for _, want := range []Entry{plain, acked} {
		got, ok := s.Entry(want.URL)
		if !ok {
			t.Fatalf("no entry for %s", want.URL)
		}
		if got.URL != want.URL || got.CurrentURL != want.CurrentURL || got.Result != want.Result ||
			!got.CheckedAt.Equal(want.CheckedAt) || !got.UpdatedAt.Equal(want.UpdatedAt) ||
			got.Title != want.Title || got.Body != want.Body || got.State != want.State || got.FP != want.FP {
			t.Errorf("round trip: got %+v, want %+v", got, want)
		}
		if (got.Acknowledged == nil) != (want.Acknowledged == nil) {
			t.Fatalf("Acknowledged nil-ness differs: %+v", got.Acknowledged)
		}
		if a, w := got.Acknowledged, want.Acknowledged; a != nil && (a.FP != w.FP || a.Title != w.Title || a.Body != w.Body || !a.FetchedAt.Equal(w.FetchedAt)) {
			t.Errorf("Acknowledged: got %+v, want %+v", a, w)
		}
	}
	if _, ok := s.Entry("https://github.com/o/r/issues/3"); ok {
		t.Error("entry for an unwritten URL")
	}
}

func TestWriteReplacesTheSameIssue(t *testing.T) {
	root := t.TempDir()
	e := entry(t, "https://github.com/o/r/issues/1", "aaaaaaaaaaaa")
	mustWrite(t, root, e)
	e.Title = "new"
	mustWrite(t, root, e)
	if got, _ := mustRead(t, root).Entry(e.URL); got.Title != "new" {
		t.Errorf("Title = %q", got.Title)
	}
}

func TestNilSnapshotIsEmpty(t *testing.T) {
	var s *Snapshot
	if _, ok := s.Entry("x"); ok {
		t.Error("nil snapshot has an entry")
	}
	if len(s.Observed()) != 0 || s.ContentHash() != "" {
		t.Error("nil snapshot isn't empty")
	}
}

func TestReadMissingDirIsEmpty(t *testing.T) {
	s := mustRead(t, t.TempDir())
	if len(s.Observed()) != 0 {
		t.Error("expected empty snapshot")
	}
}

func TestReadOfAnUnreadableCacheIsEmptyWithTheError(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".loremason", "cache"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir(root), []byte("not a folder"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := Read(root)
	if err == nil {
		t.Error("no error for a cache that is a plain file")
	}
	if s == nil || len(s.Observed()) != 0 || s.ContentHash() != "" {
		t.Errorf("snapshot isn't empty: %+v", s)
	}
}

func TestReadSkipsFilesThatCountAsNeverFetched(t *testing.T) {
	root := t.TempDir()
	good := entry(t, "https://github.com/o/r/issues/1", "aaaaaaaaaaaa")
	mustWrite(t, root, good)
	d := dir(root)
	other := "https://github.com/o/r/issues/2"
	write := func(n, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(d, n), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(name(other), "{not json")
	v2 := "https://github.com/o/r/issues/3"
	write(name(v2), `{"version":2,"url":"`+v2+`","result":"found","fp":"fp1:aaaaaaaaaaaa"}`)
	badFP := "https://github.com/o/r/issues/4"
	write(name(badFP), `{"version":1,"url":"`+badFP+`","result":"found","fp":"nope"}`)
	wrong := "https://github.com/o/r/issues/5"
	write(name("https://github.com/o/r/issues/6"), `{"version":1,"url":"`+wrong+`","result":"found","fp":"fp1:aaaaaaaaaaaa"}`)
	write("."+name(good.URL)+".x.tmp", `{"version":1,"url":"https://github.com/o/r/issues/7","result":"found","fp":"fp1:aaaaaaaaaaaa"}`)
	write("notes.json", `{}`)
	s := mustRead(t, root)
	if len(s.entries) != 1 {
		t.Errorf("entries = %v, want only the good one", s.entries)
	}
	if _, ok := s.Entry(good.URL); !ok {
		t.Error("good entry missing")
	}
}

func TestObservedHasFoundEntriesOnly(t *testing.T) {
	root := t.TempDir()
	f := entry(t, "https://github.com/o/r/issues/1", "aaaaaaaaaaaa")
	nf := entry(t, "https://github.com/o/r/issues/2", "bbbbbbbbbbbb")
	nf.Result = NotFound
	mustWrite(t, root, f)
	mustWrite(t, root, nf)
	obs := mustRead(t, root).Observed()
	if len(obs) != 1 || obs[f.URL] != f.FP {
		t.Errorf("Observed = %v", obs)
	}
}

func TestContentHash(t *testing.T) {
	root := t.TempDir()
	if h := mustRead(t, root).ContentHash(); h != "" {
		t.Errorf("empty cache hash = %q", h)
	}
	e := entry(t, "https://github.com/o/r/issues/1", "aaaaaaaaaaaa")
	mustWrite(t, root, e)
	h1 := mustRead(t, root).ContentHash()
	if h1 == "" {
		t.Fatal("hash empty with a Found entry")
	}
	e.Title, e.Body, e.CheckedAt = "other", "other", e.CheckedAt.Add(time.Hour)
	mustWrite(t, root, e)
	if h := mustRead(t, root).ContentHash(); h != h1 {
		t.Error("hash changed with the same FP")
	}
	nf := entry(t, "https://github.com/o/r/issues/2", "bbbbbbbbbbbb")
	nf.Result = NotFound
	mustWrite(t, root, nf)
	if h := mustRead(t, root).ContentHash(); h != h1 {
		t.Error("hash changed with a NotFound entry")
	}
	e.FP = fp(t, "fp1:dddddddddddd")
	mustWrite(t, root, e)
	if h := mustRead(t, root).ContentHash(); h == h1 {
		t.Error("hash didn't change with a new FP")
	}
}

const issueURL = "https://github.com/o/r/issues/1"

func driftWorkspace(t *testing.T) *testws.Workspace {
	rec := func(id, title string, lines ...string) string {
		s := "---\nid: " + id + "\ntitle: " + title + "\n"
		for _, l := range lines {
			s += l + "\n"
		}
		return s + "created: 2026-11-22\n---\n\nBody.\n"
	}
	return testws.New(t, map[string]string{
		"artifact/art_a1a1a1.md": rec("art_a1a1a1", "Issue", "kind: issue", "url: "+issueURL),
		"task/task_x1x1x1.md":    rec("task_x1x1x1", "Task", "tracked_in: [art_a1a1a1]", `issue_fp: "fp1:aaaaaaaaaaaa"`),
		"plan/plan_k2x8wd.md":    rec("plan_k2x8wd", "Plan", "status: accepted", "derived_from: task_x1x1x1"),
	})
}

func planDrifted(t *testing.T, g *graph.Graph) bool {
	t.Helper()
	for _, e := range g.Node("plan_k2x8wd").Outgoing {
		if e.Name == "derived_from" {
			return e.Concerns().Has(graph.Drifted)
		}
	}
	t.Fatal("no derived_from edge")
	return false
}

func TestObserveMakesALinkDrifted(t *testing.T) {
	w := driftWorkspace(t)
	g := w.Load()
	if planDrifted(t, g) {
		t.Fatal("drifted before anything was observed")
	}
	mustWrite(t, w.Root, entry(t, issueURL, "bbbbbbbbbbbb"))
	snap, err := Observe(w.Root, g)
	if err != nil {
		t.Fatal(err)
	}
	if snap == nil || !planDrifted(t, g) {
		t.Error("link isn't drifted after observing another FP")
	}
	mustWrite(t, w.Root, entry(t, issueURL, "aaaaaaaaaaaa"))
	if _, err := Observe(w.Root, g); err != nil {
		t.Fatal(err)
	}
	if planDrifted(t, g) {
		t.Error("link still drifted after observing the acknowledged FP")
	}
}

// TestOverlappingWritersLeaveWholeEntries has writers and a reader run at
// once; every entry the reader sees has the title written with its FP.
func TestOverlappingWritersLeaveWholeEntries(t *testing.T) {
	root := t.TempDir()
	hexes := []string{"aaaaaaaaaaaa", "bbbbbbbbbbbb", "cccccccccccc", "dddddddddddd"}
	stop := make(chan struct{})
	readerDone := make(chan struct{})
	errs := make(chan error, 1000)
	go func() {
		defer close(readerDone)
		for {
			select {
			case <-stop:
				return
			default:
			}
			s, err := Read(root)
			if err != nil {
				errs <- err
				return
			}
			for _, e := range s.entries {
				if e.Title != "T "+e.FP.Hex[:12] || e.Body != "B "+e.FP.Hex {
					errs <- fmt.Errorf("torn entry %+v", e)
					return
				}
			}
		}
	}()
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				h := hexes[(g+i)%len(hexes)]
				url := fmt.Sprintf("https://github.com/o/r/issues/%d", (g+i)%3)
				if i%2 == 0 {
					url = "https://github.com/o/r/issues/shared"
				}
				e := Entry{URL: url, CurrentURL: url, Result: Found, Title: "T " + h, Body: "B " + h,
					State: tracker.Open, FP: fingerprint.FP{Method: 1, Hex: h}}
				if err := Write(root, e); err != nil {
					errs <- err
					return
				}
			}
		}()
	}
	wg.Wait()
	close(stop)
	<-readerDone
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if len(mustRead(t, root).entries) == 0 {
		t.Error("no entries after the writes")
	}
}

func TestEntryCurrentAndCopyFor(t *testing.T) {
	a, b, c := fp(t, "fp1:"+"aaaaaaaaaaaa"), fp(t, "fp1:"+"bbbbbbbbbbbb"), fp(t, "fp1:"+"cccccccccccc")
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	e := Entry{Result: Found, CheckedAt: at, Title: "T", Body: "B", FP: b,
		Acknowledged: &Copy{FP: a, Title: "old"}}
	if cur := e.Current(); cur.FP != b || cur.Title != "T" || cur.Body != "B" || !cur.FetchedAt.Equal(at) {
		t.Fatalf("current %+v", cur)
	}
	if got := e.CopyFor(b); got == nil || got.Title != "T" {
		t.Fatalf("CopyFor(current) = %+v", got)
	}
	if got := e.CopyFor(a); got == nil || got.Title != "old" {
		t.Fatalf("CopyFor(kept) = %+v", got)
	}
	if got := e.CopyFor(c); got != nil {
		t.Fatalf("CopyFor(other) = %+v", got)
	}
	e.Result = NotFound
	if got := e.CopyFor(b); got != nil {
		t.Fatalf("a NotFound entry's content isn't a copy: %+v", got)
	}
}

func TestEntryLocation(t *testing.T) {
	canon := func(u string) string { return strings.TrimSuffix(strings.SplitN(u, "?", 2)[0], "/") }
	const cur = "https://github.com/o/r/issues/1"
	e := Entry{Result: Found, CurrentURL: cur}
	for _, g := range []string{cur, cur + "/", cur + "?x=1", "https://github.com/O/R/issues/1"} {
		if u, from := e.Location(g, canon); u != g || from != "" {
			t.Errorf("%s: got %q, %q; not a move", g, u, from)
		}
	}
	const old = "https://github.com/o/old/issues/9"
	if u, from := e.Location(old, canon); u != cur || from != old {
		t.Errorf("moved: got %q, %q", u, from)
	}
	e.Result = NotFound
	if u, from := e.Location(old, canon); u != old || from != "" {
		t.Errorf("NotFound: got %q, %q", u, from)
	}
}
