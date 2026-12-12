package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/index"
	"github.com/andycondon/loremason/internal/observe"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/packs/foreman/issuecache/cachetest"
	"github.com/andycondon/loremason/packs/foreman/issues"
	"github.com/andycondon/loremason/packs/foreman/tracker"
	"github.com/andycondon/loremason/packs/foreman/tracker/trackertest"
)

func TestGateJudge(t *testing.T) {
	task := types().Types["task"]
	decision := types().Types["decision"]
	sum := func(id, typ, status string) index.Summary {
		return index.Summary{ID: id, Type: typ, Title: "A", Status: status}
	}
	tr := &index.Tracked{Task: sum("task_a1a1a1", "task", "accepted"), URL: "https://github.com/o/r/issues/1"}
	acc := sum("task_a1a1a1", "task", "accepted")
	src := func(mod func(*observe.Reading)) observe.Reading {
		r := observe.Reading{Shown: observe.Shown{Title: "Issue title", Body: "Body.", State: "open", URL: tr.URL}, From: observe.FromSource}
		if mod != nil {
			mod(&r)
		}
		return r
	}
	ptr := func(r observe.Reading) *observe.Reading { return &r }
	notRead := func(mod func(*observe.Reading)) observe.Reading {
		r := observe.Reading{Shown: observe.Shown{Title: "A", URL: tr.URL}, From: observe.FromNothing, Why: "gh isn't logged in"}
		if mod != nil {
			mod(&r)
		}
		return r
	}
	const unreadLine = "task_a1a1a1 is accepted, but its issue https://github.com/o/r/issues/1 couldn't be read: gh isn't logged in"
	moved := src(func(r *observe.Reading) { r.URL = "https://github.com/o/r/issues/9"; r.MovedFrom = tr.URL })
	closedR := src(func(r *observe.Reading) { r.State = "closed"; r.Closed = true })
	held := src(func(r *observe.Reading) {
		r.From = observe.FromHeld
		r.Notice = "shown from the copy fetched 3h ago; GitHub couldn't be reached in time (5s)"
		r.Why = "GitHub couldn't be reached in time (5s)"
	})
	tests := []struct {
		name     string
		s        index.Summary
		typ      *registry.Type
		tracked  *index.Tracked
		reading  observe.Reading
		wantRead bool
		want     *observe.Reading
		wantErr  string
	}{
		{name: "decision", s: sum("dec_d1d1d1", "decision", "accepted"), typ: decision, wantErr: "dec_d1d1d1 is a decision, which has no progress, so it isn't planned or built"},
		{name: "option", s: sum("q_q1q1q1/a", "option", "accepted"), typ: nil, wantErr: "q_q1q1q1/a is an option, which has no progress, so it isn't planned or built"},
		{name: "proposed", s: sum("task_a1a1a1", "task", "proposed"), typ: task, wantErr: "task_a1a1a1 (A) is proposed, not accepted"},
		{name: "leaning", s: sum("task_a1a1a1", "task", "leaning"), typ: task, wantErr: "task_a1a1a1 (A) is leaning, not accepted"},
		{name: "rejected", s: sum("task_a1a1a1", "task", "rejected"), typ: task, wantErr: "task_a1a1a1 (A) is rejected, not accepted"},
		{name: "superseded", s: sum("task_a1a1a1", "task", "superseded"), typ: task, wantErr: "task_a1a1a1 (A) is superseded, not accepted"},
		{name: "proposed promoted, not read", s: sum("task_a1a1a1", "task", "proposed"), typ: task, tracked: tr, wantErr: "task_a1a1a1 (A) is proposed, not accepted"},
		{name: "accepted", s: acc, typ: task},
		{name: "accepted promoted, read now", s: acc, typ: task, tracked: tr, reading: src(nil), wantRead: true, want: ptr(src(nil))},
		{name: "moved", s: acc, typ: task, tracked: tr, reading: moved, wantRead: true, want: ptr(moved)},
		{name: "closed and done still pass", s: acc, typ: task, tracked: tr, reading: closedR, wantRead: true, want: ptr(closedR)},
		{name: "held copy", s: acc, typ: task, tracked: tr, reading: held, wantRead: true, want: ptr(held)},
		{name: "unread", s: acc, typ: task, tracked: tr, reading: notRead(nil), wantRead: true, wantErr: unreadLine},
		{name: "not found, no copy", s: acc, typ: task, tracked: tr, wantRead: true,
			reading: notRead(func(r *observe.Reading) { r.NotFound = true; r.Why = "the issue couldn't be found or read" }),
			wantErr: "task_a1a1a1 is accepted, but its issue https://github.com/o/r/issues/1 couldn't be read: the issue couldn't be found or read"},
		{name: "deleted, copy held", s: acc, typ: task, tracked: tr, wantRead: true,
			reading: observe.Reading{Shown: observe.Shown{Title: "Old", Body: "Old body.", State: "open", URL: tr.URL, NotFound: true, Notice: "the issue was deleted"}, From: observe.FromHeld},
			wantErr: "task_a1a1a1 is accepted, but its issue https://github.com/o/r/issues/1 was deleted: the issue was deleted; the copy held isn't used"},
		{name: "no URL in the reading", s: acc, typ: task, tracked: tr, wantRead: true,
			reading: notRead(func(r *observe.Reading) { r.URL = "" }), wantErr: unreadLine},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			var target observe.Target
			read := func(tg observe.Target) observe.Reading {
				calls++
				target = tg
				return tt.reading
			}
			got, err := judge(tt.s, tt.typ, tt.tracked, read)
			wantCalls := 0
			if tt.wantRead {
				wantCalls = 1
			}
			if calls != wantCalls {
				t.Fatalf("read called %d times, want %d", calls, wantCalls)
			}
			if calls == 1 && target != tr.Target() {
				t.Errorf("read target = %+v, want %+v", target, tr.Target())
			}
			if tt.wantErr != "" {
				var r *refusal
				if !errors.As(err, &r) {
					t.Fatalf("err = %v, want a *refusal", err)
				}
				if err.Error() != tt.wantErr {
					t.Errorf("err = %q, want %q", err.Error(), tt.wantErr)
				}
				if got != nil {
					t.Errorf("reading = %+v, want nil", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("err = %v, want nil", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("reading = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// gateState is every file under graph/ and .loremason/cache/, by path from
// the root, with its bytes. The index under .loremason/ is left out: a query
// may rebuild it.
func gateState(t *testing.T, w *testws.Workspace) map[string]string {
	t.Helper()
	got := map[string]string{}
	for _, dir := range []string{"graph", filepath.Join(".loremason", "cache")} {
		root := filepath.Join(w.Root, dir)
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(w.Root, path)
			if err != nil {
				return err
			}
			got[rel] = string(b)
			return nil
		})
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("walking %s: %v", dir, err)
		}
	}
	return got
}

// gateRun runs mason gate and fails the test when it changed graph/ or the cache.
func gateRun(t *testing.T, w *testws.Workspace, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	before := gateState(t, w)
	code, stdout, stderr = mason(append([]string{"gate"}, args...)...)
	after := gateState(t, w)
	if !reflect.DeepEqual(before, after) {
		var diffs []string
		for p, b := range before {
			if a, ok := after[p]; !ok {
				diffs = append(diffs, "removed "+p)
			} else if a != b {
				diffs = append(diffs, "changed "+p)
			}
		}
		for p := range after {
			if _, ok := before[p]; !ok {
				diffs = append(diffs, "added "+p)
			}
		}
		sort.Strings(diffs)
		t.Errorf("mason gate changed the workspace: %s", strings.Join(diffs, ", "))
	}
	return code, stdout, stderr
}

func promotedRecord(id, title, status string) string {
	return "---\nid: " + id + "\ntitle: " + title + "\nstatus: " + status + "\npart_of: " + ini + "\ntracked_in: [art_a1a1a1]\ncreated: 2026-11-22\n---\n\nSee the issue.\n"
}

func promotedWith(t *testing.T, status string) map[string]string {
	files := promotedFiles(t)
	files["task/task_p1p1p1.md"] = promotedRecord("task_p1p1p1", "Promoted one", status)
	return files
}

func heldCopy(t *testing.T, w *testws.Workspace, opts ...cachetest.Option) {
	t.Helper()
	cachetest.Issue(t, w, issueURL, "Cached title", "Cached body.",
		append([]cachetest.Option{cachetest.CheckedAt(time.Now().Add(-3 * time.Hour))}, opts...)...)
}

const gateTimeout = 100 * time.Millisecond

// shortProvider reads issues through f with a short timeout, so a call that
// blocks costs 100ms, not 5s.
func shortProvider(t *testing.T, w *testws.Workspace, f *trackertest.Fake) {
	t.Helper()
	useProvider(t, issues.NewProvider(w.Root, f, issues.Settings{Expiry: time.Hour, Timeout: gateTimeout, Now: time.Now}))
}

// wantRefusal checks a refusal: exit 1, nothing on stdout, the line last on stderr.
func wantRefusal(t *testing.T, code int, stdout, stderr, line string) {
	t.Helper()
	if code != 1 || stdout != "" || !strings.HasSuffix(stderr, "mason: "+line+"\n") {
		t.Errorf("exit %d, stdout %q, stderr %q; want exit 1, no stdout, stderr ending %q", code, stdout, stderr, "mason: "+line)
	}
}

// wantPass checks exit 0, empty stderr, the exact head, and the body after it.
func wantPass(t *testing.T, code int, stdout, stderr, head, body string) {
	t.Helper()
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q, stdout %q", code, stderr, stdout)
	}
	if !strings.HasPrefix(stdout, head) {
		t.Errorf("stdout = %q, want it to start %q", stdout, head)
	}
	if body != "" && !strings.Contains(stdout, "\n\n"+body) {
		t.Errorf("stdout = %q, want it to hold %q", stdout, body)
	}
}

func noCalls(t *testing.T, f *trackertest.Fake) {
	t.Helper()
	if len(f.Calls) != 0 {
		t.Errorf("the tracker was called: %+v", f.Calls)
	}
}

func localTask(t *testing.T, extra ...string) map[string]string {
	files := initiativeWorkspace(t)
	files["task/task_g1g1g1.md"] = rec("task_g1g1g1", "A", append(extra, "part_of: "+ini)...)
	return files
}

func TestGateRefusesATaskThatIsntAccepted(t *testing.T) {
	for _, s := range []string{"proposed", "rejected", "deprecated", "superseded"} {
		t.Run(s, func(t *testing.T) {
			w := newWorkspace(t, localTask(t, "status: "+s))
			f := trackertest.NewStrict(t)
			useTracker(t, f)
			code, out, errOut := gateRun(t, w, "task_g1g1g1")
			wantRefusal(t, code, out, errOut, "task_g1g1g1 (A) is "+s+", not accepted")
			noCalls(t, f)
		})
	}
}

func TestGateLetsAnAcceptedTaskThrough(t *testing.T) {
	w := newWorkspace(t, localTask(t, "status: accepted"))
	f := trackertest.NewStrict(t)
	useTracker(t, f)
	code, out, errOut := gateRun(t, w, "task_g1g1g1")
	wantPass(t, code, out, errOut, "task_g1g1g1  task  accepted  A\n\n", "Body.\n")
	if strings.Contains(out, "\nissue  ") {
		t.Errorf("stdout has an issue line: %q", out)
	}
	noCalls(t, f)
}

func movedFake() *trackertest.Fake {
	const to = "https://github.com/o/r/issues/9"
	f := trackertest.New()
	f.Transfers[issueURL] = to
	f.Issues[to] = tracker.Issue{Ref: tracker.Ref{URL: to}, Title: "Moved", Body: "Moved body.", State: tracker.Open, Updated: issueTime}
	return f
}

const (
	movedURL    = "https://github.com/o/r/issues/9"
	acceptedHd  = "task_p1p1p1  task  accepted  Issue title\nissue  " + issueURL + "\nstate  open\n\n"
	movedHeader = "task_p1p1p1  task  accepted  Moved\nissue  " + movedURL + "\nmoved from  " + issueURL + "\nstate  open\n\n"
)

func TestGatePromoted(t *testing.T) {
	t.Run("proposed, readable", func(t *testing.T) {
		w := newWorkspace(t, promotedWith(t, "proposed"))
		f := issueFake("Issue title", "Issue body.")
		useTracker(t, f)
		code, out, errOut := gateRun(t, w, "task_p1p1p1")
		wantRefusal(t, code, out, errOut, "task_p1p1p1 (Promoted one) is proposed, not accepted")
		noCalls(t, f)
	})
	t.Run("accepted", func(t *testing.T) {
		w := newWorkspace(t, promotedFiles(t))
		useTracker(t, issueFake("Issue title", "Issue body."))
		code, out, errOut := gateRun(t, w, "task_p1p1p1")
		wantPass(t, code, out, errOut, acceptedHd, "Issue body.")
	})
	t.Run("moved", func(t *testing.T) {
		w := newWorkspace(t, promotedFiles(t))
		useTracker(t, movedFake())
		code, out, errOut := gateRun(t, w, "task_p1p1p1")
		wantPass(t, code, out, errOut, movedHeader, "Moved body.")
	})
}

func TestGateRefusesAPromotedTaskWithoutTheTracker(t *testing.T) {
	for _, tc := range []struct {
		name string
		set  func(*trackertest.Fake)
		slow bool
	}{
		{"unreachable", func(f *trackertest.Fake) {
			f.Errs["Updated"], f.Errs["Get"] = &tracker.Error{Kind: tracker.Unreachable}, &tracker.Error{Kind: tracker.Unreachable}
		}, false},
		{"not logged in", func(f *trackertest.Fake) {
			f.Errs["Updated"], f.Errs["Get"] = &tracker.Error{Kind: tracker.NotLoggedIn}, &tracker.Error{Kind: tracker.NotLoggedIn}
		}, false},
		{"slow", func(f *trackertest.Fake) { f.Block = true }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorkspace(t, promotedWith(t, "proposed"))
			f := trackertest.New()
			tc.set(f)
			if tc.slow {
				shortProvider(t, w, f)
			} else {
				useTracker(t, f)
			}
			code, out, errOut := gateRun(t, w, "task_p1p1p1")
			wantRefusal(t, code, out, errOut, "task_p1p1p1 (Promoted one) is proposed, not accepted")
			noCalls(t, f)
			if strings.Contains(errOut, "GitHub") || strings.Contains(errOut, "gh ") {
				t.Errorf("stderr mentions the tracker: %q", errOut)
			}
		})
	}
}

func TestGatePromotedIssueUnread(t *testing.T) {
	const unreadPrefix = "task_p1p1p1 is accepted, but its issue " + issueURL
	unreachable := func() *trackertest.Fake {
		f := trackertest.New()
		f.Errs[issueURL] = &tracker.Error{Kind: tracker.Unreachable}
		return f
	}
	heldHead := func(note string) string {
		return "task_p1p1p1  task  accepted  Cached title\nissue  " + issueURL + "\nstate  open\nnote  " + note + "\n\n"
	}
	t.Run("unreachable, cached", func(t *testing.T) {
		w := newWorkspace(t, promotedFiles(t))
		heldCopy(t, w)
		useTracker(t, unreachable())
		code, out, errOut := gateRun(t, w, "task_p1p1p1")
		wantPass(t, code, out, errOut, heldHead("shown from the copy fetched 3h ago; GitHub couldn't be reached"), "Cached body.")
	})
	t.Run("slow, cached", func(t *testing.T) {
		w := newWorkspace(t, promotedFiles(t))
		heldCopy(t, w)
		f := trackertest.New()
		f.Block = true
		shortProvider(t, w, f)
		code, out, errOut := gateRun(t, w, "task_p1p1p1")
		wantPass(t, code, out, errOut, heldHead("shown from the copy fetched 3h ago; GitHub couldn't be reached in time ("+gateTimeout.String()+")"), "Cached body.")
	})
	t.Run("unreachable, no cache", func(t *testing.T) {
		w := newWorkspace(t, promotedFiles(t))
		useTracker(t, unreachable())
		code, out, errOut := gateRun(t, w, "task_p1p1p1")
		wantRefusal(t, code, out, errOut, unreadPrefix+" couldn't be read: GitHub couldn't be reached")
	})
	t.Run("not logged in, no cache", func(t *testing.T) {
		w := newWorkspace(t, promotedFiles(t))
		f := trackertest.New()
		f.Errs[issueURL] = &tracker.Error{Kind: tracker.NotLoggedIn}
		useTracker(t, f)
		code, out, errOut := gateRun(t, w, "task_p1p1p1")
		wantRefusal(t, code, out, errOut, unreadPrefix+" couldn't be read: gh isn't logged in")
	})
	t.Run("deleted, no cache", func(t *testing.T) {
		w := newWorkspace(t, promotedFiles(t))
		useTracker(t, trackertest.New())
		code, out, errOut := gateRun(t, w, "task_p1p1p1")
		wantRefusal(t, code, out, errOut, unreadPrefix+" couldn't be read: the issue couldn't be found or read")
	})
	t.Run("deleted, cached", func(t *testing.T) {
		w := newWorkspace(t, promotedFiles(t))
		heldCopy(t, w)
		useTracker(t, trackertest.New())
		code, out, errOut := gateRun(t, w, "task_p1p1p1")
		last := errOut[strings.LastIndex(strings.TrimSuffix(errOut, "\n"), "\n")+1:]
		if code != 1 || out != "" || !strings.HasPrefix(last, "mason: "+unreadPrefix+" was deleted: ") || !strings.HasSuffix(last, "; the copy held isn't used\n") {
			t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
		}
	})
}

func TestGateChecksStatusOnly(t *testing.T) {
	t.Run("progress done", func(t *testing.T) {
		w := newWorkspace(t, localTask(t, "status: accepted", "progress: done"))
		useTracker(t, trackertest.NewStrict(t))
		code, out, errOut := gateRun(t, w, "task_g1g1g1")
		wantPass(t, code, out, errOut, "task_g1g1g1  task  accepted  A\n\n", "")
	})
	t.Run("issue closed", func(t *testing.T) {
		w := newWorkspace(t, promotedFiles(t))
		f := trackertest.New()
		f.Issues[issueURL] = tracker.Issue{Ref: tracker.Ref{URL: issueURL}, Title: "Issue title", Body: "Issue body.", State: tracker.Closed, Updated: issueTime}
		useTracker(t, f)
		code, out, errOut := gateRun(t, w, "task_p1p1p1")
		wantPass(t, code, out, errOut, "task_p1p1p1  task  accepted  Issue title\nissue  "+issueURL+"\nstate  closed\n\n", "")
	})
}

func TestGateByIssueAddress(t *testing.T) {
	two := func(t *testing.T, s1, s2 string) map[string]string {
		files := promotedWith(t, s1)
		files["task/task_p2p2p2.md"] = promotedRecord("task_p2p2p2", "Promoted two", s2)
		return files
	}
	const notAcc = "task_p1p1p1 (Promoted one) is "
	tests := []struct {
		name    string
		files   func(*testing.T) map[string]string
		fake    func(*testing.T, *testws.Workspace) *trackertest.Fake
		arg     string
		refuse  string // the refusal line, or "" for exit 0
		head    string
		noCalls bool
	}{
		{"proposed", func(t *testing.T) map[string]string { return promotedWith(t, "proposed") },
			func(*testing.T, *testws.Workspace) *trackertest.Fake { return issueFake("Issue title", "Issue body.") },
			issueURL, notAcc + "proposed, not accepted", "", true},
		{"accepted", promotedFiles,
			func(*testing.T, *testws.Workspace) *trackertest.Fake { return issueFake("Issue title", "Issue body.") },
			issueURL, "", acceptedHd, false},
		{"none", promotedFiles, nil, "https://github.com/o/r/issues/7", "no task record tracks https://github.com/o/r/issues/7", "", true},
		{"two in force", func(t *testing.T) map[string]string { return two(t, "accepted", "accepted") }, nil, issueURL,
			"2 task records track " + issueURL + ": task_p1p1p1 (Promoted one) is accepted, task_p2p2p2 (Promoted two) is accepted", "", true},
		{"the address it moved to", promotedFiles,
			func(t *testing.T, w *testws.Workspace) *trackertest.Fake {
				heldCopy(t, w, cachetest.CurrentURL(movedURL))
				return movedFake()
			}, movedURL, "", movedHeader, false},
		{"only a rejected record", func(t *testing.T) map[string]string { return promotedWith(t, "rejected") }, nil, issueURL,
			notAcc + "rejected, not accepted", "", true},
		{"two out of force", func(t *testing.T) map[string]string { return two(t, "rejected", "superseded") }, nil, issueURL,
			"2 task records track " + issueURL + ": task_p1p1p1 (Promoted one) is rejected, task_p2p2p2 (Promoted two) is superseded", "", true},
		{"not an address", promotedFiles, nil, "notes/task.md", "notes/task.md isn't a record ID or an issue address", "", true},
		{"another case", promotedFiles,
			func(*testing.T, *testws.Workspace) *trackertest.Fake { return issueFake("Issue title", "Issue body.") },
			"https://github.com/O/R/issues/1", "", acceptedHd, false},
		{"another case, copy moved", promotedFiles,
			func(t *testing.T, w *testws.Workspace) *trackertest.Fake {
				heldCopy(t, w, cachetest.CurrentURL(movedURL))
				return movedFake()
			}, "https://github.com/O/R/issues/1", "", movedHeader, false},
		{"the address it moved to, another case", promotedFiles,
			func(t *testing.T, w *testws.Workspace) *trackertest.Fake {
				heldCopy(t, w, cachetest.CurrentURL(movedURL))
				return movedFake()
			}, "https://github.com/O/R/issues/9", "", movedHeader, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorkspace(t, tt.files(t))
			var f *trackertest.Fake
			if tt.fake != nil {
				f = tt.fake(t, w)
			} else {
				f = trackertest.NewStrict(t)
			}
			useTracker(t, f)
			code, out, errOut := gateRun(t, w, tt.arg)
			if tt.refuse != "" {
				wantRefusal(t, code, out, errOut, tt.refuse)
			} else {
				wantPass(t, code, out, errOut, tt.head, "")
			}
			if tt.noCalls {
				noCalls(t, f)
			}
		})
	}
}

func TestGateUnknownRecord(t *testing.T) {
	w := newWorkspace(t, initiativeWorkspace(t))
	f := trackertest.NewStrict(t)
	useTracker(t, f)
	code, out, errOut := gateRun(t, w, "task_z9z9z9")
	last := errOut[strings.LastIndex(strings.TrimSuffix(errOut, "\n"), "\n")+1:]
	if code != 1 || out != "" || !strings.HasPrefix(last, "mason: no record is called `task_z9z9z9`") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	noCalls(t, f)
}

func TestGateRefusesARecordThatIsntATask(t *testing.T) {
	for _, tc := range []struct{ name, arg, line string }{
		{"a decision", "dec_c3c3c3", "dec_c3c3c3 is a decision, which has no progress, so it isn't planned or built"},
		{"an option", "q_3fz8km/o1", "q_3fz8km/o1 is an option, which has no progress, so it isn't planned or built"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := initiativeWorkspace(t)
			files["question/q_3fz8km.md"] = "---\nid: q_3fz8km\ntitle: Which?\nquestion: Which?\noptions:\n  - {id: o1, title: One}\ncreated: 2026-11-22\n---\n"
			w := newWorkspace(t, files)
			f := trackertest.NewStrict(t)
			useTracker(t, f)
			code, out, errOut := gateRun(t, w, tc.arg)
			wantRefusal(t, code, out, errOut, tc.line)
			noCalls(t, f)
		})
	}
}
