package issues

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/fingerprint"
	"github.com/andycondon/loremason/internal/observe"
	"github.com/andycondon/loremason/packs/foreman/issuecache"
	"github.com/andycondon/loremason/packs/foreman/tracker"
	"github.com/andycondon/loremason/packs/foreman/tracker/trackertest"
)

var t0 = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

func issueURL(repo string, n int) string {
	return fmt.Sprintf("https://github.com/%s/issues/%d", repo, n)
}

type rig struct {
	t     *testing.T
	root  string
	fake  *trackertest.Fake
	clock time.Time
	r     *Refresher
}

func newRig(t *testing.T) *rig {
	g := &rig{t: t, root: t.TempDir(), fake: trackertest.New(), clock: t0.Add(24 * time.Hour)}
	g.r = &Refresher{Root: g.root, Tracker: g.fake, Settings: Settings{
		Expiry: 5 * time.Minute, Timeout: time.Second,
		Now: func() time.Time { return g.clock },
	}}
	return g
}

func (g *rig) issue(u, title, body string) tracker.Issue {
	i := tracker.Issue{Ref: tracker.Ref{URL: u}, Title: title, Body: body, State: tracker.Open, Updated: t0}
	g.fake.Issues[u] = i
	return i
}

func target(id, u string, acked fingerprint.FP) observe.Target {
	return observe.Target{ID: id, Title: "Frozen " + id, URL: u, Acknowledged: acked}
}

func (g *rig) refresh(force bool, ts ...observe.Target) *Run {
	return g.r.Refresh(context.Background(), ts, force)
}

func (g *rig) entry(u string) issuecache.Entry {
	g.t.Helper()
	s, err := issuecache.Read(g.root)
	if err != nil {
		g.t.Fatal(err)
	}
	e, ok := s.Entry(u)
	if !ok {
		g.t.Fatalf("no cache entry for %s", u)
	}
	return e
}

func (g *rig) calls() []string {
	var out []string
	for _, c := range g.fake.Calls {
		out = append(out, fmt.Sprintf("%s%d", c.Op, len(c.Refs)))
	}
	return out
}

func wantCalls(t *testing.T, g *rig, want ...string) {
	t.Helper()
	got := g.calls()
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("calls = %v, want %v", got, want)
	}
}

func fpIssue(title, body string) fingerprint.FP {
	return tracker.Issue{Title: title, Body: body}.Fingerprint()
}

func TestRefreshFreshAndForce(t *testing.T) {
	g := newRig(t)
	u := issueURL("o/r", 1)
	g.issue(u, "One", "body")
	tk := target("task_a1a1a1", u, fingerprint.FP{})
	g.refresh(false, tk)
	wantCalls(t, g, "Updated1")
	g.fake.Reset()

	g.clock = g.clock.Add(time.Minute)
	edited := g.issue(u, "Edited", "body")
	edited.Updated = t0.Add(time.Minute)
	g.fake.Issues[u] = edited
	run := g.refresh(false, tk)
	wantCalls(t, g)
	if got := run.Shown[tk.ID]; got.Title != "One" || got.Notice.Kind != NoNotice {
		t.Fatalf("shown %+v", got)
	}

	run = g.refresh(true, tk)
	if got := run.Shown[tk.ID].Title; got != "Edited" {
		t.Fatalf("forced title %q", got)
	}
	if len(g.fake.Calls) == 0 {
		t.Fatal("force made no calls")
	}
}

func TestRefreshLongerExpiry(t *testing.T) {
	g := newRig(t)
	g.r.Settings.Expiry = 30 * time.Minute
	u := issueURL("o/r", 1)
	g.issue(u, "One", "b")
	tk := target("task_a1a1a1", u, fingerprint.FP{})
	g.refresh(false, tk)
	g.fake.Reset()
	g.clock = g.clock.Add(10 * time.Minute)
	g.refresh(false, tk)
	wantCalls(t, g)
}

