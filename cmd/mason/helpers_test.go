package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/session"
	"github.com/andycondon/loremason/internal/testws"
	"github.com/stretchr/testify/require"
)

var update = flag.Bool("update", false, "rewrite the golden files under testdata with what mason prints")

var (
	evidenceID = regexp.MustCompile(`ev_[0-9a-z]{6}`)
	isoDate    = regexp.MustCompile(`\d{4}-\d{2}-\d{2}`)
	isoTime    = regexp.MustCompile(`\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(Z|[+-]\d{2}:\d{2})?`)
)

// goldenRun runs mason with args and appends the command and what it printed.
func goldenRun(t *testing.T, sb *strings.Builder, args ...string) {
	t.Helper()
	code, out, errOut := mason(args...)
	sb.WriteString("$ mason " + strings.Join(args, " ") + "\n")
	fmt.Fprintf(sb, "exit %d\n", code)
	sb.WriteString("--- stdout\n" + out + "--- stderr\n" + errOut)
}

// goldenFile appends the text of a workspace file, named relative to its root.
func goldenFile(t *testing.T, sb *strings.Builder, w *testws.Workspace, rel string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(w.Root, rel))
	if err != nil {
		t.Fatal(err)
	}
	sb.WriteString("=== " + rel + "\n" + string(b))
}

// checkGolden compares got with the golden file at path. With -update it
// writes the file first, so the comparison then passes and the run leaves the
// file as mason printed it.
func checkGolden(t *testing.T, path, got string) {
	t.Helper()
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("%s differs; run with -update to rewrite it\n--- got\n%s\n--- want\n%s", path, got, want)
	}
}

// normalise hides what differs between runs: the workspace path, new
// evidence IDs, times and dates.
func normalise(w *testws.Workspace, s string) string {
	if real, err := filepath.EvalSymlinks(w.Root); err == nil && real != w.Root {
		s = strings.ReplaceAll(s, real, "<ws>")
	}
	s = strings.ReplaceAll(s, w.Root, "<ws>")
	s = evidenceID.ReplaceAllString(s, "ev_<id>")
	s = isoTime.ReplaceAllString(s, "<time>")
	return isoDate.ReplaceAllString(s, "<date>")
}

// ---- builders added for the behaviour tests ----
// The others they use live beside the tests that first needed them: rec and
// promotedFiles (where_test.go), iniRec (status_test.go), twoInitiatives
// (session_cmd_test.go), sessionWorkspaceWith (recheck_test.go), issueURL
// (where_test.go) and sessionIni (new_test.go).

// sessionKey is the session the workspace builders bind with
// LOREMASON_SESSION.
const sessionKey = "sess-1"

// sessionActivity is the ID of the activity record of the session sessionKey.
func sessionActivity() string {
	return (&session.Session{Key: sessionKey}).ActivityID()
}

// promotedRecord is a task part of ini whose content moved to the issue at
// issueURL: it is tracked in art_a1a1a1, which promotedFiles holds.
func promotedRecord(id, title, status string) string {
	return "---\nid: " + id + "\ntitle: " + title + "\nstatus: " + status + "\npart_of: " + ini + "\ntracked_in: [art_a1a1a1]\ncreated: 2026-11-22\n---\n\nSee the issue.\n"
}

// promotedWith is promotedFiles with one promoted task per status, each
// tracking the issue at issueURL: task_p1p1p1 ("Promoted one") with the
// first, then task_p2p2p2 ("Promoted two") with the second. It takes one or
// two statuses.
func promotedWith(t *testing.T, statuses ...string) map[string]string {
	t.Helper()
	tasks := []struct{ id, title string }{{"task_p1p1p1", "Promoted one"}, {"task_p2p2p2", "Promoted two"}}
	require.True(t, len(statuses) >= 1 && len(statuses) <= len(tasks), "promotedWith takes one or two statuses, not %d", len(statuses))
	files := promotedFiles(t)
	for i, s := range statuses {
		files["task/"+tasks[i].id+".md"] = promotedRecord(tasks[i].id, tasks[i].title, s)
	}
	return files
}

// nodeOnDisk loads the workspace at root with mason's types and returns the
// record id, failing the test when it isn't there.
func nodeOnDisk(t *testing.T, root, id string) *graph.Node {
	t.Helper()
	g, _, err := graph.Load(root, types(), nil)
	require.NoError(t, err)
	n := g.Node(id)
	require.NotNil(t, n, "no record %s on disk", id)
	return n
}

