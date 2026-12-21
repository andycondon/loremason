package main

import (
	"bytes"
	"errors"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/index"
	"github.com/andycondon/loremason/internal/observe"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/packs/foreman/issuecache/cachetest"
	"github.com/andycondon/loremason/packs/foreman/tracker/trackertest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
	// model is a plan derived from the task, its link pinned. inForce is
	// given here; codeModelsOf works it out, and TestCodeModelsOf holds that.
	model := func(id, status string, c graph.Concern) codeModel {
		inForce := status != "rejected" && status != "deprecated" && status != "superseded"
		return codeModel{plan: index.Summary{ID: id, Type: "plan", Title: "M" + id[len(id)-1:], Status: status}, concerns: c, pinned: true, inForce: inForce}
	}
	unpinned := func(m codeModel) codeModel { m.pinned = false; return m }
	models := func(ms ...codeModel) codeModels { return ms }
	const noModel = "task_a1a1a1 (A) has no code model in force: "
	const draft = "; draft a new one with foreman:draft-change-contract and accept it"
	tests := []struct {
		name     string
		s        index.Summary
		typ      *registry.Type
		models   codeModels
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
		{name: "no code model", s: acc, typ: task, models: nil},
		{name: "accepted code model", s: acc, typ: task, models: models(model("plan_m1", "accepted", 0))},
		{name: "proposed code model", s: acc, typ: task, models: models(model("plan_m1", "proposed", 0)),
			wantErr: "task_a1a1a1 (A) has no accepted code model: plan_m1 (M1) is proposed; accept it to build the task"},
		{name: "two proposed", s: acc, typ: task, models: models(model("plan_m1", "proposed", 0), model("plan_m2", "leaning", 0)),
			wantErr: "task_a1a1a1 (A) has no accepted code model: plan_m1 (M1) is proposed, plan_m2 (M2) is leaning; accept one to build the task"},
		{name: "proposed beside rejected", s: acc, typ: task, models: models(model("plan_m1", "rejected", 0), model("plan_m2", "proposed", 0)),
			wantErr: "task_a1a1a1 (A) has no accepted code model: plan_m1 (M1) is rejected, plan_m2 (M2) is proposed; accept it to build the task"},
		{name: "rejected", s: acc, typ: task, models: models(model("plan_m1", "rejected", 0)), wantErr: noModel + "plan_m1 (M1) is rejected" + draft},
		{name: "rejected and accepted", s: acc, typ: task, models: models(model("plan_m1", "rejected", 0), model("plan_m2", "accepted", 0))},
		{name: "superseded, deprecated, accepted", s: acc, typ: task,
			models: models(model("plan_m1", "superseded", 0), model("plan_m2", "deprecated", 0), model("plan_m3", "accepted", 0))},
		{name: "two accepted, one stale", s: acc, typ: task, models: models(model("plan_m1", "accepted", graph.Stale), model("plan_m2", "accepted", 0))},
		{name: "rejected and superseded", s: acc, typ: task, models: models(model("plan_m1", "rejected", 0), model("plan_m2", "superseded", 0)),
			wantErr: noModel + "plan_m1 (M1) is rejected, plan_m2 (M2) is superseded" + draft},
		{name: "rejected, accepted stale", s: acc, typ: task, models: models(model("plan_m1", "rejected", 0), model("plan_m2", "accepted", graph.Stale)),
			wantErr: "task_a1a1a1 (A)'s code model needs a re-check: plan_m2 derived_from task_a1a1a1 (stale); run loremason:recheck on that link"},
		{name: "two accepted, both need a re-check", s: acc, typ: task, models: models(model("plan_m1", "accepted", graph.Stale), model("plan_m2", "accepted", graph.Doubted)),
			wantErr: "task_a1a1a1 (A)'s code model needs a re-check: plan_m1 derived_from task_a1a1a1 (stale), plan_m2 derived_from task_a1a1a1 (task_a1a1a1's support is undercut or undermined); run loremason:recheck on those links"},
		{name: "accepted, not pinned yet", s: acc, typ: task, models: models(unpinned(model("plan_m1", "accepted", 0))),
			wantErr: "task_a1a1a1 (A)'s code model isn't pinned to it yet: plan_m1 derived_from task_a1a1a1; run mason sync, then mason gate again"},
		{name: "not pinned yet beside one needing a re-check", s: acc, typ: task, models: models(model("plan_m1", "accepted", graph.Stale), unpinned(model("plan_m2", "accepted", 0))),
			wantErr: "task_a1a1a1 (A)'s code model isn't pinned to it yet: plan_m2 derived_from task_a1a1a1; run mason sync, then mason gate again"},
		{name: "not pinned yet beside one pinned", s: acc, typ: task, models: models(unpinned(model("plan_m1", "accepted", 0)), model("plan_m2", "accepted", 0))},
		{name: "proposed, not pinned yet", s: acc, typ: task, models: models(unpinned(model("plan_m1", "proposed", 0))),
			wantErr: "task_a1a1a1 (A) has no accepted code model: plan_m1 (M1) is proposed; accept it to build the task"},
		{name: "proposed code model, promoted, not read", s: acc, typ: task, tracked: tr, models: models(model("plan_m1", "proposed", 0)),
			wantErr: "task_a1a1a1 (A) has no accepted code model: plan_m1 (M1) is proposed; accept it to build the task"},
		{name: "proposed task with a proposed code model", s: sum("task_a1a1a1", "task", "proposed"), typ: task, models: models(model("plan_m1", "proposed", 0)),
			wantErr: "task_a1a1a1 (A) is proposed, not accepted"},
		{name: "accepted code model, promoted, read", s: acc, typ: task, tracked: tr, models: models(model("plan_m1", "accepted", 0)),
			reading: src(nil), wantRead: true, want: ptr(src(nil))},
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
			got, err := judge(tt.s, tt.typ, tt.models, tt.tracked, read)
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

// TestCodeModelsOf: only links by the declared edge from records of the
// declared type count, and each is in force unless its type lists its status
// as closed or fallen. The registry is built here, so a fallen status exists.
func TestCodeModelsOf(t *testing.T) {
	reg := &registry.Registry{Types: map[string]*registry.Type{
		"model": {Name: "model", Closed: []string{"rejected"}, Fallen: []string{"incorrect"}},
		"note":  {Name: "note"},
	}}
	cm := &registry.InboundEdge{Type: "model", Edge: "from"}
	link := func(field, id, typ, status string, pin *index.Pin, c graph.Concern) index.Link {
		return index.Link{Field: field, Other: index.Summary{ID: id, Type: typ, Status: status}, Pin: pin, Concerns: c}
	}
	pin := &index.Pin{Rev: 1, FP: "fp1:000000000000"}
	in := []index.Link{
		link("from", "model_e5", "model", "proposed", nil, 0),
		link("from", "model_d4", "model", "incorrect", pin, 0),
		link("mentions", "model_m1", "model", "accepted", pin, 0),
		link("from", "note_n1", "note", "accepted", pin, 0),
		link("blocked_by", "task_b1", "task", "accepted", pin, 0),
		link("from", "model_c3", "model", "rejected", pin, 0),
		link("from", "model_a1", "model", "accepted", pin, graph.Stale),
	}
	sum := func(id, status string) index.Summary { return index.Summary{ID: id, Type: "model", Status: status} }
	want := codeModels{
		{plan: sum("model_a1", "accepted"), concerns: graph.Stale, pinned: true, inForce: true},
		{plan: sum("model_c3", "rejected"), pinned: true, inForce: false},
		{plan: sum("model_d4", "incorrect"), pinned: true, inForce: false},
		{plan: sum("model_e5", "proposed"), pinned: false, inForce: true},
	}
	if got := codeModelsOf(in, cm, reg); !reflect.DeepEqual(got, want) {
		t.Errorf("codeModelsOf =\n%+v\nwant\n%+v", got, want)
	}
	if got := codeModelsOf(in, nil, reg); got != nil {
		t.Errorf("with no code_model: %+v, want nil", got)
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

// ---- gate's issue-address refusals ----

// gateErr runs mason gate's action in-process on arg, in the workspace
// newWorkspace pointed mason at, and returns its error, which run would turn
// into an exit code. It fails the test when gate changed graph/ or the cache,
// or printed to stdout while refusing.
func gateErr(t *testing.T, w *testws.Workspace, arg string) error {
	t.Helper()
	before := gateState(t, w)
	var stdout, stderr bytes.Buffer
	act := gateCmd.Setup(flag.NewFlagSet("gate", flag.ContinueOnError))
	err := act(&cli.Env{Stdout: &stdout, Stderr: &stderr}, []string{arg})
	assert.Equal(t, before, gateState(t, w), "mason gate changed the workspace")
	if err != nil {
		assert.Empty(t, stdout.String(), "mason gate refused but printed to stdout")
	}
	return err
}

// addressRefusals are the error values of gate's four issue-address refusals.
var addressRefusals = []error{errNoRecordTracks, errOutOfForce, errRecordsTrack, errNotAnAddress}

// requireAddressRefusal checks that err is want, and none of the other
// issue-address refusals.
func requireAddressRefusal(t *testing.T, err, want error) {
	t.Helper()
	require.Error(t, err)
	for _, v := range addressRefusals {
		assert.Equal(t, v == want, errors.Is(err, v), "errors.Is(%q, %q)", err, v)
	}
}

// heldCopy puts a copy of the issue at issueURL in the workspace's issue
// cache, fetched 3 hours ago.
func heldCopy(t *testing.T, w *testws.Workspace, opts ...cachetest.Option) {
	t.Helper()
	cachetest.Issue(t, w, issueURL, "Cached title", "Cached body.",
		append([]cachetest.Option{cachetest.CheckedAt(time.Now().Add(-3 * time.Hour))}, opts...)...)
}

func TestGateRefusesAnAddressNoTaskTracks(t *testing.T) {
	w := newWorkspace(t, promotedFiles(t))
	requireAddressRefusal(t, gateErr(t, w, "https://github.com/o/r/issues/7"), errNoRecordTracks)
}

func TestGateRefusesAnAddressWhoseTaskIsOutOfForce(t *testing.T) {
	t.Run("its address", func(t *testing.T) {
		w := newWorkspace(t, promotedWith(t, "rejected"))
		requireAddressRefusal(t, gateErr(t, w, issueURL), errOutOfForce)
	})
	// The held copy says the issue moved, so only its current address
	// matches the task.
	t.Run("the address its issue moved to", func(t *testing.T) {
		const movedURL = "https://github.com/o/r/issues/9"
		w := newWorkspace(t, promotedWith(t, "rejected"))
		heldCopy(t, w, cachetest.CurrentURL(movedURL))
		requireAddressRefusal(t, gateErr(t, w, movedURL), errOutOfForce)
	})
}

func TestGateRefusesAnAddressMoreThanOneTaskTracks(t *testing.T) {
	for _, tc := range []struct{ name, first, second string }{
		{"in force", "accepted", "accepted"},
		{"out of force", "rejected", "superseded"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorkspace(t, promotedWith(t, tc.first, tc.second))
			requireAddressRefusal(t, gateErr(t, w, issueURL), errRecordsTrack)
		})
	}
}

func TestGateRefusesAnArgumentThatIsntAnAddress(t *testing.T) {
	for _, arg := range []string{"notes/task.md", "task#1"} {
		t.Run(arg, func(t *testing.T) {
			w := newWorkspace(t, promotedFiles(t))
			requireAddressRefusal(t, gateErr(t, w, arg), errNotAnAddress)
		})
	}
	// An unknown ID holds neither "/" nor "#": it stays a record not found.
	t.Run("an unknown record ID", func(t *testing.T) {
		w := newWorkspace(t, promotedFiles(t))
		err := gateErr(t, w, "task_z9z9z9")
		var nf *index.NotFoundError
		require.ErrorAs(t, err, &nf)
		assert.NotErrorIs(t, err, errNotAnAddress)
	})
}