func TestRefreshOnlyChangedAreFetched(t *testing.T) {
	g := newRig(t)
	var ts []observe.Target
	for i := 1; i <= 3; i++ {
		u := issueURL("o/r", i)
		g.issue(u, fmt.Sprintf("T%d", i), "b")
		ts = append(ts, target(fmt.Sprintf("task_a%d", i), u, fingerprint.FP{}))
	}
	g.refresh(false, ts...)
	g.fake.Reset()
	g.clock = g.clock.Add(time.Hour)
	moved := g.fake.Issues[issueURL("o/r", 2)]
	moved.Updated = t0.Add(time.Hour)
	moved.Title = "T2 edited"
	g.fake.Issues[moved.Ref.URL] = moved
	run := g.refresh(false, ts...)
	wantCalls(t, g, "Updated3", "Get1")
	if run.Shown["task_a2"].Title != "T2 edited" || run.Shown["task_a1"].Title != "T1" {
		t.Fatalf("shown %+v", run.Shown)
	}
}

func TestRefreshAcknowledgedCopy(t *testing.T) {
	g := newRig(t)
	u := issueURL("o/r", 1)
	g.issue(u, "First", "b")
	tk := target("task_a1a1a1", u, fingerprint.FP{})
	run := g.refresh(false, tk)
	first := fpIssue("First", "b")
	if len(run.FirstAcks) != 1 || run.FirstAcks[0].ID != tk.ID || run.FirstAcks[0].FP != first {
		t.Fatalf("FirstAcks %+v", run.FirstAcks)
	}
	if a := g.entry(u).Acknowledged; a == nil || a.FP != first || a.Title != "First" {
		t.Fatalf("acknowledged %+v", a)
	}

	// An unchanged check keeps the acknowledged copy.
	tk.Acknowledged = first
	g.clock = g.clock.Add(time.Hour)
	run = g.refresh(false, tk)
	if len(run.FirstAcks) != 0 {
		t.Fatalf("run %+v", run)
	}
	if a := g.entry(u).Acknowledged; a == nil || a.FP != first {
		t.Fatalf("acknowledged %+v", a)
	}

	// An edit keeps the first copy as the acknowledged one.
	g.clock = g.clock.Add(time.Hour)
	edited := g.fake.Issues[u]
	edited.Title, edited.Updated = "Second", t0.Add(time.Hour)
	g.fake.Issues[u] = edited
	g.refresh(false, tk)
	e := g.entry(u)
	if e.FP != fpIssue("Second", "b") || e.Acknowledged == nil || e.Acknowledged.Title != "First" {
		t.Fatalf("entry %+v", e)
	}

	// recheck -m moves the acknowledged FP to B while the cache holds B as current;
	// a later edit to C keeps B as the acknowledged copy.
	tk.Acknowledged = fpIssue("Second", "b")
	g.clock = g.clock.Add(time.Hour)
	g.refresh(false, tk)
	if a := g.entry(u).Acknowledged; a == nil || a.Title != "Second" {
		t.Fatalf("acknowledged after recheck %+v", a)
	}
	g.clock = g.clock.Add(time.Hour)
	edited = g.fake.Issues[u]
	edited.Title, edited.Updated = "Third", t0.Add(2*time.Hour)
	g.fake.Issues[u] = edited
	g.refresh(false, tk)
	e = g.entry(u)
	if e.Title != "Third" || e.Acknowledged == nil || e.Acknowledged.Title != "Second" {
		t.Fatalf("entry %+v", e)
	}
	ack, err := NewProvider(g.root, g.fake, g.r.Settings).Drift(u, tk.Acknowledged)
	if err != nil || ack == nil || ack.Acknowledged == nil || ack.Acknowledged.Title != "Second" || ack.Current.Title != "Third" {
		t.Fatalf("ack %+v err %v", ack, err)
	}

	// A different acknowledged FP than anything held drops the copy.
	tk.Acknowledged = fpIssue("Other", "b")
	g.clock = g.clock.Add(time.Hour)
	g.refresh(false, tk)
	if a := g.entry(u).Acknowledged; a != nil {
		t.Fatalf("acknowledged %+v", a)
	}
}