// partOfOnDisk is the IDs the record id's part_of links name on disk, in
// order; nil when it has none.
func partOfOnDisk(t *testing.T, root, id string) []string {
	t.Helper()
	var ids []string
	for _, e := range nodeOnDisk(t, root, id).Links("part_of") {
		ids = append(ids, e.To.Name)
	}
	return ids
}

// newRecordOnDisk is the ID of the one record in graph/<folder>/ that isn't
// in known: the record a command just wrote. It fails the test unless there
// is exactly one.
func newRecordOnDisk(t *testing.T, root, folder string, known ...string) string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(root, "graph", folder, "*.md"))
	require.NoError(t, err)
	var fresh []string
	for _, p := range paths {
		if id := strings.TrimSuffix(filepath.Base(p), ".md"); !slices.Contains(known, id) {
			fresh = append(fresh, id)
		}
	}
	require.Len(t, fresh, 1, "new records in graph/%s", folder)
	return fresh[0]
}

const (
	wellFormedTable = `{
  "format": "loremason-symbols/1",
  "language": "go",
  "symbols": [
    {"name": "example.com/p.Run", "kind": "func", "signature": "func Run() error", "source_hash": "aa11", "callers": []}
  ]
}
`
	missingHashTable = `{
  "format": "loremason-symbols/1",
  "language": "go",
  "symbols": [
    {"name": "example.com/p.Run", "kind": "func", "signature": "func Run() error", "callers": []}
  ]
}
`
	notATable = `{"hello": "world"}
`
	oldTable = `{
  "format": "loremason-symbols/1",
  "language": "go",
  "symbols": [
    {"name": "example.com/p.Gone", "kind": "func", "signature": "func Gone()", "source_hash": "g1", "callers": []},
    {"name": "example.com/p.Sig", "kind": "func", "signature": "func Sig(a int)", "source_hash": "s1", "callers": []},
    {"name": "example.com/p.Src", "kind": "func", "signature": "func Src()", "source_hash": "r1", "callers": []},
    {"name": "example.com/p.Both", "kind": "func", "signature": "func Both()", "source_hash": "b1", "callers": []},
    {"name": "example.com/p.Multi", "kind": "type", "signature": "type Multi struct{}", "source_hash": "t1", "callers": []},
    {"name": "example.com/p.Same", "kind": "func", "signature": "func Same()", "source_hash": "m1", "callers": []}
  ]
}
`
	newTable = `{
  "format": "loremason-symbols/1",
  "language": "go",
  "symbols": [
    {"name": "example.com/p.New", "kind": "func", "signature": "func New() *T", "source_hash": "n1", "callers": []},
    {"name": "example.com/p.Sig", "kind": "func", "signature": "func Sig(a int, b string)", "source_hash": "s1", "callers": []},
    {"name": "example.com/p.Src", "kind": "func", "signature": "func Src()", "source_hash": "r2", "callers": []},
    {"name": "example.com/p.Both", "kind": "func", "signature": "func Both(a int)", "source_hash": "b2", "callers": []},
    {"name": "example.com/p.Multi", "kind": "type", "signature": "type Multi struct {\n\tA int\n}", "source_hash": "t1", "callers": []},
    {"name": "example.com/p.Same", "kind": "func", "signature": "func Same()", "source_hash": "m1", "callers": []}
  ]
}
`
)

// ---- held ----

const heldSheet = "sheet v1"

// useFiles makes held find these files in the workspace, or fail with err, for
// the rest of the test. It returns what was asked for.
func useFiles(t *testing.T, err error, names ...string) *[]string {
	t.Helper()
	return useListing(t, "", err, names...)
}

// useListing is useFiles with git also warning with said.
func useListing(t *testing.T, said string, err error, names ...string) *[]string {
	t.Helper()
	asked := &[]string{}
	old := filesOf
	filesOf = func(root string, patterns ...string) ([]string, string, error) {
		*asked = append(*asked, patterns...)
		return names, said, err
	}
	t.Cleanup(func() { filesOf = old })
	return asked
}

// putFile writes text at rel under dir and returns its path.
func putFile(t *testing.T, dir, rel, text string) string {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
	require.NoError(t, os.WriteFile(p, []byte(text), 0o644))
	return p
}

// sheetRecords is one artifact holding heldSheet at datasheets/a.pdf.
func sheetRecords() map[string]string {
	return map[string]string{
		"artifact/art_a1a1a1.md": fileArtifact("art_a1a1a1", "datasheets/a.pdf", testws.SumHex([]byte(heldSheet))),
	}
}

// writeTables writes each file, named relative to dir.
func writeTables(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644))
	}
}
