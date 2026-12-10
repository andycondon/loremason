package session

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/id"
	"github.com/andycondon/loremason/internal/index"
	"github.com/andycondon/loremason/internal/observe/observetest"
	"github.com/andycondon/loremason/internal/record"
	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/internal/testws/coretypes"
)

const ini = "ini_a1b2c3"

var now = time.Date(2026, 11, 28, 9, 30, 0, 0, time.UTC)

func workspace(t *testing.T) *testws.Workspace {
	t.Helper()
	return testws.New(t, map[string]string{
		"initiative/" + ini + ".md": "---\nid: " + ini + "\ntitle: Search\nslug: search\nstatus: active\naliases: [find]\ncreated: 2026-11-22\n---\n\nBody.\n",
	})
}

func TestNew(t *testing.T) {
	for _, blank := range []string{"", "   ", " \t "} {
		if s, err := New(blank, ""); s != nil || err != nil {
			t.Errorf("%q: got %v, %v", blank, s, err)
		}
	}
	if s, err := New("  abc-123  ", "act_k3m9qx"); err != nil || *s != (Session{Key: "abc-123", Actor: "act_k3m9qx"}) {
		t.Errorf("got %v, %v", s, err)
	}
	if s, err := New("k", "andy"); err != nil || s.Actor != "andy" {
		t.Errorf("an alias: %v, %v", s, err)
	}
}

func TestNewRejectsWhatWouldBreakTheActivity(t *testing.T) {
	for _, key := range []string{"a\nb", "a\rb"} {
		if _, err := New(key, ""); !errors.Is(err, ErrKeyLines) {
			t.Errorf("key %q: err %v, want ErrKeyLines", key, err)
		}
	}
	for _, actor := range []string{"a], status: x", "Andy Condon", "a\nb"} {
		if _, err := New("k", actor); err == nil {
			t.Errorf("actor %q: no error", actor)
		}
	}
}

func TestCheckActor(t *testing.T) {
	for _, actor := range []string{"", "who_a1a1a1"} {
		if err := CheckActor(actor); err != nil {
			t.Errorf("actor %q: %v", actor, err)
		}
	}
	for _, actor := range []string{"Andy Condon", "a], status: x"} {
		if err := CheckActor(actor); err == nil {
			t.Errorf("actor %q: no error", actor)
		}
	}
}

func TestActivityID(t *testing.T) {
	a := (&Session{Key: "abc-123"}).ActivityID()
	if p, ok := id.Prefix(a); !ok || p != "actv" {
		t.Errorf("got %q", a)
	}
	if a != (&Session{Key: "abc-123", Actor: "x"}).ActivityID() || a == (&Session{Key: "abc-124"}).ActivityID() {
		t.Error("the ID doesn't come from the key alone")
	}
}

func TestEnsureCreatesTheActivity(t *testing.T) {
	w := workspace(t)
	s := &Session{Key: "abc-123", Actor: "act_k3m9qx"}
	rel, err := s.Ensure(w.Root, coretypes.Registry(), nil, "find", now, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := "---\nid: " + s.ActivityID() + "\ntitle: Session 2026-11-28 (search)\nstarted_at: 2026-11-28T09:30:00Z\nassociated_with:\n  - act_k3m9qx\npart_of: " + ini + "\nsession: abc-123\ncreated: 2026-11-28\n---\n"
	if rel != "graph/activity/"+s.ActivityID()+".md" || read(w, rel) != want {
		t.Errorf("%s:\n%s", rel, read(w, rel))
	}
}

func TestEnsureWithoutAnActor(t *testing.T) {
	w := workspace(t)
	rel, err := (&Session{Key: "k"}).Ensure(w.Root, coretypes.Registry(), nil, ini, now, nil)
	if err != nil || strings.Contains(read(w, rel), "associated_with") {
		t.Errorf("%v:\n%s", err, read(w, rel))
	}
}

func TestEnsureTwiceUsesTheSameFile(t *testing.T) {
	w := workspace(t)
	s := &Session{Key: "abc-123"}
	rel, err := s.Ensure(w.Root, coretypes.Registry(), nil, "search", now, nil)
	if err != nil {
		t.Fatal(err)
	}
	first := read(w, rel)
	// Later, and without the initiative: the file says where it belongs.
	again, err := (&Session{Key: "abc-123"}).Ensure(w.Root, coretypes.Registry(), nil, "", now.Add(48*time.Hour), nil)
	if err != nil || again != rel || read(w, rel) != first {
		t.Errorf("%v %s:\n%s", err, again, read(w, rel))
	}
}

func TestEnsureInParallelCreatesOneFile(t *testing.T) {
	w := workspace(t)
	const n = 8
	rels := make([]string, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rels[i], errs[i] = (&Session{Key: "abc-123"}).Ensure(w.Root, coretypes.Registry(), nil, "search", now, nil)
		}()
	}
	wg.Wait()
	for i := range n {
		if errs[i] != nil || rels[i] != rels[0] {
			t.Errorf("%d: %s, %v", i, rels[i], errs[i])
		}
	}
	files, _ := filepath.Glob(filepath.Join(w.Root, "graph", "activity", "*"))
	if len(files) != 1 {
		t.Errorf("files: %v", files)
	}
}