func TestRefreshLabelsOrCommentsFlagNothing(t *testing.T) {
	g := newRig(t)
	u := issueURL("o/r", 1)
	g.issue(u, "T", "b")
	tk := target("task_a1a1a1", u, fingerprint.FP{})
	g.refresh(false, tk)
	g.fake.Reset()
	g.clock = g.clock.Add(time.Hour)
	i := g.fake.Issues[u]
	i.Updated = t0.Add(time.Hour)
	g.fake.Issues[u] = i
	tk.Acknowledged = fpIssue("T", "b")
	run := g.refresh(false, tk)
	wantCalls(t, g, "Updated1", "Get1")
	if g.entry(u).FP != fpIssue("T", "b") {
		t.Fatalf("run %+v", run)
	}
	if !g.entry(u).UpdatedAt.Equal(t0.Add(time.Hour)) {
		t.Fatal("UpdatedAt not moved")
	}
}

func TestRefreshTransferIsFollowed(t *testing.T) {
	g := newRig(t)
	oldU, newU := issueURL("o/old", 1), issueURL("o/new", 7)
	g.issue(oldU, "T", "b")
	tk := target("task_a1a1a1", oldU, fingerprint.FP{})
	g.refresh(false, tk)
	g.fake.Reset()
	delete(g.fake.Issues, oldU)
	g.issue(newU, "T", "b")
	g.fake.Transfers[oldU] = newU
	g.clock = g.clock.Add(time.Hour)
	run := g.refresh(false, tk)
	wantCalls(t, g, "Updated1", "Get1")
	if e := g.entry(oldU); e.CurrentURL != newU {
		t.Fatalf("entry %+v", e)
	}
	if s := run.Shown[tk.ID]; s.URL != newU || s.MovedFrom != oldU {
		t.Fatalf("shown %+v", s)
	}
	g.fake.Reset()
	g.clock = g.clock.Add(time.Hour)
	g.refresh(false, tk)
	if len(g.fake.Calls) == 0 || g.fake.Calls[0].Op != "Updated" || g.fake.Calls[0].Refs[0] != newU {
		t.Fatalf("calls %+v", g.fake.Calls)
	}
}

func TestRefreshNotFound(t *testing.T) {
	g := newRig(t)
	u := issueURL("o/r", 1)
	g.issue(u, "Title", "b")
	tk := target("task_a1a1a1", u, fingerprint.FP{})
	g.refresh(false, tk)
	delete(g.fake.Issues, u)
	g.clock = g.clock.Add(time.Hour)
	run := g.refresh(false, tk)
	if s := run.Shown[tk.ID]; s.Notice.Kind != NotFound || s.Title != "Title" || s.State != "" || s.HasContent() {
		t.Fatalf("shown %+v", s)
	}
	if g.entry(u).Result != issuecache.NotFound {
		t.Fatalf("run %+v", run)
	}
	g.fake.Reset()
	g.clock = g.clock.Add(time.Minute)
	run = g.refresh(false, tk)
	wantCalls(t, g)
	if s := run.Shown[tk.ID]; s.Notice.Kind != NotFound || s.Title != "Title" {
		t.Fatalf("shown %+v", s)
	}

	// Resolved by Updated with the same updatedAt: content is asked, so it ends Found.
	g.issue(u, "Title", "b")
	g.clock = g.clock.Add(time.Hour)
	run = g.refresh(false, tk)
	wantCalls(t, g, "Updated1")
	if e := g.entry(u); e.Result != issuecache.Found || e.Title != "Title" {
		t.Fatalf("entry %+v", e)
	}
	if run.Shown[tk.ID].Notice.Kind != NoNotice {
		t.Fatalf("run %+v", run)
	}
}

func TestRefreshNotFoundNeverFetched(t *testing.T) {
	g := newRig(t)
	u := issueURL("o/r", 1)
	g.fake.Errs[u] = nil
	tk := target("task_a1a1a1", u, fingerprint.FP{})
	run := g.refresh(false, tk)
	s := run.Shown[tk.ID]
	if s.Notice.Kind != NotFound || s.Title != "Frozen task_a1a1a1" || len(run.FirstAcks) != 0 {
		t.Fatalf("run %+v", run)
	}
}

