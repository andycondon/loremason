package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/internal/workspace"
)

func TestNew(t *testing.T) {
	w := newWorkspace(t, map[string]string{
		"initiative/" + sessionIni + ".md": "---\nid: " + sessionIni + "\ntitle: Search\nslug: search\nstatus: active\ncreated: 2026-11-22\n---\n\nBody.\n",
	})
	code, out, errOut := mason("new", "tech-spec", "--title", "Reading files safely", "--part-of", "search")
	path := strings.TrimSuffix(out, "\n")
	if code != 0 || errOut != "" || filepath.Dir(path) != filepath.Join(w.Root, "graph", "tech-spec") {
		t.Fatalf("exit %d, stderr %q, stdout %q", code, errOut, out)
	}
	if data, err := os.ReadFile(path); err != nil || !strings.Contains(string(data), "title: Reading files safely\n") {
		t.Errorf("%v\n%s", err, data)
	}
}

func TestNewTechSpec(t *testing.T) {
	newWorkspace(t, map[string]string{
		"initiative/" + sessionIni + ".md": "---\nid: " + sessionIni + "\ntitle: Search\nslug: search\nstatus: active\ncreated: 2026-11-22\n---\n\nBody.\n",
	})
	code, out, errOut := mason("new", "tech_spec", "--title", "How search works", "--part-of", "search")
	path := strings.TrimSuffix(out, "\n")
	id := strings.TrimSuffix(filepath.Base(path), ".md")
	if code != 0 || errOut != "" || !strings.HasPrefix(id, "ts_") {
		t.Fatalf("exit %d, stderr %q, stdout %q", code, errOut, out)
	}
	code, out, errOut = mason("show", id)
	if code != 0 || !strings.Contains(out, "tech_spec") || !strings.Contains(out, sessionIni) {
		t.Errorf("show: exit %d, stderr %q\n%s", code, errOut, out)
	}
	code, out, errOut = mason("new", "task", "--title", "Index the files", "--part-of", "search", "--derived-from", id)
	if code != 0 {
		t.Fatalf("new task: exit %d, stderr %q", code, errOut)
	}
	task := strings.TrimSuffix(filepath.Base(strings.TrimSuffix(out, "\n")), ".md")
	if code, out, errOut := mason("show", task); code != 0 || !regexp.MustCompile(`derived_from\W+`+id).MatchString(out) {
		t.Errorf("show the task: exit %d, stderr %q\n%s", code, errOut, out)
	}
	if code, _, errOut := mason("sync"); code != 0 {
		t.Fatalf("sync: exit %d, stderr %q", code, errOut)
	}
	if code, out, errOut := mason("validate"); code != 0 || !strings.Contains(out, " 0 errors") {
		t.Errorf("validate: exit %d\n%s%s", code, out, errOut)
	}
}

func TestNewDesignDocRefused(t *testing.T) {
	w := newWorkspace(t, nil)
	for _, name := range []string{"design_doc", "design-doc"} {
		code, out, errOut := mason("new", name, "--title", "Reading files safely")
		if code != 2 || out != "" || !strings.Contains(errOut, "unknown record type `"+name+"`") {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", name, code, out, errOut)
		}
	}
	if entries, _ := os.ReadDir(filepath.Join(w.Root, "graph")); len(entries) != 0 {
		t.Errorf("a record was written: %v", entries)
	}
}

// onlyUnattachedNote reports whether errOut is exactly the one-line note a
// task gets when no session is named.
func onlyUnattachedNote(errOut string) bool {
	return strings.Count(errOut, "\n") == 1 && strings.HasPrefix(errOut, "note: this task isn't attached to a session;")
}

// unaccepted is the warning a task drafted in the initiative named slug gets
// when it has no accepted requirement.
func unaccepted(slug string) string {
	return "mason: warning: " + slug + "'s requirements aren't accepted yet; `mason where " + slug + "` shows what is missing\n"
}

// unattachedNoteThenWarning reports whether errOut is exactly the unattached
// note followed by the warning for slug.
func unattachedNoteThenWarning(errOut, slug string) bool {
	rest, ok := strings.CutSuffix(errOut, unaccepted(slug))
	return ok && onlyUnattachedNote(rest)
}

func TestNewTaskStartsInTheIntentFirstShape(t *testing.T) {
	newWorkspace(t, map[string]string{
		"initiative/" + sessionIni + ".md": "---\nid: " + sessionIni + "\ntitle: Search\nslug: search\nstatus: active\ncreated: 2026-11-22\n---\n\nBody.\n",
	})
	code, out, errOut := mason("new", "task", "--title", "Retry uploads", "--part-of", "search")
	if code != 0 || !unattachedNoteThenWarning(errOut, "search") {
		t.Fatalf("exit %d, stderr %q, stdout %q", code, errOut, out)
	}
	data, err := os.ReadFile(strings.TrimSuffix(out, "\n"))
	if err != nil {
		t.Fatal(err)
	}
	body := string(data)
	for _, want := range []string{"## Intent\n\n_", "## Value\n\n_", "## Scope\n\n_", "## Acceptance criteria\n\n_"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q in\n%s", want, body)
		}
	}
	_, after, _ := strings.Cut(body, "## Acceptance criteria")
	if !strings.Contains(after, "```gherkin\n") {
		t.Errorf("no gherkin block after Acceptance criteria in\n%s", body)
	}
}

func TestNewMistakes(t *testing.T) {
	w := newWorkspace(t, nil)
	for want, args := range map[string][]string{
		"did you mean `belief`?":           {"new", "beleif", "--title", "X"},
		"needs --title":                    {"new", "belief"},
		"a title must be one line of text": {"new", "belief", "--title", "a\nb"},
	} {
		if code, _, errOut := mason(args...); code != 2 || !strings.Contains(errOut, want) {
			t.Errorf("%v: exit %d, stderr %q", args, code, errOut)
		}
	}
	if _, err := os.Stat(w.Path("")); err == nil {
		t.Error("a mistake still wrote to graph/")
	}
}

const sessionIni = "ini_a1b2c3"

func sessionWorkspace(t *testing.T) *testws.Workspace {
	t.Helper()
	w := newWorkspace(t, map[string]string{
		"initiative/" + sessionIni + ".md": "---\nid: " + sessionIni + "\ntitle: Search\nslug: search\nstatus: active\ncreated: 2026-11-22\n---\n\nBody.\n",
	})
	t.Setenv("LOREMASON_SESSION", "sess-1")
	return w
}

// boundWorkspace is sessionWorkspace with the session's activity already part
// of the search initiative.
func boundWorkspace(t *testing.T) *testws.Workspace {
	t.Helper()
	w := sessionWorkspace(t)
	if code, _, errOut := mason("session", "search"); code != 0 {
		t.Fatalf("mason session search: exit %d, stderr %q", code, errOut)
	}
	return w
}