func TestEnsureRefusesAnotherSessionsFile(t *testing.T) {
	s := &Session{Key: "abc-123"}
	w := testws.New(t, map[string]string{
		"activity/" + s.ActivityID() + ".md": "---\nid: " + s.ActivityID() + "\ntitle: Other\nsession: someone-else\nstarted_at: 2026-11-28\ncreated: 2026-11-28\n---\n",
	})
	if _, err := s.Ensure(w.Root, coretypes.Registry(), nil, "", now, nil); err == nil || !strings.Contains(err.Error(), "someone-else") {
		t.Errorf("got %v", err)
	}
}

func TestEnsureUnknownInitiative(t *testing.T) {
	w := workspace(t)
	_, err := (&Session{Key: "k"}).Ensure(w.Root, coretypes.Registry(), nil, "serch", now, nil)
	var nf *index.NotFoundError
	if !errors.As(err, &nf) || !strings.Contains(err.Error(), "did you mean `search`?") || !strings.HasPrefix(err.Error(), "--initiative:") {
		t.Errorf("got %v", err)
	}
	if _, err := os.Stat(w.Path("activity")); err == nil {
		t.Error("an activity was written")
	}
}

func TestEnsureNeedsAnInitiativeForANewActivity(t *testing.T) {
	w := workspace(t)
	_, err := (&Session{Key: "k"}).Ensure(w.Root, coretypes.Registry(), nil, "", now, nil)
	if !errors.Is(err, ErrNoInitiative) || strings.Contains(err.Error(), "--") {
		t.Errorf("got %v", err)
	}
}

func TestDefaultInitiativeFromTheActivityWithoutTheIndex(t *testing.T) {
	w := workspace(t)
	s := &Session{Key: "abc-123"}
	if _, err := s.Ensure(w.Root, coretypes.Registry(), nil, "find", now, nil); err != nil {
		t.Fatal(err)
	}
	// Ensure opened the index; take it away to show reading doesn't need it.
	stale, _ := filepath.Glob(filepath.Join(w.Root, ".loremason", "index.db*"))
	for _, f := range stale {
		if err := os.Remove(f); err != nil {
			t.Fatal(err)
		}
	}
	got, ok, err := s.DefaultInitiative(w.Root, coretypes.Registry())
	if want := (Initiative{ID: ini, Slug: "search"}); err != nil || !ok || got != want {
		t.Errorf("got %+v, %v, %v; want %+v", got, ok, err, want)
	}
	if left, _ := filepath.Glob(filepath.Join(w.Root, ".loremason", "index.db*")); len(left) > 0 {
		t.Errorf("the index was opened: %v", left)
	}
}

func TestDefaultInitiativeNone(t *testing.T) {
	w := workspace(t)
	got, ok, err := (&Session{Key: "new-key"}).DefaultInitiative(w.Root, coretypes.Registry())
	if ok || err != nil || got != (Initiative{}) {
		t.Errorf("got %+v, %v, %v", got, ok, err)
	}
}

func TestDefaultInitiativeRefusesAnotherSessionsActivity(t *testing.T) {
	s := &Session{Key: "abc-123"}
	w := testws.New(t, map[string]string{
		"activity/" + s.ActivityID() + ".md": "---\nid: " + s.ActivityID() + "\ntitle: Other\nsession: someone-else\nstarted_at: 2026-11-28\ncreated: 2026-11-28\n---\n",
	})
	if _, _, err := s.DefaultInitiative(w.Root, coretypes.Registry()); err == nil || !strings.Contains(err.Error(), "someone-else") {
		t.Errorf("got %v", err)
	}
}

// read returns the file at rel, a path from the workspace root.
func read(w *testws.Workspace, rel string) string {
	data, _ := os.ReadFile(filepath.Join(w.Root, rel))
	return string(data)
}

func TestRenderQuotesTheActor(t *testing.T) {
	// A reference can still hold characters YAML treats as syntax.
	typ, _ := coretypes.Registry().Find("activity")
	for actor, want := range map[string]string{"a],b": "  - a],b\n", "#x": "  - '#x'\n"} {
		got := (&Session{Key: "k", Actor: actor}).render(typ, "actv_000000", index.Initiative{Slug: "search"}, now)
		rec, errs := record.Parse([]byte(got))
		if len(errs) > 0 || !strings.Contains(got, want) || strings.Contains(got, "[") {
			t.Errorf("%s: %v\n%s", actor, errs, got)
			continue
		}
		if v, _ := rec.Header.Get("associated_with"); len(v.Items()) != 1 {
			t.Errorf("%s: %v", actor, v.Plain())
		}
	}
}