func TestRefreshFailuresShowStale(t *testing.T) {
	for _, kind := range []tracker.ErrorKind{tracker.Unreachable, tracker.RateLimited} {
		t.Run(kind.String(), func(t *testing.T) {
			g := newRig(t)
			u1, u2 := issueURL("o/r", 1), issueURL("o/r", 2)
			g.issue(u1, "One", "b")
			g.issue(u2, "Two", "b")
			ts := []observe.Target{target("task_a1", u1, fingerprint.FP{}), target("task_a2", u2, fingerprint.FP{})}
			g.refresh(false, ts...)
			before := g.entry(u1)
			g.fake.Reset()
			g.clock = g.clock.Add(time.Hour)
			g.fake.Errs["Updated"] = &tracker.Error{Kind: kind}
			run := g.refresh(false, ts...)
			wantCalls(t, g, "Updated2")
			s := run.Shown["task_a1"]
			if s.Notice.Kind != Stale || s.Notice.Age != time.Hour || s.Notice.Why != kind.String() || s.Title != "One" {
				t.Fatalf("shown %+v", s)
			}
			if len(run.Failures) != 1 || run.Failures[0].Kind != kind {
				t.Fatalf("failures %+v", run.Failures)
			}
			if after := g.entry(u1); !after.CheckedAt.Equal(before.CheckedAt) {
				t.Fatal("cache written on failure")
			}
		})
	}
}

func TestRefreshRateLimitStopsGets(t *testing.T) {
	g := newRig(t)
	u1, u2 := issueURL("o/r", 1), issueURL("o/r", 2)
	g.issue(u1, "One", "b")
	g.issue(u2, "Two", "b")
	ts := []observe.Target{target("task_a1", u1, fingerprint.FP{}), target("task_a2", u2, fingerprint.FP{})}
	g.refresh(false, ts...)
	g.fake.Reset()
	g.clock = g.clock.Add(time.Hour)
	for _, u := range []string{u1, u2} {
		i := g.fake.Issues[u]
		i.Updated = t0.Add(time.Hour)
		g.fake.Issues[u] = i
	}
	g.fake.Errs["Get"] = &tracker.Error{Kind: tracker.RateLimited}
	run := g.refresh(false, ts...)
	// The Get for u1 is rate limited, so u2 gets no Get.
	wantCalls(t, g, "Updated2", "Get1")
	if run.Shown["task_a2"].Notice.Kind != Stale || run.Shown["task_a2"].Notice.Why != tracker.RateLimited.String() {
		t.Fatalf("shown %+v", run.Shown["task_a2"])
	}
}

func TestRefreshTwoReposOneFails(t *testing.T) {
	g := newRig(t)
	a, b := issueURL("o/a", 1), issueURL("o/b", 1)
	g.issue(a, "A", "b")
	g.issue(b, "B", "b")
	ts := []observe.Target{target("task_a1", a, fingerprint.FP{}), target("task_a2", b, fingerprint.FP{})}
	g.refresh(false, ts...)
	g.fake.Reset()
	g.clock = g.clock.Add(time.Hour)
	for _, u := range []string{a, b} {
		i := g.fake.Issues[u]
		i.Updated, i.Title = t0.Add(time.Hour), "new "+i.Title
		g.fake.Issues[u] = i
	}
	g.fake.Errs[a] = errors.New("boom")
	run := g.refresh(false, ts...)
	wantCalls(t, g, "Updated1", "Updated1", "Get1")
	if g.fake.Calls[2].Refs[0] != b {
		t.Fatalf("calls %+v", g.fake.Calls)
	}
	if s := run.Shown["task_a1"]; s.Notice.Kind != Stale || s.Title != "A" {
		t.Fatalf("shown %+v", s)
	}
	if run.Shown["task_a2"].Title != "new B" {
		t.Fatalf("shown %+v", run.Shown["task_a2"])
	}
}

