package issues

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/fingerprint"
	"github.com/andycondon/loremason/internal/observe"
	"github.com/andycondon/loremason/packs/foreman/issuecache"
	"github.com/andycondon/loremason/packs/foreman/tracker"
)

const offWhy = "LOREMASON_ISSUES_FETCH=off"

// foundEntry is a found copy of u with content, checked three hours before the rig's clock.
func foundEntry(g *rig, u string) issuecache.Entry {
	return issuecache.Entry{
		URL: u, CurrentURL: u, Result: issuecache.Found, CheckedAt: g.clock.Add(-3 * time.Hour), UpdatedAt: t0,
		Title: "Cached", Body: "b", State: tracker.Open, FP: fpIssue("Cached", "b"),
	}
}

func goneWithCopy(g *rig, u string) issuecache.Entry {
	e := foundEntry(g, u)
	e.Result = issuecache.NotFound
	return e
}

func goneNoCopy(g *rig, u string) issuecache.Entry {
	return issuecache.Entry{URL: u, Result: issuecache.NotFound, CheckedAt: g.clock.Add(-3 * time.Hour)}
}

func fetchOff(g *rig) { g.r.Settings.Off, g.r.Settings.OffWhy = true, offWhy }

func TestRead(t *testing.T) {
	u := issueURL("o/r", 1)
	const id = "task_a1a1a1"
	frozen := "Frozen " + id
	offWords := "fetching is off (" + offWhy + ")"
	plain := func(g *rig) observe.Target { return target(id, u, fingerprint.FP{}) }
	unreachable := func(g *rig) { g.fake.Errs[u] = &tracker.Error{Kind: tracker.Unreachable} }

	rows := []struct {
		name     string
		setup    func(g *rig) observe.Target
		from     observe.From
		notFound bool
		why      string
		kind     NoticeKind
		title    string
		noCalls  bool
	}{
		{"link isn't an address", func(g *rig) observe.Target { return target(id, "not an address", fingerprint.FP{}) },
			observe.FromNothing, false, "its issue link isn't an issue address", NotAnAddress, frozen, true},
		{"the tracker answers, never fetched", func(g *rig) observe.Target {
			g.issue(u, "One", "body")
			return plain(g)
		}, observe.FromSource, false, "", NoNotice, "One", false},
		{"the tracker answers, unchanged", func(g *rig) observe.Target {
			put(t, g.root, foundEntry(g, u))
			g.issue(u, "Cached", "b")
			return plain(g)
		}, observe.FromSource, false, "", NoNotice, "Cached", false},
		{"forced: a fresh copy is asked again", func(g *rig) observe.Target {
			e := foundEntry(g, u)
			e.CheckedAt = g.clock
			put(t, g.root, e)
			i := g.issue(u, "New", "b")
			i.Updated = t0.Add(time.Hour)
			g.fake.Issues[u] = i
			return plain(g)
		}, observe.FromSource, false, "", NoNotice, "New", false},
		{"the tracker answers, moved", func(g *rig) observe.Target {
			old, moved := issueURL("o/old", 1), issueURL("o/new", 7)
			g.issue(moved, "Moved", "b")
			g.fake.Transfers[old] = moved
			return target(id, old, fingerprint.FP{})
		}, observe.FromSource, false, "", NoNotice, "Moved", false},
		{"not found, a copy held", func(g *rig) observe.Target {
			put(t, g.root, foundEntry(g, u))
			return plain(g)
		}, observe.FromHeld, true, tracker.NotFound.String(), NotFound, "Cached", false},
		{"not found, none held", plain,
			observe.FromNothing, true, tracker.NotFound.String(), NotFound, frozen, false},
		{"fails, a found copy held", func(g *rig) observe.Target {
			put(t, g.root, foundEntry(g, u))
			unreachable(g)
			return plain(g)
		}, observe.FromHeld, false, tracker.Unreachable.String(), Stale, "Cached", false},
		{"slow, a found copy held", func(g *rig) observe.Target {
			put(t, g.root, foundEntry(g, u))
			g.r.Settings.Timeout = 50 * time.Millisecond
			g.fake.Block = true
			return plain(g)
		}, observe.FromHeld, false, "GitHub couldn't be reached in time (50ms)", Stale, "Cached", false},
		{"fails, a not-found entry with a copy", func(g *rig) observe.Target {
			put(t, g.root, goneWithCopy(g, u))
			unreachable(g)
			return plain(g)
		}, observe.FromHeld, true, tracker.Unreachable.String(), NotFound, "Cached", false},
		{"fails, nothing held", func(g *rig) observe.Target {
			g.fake.Errs[u] = &tracker.Error{Kind: tracker.NotLoggedIn}
			return plain(g)
		}, observe.FromNothing, false, tracker.NotLoggedIn.String(), NeverFetched, frozen, false},
		{"off, a found copy held", func(g *rig) observe.Target {
			put(t, g.root, foundEntry(g, u))
			fetchOff(g)
			return plain(g)
		}, observe.FromHeld, false, offWords, Off, "Cached", true},
		{"off, a not-found entry with a copy", func(g *rig) observe.Target {
			put(t, g.root, goneWithCopy(g, u))
			fetchOff(g)
			return plain(g)
		}, observe.FromHeld, true, offWords, NotFound, "Cached", true},
		{"off, nothing held", func(g *rig) observe.Target {
			fetchOff(g)
			return plain(g)
		}, observe.FromNothing, false, offWords, Off, frozen, true},
		{"fails, a not-found entry with no copy", func(g *rig) observe.Target {
			put(t, g.root, goneNoCopy(g, u))
			unreachable(g)
			return plain(g)
		}, observe.FromNothing, true, tracker.Unreachable.String(), NotFound, frozen, false},
		{"off, a not-found entry with no copy", func(g *rig) observe.Target {
			put(t, g.root, goneNoCopy(g, u))
			fetchOff(g)
			return plain(g)
		}, observe.FromNothing, true, offWords, NotFound, frozen, true},
	}
	for _, c := range rows {
		t.Run(c.name, func(t *testing.T) {
			g := newRig(t)
			tk := c.setup(g)
			before := cacheState(t, g.root)
			rd := g.r.Read(context.Background(), tk)
			if rd.From != c.from || rd.Shown.NotFound != c.notFound || rd.Why != c.why ||
				rd.Shown.Notice.Kind != c.kind || rd.Shown.Title != c.title {
				t.Fatalf("Read = %+v, want from %v notFound %v why %q kind %v title %q", rd, c.from, c.notFound, c.why, c.kind, c.title)
			}
			if c.noCalls {
				wantCalls(t, g)
			}
			if after := cacheState(t, g.root); !reflect.DeepEqual(after, before) {
				t.Fatalf("Read changed the cache:\nbefore %v\nafter  %v", before, after)
			}
			switch c.name {
			case "the tracker answers, never fetched":
				if rd.Shown.Body != "body" {
					t.Fatalf("body %q", rd.Shown.Body)
				}
			case "forced: a fresh copy is asked again":
				if len(g.fake.Calls) == 0 {
					t.Fatal("a fresh copy wasn't asked again")
				}
			case "the tracker answers, moved":
				if rd.Shown.URL != issueURL("o/new", 7) || rd.Shown.MovedFrom != issueURL("o/old", 1) {
					t.Fatalf("url %q moved from %q", rd.Shown.URL, rd.Shown.MovedFrom)
				}
			}
		})
	}

	t.Run("the provider reports it in observe's words", func(t *testing.T) {
		g := newRig(t)
		put(t, g.root, foundEntry(g, u))
		tk := plain(g)
		ctx := context.Background()
		ir := g.r.Read(ctx, tk)
		rd := (&Provider{r: g.r}).Read(ctx, tk)
		if rd.From != observe.FromHeld || !rd.NotFound || rd.Why != tracker.NotFound.String() ||
			rd.Notice != ir.Shown.Notice.String() || rd.Title != "Cached" || rd.State != "" {
			t.Fatalf("provider Read = %+v (issues: %+v)", rd, ir)
		}
	})
}