func TestEnsureWritesAReadableFile(t *testing.T) {
	w := workspace(t)
	rel, err := (&Session{Key: "k"}).Ensure(w.Root, coretypes.Registry(), nil, "search", now, nil)
	if err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(filepath.Join(w.Root, rel)); err != nil || fi.Mode().Perm() != 0o644 {
		t.Errorf("%v, %v", fi, err)
	}
}

func TestStartedAtIsLocal(t *testing.T) {
	w := workspace(t)
	local := time.Date(2026, 11, 28, 23, 30, 0, 0, time.FixedZone("x", -5*3600))
	rel, err := (&Session{Key: "k"}).Ensure(w.Root, coretypes.Registry(), nil, "search", local, nil)
	got := read(w, rel)
	if err != nil || !strings.Contains(got, "started_at: 2026-11-28T23:30:00-05:00\n") || !strings.Contains(got, "created: 2026-11-28\n") {
		t.Errorf("%v:\n%s", err, got)
	}
}

func TestEnsureWithAFlagRefusesAnotherInitiative(t *testing.T) {
	w := workspace(t)
	w.Write("initiative/ini_d4e5f6.md", "---\nid: ini_d4e5f6\ntitle: Other\nslug: other\nstatus: active\ncreated: 2026-11-22\n---\n\nBody.\n")
	if _, err := (&Session{Key: "k"}).Ensure(w.Root, coretypes.Registry(), nil, "search", now, nil); err != nil {
		t.Fatal(err)
	}
	_, err := (&Session{Key: "k"}).Ensure(w.Root, coretypes.Registry(), nil, "other", now, nil)
	if !errors.Is(err, ErrElsewhere) || !strings.Contains(err.Error(), "search") || !strings.Contains(err.Error(), "other") {
		t.Errorf("got %v", err)
	}
	// The same initiative, by an alias, is a no-op.
	for _, name := range []string{"find", "search"} {
		if _, err := (&Session{Key: "k"}).Ensure(w.Root, coretypes.Registry(), nil, name, now, nil); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestEnsureNamesTheFlagWhenItsInitiativeIsUnknown(t *testing.T) {
	w := workspace(t)
	_, err := (&Session{Key: "k"}).Ensure(w.Root, coretypes.Registry(), nil, "serch", now, nil)
	if err == nil || !strings.HasPrefix(err.Error(), "--initiative:") || !strings.Contains(err.Error(), "did you mean `search`?") {
		t.Errorf("got %v", err)
	}
}

func TestBindNamesTheArgumentWhenItsInitiativeIsUnknown(t *testing.T) {
	w := workspace(t)
	_, err := (&Session{Key: "k"}).Bind(w.Root, coretypes.Registry(), nil, "serch", now, nil)
	var bad *InitiativeError
	if !errors.As(err, &bad) || bad.From != FromArg || !strings.HasPrefix(err.Error(), "mason session argument:") {
		t.Errorf("got %v", err)
	}
}

func TestBindCreatesThenRefusesAnotherInitiative(t *testing.T) {
	w := workspace(t)
	w.Write("initiative/ini_d4e5f6.md", "---\nid: ini_d4e5f6\ntitle: Other\nslug: other\nstatus: active\ncreated: 2026-11-22\n---\n\nBody.\n")
	s := &Session{Key: "k"}
	rel, err := s.Bind(w.Root, coretypes.Registry(), nil, "find", now, nil)
	if err != nil || !s.Created || !strings.Contains(read(w, rel), "part_of: "+ini) {
		t.Fatalf("%v, created %v:\n%s", err, s.Created, read(w, rel))
	}
	if _, err := s.Bind(w.Root, coretypes.Registry(), nil, "search", now, nil); err != nil || s.Created {
		t.Errorf("same initiative: %v, created %v", err, s.Created)
	}
	if _, err := s.Bind(w.Root, coretypes.Registry(), nil, "other", now, nil); !errors.Is(err, ErrElsewhere) {
		t.Errorf("another initiative: %v", err)
	}
}

// The session passes its provider to the index it opens: a build with the
// fake leaves an index that the same fake finds current.
func TestBindPassesItsProviderToTheIndex(t *testing.T) {
	const url = "https://github.com/o/r/issues/1"
	w := workspace(t)
	w.Write("artifact/art_a1a1a1.md", "---\nid: art_a1a1a1\ntitle: Issue\nkind: issue\nurl: "+url+"\ncreated: 2026-11-22\n---\n\nBody.\n")
	w.Write("task/task_p1p1p1.md", "---\nid: task_p1p1p1\ntitle: Promoted\nstatus: accepted\npart_of: "+ini+"\ntracked_in: [art_a1a1a1]\ncreated: 2026-11-22\n---\n\nSee the issue.\n")
	f := observetest.New()
	f.Set(url, "T", "B", "open")
	rel, err := (&Session{Key: "k"}).Bind(w.Root, coretypes.Registry(), nil, "find", now, f)
	if err != nil {
		t.Fatal(err)
	}
	// The index was built before the activity file existed: with the file
	// gone the workspace is as it was, so the same provider finds it current.
	if err := os.Remove(filepath.Join(w.Root, rel)); err != nil {
		t.Fatal(err)
	}
	x, err := index.Open(w.Root, coretypes.Registry(), nil, f)
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	if x.Rebuilt() {
		t.Error("the session did not pass its provider to the index it opened")
	}
}

// The same holds when the activity already exists and the reference is only
// compared with its initiative.
func TestBindComparisonPassesItsProviderToTheIndex(t *testing.T) {
	const url = "https://github.com/o/r/issues/1"
	w := workspace(t)
	w.Write("artifact/art_a1a1a1.md", "---\nid: art_a1a1a1\ntitle: Issue\nkind: issue\nurl: "+url+"\ncreated: 2026-11-22\n---\n\nBody.\n")
	w.Write("task/task_p1p1p1.md", "---\nid: task_p1p1p1\ntitle: Promoted\nstatus: accepted\npart_of: "+ini+"\ntracked_in: [art_a1a1a1]\ncreated: 2026-11-22\n---\n\nSee the issue.\n")
	s := &Session{Key: "k"}
	writeActivity(w, s, " "+ini)
	f := observetest.New()
	f.Set(url, "T", "B", "open")
	if _, err := s.Bind(w.Root, coretypes.Registry(), nil, "find", now, f); err != nil {
		t.Fatal(err)
	}
	x, err := index.Open(w.Root, coretypes.Registry(), nil, f)
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	if x.Rebuilt() {
		t.Error("the session did not pass its provider to the index it opened")
	}
}

// writeActivity puts s's activity in w with partOf as the text after
// "part_of:", or no part_of when it is "".
func writeActivity(w *testws.Workspace, s *Session, partOf string) {
	text := "---\nid: " + s.ActivityID() + "\ntitle: Work\nsession: " + s.Key + "\nstarted_at: 2026-11-28\ncreated: 2026-11-28\n"
	if partOf != "" {
		text += "part_of:" + partOf + "\n"
	}
	w.Write("activity/"+s.ActivityID()+".md", text+"---\n")
}

func TestDefaultInitiativeReadsEveryFormOfPartOf(t *testing.T) {
	s := &Session{Key: "abc-123"}
	for name, partOf := range map[string]string{
		"scalar": " " + ini,
		"flow":   " [" + ini + "]",
		"block":  "\n  - " + ini,
	} {
		w := workspace(t)
		writeActivity(w, s, partOf)
		got, ok, err := s.DefaultInitiative(w.Root, coretypes.Registry())
		if want := (Initiative{ID: ini, Slug: "search"}); err != nil || !ok || got != want {
			t.Errorf("%s: got %+v, %v, %v", name, got, ok, err)
		}
	}
	w := workspace(t)
	writeActivity(w, s, "\n  - "+ini+"\n  - ini_d4e5f6")
	if _, _, err := s.DefaultInitiative(w.Root, coretypes.Registry()); err == nil || !strings.Contains(err.Error(), "part_of") {
		t.Errorf("two entries: %v", err)
	}
	// An activity with no part_of has no initiative yet.
	w = workspace(t)
	writeActivity(w, s, "")
	if got, ok, err := s.DefaultInitiative(w.Root, coretypes.Registry()); ok || err != nil || got != (Initiative{}) {
		t.Errorf("none: %+v, %v, %v", got, ok, err)
	}
}

func TestDanglingPartOfIsAnErrorThatSaysHowToRecover(t *testing.T) {
	s := &Session{Key: "abc-123"}
	w := workspace(t)
	writeActivity(w, s, " ini_zzzzzz")
	_, _, err := s.DefaultInitiative(w.Root, coretypes.Registry())
	if !errors.Is(err, ErrInitiativeGone) || !strings.Contains(err.Error(), "ini_zzzzzz") || !strings.Contains(err.Error(), "delete") {
		t.Errorf("default: %v", err)
	}
	if _, err := s.Ensure(w.Root, coretypes.Registry(), nil, "", now, nil); !errors.Is(err, ErrInitiativeGone) {
		t.Errorf("ensure: %v", err)
	}
	if _, err := s.Bind(w.Root, coretypes.Registry(), nil, "search", now, nil); !errors.Is(err, ErrInitiativeGone) {
		t.Errorf("bind: %v", err)
	}
}