func TestNewAttachesToTheSession(t *testing.T) {
	for _, typ := range []string{"finding", "evidence"} {
		t.Run(typ, func(t *testing.T) {
			boundWorkspace(t)
			code, out, errOut := mason("new", typ, "--title", "Caching helps")
			if code != 0 || errOut != "" {
				t.Fatalf("exit %d, stderr %q", code, errOut)
			}
			data, err := os.ReadFile(strings.TrimSuffix(out, "\n"))
			if err != nil {
				t.Fatal(err)
			}
			m := regexp.MustCompile(`generated_by: (actv_[0-9a-z]{6})`).FindStringSubmatch(string(data))
			if m == nil || strings.Contains(string(data), "generated_by: [") {
				t.Fatalf("not attached as one value:\n%s", data)
			}
			actv := filepath.Join(filepath.Dir(filepath.Dir(strings.TrimSuffix(out, "\n"))), "activity", m[1]+".md")
			if a, err := os.ReadFile(actv); err != nil || !strings.Contains(string(a), "part_of: "+sessionIni) || !strings.Contains(string(a), "session: sess-1") {
				t.Errorf("%v\n%s", err, a)
			}
			// A second record joins the same activity.
			_, out2, _ := mason("new", typ, "--title", "More")
			if data2, _ := os.ReadFile(strings.TrimSuffix(out2, "\n")); !strings.Contains(string(data2), m[1]) {
				t.Errorf("second record:\n%s", data2)
			}
			mason("sync")
			if code, out, errOut := mason("validate"); code != 0 {
				t.Errorf("validate: exit %d\n%s%s", code, out, errOut)
			}
		})
	}
}

func TestNewLeavesOtherTypesUnattached(t *testing.T) {
	w := newWorkspace(t, map[string]string{
		"initiative/" + sessionIni + ".md": "---\nid: " + sessionIni + "\ntitle: Search\nslug: search\nstatus: active\ncreated: 2026-11-22\n---\n\nBody.\n",
	})
	t.Setenv("LOREMASON_SESSION", "sess-1")
	code, out, errOut := mason("new", "tech-spec", "--title", "Reading files safely", "--part-of", "search")
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if data, _ := os.ReadFile(strings.TrimSuffix(out, "\n")); strings.Contains(string(data), "generated_by") {
		t.Errorf("attached:\n%s", data)
	}
	if _, err := os.Stat(filepath.Join(w.Root, "graph", "activity")); err == nil {
		t.Error("an activity was written")
	}
}

func TestNewWithoutASessionSaysSo(t *testing.T) {
	newWorkspace(t, nil)
	t.Setenv("LOREMASON_SESSION", "")
	code, out, errOut := mason("new", "finding", "--title", "Caching helps")
	if code != 0 || strings.Count(errOut, "\n") != 1 || !strings.Contains(errOut, "isn't attached to a session") || !strings.Contains(errOut, "LOREMASON_SESSION") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
	if data, _ := os.ReadFile(strings.TrimSuffix(out, "\n")); strings.Contains(string(data), "generated_by") {
		t.Errorf("attached:\n%s", data)
	}
	if code, out, errOut := mason("validate"); code != 0 || strings.Contains(out+errOut, "generated_by") || strings.Contains(out+errOut, "session") {
		t.Errorf("validate: exit %d\n%s%s", code, out, errOut)
	}
}