// cacheBytes maps each regular file under root to its contents.
func cacheBytes(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil || !info.Mode().IsRegular() {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		out[p] = string(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestReadWritesNothing(t *testing.T) {
	u := issueURL("o/r", 1)
	const id = "task_a1a1a1"
	old, moved := issueURL("o/old", 1), issueURL("o/new", 7)
	rows := []struct {
		name  string
		setup func(g *rig) observe.Target
	}{
		{"a new copy, never acknowledged", func(g *rig) observe.Target {
			g.issue(u, "One", "b")
			return target(id, u, fingerprint.FP{})
		}},
		{"a held copy that changed", func(g *rig) observe.Target {
			put(t, g.root, foundEntry(g, u))
			i := g.issue(u, "New", "b")
			i.Updated = t0.Add(time.Hour)
			g.fake.Issues[u] = i
			return target(id, u, fpIssue("Cached", "b"))
		}},
		{"a held copy, not found now", func(g *rig) observe.Target {
			put(t, g.root, foundEntry(g, u))
			return target(id, u, fingerprint.FP{})
		}},
		{"moved", func(g *rig) observe.Target {
			e := foundEntry(g, old)
			put(t, g.root, e)
			g.fake.Transfers[old] = moved
			i := g.issue(moved, "Moved", "b")
			i.Updated = t0.Add(time.Hour)
			g.fake.Issues[moved] = i
			return target(id, old, fingerprint.FP{})
		}},
	}
	for i, c := range rows {
		t.Run(c.name, func(t *testing.T) {
			g := newRig(t)
			tk := c.setup(g)
			ctx := context.Background()
			files, state := cacheBytes(t, g.root), cacheState(t, g.root)
			g.r.Read(ctx, tk)
			f := g.r.do(ctx, []observe.Target{tk}, true, true)
			if len(f.run.FirstAcks) != 0 || f.run.Wrote {
				t.Fatalf("dry run: FirstAcks %v, Wrote %v", f.run.FirstAcks, f.run.Wrote)
			}
			if !reflect.DeepEqual(cacheBytes(t, g.root), files) || !reflect.DeepEqual(cacheState(t, g.root), state) {
				t.Fatal("Read changed the cache")
			}
			if i == 0 {
				run := g.refresh(true, tk)
				if len(run.FirstAcks) != 1 || len(cacheBytes(t, g.root)) == 0 {
					t.Fatalf("Refresh should write: FirstAcks %v, files %v", run.FirstAcks, cacheBytes(t, g.root))
				}
			}
		})
	}
}