func TestRefreshTwoReposDifferentKinds(t *testing.T) {
	g := newRig(t)
	a, b := issueURL("o/a", 1), issueURL("o/b", 1)
	g.issue(a, "A", "b")
	g.issue(b, "B", "b")
	ts := []observe.Target{target("task_a1", a, fingerprint.FP{}), target("task_a2", b, fingerprint.FP{})}
	g.refresh(false, ts...)
	g.clock = g.clock.Add(time.Hour)
	g.fake.Errs[a] = &tracker.Error{Kind: tracker.Unreachable}
	g.fake.Errs[b] = &tracker.Error{Kind: tracker.NotLoggedIn}
	run := g.refresh(false, ts...)
	if run.Shown["task_a1"].Notice.Why != tracker.Unreachable.String() {
		t.Fatalf("a: %+v", run.Shown["task_a1"])
	}
	if run.Shown["task_a2"].Notice.Why != tracker.NotLoggedIn.String() {
		t.Fatalf("b: %+v", run.Shown["task_a2"])
	}
	if len(run.Failures) != 2 {
		t.Fatalf("failures %+v", run.Failures)
	}
}

func TestRefreshNeverFetchedUnreachable(t *testing.T) {
	g := newRig(t)
	u := issueURL("o/r", 1)
	g.fake.Errs["Updated"] = &tracker.Error{Kind: tracker.Unreachable}
	tk := target("task_a1a1a1", u, fingerprint.FP{})
	run := g.refresh(false, tk)
	s := run.Shown[tk.ID]
	if s.Notice.Kind != NeverFetched || s.Title != "Frozen task_a1a1a1" || s.URL != u || s.Notice.Why != tracker.Unreachable.String() {
		t.Fatalf("shown %+v", s)
	}
}

func TestRefreshDeadline(t *testing.T) {
	g := newRig(t)
	g.r.Settings.Timeout = 50 * time.Millisecond
	u1, u2 := issueURL("o/r", 1), issueURL("o/r", 2)
	g.issue(u1, "One", "b")
	g.issue(u2, "Two", "b")
	ts := []observe.Target{target("task_a1", u1, fingerprint.FP{}), target("task_a2", u2, fingerprint.FP{})}
	g.fake.Block = true
	start := time.Now()
	run := g.refresh(false, ts...)
	if time.Since(start) > time.Second {
		t.Fatal("refresh held on")
	}
	wantCalls(t, g, "Updated2")
	const why = "GitHub couldn't be reached in time (50ms)"
	for _, id := range []string{"task_a1", "task_a2"} {
		if s := run.Shown[id]; s.Notice.Why != why || s.Notice.Kind != NeverFetched {
			t.Fatalf("%s: %+v", id, s)
		}
	}
}