func TestNewSessionWithoutAnInitiativeIsUnattachedWithANote(t *testing.T) {
	w := sessionWorkspace(t)
	code, out, errOut := mason("new", "finding", "--title", "X")
	if code != 0 || strings.Count(errOut, "\n") != 1 || !strings.Contains(errOut, "--initiative") {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if data, _ := os.ReadFile(strings.TrimSuffix(out, "\n")); strings.Contains(string(data), "generated_by") {
		t.Errorf("attached:\n%s", data)
	}
	if _, err := os.Stat(filepath.Join(w.Root, "graph", "activity")); err == nil {
		t.Error("an activity was written")
	}
	mason("sync")
	if code, out, errOut := mason("validate"); code != 0 {
		t.Errorf("validate: exit %d\n%s%s", code, out, errOut)
	}
}

func TestNewBadInitiativeFlagIsAUsageError(t *testing.T) {
	for _, session := range []string{"sess-1"} {
		t.Run("session="+session, func(t *testing.T) {
			w := sessionWorkspace(t)
			t.Setenv("LOREMASON_SESSION", session)
			code, _, errOut := mason("new", "finding", "--title", "X", "--initiative", "serch")
			if code != 2 || !strings.Contains(errOut, "--initiative") || !strings.Contains(errOut, "did you mean `search`?") {
				t.Errorf("exit %d, stderr %q", code, errOut)
			}
			if fs, _ := filepath.Glob(filepath.Join(w.Root, "graph", "*", "*.md")); len(fs) != 1 {
				t.Errorf("written: %v", fs) // only the initiative
			}
		})
	}
}

func TestNewWithGeneratedByDoesNotSayItIsUnattached(t *testing.T) {
	for _, typ := range []string{"finding", "task"} {
		t.Run(typ, func(t *testing.T) {
			w := sessionWorkspace(t)
			t.Setenv("LOREMASON_SESSION", "")
			w.Write("activity/actv_k3m9qx.md", "---\nid: actv_k3m9qx\ntitle: A\nsession: s\nstarted_at: 2026-11-22\ncreated: 2026-11-22\n---\n")
			args := []string{"new", typ, "--title", "X", "--generated-by", "actv_k3m9qx"}
			if typ == "task" {
				args = append(args, "--part-of", "search")
			}
			want := ""
			if typ == "task" {
				want = unaccepted("search")
			}
			code, _, errOut := mason(args...)
			if code != 0 || errOut != want {
				t.Errorf("no session: exit %d, stderr %q", code, errOut)
			}
			t.Setenv("LOREMASON_SESSION", "sess-1")
			code, _, errOut = mason(args...)
			if code != 0 || errOut != want {
				t.Errorf("no initiative: exit %d, stderr %q", code, errOut)
			}
		})
	}
}

func TestNewUnknownInitiativeIsAnError(t *testing.T) {
	sessionWorkspace(t)
	if code, _, errOut := mason("new", "finding", "--title", "X", "--initiative", "serch"); code == 0 || !strings.Contains(errOut, "--initiative") || !strings.Contains(errOut, "did you mean `search`?") {
		t.Errorf("flag: exit %d, stderr %q", code, errOut)
	}
}

const otherIni = "ini_d4e5f6"

func addOtherInitiative(w *testws.Workspace) {
	w.Write("initiative/"+otherIni+".md", "---\nid: "+otherIni+"\ntitle: Other\nslug: other\nstatus: active\ncreated: 2026-11-22\n---\n\nBody.\n")
}

func activityOf(t *testing.T, w *testws.Workspace) string {
	t.Helper()
	acts, _ := filepath.Glob(filepath.Join(w.Root, "graph", "activity", "*.md"))
	if len(acts) != 1 {
		t.Fatalf("activities: %v", acts)
	}
	data, _ := os.ReadFile(acts[0])
	return string(data)
}

func TestNewInitiativeFlagMakesTheActivity(t *testing.T) {
	for _, typ := range []string{"finding", "evidence"} {
		t.Run(typ, func(t *testing.T) {
			w := newWorkspace(t, map[string]string{
				"initiative/" + sessionIni + ".md": "---\nid: " + sessionIni + "\ntitle: Search\nslug: search\nstatus: active\ncreated: 2026-11-22\n---\n\nBody.\n",
			})
			t.Setenv("LOREMASON_SESSION", "sess-1")
			code, out, errOut := mason("new", typ, "--title", "X", "--initiative", "search")
			if code != 0 || errOut != "" {
				t.Fatalf("exit %d, stderr %q", code, errOut)
			}
			if data, _ := os.ReadFile(strings.TrimSuffix(out, "\n")); !strings.Contains(string(data), "generated_by: actv_") {
				t.Errorf("not attached:\n%s", data)
			}
			if !strings.Contains(activityOf(t, w), "part_of: "+sessionIni) {
				t.Errorf("activity:\n%s", activityOf(t, w))
			}
			mason("sync")
			if code, out, errOut := mason("validate"); code != 0 {
				t.Errorf("validate: exit %d\n%s%s", code, out, errOut)
			}
		})
	}
}

func TestNewInitiativeFlagWithoutASessionIsAUsageError(t *testing.T) {
	for _, typ := range []string{"finding", "task"} {
		t.Run(typ, func(t *testing.T) {
			w := sessionWorkspace(t)
			t.Setenv("LOREMASON_SESSION", "")
			args := []string{"new", typ, "--title", "X", "--initiative", "search"}
			if typ == "task" {
				args = append(args, "--part-of", "search")
			}
			code, _, errOut := mason(args...)
			if code != 2 || !strings.Contains(errOut, "--initiative needs a named session; set LOREMASON_SESSION") {
				t.Errorf("exit %d, stderr %q", code, errOut)
			}
			if fs, _ := filepath.Glob(filepath.Join(w.Root, "graph", typ, "*.md")); len(fs) != 0 {
				t.Errorf("a %s was written: %v", typ, fs)
			}
		})
	}
}

func TestNewInitiativeFlagAgainstAnExistingActivity(t *testing.T) {
	w := boundWorkspace(t)
	addOtherInitiative(w)
	if code, _, errOut := mason("new", "finding", "--title", "One"); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	// The same initiative is a no-op.
	if code, _, errOut := mason("new", "finding", "--title", "Two", "--initiative", "search"); code != 0 || errOut != "" {
		t.Errorf("same: exit %d, stderr %q", code, errOut)
	}
	// Another is a usage error, and writes no record.
	code, _, errOut := mason("new", "finding", "--title", "Three", "--initiative", "other")
	if code != 2 || !strings.Contains(errOut, "search") || !strings.Contains(errOut, "other") {
		t.Errorf("other: exit %d, stderr %q", code, errOut)
	}
	if fs, _ := filepath.Glob(filepath.Join(w.Root, "graph", "finding", "*.md")); len(fs) != 2 {
		t.Errorf("findings: %v", fs)
	}
}

func TestNewInitiativeFlagOnAnotherTypeIsAnError(t *testing.T) {
	w := sessionWorkspace(t)
	code, _, errOut := mason("new", "belief", "--title", "X", "--initiative", "search")
	if code != 2 || !strings.Contains(errOut, "--initiative only applies to evidence, finding, idea or task") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
	for _, dir := range []string{"belief", "activity"} {
		if _, err := os.Stat(filepath.Join(w.Root, "graph", dir)); err == nil {
			t.Errorf("graph/%s was written", dir)
		}
	}
}

func TestNewFindingIsListedInTheInitiativesREADME(t *testing.T) {
	w := boundWorkspace(t)
	if code, _, errOut := mason("new", "finding", "--title", "Caching helps"); code != 0 {
		t.Fatalf("new: exit %d, %s", code, errOut)
	}
	if code, _, errOut := mason("sync"); code != 0 {
		t.Fatalf("sync: exit %d, %s", code, errOut)
	}
	data, err := os.ReadFile(filepath.Join(w.Root, "initiatives", "search", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "\n## Findings\n\n- [Caching helps](../../graph/finding/fnd_") {
		t.Errorf("README:\n%s", data)
	}
}

func TestNewRejectsABadSessionEnvironment(t *testing.T) {
	for name, env := range map[string]map[string]string{
		"LOREMASON_ACTOR":   {"LOREMASON_ACTOR": "a], status: x"},
		"LOREMASON_SESSION": {"LOREMASON_SESSION": "a\nb"},
	} {
		w := sessionWorkspace(t)
		for k, v := range env {
			t.Setenv(k, v)
		}
		if code, _, errOut := mason("new", "finding", "--title", "X"); code != 2 || !strings.Contains(errOut, name) {
			t.Errorf("%s: exit %d, stderr %q", name, code, errOut)
		}
		if _, err := os.Stat(filepath.Join(w.Root, "graph", "activity")); err == nil {
			t.Errorf("%s: an activity was written", name)
		}
	}
}

func TestNewBlankSessionIsUnset(t *testing.T) {
	newWorkspace(t, nil)
	t.Setenv("LOREMASON_SESSION", "  ")
	code, _, errOut := mason("new", "finding", "--title", "X")
	if code != 0 || !strings.Contains(errOut, "isn't attached to a session") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
}

func TestNewBadTitleWritesNoActivity(t *testing.T) {
	w := sessionWorkspace(t)
	if code, _, errOut := mason("new", "finding", "--title", "a\nb"); code != 2 || !strings.Contains(errOut, "one line") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
	if _, err := os.Stat(filepath.Join(w.Root, "graph", "activity")); err == nil {
		t.Error("an activity was written")
	}
}

// One session's records share one activity, and it all validates.
func TestNewOneSessionOneActivity(t *testing.T) {
	w := boundWorkspace(t)
	var paths []string
	for _, a := range [][]string{{"finding", "One"}, {"finding", "Two"}, {"evidence", "Quote"}} {
		code, out, errOut := mason("new", a[0], "--title", a[1])
		if code != 0 {
			t.Fatalf("exit %d, stderr %q", code, errOut)
		}
		paths = append(paths, strings.TrimSuffix(out, "\n"))
	}
	acts, _ := filepath.Glob(filepath.Join(w.Root, "graph", "activity", "*.md"))
	if len(acts) != 1 {
		t.Fatalf("activities: %v", acts)
	}
	id := strings.TrimSuffix(filepath.Base(acts[0]), ".md")
	for _, p := range paths {
		if data, _ := os.ReadFile(p); !strings.Contains(string(data), "generated_by: "+id) {
			t.Errorf("%s isn't linked to %s:\n%s", p, id, data)
		}
	}
	mason("sync")
	if code, out, errOut := mason("validate"); code != 0 {
		t.Errorf("validate: exit %d\n%s%s", code, out, errOut)
	}
}

func TestNewArtifactIsAPage(t *testing.T) {
	newWorkspace(t, nil)
	code, out, errOut := mason("new", "artifact", "--title", "A page")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if data, _ := os.ReadFile(strings.TrimSuffix(out, "\n")); !strings.Contains(string(data), "kind: page\n") {
		t.Errorf("got:\n%s", data)
	}
}

func TestNewActivityStartedAtHasATime(t *testing.T) {
	newWorkspace(t, nil)
	code, out, errOut := mason("new", "activity", "--title", "Pairing")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	data, _ := os.ReadFile(strings.TrimSuffix(out, "\n"))
	if !regexp.MustCompile(`(?m)^started_at: \d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(Z|[+-]\d{2}:\d{2})$`).Match(data) {
		t.Errorf("got:\n%s", data)
	}
}

func TestValidateRejectsAnArtifactOfKindDocument(t *testing.T) {
	newWorkspace(t, map[string]string{"artifact/art_k3m9qx.md": "---\nid: art_k3m9qx\ntitle: A doc\nkind: document\ncreated: 2026-11-22\n---\n"})
	if code, out, errOut := mason("validate"); code != 1 || !strings.Contains(out+errOut, "kind") {
		t.Errorf("exit %d\n%s%s", code, out, errOut)
	}
}

// Both links are fine on a document: one says which activity produced it,
// the other who it is credited to.
func TestValidateAcceptsGeneratedByAndAttributedTo(t *testing.T) {
	newWorkspace(t, map[string]string{
		"activity/actv_k3m9qx.md": "---\nid: actv_k3m9qx\ntitle: Session\nsession: s\nstarted_at: 2026-11-22\ncreated: 2026-11-22\n---\n",
		"actor/who_4d9snc.md":     "---\nid: who_4d9snc\ntitle: Someone\nkind: person\ncreated: 2026-11-22\n---\n",
		"finding/fnd_k3m9qx.md":   "---\nid: fnd_k3m9qx\ntitle: F\ngenerated_by: actv_k3m9qx\nattributed_to: [who_4d9snc]\ncreated: 2026-11-22\n---\n\nText.\n",
		"tech-spec/ts_c5r1tw.md":  "---\nid: ts_c5r1tw\ntitle: D\nstatus: proposed\ngenerated_by: actv_k3m9qx\nattributed_to: [who_4d9snc]\ncreated: 2026-11-22\n---\n\nText.\n",
	})
	mason("sync")
	if code, out, errOut := mason("validate"); code != 0 {
		t.Errorf("exit %d\n%s%s", code, out, errOut)
	}
}

func TestREADMEListsFindingsOfEverySessionOfTheInitiative(t *testing.T) {
	w := newWorkspace(t, map[string]string{
		"initiative/" + sessionIni + ".md": "---\nid: " + sessionIni + "\ntitle: Search\nslug: search\nstatus: active\ncreated: 2026-11-22\n---\n\nBody.\n",
		"activity/actv_k3m9qx.md":          "---\nid: actv_k3m9qx\ntitle: One\nsession: a\nstarted_at: 2026-11-22\npart_of: " + sessionIni + "\ncreated: 2026-11-22\n---\n",
		"activity/actv_p4n2xa.md":          "---\nid: actv_p4n2xa\ntitle: Two\nsession: b\nstarted_at: 2026-11-23\npart_of: " + sessionIni + "\ncreated: 2026-11-23\n---\n",
		"finding/fnd_a1a1a1.md":            "---\nid: fnd_a1a1a1\ntitle: Alpha\ngenerated_by: actv_k3m9qx\ncreated: 2026-11-22\n---\n\nA.\n",
		"finding/fnd_b2b2b2.md":            "---\nid: fnd_b2b2b2\ntitle: Beta\ngenerated_by: actv_k3m9qx\ncreated: 2026-11-22\n---\n\nB.\n",
		"finding/fnd_c3c3c3.md":            "---\nid: fnd_c3c3c3\ntitle: Gamma\ngenerated_by: actv_p4n2xa\ncreated: 2026-11-23\n---\n\nC.\n",
	})
	if code, _, errOut := mason("sync"); code != 0 {
		t.Fatalf("sync: exit %d, %s", code, errOut)
	}
	data, err := os.ReadFile(filepath.Join(w.Root, "initiatives", "search", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, title := range []string{"Alpha", "Beta", "Gamma"} {
		if !strings.Contains(string(data), "["+title+"](") {
			t.Errorf("%s missing:\n%s", title, data)
		}
	}
}

func TestNewWaitsForTheWorkspaceLock(t *testing.T) {
	w := newWorkspace(t, nil)
	ws, err := workspace.Find(w.Root, "")
	if err != nil {
		t.Fatal(err)
	}
	unlock, err := ws.Lock()
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	done := make(chan int, 1)
	go func() {
		code, _, _ := mason("new", "belief", "--title", "Waits")
		done <- code
	}()
	select {
	case <-done:
		t.Fatal("new finished while the lock was held")
	case <-time.After(300 * time.Millisecond):
	}
	unlock()
	select {
	case code := <-done:
		if code != 0 {
			t.Errorf("exit %d", code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("new never finished after the lock was released")
	}
}

const edgeIni = "ini_a1b2c3"

func edgeWorkspace(t *testing.T) *testws.Workspace {
	t.Helper()
	return newWorkspace(t, map[string]string{
		"initiative/" + edgeIni + ".md": "---\nid: " + edgeIni + "\ntitle: Search\nslug: search\naliases: [search]\nstatus: active\ncreated: 2026-11-22\n---\n\nBody.\n",
		"task/task_k3m9qx.md":           "---\nid: task_k3m9qx\ntitle: First\nstatus: proposed\nprogress: todo\npart_of: [" + edgeIni + "]\ncreated: 2026-11-22\n---\n\nBody.\n" + taskSections,
		"belief/bel_7k3m9q.md":          "---\nid: bel_7k3m9q\ntitle: A belief\nclaim: A belief\nstatus: held\nasserted_by: agent\ncreated: 2026-11-22\n---\n\nBody.\n",
	})
}

func TestNewPartOfValidates(t *testing.T) {
	for _, typ := range []string{"question", "task", "plan"} {
		t.Run(typ, func(t *testing.T) {
			edgeWorkspace(t)
			code, out, errOut := mason("new", typ, "--title", "Mine", "--part-of", "search")
			if code != 0 || (errOut != "" && !(typ == "task" && unattachedNoteThenWarning(errOut, "search"))) {
				t.Fatalf("exit %d, stderr %q", code, errOut)
			}
			data, _ := os.ReadFile(strings.TrimSuffix(out, "\n"))
			if !strings.Contains(string(data), "part_of:\n  - "+edgeIni+"\n") || strings.Count(string(data), "part_of:") != 1 {
				t.Errorf("got:\n%s", data)
			}
			if code, out, errOut := mason("sync"); code != 0 {
				t.Fatalf("sync: exit %d, %s%s", code, out, errOut)
			}
			if code, out, errOut := mason("validate"); code != 0 {
				t.Errorf("validate: exit %d\n%s%s", code, out, errOut)
			}
		})
	}
}

func TestNewEdgeFlagsRepeatInOrder(t *testing.T) {
	edgeWorkspace(t)
	code, out, errOut := mason("new", "task", "--part-of", "search", "--title", "Second", "--blocked-by", "task_k3m9qx", "--blocked-by", "task_k3m9qx")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if data, _ := os.ReadFile(strings.TrimSuffix(out, "\n")); !strings.Contains(string(data), "blocked_by:\n  - task_k3m9qx\n  - task_k3m9qx\n") {
		t.Errorf("got:\n%s", data)
	}
}

func TestNewTrackedInRefusedForATask(t *testing.T) {
	w := newWorkspace(t, map[string]string{
		"artifact/art_5g0wxe.md":           "---\nid: art_5g0wxe\ntitle: validate\nkind: issue\nurl: https://example.com/1\ncreated: 2026-11-22\n---\n",
		"initiative/" + sessionIni + ".md": "---\nid: " + sessionIni + "\ntitle: Search\nslug: search\nstatus: active\ncreated: 2026-11-22\n---\n\nBody.\n",
	})
	before, _ := filepath.Glob(filepath.Join(w.Root, "graph", "*", "*.md"))
	code, out, errOut := mason("new", "task", "--title", "Ship it", "--tracked-in", "art_5g0wxe", "--part-of", "search")
	if code != 2 || out != "" || !strings.Contains(errOut, "mason hollow") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if after, _ := filepath.Glob(filepath.Join(w.Root, "graph", "*", "*.md")); len(after) != len(before) {
		t.Errorf("a record was written: %v", after)
	}
}

func TestNewTaskHelpDoesNotOfferTrackedIn(t *testing.T) {
	newWorkspace(t, nil)
	code, out, errOut := mason("new", "task", "--help")
	if code != 0 || strings.Contains(out+errOut, "tracked-in") || !strings.Contains(out, "--part-of") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestNewEdgeFlagMistakesWriteNothing(t *testing.T) {
	for _, session := range []bool{false, true} {
		t.Run(fmt.Sprintf("session=%v", session), func(t *testing.T) {
			w := edgeWorkspace(t)
			if session {
				t.Setenv("LOREMASON_SESSION", "sess-1")
			}
			edgeFlagMistakesWriteNothing(t, w)
			if fs, _ := filepath.Glob(filepath.Join(w.Root, "graph", "activity", "*.md")); len(fs) != 0 {
				t.Errorf("an activity was written: %v", fs)
			}
		})
	}
}

func edgeFlagMistakesWriteNothing(t *testing.T, w *testws.Workspace) {
	t.Helper()
	before, _ := filepath.Glob(filepath.Join(w.Root, "graph", "*", "*.md"))
	for want, args := range map[string][]string{
		"did you mean `--part-of`":            {"new", "task", "--title", "X", "--part-off", "search"},
		"flag provided but not defined: -foo": {"new", "task", "--title", "X", "--foo", "search"},
		"did you mean `search`?":              {"new", "task", "--title", "X", "--part-of", "serch"},
		"of type belief, but part_of takes":   {"new", "task", "--title", "X", "--part-of", "bel_7k3m9q"},
		"--generated-by takes one":            {"new", "finding", "--title", "X", "--generated-by", "search", "--generated-by", "search"},
	} {
		code, _, errOut := mason(args...)
		if code != 2 || !strings.Contains(errOut, want) {
			t.Errorf("%v: exit %d, stderr %q; want %q", args, code, errOut, want)
		}
	}
	// A flag of another type is unknown here.
	if code, _, errOut := mason("new", "belief", "--title", "X", "--blocked-by", "task_k3m9qx"); code != 2 || !strings.Contains(errOut, "not defined") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
	after, _ := filepath.Glob(filepath.Join(w.Root, "graph", "*", "*.md"))
	if len(after) != len(before) {
		t.Errorf("files before %v, after %v", before, after)
	}
}

func TestNewHelpListsOnlyTheTypesFlags(t *testing.T) {
	newWorkspace(t, nil)
	code, out, _ := mason("new", "task", "--help")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	for _, want := range []string{"--part-of", "--blocked-by", "--title", "--initiative", "--mentions"} {
		if !strings.Contains(out, want) {
			t.Errorf("task help lacks %s:\n%s", want, out)
		}
	}
	if !strings.Contains(out, "--part-of <record>") || !strings.Contains(out, "an initiative may be named by its slug") {
		t.Errorf("task help doesn't say --part-of takes a slug:\n%s", out)
	}
	for _, not := range []string{"--about", "--from"} {
		if strings.Contains(out, not) {
			t.Errorf("task help has %s:\n%s", not, out)
		}
	}
	// Flags may come before the type's own flags are known.
	if code, out, _ := mason("new", "--help"); code != 0 || !strings.Contains(out, "--title") || strings.Contains(out, "--part-of") {
		t.Errorf("exit %d:\n%s", code, out)
	}
}

func TestNewGeneratedFlagsNeverCollideWithItsOwn(t *testing.T) {
	own := map[string]bool{"title": true, "initiative": true, "help": true, "h": true}
	reg := types()
	for _, typ := range reg.Types {
		seen := map[string]string{}
		for name := range typ.Edges {
			f := edgeFlag(name)
			if own[f] {
				t.Errorf("%s: edge %s makes --%s, which new uses", typ.Name, name, f)
			}
			if prev, ok := seen[f]; ok {
				t.Errorf("%s: edges %s and %s both make --%s", typ.Name, prev, name, f)
			}
			seen[f] = name
		}
		// And declaring them all must not panic on a repeated name.
		fs := flag.NewFlagSet(typ.Name, flag.ContinueOnError)
		newCmd.SetupFor(fs, typ.Name)
	}
}

func TestNewGeneratedByFlagOnAnAttachedType(t *testing.T) {
	w := boundWorkspace(t)
	w.Write("activity/actv_k3m9qx.md", "---\nid: actv_k3m9qx\ntitle: A\nsession: s\nstarted_at: 2026-11-22\ncreated: 2026-11-22\n---\n")
	code, _, errOut := mason("new", "finding", "--title", "X", "--generated-by", "actv_k3m9qx")
	if code != 2 || !strings.Contains(errOut, "--generated-by") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
	if fs, _ := filepath.Glob(filepath.Join(w.Root, "graph", "finding", "*.md")); len(fs) != 0 {
		t.Errorf("written: %v", fs)
	}
	if acts, _ := filepath.Glob(filepath.Join(w.Root, "graph", "activity", "*.md")); len(acts) != 2 { // the session's and the one written by hand
		t.Errorf("activities: %v", acts)
	}
}

func TestNewPartOfAcceptsAnInitiativeSlug(t *testing.T) {
	newWorkspace(t, map[string]string{
		"initiative/" + edgeIni + ".md": "---\nid: " + edgeIni + "\ntitle: Search\nslug: search-tools\nstatus: active\ncreated: 2026-11-22\n---\n\nBody.\n",
	})
	code, out, errOut := mason("new", "task", "--title", "Mine", "--part-of", "search-tools")
	if code != 0 || !unattachedNoteThenWarning(errOut, "search-tools") {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if data, _ := os.ReadFile(strings.TrimSuffix(out, "\n")); !strings.Contains(string(data), "part_of:\n  - "+edgeIni+"\n") {
		t.Errorf("not the ID:\n%s", data)
	}
	mason("sync")
	if code, out, errOut := mason("validate"); code != 0 {
		t.Errorf("validate: exit %d\n%s%s", code, out, errOut)
	}
	// A near miss offers the slug.
	if code, _, errOut := mason("new", "task", "--title", "X", "--part-of", "search-tool"); code != 2 || !strings.Contains(errOut, "did you mean `search-tools`?") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
	// A record that isn't an initiative is still refused.
	if code, _, errOut := mason("new", "task", "--title", "X", "--part-of", "nonesuch"); code != 2 {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
}

func TestNewTypeAfterItsFlagsIsAUsageError(t *testing.T) {
	w := edgeWorkspace(t)
	// "question" is --part-of's value here, so the type's flags are
	// question's; the type the command got is task.
	code, _, errOut := mason("new", "--part-of", "question", "task", "--title", "X")
	if code != 2 || !strings.Contains(errOut, "put the record type before its flags") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
	if fs, _ := filepath.Glob(filepath.Join(w.Root, "graph", "task", "*.md")); len(fs) != 1 {
		t.Errorf("tasks: %v", fs) // the one the workspace started with
	}
}

func TestNewWarnsWhenTheGraphHasErrors(t *testing.T) {
	w := edgeWorkspace(t)
	w.Write("nonesuch/x.md", "---\nid: x\n---\n")
	code, _, errOut := mason("new", "task", "--title", "X", "--part-of", "search")
	if code != 0 || !strings.Contains(errOut, "run mason validate") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
}

func TestNewPartBelongsToNoInitiative(t *testing.T) {
	boundWorkspace(t)
	code, out, errOut := mason("new", "part", "--title", "AC100 buck regulator")
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	data, err := os.ReadFile(strings.TrimSuffix(out, "\n"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, bad := range []string{"part_of", "generated_by"} {
		if strings.Contains(text, bad) {
			t.Errorf("has %s:\n%s", bad, text)
		}
	}
	for _, want := range []string{"manufacturer:", "part_number:", "lifecycle: unknown\n", "datasheets: []\n",
		"## Summary", "## Ratings", "## Package and pinout", "## Errata", "## Not read or not stated", "## Extraction"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q:\n%s", want, text)
		}
	}
	mason("sync")
	code, out, errOut = mason("validate")
	if code != 0 || strings.Contains(out, "graph/part/") {
		t.Errorf("validate: exit %d\n%s%s", code, out, errOut)
	}
}

// showSections returns what `mason show id` lists under links out and links in.
func showSections(t *testing.T, id string) (out, in string) {
	t.Helper()
	code, text, errOut := mason("show", id)
	if code != 0 {
		t.Fatalf("show %s: exit %d, stderr %q", id, code, errOut)
	}
	_, rest, _ := strings.Cut(text, "\nlinks out:\n")
	out, rest, _ = strings.Cut(rest, "\nlinks in:\n")
	in, _, _ = strings.Cut(rest, "\n\n")
	return out, in
}

func taskID(path string) string {
	return strings.TrimSuffix(filepath.Base(strings.TrimSuffix(path, "\n")), ".md")
}

func mustSync(t *testing.T) {
	t.Helper()
	if code, out, errOut := mason("sync"); code != 0 {
		t.Fatalf("sync: exit %d, %s%s", code, out, errOut)
	}
}

func mustValidate(t *testing.T) {
	t.Helper()
	if code, out, errOut := mason("validate"); code != 0 {
		t.Errorf("validate: exit %d\n%s%s", code, out, errOut)
	}
}

func TestNewTaskLinksToTheSessionsActivity(t *testing.T) {
	w := boundWorkspace(t)
	code, out1, errOut := mason("new", "task", "--title", "Retry uploads")
	if code != 0 || !strings.Contains(errOut, "note: part_of is search") || strings.Contains(errOut, "isn't attached") {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	data, _ := os.ReadFile(strings.TrimSuffix(out1, "\n"))
	m := regexp.MustCompile(`generated_by: (actv_[0-9a-z]{6})`).FindStringSubmatch(string(data))
	if m == nil || strings.Count(string(data), "generated_by:") != 1 {
		t.Fatalf("not attached as one value:\n%s", data)
	}
	code, out2, errOut := mason("new", "task", "--title", "Cache results")
	if code != 0 {
		t.Fatalf("second: exit %d, stderr %q", code, errOut)
	}
	if data2, _ := os.ReadFile(strings.TrimSuffix(out2, "\n")); !strings.Contains(string(data2), "generated_by: "+m[1]) {
		t.Errorf("second task:\n%s", data2)
	}
	if acts, _ := filepath.Glob(filepath.Join(w.Root, "graph", "activity", "*.md")); len(acts) != 1 {
		t.Errorf("activities: %v", acts)
	}
	mustSync(t)
	if o, _ := showSections(t, taskID(out1)); !strings.Contains(o, "  generated_by  "+m[1]) {
		t.Errorf("links out:\n%s", o)
	}
	_, in := showSections(t, m[1])
	for _, id := range []string{taskID(out1), taskID(out2)} {
		if !strings.Contains(in, "  generated_by  "+id) {
			t.Errorf("links in lacks %s:\n%s", id, in)
		}
	}
	mustValidate(t)
}

func TestNewTaskUnderAnotherInitiativeTracesToTheSession(t *testing.T) {
	root := twoInitiatives(t)
	if code, _, errOut := mason("session", "search"); code != 0 {
		t.Fatalf("session: exit %d, stderr %q", code, errOut)
	}
	code, out, errOut := mason("new", "task", "--title", "Bill monthly", "--part-of", "billing")
	if code != 0 || errOut != unaccepted("billing") {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	actv := strings.TrimSuffix(filepath.Base(activityPath(root)), ".md")
	data, _ := os.ReadFile(strings.TrimSuffix(out, "\n"))
	if !strings.Contains(string(data), "generated_by: "+actv) || !strings.Contains(string(data), "part_of:\n  - "+otherIni) {
		t.Errorf("task:\n%s", data)
	}
	mustSync(t)
	if _, in := showSections(t, actv); !strings.Contains(in, "  generated_by  "+taskID(out)) {
		t.Errorf("links in:\n%s", in)
	}
	if code, o, _ := mason("where", "billing"); code != 0 || !strings.Contains(o, "Bill monthly") {
		t.Errorf("where billing: exit %d\n%s", code, o)
	}
	if code, o, _ := mason("where", "search"); code != 0 || strings.Contains(o, "Bill monthly") {
		t.Errorf("where search: exit %d\n%s", code, o)
	}
	mustValidate(t)
}

func TestNewTaskInitiativeFlagMakesTheActivity(t *testing.T) {
	w := sessionWorkspace(t)
	code, out, errOut := mason("new", "task", "--title", "X", "--part-of", "search", "--initiative", "search")
	if code != 0 || errOut != unaccepted("search") {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if !strings.Contains(activityOf(t, w), "part_of: "+sessionIni) {
		t.Errorf("activity:\n%s", activityOf(t, w))
	}
	data, _ := os.ReadFile(strings.TrimSuffix(out, "\n"))
	m := regexp.MustCompile(`generated_by: (actv_[0-9a-z]{6})`).FindStringSubmatch(string(data))
	if m == nil {
		t.Fatalf("not attached:\n%s", data)
	}
	mustSync(t)
	if o, _ := showSections(t, taskID(out)); !strings.Contains(o, "  generated_by  "+m[1]) {
		t.Errorf("links out:\n%s", o)
	}
	mustValidate(t)
}

func TestNewTaskInASessionWithNoInitiativeIsUnattached(t *testing.T) {
	w := sessionWorkspace(t)
	code, out, errOut := mason("new", "task", "--title", "X", "--part-of", "search")
	errOut, warned := strings.CutSuffix(errOut, unaccepted("search"))
	if code != 0 || !warned || strings.Count(errOut, "\n") != 1 || !strings.Contains(errOut, "--initiative") || !strings.Contains(errOut, "mason session <slug>") {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if data, _ := os.ReadFile(strings.TrimSuffix(out, "\n")); strings.Contains(string(data), "generated_by") {
		t.Errorf("linked:\n%s", data)
	}
	if _, err := os.Stat(filepath.Join(w.Root, "graph", "activity")); err == nil {
		t.Error("graph/activity was written")
	}
	mustSync(t)
	if o, i := showSections(t, taskID(out)); strings.Contains(o+i, "generated_by") {
		t.Errorf("show lists generated_by:\n%s%s", o, i)
	}
	mustValidate(t)
}

func TestNewTaskInitiativeFlagAgainstAnotherInitiative(t *testing.T) {
	w := boundWorkspace(t)
	addOtherInitiative(w)
	code, _, errOut := mason("new", "task", "--title", "X", "--part-of", "other", "--initiative", "other")
	if code != 2 || !strings.Contains(errOut, "the session's activity belongs to search, not other") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
	if fs, _ := filepath.Glob(filepath.Join(w.Root, "graph", "task", "*.md")); len(fs) != 0 {
		t.Errorf("a task was written: %v", fs)
	}
}

func TestNewTaskGeneratedByRefusedInASession(t *testing.T) {
	w := boundWorkspace(t)
	w.Write("activity/actv_k3m9qx.md", "---\nid: actv_k3m9qx\ntitle: A\nsession: s\nstarted_at: 2026-11-22\ncreated: 2026-11-22\n---\n")
	code, _, errOut := mason("new", "task", "--title", "X", "--generated-by", "actv_k3m9qx")
	if code != 2 || !strings.Contains(errOut, "the session's activity generates a task") || strings.Contains(errOut, "part_of is") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
	if fs, _ := filepath.Glob(filepath.Join(w.Root, "graph", "task", "*.md")); len(fs) != 0 {
		t.Errorf("a task was written: %v", fs)
	}
	if acts, _ := filepath.Glob(filepath.Join(w.Root, "graph", "activity", "*.md")); len(acts) != 2 {
		t.Errorf("activities: %v", acts)
	}
}

func TestNewTaskWithoutASessionSaysSo(t *testing.T) {
	sessionWorkspace(t)
	t.Setenv("LOREMASON_SESSION", "")
	code, out, errOut := mason("new", "task", "--title", "X", "--part-of", "search")
	errOut, warned := strings.CutSuffix(errOut, unaccepted("search"))
	if code != 0 || !warned || strings.Count(errOut, "\n") != 1 || !strings.Contains(errOut, "isn't attached to a session") || !strings.Contains(errOut, "LOREMASON_SESSION") {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if data, _ := os.ReadFile(strings.TrimSuffix(out, "\n")); strings.Contains(string(data), "generated_by") {
		t.Errorf("linked:\n%s", data)
	}
	mustSync(t)
	mustValidate(t)
}

func TestTasksWithoutGeneratedByStayValid(t *testing.T) {
	edgeWorkspace(t)
	mustSync(t)
	code, out, errOut := mason("validate")
	if code != 0 || strings.Contains(out+errOut, "generated_by") {
		t.Errorf("validate: exit %d\n%s%s", code, out, errOut)
	}
	if code, o, _ := mason("where", "search"); code != 0 || !strings.Contains(o, "First") {
		t.Errorf("where: exit %d\n%s", code, o)
	}
}

func TestNewTaskRefusedPrintsNoPartOfNote(t *testing.T) {
	w := boundWorkspace(t)
	addOtherInitiative(w)
	code, _, errOut := mason("new", "task", "--title", "X", "--initiative", "other")
	if code != 2 || !strings.Contains(errOut, "belongs to search, not other") || strings.Contains(errOut, "part_of is") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
	if fs, _ := filepath.Glob(filepath.Join(w.Root, "graph", "task", "*.md")); len(fs) != 0 {
		t.Errorf("a task was written: %v", fs)
	}
}

func TestNewTaskInitiativeFlagStandsInForPartOf(t *testing.T) {
	w := sessionWorkspace(t)
	code, out, errOut := mason("new", "task", "--title", "X", "--initiative", "search")
	if code != 0 || errOut != unaccepted("search") {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	data, _ := os.ReadFile(strings.TrimSuffix(out, "\n"))
	if !strings.Contains(string(data), "- "+sessionIni) || !strings.Contains(string(data), "generated_by: actv_") {
		t.Errorf("task:\n%s", data)
	}
	if !strings.Contains(activityOf(t, w), "part_of: "+sessionIni) {
		t.Errorf("activity:\n%s", activityOf(t, w))
	}
	mustSync(t)
	mustValidate(t)
}

func TestNewHelpSaysGeneratedByTakesOneLink(t *testing.T) {
	sessionWorkspace(t)
	_, out, errOut := mason("new", "task", "--help")
	help := out + errOut
	var gen, blocked string
	for _, l := range strings.Split(help, "\n") {
		if strings.Contains(l, "--generated-by") {
			gen = l
		}
		if strings.Contains(l, "--blocked-by") {
			blocked = l
		}
	}
	if gen == "" || strings.Contains(gen, "repeatable") {
		t.Errorf("--generated-by help %q", gen)
	}
	if !strings.Contains(blocked, "repeatable") {
		t.Errorf("--blocked-by help %q\n%s", blocked, help)
	}
}

// withoutNotes is stderr with its "note: " lines left out, so a test can check
// the warnings exactly whatever notes a new record also prints.
func withoutNotes(errOut string) string {
	var kept []string
	for _, l := range strings.SplitAfter(errOut, "\n") {
		if !strings.HasPrefix(l, "note: ") {
			kept = append(kept, l)
		}
	}
	return strings.Join(kept, "")
}

func TestNewTaskWarnsWhenNoRequirementIsAccepted(t *testing.T) {
	proposedOnly := func(f map[string]string) {
		delete(f, pathTask)
		f[pathPRD] = specPRD("prd_b2b2b2", "Search", "proposed")
		f[pathReq] = specReq("req_c3c3c3", "Results in a second", "proposed", "prd_b2b2b2")
	}
	cases := []struct {
		name  string
		files func() map[string]string
		typ   string // the record type; a task when empty
		warns bool
	}{
		{"no accepted requirements", specWith(proposedOnly), "", true},
		{"some accepted", specWith(func(f map[string]string) {
			f[pathReq2] = specReq("req_c4c4c4", "Ranks by date", "proposed", "prd_b2b2b2")
		}), "", false},
		// A requirement takes its PRD's status, so one that still stores
		// accepted under a proposed PRD reads as proposed.
		{"accepted requirement on a proposed PRD", specWith(func(f map[string]string) {
			proposedOnly(f)
			f[pathReq] = specReq("req_c3c3c3", "Results in a second", "accepted", "prd_b2b2b2")
		}), "", true},
		{"superseded requirement, others proposed", specWith(func(f map[string]string) {
			proposedOnly(f)
			f[pathReq] = specReq("req_c3c3c3", "Results in a second", "superseded", "prd_b2b2b2")
			f[pathReq2] = specReq("req_c4c4c4", "Ranks by date", "proposed", "prd_b2b2b2")
		}), "", true},
		{"accepted requirement of a superseded PRD", specWith(func(f map[string]string) {
			f[pathPRD] = specPRD("prd_b2b2b2", "Search", "superseded")
		}), "", true},
		// A requirement part of no PRD reads as proposed.
		{"accepted requirement on the initiative, no PRD", specWith(func(f map[string]string) {
			delete(f, pathPRD)
			f[pathReq] = specReq("req_c3c3c3", "Results in a second", "accepted", ini)
		}), "", true},
		{"another record type", specWith(proposedOnly), "finding", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorkspace(t, c.files())
			typ := c.typ
			if typ == "" {
				typ = "task"
			}
			args := []string{"new", typ, "--title", "Retry uploads", "--part-of", "search"}
			if typ == "finding" { // a finding has no part_of: the session attaches it
				t.Setenv("LOREMASON_SESSION", "sess-1")
				args = []string{"new", typ, "--title", "Retry uploads", "--initiative", "search"}
			}
			code, out, errOut := mason(args...)
			want := ""
			if c.warns {
				want = unaccepted("search")
			}
			if code != 0 || withoutNotes(errOut) != want {
				t.Fatalf("exit %d, stderr %q, want warnings %q", code, errOut, want)
			}
			path := strings.TrimSuffix(out, "\n")
			if out != path+"\n" || strings.Contains(path, "\n") || filepath.Dir(path) != filepath.Join(w.Root, "graph", typ) {
				t.Errorf("stdout %q isn't only the new record's path", out)
			}
			if _, err := os.Stat(path); err != nil {
				t.Errorf("the record wasn't created: %v", err)
			}
		})
	}
}

func TestNewTaskInNoInitiativeFailsWithoutTheWarning(t *testing.T) {
	newWorkspace(t, specWith(func(f map[string]string) {
		delete(f, pathPRD)
		delete(f, pathReq)
		delete(f, pathTask)
	})())
	t.Setenv("LOREMASON_SESSION", "")
	code, out, errOut := mason("new", "task", "--title", "Retry uploads")
	if code != 2 || out != "" || !strings.Contains(errOut, "no initiative for this task") || strings.Contains(errOut, "requirements") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestNewTaskWarnsDespiteABrokenRecordElsewhere(t *testing.T) {
	w := newWorkspace(t, specWith(func(f map[string]string) {
		delete(f, pathTask)
		f[pathPRD] = specPRD("prd_b2b2b2", "Search", "proposed")
		f[pathReq] = specReq("req_c3c3c3", "Results in a second", "proposed", "prd_b2b2b2")
	})())
	w.Write("nonesuch/x.md", "---\nid: x\n---\n")
	code, out, errOut := mason("new", "task", "--title", "Retry uploads", "--part-of", "search")
	if code != 0 || !strings.Contains(errOut, "run mason validate") || !strings.Contains(errOut, unaccepted("search")) {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if _, err := os.Stat(strings.TrimSuffix(out, "\n")); err != nil {
		t.Errorf("the task wasn't created: %v", err)
	}
}

func TestNewTaskWarnsWhenTheIndexCannotBeRead(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads any folder")
	}
	w := newWorkspace(t, specFiles())
	// A folder under graph/ that can't be read makes the index fail to open,
	// after the task is written.
	dir := filepath.Join(w.Root, "graph", "locked")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	code, out, errOut := mason("new", "task", "--title", "Retry uploads", "--part-of", "search")
	if code != 0 || !strings.Contains(errOut, "mason: warning: couldn't check whether the requirements are accepted: ") || strings.Contains(errOut, "aren't accepted yet") {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if _, err := os.Stat(strings.TrimSuffix(out, "\n")); err != nil {
		t.Errorf("the task wasn't created: %v", err)
	}
}