func TestRefreshOff(t *testing.T) {
	g := newRig(t)
	g.r.Settings.Off, g.r.Settings.OffWhy = true, "LOREMASON_ISSUES_FETCH=off"
	u1, u2 := issueURL("o/r", 1), issueURL("o/r", 2)
	g.issue(u1, "One", "b")
	if err := issuecache.Write(g.root, issuecache.Entry{
		URL: u1, CurrentURL: u1, Result: issuecache.Found, CheckedAt: g.clock.Add(-time.Hour),
		Title: "Cached", State: tracker.Open,
	}); err != nil {
		t.Fatal(err)
	}
	u4 := issueURL("o/r", 4)
	if err := issuecache.Write(g.root, issuecache.Entry{
		URL: u4, Result: issuecache.NotFound, CheckedAt: g.clock.Add(-2 * time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	ts := []observe.Target{
		target("task_a1", u1, fingerprint.FP{}), target("task_a2", u2, fingerprint.FP{}),
		target("task_a3", "https://example.com/nope", fingerprint.FP{}),
		target("task_a4", u4, fingerprint.FP{}),
	}
	run := g.refresh(true, ts...)
	wantCalls(t, g)
	if s := run.Shown["task_a1"]; s.Notice.Kind != Off || s.Notice.Age != time.Hour || s.Title != "Cached" {
		t.Fatalf("a1 %+v", s)
	}
	if s := run.Shown["task_a2"]; s.Notice.Kind != Off || s.Notice.Age != 0 || s.Title != "Frozen task_a2" {
		t.Fatalf("a2 %+v", s)
	}
	if run.Shown["task_a3"].Notice.Kind != NotAnAddress {
		t.Fatalf("a3 %+v", run.Shown["task_a3"])
	}
	if s := run.Shown["task_a4"]; s.Notice.Kind != NotFound || !s.NotFound || s.Notice.Age != 2*time.Hour {
		t.Fatalf("a4 %+v", s)
	}
}

func TestRefreshBadAddress(t *testing.T) {
	g := newRig(t)
	u := issueURL("o/r", 1)
	g.issue(u, "One", "b")
	run := g.refresh(false, target("task_a1", "not a url", fingerprint.FP{}), target("task_a2", u, fingerprint.FP{}))
	wantCalls(t, g, "Updated1")
	if s := run.Shown["task_a1"]; s.Notice.Kind != NotAnAddress || s.Title != "Frozen task_a1" || s.URL != "not a url" {
		t.Fatalf("shown %+v", s)
	}
	if run.Shown["task_a2"].Title != "One" {
		t.Fatalf("shown %+v", run.Shown["task_a2"])
	}
}

func TestRefreshNotLoggedIn(t *testing.T) {
	g := newRig(t)
	u1, u2 := issueURL("o/a", 1), issueURL("o/b", 1)
	g.issue(u1, "A", "b")
	g.issue(u2, "B", "b")
	g.fake.Errs["Updated"] = &tracker.Error{Kind: tracker.NotLoggedIn}
	run := g.refresh(false, target("task_a1", u1, fingerprint.FP{}), target("task_a2", u2, fingerprint.FP{}))
	wantCalls(t, g, "Updated1")
	if len(run.Failures) != 1 || !strings.Contains(run.Failures[0].Error(), "gh auth login") {
		t.Fatalf("failures %+v", run.Failures)
	}
	if run.Shown["task_a2"].Notice.Why != tracker.NotLoggedIn.String() {
		t.Fatalf("shown %+v", run.Shown["task_a2"])
	}
}

func TestRefreshOverlapping(t *testing.T) {
	g := newRig(t)
	var ts []observe.Target
	for i := 1; i <= 3; i++ {
		u := issueURL("o/r", i)
		g.issue(u, fmt.Sprintf("T%d", i), "b")
		ts = append(ts, target(fmt.Sprintf("task_a%d", i), u, fingerprint.FP{}))
	}
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if run := g.refresh(true, ts...); len(run.Shown) != 3 {
				t.Errorf("shown %+v", run.Shown)
			}
		}()
	}
	wg.Wait()
	if _, err := issuecache.Read(g.root); err != nil {
		t.Fatal(err)
	}
	if e := g.entry(issueURL("o/r", 1)); e.Title != "T1" {
		t.Fatalf("entry %+v", e)
	}
}

func TestRefreshGraphURLVariantsAreNotMoves(t *testing.T) {
	g := newRig(t)
	canon := issueURL("o/r", 1)
	g.issue(canon, "One", "b")
	for _, u := range []string{canon + "/", canon + "?x=1"} {
		tk := target("task_a1a1a1", u, fingerprint.FP{})
		g.clock = g.clock.Add(time.Hour)
		run := g.refresh(true, tk)
		if s := run.Shown[tk.ID]; s.MovedFrom != "" || !s.HasContent() {
			t.Fatalf("%s: shown %+v", u, s)
		}
	}
}

func TestRefreshTimeoutZeroUsesDefault(t *testing.T) {
	g := newRig(t)
	g.r.Settings.Timeout = 0
	u := issueURL("o/r", 1)
	g.fake.Errs["Updated"] = &tracker.Error{Kind: tracker.NotReached}
	tk := target("task_a1a1a1", u, fingerprint.FP{})
	run := g.refresh(false, tk)
	if why := run.Shown[tk.ID].Notice.Why; !strings.HasSuffix(why, "(5s)") {
		t.Fatalf("why %q", why)
	}
	lines := run.FailureLines()
	if len(lines) != 1 || !strings.HasSuffix(lines[0], "(5s)") {
		t.Fatalf("lines %q", lines)
	}
	if got := (Settings{}).timeout(); got != Timeout {
		t.Fatalf("timeout %v", got)
	}
}
